package kit

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestNormalizeClientSource(t *testing.T) {
	cases := []struct {
		name string
		raw  string
		want string
	}{
		{name: "empty", raw: "", want: ""},
		{name: "whitespace only", raw: "   \t ", want: ""},
		{name: "ipv4 plain", raw: "198.51.100.7", want: "198.51.100.7"},
		{name: "ipv4 trimmed with port", raw: " 198.51.100.7:54321 ", want: "198.51.100.7"},
		{name: "ipv4 mapped ipv6 dotted", raw: "::ffff:198.51.100.7", want: "198.51.100.7"},
		{name: "ipv4 mapped ipv6 hex", raw: "::ffff:c633:6407", want: "198.51.100.7"},
		{name: "ipv4 mapped ipv6 with port", raw: "[::ffff:198.51.100.7]:443", want: "198.51.100.7"},
		{name: "ipv6 host a", raw: "2001:db8:abcd:1::1", want: "2001:db8:abcd:1::/64"},
		{name: "ipv6 host b same /64", raw: "2001:0db8:abcd:0001:dead:beef:cafe:1234", want: "2001:db8:abcd:1::/64"},
		{name: "ipv6 host with port", raw: "[2001:db8:abcd:1::42]:54321", want: "2001:db8:abcd:1::/64"},
		{name: "ipv6 bracketed without port", raw: "[2001:db8:abcd:1::99]", want: "2001:db8:abcd:1::/64"},
		{name: "ipv6 with zone", raw: "fe80::1%eth0", want: "fe80::/64"},
		{name: "ipv6 different /64", raw: "2001:db8:abcd:2::1", want: "2001:db8:abcd:2::/64"},
		{name: "ipv6 already normalized /64", raw: "2001:db8:abcd:1::/64", want: "2001:db8:abcd:1::/64"},
		{name: "ipv6 non-canonical /64", raw: "2001:0db8:abcd:0001::1/64", want: "2001:db8:abcd:1::/64"},
		{name: "ipv6 /128", raw: "2001:db8:abcd:1::1/128", want: "2001:db8:abcd:1::/64"},
		{name: "non-ip test label", raw: " src-1 ", want: "src-1"},
		{name: "non-ip host port", raw: "gateway:8080", want: "gateway:8080"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := NormalizeClientSource(tc.raw)
			require.Equal(t, tc.want, got)
			// Normalization must be idempotent so defensive re-normalization never mutates keys.
			require.Equal(t, got, NormalizeClientSource(got))
		})
	}

	require.Equal(t,
		NormalizeClientSource("2001:db8:abcd:1::1"),
		NormalizeClientSource("2001:db8:abcd:1:ffff:ffff:ffff:ffff"),
		"distinct hosts inside one /64 must share the same normalized source",
	)
	require.NotEqual(t,
		NormalizeClientSource("2001:db8:abcd:1::1"),
		NormalizeClientSource("2001:db8:abcd:2::1"),
		"hosts in different /64 prefixes must remain distinct",
	)
}
