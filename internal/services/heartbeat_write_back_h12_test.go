package services

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"hexlm/database/models"
)

func TestDiscardDeferredHeartbeatPersistenceCancelsDequeuedWrite(t *testing.T) {
	db := setupSessionServiceTestDB(t)
	session := models.Session{SessionID: "discard-dequeued", SessionToken: "discard-token", Status: models.SessionStatusOnline}
	require.NoError(t, db.Create(&session).Error)
	buffer := &globalHeartbeatWriteBack
	buffer.mu.Lock()
	buffer.pending = map[string]pendingHeartbeatWrite{
		session.SessionID: {db: db, sessionID: session.SessionID, token: session.SessionToken, at: time.Now().UTC()},
	}
	write, ok := buffer.next()
	buffer.mu.Unlock()
	require.True(t, ok)
	discardDeferredHeartbeatPersistence(session.SessionToken)
	require.Equal(t, heartbeatWriteBackResultCancelled, buffer.flush(write))
}
