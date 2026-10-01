/******************************************************************************
 *  File: api/logs_test.go
 *  Description: Unit tests for logs module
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

package api

import (
	"net/http"
	"testing"
	"time"

	"hexlm/database/core"
	"hexlm/database/models"

	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func setupOperationLogAPITestEnv(t *testing.T) *gorm.DB {
	t.Helper()

	oldDB := core.DB
	db, err := gorm.Open(sqlite.Open("file:"+t.Name()+"?mode=memory&cache=shared"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&models.OperationLog{}, &models.User{}, &models.Agent{}, &models.App{}))
	core.DB = db

	t.Cleanup(func() {
		if sqlDB, err := db.DB(); err == nil {
			_ = sqlDB.Close()
		}
		core.DB = oldDB
	})

	return db
}

func TestGetOperationLogsPassesScopeAndActionGroupToLogQuery(t *testing.T) {
	db := setupOperationLogAPITestEnv(t)
	base := time.Date(2026, 5, 15, 10, 0, 0, 0, time.UTC)
	require.NoError(t, db.Create(&[]models.OperationLog{
		{LogID: "op-global", UserID: "owner", AppID: "", Module: "account", Action: "reset_password", Detail: "global action", Success: true, CreatedAt: base.Add(time.Hour)},
		{LogID: "op-app", UserID: "owner", AppID: "app-1", Module: "card", Action: "generate", Detail: "app action", Success: true, CreatedAt: base},
	}).Error)

	resp := invokeJSONHandler(t, GetOperationLogs, http.MethodGet, "/api/v1/logs/operation?scope=global&action_group=account_permission", nil, withSystemWebhookAPIUser("owner"))
	require.Equal(t, http.StatusOK, resp.Code)

	body := decodeJSONBody(t, resp)
	require.Equal(t, float64(1), body["total"])
	items := body["items"].([]any)
	require.Len(t, items, 1)
	require.Equal(t, "op-global", items[0].(map[string]any)["log_id"])
}

func TestGetOperationLogsIncludesTheOwnersAgentsOnly(t *testing.T) {
	db := setupOperationLogAPITestEnv(t)
	base := time.Date(2026, 5, 15, 10, 0, 0, 0, time.UTC)
	require.NoError(t, db.Create(&models.User{UserID: "owner", Username: "owner", Role: models.UserRoleAdmin}).Error)
	require.NoError(t, db.Create(&[]models.Agent{
		{AgentID: "own-agent", UserID: "owner", Name: "华东代理", Username: "east"},
		{AgentID: "gone-agent", UserID: "owner", Name: "已离开代理", Username: "gone"},
		{AgentID: "foreign-agent", UserID: "another-owner", Name: "别家代理", Username: "foreign"},
	}).Error)
	require.NoError(t, db.Where("agent_id = ?", "gone-agent").Delete(&models.Agent{}).Error)
	require.NoError(t, db.Create(&[]models.OperationLog{
		{LogID: "op-owner", UserID: "owner", AppID: "app-1", Module: "card", Action: "issue_trial", Success: true, CreatedAt: base},
		{LogID: "op-agent", UserID: "own-agent", AppID: "app-1", Module: "end_user", Action: "reset_password", Success: true, CreatedAt: base.Add(time.Minute)},
		{LogID: "op-gone", UserID: "gone-agent", AppID: "app-1", Module: "supply_order", Action: "fetch_codes", Success: true, CreatedAt: base.Add(2 * time.Minute)},
		{LogID: "op-foreign", UserID: "foreign-agent", AppID: "app-2", Module: "end_user", Action: "reset_password", Success: true, CreatedAt: base.Add(3 * time.Minute)},
	}).Error)

	resp := invokeJSONHandler(t, GetOperationLogs, http.MethodGet, "/api/v1/logs/operation?scope=all", nil, withSystemWebhookAPIUser("owner"))
	require.Equal(t, http.StatusOK, resp.Code)
	body := decodeJSONBody(t, resp)
	require.Equal(t, float64(3), body["total"], "another owner's agent never shows up")
	operators := map[string][2]any{}
	for _, raw := range body["items"].([]any) {
		item := raw.(map[string]any)
		operators[item["log_id"].(string)] = [2]any{item["operator_display_name"], item["operator_role"]}
	}
	require.Equal(t, [2]any{"华东代理", models.UserRoleAgent}, operators["op-agent"])
	require.Equal(t, [2]any{"已离开代理", models.UserRoleAgent}, operators["op-gone"], "a deleted agent's rows keep his name")
	require.Equal(t, models.UserRoleAdmin, operators["op-owner"][1])

	foreign := decodeJSONBody(t, invokeJSONHandler(t, GetOperationLogs, http.MethodGet, "/api/v1/logs/operation?scope=all", nil, withSystemWebhookAPIUser("another-owner")))
	require.Equal(t, float64(1), foreign["total"])
}
