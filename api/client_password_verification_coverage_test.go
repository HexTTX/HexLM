/******************************************************************************
 *  File: api/client_password_verification_coverage_test.go
 *  Description: Supplementary coverage tests for client_password_verification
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
	"testing"

	"hexlm/database/models"
	"hexlm/internal/kit"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestSendVerificationCodeRejectsInvalidRequests(t *testing.T) {
	resp := invokeJSONHandler(t, SendVerificationCode, http.MethodPost, "/client/verification/send", map[string]any{
		"type":   "register",
		"target": "user@example.com",
	}, nil)
	require.Equal(t, float64(kit.CodeAppAuthFailed), decodeJSONBody(t, resp)["code"])

	env := setupManualResetTestEnv(t)
	env.app.CaptchaScenes = "register"
	tests := []struct {
		name    string
		payload map[string]any
		want    kit.ErrorCode
	}{
		{name: "malformed payload", payload: map[string]any{"type": "register"}, want: kit.CodeParamError},
		{name: "disabled scene", payload: map[string]any{"type": "login", "target": "user@example.com"}, want: kit.CodeVerificationSceneDisabled},
		{name: "mismatched method", payload: map[string]any{"type": "register", "target": "user@example.com", "method": "sms"}, want: kit.CodeParamError},
		{name: "unsupported method", payload: map[string]any{"type": "register", "target": "13800000000", "method": "push"}, want: kit.CodeParamError},
		{name: "invalid email", payload: map[string]any{"type": "register", "target": "not-an-email@", "method": "email"}, want: kit.CodeEmailFormatError},
		{name: "email disabled", payload: map[string]any{"type": "register", "target": "user@example.com"}, want: kit.CodeEmailVerifyDisabled},
		{name: "invalid phone", payload: map[string]any{"type": "register", "target": "123", "method": "sms"}, want: kit.CodePhoneFormatError},
		{name: "sms disabled", payload: map[string]any{"type": "register", "target": "13800000000", "method": "sms"}, want: kit.CodeSmsVerifyDisabled},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			resp := invokeJSONHandler(t, SendVerificationCode, http.MethodPost, "/client/verification/send", testCase.payload, func(c *gin.Context, _ *http.Request) {
				c.Set("app", &env.app)
			})
			require.Equal(t, http.StatusOK, resp.Code)
			require.Equal(t, float64(testCase.want), decodeJSONBody(t, resp)["code"])
		})
	}
}

func TestSendVerificationCodePublishesSuccessfulDelivery(t *testing.T) {
	env := setupManualResetTestEnv(t)
	captured := configureEmailResetTest(t, env, nil)
	env.app.CaptchaScenes = "register"

	resp := invokeJSONHandler(t, SendVerificationCode, http.MethodPost, "/client/verification/send", map[string]any{
		"type":   "register",
		"target": "verification-coverage@example.com",
	}, func(c *gin.Context, _ *http.Request) {
		c.Set("app", &env.app)
	})

	require.Equal(t, http.StatusOK, resp.Code)
	require.Equal(t, float64(100), decodeJSONBody(t, resp)["code"])
	require.Equal(t, []string{"verification-coverage@example.com"}, captured.to)

	var verificationCode models.VerificationCode
	require.NoError(t, env.db.Where("app_id = ? AND type = ? AND target = ?", env.app.AppID, "register", "verification-coverage@example.com").First(&verificationCode).Error)
	require.Equal(t, models.VerificationCodeStatusSuccess, verificationCode.Status)
	require.NotEmpty(t, verificationCode.Code)
	require.NotEmpty(t, verificationCode.CodeSalt)
}

func TestSendVerificationCodeMarksFailedDelivery(t *testing.T) {
	env := setupManualResetTestEnv(t)
	configureEmailResetTest(t, env, errors.New("provider unavailable"))
	env.app.CaptchaScenes = "register"

	resp := invokeJSONHandler(t, SendVerificationCode, http.MethodPost, "/client/verification/send", map[string]any{
		"type":   "register",
		"target": "failed-verification@example.com",
	}, func(c *gin.Context, _ *http.Request) {
		c.Set("app", &env.app)
	})

	require.Equal(t, http.StatusOK, resp.Code)
	require.Equal(t, float64(kit.CodeSendFailed), decodeJSONBody(t, resp)["code"])

	var verificationCode models.VerificationCode
	require.NoError(t, env.db.Where("app_id = ? AND type = ? AND target = ?", env.app.AppID, "register", "failed-verification@example.com").First(&verificationCode).Error)
	require.Equal(t, models.VerificationCodeStatusFailed, verificationCode.Status)
	require.Equal(t, "provider unavailable", verificationCode.DeliveryError)
}
