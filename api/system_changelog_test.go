package api

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestNormalizeChangelogLatestTagKeepsOnlyFirstLatest(t *testing.T) {
	items := []changelogFileItem{
		{Version: "3.4.5", Tag: "latest"},
		{Version: "3.4.4", Tag: "latest"},
		{Version: "3.4.3", Tag: "beta"},
	}

	normalizeChangelogLatestTag(items)

	require.Equal(t, "latest", items[0].Tag)
	require.Equal(t, "stable", items[1].Tag)
	require.Equal(t, "beta", items[2].Tag)
}
