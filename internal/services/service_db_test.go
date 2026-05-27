package services

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestCoreDBReferenceOnlyInServiceDBSelector(t *testing.T) {
	entries, err := os.ReadDir(".")
	require.NoError(t, err)

	for _, entry := range entries {
		name := entry.Name()
		if entry.IsDir() || !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
			continue
		}

		source, err := os.ReadFile(filepath.Clean(name))
		require.NoError(t, err)

		if name == "service_db.go" {
			require.Contains(t, string(source), "core.DB")
			continue
		}

		require.NotContains(t, string(source), "core.DB", "%s must not directly reference core.DB", name)
	}
}
