/******************************************************************************
 *  File: api/manual_reset_test.go
 *  Description: Unit tests for manual_reset module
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

package api

import (
	"bytes"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"regexp"
	"testing"
	"time"

	"hexlm/config"
	"hexlm/database/core"
	"hexlm/database/models"
	"hexlm/internal/kit"

	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/zeebo/blake3"
	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"
)

type manualResetTestEnv struct {
	app     models.App
	user    models.LicenseUser
	token   string
	db      *gorm.DB
	ownerID string
}

func mustEncodePendingCredential(t *testing.T, kind, credential string) string {
	t.Helper()

	encoded, err := kit.EncodeCredentialVerifier(kind, credential)
	require.NoError(t, err)
	return encoded
}

func setupManualResetTestEnv(t *testing.T) *manualResetTestEnv {
	t.Helper()

	gin.SetMode(gin.TestMode)
	require.NoError(t, kit.InitLogger("", "error", false))

	oldDB := core.DB
	oldConfig := config.ConfigData
	oldSecret := kit.SecretKey
	oldLimiter := kit.CurrentRateLimiter()
	oldInstalled := core.IsRuntimeInstalled()

	t.Cleanup(func() {
		if core.DB != nil {
			if sqlDB, err := core.DB.DB(); err == nil {
				require.NoError(t, sqlDB.Close())
			}
		}
		core.DB = oldDB
		config.ConfigData = oldConfig
		kit.SecretKey = oldSecret
		kit.SetGlobalRateLimiter(oldLimiter)
		core.SetRuntimeInstalled(oldInstalled)
	})

	config.ConfigData = config.DefaultConfig()
	config.ConfigData.JWT.Secret = "0123456789abcdef0123456789abcdef"
	config.ConfigData.JWT.Version = 1
	kit.SecretKey = []byte(config.ConfigData.JWT.Secret)
	kit.SetGlobalRateLimiter(kit.NewDisabledRateLimiter())
	core.SetRuntimeInstalled(true)

	dsn := fmt.Sprintf("file:%s?mode=memory&cache=shared", t.Name())
	db, err := gorm.Open(sqlite.Open(dsn), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&models.App{}, &models.User{}, &models.LicenseUser{}, &models.Session{}, &models.Card{}, &models.EmailLog{}, &models.SMSLog{}, &models.VerificationCode{}, &models.VerificationCodeDeliveryLock{}, &models.SystemConfig{}, &models.OperationLog{}, &models.SenderConfig{}))
	core.DB = db

	ownerID := "admin-test-user"
	app := models.App{
		AppID:                "app-manual-test",
		UserID:               ownerID,
		Name:                 "Manual Reset Test App",
		Status:               "active",
		EncryptionMode:       "plain",
		SignKey:              "manual-reset-test-sign-key",
		AuthMethods:          "manual",
		ResetFailMaxAttempts: 2,
		ResetFailLockMinutes: 30,
		ResetDailyLimit:      3,
	}
	require.NoError(t, db.Session(&gorm.Session{SkipHooks: true}).Create(&app).Error)

	oldPasswordHash, err := bcrypt.GenerateFromPassword([]byte("OldPass123"), bcrypt.DefaultCost)
	require.NoError(t, err)

	admin := models.User{
		UserID:       ownerID,
		Username:     "admin",
		PasswordHash: string(oldPasswordHash),
		Role:         models.UserRoleAdmin,
	}
	require.NoError(t, db.Create(&admin).Error)

	user := models.LicenseUser{
		UserID:       "license-user-test",
		AppID:        app.AppID,
		Username:     "manual_user",
		PasswordHash: string(oldPasswordHash),
		Status:       models.UserStatusActive,
	}
	require.NoError(t, db.Create(&user).Error)

	token, refreshToken, err := kit.GenerateTokenPair(ownerID, "admin", models.UserRoleAdmin)
	require.NoError(t, err)
	refreshClaims, err := kit.ParseToken(refreshToken)
	require.NoError(t, err)
	require.NoError(t, db.Create(&models.Session{
		SessionID:       "session-manual-admin",
		AppID:           models.AdminConsoleAppID,
		UserID:          ownerID,
		SessionToken:    refreshClaims.ID,
		Status:          models.SessionStatusOnline,
		LastHeartbeatAt: time.Now(),
	}).Error)

	return &manualResetTestEnv{
		app:     app,
		user:    user,
		token:   token,
		db:      db,
		ownerID: ownerID,
	}
}

func invokeJSONHandler(t *testing.T, handler gin.HandlerFunc, method, path string, body any, setup func(*gin.Context, *http.Request)) *httptest.ResponseRecorder {
	t.Helper()

	var reqBody []byte
	var err error
	if body != nil {
		reqBody, err = json.Marshal(body)
		require.NoError(t, err)
	}

	req := httptest.NewRequest(method, path, bytes.NewReader(reqBody))
	req.Header.Set("Content-Type", "application/json")

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = req

	if setup != nil {
		setup(c, req)
	}

	handler(c)
	return w
}

func performJSONRequest(t *testing.T, router http.Handler, method, path string, body any, headers map[string]string) *httptest.ResponseRecorder {
	t.Helper()

	var reqBody []byte
	var err error
	if body != nil {
		reqBody, err = json.Marshal(body)
		require.NoError(t, err)
	}

	req := httptest.NewRequest(method, path, bytes.NewReader(reqBody))
	req.Header.Set("Content-Type", "application/json")
	for key, value := range headers {
		req.Header.Set(key, value)
	}
	if req.Header.Get("X-App-ID") != "" && req.Header.Get("X-Sign") == "" {
		var app models.App
		if err := core.DB.Where("app_id = ?", req.Header.Get("X-App-ID")).First(&app).Error; err == nil && app.SignKey != "" {
			timestamp := req.Header.Get("X-Timestamp")
			nonce := req.Header.Get("X-Nonce")
			signData := []byte(path + string(reqBody) + timestamp + nonce + app.SignKey)
			digest := blake3.Sum256(signData)
			req.Header.Set("X-Sign", hex.EncodeToString(digest[:]))
		}
	}

	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)
	return w
}

func decodeJSONBody(t *testing.T, w *httptest.ResponseRecorder) map[string]any {
	t.Helper()

	var body map[string]any
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &body))
	return body
}

func reloadLicenseUser(t *testing.T, db *gorm.DB, userID string) models.LicenseUser {
	t.Helper()

	var user models.LicenseUser
	require.NoError(t, db.Where("user_id = ?", userID).First(&user).Error)
	return user
}

func reloadSession(t *testing.T, db *gorm.DB, sessionID string) models.Session {
	t.Helper()

	var session models.Session
	require.NoError(t, db.Where("session_id = ?", sessionID).First(&session).Error)
	return session
}

func createOnlineSession(t *testing.T, db *gorm.DB, appID, userID string) models.Session {
	t.Helper()

	session := models.Session{
		SessionID:       "session-manual-test",
		AppID:           appID,
		UserID:          userID,
		SessionToken:    "session-token-manual-test",
		Status:          models.SessionStatusOnline,
		LastHeartbeatAt: time.Now(),
	}
	require.NoError(t, db.Create(&session).Error)
	return session
}

// emailVerifyCodeRe 提取邮件正文中的 6 位验证码（"您的验证码是：123456"）。
var emailVerifyCodeRe = regexp.MustCompile(`您的验证码是：(\d{6})`)

// extractEmailVerifyCode 从邮件正文中提取明文验证码。验证码不再以明文落库，
// 集成测试需从实际下发的邮件内容中取回明文以驱动后续校验流程。
func extractEmailVerifyCode(t *testing.T, msg string) string {
	t.Helper()
	m := emailVerifyCodeRe.FindStringSubmatch(msg)
	require.Len(t, m, 2, "expected a 6-digit verification code in email body")
	return m[1]
}

func TestGenerateResetCodeStoresManualCode(t *testing.T) {
	env := setupManualResetTestEnv(t)

	w := invokeJSONHandler(t, GenerateResetCode, http.MethodPost, "/api/v1/license/users/"+env.user.UserID+"/generate-reset-code", map[string]any{
		"expire_hours": 2,
	}, func(c *gin.Context, req *http.Request) {
		c.Params = gin.Params{{Key: "id", Value: env.user.UserID}}
		req.Header.Set("Authorization", "Bearer "+env.token)
	})

	require.Equal(t, http.StatusOK, w.Code)
	body := decodeJSONBody(t, w)
	resetCode, ok := body["reset_code"].(string)
	require.True(t, ok)
	require.NotEmpty(t, resetCode)

	user := reloadLicenseUser(t, env.db, env.user.UserID)
	assert.NotContains(t, user.PendingVerifyCode, resetCode)
	require.NotNil(t, user.PendingVerifyExpires)
	assert.WithinDuration(t, time.Now().Add(2*time.Hour), *user.PendingVerifyExpires, 2*time.Minute)
	assert.Zero(t, user.ResetFailCount)
	assert.Nil(t, user.ResetLockedUntil)
}

func TestGenerateResetCodeRejectsMalformedJSON(t *testing.T) {
	env := setupManualResetTestEnv(t)

	w := invokeJSONHandler(t, GenerateResetCode, http.MethodPost, "/api/v1/license/users/"+env.user.UserID+"/generate-reset-code", []byte(`{"expire_hours":`), func(c *gin.Context, req *http.Request) {
		c.Params = gin.Params{{Key: "id", Value: env.user.UserID}}
		req.Header.Set("Authorization", "Bearer "+env.token)
		req.Header.Set("Content-Type", "application/json")
	})

	require.Equal(t, http.StatusBadRequest, w.Code)
}

type failingReader struct{}

func (failingReader) Read(_ []byte) (int, error) {
	return 0, io.ErrUnexpectedEOF
}

func TestGenerateResetCodeFailsWhenRandomSourceFails(t *testing.T) {
	env := setupManualResetTestEnv(t)

	oldReader := randomReader
	randomReader = failingReader{}
	t.Cleanup(func() {
		randomReader = oldReader
	})

	w := invokeJSONHandler(t, GenerateResetCode, http.MethodPost, "/api/v1/license/users/"+env.user.UserID+"/generate-reset-code", nil, func(c *gin.Context, req *http.Request) {
		c.Params = gin.Params{{Key: "id", Value: env.user.UserID}}
		req.Header.Set("Authorization", "Bearer "+env.token)
	})

	require.Equal(t, http.StatusInternalServerError, w.Code)
	body := decodeJSONBody(t, w)
	assert.Equal(t, "生成重置码失败", body["error"])

	user := reloadLicenseUser(t, env.db, env.user.UserID)
	assert.Empty(t, user.PendingVerifyCode)
	assert.Nil(t, user.PendingVerifyExpires)
}

func TestAdminResetPasswordClearsPendingStateAndSessions(t *testing.T) {
	env := setupManualResetTestEnv(t)
	session := createOnlineSession(t, env.db, env.app.AppID, env.user.UserID)
	lockUntil := time.Now().Add(20 * time.Minute)
	expiresAt := time.Now().Add(30 * time.Minute)
	require.NoError(t, env.db.Model(&models.LicenseUser{}).Where("user_id = ?", env.user.UserID).Updates(map[string]any{
		"pending_verify_code":    mustEncodePendingCredential(t, "MANUAL", "abcd1234"),
		"pending_verify_expires": expiresAt,
		"reset_fail_count":       1,
		"reset_locked_until":     lockUntil,
	}).Error)

	w := invokeJSONHandler(t, AdminResetPassword, http.MethodPost, "/api/v1/license/users/"+env.user.UserID+"/reset-password", map[string]any{
		"new_password": "Admin123",
	}, func(c *gin.Context, req *http.Request) {
		c.Params = gin.Params{{Key: "id", Value: env.user.UserID}}
		req.Header.Set("Authorization", "Bearer "+env.token)
	})

	require.Equal(t, http.StatusOK, w.Code)

	user := reloadLicenseUser(t, env.db, env.user.UserID)
	assert.Empty(t, user.PendingVerifyCode)
	assert.Nil(t, user.PendingVerifyExpires)
	assert.Zero(t, user.ResetFailCount)
	assert.Nil(t, user.ResetLockedUntil)
	require.NoError(t, bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte("Admin123")))

	sessionAfterReset := reloadSession(t, env.db, session.SessionID)
	assert.Equal(t, models.SessionStatusOffline, sessionAfterReset.Status)
}
