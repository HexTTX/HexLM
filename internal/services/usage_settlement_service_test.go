/******************************************************************************
 *  File: internal/services/usage_settlement_service_test.go
 *  Description: Unit tests for usage_settlement_service module
 *  
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-07-07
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

	"hexlm/database/models"

	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func setupUsageSettlementTestDB(t *testing.T) *gorm.DB {
	t.Helper()

	db, err := gorm.Open(sqlite.Open("file:"+t.Name()+"?mode=memory&cache=shared"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&models.App{}, &models.LicenseUser{}, &models.Session{}, &models.BalanceLog{}))
	return db
}

func TestUsageSettlementServiceSettlesUnsettledTimeUsage(t *testing.T) {
	db := setupUsageSettlementTestDB(t)
	service := NewUsageSettlementService(db)
	now := time.Date(2026, 5, 6, 10, 0, 0, 0, time.UTC)
	app := &models.App{AppID: "app-usage-settle", BillingMode: "time"}
	user := &models.LicenseUser{UserID: "user-usage-settle", AppID: app.AppID, Username: "settle_user", Status: models.UserStatusActive, BalanceTime: 10}
	session := &models.Session{
		SessionID:       "session-usage-settle",
		AppID:           app.AppID,
		UserID:          user.UserID,
		SessionToken:    "token-usage-settle",
		Status:          models.SessionStatusOnline,
		LastHeartbeatAt: now,
		LastSettledAt:   now.Add(-3 * time.Minute),
	}
	require.NoError(t, db.Create(user).Error)
	require.NoError(t, db.Create(session).Error)

	result, err := service.SettleTimeUsage(app, session, user, now)
	require.NoError(t, err)
	require.Equal(t, 3, result.DeductedTime)
	require.Equal(t, 7, result.BalanceTime)
	require.True(t, result.SettledUntil.Equal(now))
	require.Equal(t, 7, user.BalanceTime)
	require.Equal(t, models.UserStatusActive, user.Status)
	require.True(t, session.LastSettledAt.Equal(now))

	var storedUser models.LicenseUser
	require.NoError(t, db.Where("user_id = ?", user.UserID).First(&storedUser).Error)
	require.Equal(t, 7, storedUser.BalanceTime)
	require.Equal(t, models.UserStatusActive, storedUser.Status)

	var storedSession models.Session
	require.NoError(t, db.Where("session_id = ?", session.SessionID).First(&storedSession).Error)
	require.True(t, storedSession.LastSettledAt.Equal(now))

	var balanceLog models.BalanceLog
	require.NoError(t, db.Where("related_type = ? AND related_id = ?", "usage_settlement", session.SessionID).First(&balanceLog).Error)
	require.Equal(t, models.BalanceLogTypeDeduct, balanceLog.Type)
	require.Equal(t, -3, balanceLog.TimeChange)
	require.Equal(t, 10, balanceLog.BeforeTime)
	require.Equal(t, 7, balanceLog.AfterTime)
	require.Equal(t, user.UserID, balanceLog.LicenseUserID)
}

func TestUsageSettlementServiceRejectsSingleSessionOwnershipMismatch(t *testing.T) {
	db := setupUsageSettlementTestDB(t)
	service := NewUsageSettlementService(db)
	now := time.Date(2026, 5, 6, 10, 0, 0, 0, time.UTC)
	app := &models.App{AppID: "app-usage-owner-single", BillingMode: "time"}
	user := &models.LicenseUser{UserID: "user-usage-owner-single", AppID: app.AppID, Username: "owner_single", Status: models.UserStatusActive, BalanceTime: 10}
	stored := &models.Session{SessionID: "session-usage-owner-single", AppID: "other-app", UserID: "other-user", SessionToken: "token-owner-single", Status: models.SessionStatusOnline, LastHeartbeatAt: now, LastSettledAt: now.Add(-3 * time.Minute)}
	require.NoError(t, db.Create(user).Error)
	require.NoError(t, db.Create(stored).Error)

	_, err := service.SettleTimeUsage(app, &models.Session{SessionID: stored.SessionID, AppID: app.AppID, UserID: user.UserID}, user, now)
	require.Error(t, err)
	var unchanged models.Session
	require.NoError(t, db.First(&unchanged, "session_id = ?", stored.SessionID).Error)
	require.True(t, unchanged.LastSettledAt.Before(now))
	var balance int
	require.NoError(t, db.Model(&models.LicenseUser{}).Where("user_id = ? AND app_id = ?", user.UserID, app.AppID).Pluck("balance_time", &balance).Error)
	require.Equal(t, 10, balance)
}

func TestUsageSettlementServiceRejectsGroupedSessionOwnershipMismatch(t *testing.T) {
	db := setupUsageSettlementTestDB(t)
	service := NewUsageSettlementService(db)
	now := time.Date(2026, 5, 6, 10, 0, 0, 0, time.UTC)
	app := &models.App{AppID: "app-usage-owner-group", BillingMode: "time"}
	user := &models.LicenseUser{UserID: "user-usage-owner-group", AppID: app.AppID, Username: "owner_group", Status: models.UserStatusActive, BalanceTime: 10}
	stored := &models.Session{SessionID: "session-usage-owner-group", AppID: "other-app", UserID: "other-user", SessionToken: "token-owner-group", Status: models.SessionStatusOnline, LastHeartbeatAt: now, LastSettledAt: now.Add(-3 * time.Minute)}
	require.NoError(t, db.Create(user).Error)
	require.NoError(t, db.Create(stored).Error)

	_, err := service.SettleTimeUsageGroupWithTrigger(app, []*models.Session{{SessionID: stored.SessionID, AppID: app.AppID, UserID: user.UserID}}, user, now, "test")
	require.NoError(t, err)
	var unchanged models.Session
	require.NoError(t, db.First(&unchanged, "session_id = ?", stored.SessionID).Error)
	require.True(t, unchanged.LastSettledAt.Before(now))
	var balance int
	require.NoError(t, db.Model(&models.LicenseUser{}).Where("user_id = ? AND app_id = ?", user.UserID, app.AppID).Pluck("balance_time", &balance).Error)
	require.Equal(t, 10, balance)
}

func TestUsageSettlementServiceAdvancesPermanentUserCursorWithoutDeduction(t *testing.T) {
	db := setupUsageSettlementTestDB(t)
	service := NewUsageSettlementService(db)
	now := time.Date(2026, 5, 6, 10, 0, 0, 0, time.UTC)
	app := &models.App{AppID: "app-usage-permanent", BillingMode: "time"}
	user := &models.LicenseUser{UserID: "user-usage-permanent", AppID: app.AppID, Username: "permanent_usage", Status: models.UserStatusActive, IsPermanent: true}
	session := &models.Session{SessionID: "session-usage-permanent", AppID: app.AppID, UserID: user.UserID, SessionToken: "token-usage-permanent", Status: models.SessionStatusOnline, LastHeartbeatAt: now, LastSettledAt: now.Add(-3 * time.Minute)}
	require.NoError(t, db.Create(user).Error)
	require.NoError(t, db.Create(session).Error)

	result, err := service.SettleTimeUsage(app, session, user, now)
	require.NoError(t, err)
	require.Zero(t, result.DeductedTime)
	require.Equal(t, 0, result.BalanceTime)
	require.True(t, session.LastSettledAt.Equal(now))

	var balanceLogCount int64
	require.NoError(t, db.Model(&models.BalanceLog{}).Count(&balanceLogCount).Error)
	require.Zero(t, balanceLogCount)
}

func TestUsageSettlementServiceInitializesNullCursorWithOwnershipAndUserLock(t *testing.T) {
	db := setupUsageSettlementTestDB(t)
	service := NewUsageSettlementService(db)
	now := time.Date(2026, 5, 6, 10, 0, 0, 0, time.UTC)
	app := &models.App{AppID: "app-usage-null-cursor", BillingMode: "time"}
	user := &models.LicenseUser{UserID: "user-usage-null-cursor", AppID: app.AppID, Username: "null_cursor", Status: models.UserStatusActive, BalanceTime: 10}
	require.NoError(t, db.Create(user).Error)
	require.NoError(t, db.Exec("INSERT INTO sessions (session_id, app_id, user_id, session_token, last_heartbeat_at, last_settled_at, status, created_at, updated_at) VALUES (?, ?, ?, ?, ?, NULL, ?, ?, ?)",
		"session-usage-null-cursor", app.AppID, user.UserID, "token-usage-null-cursor", now, models.SessionStatusOnline, now, now).Error)

	result, err := service.SettleTimeUsage(app, &models.Session{SessionID: "session-usage-null-cursor", AppID: app.AppID, UserID: user.UserID}, user, now)
	require.NoError(t, err)
	require.Zero(t, result.DeductedTime)
	require.Equal(t, 10, result.BalanceTime)
	var stored models.Session
	require.NoError(t, db.First(&stored, "session_id = ?", "session-usage-null-cursor").Error)
	require.True(t, stored.LastSettledAt.Equal(now))
}

func TestUsageSettlementServiceAggregatesSameUserSessions(t *testing.T) {
	db := setupUsageSettlementTestDB(t)
	service := NewUsageSettlementService(db)
	now := time.Date(2026, 5, 6, 10, 0, 0, 0, time.UTC)
	app := &models.App{AppID: "app-usage-group", BillingMode: "time"}
	user := &models.LicenseUser{UserID: "user-usage-group", AppID: app.AppID, Username: "group_user", Status: models.UserStatusActive, BalanceTime: 10}
	sessionA := &models.Session{
		SessionID:       "session-usage-group-a",
		AppID:           app.AppID,
		UserID:          user.UserID,
		SessionToken:    "token-usage-group-a",
		Status:          models.SessionStatusOnline,
		LastHeartbeatAt: now,
		LastSettledAt:   now.Add(-3 * time.Minute),
	}
	sessionB := &models.Session{
		SessionID:       "session-usage-group-b",
		AppID:           app.AppID,
		UserID:          user.UserID,
		SessionToken:    "token-usage-group-b",
		Status:          models.SessionStatusOnline,
		LastHeartbeatAt: now,
		LastSettledAt:   now.Add(-2 * time.Minute),
	}
	require.NoError(t, db.Create(user).Error)
	require.NoError(t, db.Create(&[]models.Session{*sessionA, *sessionB}).Error)

	result, err := service.SettleTimeUsageGroupWithTrigger(app, []*models.Session{sessionA, sessionB}, user, now, "scheduler")
	require.NoError(t, err)
	require.Equal(t, 5, result.DeductedTime)
	require.Equal(t, 5, result.BalanceTime)
	require.Equal(t, 2, result.SettledSessions)
	require.Equal(t, 5, user.BalanceTime)
	require.True(t, sessionA.LastSettledAt.Equal(now))
	require.True(t, sessionB.LastSettledAt.Equal(now))

	var storedUser models.LicenseUser
	require.NoError(t, db.Where("user_id = ?", user.UserID).First(&storedUser).Error)
	require.Equal(t, 5, storedUser.BalanceTime)

	var settledCount int64
	require.NoError(t, db.Model(&models.Session{}).
		Where("user_id = ? AND last_settled_at = ?", user.UserID, now).
		Count(&settledCount).Error)
	require.Equal(t, int64(2), settledCount)

	var balanceLogs []models.BalanceLog
	require.NoError(t, db.Where("related_type = ? AND related_id = ?", "usage_settlement_group", user.UserID).Find(&balanceLogs).Error)
	require.Len(t, balanceLogs, 1)
	require.Equal(t, -5, balanceLogs[0].TimeChange)
	require.Equal(t, 10, balanceLogs[0].BeforeTime)
	require.Equal(t, 5, balanceLogs[0].AfterTime)
}

func TestUsageSettlementServiceDoesNotRefreshLostGroupCursorCAS(t *testing.T) {
	db := setupUsageSettlementTestDB(t)
	service := NewUsageSettlementService(db)
	now := time.Date(2026, 5, 6, 10, 0, 0, 0, time.UTC)
	app := &models.App{AppID: "app-usage-group-conflict", BillingMode: "time"}
	user := &models.LicenseUser{UserID: "user-usage-group-conflict", AppID: app.AppID, Username: "group_conflict_user", Status: models.UserStatusActive, BalanceTime: 10}
	sessionA := &models.Session{
		SessionID:       "session-usage-group-conflict-a",
		AppID:           app.AppID,
		UserID:          user.UserID,
		SessionToken:    "token-usage-group-conflict-a",
		Status:          models.SessionStatusOnline,
		LastHeartbeatAt: now,
		LastSettledAt:   now.Add(-3 * time.Minute),
	}
	sessionB := &models.Session{
		SessionID:       "session-usage-group-conflict-b",
		AppID:           app.AppID,
		UserID:          user.UserID,
		SessionToken:    "token-usage-group-conflict-b",
		Status:          models.SessionStatusOnline,
		LastHeartbeatAt: now,
		LastSettledAt:   now.Add(-2 * time.Minute),
	}
	require.NoError(t, db.Create(user).Error)
	require.NoError(t, db.Create(&[]models.Session{*sessionA, *sessionB}).Error)

	conflicted := false
	callbackName := "usage_settlement_group_cursor_conflict"
	require.NoError(t, db.Callback().Update().Before("gorm:update").Register(callbackName, func(tx *gorm.DB) {
		if conflicted || tx.Statement.Table != "sessions" {
			return
		}
		conflicted = true
		require.NoError(t, tx.Exec("UPDATE sessions SET last_settled_at = ? WHERE session_id = ?", now, sessionB.SessionID).Error)
	}))
	t.Cleanup(func() { require.NoError(t, db.Callback().Update().Remove(callbackName)) })

	result, err := service.SettleTimeUsageGroupWithTrigger(app, []*models.Session{sessionA, sessionB}, user, now, "scheduler")
	require.NoError(t, err)
	require.Equal(t, 3, result.DeductedTime)
	require.Equal(t, 1, result.SettledSessions)
	require.True(t, sessionA.LastSettledAt.Equal(now))
	require.True(t, sessionB.LastSettledAt.Equal(now.Add(-2*time.Minute)))

	var storedUser models.LicenseUser
	require.NoError(t, db.Where("user_id = ?", user.UserID).First(&storedUser).Error)
	require.Equal(t, 7, storedUser.BalanceTime)
}

func TestUsageSettlementServiceRefreshesStateAfterLostCursorCAS(t *testing.T) {
	db := setupUsageSettlementTestDB(t)
	service := NewUsageSettlementService(db)
	now := time.Date(2026, 5, 6, 10, 0, 0, 0, time.UTC)
	cursor := now.Add(-3 * time.Minute)
	app := &models.App{AppID: "app-usage-single-conflict", BillingMode: "time"}
	user := &models.LicenseUser{UserID: "user-usage-single-conflict", AppID: app.AppID, Username: "single_conflict_user", Status: models.UserStatusActive, BalanceTime: 10}
	session := &models.Session{
		SessionID:       "session-usage-single-conflict",
		AppID:           app.AppID,
		UserID:          user.UserID,
		SessionToken:    "token-usage-single-conflict",
		Status:          models.SessionStatusOnline,
		LastHeartbeatAt: now,
		LastSettledAt:   cursor,
	}
	require.NoError(t, db.Create(user).Error)
	require.NoError(t, db.Create(session).Error)

	conflicted := false
	callbackName := "usage_settlement_single_cursor_conflict"
	require.NoError(t, db.Callback().Update().Before("gorm:update").Register(callbackName, func(tx *gorm.DB) {
		if conflicted || tx.Statement.Table != "sessions" {
			return
		}
		conflicted = true
		require.NoError(t, tx.Exec("UPDATE sessions SET last_settled_at = ?, status = ? WHERE session_id = ?", now, models.SessionStatusOffline, session.SessionID).Error)
		require.NoError(t, tx.Exec("UPDATE license_users SET balance_time = ? WHERE user_id = ? AND app_id = ?", 7, user.UserID, app.AppID).Error)
	}))
	t.Cleanup(func() { require.NoError(t, db.Callback().Update().Remove(callbackName)) })

	result, err := service.SettleTimeUsageWithTrigger(app, session, user, now, "scheduler")
	require.NoError(t, err)
	require.Zero(t, result.DeductedTime)
	require.Equal(t, 7, result.BalanceTime)
	require.Equal(t, 7, user.BalanceTime)
	require.Equal(t, models.SessionStatusOffline, session.Status)
	require.True(t, result.SettledUntil.Equal(now))
	require.True(t, session.LastSettledAt.Equal(now))
}

func TestGroupSettlementCursorUpdatesBatchesSameCursorAndTarget(t *testing.T) {
	cursor := time.Date(2026, 5, 6, 9, 57, 0, 0, time.UTC)
	settledUntil := time.Date(2026, 5, 6, 10, 0, 0, 0, time.UTC)

	batches := groupSettlementCursorUpdates([]settlementCursorUpdate{
		{SessionID: "session-a", Cursor: cursor, SettledUntil: settledUntil, Elapsed: 3},
		{SessionID: "session-b", Cursor: cursor, SettledUntil: settledUntil, Elapsed: 3},
		{SessionID: "session-c", Cursor: cursor.Add(time.Minute), SettledUntil: settledUntil, Elapsed: 2},
	})

	require.Len(t, batches, 2)
	require.ElementsMatch(t, []string{"session-a", "session-b"}, batches[0].SessionIDs)
	require.Equal(t, cursor, batches[0].Cursor)
	require.Equal(t, settledUntil, batches[0].SettledUntil)
	require.Equal(t, 3, batches[0].Elapsed)
	require.ElementsMatch(t, []string{"session-c"}, batches[1].SessionIDs)
	require.Equal(t, 2, batches[1].Elapsed)
}

func TestUsageSettlementServiceExpiresUserWhenBalanceDrained(t *testing.T) {
	db := setupUsageSettlementTestDB(t)
	service := NewUsageSettlementService(db)
	now := time.Date(2026, 5, 6, 10, 0, 0, 0, time.UTC)
	app := &models.App{AppID: "app-usage-expire", BillingMode: "time"}
	user := &models.LicenseUser{UserID: "user-usage-expire", AppID: app.AppID, Username: "expire_user", Status: models.UserStatusActive, BalanceTime: 2}
	session := &models.Session{
		SessionID:       "session-usage-expire",
		AppID:           app.AppID,
		UserID:          user.UserID,
		SessionToken:    "token-usage-expire",
		Status:          models.SessionStatusOnline,
		LastHeartbeatAt: now,
		LastSettledAt:   now.Add(-5 * time.Minute),
	}
	require.NoError(t, db.Create(user).Error)
	require.NoError(t, db.Create(session).Error)

	result, err := service.SettleTimeUsage(app, session, user, now)
	require.NoError(t, err)
	require.Equal(t, 2, result.DeductedTime)
	require.Equal(t, 0, result.BalanceTime)
	require.Equal(t, models.UserStatusExpired, user.Status)

	var storedUser models.LicenseUser
	require.NoError(t, db.Where("user_id = ?", user.UserID).First(&storedUser).Error)
	require.Equal(t, 0, storedUser.BalanceTime)
	require.Equal(t, models.UserStatusExpired, storedUser.Status)

	var storedSession models.Session
	require.NoError(t, db.Where("session_id = ?", session.SessionID).First(&storedSession).Error)
	require.Equal(t, models.SessionStatusOffline, storedSession.Status)
	require.Equal(t, models.SessionStatusOffline, session.Status)
}

func TestUsageSettlementServiceKeepsSessionOnlineWhenExpiredLoginAllowed(t *testing.T) {
	db := setupUsageSettlementTestDB(t)
	service := NewUsageSettlementService(db)
	now := time.Date(2026, 5, 6, 10, 0, 0, 0, time.UTC)
	app := &models.App{AppID: "app-usage-expire-allowed", BillingMode: "time", AllowExpiredLogin: true}
	user := &models.LicenseUser{UserID: "user-usage-expire-allowed", AppID: app.AppID, Username: "expire_allowed_user", Status: models.UserStatusActive, BalanceTime: 2}
	session := &models.Session{
		SessionID:       "session-usage-expire-allowed",
		AppID:           app.AppID,
		UserID:          user.UserID,
		SessionToken:    "token-usage-expire-allowed",
		Status:          models.SessionStatusOnline,
		LastHeartbeatAt: now,
		LastSettledAt:   now.Add(-5 * time.Minute),
	}
	require.NoError(t, db.Create(user).Error)
	require.NoError(t, db.Create(session).Error)

	result, err := service.SettleTimeUsage(app, session, user, now)
	require.NoError(t, err)
	require.Equal(t, 2, result.DeductedTime)
	require.Equal(t, models.UserStatusExpired, user.Status)
	require.Equal(t, models.SessionStatusOnline, session.Status)

	var storedSession models.Session
	require.NoError(t, db.Where("session_id = ?", session.SessionID).First(&storedSession).Error)
	require.Equal(t, models.SessionStatusOnline, storedSession.Status)
}

func TestUsageSettlementServiceDoesNotDoubleSettleSameInterval(t *testing.T) {
	db := setupUsageSettlementTestDB(t)
	service := NewUsageSettlementService(db)
	now := time.Date(2026, 5, 6, 10, 0, 0, 0, time.UTC)
	app := &models.App{AppID: "app-usage-idempotent", BillingMode: "time"}
	user := &models.LicenseUser{UserID: "user-usage-idempotent", AppID: app.AppID, Username: "idempotent_user", Status: models.UserStatusActive, BalanceTime: 10}
	session := &models.Session{
		SessionID:       "session-usage-idempotent",
		AppID:           app.AppID,
		UserID:          user.UserID,
		SessionToken:    "token-usage-idempotent",
		Status:          models.SessionStatusOnline,
		LastHeartbeatAt: now,
		LastSettledAt:   now.Add(-4 * time.Minute),
	}
	require.NoError(t, db.Create(user).Error)
	require.NoError(t, db.Create(session).Error)

	first, err := service.SettleTimeUsage(app, session, user, now)
	require.NoError(t, err)
	require.Equal(t, 4, first.DeductedTime)

	second, err := service.SettleTimeUsage(app, session, user, now)
	require.NoError(t, err)
	require.Equal(t, 0, second.DeductedTime)
	require.Equal(t, 6, second.BalanceTime)

	var storedUser models.LicenseUser
	require.NoError(t, db.Where("user_id = ?", user.UserID).First(&storedUser).Error)
	require.Equal(t, 6, storedUser.BalanceTime)
}

func TestUsageSettlementServiceUsesStoredSettlementCursor(t *testing.T) {
	db := setupUsageSettlementTestDB(t)
	service := NewUsageSettlementService(db)
	now := time.Date(2026, 5, 6, 10, 0, 0, 0, time.UTC)
	app := &models.App{AppID: "app-usage-stored-cursor", BillingMode: "time"}
	user := &models.LicenseUser{UserID: "user-usage-stored-cursor", AppID: app.AppID, Username: "stored_cursor_user", Status: models.UserStatusActive, BalanceTime: 10}
	storedSession := &models.Session{
		SessionID:       "session-usage-stored-cursor",
		AppID:           app.AppID,
		UserID:          user.UserID,
		SessionToken:    "token-usage-stored-cursor",
		Status:          models.SessionStatusOnline,
		LastHeartbeatAt: now,
		LastSettledAt:   now.Add(-1 * time.Minute),
	}
	staleSession := *storedSession
	staleSession.LastSettledAt = now.Add(-5 * time.Minute)
	require.NoError(t, db.Create(user).Error)
	require.NoError(t, db.Create(storedSession).Error)

	result, err := service.SettleTimeUsage(app, &staleSession, user, now)
	require.NoError(t, err)
	require.Equal(t, 1, result.DeductedTime)
	require.Equal(t, 9, result.BalanceTime)

	var storedUser models.LicenseUser
	require.NoError(t, db.Where("user_id = ?", user.UserID).First(&storedUser).Error)
	require.Equal(t, 9, storedUser.BalanceTime)

	var refreshedSession models.Session
	require.NoError(t, db.Where("session_id = ?", storedSession.SessionID).First(&refreshedSession).Error)
	require.True(t, refreshedSession.LastSettledAt.Equal(now))
}

func TestUsageSettlementServiceSkipsWhenNoBillableElapsedTime(t *testing.T) {
	db := setupUsageSettlementTestDB(t)
	service := NewUsageSettlementService(db)
	now := time.Date(2026, 5, 6, 10, 0, 0, 0, time.UTC)
	app := &models.App{AppID: "app-usage-zero", BillingMode: "time"}
	user := &models.LicenseUser{UserID: "user-usage-zero", AppID: app.AppID, Username: "zero_user", Status: models.UserStatusActive, BalanceTime: 10}
	session := &models.Session{
		SessionID:       "session-usage-zero",
		AppID:           app.AppID,
		UserID:          user.UserID,
		SessionToken:    "token-usage-zero",
		Status:          models.SessionStatusOnline,
		LastHeartbeatAt: now,
		LastSettledAt:   now,
	}
	require.NoError(t, db.Create(user).Error)
	require.NoError(t, db.Create(session).Error)

	result, err := service.SettleTimeUsage(app, session, user, now)
	require.NoError(t, err)
	require.Equal(t, 0, result.DeductedTime)
	require.Equal(t, 10, result.BalanceTime)
}

func TestUsageSettlementServiceSkipsClockRollback(t *testing.T) {
	db := setupUsageSettlementTestDB(t)
	service := NewUsageSettlementService(db)
	now := time.Date(2026, 5, 6, 10, 0, 0, 0, time.UTC)
	app := &models.App{AppID: "app-usage-clock", BillingMode: "time"}
	user := &models.LicenseUser{UserID: "user-usage-clock", AppID: app.AppID, Username: "clock_user", Status: models.UserStatusActive, BalanceTime: 10}
	session := &models.Session{
		SessionID:       "session-usage-clock",
		AppID:           app.AppID,
		UserID:          user.UserID,
		SessionToken:    "token-usage-clock",
		Status:          models.SessionStatusOnline,
		LastHeartbeatAt: now.Add(-2 * time.Minute),
		LastSettledAt:   now,
	}
	require.NoError(t, db.Create(user).Error)
	require.NoError(t, db.Create(session).Error)

	result, err := service.SettleTimeUsage(app, session, user, now)
	require.NoError(t, err)
	require.Equal(t, 0, result.DeductedTime)
	require.Equal(t, 10, result.BalanceTime)
}
