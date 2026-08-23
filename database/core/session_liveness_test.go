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

func TestCountLiveOnlineSessionsAndExpireStaleSessions(t *testing.T) {
	db := openSessionLivenessTestDB(t)
	require.NoError(t, db.AutoMigrate(&models.App{}, &models.Session{}))

	now := time.Date(2026, 7, 14, 12, 0, 0, 0, time.UTC)
	staticApp := models.App{AppID: "app-static", UserID: "owner", HeartbeatInterval: 60}
	adaptiveApp := models.App{AppID: "app-adaptive", UserID: "owner", HeartbeatInterval: 60, AdaptiveHeartbeat: true, MaxHeartbeat: 300}
	require.NoError(t, db.Create(&staticApp).Error)
	require.NoError(t, db.Create(&adaptiveApp).Error)

	sessions := []models.Session{
		{SessionID: "static-live", AppID: staticApp.AppID, UserID: "user-static-live", SessionToken: "token-static-live", Status: models.SessionStatusOnline, LastHeartbeatAt: now.Add(-90 * time.Second)},
		{SessionID: "static-stale", AppID: staticApp.AppID, UserID: "user-static-stale", SessionToken: "token-static-stale", Status: models.SessionStatusOnline, LastHeartbeatAt: now.Add(-121 * time.Second)},
		{SessionID: "adaptive-live", AppID: adaptiveApp.AppID, UserID: "user-adaptive-live", SessionToken: "token-adaptive-live", Status: models.SessionStatusOnline, LastHeartbeatAt: now.Add(-9 * time.Minute)},
		{SessionID: "adaptive-stale", AppID: adaptiveApp.AppID, UserID: "user-adaptive-stale", SessionToken: "token-adaptive-stale", Status: models.SessionStatusOnline, LastHeartbeatAt: now.Add(-11 * time.Minute)},
	}
	require.NoError(t, db.Create(&sessions).Error)

	live, err := CountLiveOnlineSessions(db, "sqlite", now)
	require.NoError(t, err)
	require.EqualValues(t, 2, live)

	expired, err := ExpireStaleOnlineSessions(db, "sqlite", now)
	require.NoError(t, err)
	require.EqualValues(t, 2, expired)

	var offline int64
	require.NoError(t, db.Model(&models.Session{}).Where("status = ?", models.SessionStatusOffline).Count(&offline).Error)
	require.EqualValues(t, 2, offline)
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

	expired, err := ExpireStaleOnlineSessions(db, "sqlite", now)
	require.NoError(t, err)
	require.Zero(t, expired)

	var stored models.Session
	require.NoError(t, db.First(&stored, "session_id = ?", adminSession.SessionID).Error)
	require.Equal(t, models.SessionStatusOnline, stored.Status)
}

func TestLiveOnlineSessionQueryUsesPostgresDialect(t *testing.T) {
	db := openSessionLivenessTestDB(t)
	require.NoError(t, db.AutoMigrate(&models.App{}, &models.Session{}))

	query, err := liveOnlineSessionQuery(db, "postgres", time.Date(2026, 7, 15, 0, 0, 0, 0, time.UTC))
	require.NoError(t, err)

	sql := query.ToSQL(func(tx *gorm.DB) *gorm.DB { return tx.Find(&[]models.Session{}) })
	require.Contains(t, sql, "apps.adaptive_heartbeat = TRUE")
	require.Contains(t, sql, "INTERVAL '1 second'")
	require.NotContains(t, sql, "julianday")
}

func TestExpireStaleOnlineSessionsProcessesFixedBatches(t *testing.T) {
	db := openSessionLivenessTestDB(t)
	require.NoError(t, db.AutoMigrate(&models.App{}, &models.Session{}))

	now := time.Date(2026, 7, 16, 12, 0, 0, 0, time.UTC)
	app := models.App{AppID: "app-batch", UserID: "owner", HeartbeatInterval: 60}
	require.NoError(t, db.Create(&app).Error)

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

	expired, err := ExpireStaleOnlineSessions(db, "sqlite", now)
	require.NoError(t, err)
	require.EqualValues(t, sessionLivenessBatchSize, expired)

	var online int64
	require.NoError(t, db.Model(&models.Session{}).Where("status = ?", models.SessionStatusOnline).Count(&online).Error)
	require.EqualValues(t, 1, online)

	expired, err = ExpireStaleOnlineSessions(db, "sqlite", now)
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
