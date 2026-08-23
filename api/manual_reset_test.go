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
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/smtp"
	"regexp"
	"strconv"
	"testing"
	"time"

	"hexlm/config"
	"hexlm/database/core"
	"hexlm/database/models"
	"hexlm/internal/kit"
	"hexlm/internal/middleware"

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
	require.NoError(t, db.AutoMigrate(&models.App{}, &models.User{}, &models.LicenseUser{}, &models.Session{}, &models.Card{}, &models.EmailLog{}, &models.SMSLog{}, &models.VerificationCode{}, &models.VerificationCodeDeliveryLock{}, &models.SystemConfig{}, &models.OperationLog{}))
	core.DB = db

	ownerID := "admin-test-user"
	app := models.App{
		AppID:                "app-manual-test",
		UserID:               ownerID,
		Name:                 "Manual Reset Test App",
		Status:               "active",
		EncryptionMode:       "stone",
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

func buildManualResetTestRouter() *gin.Engine {
	r := gin.New()
	r.Use(middleware.InstallGuard())

	adminAPI := r.Group("/api/v1")
	adminAPI.Use(middleware.AdminAuthMiddleware())
	users := adminAPI.Group("/license/users")
	users.POST("/:id/generate-reset-code", GenerateResetCode)
	users.POST("/:id/reset-password", AdminResetPassword)

	clientPublic := r.Group("/client")
	clientPublic.Use(middleware.ClientAuth(), middleware.ResponseEncryption())
	clientPublic.POST("/reset/verify", ClientVerifyReset)
	clientPublic.POST("/reset/password", ClientResetPassword)

	return r
}

func clientHeaders(appID, nonce string) map[string]string {
	return map[string]string{
		"X-App-ID":     appID,
		"X-Timestamp":  strconv.FormatInt(time.Now().Unix(), 10),
		"X-Nonce":      nonce,
		"Content-Type": "application/json",
	}
}

func adminHeaders(token string) map[string]string {
	return map[string]string{
		"Authorization": "Bearer " + token,
		"Content-Type":  "application/json",
	}
}

func decodeJSONBody(t *testing.T, w *httptest.ResponseRecorder) map[string]any {
	t.Helper()

	var body map[string]any
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &body))
	return body
}

func assertBusinessError(t *testing.T, w *httptest.ResponseRecorder, code kit.ErrorCode, message string) {
	t.Helper()
	require.Equal(t, http.StatusOK, w.Code)
	body := decodeJSONBody(t, w)
	assert.Equal(t, float64(code), body["code"])
	assert.Equal(t, message, body["message"])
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

type capturedSMTPMail struct {
	addr string
	from string
	to   []string
	msg  string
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

func configureEmailResetTest(t *testing.T, env *manualResetTestEnv, sendErr error) *capturedSMTPMail {
	t.Helper()

	require.NoError(t, env.db.Model(&models.App{}).Where("app_id = ?", env.app.AppID).Updates(map[string]any{
		"auth_methods":            "email",
		"reset_code_cooldown":     0,
		"reset_code_daily_limit":  5,
		"reset_fail_max_attempts": 3,
		"reset_fail_lock_minutes": 30,
		"reset_daily_limit":       3,
		"reset_limit_cycle_days":  1,
	}).Error)
	env.app.AuthMethods = "email"
	env.app.ResetCodeCooldown = 0
	env.app.ResetCodeDailyLimit = 5
	env.app.ResetFailMaxAttempts = 3
	env.app.ResetFailLockMinutes = 30
	env.app.ResetDailyLimit = 3
	env.app.ResetLimitCycleDays = 1

	require.NoError(t, env.db.Model(&models.LicenseUser{}).Where("user_id = ?", env.user.UserID).Updates(map[string]any{
		"email": "reset@example.com",
	}).Error)
	env.user.Email = "reset@example.com"

	configs := []models.SystemConfig{
		{Key: models.ConfigEmailEnabled, Value: "true", Category: "email"},
		{Key: models.ConfigEmailSMTPHost, Value: "smtp.example.com", Category: "email"},
		{Key: models.ConfigEmailSMTPPort, Value: "587", Category: "email"},
		{Key: models.ConfigEmailUsername, Value: "noreply@example.com", Category: "email"},
		{Key: models.ConfigEmailPassword, Value: encryptedSystemConfigAPITestValue(t, "smtp-password"), Category: "email", Encrypted: true},
		{Key: models.ConfigEmailFromName, Value: "HexLM", Category: "email"},
	}
	for _, cfg := range configs {
		cfg.ID = cfg.Key
		require.NoError(t, env.db.Where("key = ?", cfg.Key).Assign(cfg).FirstOrCreate(&cfg).Error)
	}

	captured := &capturedSMTPMail{}
	oldSendMail := smtpSendMail
	smtpSendMail = func(addr string, _ smtp.Auth, from string, to []string, msg []byte) error {
		captured.addr = addr
		captured.from = from
		captured.to = append([]string(nil), to...)
		captured.msg = string(msg)
		return sendErr
	}
	t.Cleanup(func() {
		smtpSendMail = oldSendMail
	})

	return captured
}

type capturedAliyunSMS struct {
	accessKey   string
	secretKey   string
	signName    string
	templateID  string
	appID       string
	region      string
	endpoint    string
	templateVar string
	phone       string
	code        string
}

func configureSMSResetTest(t *testing.T, env *manualResetTestEnv, provider string, sendErr error) *capturedAliyunSMS {
	t.Helper()

	require.NoError(t, env.db.Model(&models.App{}).Where("app_id = ?", env.app.AppID).Updates(map[string]any{
		"auth_methods":            "sms",
		"reset_code_cooldown":     0,
		"reset_code_daily_limit":  5,
		"reset_fail_max_attempts": 3,
		"reset_fail_lock_minutes": 30,
		"reset_daily_limit":       3,
		"reset_limit_cycle_days":  1,
	}).Error)
	env.app.AuthMethods = "sms"
	env.app.ResetCodeCooldown = 0
	env.app.ResetCodeDailyLimit = 5
	env.app.ResetFailMaxAttempts = 3
	env.app.ResetFailLockMinutes = 30
	env.app.ResetDailyLimit = 3
	env.app.ResetLimitCycleDays = 1

	require.NoError(t, env.db.Model(&models.LicenseUser{}).Where("user_id = ?", env.user.UserID).Updates(map[string]any{
		"phone": "13800000000",
	}).Error)
	env.user.Phone = "13800000000"

	if provider == "" {
		provider = models.SMSProviderAliyun
	}
	configs := []models.SystemConfig{
		{Key: models.ConfigSMSEnabled, Value: "true", Category: "sms"},
		{Key: models.ConfigSMSProvider, Value: provider, Category: "sms"},
		{Key: models.ConfigSMSAccessKey, Value: encryptedSystemConfigAPITestValue(t, "aliyun-access-key"), Category: "sms", Encrypted: true},
		{Key: models.ConfigSMSSecretKey, Value: encryptedSystemConfigAPITestValue(t, "aliyun-secret-key"), Category: "sms", Encrypted: true},
		{Key: models.ConfigSMSSignName, Value: "HexLM", Category: "sms"},
		{Key: models.ConfigSMSTemplateID, Value: "SMS_123456789", Category: "sms"},
		{Key: models.ConfigSMSAppID, Value: "1400000000", Category: "sms"},
		{Key: models.ConfigSMSRegion, Value: "ap-guangzhou", Category: "sms"},
		{Key: models.ConfigSMSEndpoint, Value: "", Category: "sms"},
		{Key: models.ConfigSMSTemplateVar, Value: "#code#", Category: "sms"},
	}
	for _, cfg := range configs {
		cfg.ID = cfg.Key
		require.NoError(t, env.db.Where("key = ?", cfg.Key).Assign(cfg).FirstOrCreate(&cfg).Error)
	}

	captured := &capturedAliyunSMS{}
	oldSender := sendAliyunSMSMessage
	sendAliyunSMSMessage = func(accessKey, secretKey, signName, templateID, phone, code string) (string, error) {
		captured.accessKey = accessKey
		captured.secretKey = secretKey
		captured.signName = signName
		captured.templateID = templateID
		captured.phone = phone
		captured.code = code
		if sendErr != nil {
			return "", sendErr
		}
		return "aliyun-biz-id", nil
	}
	t.Cleanup(func() {
		sendAliyunSMSMessage = oldSender
	})

	oldTencentSender := sendTencentSMSMessage
	sendTencentSMSMessage = func(config smsProviderConfig, phone, code string) (string, error) {
		captured.accessKey = config.AccessKey
		captured.secretKey = config.SecretKey
		captured.signName = config.SignName
		captured.templateID = config.TemplateID
		captured.appID = config.AppID
		captured.region = config.Region
		captured.endpoint = config.Endpoint
		captured.phone = phone
		captured.code = code
		if sendErr != nil {
			return "", sendErr
		}
		return "tencent-serial-no", nil
	}
	t.Cleanup(func() {
		sendTencentSMSMessage = oldTencentSender
	})

	oldJuheSender := sendJuheSMSMessage
	sendJuheSMSMessage = func(config smsProviderConfig, phone, code string) (string, error) {
		captured.accessKey = config.AccessKey
		captured.templateID = config.TemplateID
		captured.templateVar = config.TemplateVar
		captured.endpoint = config.Endpoint
		captured.phone = phone
		captured.code = code
		if sendErr != nil {
			return "", sendErr
		}
		return "juhe-sid", nil
	}
	t.Cleanup(func() {
		sendJuheSMSMessage = oldJuheSender
	})

	return captured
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

func TestClientManualResetFlow(t *testing.T) {
	env := setupManualResetTestEnv(t)
	session := createOnlineSession(t, env.db, env.app.AppID, env.user.UserID)

	generateResp := invokeJSONHandler(t, GenerateResetCode, http.MethodPost, "/api/v1/license/users/"+env.user.UserID+"/generate-reset-code", map[string]any{}, func(c *gin.Context, req *http.Request) {
		c.Params = gin.Params{{Key: "id", Value: env.user.UserID}}
		req.Header.Set("Authorization", "Bearer "+env.token)
	})
	require.Equal(t, http.StatusOK, generateResp.Code)
	generateBody := decodeJSONBody(t, generateResp)
	resetCode := generateBody["reset_code"].(string)

	verifyResp := invokeJSONHandler(t, ClientVerifyReset, http.MethodPost, "/client/reset/verify", map[string]any{
		"username": env.user.Username,
		"method":   "manual",
		"code":     resetCode,
	}, func(c *gin.Context, req *http.Request) {
		c.Set("app", &env.app)
	})
	require.Equal(t, http.StatusOK, verifyResp.Code)
	verifyBody := decodeJSONBody(t, verifyResp)
	verifyData := verifyBody["data"].(map[string]any)
	resetToken := verifyData["reset_token"].(string)
	require.NotEmpty(t, resetToken)

	userAfterVerify := reloadLicenseUser(t, env.db, env.user.UserID)
	assert.NotContains(t, userAfterVerify.PendingVerifyCode, resetToken)
	assert.True(t, kit.VerifyEncodedCredential(userAfterVerify.PendingVerifyCode, "RESET", resetToken))
	require.NotNil(t, userAfterVerify.PendingVerifyExpires)

	reuseResp := invokeJSONHandler(t, ClientVerifyReset, http.MethodPost, "/client/reset/verify", map[string]any{
		"username": env.user.Username,
		"method":   "manual",
		"code":     resetCode,
	}, func(c *gin.Context, req *http.Request) {
		c.Set("app", &env.app)
	})
	assertBusinessError(t, reuseResp, kit.CodeResetCodeInvalid, "重置码错误或已过期")

	resetResp := invokeJSONHandler(t, ClientResetPassword, http.MethodPost, "/client/reset/password", map[string]any{
		"username":     env.user.Username,
		"reset_token":  resetToken,
		"new_password": "Manual123A",
	}, func(c *gin.Context, req *http.Request) {
		c.Set("app", &env.app)
	})
	require.Equal(t, http.StatusOK, resetResp.Code)

	userAfterReset := reloadLicenseUser(t, env.db, env.user.UserID)
	assert.Empty(t, userAfterReset.PendingVerifyCode)
	assert.Nil(t, userAfterReset.PendingVerifyExpires)
	require.NotNil(t, userAfterReset.LastResetAt)
	require.NotEmpty(t, userAfterReset.PasswordHash)
	require.NoError(t, bcrypt.CompareHashAndPassword([]byte(userAfterReset.PasswordHash), []byte("Manual123A")))

	sessionAfterReset := reloadSession(t, env.db, session.SessionID)
	assert.Equal(t, models.SessionStatusOffline, sessionAfterReset.Status)
}

func TestClientManualResetFlowIntegration(t *testing.T) {
	env := setupManualResetTestEnv(t)
	router := buildManualResetTestRouter()
	session := createOnlineSession(t, env.db, env.app.AppID, env.user.UserID)

	generateResp := performJSONRequest(t, router, http.MethodPost, "/api/v1/license/users/"+env.user.UserID+"/generate-reset-code", map[string]any{}, adminHeaders(env.token))
	require.Equal(t, http.StatusOK, generateResp.Code)
	generateBody := decodeJSONBody(t, generateResp)
	resetCode := generateBody["reset_code"].(string)
	require.NotEmpty(t, resetCode)

	verifyResp := performJSONRequest(t, router, http.MethodPost, "/client/reset/verify", map[string]any{
		"username": env.user.Username,
		"method":   "manual",
		"code":     resetCode,
	}, clientHeaders(env.app.AppID, "manual-verify-success"))
	require.Equal(t, http.StatusOK, verifyResp.Code)
	verifyBody := decodeJSONBody(t, verifyResp)
	verifyData := verifyBody["data"].(map[string]any)
	resetToken := verifyData["reset_token"].(string)
	require.NotEmpty(t, resetToken)

	resetResp := performJSONRequest(t, router, http.MethodPost, "/client/reset/password", map[string]any{
		"username":     env.user.Username,
		"reset_token":  resetToken,
		"new_password": "Manual123A",
	}, clientHeaders(env.app.AppID, "manual-reset-success"))
	require.Equal(t, http.StatusOK, resetResp.Code)

	userAfterReset := reloadLicenseUser(t, env.db, env.user.UserID)
	assert.Empty(t, userAfterReset.PendingVerifyCode)
	assert.Nil(t, userAfterReset.PendingVerifyExpires)
	require.NotNil(t, userAfterReset.LastResetAt)
	require.NoError(t, bcrypt.CompareHashAndPassword([]byte(userAfterReset.PasswordHash), []byte("Manual123A")))

	sessionAfterReset := reloadSession(t, env.db, session.SessionID)
	assert.Equal(t, models.SessionStatusOffline, sessionAfterReset.Status)
}

func TestClientEmailResetFlowSendsSMTPAndResetsPassword(t *testing.T) {
	env := setupManualResetTestEnv(t)
	captured := configureEmailResetTest(t, env, nil)
	session := createOnlineSession(t, env.db, env.app.AppID, env.user.UserID)

	sendResp := invokeJSONHandler(t, ClientSendResetCode, http.MethodPost, "/client/reset/send-code", map[string]any{
		"username": env.user.Username,
		"method":   "email",
	}, func(c *gin.Context, req *http.Request) {
		c.Set("app", &env.app)
	})
	require.Equal(t, http.StatusOK, sendResp.Code)
	sendBody := decodeJSONBody(t, sendResp)
	assert.Equal(t, float64(100), sendBody["code"])

	var emailLog models.EmailLog
	require.NoError(t, env.db.Where("to_user_id = ? AND to_email = ?", env.user.UserID, env.user.Email).First(&emailLog).Error)
	assert.Equal(t, env.app.AppID, emailLog.AppID)
	assert.Equal(t, env.user.Username, emailLog.ToUsername)
	assert.Equal(t, models.EmailStatusSuccess, emailLog.Status)
	assert.Equal(t, "password_reset", emailLog.Template)
	require.NotNil(t, emailLog.VerifyCodeExpiresAt)
	require.NotNil(t, emailLog.SentAt)
	require.NotEmpty(t, emailLog.VerifyCode)
	// verify_code 不得为明文：应为 64 字符 SHA-256 哈希
	assert.Len(t, emailLog.VerifyCode, 64)
	assert.NotEmpty(t, emailLog.VerifyCodeSalt)
	// 明文验证码需从下发的邮件正文中取回
	plaintextCode := extractEmailVerifyCode(t, captured.msg)
	assert.Equal(t, models.HashAnswer(plaintextCode, emailLog.VerifyCodeSalt), emailLog.VerifyCode)
	assert.Equal(t, "smtp.example.com:587", captured.addr)
	assert.Equal(t, "noreply@example.com", captured.from)
	assert.Equal(t, []string{env.user.Email}, captured.to)
	assert.Contains(t, captured.msg, plaintextCode)

	verifyResp := invokeJSONHandler(t, ClientVerifyReset, http.MethodPost, "/client/reset/verify", map[string]any{
		"username": env.user.Username,
		"method":   "email",
		"code":     plaintextCode,
	}, func(c *gin.Context, req *http.Request) {
		c.Set("app", &env.app)
	})
	require.Equal(t, http.StatusOK, verifyResp.Code)
	verifyBody := decodeJSONBody(t, verifyResp)
	verifyData := verifyBody["data"].(map[string]any)
	resetToken := verifyData["reset_token"].(string)
	require.NotEmpty(t, resetToken)

	var usedLog models.EmailLog
	require.NoError(t, env.db.Where("log_id = ?", emailLog.LogID).First(&usedLog).Error)
	assert.Empty(t, usedLog.VerifyCode)

	resetResp := invokeJSONHandler(t, ClientResetPassword, http.MethodPost, "/client/reset/password", map[string]any{
		"username":     env.user.Username,
		"reset_token":  resetToken,
		"new_password": "Email123A",
	}, func(c *gin.Context, req *http.Request) {
		c.Set("app", &env.app)
	})
	require.Equal(t, http.StatusOK, resetResp.Code)

	userAfterReset := reloadLicenseUser(t, env.db, env.user.UserID)
	assert.Empty(t, userAfterReset.PendingVerifyCode)
	assert.Nil(t, userAfterReset.PendingVerifyExpires)
	require.NotNil(t, userAfterReset.LastResetAt)
	require.NoError(t, bcrypt.CompareHashAndPassword([]byte(userAfterReset.PasswordHash), []byte("Email123A")))

	sessionAfterReset := reloadSession(t, env.db, session.SessionID)
	assert.Equal(t, models.SessionStatusOffline, sessionAfterReset.Status)
}

func TestClientEmailResetCodeSendFailureCreatesFailedLog(t *testing.T) {
	env := setupManualResetTestEnv(t)
	configureEmailResetTest(t, env, errors.New("smtp unavailable"))

	sendResp := invokeJSONHandler(t, ClientSendResetCode, http.MethodPost, "/client/reset/send-code", map[string]any{
		"username": env.user.Username,
		"method":   "email",
	}, func(c *gin.Context, req *http.Request) {
		c.Set("app", &env.app)
	})
	assertBusinessError(t, sendResp, kit.CodeSendFailed, "发送失败")

	var emailLog models.EmailLog
	require.NoError(t, env.db.Where("to_user_id = ? AND to_email = ?", env.user.UserID, env.user.Email).First(&emailLog).Error)
	assert.Equal(t, env.app.AppID, emailLog.AppID)
	assert.Equal(t, models.EmailStatusFailed, emailLog.Status)
	assert.Equal(t, "smtp unavailable", emailLog.ErrorMessage)
	require.NotEmpty(t, emailLog.VerifyCode)

	verifyResp := invokeJSONHandler(t, ClientVerifyReset, http.MethodPost, "/client/reset/verify", map[string]any{
		"username": env.user.Username,
		"method":   "email",
		"code":     emailLog.VerifyCode,
	}, func(c *gin.Context, req *http.Request) {
		c.Set("app", &env.app)
	})
	assertBusinessError(t, verifyResp, kit.CodeVerificationCodeError, "验证码错误或已过期")
}

func TestClientEmailResetCodeMissingSMTPConfigCreatesFailedLog(t *testing.T) {
	env := setupManualResetTestEnv(t)
	configureEmailResetTest(t, env, nil)
	require.NoError(t, env.db.Where("key = ?", models.ConfigEmailSMTPHost).Delete(&models.SystemConfig{}).Error)

	sendResp := invokeJSONHandler(t, ClientSendResetCode, http.MethodPost, "/client/reset/send-code", map[string]any{
		"username": env.user.Username,
		"method":   "email",
	}, func(c *gin.Context, req *http.Request) {
		c.Set("app", &env.app)
	})
	assertBusinessError(t, sendResp, kit.CodeSendFailed, "发送失败")

	var emailLog models.EmailLog
	require.NoError(t, env.db.Where("to_user_id = ? AND to_email = ?", env.user.UserID, env.user.Email).First(&emailLog).Error)
	assert.Equal(t, models.EmailStatusFailed, emailLog.Status)
	assert.Equal(t, "邮件配置不完整", emailLog.ErrorMessage)
}

func TestClientSMSResetFlowSendsAliyunAndResetsPassword(t *testing.T) {
	env := setupManualResetTestEnv(t)
	captured := configureSMSResetTest(t, env, models.SMSProviderAliyun, nil)
	session := createOnlineSession(t, env.db, env.app.AppID, env.user.UserID)

	sendResp := invokeJSONHandler(t, ClientSendResetCode, http.MethodPost, "/client/reset/send-code", map[string]any{
		"username": env.user.Username,
		"method":   "sms",
	}, func(c *gin.Context, req *http.Request) {
		c.Set("app", &env.app)
	})
	require.Equal(t, http.StatusOK, sendResp.Code)
	sendBody := decodeJSONBody(t, sendResp)
	assert.Equal(t, float64(100), sendBody["code"])

	var smsLog models.SMSLog
	require.NoError(t, env.db.Where("to_user_id = ? AND to_phone = ?", env.user.UserID, env.user.Phone).First(&smsLog).Error)
	assert.Equal(t, env.app.AppID, smsLog.AppID)
	assert.Equal(t, env.user.Username, smsLog.ToUsername)
	assert.Equal(t, models.SMSStatusSuccess, smsLog.Status)
	assert.Equal(t, "password_reset", smsLog.Template)
	assert.Equal(t, "aliyun", smsLog.Provider)
	assert.Equal(t, "aliyun-biz-id", smsLog.MessageID)
	require.NotNil(t, smsLog.VerifyCodeExpiresAt)
	require.NotNil(t, smsLog.SentAt)
	require.NotEmpty(t, smsLog.VerifyCode)
	// verify_code 不得为明文：应为 64 字符 SHA-256 哈希，且与下发的明文验证码对应
	assert.Len(t, smsLog.VerifyCode, 64)
	assert.NotEmpty(t, smsLog.VerifyCodeSalt)
	assert.Equal(t, models.HashAnswer(captured.code, smsLog.VerifyCodeSalt), smsLog.VerifyCode)
	assert.NotEqual(t, captured.code, smsLog.VerifyCode)
	assert.Equal(t, "aliyun-access-key", captured.accessKey)
	assert.Equal(t, "aliyun-secret-key", captured.secretKey)
	assert.Equal(t, "HexLM", captured.signName)
	assert.Equal(t, "SMS_123456789", captured.templateID)
	assert.Equal(t, env.user.Phone, captured.phone)

	verifyResp := invokeJSONHandler(t, ClientVerifyReset, http.MethodPost, "/client/reset/verify", map[string]any{
		"username": env.user.Username,
		"method":   "sms",
		"code":     captured.code,
	}, func(c *gin.Context, req *http.Request) {
		c.Set("app", &env.app)
	})
	require.Equal(t, http.StatusOK, verifyResp.Code)
	verifyBody := decodeJSONBody(t, verifyResp)
	verifyData := verifyBody["data"].(map[string]any)
	resetToken := verifyData["reset_token"].(string)
	require.NotEmpty(t, resetToken)

	var usedLog models.SMSLog
	require.NoError(t, env.db.Where("log_id = ?", smsLog.LogID).First(&usedLog).Error)
	assert.Empty(t, usedLog.VerifyCode)

	resetResp := invokeJSONHandler(t, ClientResetPassword, http.MethodPost, "/client/reset/password", map[string]any{
		"username":     env.user.Username,
		"reset_token":  resetToken,
		"new_password": "Sms123A8",
	}, func(c *gin.Context, req *http.Request) {
		c.Set("app", &env.app)
	})
	require.Equal(t, http.StatusOK, resetResp.Code)

	userAfterReset := reloadLicenseUser(t, env.db, env.user.UserID)
	assert.Empty(t, userAfterReset.PendingVerifyCode)
	assert.Nil(t, userAfterReset.PendingVerifyExpires)
	require.NotNil(t, userAfterReset.LastResetAt)
	require.NoError(t, bcrypt.CompareHashAndPassword([]byte(userAfterReset.PasswordHash), []byte("Sms123A8")))

	sessionAfterReset := reloadSession(t, env.db, session.SessionID)
	assert.Equal(t, models.SessionStatusOffline, sessionAfterReset.Status)
}

func TestClientSMSResetCodeSendFailureCreatesFailedLog(t *testing.T) {
	env := setupManualResetTestEnv(t)
	configureSMSResetTest(t, env, models.SMSProviderAliyun, errors.New("aliyun unavailable"))

	sendResp := invokeJSONHandler(t, ClientSendResetCode, http.MethodPost, "/client/reset/send-code", map[string]any{
		"username": env.user.Username,
		"method":   "sms",
	}, func(c *gin.Context, req *http.Request) {
		c.Set("app", &env.app)
	})
	assertBusinessError(t, sendResp, kit.CodeSendFailed, "发送失败")

	var smsLog models.SMSLog
	require.NoError(t, env.db.Where("to_user_id = ? AND to_phone = ?", env.user.UserID, env.user.Phone).First(&smsLog).Error)
	assert.Equal(t, env.app.AppID, smsLog.AppID)
	assert.Equal(t, models.SMSStatusFailed, smsLog.Status)
	assert.Equal(t, "aliyun unavailable", smsLog.ErrorMessage)
	require.NotEmpty(t, smsLog.VerifyCode)

	verifyResp := invokeJSONHandler(t, ClientVerifyReset, http.MethodPost, "/client/reset/verify", map[string]any{
		"username": env.user.Username,
		"method":   "sms",
		"code":     smsLog.VerifyCode,
	}, func(c *gin.Context, req *http.Request) {
		c.Set("app", &env.app)
	})
	assertBusinessError(t, verifyResp, kit.CodeVerificationCodeError, "验证码错误或已过期")
}

func TestClientSMSResetCodeMissingAliyunConfigCreatesFailedLog(t *testing.T) {
	env := setupManualResetTestEnv(t)
	configureSMSResetTest(t, env, models.SMSProviderAliyun, nil)
	require.NoError(t, env.db.Where("key = ?", models.ConfigSMSTemplateID).Delete(&models.SystemConfig{}).Error)

	sendResp := invokeJSONHandler(t, ClientSendResetCode, http.MethodPost, "/client/reset/send-code", map[string]any{
		"username": env.user.Username,
		"method":   "sms",
	}, func(c *gin.Context, req *http.Request) {
		c.Set("app", &env.app)
	})
	assertBusinessError(t, sendResp, kit.CodeSendFailed, "发送失败")

	var smsLog models.SMSLog
	require.NoError(t, env.db.Where("to_user_id = ? AND to_phone = ?", env.user.UserID, env.user.Phone).First(&smsLog).Error)
	assert.Equal(t, models.SMSStatusFailed, smsLog.Status)
	assert.Equal(t, "短信配置不完整", smsLog.ErrorMessage)
}

func TestClientSMSResetTencentAndJuheProvidersRecordMessageID(t *testing.T) {
	tests := []struct {
		name      string
		provider  string
		messageID string
	}{
		{name: "tencent", provider: models.SMSProviderTencent, messageID: "tencent-serial-no"},
		{name: "juhe", provider: models.SMSProviderJuhe, messageID: "juhe-sid"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			env := setupManualResetTestEnv(t)
			captured := configureSMSResetTest(t, env, tt.provider, nil)

			sendResp := invokeJSONHandler(t, ClientSendResetCode, http.MethodPost, "/client/reset/send-code", map[string]any{
				"username": env.user.Username,
				"method":   "sms",
			}, func(c *gin.Context, req *http.Request) {
				c.Set("app", &env.app)
			})
			require.Equal(t, http.StatusOK, sendResp.Code)

			var smsLog models.SMSLog
			require.NoError(t, env.db.Where("to_user_id = ? AND to_phone = ?", env.user.UserID, env.user.Phone).First(&smsLog).Error)
			assert.Equal(t, models.SMSStatusSuccess, smsLog.Status)
			assert.Equal(t, tt.provider, smsLog.Provider)
			assert.Equal(t, tt.messageID, smsLog.MessageID)
			assert.Equal(t, env.user.Phone, captured.phone)
			// verify_code 为加盐哈希，与下发明文验证码对应但不相等
			assert.Len(t, smsLog.VerifyCode, 64)
			assert.NotEmpty(t, smsLog.VerifyCodeSalt)
			assert.Equal(t, models.HashAnswer(captured.code, smsLog.VerifyCodeSalt), smsLog.VerifyCode)
			assert.NotEqual(t, captured.code, smsLog.VerifyCode)
			if tt.provider == models.SMSProviderTencent {
				assert.Equal(t, "1400000000", captured.appID)
				assert.Equal(t, "ap-guangzhou", captured.region)
			}
			if tt.provider == models.SMSProviderJuhe {
				assert.Equal(t, "#code#", captured.templateVar)
			}
		})
	}
}

func TestClientSMSResetTencentAndJuheFailuresCreateFailedLog(t *testing.T) {
	tests := []struct {
		name     string
		provider string
		errText  string
	}{
		{name: "tencent", provider: models.SMSProviderTencent, errText: "tencent unavailable"},
		{name: "juhe", provider: models.SMSProviderJuhe, errText: "juhe unavailable"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			env := setupManualResetTestEnv(t)
			configureSMSResetTest(t, env, tt.provider, errors.New(tt.errText))

			sendResp := invokeJSONHandler(t, ClientSendResetCode, http.MethodPost, "/client/reset/send-code", map[string]any{
				"username": env.user.Username,
				"method":   "sms",
			}, func(c *gin.Context, req *http.Request) {
				c.Set("app", &env.app)
			})
			assertBusinessError(t, sendResp, kit.CodeSendFailed, "发送失败")

			var smsLog models.SMSLog
			require.NoError(t, env.db.Where("to_user_id = ? AND to_phone = ?", env.user.UserID, env.user.Phone).First(&smsLog).Error)
			assert.Equal(t, models.SMSStatusFailed, smsLog.Status)
			assert.Equal(t, tt.provider, smsLog.Provider)
			assert.Equal(t, tt.errText, smsLog.ErrorMessage)
		})
	}
}

func TestClientVerifyResetManualWrongCodeLocksUser(t *testing.T) {
	env := setupManualResetTestEnv(t)
	expiresAt := time.Now().Add(10 * time.Minute)
	require.NoError(t, env.db.Model(&models.LicenseUser{}).Where("user_id = ?", env.user.UserID).Updates(map[string]any{
		"pending_verify_code":    mustEncodePendingCredential(t, "MANUAL", "deadbeef"),
		"pending_verify_expires": expiresAt,
		"reset_fail_count":       0,
		"reset_locked_until":     nil,
	}).Error)

	for i := 0; i < 2; i++ {
		resp := invokeJSONHandler(t, ClientVerifyReset, http.MethodPost, "/client/reset/verify", map[string]any{
			"username": env.user.Username,
			"method":   "manual",
			"code":     "wrongcode",
		}, func(c *gin.Context, req *http.Request) {
			c.Set("app", &env.app)
		})
		assertBusinessError(t, resp, kit.CodeResetCodeInvalid, "重置码错误或已过期")
	}

	lockedUser := reloadLicenseUser(t, env.db, env.user.UserID)
	assert.Zero(t, lockedUser.ResetFailCount)
	require.NotNil(t, lockedUser.ResetLockedUntil)
	assert.True(t, lockedUser.ResetLockedUntil.After(time.Now()))

	lockedResp := invokeJSONHandler(t, ClientVerifyReset, http.MethodPost, "/client/reset/verify", map[string]any{
		"username": env.user.Username,
		"method":   "manual",
		"code":     "deadbeef",
	}, func(c *gin.Context, req *http.Request) {
		c.Set("app", &env.app)
	})
	assertBusinessError(t, lockedResp, kit.CodeTooFrequent, "操作过于频繁")
}

func TestClientVerifyResetManualWrongCodeLocksUserIntegration(t *testing.T) {
	env := setupManualResetTestEnv(t)
	router := buildManualResetTestRouter()
	expiresAt := time.Now().Add(10 * time.Minute)
	require.NoError(t, env.db.Model(&models.LicenseUser{}).Where("user_id = ?", env.user.UserID).Updates(map[string]any{
		"pending_verify_code":    mustEncodePendingCredential(t, "MANUAL", "deadbeef"),
		"pending_verify_expires": expiresAt,
		"reset_fail_count":       0,
		"reset_locked_until":     nil,
	}).Error)

	for i := 0; i < 2; i++ {
		resp := performJSONRequest(t, router, http.MethodPost, "/client/reset/verify", map[string]any{
			"username": env.user.Username,
			"method":   "manual",
			"code":     "wrongcode",
		}, clientHeaders(env.app.AppID, fmt.Sprintf("manual-lock-%d", i)))
		assertBusinessError(t, resp, kit.CodeResetCodeInvalid, "重置码错误或已过期")
	}

	lockedUser := reloadLicenseUser(t, env.db, env.user.UserID)
	assert.Zero(t, lockedUser.ResetFailCount)
	require.NotNil(t, lockedUser.ResetLockedUntil)
	assert.True(t, lockedUser.ResetLockedUntil.After(time.Now()))

	lockedResp := performJSONRequest(t, router, http.MethodPost, "/client/reset/verify", map[string]any{
		"username": env.user.Username,
		"method":   "manual",
		"code":     "deadbeef",
	}, clientHeaders(env.app.AppID, "manual-lock-final"))
	assertBusinessError(t, lockedResp, kit.CodeTooFrequent, "操作过于频繁")
}

func TestClientResetMiddlewareGuardsIntegration(t *testing.T) {
	env := setupManualResetTestEnv(t)
	router := buildManualResetTestRouter()

	t.Run("missing app id", func(t *testing.T) {
		resp := performJSONRequest(t, router, http.MethodPost, "/client/reset/verify", map[string]any{
			"username": env.user.Username,
			"method":   "manual",
			"code":     "whatever",
		}, map[string]string{
			"X-Timestamp":  strconv.FormatInt(time.Now().Unix(), 10),
			"X-Nonce":      "missing-app-id",
			"Content-Type": "application/json",
		})

		require.Equal(t, http.StatusUnauthorized, resp.Code)
		body := decodeJSONBody(t, resp)
		assert.Equal(t, float64(http.StatusUnauthorized), body["code"])
		assert.Equal(t, "缺少应用标识", body["message"])
	})

	t.Run("reused nonce", func(t *testing.T) {
		expiresAt := time.Now().Add(10 * time.Minute)
		require.NoError(t, env.db.Model(&models.LicenseUser{}).Where("user_id = ?", env.user.UserID).Updates(map[string]any{
			"pending_verify_code":    mustEncodePendingCredential(t, "MANUAL", "deadbeef"),
			"pending_verify_expires": expiresAt,
			"reset_fail_count":       0,
			"reset_locked_until":     nil,
		}).Error)

		headers := clientHeaders(env.app.AppID, "reused-nonce")
		firstResp := performJSONRequest(t, router, http.MethodPost, "/client/reset/verify", map[string]any{
			"username": env.user.Username,
			"method":   "manual",
			"code":     "wrongcode",
		}, headers)
		assertBusinessError(t, firstResp, kit.CodeResetCodeInvalid, "重置码错误或已过期")

		secondResp := performJSONRequest(t, router, http.MethodPost, "/client/reset/verify", map[string]any{
			"username": env.user.Username,
			"method":   "manual",
			"code":     "wrongcode",
		}, headers)
		require.Equal(t, http.StatusUnauthorized, secondResp.Code)
		body := decodeJSONBody(t, secondResp)
		assert.Equal(t, float64(http.StatusUnauthorized), body["code"])
		assert.Equal(t, "请求已处理过", body["message"])
	})
}

func TestClientVerifyResetManualExpiredCode(t *testing.T) {
	env := setupManualResetTestEnv(t)
	expiresAt := time.Now().Add(-10 * time.Minute)
	require.NoError(t, env.db.Model(&models.LicenseUser{}).Where("user_id = ?", env.user.UserID).Updates(map[string]any{
		"pending_verify_code":    mustEncodePendingCredential(t, "MANUAL", "expired01"),
		"pending_verify_expires": expiresAt,
		"reset_fail_count":       0,
		"reset_locked_until":     nil,
	}).Error)

	resp := invokeJSONHandler(t, ClientVerifyReset, http.MethodPost, "/client/reset/verify", map[string]any{
		"username": env.user.Username,
		"method":   "manual",
		"code":     "expired01",
	}, func(c *gin.Context, req *http.Request) {
		c.Set("app", &env.app)
	})

	assertBusinessError(t, resp, kit.CodeResetCodeInvalid, "重置码错误或已过期")

	user := reloadLicenseUser(t, env.db, env.user.UserID)
	assert.Equal(t, 1, user.ResetFailCount)
	assert.Nil(t, user.ResetLockedUntil)
	assert.True(t, kit.VerifyEncodedCredential(user.PendingVerifyCode, "MANUAL", "expired01"))
}

func TestClientVerifyResetManualEmptyCode(t *testing.T) {
	env := setupManualResetTestEnv(t)
	expiresAt := time.Now().Add(10 * time.Minute)
	require.NoError(t, env.db.Model(&models.LicenseUser{}).Where("user_id = ?", env.user.UserID).Updates(map[string]any{
		"pending_verify_code":    mustEncodePendingCredential(t, "MANUAL", "manual01"),
		"pending_verify_expires": expiresAt,
		"reset_fail_count":       0,
		"reset_locked_until":     nil,
	}).Error)

	resp := invokeJSONHandler(t, ClientVerifyReset, http.MethodPost, "/client/reset/verify", map[string]any{
		"username": env.user.Username,
		"method":   "manual",
		"code":     "",
	}, func(c *gin.Context, req *http.Request) {
		c.Set("app", &env.app)
	})

	assertBusinessError(t, resp, kit.CodeResetCodeInvalid, "重置码错误或已过期")

	user := reloadLicenseUser(t, env.db, env.user.UserID)
	assert.Zero(t, user.ResetFailCount)
	assert.Nil(t, user.ResetLockedUntil)
	assert.True(t, kit.VerifyEncodedCredential(user.PendingVerifyCode, "MANUAL", "manual01"))
}

func TestClientResetPasswordInvalidToken(t *testing.T) {
	env := setupManualResetTestEnv(t)
	expiresAt := time.Now().Add(15 * time.Minute)
	require.NoError(t, env.db.Model(&models.LicenseUser{}).Where("user_id = ?", env.user.UserID).Updates(map[string]any{
		"pending_verify_code":    mustEncodePendingCredential(t, "RESET", "valid-token"),
		"pending_verify_expires": expiresAt,
		"reset_fail_count":       0,
		"reset_locked_until":     nil,
	}).Error)

	resp := invokeJSONHandler(t, ClientResetPassword, http.MethodPost, "/client/reset/password", map[string]any{
		"username":     env.user.Username,
		"reset_token":  "wrong-token",
		"new_password": "Manual123A",
	}, func(c *gin.Context, req *http.Request) {
		c.Set("app", &env.app)
	})

	assertBusinessError(t, resp, kit.CodeResetTokenInvalid, "重置令牌无效")

	user := reloadLicenseUser(t, env.db, env.user.UserID)
	assert.True(t, kit.VerifyEncodedCredential(user.PendingVerifyCode, "RESET", "valid-token"))
	require.NotNil(t, user.PendingVerifyExpires)
	assert.Empty(t, user.LastResetAt)
	require.NoError(t, bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte("OldPass123")))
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
