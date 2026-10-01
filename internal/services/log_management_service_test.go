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
		&models.BalanceLog{},
		&models.SalesRecord{},
		&models.Agent{},
		&models.User{},
		&models.App{},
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
		{"balance_logs", "idx_balance_logs_user_app_created"},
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
		{"balance_logs", "idx_balance_logs_user_created"},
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

	require.NoError(t, db.Create(&models.SalesRecord{RecordID: "stats-sales", UserID: "owner", AppID: "app", CreatedAt: now, Amount: 1, Profit: 1, Commission: 1}).Error)

	var queryCount atomic.Int32
	require.NoError(t, db.Callback().Query().Before("gorm:query").Register("count_log_statistics_queries", func(*gorm.DB) {
		queryCount.Add(1)
	}))
	require.NoError(t, db.Callback().Row().Before("gorm:row").Register("count_log_statistics_rows", func(*gorm.DB) {
		queryCount.Add(1)
	}))

	_, err := service.GetSalesStats("owner", "app", now)
	require.NoError(t, err)
	require.Equal(t, int32(1), queryCount.Load())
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

	operationLogs, err := service.ListOperationLogs("owner-ip", OperationLogFilters{}, 1, 20)
	require.NoError(t, err)
	require.Len(t, operationLogs.Items, 1)
	require.Equal(t, "内网地址", operationLogs.Items[0].Location)
	require.Empty(t, operationLogs.Items[0].Carrier)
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

func TestLogManagementServiceBalanceLogsList(t *testing.T) {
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

func TestLogManagementServiceOperationLogsIncludeTheOwnersEnterpriseAdmins(t *testing.T) {
	db := setupLogManagementServiceTestDB(t)
	service := NewLogManagementService(db)
	require.NoError(t, db.Session(&gorm.Session{SkipHooks: true}).Create(&[]models.App{
		{AppID: "line-own", UserID: "owner", Name: "Own"},
		{AppID: "line-other", UserID: "other", Name: "Other"},
	}).Error)
	labOrg := "org-lab"
	require.NoError(t, db.Create(&[]models.User{
		{UserID: "org-admin", Username: "lab_admin", PasswordHash: "x", Role: models.UserRoleOrgAdmin, OrganizationID: &labOrg},
		{UserID: "other-admin", Username: "far_admin", PasswordHash: "x", Role: models.UserRoleOrgAdmin},
	}).Error)
	require.NoError(t, db.Create(&[]models.OperationLog{
		{LogID: "op-owner", UserID: "owner", AppID: "line-own", Module: EnterpriseAuditModule, Action: "grant", TargetID: "org-lab", Detail: "owner grant"},
		{LogID: "op-org-admin", UserID: "org-admin", AppID: "line-own", Module: EnterpriseAuditModule, Action: "ungrant", TargetID: "org-lab", Detail: "admin ungrant"},
		{LogID: "op-org-admin-other-org", UserID: "org-admin", AppID: "line-own", Module: EnterpriseAuditModule, Action: "grant", TargetID: "org-office", Detail: "office grant"},
		{LogID: "op-foreign-admin", UserID: "other-admin", AppID: "line-other", Module: EnterpriseAuditModule, Action: "grant", TargetID: "org-far", Detail: "far grant"},
	}).Error)

	result, err := service.ListOperationLogs("owner", OperationLogFilters{}, 1, 20)
	require.NoError(t, err)
	ids := []string{}
	for _, item := range result.Items {
		ids = append(ids, item.LogID)
		if item.LogID == "op-org-admin" {
			require.Equal(t, models.UserRoleOrgAdmin, item.OperatorRole)
			require.Equal(t, "lab_admin", item.OperatorUsername)
		}
	}
	require.ElementsMatch(t, []string{"op-owner", "op-org-admin", "op-org-admin-other-org"}, ids, "another owner's enterprise admins stay out")

	result, err = service.ListOperationLogs("owner", OperationLogFilters{OrganizationID: "org-lab"}, 1, 20)
	require.NoError(t, err)
	require.EqualValues(t, 2, result.Total)

	// Enterprise operations fall under the same action groups as the rest of the log.
	require.NoError(t, db.Create(&models.OperationLog{LogID: "op-new-admin", UserID: "owner", AppID: "line-own", Module: EnterpriseAuditModule, Action: "create_admin", TargetID: "org-lab"}).Error)
	result, err = service.ListOperationLogs("owner", OperationLogFilters{ActionGroup: "account_permission"}, 1, 20)
	require.NoError(t, err)
	require.Len(t, result.Items, 1)
	require.Equal(t, "op-new-admin", result.Items[0].LogID)
	result, err = service.ListOperationLogs("owner", OperationLogFilters{ActionGroup: "data_change", OrganizationID: "org-lab"}, 1, 20)
	require.NoError(t, err)
	require.EqualValues(t, 2, result.Total, "grant and ungrant change the list")
}
