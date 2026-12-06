package kit

import (
	"net"
	"net/netip"
	"strings"
)

// NormalizeClientSource maps a client address (or host:port) into the canonical source key used
// for rate limiting and abuse gates: canonical IPv4 for IPv4 (including IPv4-mapped IPv6), and
// the /64 prefix for IPv6 since a single subscriber typically controls an entire /64 allocation.
// Non-IP labels (such as empty strings or synthetic test identifiers) are returned trimmed.
func NormalizeClientSource(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return ""
	}
	candidate := trimmed
	if host, _, err := net.SplitHostPort(candidate); err == nil {
		candidate = host
	}
	if strings.HasPrefix(candidate, "[") && strings.HasSuffix(candidate, "]") {
		candidate = candidate[1 : len(candidate)-1]
	}
	if addr, err := netip.ParseAddr(candidate); err == nil {
		addr = addr.Unmap().WithZone("")
		if addr.Is6() {
			return netip.PrefixFrom(addr, 64).Masked().String()
		}
		return addr.String()
	}
	// Keep already-normalized /64 (or more specific) IPv6 prefixes idempotent and canonical.
	if prefix, err := netip.ParsePrefix(candidate); err == nil {
		addr := prefix.Addr().Unmap().WithZone("")
		if addr.Is6() && prefix.Bits() >= 64 {
			return netip.PrefixFrom(addr, 64).Masked().String()
		}
	}
	return trimmed
}
