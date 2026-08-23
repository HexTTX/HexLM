//go:build integration
/******************************************************************************
 *  File: internal/services/ip_region_service_integration_test.go
 *  Description: Unit tests for ip_region_service_integration module
 *  
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-08-06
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
	"os"
	"strings"
	"testing"

	"hexlm/config"

	"github.com/stretchr/testify/require"
)

func integrationIPRegionPaths(tb testing.TB) (string, string) {
	tb.Helper()

	v4Path := strings.TrimSpace(os.Getenv("IP2REGION_TEST_V4_XDB"))
	if v4Path == "" {
		v4Path = config.ResolveAssetPath("ip2region.xdb")
	}
	v6Path := strings.TrimSpace(os.Getenv("IP2REGION_TEST_V6_XDB"))
	if v6Path == "" {
		v6Path = config.ResolveAssetPath("ip2region_v6.xdb")
	}

	for _, path := range []string{v4Path, v6Path} {
		info, err := os.Stat(path)
		if err != nil || info.IsDir() {
			tb.Skipf("ip2region integration assets are unavailable: %s", path)
		}
	}

	return v4Path, v6Path
}

func TestIPRegionPinnedAssetsIntegration(t *testing.T) {
	v4Path, v6Path := integrationIPRegionPaths(t)
	regionService, err := defaultIPRegionServiceBuilder.build(v4Path, v6Path)
	require.NoError(t, err)
	t.Cleanup(regionService.Close)

	v4 := regionService.Resolve("8.8.8.8")
	v6 := regionService.Resolve("240e:3b7:3275:f090:d2a3:7d1a:dd90:c3b6")
	mapped := regionService.Resolve("::ffff:8.8.8.8")

	require.NotEmpty(t, v4.Country)
	require.NotEmpty(t, v6.Country)
	require.Equal(t, v4, mapped)
}

func TestIPRegionRejectsSwappedPinnedAssetsIntegration(t *testing.T) {
	v4Path, v6Path := integrationIPRegionPaths(t)
	regionService, err := defaultIPRegionServiceBuilder.build(v6Path, v4Path)

	require.Error(t, err)
	require.Nil(t, regionService)
	require.ErrorContains(t, err, "IPv4")
	require.ErrorContains(t, err, "IPv6")
}

func BenchmarkIPRegionResolveIntegration(b *testing.B) {
	v4Path, v6Path := integrationIPRegionPaths(b)
	regionService, err := defaultIPRegionServiceBuilder.build(v4Path, v6Path)
	require.NoError(b, err)
	b.Cleanup(regionService.Close)

	inputs := []string{
		"8.8.8.8",
		"240e:3b7:3275:f090:d2a3:7d1a:dd90:c3b6",
		"::ffff:8.8.8.8",
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if result := regionService.Resolve(inputs[i%len(inputs)]); result.Country == "" {
			b.Fatal("lookup returned an empty region")
		}
	}
}
