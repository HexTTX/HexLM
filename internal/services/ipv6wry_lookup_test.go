package services

import (
	"bytes"
	"encoding/binary"
	"net"
	"os"
	"path/filepath"
	"testing"

	"github.com/lionsoul2014/ip2region/binding/golang/service"
	"github.com/stretchr/testify/require"
)

func buildSyntheticIPv6WryDB(t *testing.T, entries []struct {
	prefix  string
	country string
	area    string
}) []byte {
	t.Helper()

	var body bytes.Buffer
	// Reserve 24-byte header; fill after writing strings and index.
	body.Write(make([]byte, ipv6WryHeaderSize))

	type indexItem struct {
		start uint64
		off   uint32
	}
	index := make([]indexItem, 0, len(entries))
	for _, entry := range entries {
		parsed := net.ParseIP(entry.prefix).To16()
		require.NotNil(t, parsed)
		off := uint32(body.Len())
		body.WriteString(entry.country)
		body.WriteByte(0)
		body.WriteString(entry.area)
		body.WriteByte(0)
		index = append(index, indexItem{
			start: binary.BigEndian.Uint64(parsed[:8]),
			off:   off,
		})
	}

	firstIdx := uint64(body.Len())
	for _, item := range index {
		var ipBuf [8]byte
		binary.LittleEndian.PutUint64(ipBuf[:], item.start)
		body.Write(ipBuf[:])
		// 3-byte little-endian offset.
		body.WriteByte(byte(item.off))
		body.WriteByte(byte(item.off >> 8))
		body.WriteByte(byte(item.off >> 16))
	}

	raw := body.Bytes()
	copy(raw[:4], ipv6WryMagic)
	binary.LittleEndian.PutUint16(raw[4:6], 1)
	raw[6] = 3
	raw[7] = 8
	binary.LittleEndian.PutUint64(raw[8:16], uint64(len(index)))
	binary.LittleEndian.PutUint64(raw[16:24], firstIdx)
	return raw
}

func TestIPv6WryLookupParsesChineseRegionsAndISP(t *testing.T) {
	raw := buildSyntheticIPv6WryDB(t, []struct {
		prefix  string
		country string
		area    string
	}{
		{"2402:4e00:c011::", "中国\t广东省\t深圳市\t南山区", "深圳市腾讯计算机系统有限公司"},
		{"2408:8207:1900::", "中国\t北京市\t海淀区", "中国联通\t公众宽带"},
		{"240e:351:9a2d::", "中国\t广西区\t来宾市\t兴宾区", "中国电信\t公众宽带"},
		{"2606:4700::", "全球", "Cloudflare Inc\tAnycast网段"},
	})

	lookup, err := newIPv6WryLookup(raw)
	require.NoError(t, err)
	svc := newIPRegionService(lookup)

	meta := resolveIPDisplayMetadata("240e:351:9a2d:d800:7e2b:e1ff:fe13:ca02", svc)
	require.Equal(t, IPDisplayMetadata{Location: "广西来宾", Carrier: "中国电信"}, meta)

	bjMeta := resolveIPDisplayMetadata("2408:8207:1900::1", svc)
	require.Equal(t, IPDisplayMetadata{Location: "北京海淀区", Carrier: "中国联通"}, bjMeta)

	cfMeta := resolveIPDisplayMetadata("2606:4700:4700::1111", svc)
	require.Equal(t, IPDisplayMetadata{Location: "未知地区"}, cfMeta)
}

func TestIPRegionBuilderPrefersIPv6WryWhenPresent(t *testing.T) {
	dir := t.TempDir()
	wryPath := filepath.Join(dir, "ipv6wry.db")
	raw := buildSyntheticIPv6WryDB(t, []struct {
		prefix  string
		country string
		area    string
	}{
		{"240e:351:9a2d::", "中国\t广西区\t来宾市\t兴宾区", "中国电信\t公众宽带"},
	})
	require.NoError(t, os.WriteFile(wryPath, raw, 0600))

	fakeV4 := &fakeIPRegionLookup{
		regions: map[string]string{
			"222.217.10.237": "中国|广西|来宾市|电信|CN",
		},
	}
	v6FallbackCalled := false
	builder := ipRegionServiceBuilder{
		newV4Config: func(int, string, int) (*service.Config, error) { return &service.Config{}, nil },
		newV6Config: func(int, string, int) (*service.Config, error) {
			v6FallbackCalled = true
			return &service.Config{}, nil
		},
		newLookup: func(v4Cfg, v6Cfg *service.Config) (ipRegionLookup, error) {
			require.NotNil(t, v4Cfg)
			require.Nil(t, v6Cfg)
			return fakeV4, nil
		},
		newIPv6Wry: loadIPv6WryLookup,
	}

	svc, err := builder.buildWithIPv6Wry("v4.xdb", "v6.xdb", wryPath)
	require.NoError(t, err)
	require.False(t, v6FallbackCalled, "should not load ip2region_v6.xdb when ipv6wry.db succeeds")

	require.Equal(t, IPDisplayMetadata{Location: "广西来宾", Carrier: "中国电信"}, resolveIPDisplayMetadata("222.217.10.237", svc))
	require.Equal(t, IPDisplayMetadata{Location: "广西来宾", Carrier: "中国电信"}, resolveIPDisplayMetadata("240e:351:9a2d:d800:7e2b:e1ff:fe13:ca02", svc))
}
