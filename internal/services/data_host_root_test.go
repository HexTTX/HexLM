package services

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"hexlm/internal/kit"

	"github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"
	"github.com/stretchr/testify/require"
)

func TestDataHostStopsOnAnInstanceWithADirectoryOfItsOwn(t *testing.T) {
	t.Cleanup(func() { dataHostRootSplit.Store(false) })
	ctx := context.Background()

	// Without Redis there is nothing to compare with.
	memory := kit.NewSharedBackend(kit.SharedOptions{Shape: "single"})
	t.Cleanup(memory.Close)
	check, err := CheckDataHostRoot(ctx, memory, filepath.Join(t.TempDir(), "alone"))
	require.NoError(t, err)
	require.False(t, check.Split)

	server := miniredis.RunT(t)
	client := redis.NewClient(&redis.Options{Addr: server.Addr()})
	t.Cleanup(func() { _ = client.Close() })
	backend := kit.NewSharedBackend(kit.SharedOptions{Client: client, Shape: "multi"})
	t.Cleanup(backend.Close)

	// Two instances on the same directory agree.
	_, s, shared := setupDataHostTest(t)
	first, err := CheckDataHostRoot(ctx, backend, shared)
	require.NoError(t, err)
	require.False(t, first.Split)
	second, err := CheckDataHostRoot(ctx, backend, shared)
	require.NoError(t, err)
	require.False(t, second.Split)
	require.Equal(t, first.LocalID, second.LocalID)
	marker, err := os.ReadFile(filepath.Join(shared, dataHostRootMarker))
	require.NoError(t, err)
	require.Contains(t, string(marker), first.LocalID)

	now := time.Now()
	_, err = s.SaveQuota(dataHostTestLine, 1<<20, "owner", now)
	require.NoError(t, err)
	address, err := s.Presign(dataHostTestLine, "alice", "saves/slot1.dat", true, 5, now)
	require.NoError(t, err)

	// One with a directory of its own stops data hosting, including addresses signed before.
	own, err := CheckDataHostRoot(ctx, backend, filepath.Join(t.TempDir(), "own"))
	require.NoError(t, err)
	require.True(t, own.Split)
	require.Equal(t, first.LocalID, own.SharedID)
	_, err = s.Presign(dataHostTestLine, "alice", "saves/slot1.dat", true, 5, now)
	require.ErrorIs(t, err, ErrDataHostStopped)
	_, err = s.Upload(tokenOf(t, address), 5, nil, now)
	require.ErrorIs(t, err, ErrDataHostStopped)

	// Redis losing the id, say after a fallback, takes the next instance's marker again.
	server.FlushAll()
	again, err := CheckDataHostRoot(ctx, backend, shared)
	require.NoError(t, err)
	require.False(t, again.Split)
	require.Equal(t, first.LocalID, again.SharedID)
	_, err = s.Presign(dataHostTestLine, "alice", "saves/slot1.dat", true, 5, now)
	require.NoError(t, err)
}
