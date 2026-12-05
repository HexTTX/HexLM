package services

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"net"
	"os"
	"strings"
)

const (
	ipv6WryHeaderSize    = 24
	ipv6WryMaxRedirect   = 4
	ipv6WryMagic         = "IPDB"
	ipv6WryDefaultPrefix = 8
)

// ipv6WryLookup serves read-only IPv6 geolocation lookups from ZXINC's IPDB v1
// binary format (ipv6wry.db). The entire file (~3 MB) is kept in an immutable byte
// slice so concurrent Search calls need no locks.
type ipv6WryLookup struct {
	data     []byte
	offLen   int
	ipLen    int
	total    uint64
	firstIdx uint64
}

func loadIPv6WryLookup(path string) (ipRegionLookup, error) {
	// #nosec G304 -- asset path is resolved from trusted configuration/asset directories.
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return newIPv6WryLookup(data)
}

func newIPv6WryLookup(data []byte) (*ipv6WryLookup, error) {
	if len(data) < ipv6WryHeaderSize {
		return nil, errors.New("ipv6wry database is truncated")
	}
	if string(data[:4]) != ipv6WryMagic {
		return nil, fmt.Errorf("invalid ipv6wry magic %q", string(data[:4]))
	}
	offLen := int(data[6])
	ipLen := int(data[7])
	if offLen < 1 || offLen > 8 {
		return nil, fmt.Errorf("unsupported ipv6wry offset length %d", offLen)
	}
	if ipLen != ipv6WryDefaultPrefix {
		return nil, fmt.Errorf("unsupported ipv6wry ip prefix length %d", ipLen)
	}

	total := binary.LittleEndian.Uint64(data[8:16])
	firstIdx := binary.LittleEndian.Uint64(data[16:24])
	if total == 0 {
		return nil, errors.New("ipv6wry database has no index entries")
	}

	recSize := uint64(ipLen + offLen)
	if firstIdx > uint64(len(data)) || (uint64(len(data))-firstIdx)/recSize < total {
		return nil, errors.New("ipv6wry index table exceeds file bounds")
	}

	return &ipv6WryLookup{
		data:     data,
		offLen:   offLen,
		ipLen:    ipLen,
		total:    total,
		firstIdx: firstIdx,
	}, nil
}

func (l *ipv6WryLookup) Search(input any) (string, error) {
	if l == nil {
		return "", errors.New("ipv6wry lookup is nil")
	}
	ipStr, ok := input.(string)
	if !ok {
		return "", errors.New("expected string IP input")
	}
	parsed := net.ParseIP(strings.TrimSpace(ipStr))
	if parsed == nil || parsed.To4() != nil {
		return "", fmt.Errorf("not an IPv6 address: %q", ipStr)
	}
	ip16 := parsed.To16()
	if ip16 == nil {
		return "", fmt.Errorf("invalid IPv6 address: %q", ipStr)
	}

	// ZXINC IPDB v1 indexes the high 64 bits of each IPv6 address as an unsigned integer.
	key := binary.BigEndian.Uint64(ip16[:8])
	recSize := uint64(l.ipLen + l.offLen)

	lo := uint64(0)
	hi := l.total - 1
	var match uint64
	found := false
	for lo <= hi {
		mid := lo + (hi-lo)/2
		pos := l.firstIdx + mid*recSize
		start := readLittleEndianUint(l.data, int(pos), l.ipLen)
		if key < start {
			if mid == 0 {
				break
			}
			hi = mid - 1
		} else {
			match = mid
			found = true
			lo = mid + 1
		}
	}
	if !found {
		return "", nil
	}

	pos := int(l.firstIdx + match*recSize)
	recOff := int(readLittleEndianUint(l.data, pos+l.ipLen, l.offLen))
	country, area := l.readRecord(recOff, 0)
	return formatIPv6WryAsRegion(country, area), nil
}

func (l *ipv6WryLookup) Close() {}

func (l *ipv6WryLookup) readRecord(off, depth int) (string, string) {
	if depth > ipv6WryMaxRedirect || off < 0 || off >= len(l.data) {
		return "", ""
	}
	switch l.data[off] {
	case 1:
		ptr := int(readLittleEndianUint(l.data, off+1, l.offLen))
		return l.readRecord(ptr, depth+1)
	case 2:
		ptr := int(readLittleEndianUint(l.data, off+1, l.offLen))
		country := l.readArea(ptr, depth+1)
		area := l.readArea(off+1+l.offLen, depth+1)
		return country, area
	default:
		country, next := l.readCString(off)
		area := l.readArea(next, depth+1)
		return country, area
	}
}

func (l *ipv6WryLookup) readArea(off, depth int) string {
	if depth > ipv6WryMaxRedirect || off < 0 || off >= len(l.data) {
		return ""
	}
	if l.data[off] == 1 || l.data[off] == 2 {
		ptr := int(readLittleEndianUint(l.data, off+1, l.offLen))
		if ptr == 0 {
			return ""
		}
		return l.readArea(ptr, depth+1)
	}
	text, _ := l.readCString(off)
	return text
}

func (l *ipv6WryLookup) readCString(off int) (string, int) {
	if off < 0 || off >= len(l.data) {
		return "", len(l.data)
	}
	idx := bytes.IndexByte(l.data[off:], 0)
	if idx < 0 {
		return string(l.data[off:]), len(l.data)
	}
	return string(l.data[off : off+idx]), off + idx + 1
}

func readLittleEndianUint(buf []byte, off, length int) uint64 {
	if off < 0 || length <= 0 || off+length > len(buf) {
		return 0
	}
	var val uint64
	for i := 0; i < length; i++ {
		val |= uint64(buf[off+i]) << (8 * i)
	}
	return val
}

// formatIPv6WryAsRegion normalizes ZXINC tab-separated strings such as
// ("中国\t广西区\t来宾市\t兴宾区", "中国电信\t公众宽带") into ip2region's
// "Country|Province|City|ISP|Code" pipe format.
func formatIPv6WryAsRegion(country, area string) string {
	parts := strings.Split(strings.TrimSpace(country), "\t")
	var countryName, province, city string
	if len(parts) >= 1 {
		countryName = strings.TrimSpace(parts[0])
	}
	if len(parts) >= 2 {
		province = strings.TrimSpace(parts[1])
	}
	if len(parts) >= 3 {
		city = strings.TrimSpace(parts[2])
	}

	isp := ""
	if areaParts := strings.Split(strings.TrimSpace(area), "\t"); len(areaParts) >= 1 {
		isp = strings.TrimSpace(areaParts[0])
	}

	if countryName == "" {
		countryName = "0"
	}
	if province == "" {
		province = "0"
	}
	if city == "" {
		city = "0"
	}
	if isp == "" {
		isp = "0"
	}
	return countryName + "|" + province + "|" + city + "|" + isp + "|0"
}

// routedIPRegionLookup dispatches IPv4 and IPv6 queries to independent lookup engines
// when an operator supplies ipv6wry.db alongside ip2region.xdb.
type routedIPRegionLookup struct {
	v4 ipRegionLookup
	v6 ipRegionLookup
}

func (r *routedIPRegionLookup) Search(input any) (string, error) {
	ipStr, ok := input.(string)
	if !ok {
		return "", errors.New("expected string IP input")
	}
	parsed := net.ParseIP(strings.TrimSpace(ipStr))
	if parsed == nil {
		return "", fmt.Errorf("invalid IP address: %q", ipStr)
	}
	if parsed.To4() != nil {
		if r.v4 == nil {
			return "", errors.New("IPv4 geolocation database not configured")
		}
		return r.v4.Search(ipStr)
	}
	if r.v6 == nil {
		return "", errors.New("IPv6 geolocation database not configured")
	}
	return r.v6.Search(ipStr)
}

func (r *routedIPRegionLookup) Close() {
	if r.v4 != nil {
		r.v4.Close()
	}
	if r.v6 != nil && r.v6 != r.v4 {
		r.v6.Close()
	}
}
