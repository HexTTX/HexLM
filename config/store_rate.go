package config

import (
	"net/netip"
	"strings"
)

// StoreRateConfig holds the per-source limits of the buyer pages (decisions StoreRateInit and
// StoreHumanCheck). A source past half of a limit answers a picture check first.
type StoreRateConfig struct {
	// OrderPerMinute is how many orders one source may place in a minute; 0 uses the default.
	OrderPerMinute int `yaml:"order_per_minute"`
	// PayPerMinute is how many payments one source may start in a minute; 0 uses the default.
	PayPerMinute int `yaml:"pay_per_minute"`
	// LookupMissPer10Minutes is how many order addresses and payment tickets one source may ask
	// about in ten minutes without finding them; found ones do not count. 0 uses the default.
	LookupMissPer10Minutes int `yaml:"lookup_miss_per_10_minutes"`
	// SharedExits lists addresses or networks many buyers share, such as a campus or carrier
	// exit; their limits are multiplied by SharedExitMultiplier. None by default.
	SharedExits []string `yaml:"shared_exits"`
	// SharedExitMultiplier is 0 for the default.
	SharedExitMultiplier int `yaml:"shared_exit_multiplier"`
}

// Store rate defaults and bounds; a configured value outside them uses the default.
const (
	DefaultStoreOrderPerMinute       = 6
	DefaultStorePayPerMinute         = 12
	DefaultStoreLookupMissPer10Min   = 20
	DefaultStoreSharedExitMultiplier = 10
	maxStoreRate                     = 100000
	maxStoreSharedExitMultiplier     = 1000
)

// StoreRateLimits are the limits as the store applies them.
type StoreRateLimits struct {
	OrderPerMinute         int
	PayPerMinute           int
	LookupMissPer10Minutes int
	SharedExits            []netip.Prefix
	SharedExitMultiplier   int
}

// GetStoreRateLimits returns the buyer page limits. Shared exit entries that are not an address
// or a network are left out.
func GetStoreRateLimits() StoreRateLimits {
	var c StoreRateConfig
	if ConfigData != nil {
		c = ConfigData.StoreRate
	}
	limits := StoreRateLimits{
		OrderPerMinute:         boundedInt(c.OrderPerMinute, DefaultStoreOrderPerMinute, 1, maxStoreRate),
		PayPerMinute:           boundedInt(c.PayPerMinute, DefaultStorePayPerMinute, 1, maxStoreRate),
		LookupMissPer10Minutes: boundedInt(c.LookupMissPer10Minutes, DefaultStoreLookupMissPer10Min, 1, maxStoreRate),
		SharedExitMultiplier:   boundedInt(c.SharedExitMultiplier, DefaultStoreSharedExitMultiplier, 1, maxStoreSharedExitMultiplier),
	}
	for _, entry := range c.SharedExits {
		entry = strings.TrimSpace(entry)
		if prefix, err := netip.ParsePrefix(entry); err == nil {
			limits.SharedExits = append(limits.SharedExits, prefix.Masked())
		} else if addr, err := netip.ParseAddr(entry); err == nil {
			limits.SharedExits = append(limits.SharedExits, netip.PrefixFrom(addr.Unmap(), addr.Unmap().BitLen()))
		}
	}
	return limits
}
