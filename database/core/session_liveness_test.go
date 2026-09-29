package core

import (
	"testing"
	"time"

	"hexlm/config"
	"hexlm/internal/termsession"

	"github.com/stretchr/testify/require"
)

func useTerminalHeartbeatInterval(t *testing.T, seconds int) {
	t.Helper()
	previous := config.ConfigData
	config.ConfigData = config.DefaultConfig()
	config.ConfigData.TerminalSession.HeartbeatInterval = seconds
	t.Cleanup(func() { config.ConfigData = previous })
}

func TestSessionOnlineCutoffIsTwoHeartbeats(t *testing.T) {
	useTerminalHeartbeatInterval(t, 90)
	now := time.Date(2026, 9, 29, 12, 0, 0, 0, time.UTC)
	require.Equal(t, now.Add(-3*time.Minute), SessionOnlineCutoff(now))
}

func TestCountOnlineTerminalSessionsCountsRecentHeartbeatsOnly(t *testing.T) {
	useTerminalHeartbeatInterval(t, 120)
	store := termsession.NewMemoryStore()
	t.Cleanup(termsession.SetDefault(store))
	now := time.Date(2026, 9, 29, 12, 0, 0, 0, time.UTC)
	for i, seen := range []time.Duration{time.Minute, 3 * time.Minute, 5 * time.Minute} {
		id := string(rune('a' + i))
		_, err := store.Create(termsession.Session{
			SessionID: id, AppID: "line", EndUserID: "user-" + id, CreatedAt: now.Add(-seen), LastSeenAt: now.Add(-seen),
			ExpiresAt: now.Add(time.Minute), HardExpiresAt: now.Add(time.Hour),
		}, 0, now)
		require.NoError(t, err)
	}
	require.EqualValues(t, 2, CountOnlineTerminalSessions(now), "only heartbeats inside two intervals count")
}
