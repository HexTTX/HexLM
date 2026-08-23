/******************************************************************************
 *  File: internal/services/heartbeat_diagnostics_integration_test.go
 *  Description: Unit tests for heartbeat_diagnostics_integration module
 *  
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-07-16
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
	"errors"
	"testing"
	"time"

	"hexlm/database/core"
	"hexlm/database/models"
	"hexlm/internal/kit"

	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

type heartbeatFailingCache struct{}

func (heartbeatFailingCache) Get(string) (string, error) { return "", errors.New("cache miss") }
func (heartbeatFailingCache) Set(string, string, time.Duration) error {
	return errors.New("cache write failed")
}
func (heartbeatFailingCache) Delete(string) error { return nil }

func TestProcessHeartbeatRecordsCacheRefreshAndPersistenceFailures(t *testing.T) {
	db := setupSessionServiceTestDB(t)
	service := NewSessionService(db)
	app, user, session := heartbeatDiagnosticFixtures(t, db, "cache-persistence")
	core.Cache = heartbeatFailingCache{}

	before := kit.GetHeartbeatDiagnosticsSnapshot()
	_, err := service.ProcessHeartbeat(app, session, user, "127.0.0.1", time.Now())
	require.NoError(t, err)
	afterCacheFailure := kit.GetHeartbeatDiagnosticsSnapshot()
	require.EqualValues(t, 1, afterCacheFailure.ByReason[kit.HeartbeatDiagnosticReasonHandlerCacheRefreshError]-before.ByReason[kit.HeartbeatDiagnosticReasonHandlerCacheRefreshError])

	require.NoError(t, db.Migrator().DropTable(&models.Session{}))
	_, err = service.ProcessHeartbeat(app, session, user, "127.0.0.1", time.Now().Add(time.Minute))
	require.NoError(t, err)
	afterPersistenceFailure := kit.GetHeartbeatDiagnosticsSnapshot()
	require.EqualValues(t, 1, afterPersistenceFailure.ByReason[kit.HeartbeatDiagnosticReasonHandlerPersistenceError]-afterCacheFailure.ByReason[kit.HeartbeatDiagnosticReasonHandlerPersistenceError])
}

func TestProcessHeartbeatRecordsPersistenceDeferred(t *testing.T) {
	db := setupSessionServiceTestDB(t)
	service := NewSessionService(db)
	app, user, session := heartbeatDiagnosticFixtures(t, db, "deferred")

	release, acquired := kit.TryAcquireSQLiteWriteAdmission()
	require.True(t, acquired)
	defer release()

	before := kit.GetHeartbeatDiagnosticsSnapshot()
	_, err := service.ProcessHeartbeat(app, session, user, "127.0.0.1", time.Now())
	require.NoError(t, err)
	after := kit.GetHeartbeatDiagnosticsSnapshot()
	require.EqualValues(t, 1, after.ByReason[kit.HeartbeatDiagnosticReasonHandlerPersistenceDeferred]-before.ByReason[kit.HeartbeatDiagnosticReasonHandlerPersistenceDeferred])
}

func heartbeatDiagnosticFixtures(t *testing.T, db *gorm.DB, suffix string) (*models.App, *models.LicenseUser, *models.Session) {
	t.Helper()
	now := time.Now().Add(-time.Minute)
	app := &models.App{AppID: "heartbeat-diagnostic-" + suffix, BillingMode: "points", HeartbeatInterval: 60}
	user := &models.LicenseUser{UserID: "heartbeat-user-" + suffix, AppID: app.AppID, Username: "heartbeat", Status: models.UserStatusActive, BalancePoints: 1}
	session := &models.Session{SessionID: "heartbeat-session-" + suffix, AppID: app.AppID, UserID: user.UserID, SessionToken: "heartbeat-token-" + suffix, Status: models.SessionStatusOnline, LastHeartbeatAt: now}
	require.NoError(t, db.Create(user).Error)
	require.NoError(t, db.Create(session).Error)
	return app, user, session
}
