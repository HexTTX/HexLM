/******************************************************************************
 *  File: database/core/session_liveness_test.go
 *  Description: Unit tests for session_liveness module
 *
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-07-14
 *
 *  Dependencies: none
 *
 *  Notes:
 *    - (see code for details)
 *
 *  (c) 2026 Devin Bell. All rights reserved.
 ******************************************************************************/

package core

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"hexlm/config"
	"hexlm/database/models"

	"github.com/glebarez/sqlite"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func openSessionLivenessTestDB(t *testing.T) *gorm.DB {
	t.Helper()

	db, err := gorm.Open(sqlite.Open("file:session-liveness-"+strings.ReplaceAll(uuid.NewString(), "-", "")+"?mode=memory&cache=shared"), &gorm.Config{})
	require.NoError(t, err)
	t.Cleanup(func() {
		sqlDB, dbErr := db.DB()
		require.NoError(t, dbErr)
		require.NoError(t, sqlDB.Close())
	})
	return db
}

func useTerminalHeartbeatInterval(t *testing.T, seconds int) {
	t.Helper()
	previous := config.ConfigData
	t.Cleanup(func() { config.ConfigData = previous })
	config.ConfigData = config.DefaultConfig()
	config.ConfigData.TerminalSession.HeartbeatInterval = seconds
}

func TestCountLiveOnlineSessionsAndExpireStaleSessions(t *testing.T) {
	db := openSessionLivenessTestDB(t)
	require.NoError(t, db.AutoMigrate(&models.Session{}))
	useTerminalHeartbeatInterval(t, 60)

	now := time.Date(2026, 7, 14, 12, 0, 0, 0, time.UTC)
	sessions := []models.Session{
		{SessionID: "live", AppID: "app-a", UserID: "user-live", SessionToken: "token-live", Status: models.SessionStatusOnline, LastHeartbeatAt: now.Add(-90 * time.Second)},
		{SessionID: "stale", AppID: "app-a", UserID: "user-stale", SessionToken: "token-stale", Status: models.SessionStatusOnline, LastHeartbeatAt: now.Add(-121 * time.Second)},
		{SessionID: "other-line-live", AppID: "app-b", UserID: "user-other-live", SessionToken: "token-other-live", Status: models.SessionStatusOnline, LastHeartbeatAt: now.Add(-time.Minute)},
		{SessionID: "other-line-stale", AppID: "app-b", UserID: "user-other-stale", SessionToken: "token-other-stale", Status: models.SessionStatusOnline, LastHeartbeatAt: now.Add(-3 * time.Minute)},
	}
	require.NoError(t, db.Create(&sessions).Error)

	live, err := CountLiveOnlineSessions(db, now)
	require.NoError(t, err)
	require.EqualValues(t, 2, live)

	expired, err := ExpireStaleOnlineSessions(db, now)
	require.NoError(t, err)
	require.EqualValues(t, 2, expired)

	var offline int64
	require.NoError(t, db.Model(&models.Session{}).Where("status = ?", models.SessionStatusOffline).Count(&offline).Error)
	require.EqualValues(t, 2, offline)
}

func TestSessionLivenessFollowsTheConfiguredHeartbeatInterval(t *testing.T) {
	db := openSessionLivenessTestDB(t)
	require.NoError(t, db.AutoMigrate(&models.Session{}))
	useTerminalHeartbeatInterval(t, 300)

	now := time.Date(2026, 7, 14, 12, 0, 0, 0, time.UTC)
	require.NoError(t, db.Create(&[]models.Session{
		{SessionID: "slow-live", AppID: "app-a", UserID: "user-slow-live", SessionToken: "token-slow-live", Status: models.SessionStatusOnline, LastHeartbeatAt: now.Add(-9 * time.Minute)},
		{SessionID: "slow-stale", AppID: "app-a", UserID: "user-slow-stale", SessionToken: "token-slow-stale", Status: models.SessionStatusOnline, LastHeartbeatAt: now.Add(-11 * time.Minute)},
	}).Error)

	live, err := CountLiveOnlineSessions(db, now)
	require.NoError(t, err)
	require.EqualValues(t, 1, live)
	expired, err := ExpireStaleOnlineSessions(db, now)
	require.NoError(t, err)
	require.EqualValues(t, 1, expired)
}

func TestExpireStaleOnlineSessionsKeepsAdminSessionsOnline(t *testing.T) {
	db := openSessionLivenessTestDB(t)
	require.NoError(t, db.AutoMigrate(&models.App{}, &models.Session{}))

	now := time.Date(2026, 7, 15, 12, 0, 0, 0, time.UTC)
	adminSession := models.Session{
		SessionID:       "admin-session",
		AppID:           models.AdminConsoleAppID,
		UserID:          "admin-user",
		SessionToken:    "admin-token",
		Status:          models.SessionStatusOnline,
		LastHeartbeatAt: now.Add(-10 * time.Minute),
	}
	require.NoError(t, db.Create(&adminSession).Error)

	expired, err := ExpireStaleOnlineSessions(db, now)
	require.NoError(t, err)
	require.Zero(t, expired)

	var stored models.Session
	require.NoError(t, db.First(&stored, "session_id = ?", adminSession.SessionID).Error)
	require.Equal(t, models.SessionStatusOnline, stored.Status)
}

func TestExpireStaleOnlineSessionsProcessesFixedBatches(t *testing.T) {
	db := openSessionLivenessTestDB(t)
	require.NoError(t, db.AutoMigrate(&models.Session{}))
	useTerminalHeartbeatInterval(t, 60)

	now := time.Date(2026, 7, 16, 12, 0, 0, 0, time.UTC)
	app := models.App{AppID: "app-batch"}

	sessions := make([]models.Session, sessionLivenessBatchSize+1)
	for i := range sessions {
		sessions[i] = models.Session{
			SessionID:       fmt.Sprintf("session-batch-%03d", i),
			AppID:           app.AppID,
			UserID:          fmt.Sprintf("user-batch-%03d", i),
			SessionToken:    fmt.Sprintf("token-batch-%03d", i),
			Status:          models.SessionStatusOnline,
			LastHeartbeatAt: now.Add(-3 * time.Minute),
		}
	}
	require.NoError(t, db.Create(&sessions).Error)

	expired, err := ExpireStaleOnlineSessions(db, now)
	require.NoError(t, err)
	require.EqualValues(t, sessionLivenessBatchSize, expired)

	var online int64
	require.NoError(t, db.Model(&models.Session{}).Where("status = ?", models.SessionStatusOnline).Count(&online).Error)
	require.EqualValues(t, 1, online)

	expired, err = ExpireStaleOnlineSessions(db, now)
	require.NoError(t, err)
	require.EqualValues(t, 1, expired)
}

func TestSessionLivenessQueriesUseStatusHeartbeatIndex(t *testing.T) {
	db := openSessionLivenessTestDB(t)
	require.NoError(t, db.AutoMigrate(&models.Session{}))

	var plan []struct{ Detail string }
	require.NoError(t, db.Raw(
		"EXPLAIN QUERY PLAN SELECT session_id FROM sessions WHERE status = ? AND last_heartbeat_at <= ? ORDER BY last_heartbeat_at ASC LIMIT 100",
		models.SessionStatusOnline,
		time.Now(),
	).Scan(&plan).Error)

	details := make([]string, 0, len(plan))
	for _, row := range plan {
		details = append(details, row.Detail)
	}
	queryPlan := strings.Join(details, " ")
	require.Contains(t, queryPlan, "idx_sessions_status_heartbeat")
	require.NotContains(t, queryPlan, "USE TEMP B-TREE FOR ORDER BY")
}
