/******************************************************************************
 *  File: internal/services/heartbeat_write_back_h12_test.go
 *  Description: Unit tests for heartbeat_write_back_h12 module
 *  
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-08-23
 *  
 *  Dependencies: none
 *  
 *  Notes:
 *    - (see code for details)
 *  
 *  (c) 2026 Devin Bell. All rights reserved.
 ******************************************************************************/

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
	buffer.mu.Unlock()
	write, ok := buffer.next()
	require.True(t, ok)
	discardDeferredHeartbeatPersistence(session.SessionToken)
	require.Equal(t, heartbeatWriteBackResultCancelled, buffer.flush(write))
}
