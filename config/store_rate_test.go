package config

import (
	"net/netip"
	"testing"
)

func TestStoreRateLimitsDefaultAndBound(t *testing.T) {
	previous := ConfigData
	t.Cleanup(func() { ConfigData = previous })

	ConfigData = nil
	limits := GetStoreRateLimits()
	if limits.OrderPerMinute != 6 || limits.PayPerMinute != 12 || limits.LookupMissPer10Minutes != 20 ||
		limits.SharedExitMultiplier != 10 || len(limits.SharedExits) != 0 {
		t.Fatalf("defaults = %+v", limits)
	}

	ConfigData = &Config{StoreRate: StoreRateConfig{
		OrderPerMinute: 3, PayPerMinute: -1, LookupMissPer10Minutes: maxStoreRate + 1, SharedExitMultiplier: 4,
		SharedExits: []string{" 10.1.2.3 ", "100.64.9.9/10", "2001:db8::1/48", "not-an-address"},
	}}
	limits = GetStoreRateLimits()
	if limits.OrderPerMinute != 3 || limits.PayPerMinute != 12 || limits.LookupMissPer10Minutes != 20 || limits.SharedExitMultiplier != 4 {
		t.Fatalf("configured = %+v", limits)
	}
	want := []netip.Prefix{netip.MustParsePrefix("10.1.2.3/32"), netip.MustParsePrefix("100.64.0.0/10"), netip.MustParsePrefix("2001:db8::/48")}
	if len(limits.SharedExits) != len(want) {
		t.Fatalf("shared exits = %v", limits.SharedExits)
	}
	for i := range want {
		if limits.SharedExits[i] != want[i] {
			t.Fatalf("shared exit %d = %v, want %v", i, limits.SharedExits[i], want[i])
		}
	}
}
