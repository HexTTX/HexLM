/******************************************************************************
 *  File: api/client_login_coverage_test.go
 *  Description: Supplementary coverage tests for client_login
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
	"net/http/httptest"
	"testing"
	"time"

	"hexlm/database/core"
	"hexlm/database/models"
	"hexlm/internal/services"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func newClientLoginFlowCoverageContext(t *testing.T, app *models.App, request ClientLoginRequest) (*gin.Context, *httptest.ResponseRecorder, *clientAccountLoginFlow) {
	t.Helper()
	gin.SetMode(gin.TestMode)
	recorder := httptest.NewRecorder()
	c := gin.CreateTestContextOnly(recorder, gin.New())
	c.Request = httptest.NewRequest(http.MethodPost, "/client/login", nil)
	c.Request.RemoteAddr = "198.51.100.77:4567"
	c.Set("app", app)
	return c, recorder, newClientAccountLoginFlow(c, app, request)
}

func TestClientAccountLoginFlowRejectAccountCheckFailures(t *testing.T) {
	_, app, user, _ := setupClientAuthTestEnv(t)
	tests := []struct {
		name    string
		failure services.AccountLoginCheckFailure
		user    *models.LicenseUser
		want    bool
		status  int
	}{
		{name: "none", failure: services.AccountLoginCheckFailureNone, user: &user, want: false, status: http.StatusOK},
		{name: "invalid credentials", failure: services.AccountLoginCheckFailureInvalidCredentials, user: &user, want: true, status: http.StatusOK},
		{name: "locked", failure: services.AccountLoginCheckFailureLocked, user: &user, want: true, status: http.StatusOK},
		{name: "locked by failures", failure: services.AccountLoginCheckFailureLockedByFailures, user: &user, want: true, status: http.StatusOK},
		{name: "banned", failure: services.AccountLoginCheckFailureBanned, user: &user, want: true, status: http.StatusOK},
		{name: "unknown", failure: services.AccountLoginCheckFailure("unexpected"), user: &user, want: false, status: http.StatusOK},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			_, recorder, flow := newClientLoginFlowCoverageContext(t, &app, ClientLoginRequest{AuthCode: "coverage-" + testCase.name, DeviceID: "device-test"})
			got := flow.rejectAccountCheckFailure(&services.AccountLoginCheckResult{Failure: testCase.failure, User: testCase.user})
			require.Equal(t, testCase.want, got)
			if testCase.want {
				require.Equal(t, testCase.status, recorder.Code)
			} else {
				require.Equal(t, http.StatusOK, recorder.Code)
			}
		})
	}
}

func TestClientAccountLoginFlowCoversVersionAndDeviceGuards(t *testing.T) {
	_, app, user, _ := setupClientAuthTestEnv(t)
	app.ForceUpdate = true
	app.MinVersion = "2.0.0"
	_, versionRecorder, versionFlow := newClientLoginFlowCoverageContext(t, &app, ClientLoginRequest{AuthCode: user.Username, ClientVersion: "1.0.0"})
	require.False(t, versionFlow.allowClientVersion())
	require.Equal(t, http.StatusOK, versionRecorder.Code)

	require.NoError(t, core.DB.Create(&models.DeviceBlacklist{
		BlacklistID: "login-coverage-blacklist",
		AppID:       app.AppID,
		DeviceID:    "blocked-device",
		BannedAt:    time.Now(),
		Status:      "active",
	}).Error)
	_, deviceRecorder, deviceFlow := newClientLoginFlowCoverageContext(t, &app, ClientLoginRequest{AuthCode: user.Username, DeviceID: "blocked-device"})
	require.False(t, deviceFlow.allowDevice())
	require.Equal(t, http.StatusOK, deviceRecorder.Code)
}

func TestClientAccountLoginFlowCoversChallengeGuards(t *testing.T) {
	_, app, user, _ := setupClientAuthTestEnv(t)
	app.CaptchaScenes = "login"
	_, recorder, flow := newClientLoginFlowCoverageContext(t, &app, ClientLoginRequest{AuthCode: user.Username, DeviceID: "device-test", VerificationCode: "123456"})
	challenge, ok := flow.prepareLoginChallenge(&user, false)
	require.False(t, ok)
	require.Nil(t, challenge)
	require.Equal(t, http.StatusOK, recorder.Code)

	app.CaptchaScenes = ""
	app.AllowExpiredLogin = false
	_, expiredRecorder, expiredFlow := newClientLoginFlowCoverageContext(t, &app, ClientLoginRequest{AuthCode: user.Username})
	challenge, ok = expiredFlow.prepareLoginChallenge(&user, true)
	require.False(t, ok)
	require.Nil(t, challenge)
	require.Equal(t, http.StatusOK, expiredRecorder.Code)

	app.AllowExpiredLogin = true
	_, allowedRecorder, allowedFlow := newClientLoginFlowCoverageContext(t, &app, ClientLoginRequest{AuthCode: user.Username})
	challenge, ok = allowedFlow.prepareLoginChallenge(&user, true)
	require.True(t, ok)
	require.Nil(t, challenge)
	require.Equal(t, http.StatusOK, allowedRecorder.Code)
}
