/******************************************************************************
 *  File: internal/services/user_service_test.go
 *  Description: Unit tests for user_service module
 *
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-05-27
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
	"context"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"hexlm/database/models"

	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

type userMaintenanceSQLCaptureLogger struct {
	logger.Interface
	mu      sync.Mutex
	queries []string
}

func (l *userMaintenanceSQLCaptureLogger) Trace(_ context.Context, _ time.Time, fc func() (string, int64), _ error) {
	query, _ := fc()
	l.mu.Lock()
	l.queries = append(l.queries, query)
	l.mu.Unlock()
}

func (l *userMaintenanceSQLCaptureLogger) selectQueriesContaining(fragment string) []string {
	l.mu.Lock()
	defer l.mu.Unlock()

	queries := make([]string, 0)
	for _, query := range l.queries {
		if strings.HasPrefix(strings.TrimSpace(query), "SELECT") && strings.Contains(query, fragment) {
			queries = append(queries, query)
		}
	}
	return queries
}

func setupUserServiceTestDB(t *testing.T) *gorm.DB {
	t.Helper()

	db, err := gorm.Open(sqlite.Open("file:"+t.Name()+"?mode=memory&cache=shared"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&models.App{}, &models.LicenseUser{}))
	return db
}

func seedUserServiceApp(t *testing.T, db *gorm.DB, appID, billingMode string) {
	t.Helper()
	require.NoError(t, db.Create(&models.App{
		AppID:       appID,
		UserID:      "owner",
		Name:        appID,
		BillingMode: billingMode,
		Status:      "active",
	}).Error)
}

func loadUserServiceUser(t *testing.T, db *gorm.DB, userID string) models.LicenseUser {
	t.Helper()

	var user models.LicenseUser
	require.NoError(t, db.Where("user_id = ?", userID).First(&user).Error)
	return user
}

func TestUserServiceCheckUserStatusMaintainsUsers(t *testing.T) {
	db := setupUserServiceTestDB(t)
	service := NewUserService(db)
	seedUserServiceApp(t, db, "app-time", "time")
	seedUserServiceApp(t, db, "app-points", "points")

	now := time.Now()
	past := now.Add(-time.Hour)
	future := now.Add(time.Hour)
	yesterday := now.Add(-24 * time.Hour)

	users := []models.LicenseUser{
		{UserID: "time-empty", AppID: "app-time", Username: "time-empty", Status: models.UserStatusActive, BalanceTime: 0},
		{UserID: "time-ok", AppID: "app-time", Username: "time-ok", Status: models.UserStatusActive, BalanceTime: 10},
		{UserID: "points-empty", AppID: "app-points", Username: "points-empty", Status: models.UserStatusActive, BalancePoints: 0},
		{UserID: "locked-active", AppID: "app-time", Username: "locked-active", Status: models.UserStatusFrozen, LockedUntil: &past, LoginFailCount: 3, BalanceTime: 10},
		{UserID: "locked-expired", AppID: "app-points", Username: "locked-expired", Status: models.UserStatusFrozen, LockedUntil: &past, LoginFailCount: 4, BalancePoints: 0},
		{UserID: "locked-future", AppID: "app-time", Username: "locked-future", Status: models.UserStatusFrozen, LockedUntil: &future, LoginFailCount: 5, BalanceTime: 10},
		{UserID: "verify-expired", AppID: "app-time", Username: "verify-expired", Status: models.UserStatusActive, BalanceTime: 10, PendingVerifyCode: "code", PendingVerifyExpires: &past, ResetFailCount: 2},
		{UserID: "verify-valid", AppID: "app-time", Username: "verify-valid", Status: models.UserStatusActive, BalanceTime: 10, PendingVerifyCode: "valid", PendingVerifyExpires: &future, ResetFailCount: 2},
		{UserID: "reset-lock-expired", AppID: "app-time", Username: "reset-lock-expired", Status: models.UserStatusActive, BalanceTime: 10, ResetLockedUntil: &past, ResetFailCount: 3},
		{UserID: "reset-lock-valid", AppID: "app-time", Username: "reset-lock-valid", Status: models.UserStatusActive, BalanceTime: 10, ResetLockedUntil: &future, ResetFailCount: 3},
		{UserID: "unbind-old", AppID: "app-time", Username: "unbind-old", Status: models.UserStatusActive, BalanceTime: 10, LastUnbindAt: &yesterday, UnbindCountToday: 2},
		{UserID: "unbind-today", AppID: "app-time", Username: "unbind-today", Status: models.UserStatusActive, BalanceTime: 10, LastUnbindAt: &now, UnbindCountToday: 2},
	}
	for _, user := range users {
		require.NoError(t, db.Create(&user).Error)
	}

	updated := service.CheckUserStatus()
	require.Equal(t, 7, updated)

	user := loadUserServiceUser(t, db, "time-empty")
	require.Equal(t, models.UserStatusExpired, user.Status)
	user = loadUserServiceUser(t, db, "points-empty")
	require.Equal(t, models.UserStatusExpired, user.Status)
	user = loadUserServiceUser(t, db, "time-ok")
	require.Equal(t, models.UserStatusActive, user.Status)

	user = loadUserServiceUser(t, db, "locked-active")
	require.Equal(t, models.UserStatusActive, user.Status)
	require.Nil(t, user.LockedUntil)
	require.Equal(t, 0, user.LoginFailCount)
	user = loadUserServiceUser(t, db, "locked-expired")
	require.Equal(t, models.UserStatusExpired, user.Status)
	require.Nil(t, user.LockedUntil)
	require.Equal(t, 0, user.LoginFailCount)
	user = loadUserServiceUser(t, db, "locked-future")
	require.Equal(t, models.UserStatusFrozen, user.Status)
	require.NotNil(t, user.LockedUntil)

	user = loadUserServiceUser(t, db, "verify-expired")
	require.Empty(t, user.PendingVerifyCode)
	require.Nil(t, user.PendingVerifyExpires)
	require.Equal(t, 0, user.ResetFailCount)
	user = loadUserServiceUser(t, db, "verify-valid")
	require.Equal(t, "valid", user.PendingVerifyCode)
	require.NotNil(t, user.PendingVerifyExpires)

	user = loadUserServiceUser(t, db, "reset-lock-expired")
	require.Nil(t, user.ResetLockedUntil)
	require.Equal(t, 0, user.ResetFailCount)
	user = loadUserServiceUser(t, db, "reset-lock-valid")
	require.NotNil(t, user.ResetLockedUntil)
	require.Equal(t, 3, user.ResetFailCount)

	user = loadUserServiceUser(t, db, "unbind-old")
	require.Equal(t, 0, user.UnbindCountToday)
	user = loadUserServiceUser(t, db, "unbind-today")
	require.Equal(t, 2, user.UnbindCountToday)
}

func TestUserServiceCheckUserStatusProcessesExpiredUsersInBoundedBatches(t *testing.T) {
	const maintenanceBatchSize = 100

	db := setupUserServiceTestDB(t)
	seedUserServiceApp(t, db, "app-maintenance", "time")

	now := time.Now()
	past := now.Add(-time.Hour)
	yesterday := now.Add(-24 * time.Hour)
	batchCount := maintenanceBatchSize + 1
	for i := 0; i < batchCount; i++ {
		suffix := fmt.Sprintf("%03d", i)
		users := []models.LicenseUser{
			{UserID: "frozen-" + suffix, AppID: "app-maintenance", Username: "frozen-" + suffix, Status: models.UserStatusFrozen, BalanceTime: 1, LockedUntil: &past},
			{UserID: "verify-" + suffix, AppID: "app-maintenance", Username: "verify-" + suffix, Status: models.UserStatusActive, BalanceTime: 1, PendingVerifyCode: "expired", PendingVerifyExpires: &past},
			{UserID: "reset-" + suffix, AppID: "app-maintenance", Username: "reset-" + suffix, Status: models.UserStatusActive, BalanceTime: 1, ResetLockedUntil: &past},
			{UserID: "unbind-" + suffix, AppID: "app-maintenance", Username: "unbind-" + suffix, Status: models.UserStatusActive, BalanceTime: 1, LastUnbindAt: &yesterday, UnbindCountToday: 1},
		}
		for _, user := range users {
			require.NoError(t, db.Create(&user).Error)
		}
	}

	capture := &userMaintenanceSQLCaptureLogger{Interface: logger.Default}
	service := NewUserService(db.Session(&gorm.Session{Logger: capture}))
	require.Equal(t, batchCount*4, service.CheckUserStatus())

	for _, predicate := range []string{
		"status = \"frozen\" AND locked_until IS NOT NULL",
		"pending_verify_expires IS NOT NULL",
		"reset_locked_until IS NOT NULL",
		"last_unbind_at IS NOT NULL",
	} {
		queries := capture.selectQueriesContaining(predicate)
		require.Len(t, queries, 2, "predicate %q should be processed in two bounded batches", predicate)
		for _, query := range queries {
			require.Contains(t, query, fmt.Sprintf("LIMIT %d", maintenanceBatchSize))
		}
	}
}
