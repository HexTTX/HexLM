package api

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestApiHandlersDoNotDirectlyReferenceCoreDB(t *testing.T) {
	t.Parallel()

	entries, err := os.ReadDir(".")
	require.NoError(t, err)

	for _, entry := range entries {
		name := entry.Name()
		if entry.IsDir() || !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
			continue
		}

		source, err := os.ReadFile(filepath.Clean(name))
		require.NoError(t, err)
		require.NotContains(t, string(source), "core.DB", "%s must not directly reference core.DB", name)
	}
}

func TestApiHandlersDoNotUseNoArgServiceConstructors(t *testing.T) {
	t.Parallel()

	entries, err := os.ReadDir(".")
	require.NoError(t, err)

	for _, entry := range entries {
		name := entry.Name()
		if entry.IsDir() || !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
			continue
		}

		source, err := os.ReadFile(filepath.Clean(name))
		require.NoError(t, err)
		require.NotRegexp(t, `services\.New[A-Za-z0-9]+Service\(\)`, string(source), "%s must use serviceProvider() instead of no-arg service constructors", name)
	}
}
