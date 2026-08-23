/******************************************************************************
 *  File: internal/services/ip_region_service_test.go
 *  Description: Unit tests for ip_region_service module
 *  
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-07-08
 *  
 *  Dependencies: none
 *  
 *  Notes:
 *    - (see code for details)
 *  
 *  (c) 2026 Devin Bell. All rights reserved.
 ******************************************************************************/

package services

import (
	"errors"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/lionsoul2014/ip2region/binding/golang/service"
	"github.com/stretchr/testify/require"
)

type fakeIPRegionLookup struct {
	mu            sync.Mutex
	regions       map[string]string
	searches      []string
	closeCalls    int
	searchStarted chan struct{}
	releaseSearch <-chan struct{}
}

func (f *fakeIPRegionLookup) Search(input any) (string, error) {
	ip, ok := input.(string)
	if !ok {
		return "", errors.New("expected string IP input")
	}

	if f.searchStarted != nil {
		select {
		case f.searchStarted <- struct{}{}:
		default:
		}
	}
	if f.releaseSearch != nil {
		<-f.releaseSearch
	}

	f.mu.Lock()
	defer f.mu.Unlock()
	f.searches = append(f.searches, ip)
	return f.regions[ip], nil
}

func (f *fakeIPRegionLookup) Close() {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.closeCalls++
}

func (f *fakeIPRegionLookup) searchInputs() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.searches...)
}

func (f *fakeIPRegionLookup) closeCallCount() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.closeCalls
}

func TestParseRegionUsesCurrentFiveFieldFormat(t *testing.T) {
	result := parseRegion("中国|广西壮族自治区|玉林市|电信|CN")

	require.Equal(t, "中国", result.Country)
	require.Equal(t, "广西壮族自治区", result.Province)
	require.Equal(t, "玉林市", result.City)
	require.Equal(t, "电信", result.ISP)
	require.Equal(t, "CN", result.CountryCode)
}

func TestParseRegionNormalizesCurrentFormatSentinels(t *testing.T) {
	result := parseRegion("0|0|0|0|0")

	require.Empty(t, result.Country)
	require.Empty(t, result.Province)
	require.Empty(t, result.City)
	require.Empty(t, result.ISP)
	require.Empty(t, result.CountryCode)
}

func TestParseRegionPreservesForeignCurrentFields(t *testing.T) {
	result := parseRegion("United States|California|0|Google LLC|US")

	require.Equal(t, "United States", result.Country)
	require.Equal(t, "California", result.Province)
	require.Empty(t, result.City)
	require.Equal(t, "Google LLC", result.ISP)
	require.Equal(t, "US", result.CountryCode)
}

func TestFormatIPDisplayMetadataUsesCompactDomesticLocationAndCarrier(t *testing.T) {
	result := formatIPDisplayMetadata(IPRegionResult{
		Country:  "中国",
		Province: "广西壮族自治区",
		City:     "玉林市",
		ISP:      "中国电信",
	})

	require.Equal(t, "广西玉林", result.Location)
	require.Equal(t, "中国电信", result.Carrier)
}

func TestFormatIPDisplayMetadataHidesForeignAndUnknownRegions(t *testing.T) {
	require.Equal(t, IPDisplayMetadata{Location: "未知地区"}, formatIPDisplayMetadata(IPRegionResult{}))
	require.Equal(t, IPDisplayMetadata{Location: "未知地区"}, formatIPDisplayMetadata(IPRegionResult{
		Country:  "美国",
		Province: "加利福尼亚州",
		City:     "洛杉矶",
		ISP:      "Google",
	}))
}

func TestIPRegionServiceBuilderKeepsAvailableProtocol(t *testing.T) {
	lookup := &fakeIPRegionLookup{regions: map[string]string{
		"8.8.8.8": "中国|广东省|深圳市|移动|CN",
	}}
	builder := ipRegionServiceBuilder{
		newV4Config: func(cachePolicy int, path string, searchers int) (*service.Config, error) {
			require.Equal(t, service.VIndexCache, cachePolicy)
			require.Equal(t, "v4.xdb", path)
			require.Equal(t, ipRegionSearcherCount, searchers)
			return new(service.Config), nil
		},
		newV6Config: func(cachePolicy int, path string, searchers int) (*service.Config, error) {
			require.Equal(t, service.VIndexCache, cachePolicy)
			require.Equal(t, "v6.xdb", path)
			require.Equal(t, ipRegionSearcherCount, searchers)
			return nil, errors.New("IPv6 asset is missing")
		},
		newLookup: func(v4Config, v6Config *service.Config) (ipRegionLookup, error) {
			require.NotNil(t, v4Config)
			require.Nil(t, v6Config)
			return lookup, nil
		},
	}

	regionService, err := builder.build("v4.xdb", "v6.xdb")

	require.ErrorContains(t, err, "IPv6")
	require.NotNil(t, regionService)
	require.Equal(t, "中国", regionService.Resolve("8.8.8.8").Country)
}

func TestDefaultIPRegionServiceBuilderRejectsMissingAndCorruptAssets(t *testing.T) {
	dir := t.TempDir()
	missingV4Path := filepath.Join(dir, "missing-v4.xdb")
	missingV6Path := filepath.Join(dir, "missing-v6.xdb")

	regionService, err := defaultIPRegionServiceBuilder.build(missingV4Path, missingV6Path)
	require.Error(t, err)
	require.Nil(t, regionService)
	require.ErrorContains(t, err, "IPv4")
	require.ErrorContains(t, err, "IPv6")

	corruptV4Path := filepath.Join(dir, "corrupt-v4.xdb")
	corruptV6Path := filepath.Join(dir, "corrupt-v6.xdb")
	require.NoError(t, os.WriteFile(corruptV4Path, []byte("invalid"), 0600))
	require.NoError(t, os.WriteFile(corruptV6Path, []byte("invalid"), 0600))

	regionService, err = defaultIPRegionServiceBuilder.build(corruptV4Path, corruptV6Path)
	require.Error(t, err)
	require.Nil(t, regionService)
	require.ErrorContains(t, err, "IPv4")
	require.ErrorContains(t, err, "IPv6")
}

func TestIPRegionRegistryRetriesFailedInitialization(t *testing.T) {
	lookup := &fakeIPRegionLookup{}
	attempts := 0
	registry := newIPRegionRegistry(func() (*IPRegionService, error) {
		attempts++
		if attempts == 1 {
			return nil, errors.New("asset unavailable")
		}
		return newIPRegionService(lookup), nil
	})

	require.Error(t, registry.Init())
	require.Nil(t, registry.Get())
	require.NoError(t, registry.Init())
	require.NotNil(t, registry.Get())
	require.NoError(t, registry.Init())
	require.Equal(t, 2, attempts)

	registry.Close()
	require.Equal(t, 1, lookup.closeCallCount())
}

func TestResolveIPDisplayMetadataClassifiesIPFamilies(t *testing.T) {
	lookup := &fakeIPRegionLookup{regions: map[string]string{
		"8.8.8.8":              "中国|广东省|深圳市|移动|CN",
		"2001:4860:4860::8888": "中国|广西壮族自治区|玉林市|电信|CN",
	}}
	regionService := newIPRegionService(lookup)

	testCases := []struct {
		name     string
		ip       string
		location string
		carrier  string
	}{
		{name: "invalid", ip: "not-an-ip", location: "未知地区"},
		{name: "IPv4 loopback", ip: "127.0.0.1", location: "内网地址"},
		{name: "IPv6 loopback", ip: "::1", location: "内网地址"},
		{name: "IPv4 private", ip: "10.0.0.1", location: "内网地址"},
		{name: "IPv6 ULA", ip: "fd00::1", location: "内网地址"},
		{name: "IPv4 link local", ip: "169.254.1.1", location: "内网地址"},
		{name: "IPv6 link local", ip: "fe80::1", location: "内网地址"},
		{name: "IPv4 unspecified", ip: "0.0.0.0", location: "内网地址"},
		{name: "IPv6 unspecified", ip: "::", location: "内网地址"},
		{name: "IPv4 multicast", ip: "224.0.0.1", location: "内网地址"},
		{name: "IPv6 multicast", ip: "ff02::1", location: "内网地址"},
		{name: "public IPv4", ip: "8.8.8.8", location: "广东深圳", carrier: "中国移动"},
		{name: "public IPv6", ip: "2001:4860:4860::8888", location: "广西玉林", carrier: "中国电信"},
		{name: "IPv4 mapped IPv6", ip: "::ffff:8.8.8.8", location: "广东深圳", carrier: "中国移动"},
	}

	for _, tt := range testCases {
		t.Run(tt.name, func(t *testing.T) {
			metadata := resolveIPDisplayMetadata(tt.ip, regionService)
			require.Equal(t, tt.location, metadata.Location)
			require.Equal(t, tt.carrier, metadata.Carrier)
		})
	}

	require.Equal(t, []string{
		"8.8.8.8",
		"2001:4860:4860::8888",
		"8.8.8.8",
	}, lookup.searchInputs())
}

func TestIPRegionServiceCloseWaitsForActiveResolve(t *testing.T) {
	searchStarted := make(chan struct{}, 1)
	releaseSearch := make(chan struct{})
	lookup := &fakeIPRegionLookup{
		regions:       map[string]string{"8.8.8.8": "中国|广东省|深圳市|移动|CN"},
		searchStarted: searchStarted,
		releaseSearch: releaseSearch,
	}
	regionService := newIPRegionService(lookup)

	resolved := make(chan IPRegionResult, 1)
	go func() {
		resolved <- regionService.Resolve("8.8.8.8")
	}()
	<-searchStarted

	closeStarted := make(chan struct{})
	closed := make(chan struct{})
	go func() {
		close(closeStarted)
		regionService.Close()
		close(closed)
	}()
	<-closeStarted

	select {
	case <-closed:
		t.Fatal("Close returned before the active lookup completed")
	case <-time.After(25 * time.Millisecond):
	}

	close(releaseSearch)
	require.Equal(t, "中国", (<-resolved).Country)
	<-closed
	require.Equal(t, 1, lookup.closeCallCount())

	regionService.Close()
	require.Equal(t, 1, lookup.closeCallCount())
	require.Empty(t, regionService.Resolve("8.8.8.8"))
}

func TestIPRegionServiceHandlesMixedConcurrentLookups(t *testing.T) {
	lookup := &fakeIPRegionLookup{regions: map[string]string{
		"8.8.8.8":              "中国|广东省|深圳市|移动|CN",
		"2001:4860:4860::8888": "中国|广西壮族自治区|玉林市|电信|CN",
		"::ffff:8.8.8.8":       "中国|广东省|深圳市|移动|CN",
	}}
	regionService := newIPRegionService(lookup)
	inputs := []string{"8.8.8.8", "2001:4860:4860::8888", "::ffff:8.8.8.8"}

	var wg sync.WaitGroup
	errorsCh := make(chan error, len(inputs)*32)
	for i := 0; i < len(inputs)*32; i++ {
		ip := inputs[i%len(inputs)]
		wg.Add(1)
		go func() {
			defer wg.Done()
			if result := regionService.Resolve(ip); result.Country == "" {
				errorsCh <- errors.New("lookup returned an empty region")
			}
		}()
	}
	wg.Wait()
	close(errorsCh)

	for err := range errorsCh {
		require.NoError(t, err)
	}
}
