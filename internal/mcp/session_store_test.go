package mcp

import (
	"testing"
	"time"

	"hexlm/database/models"
	"hexlm/internal/termsession"

	"github.com/stretchr/testify/require"
)

// seedTerminalSessions puts sessions written in the shape of the admin sessions table into a fresh
// terminal session store, which becomes the default for the test, and returns the store.
func seedTerminalSessions(t *testing.T, sessions ...models.Session) *termsession.MemoryStore {
	t.Helper()
	store := termsession.NewMemoryStore()
	t.Cleanup(termsession.SetDefault(store))
	for _, s := range sessions {
		lastSeen := s.LastHeartbeatAt
		if lastSeen.IsZero() {
			lastSeen = time.Now()
		}
		_, err := store.Create(termsession.Session{
			SessionID: s.SessionID, AppID: s.AppID, EndUserID: s.UserID, ChainID: "chain-" + s.SessionID,
			CreatedAt: lastSeen, LastSeenAt: lastSeen, ExpiresAt: lastSeen.Add(24 * time.Hour), HardExpiresAt: lastSeen.Add(48 * time.Hour),
		}, 0, lastSeen)
		require.NoError(t, err)
	}
	return store
}

// requireSessionEnded asserts the store reports the session as ended early for reason, so the
// terminal is told why on its next request.
func requireSessionEnded(t *testing.T, store *termsession.MemoryStore, sessionID string, reason termsession.EndReason) {
	t.Helper()
	_, err := store.Get(sessionID, time.Now())
	var ended *termsession.EndedError
	require.ErrorAs(t, err, &ended)
	require.Equal(t, reason, ended.Reason)
}
