package kit

import (
	"regexp"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestNewDevFriendlyIDFormat(t *testing.T) {
	shape := regexp.MustCompile(`^vr-[1-9A-HJ-NP-Za-km-z]{4}-[1-9A-HJ-NP-Za-km-z]{4}$`)
	seen := make(map[string]bool)
	for range 2000 {
		id := NewDevFriendlyID("vr")
		require.Regexp(t, shape, id)
		require.False(t, seen[id], "identifiers repeat")
		seen[id] = true
	}
}

func TestNewProtocolIDFormat(t *testing.T) {
	shape := regexp.MustCompile(`^pu[1-9A-HJ-NP-Za-km-z]{16}$`)
	seen := make(map[string]bool)
	for range 2000 {
		id := NewProtocolID("pu")
		require.Regexp(t, shape, id)
		require.False(t, seen[id], "identifiers repeat")
		seen[id] = true
	}
}

func TestDisplayCodeOfIsStableBase58(t *testing.T) {
	id := NewProtocolID("pu")
	code := DisplayCodeOf(id)
	require.Regexp(t, `^[1-9A-HJ-NP-Za-km-z]{8}$`, code)
	require.Equal(t, code, DisplayCodeOf(id))
	require.NotEqual(t, code, DisplayCodeOf(id+"x"))
}
