/******************************************************************************
 *  File: api/client_trial_edge_coverage_test.go
 *  Description: Supplementary coverage tests for client_trial_edge
 *
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-08-24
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

	"hexlm/database/models"
	"hexlm/internal/kit"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestClientTrialLoginRecordsUsernameGenerationFailure(t *testing.T) {
	db, app, _, _ := setupClientAuthTestEnv(t)
	app.AllowTrial = true
	require.NoError(t, db.Migrator().DropTable(&models.LicenseUser{}))

	response := invokeJSONHandler(t, ClientTrialLogin, http.MethodPost, "/client/trial-login", map[string]any{
		"device_id":   "trial-generation-failure",
		"device_info": "Windows 11",
	}, func(c *gin.Context, request *http.Request) {
		request.RemoteAddr = "127.0.0.101:12345"
		c.Set("app", &app)
	})
	assertBusinessError(t, response, kit.CodeSystemError, kit.GetErrorMessage(kit.CodeSystemError))

	var loginLog models.LoginLog
	require.NoError(t, db.Where("app_id = ? AND device_id = ?", app.AppID, "trial-generation-failure").First(&loginLog).Error)
	require.Equal(t, trialLoginStatusFailed, loginLog.Status)
	require.Equal(t, "生成试用账号失败", loginLog.ErrorMsg)
	require.Empty(t, loginLog.Username)
}

func TestClientTrialLoginRecordsSessionCreationFailureWithGeneratedUser(t *testing.T) {
	db, app, _, _ := setupClientAuthTestEnv(t)
	app.AllowTrial = true
	require.NoError(t, db.Migrator().DropTable(&models.Session{}))

	response := invokeJSONHandler(t, ClientTrialLogin, http.MethodPost, "/client/trial-login", map[string]any{
		"device_id":   "trial-session-failure",
		"device_info": "Windows 11",
	}, func(c *gin.Context, request *http.Request) {
		request.RemoteAddr = "127.0.0.102:12345"
		c.Set("app", &app)
	})
	assertBusinessError(t, response, kit.CodeSystemError, kit.GetErrorMessage(kit.CodeSystemError))

	var loginLog models.LoginLog
	require.NoError(t, db.Where("app_id = ? AND device_id = ?", app.AppID, "trial-session-failure").First(&loginLog).Error)
	require.Equal(t, trialLoginStatusFailed, loginLog.Status)
	require.Equal(t, "会话创建失败", loginLog.ErrorMsg)
	require.NotEmpty(t, loginLog.Username)
}
