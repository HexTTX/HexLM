package config

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestGetDataHostLimitsClampsFallbacksToPreserveOrdering(t *testing.T) {
	preserveConfigGlobals(t)

	// When max_user_bytes is smaller than the default 10 MiB file limit, omitted max_file_bytes
	// must clamp down to max_user_bytes instead of exceeding it.
	cfg := DefaultConfig()
	cfg.DataHost.MaxUserBytes = 2 << 20
	cfg.DataHost.MaxFileBytes = 0
	cfg.DataHost.MaxLineBytes = 0
	SetCurrent(cfg)

	limits := GetDataHostLimits()
	require.Equal(t, int64(2<<20), limits.MaxUserBytes)
	require.Equal(t, int64(2<<20), limits.MaxFileBytes)
	require.LessOrEqual(t, limits.MaxFileBytes, limits.MaxUserBytes)
	require.LessOrEqual(t, limits.MaxUserBytes, limits.MaxLineBytes)

	// When max_user_bytes exceeds the default 2 GiB line limit, omitted max_line_bytes
	// must clamp up to max_user_bytes instead of falling below it.
	cfg = DefaultConfig()
	cfg.DataHost.MaxUserBytes = 4 << 30
	cfg.DataHost.MaxFileBytes = 0
	cfg.DataHost.MaxLineBytes = 0
	SetCurrent(cfg)

	limits = GetDataHostLimits()
	require.Equal(t, int64(4<<30), limits.MaxUserBytes)
	require.Equal(t, int64(DefaultDataHostMaxFileBytes), limits.MaxFileBytes)
	require.Equal(t, int64(4<<30), limits.MaxLineBytes)
	require.LessOrEqual(t, limits.MaxFileBytes, limits.MaxUserBytes)
	require.LessOrEqual(t, limits.MaxUserBytes, limits.MaxLineBytes)
}
