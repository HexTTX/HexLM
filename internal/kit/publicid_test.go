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
