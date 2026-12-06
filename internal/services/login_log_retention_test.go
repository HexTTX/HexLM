/******************************************************************************
 *  File: internal/services/login_log_retention_test.go
 *  Description: Unit tests for login_log_retention
 *
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-08-30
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
	"testing"
	"time"

	"hexlm/config"
	"hexlm/database/models"

	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func TestLoginLogRetentionDeletesOnlyRowsOlderThanCutoff(t *testing.T) {
	previousConfig := config.ConfigData
	config.ConfigData = config.DefaultConfig()
	config.ConfigData.AuditLog.RetentionDays = 30
	t.Cleanup(func() { config.ConfigData = previousConfig })

	db, err := gorm.Open(sqlite.Open("file:login-log-retention?mode=memory&cache=shared"), &gorm.Config{})
	require.NoError(t, err)
	sqlDB, err := db.DB()
	require.NoError(t, err)
	t.Cleanup(func() { _ = sqlDB.Close() })
	require.NoError(t, db.AutoMigrate(&models.LoginLog{}))

	now := time.Date(2026, 8, 30, 12, 0, 0, 0, time.UTC)
	cutoff := now.AddDate(0, 0, -30)
	rows := []models.LoginLog{
		{AppID: "app", CreatedAt: cutoff.Add(-time.Second), UpdatedAt: cutoff.Add(-time.Second), Status: "failed"},
		{AppID: "app", CreatedAt: cutoff, UpdatedAt: cutoff, Status: "success"},
		{AppID: "app", CreatedAt: cutoff.Add(time.Second), UpdatedAt: cutoff.Add(time.Second), Status: "success"},
	}
	require.NoError(t, db.Create(&rows).Error)

	service := newLoginLogRetentionService(db, func() time.Time { return now })
	result, err := service.CleanupConfigured()
	require.NoError(t, err)
	require.False(t, result.Disabled)
	require.Equal(t, int64(1), result.LoginLogsDeleted)

	var loginCount int64
	require.NoError(t, db.Unscoped().Model(&models.LoginLog{}).Count(&loginCount).Error)
	require.Equal(t, int64(2), loginCount)
}

func TestLoginLogRetentionCanBeDisabled(t *testing.T) {
	previousConfig := config.ConfigData
	config.ConfigData = config.DefaultConfig()
	config.ConfigData.AuditLog.RetentionDays = -1
	t.Cleanup(func() { config.ConfigData = previousConfig })

	result, err := newLoginLogRetentionService(nil, time.Now).CleanupConfigured()
	require.NoError(t, err)
	require.True(t, result.Disabled)
}

func TestLoginLogRetentionSchedulerStops(t *testing.T) {
	service := newLoginLogRetentionService(nil, time.Now)
	scheduler := newLoginLogRetentionScheduler(service, time.Millisecond)
	go scheduler.run()
	scheduler.stop()
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	require.NoError(t, scheduler.wait(ctx))
}

func TestLoginLogRetentionDeletesAcrossMultipleChunks(t *testing.T) {
	previousConfig := config.ConfigData
	config.ConfigData = config.DefaultConfig()
	config.ConfigData.AuditLog.RetentionDays = 7
	t.Cleanup(func() { config.ConfigData = previousConfig })

	db, err := gorm.Open(sqlite.Open("file:"+t.Name()+"?mode=memory&cache=shared"), &gorm.Config{})
	require.NoError(t, err)
	sqlDB, err := db.DB()
	require.NoError(t, err)
	t.Cleanup(func() { _ = sqlDB.Close() })
	require.NoError(t, db.AutoMigrate(&models.LoginLog{}))

	now := time.Date(2026, 8, 30, 12, 0, 0, 0, time.UTC)
	oldTime := now.AddDate(0, 0, -10)
	rows := make([]models.LoginLog, 0, 8)
	for i := 0; i < 6; i++ {
		rows = append(rows, models.LoginLog{AppID: "app", CreatedAt: oldTime, UpdatedAt: oldTime, Status: "success"})
	}
	for i := 0; i < 2; i++ {
		rows = append(rows, models.LoginLog{AppID: "app", CreatedAt: now, UpdatedAt: now, Status: "success"})
	}
	require.NoError(t, db.Create(&rows).Error)

	service := newLoginLogRetentionService(db, func() time.Time { return now })
	service.batchSize = 2
	result, err := service.CleanupConfigured()
	require.NoError(t, err)
	require.Equal(t, int64(6), result.LoginLogsDeleted)

	var remaining int64
	require.NoError(t, db.Unscoped().Model(&models.LoginLog{}).Count(&remaining).Error)
	require.Equal(t, int64(2), remaining)
}

func TestBootNoncePurgeRetainsFullTwoWayAcceptanceWindow(t *testing.T) {
	previousConfig := config.ConfigData
	config.ConfigData = config.DefaultConfig()
	config.ConfigData.TerminalProtocol.BootTimeWindowHours = 48
	t.Cleanup(func() { config.ConfigData = previousConfig })

	db, err := gorm.Open(sqlite.Open("file:"+t.Name()+"?mode=memory&cache=shared"), &gorm.Config{})
	require.NoError(t, err)
	sqlDB, err := db.DB()
	require.NoError(t, err)
	t.Cleanup(func() { _ = sqlDB.Close() })
	require.NoError(t, db.AutoMigrate(&models.BootNonce{}))

	window := config.GetTerminalBootWindow()
	require.Equal(t, 48*time.Hour, window)

	t0 := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	nonces := NewBootNonceService(db)
	require.NoError(t, nonces.Record("app-1", "nonce-hash-1", t0))

	currentNow := t0
	scheduler := newLoginLogRetentionScheduler(newLoginLogRetentionService(db, func() time.Time { return currentNow }), time.Hour)

	// Still inside the ±BootWindow replay horizon for a frame timestamped near T0+BootWindow.
	currentNow = t0.Add(window + time.Minute)
	scheduler.purgeBootNonces()
	seen, err := nonces.Seen("app-1", "nonce-hash-1")
	require.NoError(t, err)
	require.True(t, seen, "boot nonce must not be purged at T0 + BootWindow + 1m")

	// Exact cutoff boundary (created_at < cutoff is false when created_at == cutoff).
	currentNow = t0.Add(2*window + time.Hour)
	scheduler.purgeBootNonces()
	seen, err = nonces.Seen("app-1", "nonce-hash-1")
	require.NoError(t, err)
	require.True(t, seen, "boot nonce must not be purged before exceeding 2*BootWindow + 1h")

	// Past 2*BootWindow + 1h: frame can no longer pass WithinWindow and row is safe to drop.
	currentNow = t0.Add(2*window + time.Hour + time.Minute)
	scheduler.purgeBootNonces()
	seen, err = nonces.Seen("app-1", "nonce-hash-1")
	require.NoError(t, err)
	require.False(t, seen, "boot nonce must be purged after T0 + 2*BootWindow + 1h + 1m")
}
