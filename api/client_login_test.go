/******************************************************************************
 *  File: api/client_login_test.go
 *  Description: Unit tests for client_login module
 *  
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-05-30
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
	"context"
	"errors"
	"net/http"
	"testing"
	"time"

	"hexlm/config"
	"hexlm/database/models"
	"hexlm/internal/kit"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
	"gorm.io/gorm"
)

func TestClientLoginRejectsMissingAppContext(t *testing.T) {
	gin.SetMode(gin.TestMode)

	resp := invokeJSONHandler(t, ClientLogin, http.MethodPost, "/client/login", map[string]any{
		"authCode":  "account_user",
		"password":  "secret",
		"device_id": "device-login",
	}, nil)

	assertBusinessError(t, resp, kit.CodeAppAuthFailed, "应用认证失败")
}

func TestClientLoginRejectsMissingAuthCodeBeforeModeDispatch(t *testing.T) {
	_, app, _, _ := setupClientAuthTestEnv(t)

	resp := invokeJSONHandler(t, ClientLogin, http.MethodPost, "/client/login", map[string]any{
		"password":  "secret",
		"device_id": "device-login",
	}, func(c *gin.Context, _ *http.Request) {
		c.Set("app", &app)
	})

	assertBusinessError(t, resp, kit.CodeParamError, "参数错误")
}

func TestClientLoginCardModeReturnsSQLiteBusyWhenExplicitAdmissionIsBusy(t *testing.T) {
	_, _, _, _ = setupClientAuthTestEnv(t)
	oldConfig := config.ConfigData
	oldLogger := kit.Logger
	config.ConfigData = config.DefaultConfig()
	config.ConfigData.Database.Type = "sqlite"
	kit.Logger = zap.NewNop()
	t.Cleanup(func() {
		config.ConfigData = oldConfig
		kit.Logger = oldLogger
	})

	release, acquired := kit.TryAcquireSQLiteWriteAdmission()
	require.True(t, acquired)
	defer release()

	app := &models.App{AppID: "app-client-card-login", LoginMode: "card"}
	resp := invokeJSONHandler(t, ClientLogin, http.MethodPost, "/client/login", map[string]any{
		"authCode":  "CARD-CODE",
		"device_id": "device-card-login",
	}, func(c *gin.Context, _ *http.Request) {
		c.Set("app", app)
	})

	require.Equal(t, http.StatusServiceUnavailable, resp.Code)
	require.JSONEq(t, `{"code":503,"message":"SQLite 写入繁忙，请稍后重试"}`, resp.Body.String())
}

func TestClientLoginAccountModeReturnsSQLiteBusyOnlyWhenFinalizationAdmissionIsBusy(t *testing.T) {
	_, app, _, _ := setupClientAuthTestEnv(t)
	oldConfig := config.ConfigData
	oldLimiter := kit.CurrentRateLimiter()
	config.ConfigData = config.DefaultConfig()
	config.ConfigData.Database.Type = "sqlite"
	kit.SetGlobalRateLimiter(kit.NewDisabledRateLimiter())
	t.Cleanup(func() {
		config.ConfigData = oldConfig
		kit.SetGlobalRateLimiter(oldLimiter)
	})

	release, acquired := kit.TryAcquireSQLiteWriteAdmission()
	require.True(t, acquired)
	defer release()

	resp := invokeJSONHandler(t, ClientLogin, http.MethodPost, "/client/login", map[string]any{
		"authCode":  "account_user",
		"password":  "secret",
		"device_id": "device-account-login",
	}, func(c *gin.Context, _ *http.Request) {
		c.Set("app", &app)
	})

	require.Equal(t, http.StatusServiceUnavailable, resp.Code)
	require.JSONEq(t, `{"code":503,"message":"SQLite 写入繁忙，请稍后重试"}`, resp.Body.String())
}

func TestClientLoginAccountModeReturnsSQLiteBusyWhenFailedCredentialWriteAdmissionIsBusy(t *testing.T) {
	_, app, _, _ := setupClientAuthTestEnv(t)
	oldConfig := config.ConfigData
	oldLimiter := kit.CurrentRateLimiter()
	config.ConfigData = config.DefaultConfig()
	config.ConfigData.Database.Type = "sqlite"
	kit.SetGlobalRateLimiter(kit.NewDisabledRateLimiter())
	t.Cleanup(func() {
		config.ConfigData = oldConfig
		kit.SetGlobalRateLimiter(oldLimiter)
	})

	release, acquired := kit.TryAcquireSQLiteWriteAdmission()
	require.True(t, acquired)
	defer release()

	resp := invokeJSONHandler(t, ClientLogin, http.MethodPost, "/client/login", map[string]any{
		"authCode":  "account_user",
		"password":  "wrong-password",
		"device_id": "device-account-login",
	}, func(c *gin.Context, _ *http.Request) {
		c.Set("app", &app)
	})

	require.Equal(t, http.StatusServiceUnavailable, resp.Code)
	require.JSONEq(t, `{"code":503,"message":"SQLite 写入繁忙，请稍后重试"}`, resp.Body.String())
}

func TestClientLoginCanceledRequestDoesNotPersistPreAuthAuditLog(t *testing.T) {
	db, app, _, _ := setupClientAuthTestEnv(t)
	oldLimiter := kit.CurrentRateLimiter()
	oldLogger := kit.Logger
	kit.SetGlobalRateLimiter(kit.NewDisabledRateLimiter())
	kit.Logger = zap.NewNop()
	t.Cleanup(func() {
		kit.SetGlobalRateLimiter(oldLimiter)
		kit.Logger = oldLogger
	})

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_ = invokeJSONHandler(t, ClientLogin, http.MethodPost, "/client/login", map[string]any{
		"authCode":  "account_user",
		"password":  "secret",
		"device_id": "device-canceled-login",
	}, func(c *gin.Context, req *http.Request) {
		c.Set("app", &app)
		c.Request = req.WithContext(ctx)
	})

	var auditLogCount int64
	require.NoError(t, db.Model(&models.LoginLog{}).Where("device_id = ?", "device-canceled-login").Count(&auditLogCount).Error)
	require.Zero(t, auditLogCount)
}

func TestClientLoginRollsBackChallengeAndAutoRebindWhenFinalizationFails(t *testing.T) {
	db, app, user, oldSession := setupClientAuthTestEnv(t)
	app.CaptchaScenes = "login"
	require.NoError(t, db.AutoMigrate(&models.VerificationCode{}, &models.UnbindLog{}))
	require.NoError(t, db.Model(&models.LicenseUser{}).Where("user_id = ?", user.UserID).Update("device_id", "device-old").Error)
	require.NoError(t, db.Where("key = ?", models.ConfigEmailEnabled).Assign(models.SystemConfig{
		ID:       models.ConfigEmailEnabled,
		Key:      models.ConfigEmailEnabled,
		Value:    "true",
		Category: "email",
	}).FirstOrCreate(&models.SystemConfig{}).Error)
	verificationCode := &models.VerificationCode{
		AppID:     app.AppID,
		Type:      "login",
		Target:    user.Email,
		Code:      "123456",
		ExpiresAt: time.Now().Add(time.Hour),
	}
	require.NoError(t, db.Create(verificationCode).Error)

	createErr := errors.New("injected account login session create failure")
	const callbackName = "test:client-login-session-create-failure"
	require.NoError(t, db.Callback().Create().Before("gorm:create").Register(callbackName, func(tx *gorm.DB) {
		if _, ok := tx.Statement.Model.(*models.Session); ok {
			_ = tx.AddError(createErr)
		}
	}))
	t.Cleanup(func() {
		require.NoError(t, db.Callback().Create().Remove(callbackName))
	})

	resp := invokeJSONHandler(t, ClientLogin, http.MethodPost, "/client/login", map[string]any{
		"authCode":          user.Username,
		"password":          "secret",
		"device_id":         "device-new",
		"verification_code": verificationCode.Code,
	}, func(c *gin.Context, _ *http.Request) {
		c.Set("app", &app)
	})
	require.Equal(t, http.StatusOK, resp.Code)

	var storedCode models.VerificationCode
	require.NoError(t, db.First(&storedCode, verificationCode.ID).Error)
	require.False(t, storedCode.Used)
	require.Nil(t, storedCode.UsedAt)

	var storedUser models.LicenseUser
	require.NoError(t, db.Where("user_id = ?", user.UserID).First(&storedUser).Error)
	require.Equal(t, "device-old", storedUser.DeviceID)

	var storedOldSession models.Session
	require.NoError(t, db.Where("session_id = ?", oldSession.SessionID).First(&storedOldSession).Error)
	require.Equal(t, models.SessionStatusOnline, storedOldSession.Status)
}
