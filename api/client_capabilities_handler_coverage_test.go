/******************************************************************************
 *  File: api/client_capabilities_handler_coverage_test.go
 *  Description: Supplementary coverage tests for client_capabilities_handler
 *
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-08-26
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

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"hexlm/database/models"
	"hexlm/internal/kit"
)

func TestClientGetAuthMethodsAndCapabilitiesReportConfiguredOptions(t *testing.T) {
	db, app, _, _ := setupClientAuthTestEnv(t)
	app.AuthMethods = "email,sms,security,device,card,manual"
	app.LoginMode = "account,card"
	app.AllowRegister = true
	app.BindDevice = true
	app.AllowMultiInstance = true
	app.AllowMultiDevice = true
	app.MaxInstances = 3
	app.MaxDevices = 4
	app.AllowTrial = true
	app.TrialTime = 60
	app.TrialPoints = 12
	app.TrialCardType = "time"
	app.DefaultUnbindQuota = 2
	app.UnbindCost = 5
	app.UnbindCostTime = 10
	app.MaxUnbindsDaily = 6
	app.CaptchaScenes = "login,register"
	app.ResetCodeCooldown = 11
	app.ResetCodeDailyLimit = 7
	app.ResetDailyLimit = 8
	require.NoError(t, db.Model(&models.App{}).Where("app_id = ?", app.AppID).Updates(map[string]any{
		"auth_methods": app.AuthMethods, "login_mode": app.LoginMode, "allow_register": app.AllowRegister,
		"bind_device": app.BindDevice, "allow_multi_instance": app.AllowMultiInstance,
		"allow_multi_device": app.AllowMultiDevice, "max_instances": app.MaxInstances, "max_devices": app.MaxDevices,
		"allow_trial": app.AllowTrial, "trial_time": app.TrialTime, "trial_points": app.TrialPoints,
		"trial_card_type": app.TrialCardType, "default_unbind_quota": app.DefaultUnbindQuota,
		"unbind_cost": app.UnbindCost, "unbind_cost_time": app.UnbindCostTime, "max_unbinds_daily": app.MaxUnbindsDaily,
		"captcha_scenes": app.CaptchaScenes, "reset_code_cooldown": app.ResetCodeCooldown,
		"reset_code_daily_limit": app.ResetCodeDailyLimit, "reset_daily_limit": app.ResetDailyLimit,
	}).Error)
	for _, cfg := range []models.SystemConfig{
		{ID: "cfg-email-enabled", Key: "email_enabled", Value: "true", Category: "email"},
		{ID: "cfg-sms-enabled", Key: "sms_enabled", Value: "true", Category: "sms"},
	} {
		require.NoError(t, db.Create(&cfg).Error)
	}
	withApp := func(c *gin.Context, _ *http.Request) { c.Set("app", &app) }

	response := invokeJSONHandler(t, ClientGetAuthMethods, http.MethodGet, "/client/auth/methods", nil, withApp)
	require.Equal(t, http.StatusOK, response.Code)
	methods := decodeJSONBody(t, response)["data"].(map[string]any)["methods"].([]any)
	require.Len(t, methods, 6)
	require.Equal(t, "email", methods[0].(map[string]any)["method"])
	require.Equal(t, float64(11), decodeJSONBody(t, response)["data"].(map[string]any)["rate_limits"].(map[string]any)["code_cooldown"])

	response = invokeJSONHandler(t, ClientGetAuthCapabilities, http.MethodGet, "/client/auth/capabilities", nil, withApp)
	require.Equal(t, http.StatusOK, response.Code)
	body := decodeJSONBody(t, response)["data"].(map[string]any)
	auth := body["auth"].(map[string]any)
	require.True(t, auth["account_login_enabled"].(bool))
	require.True(t, auth["card_login_enabled"].(bool))
	require.True(t, auth["email_enabled"].(bool))
	require.True(t, auth["sms_enabled"].(bool))
	require.True(t, body["trial"].(map[string]any)["enabled"].(bool))
	require.Equal(t, float64(4), body["device"].(map[string]any)["max_devices"])
}

func TestClientGetAuthHandlersAndServiceStatusRejectMissingApp(t *testing.T) {
	for _, handler := range []gin.HandlerFunc{ClientGetAuthMethods, ClientGetAuthCapabilities, ClientServiceStatus} {
		response := invokeJSONHandler(t, handler, http.MethodGet, "/client", nil, nil)
		require.Equal(t, http.StatusOK, response.Code)
		require.Equal(t, float64(kit.CodeAppAuthFailed), decodeJSONBody(t, response)["code"])
	}
}

func TestClientServiceStatusReportsActiveAndUnavailableApps(t *testing.T) {
	_, app, _, _ := setupClientAuthTestEnv(t)
	app.Version = "2.1.0"
	app.MinVersion = "1.5.0"
	app.HeartbeatInterval = 45
	withApp := func(c *gin.Context, _ *http.Request) { c.Set("app", &app) }

	response := invokeJSONHandler(t, ClientServiceStatus, http.MethodGet, "/client/service-status", nil, withApp)
	require.Equal(t, http.StatusOK, response.Code)
	data := decodeJSONBody(t, response)["data"].(map[string]any)
	require.True(t, data["available"].(bool))
	require.Equal(t, "服务可用", data["message"])
	require.Equal(t, "2.1.0", data["version"])

	app.Status = "disabled"
	response = invokeJSONHandler(t, ClientServiceStatus, http.MethodGet, "/client/service-status", nil, withApp)
	require.Equal(t, http.StatusOK, response.Code)
	data = decodeJSONBody(t, response)["data"].(map[string]any)
	require.False(t, data["available"].(bool))
	require.Equal(t, "应用当前不可用", data["message"])
}
