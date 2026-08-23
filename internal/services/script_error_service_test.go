/******************************************************************************
 *  File: internal/services/script_error_service_test.go
 *  Description: Unit tests for script_error_service module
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
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"hexlm/database/models"
	"hexlm/internal/biztime"

	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func setupScriptErrorServiceTestDB(t *testing.T) *gorm.DB {
	t.Helper()

	db, err := gorm.Open(sqlite.Open("file:"+t.Name()+"?mode=memory&cache=shared"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&models.ScriptErrorLog{}, &models.Session{}, &models.LicenseUser{}))
	return db
}

func createScriptErrorLog(t *testing.T, db *gorm.DB, log models.ScriptErrorLog) {
	t.Helper()
	require.NoError(t, db.Create(&log).Error)
}

func TestScriptErrorServiceCreateLogFillsSessionUserAndDeviceContext(t *testing.T) {
	db := setupScriptErrorServiceTestDB(t)
	service := NewScriptErrorService(db)
	now := time.Date(2026, 5, 14, 10, 0, 0, 0, time.UTC)

	require.NoError(t, db.Create(&models.Session{
		SessionID:       "session-1",
		AppID:           "app-1",
		UserID:          "license-user-1",
		SessionToken:    "session-token-1",
		DeviceID:        "device-from-session",
		DeviceInfo:      "Windows 11",
		LastHeartbeatAt: now,
		Status:          models.SessionStatusOnline,
	}).Error)
	require.NoError(t, db.Create(&models.LicenseUser{
		UserID:   "license-user-1",
		AppID:    "app-1",
		Username: "alice",
		Status:   models.UserStatusActive,
	}).Error)

	log, err := service.CreateLog(ScriptErrorLogInput{
		AppID:         "app-1",
		UserID:        "owner-1",
		SessionToken:  "session-token-1",
		ClientVersion: "1.0.0",
		IP:            "127.0.0.1",
		UserAgent:     "test-agent",
		Level:         "error",
		Module:        "cloud",
		Message:       "boom",
	})
	require.NoError(t, err)
	require.NotZero(t, log.ID)
	require.Equal(t, "session-1", log.SessionID)
	require.Equal(t, "license-user-1", log.LicenseUserID)
	require.Equal(t, "alice", log.Username)
	require.Equal(t, "device-from-session", log.DeviceID)
	require.Equal(t, "Windows 11", log.DeviceInfo)
}

func TestScriptErrorServiceCreateLogIgnoresInvalidSessionToken(t *testing.T) {
	db := setupScriptErrorServiceTestDB(t)
	service := NewScriptErrorService(db)

	log, err := service.CreateLog(ScriptErrorLogInput{
		AppID:        "app-1",
		UserID:       "owner-1",
		SessionToken: "missing-token",
		DeviceID:     "request-device",
		DeviceInfo:   "request-device-info",
		Level:        "warn",
		Module:       "runtime",
		Message:      "warning",
	})
	require.NoError(t, err)
	require.NotZero(t, log.ID)
	require.Empty(t, log.SessionID)
	require.Empty(t, log.LicenseUserID)
	require.Equal(t, "request-device", log.DeviceID)
	require.Equal(t, "request-device-info", log.DeviceInfo)
}

func TestScriptErrorServiceCreateLogValidatesSourceCoordinates(t *testing.T) {
	db := setupScriptErrorServiceTestDB(t)
	service := NewScriptErrorService(db)

	for _, coordinates := range []struct {
		line, column int
	}{
		{line: -1, column: 1},
		{line: 1, column: -1},
		{line: maxScriptErrorSourceCoordinate + 1, column: 1},
		{line: 1, column: maxScriptErrorSourceCoordinate + 1},
	} {
		_, err := service.CreateLog(ScriptErrorLogInput{
			AppID: "app-1", UserID: "owner-1", Message: "invalid coordinates",
			LineNo: coordinates.line, ColumnNo: coordinates.column,
		})
		require.ErrorIs(t, err, ErrScriptErrorInvalidCoordinates)
	}

	log, err := service.CreateLog(ScriptErrorLogInput{
		AppID: "app-1", UserID: "owner-1", Message: "valid coordinates",
		LineNo: maxScriptErrorSourceCoordinate, ColumnNo: maxScriptErrorSourceCoordinate,
	})
	require.NoError(t, err)
	require.Equal(t, maxScriptErrorSourceCoordinate, log.LineNo)
	require.Equal(t, maxScriptErrorSourceCoordinate, log.ColumnNo)
}

func TestScriptErrorServiceListLogsFiltersAndPaginates(t *testing.T) {
	db := setupScriptErrorServiceTestDB(t)
	service := NewScriptErrorService(db)
	now := time.Date(2026, 5, 14, 10, 0, 0, 0, time.UTC)

	logs := []models.ScriptErrorLog{
		{AppID: "app-1", UserID: "owner-1", Level: "error", Module: "cloud", Message: "old boom", FileName: "old.js", Username: "alice", DeviceID: "device-1", CreatedAt: now.Add(-time.Hour)},
		{AppID: "app-1", UserID: "owner-1", Level: "error", Module: "cloud", Message: "new boom", FileName: "new.js", Username: "alice", DeviceID: "device-1", CreatedAt: now},
		{AppID: "app-1", UserID: "owner-1", Level: "warn", Module: "cloud", Message: "warn boom", FileName: "warn.js", Username: "alice", DeviceID: "device-1", CreatedAt: now},
		{AppID: "app-1", UserID: "owner-1", Level: "error", Module: "ui", Message: "ui boom", FileName: "ui.js", Username: "alice", DeviceID: "device-1", CreatedAt: now},
		{AppID: "app-2", UserID: "owner-1", Level: "error", Module: "cloud", Message: "other app boom", FileName: "other.js", Username: "alice", DeviceID: "device-1", CreatedAt: now},
		{AppID: "app-1", UserID: "owner-2", Level: "error", Module: "cloud", Message: "other owner boom", FileName: "owner.js", Username: "alice", DeviceID: "device-1", CreatedAt: now},
	}
	for _, log := range logs {
		createScriptErrorLog(t, db, log)
	}
	start := now.Add(-2 * time.Hour)
	end := now.Add(30 * time.Minute)
	createScriptErrorLog(t, db, models.ScriptErrorLog{AppID: "app-1", UserID: "owner-1", Level: "error", Module: "cloud", Message: "next day midnight", FileName: "midnight.js", Username: "alice", CreatedAt: end})

	result, err := service.ListLogs("owner-1", ScriptErrorLogFilters{
		AppID:     "app-1",
		Level:     "error",
		Module:    "cloud",
		Keyword:   "boom",
		StartDate: &start,
		EndDate:   &end,
	}, 1, 1)
	require.NoError(t, err)
	require.Equal(t, int64(2), result.Total)
	require.Len(t, result.Items, 1)
	require.Equal(t, "new boom", result.Items[0].Message)
}

func TestScriptErrorServiceEndDateIsExclusive(t *testing.T) {
	db := setupScriptErrorServiceTestDB(t)
	service := NewScriptErrorService(db)
	end := time.Date(2026, 5, 15, 0, 0, 0, 0, time.UTC)
	createScriptErrorLog(t, db, models.ScriptErrorLog{AppID: "app-1", UserID: "owner-1", Message: "at end", CreatedAt: end})
	createScriptErrorLog(t, db, models.ScriptErrorLog{AppID: "app-1", UserID: "owner-1", Message: "before end", CreatedAt: end.Add(-time.Nanosecond)})

	result, err := service.ListLogs("owner-1", ScriptErrorLogFilters{AppID: "app-1", EndDate: &end}, 1, 20)
	require.NoError(t, err)
	require.Equal(t, int64(1), result.Total)
	require.Equal(t, "before end", result.Items[0].Message)
}

func TestScriptErrorServiceKeywordFilterKeepsOwnerAndAppScope(t *testing.T) {
	db := setupScriptErrorServiceTestDB(t)
	service := NewScriptErrorService(db)
	createScriptErrorLog(t, db, models.ScriptErrorLog{AppID: "app-owned", UserID: "owner", Message: "needle"})
	createScriptErrorLog(t, db, models.ScriptErrorLog{AppID: "app-other", UserID: "owner", Message: "other", FileName: "needle.js"})
	createScriptErrorLog(t, db, models.ScriptErrorLog{AppID: "app-owned", UserID: "other-owner", Message: "needle"})

	result, err := service.ListLogs("owner", ScriptErrorLogFilters{AppID: "app-owned", Keyword: "needle"}, 1, 20)
	require.NoError(t, err)
	require.Equal(t, int64(1), result.Total)
	require.Len(t, result.Items, 1)
	require.Equal(t, "app-owned", result.Items[0].AppID)
}

func TestScriptErrorServiceListLogsIncludesLegacyWarningLevel(t *testing.T) {
	db := setupScriptErrorServiceTestDB(t)
	service := NewScriptErrorService(db)

	logs := []models.ScriptErrorLog{
		{AppID: "app-1", UserID: "owner-1", Level: "warn", Module: "runtime", Message: "current warning"},
		{AppID: "app-1", UserID: "owner-1", Level: "warning", Module: "runtime", Message: "legacy warning"},
		{AppID: "app-1", UserID: "owner-1", Level: "error", Module: "runtime", Message: "error"},
	}
	for _, log := range logs {
		createScriptErrorLog(t, db, log)
	}

	result, err := service.ListLogs("owner-1", ScriptErrorLogFilters{
		AppID: "app-1",
		Level: "warn",
	}, 1, 20)
	require.NoError(t, err)
	require.Equal(t, int64(2), result.Total)
	require.Len(t, result.Items, 2)
}

func TestScriptErrorServiceListLogsEnrichesIPMetadata(t *testing.T) {
	db := setupScriptErrorServiceTestDB(t)
	service := NewScriptErrorService(db)
	createScriptErrorLog(t, db, models.ScriptErrorLog{
		AppID:   "app-ip",
		UserID:  "owner-ip",
		IP:      "127.0.0.1",
		Level:   "error",
		Module:  "runtime",
		Message: "boom",
	})

	result, err := service.ListLogs("owner-ip", ScriptErrorLogFilters{}, 1, 20)
	require.NoError(t, err)
	require.Len(t, result.Items, 1)
	require.Equal(t, "内网地址", result.Items[0].Location)
	require.Empty(t, result.Items[0].Carrier)
}

func TestScriptErrorServiceGetStats(t *testing.T) {
	db := setupScriptErrorServiceTestDB(t)
	service := NewScriptErrorService(db)
	now := time.Date(2026, 5, 14, 10, 0, 0, 0, time.UTC)
	older := now.Add(-25 * time.Hour)

	logs := []models.ScriptErrorLog{
		{AppID: "app-1", UserID: "owner-1", Level: "error", LicenseUserID: "user-1", CreatedAt: now},
		{AppID: "app-1", UserID: "owner-1", Level: "fatal", LicenseUserID: "user-2", CreatedAt: now},
		{AppID: "app-1", UserID: "owner-1", Level: "warn", LicenseUserID: "user-1", CreatedAt: now},
		{AppID: "app-1", UserID: "owner-1", Level: "info", CreatedAt: older},
		{AppID: "app-2", UserID: "owner-1", Level: "error", LicenseUserID: "user-3", CreatedAt: now},
		{AppID: "app-1", UserID: "owner-2", Level: "error", LicenseUserID: "user-4", CreatedAt: now},
	}
	for _, log := range logs {
		createScriptErrorLog(t, db, log)
	}

	stats, err := service.GetStats("owner-1", "app-1", now)
	require.NoError(t, err)
	require.Equal(t, int64(4), stats.Total)
	require.Equal(t, int64(1), stats.ErrorCount)
	require.Equal(t, int64(1), stats.FatalCount)
	require.Equal(t, int64(1), stats.WarnCount)
	require.Equal(t, int64(3), stats.TodayCount)
	require.Equal(t, int64(2), stats.AffectedUsers)
}

func TestScriptErrorServiceGetStatsUsesBusinessDayBoundary(t *testing.T) {
	db := setupScriptErrorServiceTestDB(t)
	service := NewScriptErrorService(db)
	location := biztime.GetBizLocation()
	now := time.Date(2026, 5, 14, 0, 30, 0, 0, location)

	logs := []models.ScriptErrorLog{
		{AppID: "app-1", UserID: "owner-1", Level: "error", CreatedAt: now},
		{AppID: "app-1", UserID: "owner-1", Level: "error", CreatedAt: time.Date(2026, 5, 13, 23, 30, 0, 0, location)},
	}
	for _, log := range logs {
		createScriptErrorLog(t, db, log)
	}

	stats, err := service.GetStats("owner-1", "app-1", now)
	require.NoError(t, err)
	require.Equal(t, int64(1), stats.TodayCount)
}

func TestScriptErrorLogReadsUseBoundedPaginationIndexesAndOneStatsQuery(t *testing.T) {
	db := setupScriptErrorServiceTestDB(t)
	service := NewScriptErrorService(db)
	now := time.Date(2026, 5, 14, 10, 0, 0, 0, time.UTC)
	createScriptErrorLog(t, db, models.ScriptErrorLog{AppID: "app", UserID: "owner", Level: "error", LicenseUserID: "license", CreatedAt: now})

	page, pageSize := normalizeScriptErrorPage(1_000_000, 20)
	require.Equal(t, 501, page)
	require.Equal(t, 20, pageSize)

	var plan []struct{ Detail string }
	require.NoError(t, db.Raw("EXPLAIN QUERY PLAN SELECT * FROM script_error_logs WHERE user_id = ? AND app_id = ? ORDER BY created_at DESC LIMIT 20 OFFSET 40", "owner", "app").Scan(&plan).Error)
	var details []string
	for _, row := range plan {
		details = append(details, row.Detail)
	}
	require.Contains(t, strings.Join(details, " "), "idx_script_error_user_app_created")

	var queryCount atomic.Int32
	require.NoError(t, db.Callback().Query().Before("gorm:query").Register("count_script_error_stats_queries", func(*gorm.DB) { queryCount.Add(1) }))
	require.NoError(t, db.Callback().Row().Before("gorm:row").Register("count_script_error_stats_rows", func(*gorm.DB) { queryCount.Add(1) }))
	_, err := service.GetStats("owner", "app", now)
	require.NoError(t, err)
	require.Equal(t, int32(1), queryCount.Load())
}

func TestScriptErrorPaginationQueryUsesCrossApplicationChronologicalIndex(t *testing.T) {
	db := setupScriptErrorServiceTestDB(t)

	var plan []struct{ Detail string }
	require.NoError(t, db.Raw("EXPLAIN QUERY PLAN SELECT * FROM script_error_logs WHERE user_id = ? ORDER BY created_at DESC LIMIT 20 OFFSET 40", "owner").Scan(&plan).Error)
	details := make([]string, 0, len(plan))
	for _, row := range plan {
		details = append(details, row.Detail)
	}
	joined := strings.Join(details, " ")
	require.Contains(t, joined, "idx_script_error_user_created")
	require.NotContains(t, strings.ToUpper(joined), "TEMP B-TREE")
}
