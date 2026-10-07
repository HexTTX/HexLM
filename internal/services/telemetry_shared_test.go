package services

import (
	"testing"
	"time"

	"hexlm/internal/kit"

	"github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"
	"github.com/stretchr/testify/require"
)

func TestTelemetryTypeCapIsSharedThroughRedis(t *testing.T) {
	server := miniredis.RunT(t)
	client := redis.NewClient(&redis.Options{Addr: server.Addr()})
	t.Cleanup(func() { _ = client.Close() })
	backend := kit.NewSharedBackend(kit.SharedOptions{Client: client, Shape: "multi"})
	t.Cleanup(backend.Close)
	now := time.Now()

	// Two instances admitting types for one line share the cap of two.
	require.True(t, admitSharedTelemetryType(backend, client, nil, "line", "open", 2, now))
	require.True(t, admitSharedTelemetryType(backend, client, nil, "line", "save", 2, now))
	require.False(t, admitSharedTelemetryType(backend, client, nil, "line", "export", 2, now), "a third type past the cap")
	require.True(t, admitSharedTelemetryType(backend, client, nil, "line", "open", 2, now), "a known type is renewed")
	require.True(t, admitSharedTelemetryType(backend, client, nil, "other-line", "export", 2, now), "lines have caps of their own")
	// Past the window the old types make room again.
	require.True(t, admitSharedTelemetryType(backend, client, nil, "line", "export", 2, now.Add(telemetryTypeWindow+time.Minute)))
}
