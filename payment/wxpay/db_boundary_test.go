package wxpay

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestWxpayOnlyUsesCoreDBThroughSelector(t *testing.T) {
	t.Parallel()

	entries, err := os.ReadDir(".")
	require.NoError(t, err)

	for _, entry := range entries {
		name := entry.Name()
		if entry.IsDir() || !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
			continue
		}
		if name == "wxpay_db.go" {
			continue
		}

		source, err := os.ReadFile(filepath.Clean(name))
		require.NoError(t, err)
		require.NotContains(t, string(source), "core.DB", "%s must use selectWxpayDB instead of core.DB", name)
	}
}
