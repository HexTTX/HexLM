/******************************************************************************
 *  File: internal/services/log_management_service_test.go
 *  Description: Unit tests for log_management_service module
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
	"errors"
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

func setupLogManagementServiceTestDB(t *testing.T) *gorm.DB {
	t.Helper()

	db, err := gorm.Open(sqlite.Open("file:"+t.Name()+"?mode=memory&cache=shared"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(
		&models.OperationLog{},
		&models.ActivationLog{},
		&models.BalanceLog{},
		&models.UnbindLog{},
		&models.CompensationRecord{},
		&models.SalesRecord{},
		&models.LicenseUser{},
		&models.Agent{},
		&models.User{},
	))
	return db
}

func TestLogManagementServiceOperationLogFiltersLevelKeywordDateAndPagination(t *testing.T) {
	db := setupLogManagementServiceTestDB(t)
	service := NewLogManagementService(db)
	base := time.Date(2026, 5, 15, 10, 0, 0, 0, time.UTC)
	logs := []models.OperationLog{
		{LogID: "op-error", UserID: "owner", AppID: "app-1", Module: "user", Action: "update", TargetID: "target-1", Detail: "alpha failure", IP: "10.0.0.1", Success: false, CreatedAt: base},
		{LogID: "op-delete", UserID: "owner", AppID: "app-1", Module: "user", Action: "delete", TargetID: "target-2", Detail: "alpha delete", Success: true, CreatedAt: base.Add(time.Hour)},
		{LogID: "op-info", UserID: "owner", AppID: "app-1", Module: "card", Action: "create", TargetID: "target-3", Detail: "alpha create", Success: true, CreatedAt: base.Add(2 * time.Hour)},
		{LogID: "op-other-app", UserID: "owner", AppID: "app-2", Module: "user", Action: "update", Detail: "alpha app2", Success: true, CreatedAt: base},
		{LogID: "op-other-owner", UserID: "other", AppID: "app-1", Module: "user", Action: "update", Detail: "alpha other", Success: false, CreatedAt: base},
	}
	require.NoError(t, db.Create(&logs).Error)

	result, err := service.ListOperationLogs("owner", OperationLogFilters{AppID: "app-1", Level: "warning", Keyword: "alpha", StartDate: "2026-05-15", EndDate: "2026-05-15"}, 1, 10)
	require.NoError(t, err)
	require.Equal(t, int64(1), result.Total)
	require.Equal(t, "op-delete", result.Items[0].LogID)

	info, err := service.ListOperationLogs("owner", OperationLogFilters{AppID: "app-1", Level: "info"}, 1, 10)
	require.NoError(t, err)
	require.Equal(t, int64(2), info.Total)
	require.Equal(t, "op-info", info.Items[0].LogID)

	page, err := service.ListOperationLogs("owner", OperationLogFilters{AppID: "app-1"}, 2, 2)
	require.NoError(t, err)
	require.Equal(t, int64(3), page.Total)
	require.Len(t, page.Items, 1)
	require.Equal(t, "op-error", page.Items[0].LogID)
}

func TestLogManagementServiceOperationLogActionGroupAndSQLiteDateRange(t *testing.T) {
	db := setupLogManagementServiceTestDB(t)
	service := NewLogManagementService(db)
	location := biztime.GetBizLocation()
	createdAt := time.Date(2026, 8, 30, 21, 9, 19, 728837800, location)
	require.NoError(t, db.Create(&[]models.OperationLog{
		{LogID: "op-sensitive", UserID: "owner", Module: "security_center", Action: "mcp_token_view", CreatedAt: createdAt},
		{LogID: "op-normal", UserID: "owner", Module: "app", Action: "update", CreatedAt: createdAt},
	}).Error)

	result, err := service.ListOperationLogs("owner", OperationLogFilters{
		ActionGroup: "secrets_tokens",
		StartDate:   "2026-08-30",
		EndDate:     "2026-08-30",
	}, 1, 20)
	require.NoError(t, err)
	require.Equal(t, int64(1), result.Total)
	require.Equal(t, "op-sensitive", result.Items[0].LogID)
}

func TestLogPaginationQueriesUseScopedChronologicalIndexes(t *testing.T) {
	db := setupLogManagementServiceTestDB(t)

	for _, test := range []struct {
		table string
		index string
	}{
		{"operation_logs", "idx_operation_logs_user_app_created"},
		{"activation_logs", "idx_activation_logs_user_app_created"},
		{"balance_logs", "idx_balance_logs_user_app_created"},
		{"unbind_logs", "idx_unbind_logs_user_app_created"},
		{"compensation_records", "idx_compensation_records_user_app_created"},
		{"sales_records", "idx_sales_records_user_app_created"},
	} {
		t.Run(test.table, func(t *testing.T) {
			var plan []struct{ Detail string }
			require.NoError(t, db.Raw("EXPLAIN QUERY PLAN SELECT * FROM "+test.table+" WHERE user_id = ? AND app_id = ? ORDER BY created_at DESC LIMIT 20 OFFSET 40", "owner", "app").Scan(&plan).Error)
			details := make([]string, 0, len(plan))
			for _, row := range plan {
				details = append(details, row.Detail)
			}
			joined := strings.Join(details, " ")
			require.Contains(t, joined, test.index)
			require.NotContains(t, strings.ToUpper(joined), "TEMP B-TREE")
		})
	}
}

func TestLogPaginationQueriesUseCrossApplicationChronologicalIndexes(t *testing.T) {
	db := setupLogManagementServiceTestDB(t)

	for _, test := range []struct {
		table string
		index string
	}{
		{"operation_logs", "idx_operation_logs_user_created"},
		{"activation_logs", "idx_activation_logs_user_created"},
		{"balance_logs", "idx_balance_logs_user_created"},
		{"unbind_logs", "idx_unbind_logs_user_created"},
		{"compensation_records", "idx_compensation_records_user_created"},
		{"sales_records", "idx_sales_records_user_created"},
	} {
		t.Run(test.table, func(t *testing.T) {
			var plan []struct{ Detail string }
			require.NoError(t, db.Raw("EXPLAIN QUERY PLAN SELECT * FROM "+test.table+" WHERE user_id = ? ORDER BY created_at DESC LIMIT 20 OFFSET 40", "owner").Scan(&plan).Error)
			details := make([]string, 0, len(plan))
			for _, row := range plan {
				details = append(details, row.Detail)
			}
			joined := strings.Join(details, " ")
			require.Contains(t, joined, test.index)
			require.NotContains(t, strings.ToUpper(joined), "TEMP B-TREE")
		})
	}
}

func TestNormalizeLogPageBoundsOffsetWork(t *testing.T) {
	page, pageSize := normalizeLogPage(1_000_000, 20)
	require.Equal(t, 501, page)
	require.Equal(t, 20, pageSize)
	require.LessOrEqual(t, (page-1)*pageSize, maxLogPaginationOffset)
}

func TestLogStatisticsUseOneScopedAggregateQueryPerEndpoint(t *testing.T) {
	db := setupLogManagementServiceTestDB(t)
	service := NewLogManagementService(db)
	now := time.Date(2026, 5, 15, 10, 0, 0, 0, time.UTC)

	require.NoError(t, db.Create(&models.BalanceLog{LogID: "stats-balance", UserID: "owner", AppID: "app", CreatedAt: now, TimeChange: 1, PointsChange: 1}).Error)
	require.NoError(t, db.Create(&models.CompensationRecord{RecordID: "stats-compensation", UserID: "owner", AppID: "app", LicenseUserID: "license", Status: models.CompensationStatusApproved, CreatedAt: now, TimeValue: 1, PointsValue: 1}).Error)
	require.NoError(t, db.Create(&models.SalesRecord{RecordID: "stats-sales", UserID: "owner", AppID: "app", CreatedAt: now, Amount: 1, Profit: 1, Commission: 1}).Error)

	var queryCount atomic.Int32
	require.NoError(t, db.Callback().Query().Before("gorm:query").Register("count_log_statistics_queries", func(*gorm.DB) {
		queryCount.Add(1)
	}))
	require.NoError(t, db.Callback().Row().Before("gorm:row").Register("count_log_statistics_rows", func(*gorm.DB) {
		queryCount.Add(1)
	}))

	_, err := service.GetBalanceLogStats("owner", "app", now)
	require.NoError(t, err)
	_, err = service.GetCompensationStats("owner", "app", now)
	require.NoError(t, err)
	_, err = service.GetSalesStats("owner", "app", now)
	require.NoError(t, err)
	require.Equal(t, int32(3), queryCount.Load())
}

func TestLogManagementServiceCreateOperationLogPersistsExplicitFailure(t *testing.T) {
	db := setupLogManagementServiceTestDB(t)
	service := NewLogManagementService(db)

	require.NoError(t, service.CreateOperationLog(&models.OperationLog{
		LogID:   "operation-explicit-failure",
		UserID:  "owner",
		Module:  "cloud_push",
		Action:  "cancel",
		Success: false,
		Error:   "persistence failed",
	}))

	var log models.OperationLog
	require.NoError(t, db.First(&log, "log_id = ?", "operation-explicit-failure").Error)
	require.False(t, log.Success)
	require.NotZero(t, log.CreatedAt)
}

func TestLogManagementServiceOperationLogScopeFilters(t *testing.T) {
	db := setupLogManagementServiceTestDB(t)
	service := NewLogManagementService(db)
	base := time.Date(2026, 5, 15, 10, 0, 0, 0, time.UTC)
	logs := []models.OperationLog{
		{LogID: "op-global", UserID: "owner", AppID: "", Module: "account", Action: "reset_password", Detail: "global account action", Success: true, CreatedAt: base.Add(2 * time.Hour)},
		{LogID: "op-app", UserID: "owner", AppID: "app-1", Module: "card", Action: "generate", Detail: "app card action", Success: true, CreatedAt: base.Add(time.Hour)},
		{LogID: "op-other-app", UserID: "owner", AppID: "app-2", Module: "agent", Action: "recharge", Detail: "other app action", Success: true, CreatedAt: base},
		{LogID: "op-other-owner", UserID: "other", AppID: "", Module: "account", Action: "reset_password", Detail: "other owner action", Success: true, CreatedAt: base},
	}
	require.NoError(t, db.Create(&logs).Error)

	all, err := service.ListOperationLogs("owner", OperationLogFilters{Scope: "all"}, 1, 10)
	require.NoError(t, err)
	require.Equal(t, int64(3), all.Total)
	require.Equal(t, []string{"op-global", "op-app", "op-other-app"}, []string{all.Items[0].LogID, all.Items[1].LogID, all.Items[2].LogID})

	global, err := service.ListOperationLogs("owner", OperationLogFilters{Scope: "global"}, 1, 10)
	require.NoError(t, err)
	require.Equal(t, int64(1), global.Total)
	require.Equal(t, "op-global", global.Items[0].LogID)

	appOnly, err := service.ListOperationLogs("owner", OperationLogFilters{Scope: "app", AppID: "app-1"}, 1, 10)
	require.NoError(t, err)
	require.Equal(t, int64(1), appOnly.Total)
	require.Equal(t, "op-app", appOnly.Items[0].LogID)
}

func TestLogManagementServiceEnrichesIPMetadata(t *testing.T) {
	db := setupLogManagementServiceTestDB(t)
	service := NewLogManagementService(db)
	require.NoError(t, db.Create(&models.OperationLog{
		LogID:   "operation-ip",
		UserID:  "owner-ip",
		Module:  "system",
		Action:  "update",
		IP:      "127.0.0.1",
		Success: true,
	}).Error)
	require.NoError(t, db.Create(&models.ActivationLog{
		LogID:         "activation-ip",
		AppID:         "app-ip",
		CardID:        "card-ip",
		CardCode:      "CARD-IP",
		LicenseUserID: "user-ip",
		Username:      "ip_user",
		UserID:        "owner-ip",
		IP:            "127.0.0.1",
	}).Error)

	operationLogs, err := service.ListOperationLogs("owner-ip", OperationLogFilters{}, 1, 20)
	require.NoError(t, err)
	require.Len(t, operationLogs.Items, 1)
	require.Equal(t, "内网地址", operationLogs.Items[0].Location)
	require.Empty(t, operationLogs.Items[0].Carrier)

	activationLogs, err := service.ListActivationLogs("owner-ip", ActivationLogFilters{}, 1, 20)
	require.NoError(t, err)
	require.Len(t, activationLogs.Items, 1)
	require.Equal(t, "内网地址", activationLogs.Items[0].Location)
	require.Empty(t, activationLogs.Items[0].Carrier)
}

func TestLogManagementServiceEnrichesOperationLogOperatorAccount(t *testing.T) {
	db := setupLogManagementServiceTestDB(t)
	service := NewLogManagementService(db)
	require.NoError(t, db.Create(&models.User{
		UserID:      "owner-account",
		Username:    "root-admin",
		DisplayName: "超级管理员",
		Role:        models.UserRoleSuperAdmin,
		Status:      models.AdminAccountStatusEnabled,
	}).Error)
	require.NoError(t, db.Create(&models.OperationLog{
		LogID:   "operation-account",
		UserID:  "owner-account",
		Module:  "account",
		Action:  "reset_password",
		Success: true,
	}).Error)

	operationLogs, err := service.ListOperationLogs("owner-account", OperationLogFilters{}, 1, 20)
	require.NoError(t, err)
	require.Len(t, operationLogs.Items, 1)
	require.Equal(t, "root-admin", operationLogs.Items[0].OperatorUsername)
	require.Equal(t, "超级管理员", operationLogs.Items[0].OperatorDisplayName)
	require.Equal(t, models.UserRoleSuperAdmin, operationLogs.Items[0].OperatorRole)
}

func TestLogManagementServicePropagatesOperatorLookupFailure(t *testing.T) {
	db := setupLogManagementServiceTestDB(t)
	service := NewLogManagementService(db)
	require.NoError(t, db.Create(&models.OperationLog{
		LogID: "operation-account-query-error", UserID: "owner-account-query-error", Module: "account", Action: "login", Success: true,
	}).Error)
	callbackName := "fail_operation_log_operator_lookup"
	require.NoError(t, db.Callback().Query().Before("gorm:query").Register(callbackName, func(tx *gorm.DB) {
		if tx.Statement.Schema != nil && tx.Statement.Schema.Table == "users" {
			_ = tx.AddError(errors.New("operator lookup unavailable"))
		}
	}))
	t.Cleanup(func() { require.NoError(t, db.Callback().Query().Remove(callbackName)) })

	_, err := service.ListOperationLogs("owner-account-query-error", OperationLogFilters{}, 1, 20)
	require.Error(t, err)
	require.ErrorContains(t, err, "load operation log operators")
}

func TestLogManagementServiceActivationLogsListAndStats(t *testing.T) {
	db := setupLogManagementServiceTestDB(t)
	service := NewLogManagementService(db)
	now := time.Date(2026, 5, 15, 10, 0, 0, 0, time.UTC)
	logs := []models.ActivationLog{
		{LogID: "act-1", UserID: "owner", AppID: "app-1", CardID: "card-1", CardCode: "ALPHA", CardType: "time", Source: "client", Username: "alice", TimeValue: 10, PointsValue: 1, CreatedAt: now},
		{LogID: "act-2", UserID: "owner", AppID: "app-1", CardID: "card-2", CardCode: "BETA", CardType: "points", Source: "admin", Username: "bob", TimeValue: 20, PointsValue: 2, CreatedAt: now.Add(-24 * time.Hour)},
		{LogID: "act-3", UserID: "owner", AppID: "app-2", CardID: "card-3", CardCode: "ALPHA2", CardType: "time", Source: "client", Username: "alice", TimeValue: 30, PointsValue: 3, CreatedAt: now},
	}
	require.NoError(t, db.Create(&logs).Error)

	result, err := service.ListActivationLogs("owner", ActivationLogFilters{AppID: "app-1", CardType: "time", Source: "client", Keyword: "ali"}, 1, 10)
	require.NoError(t, err)
	require.Equal(t, int64(1), result.Total)
	require.Equal(t, "act-1", result.Items[0].LogID)

	stats, err := service.GetActivationLogStats("owner", "app-1", now)
	require.NoError(t, err)
	require.Equal(t, int64(2), stats.Total)
	require.Equal(t, int64(30), stats.TotalTime)
	require.Equal(t, int64(3), stats.TotalPoints)
	require.Equal(t, int64(1), stats.TodayCount)
}

func TestLogManagementServiceBalanceLogsListAndStats(t *testing.T) {
	db := setupLogManagementServiceTestDB(t)
	service := NewLogManagementService(db)
	now := time.Date(2026, 5, 15, 10, 0, 0, 0, time.UTC)
	logs := []models.BalanceLog{
		{LogID: "bal-in", UserID: "owner", AppID: "app-1", LicenseUserID: "user-1", Username: "alice", Type: models.BalanceLogTypeRecharge, TimeChange: 30, PointsChange: 5, CreatedAt: now},
		{LogID: "bal-out", UserID: "owner", AppID: "app-1", LicenseUserID: "user-1", Username: "alice", Type: models.BalanceLogTypeConsume, TimeChange: -10, PointsChange: -2, CreatedAt: now.Add(-24 * time.Hour)},
		{LogID: "bal-other", UserID: "owner", AppID: "app-2", LicenseUserID: "user-2", Username: "bob", Type: models.BalanceLogTypeRecharge, TimeChange: 100, PointsChange: 20, CreatedAt: now},
	}
	require.NoError(t, db.Create(&logs).Error)

	result, err := service.ListBalanceLogs("owner", BalanceLogFilters{AppID: "app-1", LicenseUserID: "user-1", Type: models.BalanceLogTypeRecharge}, 1, 10)
	require.NoError(t, err)
	require.Equal(t, int64(1), result.Total)
	require.Equal(t, "bal-in", result.Items[0].LogID)

	stats, err := service.GetBalanceLogStats("owner", "app-1", now)
	require.NoError(t, err)
	require.Equal(t, int64(2), stats.Total)
	require.Equal(t, int64(30), stats.TotalTimeIn)
	require.Equal(t, int64(10), stats.TotalTimeOut)
	require.Equal(t, int64(5), stats.TotalPointsIn)
	require.Equal(t, int64(2), stats.TotalPointsOut)
	require.Equal(t, int64(1), stats.TodayCount)
}

func TestLogManagementServiceListAgentLedgerFiltersAgentMoneyOnly(t *testing.T) {
	db := setupLogManagementServiceTestDB(t)
	service := NewLogManagementService(db)
	now := time.Date(2026, 5, 15, 10, 0, 0, 0, time.UTC)
	require.NoError(t, db.Create(&[]models.Agent{
		{AgentID: "agent-1", UserID: "owner", Name: "Alpha Agent", Username: "alpha_agent"},
		{AgentID: "agent-2", UserID: "owner", Name: "Beta Agent", Username: "beta_agent"},
		{AgentID: "agent-other", UserID: "other-owner", Name: "Other Agent", Username: "other_agent"},
	}).Error)
	require.NoError(t, db.Create(&[]models.BalanceLog{
		{LogID: "agent-recharge", UserID: "owner", AppID: "", LicenseUserID: "agent-1", Username: "Alpha Agent", Type: models.BalanceLogTypeRecharge, MoneyChange: 100, BeforeMoney: 10, AfterMoney: 110, Remark: "manual topup", CreatedAt: now},
		{LogID: "agent-consume", UserID: "owner", AppID: "app-1", LicenseUserID: "agent-1", Username: "Alpha Agent", Type: models.BalanceLogTypeConsume, MoneyChange: -35, BeforeMoney: 110, AfterMoney: 75, RelatedType: "agent_supply_order", RelatedID: "SUP-001", Remark: "代理自助创建供货订单", CreatedAt: now.Add(-time.Hour)},
		{LogID: "agent-refund", UserID: "owner", AppID: "app-2", LicenseUserID: "agent-2", Username: "Beta Agent", Type: models.BalanceLogTypeCompensate, MoneyChange: 20, BeforeMoney: 30, AfterMoney: 50, RelatedType: "supply_order_cancel", RelatedID: "SUP-002", CreatedAt: now.Add(-2 * time.Hour)},
		{LogID: "license-user-balance", UserID: "owner", AppID: "app-1", LicenseUserID: "license-user-1", Username: "License User", Type: models.BalanceLogTypeRecharge, TimeChange: 30, PointsChange: 5, CreatedAt: now},
		{LogID: "other-owner-agent", UserID: "other-owner", AppID: "app-1", LicenseUserID: "agent-other", Username: "Other Agent", Type: models.BalanceLogTypeRecharge, MoneyChange: 999, CreatedAt: now},
	}).Error)

	result, err := service.ListAgentLedger("owner", AgentLedgerFilters{}, 1, 20)
	require.NoError(t, err)
	require.Equal(t, int64(3), result.Total)
	require.Equal(t, "agent-recharge", result.Items[0].LogID)
	require.Equal(t, "agent-consume", result.Items[1].LogID)
	require.Equal(t, "agent-refund", result.Items[2].LogID)

	result, err = service.ListAgentLedger("owner", AgentLedgerFilters{AppID: "app-1", Type: models.BalanceLogTypeConsume, Keyword: "SUP-001"}, 1, 20)
	require.NoError(t, err)
	require.Equal(t, int64(1), result.Total)
	require.Equal(t, "agent-consume", result.Items[0].LogID)
	require.Equal(t, -35.0, result.Items[0].MoneyChange)

	result, err = service.ListAgentLedger("owner", AgentLedgerFilters{AgentID: "agent-2"}, 1, 20)
	require.NoError(t, err)
	require.Equal(t, int64(1), result.Total)
	require.Equal(t, "agent-refund", result.Items[0].LogID)
}

func TestLogManagementServiceUnbindLogsListStatsApproveAndReject(t *testing.T) {
	db := setupLogManagementServiceTestDB(t)
	service := NewLogManagementService(db)
	now := time.Date(2026, 5, 15, 10, 0, 0, 0, time.UTC)
	require.NoError(t, db.Create(&models.User{UserID: "owner", Username: "Admin", PasswordHash: "hash"}).Error)
	require.NoError(t, db.Create(&models.LicenseUser{UserID: "license-1", AppID: "app-1", Username: "alice", PasswordHash: "hash", DeviceID: "device-old"}).Error)
	logs := []models.UnbindLog{
		{UnbindLogID: "unbind-approve", UserID: "owner", AppID: "app-1", LicenseUserID: "license-1", Username: "alice", OldDeviceID: "device-old", Method: "admin", Status: models.UnbindLogStatusPending, CreatedAt: now},
		{UnbindLogID: "unbind-reject", UserID: "owner", AppID: "app-1", LicenseUserID: "license-1", Username: "alice", OldDeviceID: "device-two", Method: "user", Status: models.UnbindLogStatusPending, CreatedAt: now.Add(-24 * time.Hour)},
		{UnbindLogID: "unbind-system", UserID: "owner", AppID: "app-1", LicenseUserID: "license-1", Username: "alice", Method: "system", Status: models.UnbindLogStatusApproved, CreatedAt: now},
	}
	require.NoError(t, db.Create(&logs).Error)

	result, err := service.ListUnbindLogs("owner", UnbindLogFilters{AppID: "app-1", Keyword: "device", Method: "admin"}, 1, 10)
	require.NoError(t, err)
	require.Equal(t, int64(1), result.Total)
	require.Equal(t, "unbind-approve", result.Items[0].UnbindLogID)

	stats, err := service.GetUnbindLogStats("owner", "app-1", now)
	require.NoError(t, err)
	require.Equal(t, int64(3), stats.Total)
	require.Equal(t, int64(1), stats.AdminCount)
	require.Equal(t, int64(1), stats.UserCount)
	require.Equal(t, int64(1), stats.SystemCount)
	require.Equal(t, int64(2), stats.TodayCount)

	adminName, err := service.FindAdminName("owner")
	require.NoError(t, err)
	approveItem, err := service.GetUnbindLogForUser("unbind-approve", "owner")
	require.NoError(t, err)
	require.NoError(t, service.ApproveUnbindLog(approveItem, adminName, now))
	var licenseUser models.LicenseUser
	require.NoError(t, db.Where("user_id = ?", "license-1").First(&licenseUser).Error)
	require.Empty(t, licenseUser.DeviceID)
	require.NoError(t, db.Where("unbind_log_id = ?", "unbind-approve").First(approveItem).Error)
	require.Equal(t, models.UnbindLogStatusApproved, approveItem.Status)
	require.Equal(t, "Admin", approveItem.ProcessedBy)

	rejectItem, err := service.GetUnbindLogForUser("unbind-reject", "owner")
	require.NoError(t, err)
	require.NoError(t, service.RejectUnbindLog(rejectItem, adminName, now))
	require.NoError(t, db.Where("unbind_log_id = ?", "unbind-reject").First(rejectItem).Error)
	require.Equal(t, models.UnbindLogStatusRejected, rejectItem.Status)
	require.ErrorIs(t, service.ApproveUnbindLog(approveItem, adminName, now.Add(time.Minute)), ErrLogManagementUnbindStateConflict)
	require.ErrorIs(t, service.RejectUnbindLog(rejectItem, adminName, now.Add(time.Minute)), ErrLogManagementUnbindStateConflict)
}

func TestLogManagementServiceApproveUnbindRollsBackWhenLicenseUserIsMissing(t *testing.T) {
	db := setupLogManagementServiceTestDB(t)
	service := NewLogManagementService(db)
	now := time.Date(2026, 5, 15, 10, 0, 0, 0, time.UTC)
	item := &models.UnbindLog{
		UnbindLogID: "unbind-missing-user", UserID: "owner", AppID: "app-1", LicenseUserID: "missing",
		Status: models.UnbindLogStatusPending,
	}
	require.NoError(t, db.Create(item).Error)

	require.ErrorIs(t, service.ApproveUnbindLog(item, "Admin", now), ErrLogManagementLicenseUserNotFound)
	var stored models.UnbindLog
	require.NoError(t, db.Where("unbind_log_id = ?", item.UnbindLogID).First(&stored).Error)
	require.Equal(t, models.UnbindLogStatusPending, stored.Status)
}

func TestLogManagementServiceCompensationListStatsCreateApproveAndReject(t *testing.T) {
	db := setupLogManagementServiceTestDB(t)
	service := NewLogManagementService(db)
	now := time.Date(2026, 5, 15, 10, 0, 0, 0, time.UTC)
	require.NoError(t, db.Create(&models.User{UserID: "owner", Username: "Admin", PasswordHash: "hash"}).Error)
	require.NoError(t, db.Create(&models.LicenseUser{UserID: "license-1", AppID: "app-1", Username: "alice", PasswordHash: "hash", BalanceTime: 100, BalancePoints: 10}).Error)
	records := []models.CompensationRecord{
		{RecordID: "comp-pending", UserID: "owner", AppID: "app-1", LicenseUserID: "license-1", Username: "alice", Type: "time", TimeValue: 30, PointsValue: 0, Reason: "outage", Status: models.CompensationStatusPending, CreatedAt: now},
		{RecordID: "comp-approved", UserID: "owner", AppID: "app-1", LicenseUserID: "license-1", Username: "alice", Type: "points", TimeValue: 0, PointsValue: 1, Reason: "old", Status: models.CompensationStatusApproved, CreatedAt: now.Add(-24 * time.Hour)},
		{RecordID: "comp-rejected", UserID: "owner", AppID: "app-1", LicenseUserID: "license-1", Username: "alice", Type: "time", Reason: "bad", Status: models.CompensationStatusRejected, CreatedAt: now},
	}
	require.NoError(t, db.Create(&records).Error)

	result, err := service.ListCompensationRecords("owner", CompensationFilters{AppID: "app-1", Keyword: "outage", Status: models.CompensationStatusPending}, 1, 10)
	require.NoError(t, err)
	require.Equal(t, int64(1), result.Total)
	require.Equal(t, "comp-pending", result.Items[0].RecordID)

	stats, err := service.GetCompensationStats("owner", "app-1", now)
	require.NoError(t, err)
	require.Equal(t, int64(3), stats.Total)
	require.Equal(t, int64(1), stats.Pending)
	require.Equal(t, int64(1), stats.Approved)
	require.Equal(t, int64(1), stats.Rejected)
	require.Equal(t, int64(0), stats.TotalTime)
	require.Equal(t, int64(1), stats.TotalPoints)
	require.Equal(t, int64(2), stats.TodayCount)
	require.Equal(t, int64(1), stats.UserCount)

	licenseUser, err := service.FindLicenseUserForApp("license-1", "app-1")
	require.NoError(t, err)
	created := &models.CompensationRecord{RecordID: "comp-created", UserID: "owner", AppID: "app-1", LicenseUserID: licenseUser.UserID, Username: licenseUser.Username, Type: "points", PointsValue: 9, Reason: "manual", Status: models.CompensationStatusPending, OperatorID: "owner", OperatorName: "Admin"}
	require.NoError(t, service.CreateCompensationRecord(created))
	stored, err := service.GetCompensationForUser("comp-created", "owner")
	require.NoError(t, err)
	require.Equal(t, "alice", stored.Username)

	adminName, err := service.FindAdminName("owner")
	require.NoError(t, err)
	pending, err := service.GetCompensationForUser("comp-pending", "owner")
	require.NoError(t, err)
	require.NoError(t, service.ApproveCompensation(pending, "owner", adminName, now))
	require.NoError(t, db.Where("user_id = ?", "license-1").First(licenseUser).Error)
	require.Equal(t, 130, licenseUser.BalanceTime)
	require.Equal(t, 10, licenseUser.BalancePoints)
	var balanceLog models.BalanceLog
	require.NoError(t, db.Where("related_id = ?", "comp-pending").First(&balanceLog).Error)
	require.Equal(t, models.BalanceLogTypeCompensate, balanceLog.Type)
	require.Equal(t, 100, balanceLog.BeforeTime)
	require.Equal(t, 130, balanceLog.AfterTime)
	err = service.ApproveCompensation(pending, "owner", adminName, now.Add(time.Minute))
	require.Error(t, err, "已审批补偿不能再次发放")
	require.NoError(t, db.Where("user_id = ?", "license-1").First(licenseUser).Error)
	require.Equal(t, 130, licenseUser.BalanceTime)
	require.Equal(t, 10, licenseUser.BalancePoints)

	require.NoError(t, service.RejectCompensation(stored, "owner", adminName, now))
	require.NoError(t, db.Where("record_id = ?", "comp-created").First(stored).Error)
	require.Equal(t, models.CompensationStatusRejected, stored.Status)

	_, err = service.FindLicenseUserForApp("missing", "app-1")
	require.True(t, errors.Is(err, ErrLogManagementLicenseUserNotFound))
}

func TestLogManagementServiceRejectCompensationRequiresPendingState(t *testing.T) {
	db := setupLogManagementServiceTestDB(t)
	service := NewLogManagementService(db)
	record := &models.CompensationRecord{RecordID: "comp-reject-race", UserID: "owner", AppID: "app-1", LicenseUserID: "license-1", Type: "time", TimeValue: 10, Status: models.CompensationStatusApproved}
	require.NoError(t, db.Create(record).Error)
	require.Error(t, service.RejectCompensation(record, "owner", "Admin", time.Now()))

	var stored models.CompensationRecord
	require.NoError(t, db.First(&stored, "record_id = ?", record.RecordID).Error)
	require.Equal(t, models.CompensationStatusApproved, stored.Status)
}

func TestLogManagementServiceSalesRecordsListAndStats(t *testing.T) {
	db := setupLogManagementServiceTestDB(t)
	service := NewLogManagementService(db)
	now := time.Date(2026, 5, 15, 10, 0, 0, 0, time.UTC)
	records := []models.SalesRecord{
		{RecordID: "sales-1", UserID: "owner", AppID: "app-1", OrderNo: "SO-ALPHA", OrderType: "product", PaymentMethod: "alipay", BuyerID: "buyer-1", BuyerName: "Alice", Amount: 100, Profit: 40, Commission: 5, CreatedAt: now},
		{RecordID: "sales-2", UserID: "owner", AppID: "app-1", OrderNo: "SO-BETA", OrderType: "card", PaymentMethod: "wxpay", BuyerID: "buyer-2", BuyerName: "Bob", Amount: 50, Profit: 20, Commission: 2, CreatedAt: now.Add(-24 * time.Hour)},
		{RecordID: "sales-3", UserID: "owner", AppID: "app-2", OrderNo: "SO-GAMMA", OrderType: "product", PaymentMethod: "alipay", BuyerID: "buyer-3", BuyerName: "Alice", Amount: 70, Profit: 30, Commission: 3, CreatedAt: now},
	}
	require.NoError(t, db.Create(&records).Error)

	result, err := service.ListSalesRecords("owner", SalesRecordFilters{AppID: "app-1", OrderType: "product", PaymentMethod: "alipay", Keyword: "alpha"}, 1, 10)
	require.NoError(t, err)
	require.Equal(t, int64(1), result.Total)
	require.Equal(t, "sales-1", result.Items[0].RecordID)

	stats, err := service.GetSalesStats("owner", "app-1", now)
	require.NoError(t, err)
	require.Equal(t, int64(2), stats.TotalCount)
	require.InDelta(t, 150, stats.TotalAmount, 0.001)
	require.InDelta(t, 60, stats.TotalProfit, 0.001)
	require.InDelta(t, 7, stats.TotalCommission, 0.001)
	require.Equal(t, int64(1), stats.TodayCount)
	require.InDelta(t, 100, stats.TodayAmount, 0.001)
}
