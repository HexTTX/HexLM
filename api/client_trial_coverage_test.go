/******************************************************************************
 *  File: api/client_trial_coverage_test.go
 *  Description: Supplementary coverage tests for client_trial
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
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"hexlm/database/models"
	"hexlm/internal/kit"
	"hexlm/internal/services"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestValidateForcedTrialClientVersionRejectsMissingApp(t *testing.T) {
	require.EqualError(t, validateForcedTrialClientVersion(nil, "1.0.0"), "应用配置不能为空")
	for _, app := range []*models.App{
		{ForceUpdate: true, MinVersion: "  "},
		{ForceUpdate: false, MinVersion: "2.0.0"},
	} {
		require.NoError(t, validateForcedTrialClientVersion(app, ""))
	}
}

func TestResolveTrialLoginUserAcceptsCompleteResult(t *testing.T) {
	recorder := httptest.NewRecorder()
	response, _ := gin.CreateTestContext(recorder)
	user := &models.LicenseUser{UserID: "trial-user", Username: "trial"}
	got, ok := resolveTrialLoginUser(response, &services.CreateTrialLoginSessionResult{User: user})
	require.True(t, ok)
	require.Same(t, user, got)
}

func TestTrialLoginErrorMessageMapsServiceFailures(t *testing.T) {
	tests := []struct {
		err     error
		message string
	}{
		{services.ErrTrialUsernameGenerate, "生成试用账号失败"},
		{services.ErrTrialUserCreate, "创建试用账号失败"},
		{services.ErrTrialSessionCreate, "会话创建失败"},
		{services.ErrTrialLoginMetadataUpdate, "更新登录信息失败"},
		{services.ErrTrialRecordCreate, "创建试用记录失败"},
		{errors.New("unexpected failure"), "创建试用账号失败"},
	}
	for _, tt := range tests {
		t.Run(tt.message, func(t *testing.T) {
			require.Equal(t, tt.message, trialLoginErrorMessage(errors.Join(errors.New("wrapped"), tt.err)))
		})
	}
}

func TestResolveTrialLoginUserWritesSystemErrorForIncompleteResult(t *testing.T) {
	recorder := httptest.NewRecorder()
	response, _ := gin.CreateTestContext(recorder)
	_, ok := resolveTrialLoginUser(response, &services.CreateTrialLoginSessionResult{SessionToken: "token"})
	require.False(t, ok)
	assertBusinessError(t, recorder, kit.CodeSystemError, kit.GetErrorMessage(kit.CodeSystemError))
}

func TestClientTrialLoginRejectsMissingAppDisabledTrialAndInvalidRequest(t *testing.T) {
	gin.SetMode(gin.TestMode)

	missingApp := invokeJSONHandler(t, ClientTrialLogin, http.MethodPost, "/client/trial-login", map[string]any{
		"device_id": "trial-missing-app",
	}, nil)
	assertBusinessError(t, missingApp, kit.CodeAppAuthFailed, kit.GetErrorMessage(kit.CodeAppAuthFailed))

	disabledApp := &models.App{AppID: "trial-disabled", AllowTrial: false}
	disabledTrial := invokeJSONHandler(t, ClientTrialLogin, http.MethodPost, "/client/trial-login", map[string]any{
		"device_id": "trial-disabled",
	}, func(c *gin.Context, _ *http.Request) {
		c.Set("app", disabledApp)
	})
	assertBusinessError(t, disabledTrial, kit.CodeForbidden, "当前应用未开启试用")

	invalidRequest := httptest.NewRequest(http.MethodPost, "/client/trial-login", nil)
	invalidResponse := httptest.NewRecorder()
	invalidContext, _ := gin.CreateTestContext(invalidResponse)
	invalidContext.Request = invalidRequest
	invalidContext.Set("app", &models.App{AppID: "trial-invalid-request", AllowTrial: true})
	ClientTrialLogin(invalidContext)
	assertBusinessError(t, invalidResponse, kit.CodeParamError, kit.GetErrorMessage(kit.CodeParamError))
}

func TestClientTrialLoginRecordsVersionDeviceAndQuotaRejections(t *testing.T) {
	db, app, _, _ := setupClientAuthTestEnv(t)
	app.AllowTrial = true

	previousLimiter := kit.CurrentRateLimiter()
	kit.SetGlobalRateLimiter(kit.NewDisabledRateLimiter())
	t.Cleanup(func() { kit.SetGlobalRateLimiter(previousLimiter) })

	app.ForceUpdate = true
	app.MinVersion = "2.0.0"
	versionRejected := invokeJSONHandler(t, ClientTrialLogin, http.MethodPost, "/client/trial-login", map[string]any{
		"device_id":      "trial-outdated-version",
		"device_info":    "Windows 11",
		"client_version": "1.0.0",
	}, func(c *gin.Context, request *http.Request) {
		request.RemoteAddr = "127.0.0.91:12345"
		c.Set("app", &app)
	})
	assertBusinessError(t, versionRejected, kit.CodeParamError, "客户端版本过低，最低要求：2.0.0")

	var versionLog models.LoginLog
	require.NoError(t, db.Where("device_id = ?", "trial-outdated-version").First(&versionLog).Error)
	require.Equal(t, trialLoginStatusFailed, versionLog.Status)
	require.Equal(t, "客户端版本过低，最低要求：2.0.0", versionLog.ErrorMsg)

	now := time.Now()
	require.NoError(t, db.Create(&models.DeviceBlacklist{
		BlacklistID: "trial-coverage-blacklist",
		AppID:       app.AppID,
		DeviceID:    "trial-banned-device",
		BannedAt:    now,
		Status:      models.BlacklistStatusActive,
	}).Error)
	app.ForceUpdate = false
	deviceRejected := invokeJSONHandler(t, ClientTrialLogin, http.MethodPost, "/client/trial-login", map[string]any{
		"device_id":      "trial-banned-device",
		"device_info":    "Windows 11",
		"client_version": "2.0.0",
	}, func(c *gin.Context, request *http.Request) {
		request.RemoteAddr = "127.0.0.92:12345"
		c.Set("app", &app)
	})
	assertBusinessError(t, deviceRejected, kit.CodeDeviceBanned, kit.GetErrorMessage(kit.CodeDeviceBanned))

	var deviceLog models.LoginLog
	require.NoError(t, db.Where("device_id = ?", "trial-banned-device").First(&deviceLog).Error)
	require.Equal(t, "设备已被封禁", deviceLog.ErrorMsg)

	app.TrialLimitEnabled = true
	app.TrialLimit = 1
	require.NoError(t, db.Model(&models.App{}).
		Where("app_id = ?", app.AppID).
		Updates(map[string]any{"trial_limit_enabled": true, "trial_limit": 1}).Error)
	require.NoError(t, db.Create(&models.TrialRecord{
		AppID:    app.AppID,
		DeviceID: "trial-quota-rejected",
		IP:       "127.0.0.93",
		Username: "existing-trial-user",
	}).Error)
	quotaRejected := invokeJSONHandler(t, ClientTrialLogin, http.MethodPost, "/client/trial-login", map[string]any{
		"device_id":      "trial-quota-rejected",
		"device_info":    "Windows 11",
		"client_version": "2.0.0",
	}, func(c *gin.Context, request *http.Request) {
		request.RemoteAddr = "127.0.0.93:12345"
		c.Set("app", &app)
	})
	assertBusinessError(t, quotaRejected, kit.CodeTrialLimitReached, "试用次数已达上限")

	var quotaLog models.LoginLog
	require.NoError(t, db.Where("device_id = ?", "trial-quota-rejected").First(&quotaLog).Error)
	require.Equal(t, "试用次数已达上限", quotaLog.ErrorMsg)
}
