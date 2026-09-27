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
	require.NoError(t, db.AutoMigrate(&models.OperationLog{}, &models.User{}))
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
