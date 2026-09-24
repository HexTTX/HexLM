/******************************************************************************
 *  File: api/client_auth_test.go
 *  Description: Unit tests for client_auth module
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
	"go/ast"
	"go/parser"
	"go/token"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"hexlm/config"
	"hexlm/database/core"
	"hexlm/database/models"
	"hexlm/internal/kit"
	"hexlm/internal/middleware"
	"hexlm/internal/services"

	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"github.com/mojocn/base64Captcha"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"
)

var clientAuthSourceFiles = []string{
	"client_register.go",
	"client_login.go",
	"client_auth_validation.go",
	"client_auth_support.go",
}

func clientAuthFunctionBody(t *testing.T, functionName string) string {
	t.Helper()

	for _, sourceFile := range clientAuthSourceFiles {
		source, err := os.ReadFile(sourceFile)
		require.NoError(t, err)

		fileSet := token.NewFileSet()
		file, err := parser.ParseFile(fileSet, sourceFile, source, parser.ParseComments)
		require.NoError(t, err)

		for _, decl := range file.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok || fn.Name.Name != functionName {
				continue
			}

			start := fileSet.Position(fn.Pos()).Offset
			end := fileSet.Position(fn.End()).Offset
			return string(source[start:end])
		}
	}

	require.Fail(t, functionName+" function not found")
	return ""
}

func setupClientAuthTestEnv(t *testing.T) (*gorm.DB, models.App, models.LicenseUser, models.Session) {
	t.Helper()

	oldDB := core.DB
	t.Cleanup(func() {
		if core.DB != nil {
			if sqlDB, err := core.DB.DB(); err == nil {
				require.NoError(t, sqlDB.Close())
			}
		}
		core.DB = oldDB
	})

	gin.SetMode(gin.TestMode)
	db, err := gorm.Open(sqlite.Open("file:"+t.Name()+"?mode=memory&cache=shared"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&models.App{}, &models.LicenseUser{}, &models.Session{}, &models.DeviceBlacklist{}, &models.LoginLog{}, &models.RegisterLog{}, &models.ChangePasswordLog{}, &models.ForgetPasswordLog{}, &models.Announcement{}, &models.TrialRecord{}, &models.Card{}, &models.SystemConfig{}, &models.SignupPolicy{}))
	core.DB = db
	core.RedisEnabled = false
	core.RedisClient = nil
	core.InitMemoryCache()

	app := models.App{
		AppID:              "app-client-account-login",
		UserID:             "owner",
		Name:               "Client Account Login App",
		Status:             "active",
		LoginMode:          "account",
		BillingMode:        "time",
		BindDevice:         true,
		AllowMultiInstance: false,
		AllowMultiDevice:   false,
		HeartbeatInterval:  60,
	}
	require.NoError(t, db.Session(&gorm.Session{SkipHooks: true}).Create(&app).Error)

	passwordHash, err := bcrypt.GenerateFromPassword([]byte("secret"), bcrypt.DefaultCost)
	require.NoError(t, err)
	user := models.LicenseUser{
		UserID:         "user-client-account-login",
		AppID:          app.AppID,
		Username:       "account_user",
		PasswordHash:   string(passwordHash),
		Email:          "account@example.com",
		Phone:          "13800000000",
		Status:         models.UserStatusActive,
		BalanceTime:    120,
		BalancePoints:  30,
		LoginCount:     2,
		LoginFailCount: 4,
	}
	require.NoError(t, db.Create(&user).Error)

	session := models.Session{
		SessionID:       "session-client-account-login-old",
		AppID:           app.AppID,
		UserID:          user.UserID,
		SessionToken:    "token-client-account-login-old",
		Status:          models.SessionStatusOnline,
		DeviceID:        "device-old",
		LastHeartbeatAt: time.Now().Add(-time.Minute),
	}
	require.NoError(t, db.Create(&session).Error)

	return db, app, user, session
}

func cardLoginUsername(code string) string {
	return "card_" + strings.ReplaceAll(code, "-", "")[:8]
}

func TestClientRegisterUsesServiceAndKeepsResponseShape(t *testing.T) {
	db, _, _, _ := setupClientAuthTestEnv(t)
	app := models.App{
		AppID:              "app-client-register",
		UserID:             "owner",
		Name:               "Client Register App",
		Status:             "active",
		LoginMode:          "account",
		BindDevice:         true,
		DefaultUnbindQuota: 4,
		AllowRegister:      true,
		AllowTrial:         true,
		TrialLimitEnabled:  true,
		TrialLimit:         2,
		TrialTime:          90,
		TrialPoints:        12,
	}

	resp := invokeJSONHandler(t, ClientRegister, http.MethodPost, "/client/register", map[string]any{
		"username":       "new_register_user",
		"password":       "Secret123",
		"email":          "new-register@example.com",
		"phone":          "13700000000",
		"device_id":      "device-register",
		"device_info":    "Windows 11",
		"client_version": "1.0.0",
	}, func(c *gin.Context, req *http.Request) {
		req.RemoteAddr = "127.0.0.30:12345"
		c.Set("app", &app)
	})

	body := decodeJSONBody(t, resp)
	require.Equal(t, http.StatusOK, resp.Code)
	require.Equal(t, float64(100), body["code"])
	require.Equal(t, "注册成功", body["message"])

	data, ok := body["data"].(map[string]any)
	require.True(t, ok)
	require.Equal(t, "new_register_user", data["username"])
	// Time billing gifts time only.
	require.Equal(t, float64(90), data["balance_time"])
	require.Equal(t, float64(0), data["balance_points"])

	var storedUser models.LicenseUser
	require.NoError(t, db.Where("app_id = ? AND username = ?", app.AppID, "new_register_user").First(&storedUser).Error)
	require.Equal(t, "new-register@example.com", storedUser.Email)
	require.Equal(t, "13700000000", storedUser.Phone)
	require.Equal(t, models.UserStatusActive, storedUser.Status)
	require.Equal(t, "device-register", storedUser.DeviceID)
	require.Equal(t, 4, storedUser.UnbindQuota)
	require.Equal(t, 90, storedUser.BalanceTime)
	require.Equal(t, 0, storedUser.BalancePoints)
	require.True(t, storedUser.TrialUsed)
	require.NoError(t, bcrypt.CompareHashAndPassword([]byte(storedUser.PasswordHash), []byte("Secret123")))

	var trialRecord models.TrialRecord
	require.NoError(t, db.Where("app_id = ? AND username = ?", app.AppID, "new_register_user").First(&trialRecord).Error)
	require.Equal(t, "device-register", trialRecord.DeviceID)
	require.Equal(t, "127.0.0.30", trialRecord.IP)
	require.Equal(t, "new-register@example.com", trialRecord.Email)
	require.Equal(t, "13700000000", trialRecord.Phone)

	var registerLog models.RegisterLog
	require.NoError(t, db.Where("app_id = ? AND user_id = ?", app.AppID, storedUser.UserID).First(&registerLog).Error)
	require.Equal(t, "success", registerLog.Status)
	require.Equal(t, "127.0.0.30", registerLog.IP)
	require.Equal(t, "device-register", registerLog.DeviceID)
}

func TestClientRegisterRejectsWeakPassword(t *testing.T) {
	db, _, _, _ := setupClientAuthTestEnv(t)
	app := models.App{
		AppID:         "app-client-register-weak-password",
		UserID:        "owner",
		Name:          "Client Register Weak Password App",
		Status:        "active",
		LoginMode:     "account",
		BindDevice:    true,
		AllowRegister: true,
	}

	resp := invokeJSONHandler(t, ClientRegister, http.MethodPost, "/client/register", map[string]any{
		"username":       "weak_register_user",
		"password":       "secret123",
		"device_id":      "device-register-weak",
		"client_version": "1.0.0",
	}, func(c *gin.Context, req *http.Request) {
		c.Set("app", &app)
	})

	require.Contains(t, resp.Body.String(), "8-16 位")

	var count int64
	require.NoError(t, db.Model(&models.LicenseUser{}).Where("app_id = ? AND username = ?", app.AppID, "weak_register_user").Count(&count).Error)
	require.Zero(t, count)
}

func TestCheckRegistrationIPDailyLimitCountsSuccessfulLogsOnly(t *testing.T) {
	db, _, _, _ := setupClientAuthTestEnv(t)
	now := time.Date(2026, 7, 15, 12, 0, 0, 0, time.Local)
	require.NoError(t, db.Create(&models.SystemConfig{Key: models.ConfigRegistrationIPDailyLimit, Value: "1", Category: "security"}).Error)
	require.NoError(t, db.Create(&models.RegisterLog{AppID: "app-registration-limit", IP: "198.51.100.40", Status: "success", CreatedAt: now.Add(-time.Hour)}).Error)
	require.NoError(t, db.Create(&models.RegisterLog{AppID: "app-registration-limit", IP: "198.51.100.40", Status: "failed", CreatedAt: now.Add(-time.Hour)}).Error)

	allowed, message := checkRegistrationIPDailyLimit("app-registration-limit", "198.51.100.40", now)
	require.False(t, allowed)
	require.Equal(t, "该IP今日注册次数已达上限", message)

	allowed, message = checkRegistrationIPDailyLimit("app-registration-limit", "198.51.100.41", now)
	require.True(t, allowed, message)
}

func TestClientAccountLoginUsesServiceAndKeepsResponseShape(t *testing.T) {
	db, app, user, oldSession := setupClientAuthTestEnv(t)

	resp := invokeJSONHandler(t, ClientLogin, http.MethodPost, "/client/login", map[string]any{
		"authCode":       user.Username,
		"password":       "secret",
		"device_id":      "device-new",
		"device_info":    "Windows 11",
		"client_version": "1.0.0",
	}, func(c *gin.Context, req *http.Request) {
		req.RemoteAddr = "127.0.0.20:12345"
		req.Header.Set("User-Agent", "HexLM-Test")
		c.Set("app", &app)
	})

	body := decodeJSONBody(t, resp)
	require.Equal(t, http.StatusOK, resp.Code)
	require.Equal(t, float64(100), body["code"])
	require.Equal(t, "登录成功", body["message"])

	data, ok := body["data"].(map[string]any)
	require.True(t, ok)
	token, ok := data["token"].(string)
	require.True(t, ok)
	require.Len(t, token, 64)
	require.Equal(t, user.UserID, data["user_id"])
	require.Equal(t, user.Username, data["username"])
	require.Equal(t, float64(120), data["balance_time"])
	require.Equal(t, float64(30), data["balance_points"])
	require.Equal(t, float64(60), data["heartbeat_interval"])

	var storedOldSession models.Session
	require.NoError(t, db.Where("session_id = ?", oldSession.SessionID).First(&storedOldSession).Error)
	require.Equal(t, models.SessionStatusOffline, storedOldSession.Status)

	var newSession models.Session
	require.NoError(t, db.Where("session_token = ?", token).First(&newSession).Error)
	require.Equal(t, models.SessionStatusOnline, newSession.Status)
	require.Equal(t, app.AppID, newSession.AppID)
	require.Equal(t, user.UserID, newSession.UserID)
	require.Equal(t, "device-new", newSession.DeviceID)
	require.Equal(t, "Windows 11", newSession.DeviceInfo)
	require.Equal(t, "127.0.0.20", newSession.IP)
	require.Equal(t, "HexLM-Test", newSession.UserAgent)

	var storedUser models.LicenseUser
	require.NoError(t, db.Where("user_id = ?", user.UserID).First(&storedUser).Error)
	require.Equal(t, "device-new", storedUser.DeviceID)
	require.Equal(t, 3, storedUser.LoginCount)
	require.Equal(t, 0, storedUser.LoginFailCount)
	require.NotNil(t, storedUser.LastLoginAt)
	require.Equal(t, "127.0.0.20", storedUser.LastLoginIP)

	var loginLog models.LoginLog
	require.NoError(t, db.Where("user_id = ? AND status = ?", user.UserID, "success").First(&loginLog).Error)
	require.Equal(t, app.AppID, loginLog.AppID)
	require.Equal(t, user.Username, loginLog.Username)
	require.Equal(t, "device-new", loginLog.DeviceID)
	require.Equal(t, "password", loginLog.LoginMethod)
	require.Empty(t, loginLog.ErrorMsg)
}

func TestClientAccountLoginWrongPasswordLocksThroughService(t *testing.T) {
	db, app, user, _ := setupClientAuthTestEnv(t)
	app.ResetFailMaxAttempts = 5
	app.ResetFailLockMinutes = 20

	resp := invokeJSONHandler(t, ClientLogin, http.MethodPost, "/client/login", map[string]any{
		"authCode":       user.Username,
		"password":       "wrong-secret",
		"device_id":      "device-lock",
		"device_info":    "Windows 11",
		"client_version": "1.0.0",
	}, func(c *gin.Context, req *http.Request) {
		req.RemoteAddr = "127.0.0.21:12345"
		req.Header.Set("User-Agent", "HexLM-Test")
		c.Set("app", &app)
	})

	body := decodeJSONBody(t, resp)
	require.Equal(t, http.StatusOK, resp.Code)
	require.Equal(t, float64(203), body["code"])
	require.Equal(t, "账号已被锁定", body["message"])

	var storedUser models.LicenseUser
	require.NoError(t, db.Where("user_id = ?", user.UserID).First(&storedUser).Error)
	require.Equal(t, 5, storedUser.LoginFailCount)
	require.NotNil(t, storedUser.LockedUntil)

	var loginLog models.LoginLog
	require.NoError(t, db.Where("user_id = ? AND status = ?", user.UserID, "failed").First(&loginLog).Error)
	require.Equal(t, app.AppID, loginLog.AppID)
	require.Equal(t, user.Username, loginLog.Username)
	require.Equal(t, "device-lock", loginLog.DeviceID)
	require.Equal(t, "password", loginLog.LoginMethod)
	require.Equal(t, "登录失败次数过多，账号已被锁定", loginLog.ErrorMsg)
}

func TestClientAccountLoginRequiresCaptchaAfterFailedAttempt(t *testing.T) {
	_, app, user, _ := setupClientAuthTestEnv(t)
	app.ResetFailMaxAttempts = 10
	app.ResetFailLockMinutes = 20

	oldStore := loginCaptchaStore
	loginCaptchaStore = base64Captcha.NewMemoryStore(32, 5*time.Minute)
	t.Cleanup(func() {
		loginCaptchaStore = oldStore
	})

	ip := "127.0.0.22"
	firstResp := invokeJSONHandler(t, ClientLogin, http.MethodPost, "/client/login", map[string]any{
		"authCode":       user.Username,
		"password":       "wrong-secret",
		"device_id":      "device-captcha",
		"device_info":    "Windows 11",
		"client_version": "1.0.0",
	}, func(c *gin.Context, req *http.Request) {
		req.RemoteAddr = ip + ":12345"
		req.Header.Set("User-Agent", "HexLM-Test")
		c.Set("app", &app)
	})

	firstBody := decodeJSONBody(t, firstResp)
	require.Equal(t, http.StatusOK, firstResp.Code)
	require.Equal(t, float64(kit.CodeUsernameOrPasswordError), firstBody["code"])
	data, ok := firstBody["data"].(map[string]any)
	require.True(t, ok)
	require.Equal(t, true, data["captcha_required"])

	missingCaptchaResp := invokeJSONHandler(t, ClientLogin, http.MethodPost, "/client/login", map[string]any{
		"authCode":       user.Username,
		"password":       "secret",
		"device_id":      "device-captcha",
		"device_info":    "Windows 11",
		"client_version": "1.0.0",
	}, func(c *gin.Context, req *http.Request) {
		req.RemoteAddr = ip + ":12345"
		req.Header.Set("User-Agent", "HexLM-Test")
		c.Set("app", &app)
	})

	missingCaptchaBody := decodeJSONBody(t, missingCaptchaResp)
	require.Equal(t, http.StatusOK, missingCaptchaResp.Code)
	require.Equal(t, float64(kit.CodeVerificationCodeError), missingCaptchaBody["code"])
	require.Equal(t, "图形验证码错误或已过期", missingCaptchaBody["message"])
	data, ok = missingCaptchaBody["data"].(map[string]any)
	require.True(t, ok)
	require.Equal(t, true, data["captcha_required"])

	require.NoError(t, loginCaptchaStore.Set("client-captcha-id", "AbC4"))
	successResp := invokeJSONHandler(t, ClientLogin, http.MethodPost, "/client/login", map[string]any{
		"authCode":       user.Username,
		"password":       "secret",
		"captcha_id":     "client-captcha-id",
		"captcha":        "abc4",
		"device_id":      "device-captcha",
		"device_info":    "Windows 11",
		"client_version": "1.0.0",
	}, func(c *gin.Context, req *http.Request) {
		req.RemoteAddr = ip + ":12345"
		req.Header.Set("User-Agent", "HexLM-Test")
		c.Set("app", &app)
	})

	successBody := decodeJSONBody(t, successResp)
	require.Equal(t, http.StatusOK, successResp.Code)
	require.Equal(t, float64(100), successBody["code"])
	require.Equal(t, "登录成功", successBody["message"])
}

func TestClientCaptchaHandlersReturnConfigAndImage(t *testing.T) {
	setupClientAuthTestEnv(t)

	oldStore := loginCaptchaStore
	loginCaptchaStore = base64Captcha.NewMemoryStore(32, 5*time.Minute)
	t.Cleanup(func() {
		loginCaptchaStore = oldStore
	})

	configResp := invokeJSONHandler(t, GetClientCaptchaConfig, http.MethodGet, "/client/captcha-config", nil, nil)
	configBody := decodeJSONBody(t, configResp)
	require.Equal(t, http.StatusOK, configResp.Code)
	require.Equal(t, float64(100), configBody["code"])
	data, ok := configBody["data"].(map[string]any)
	require.True(t, ok)
	require.Equal(t, true, data["enabled"])
	require.NotEmpty(t, data["complexity"])

	captchaResp := invokeJSONHandler(t, GetClientCaptcha, http.MethodGet, "/client/captcha", nil, nil)
	captchaBody := decodeJSONBody(t, captchaResp)
	require.Equal(t, http.StatusOK, captchaResp.Code)
	require.Equal(t, float64(100), captchaBody["code"])
	data, ok = captchaBody["data"].(map[string]any)
	require.True(t, ok)
	require.NotEmpty(t, data["captcha_id"])
	require.Contains(t, data["image"], "data:image/png;base64,")
	require.Equal(t, float64(300), data["expires_in"])
}

func TestClientCardLoginUsesServiceBeforeSessionAndKeepsResponseShape(t *testing.T) {
	oldLogger := kit.Logger
	kit.Logger = zap.NewNop()
	t.Cleanup(func() { kit.Logger = oldLogger })

	db, _, _, _ := setupClientAuthTestEnv(t)
	app := models.App{
		AppID:              "app-client-card-login",
		UserID:             "owner",
		Name:               "Client Card Login App",
		Status:             "active",
		LoginMode:          "card",
		BillingMode:        "time",
		BindDevice:         true,
		AllowMultiInstance: false,
		AllowMultiDevice:   false,
		HeartbeatInterval:  45,
	}
	card := models.Card{
		CardID:      "card-client-login",
		AppID:       app.AppID,
		Code:        "CARDLOGIN01",
		Type:        "week",
		UsageType:   models.CardUsageLogin,
		Status:      models.CardStatusUnused,
		TimeValue:   180,
		PointsValue: 16,
	}
	require.NoError(t, db.Create(&card).Error)

	resp := invokeJSONHandler(t, ClientLogin, http.MethodPost, "/client/login", map[string]any{
		"authCode":       card.Code,
		"device_id":      "device-card-login",
		"device_info":    "Windows 11",
		"client_version": "1.0.0",
	}, func(c *gin.Context, req *http.Request) {
		req.RemoteAddr = "127.0.0.40:12345"
		req.Header.Set("User-Agent", "HexLM-Card-Test")
		c.Set("app", &app)
	})

	body := decodeJSONBody(t, resp)
	require.Equal(t, http.StatusOK, resp.Code)
	require.Equal(t, float64(100), body["code"])
	require.Equal(t, "登录成功", body["message"])

	data, ok := body["data"].(map[string]any)
	require.True(t, ok)
	token, ok := data["token"].(string)
	require.True(t, ok)
	require.NotEmpty(t, token)
	require.Equal(t, cardLoginUsername(card.Code), data["username"])
	require.Equal(t, float64(180), data["balance_time"])
	require.Equal(t, float64(16), data["balance_points"])
	require.Equal(t, float64(45), data["heartbeat_interval"])

	var storedUser models.LicenseUser
	require.NoError(t, db.Where("app_id = ? AND username = ?", app.AppID, cardLoginUsername(card.Code)).First(&storedUser).Error)
	require.Equal(t, "device-card-login", storedUser.DeviceID)
	require.Equal(t, 180, storedUser.BalanceTime)
	require.Equal(t, 16, storedUser.BalancePoints)
	require.Equal(t, 1, storedUser.LoginCount)
	require.NotNil(t, storedUser.LastLoginAt)
	require.Equal(t, "127.0.0.40", storedUser.LastLoginIP)

	var storedCard models.Card
	require.NoError(t, db.Where("card_id = ?", card.CardID).First(&storedCard).Error)
	require.Equal(t, models.CardStatusBound, storedCard.Status)
	require.NotNil(t, storedCard.UsedBy)
	require.Equal(t, storedUser.UserID, *storedCard.UsedBy)
	require.NotNil(t, storedCard.UsedAt)

	var newSession models.Session
	require.NoError(t, db.Where("session_token = ?", token).First(&newSession).Error)
	require.Equal(t, models.SessionStatusOnline, newSession.Status)
	require.NotEmpty(t, newSession.SessionID)
	require.Equal(t, app.AppID, newSession.AppID)
	require.Equal(t, storedUser.UserID, newSession.UserID)
	require.Equal(t, "device-card-login", newSession.DeviceID)
	require.Equal(t, "Windows 11", newSession.DeviceInfo)
	require.Equal(t, "127.0.0.40", newSession.IP)
	require.Equal(t, "HexLM-Card-Test", newSession.UserAgent)

	var loginLog models.LoginLog
	require.NoError(t, db.Where("user_id = ? AND status = ?", storedUser.UserID, "success").First(&loginLog).Error)
	require.Equal(t, app.AppID, loginLog.AppID)
	require.Equal(t, storedUser.Username, loginLog.Username)
	require.Equal(t, "device-card-login", loginLog.DeviceID)
	require.Equal(t, "card", loginLog.LoginMethod)
	require.Empty(t, loginLog.ErrorMsg)
}

func TestClientAccountLoginSuccessFinalizationDoesNotDirectlyUseCoreDB(t *testing.T) {
	loginBody := clientAuthFunctionBody(t, "clientAccountLogin")
	require.Contains(t, loginBody, "checkAccountLogin")
	require.Contains(t, loginBody, "finalizeAccountLogin")

	accountCheckBody := clientAuthFunctionBody(t, "checkAccountLogin")
	require.Contains(t, accountCheckBody, "CheckAccountLogin")

	finalizeBody := clientAuthFunctionBody(t, "finalizeAccountLogin")
	require.Contains(t, finalizeBody, "FinalizeAccountLogin")
	for _, body := range []string{loginBody, accountCheckBody, finalizeBody} {
		require.NotContains(t, body, `core.DB.Where("app_id = ? AND username = ?"`)
		require.NotContains(t, body, `Update("login_fail_count"`)
		require.NotContains(t, body, `"locked_until":`)
		require.NotContains(t, body, "bcrypt.CompareHashAndPassword")
		require.NotContains(t, body, "handleSessionControl(app, &user, deviceID)")
		require.NotContains(t, body, "core.DB.Create(&session)")
		require.NotContains(t, body, `"login_count":`)
		require.NotContains(t, body, `Update("device_id", deviceID)`)
	}
}

func TestClientAccountLoginMapsFinalizationAuthorizationErrors(t *testing.T) {
	body := clientAuthFunctionBody(t, "rejectFinalizeError")
	require.Contains(t, body, "ErrAccountLoginFinalizeUserBanned")
	require.Contains(t, body, "ErrAccountLoginFinalizeUserLocked")
	require.Contains(t, body, "ErrAccountLoginFinalizeUserExpired")
}

func TestCreateLoginLogWithSQLiteWriteAdmissionHeldUsesStructuredInput(t *testing.T) {
	db, app, _, _ := setupClientAuthTestEnv(t)
	oldConfig := config.ConfigData
	config.ConfigData = config.DefaultConfig()
	config.ConfigData.Database.Type = "sqlite"
	t.Cleanup(func() { config.ConfigData = oldConfig })

	release, acquired := kit.TryAcquireSQLiteWriteAdmissionFor(kit.SQLiteWriteAdmissionOperationClientLoginAudit)
	require.True(t, acquired)
	defer release()

	input := services.LoginLogInput{
		AppID:       app.AppID,
		UserID:      "user-structured-login-log",
		Username:    "structured_login_log",
		DeviceID:    "device-structured-login-log",
		LoginMethod: "password",
		Status:      "success",
	}
	require.NoError(t, CreateLoginLogWithSQLiteWriteAdmissionHeld(input))

	var loginLog models.LoginLog
	require.NoError(t, db.Where("user_id = ?", input.UserID).First(&loginLog).Error)
	require.Equal(t, input, services.LoginLogInput{
		AppID:         loginLog.AppID,
		UserID:        loginLog.UserID,
		Username:      loginLog.Username,
		DeviceID:      loginLog.DeviceID,
		IP:            loginLog.IP,
		UserAgent:     loginLog.UserAgent,
		DeviceInfo:    loginLog.DeviceInfo,
		ClientIP:      loginLog.ClientIP,
		ClientVersion: loginLog.ClientVersion,
		LoginMethod:   loginLog.LoginMethod,
		Status:        loginLog.Status,
		ErrorMsg:      loginLog.ErrorMsg,
	})
}

func TestClientTrialLoginRefusesOutsideTheSignupGiftWindow(t *testing.T) {
	db, app, _, _ := setupClientAuthTestEnv(t)
	app.AllowTrial = true
	app.TrialTime = 60
	// A window that ended long ago: the trial is closed even though the switch is on.
	require.NoError(t, db.Create(&models.SignupPolicy{
		AppID: app.AppID, SignupMode: models.SignupModeScan, GiftStart: "2020-01-01", GiftEnd: "2020-01-31",
	}).Error)

	oldLimiter := kit.CurrentRateLimiter()
	kit.SetGlobalRateLimiter(kit.NewDisabledRateLimiter())
	t.Cleanup(func() { kit.SetGlobalRateLimiter(oldLimiter) })

	router := gin.New()
	router.Use(func(c *gin.Context) {
		c.Set("app", &app)
		c.Next()
	})
	router.POST("/client/trial-login", ClientTrialLogin)

	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodPost, "/client/trial-login", strings.NewReader(`{"device_id":"device-trial-window","device_info":"Windows 11","client_version":"1.0.0"}`))
	request.Header.Set("Content-Type", "application/json")
	router.ServeHTTP(recorder, request)

	body := decodeJSONBody(t, recorder)
	require.NotEqual(t, float64(100), body["code"])
	require.Contains(t, body["message"], "注册福利")

	var users int64
	require.NoError(t, db.Model(&models.LicenseUser{}).Where("app_id = ? AND trial_used = ?", app.AppID, true).Count(&users).Error)
	require.Zero(t, users)
}

func TestClientTrialLoginPersistsAuditWithGlobalSQLiteAdmissionHeld(t *testing.T) {
	db, app, _, _ := setupClientAuthTestEnv(t)
	app.AllowTrial = true
	app.TrialTime = 60
	app.TrialPoints = 10

	oldConfig := config.ConfigData
	oldLimiter := kit.CurrentRateLimiter()
	oldLogger := kit.Logger
	config.ConfigData = config.DefaultConfig()
	config.ConfigData.Database.Type = "sqlite"
	kit.SetGlobalRateLimiter(kit.NewDisabledRateLimiter())
	kit.Logger = zap.NewNop()
	t.Cleanup(func() {
		config.ConfigData = oldConfig
		kit.SetGlobalRateLimiter(oldLimiter)
		kit.Logger = oldLogger
	})

	router := gin.New()
	router.Use(middleware.SQLiteWriteAdmissionMiddleware())
	router.Use(func(c *gin.Context) {
		c.Set("app", &app)
		c.Next()
	})
	router.POST("/client/trial-login", ClientTrialLogin)

	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodPost, "/client/trial-login", strings.NewReader(`{"device_id":"device-trial-admission","device_info":"Windows 11","client_version":"1.0.0"}`))
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("User-Agent", "trial-admission-test")
	request.RemoteAddr = "127.0.0.80:12345"
	router.ServeHTTP(recorder, request)

	body := decodeJSONBody(t, recorder)
	require.Equal(t, http.StatusOK, recorder.Code)
	require.Equal(t, float64(100), body["code"])

	var loginLog models.LoginLog
	require.NoError(t, db.Where("app_id = ? AND login_method = ? AND status = ?", app.AppID, "trial", "success").First(&loginLog).Error)
	require.Equal(t, "device-trial-admission", loginLog.DeviceID)
	require.Equal(t, "trial-admission-test", loginLog.UserAgent)
}

func TestClientTrialLoginRateLimitPersistsFailureAudit(t *testing.T) {
	db, app, _, _ := setupClientAuthTestEnv(t)
	app.AllowTrial = true
	oldLimiter := kit.CurrentRateLimiter()
	t.Cleanup(func() { kit.SetGlobalRateLimiter(oldLimiter) })
	kit.SetGlobalRateLimiter(kit.NewRateLimitManager(kit.RateLimitConfig{
		Enabled: true, Algorithm: "token_bucket", Capacity: 1, Rate: 0.001,
	}))

	const remoteAddress = "127.0.0.81:12345"
	for range 5 {
		response := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(response)
		request := httptest.NewRequest(http.MethodPost, "/client/trial-login", nil)
		request.RemoteAddr = remoteAddress
		c.Request = request
		allowed, errMessage := checkRateLimit(c, 5*time.Second, 5)
		require.True(t, allowed, errMessage)
	}

	response := invokeJSONHandler(t, ClientTrialLogin, http.MethodPost, "/client/trial-login", map[string]any{
		"device_id":      "device-trial-rate-limit",
		"device_info":    "Windows 11",
		"client_version": "1.0.0",
	}, func(c *gin.Context, request *http.Request) {
		request.RemoteAddr = remoteAddress
		request.Header.Set("User-Agent", "trial-rate-limit-test")
		c.Set("app", &app)
	})

	require.Equal(t, http.StatusOK, response.Code)
	require.Equal(t, float64(kit.CodeRateLimited), decodeJSONBody(t, response)["code"])

	var loginLog models.LoginLog
	require.NoError(t, db.Where("app_id = ? AND login_method = ? AND status = ?", app.AppID, "trial", trialLoginStatusFailed).First(&loginLog).Error)
	require.Equal(t, "device-trial-rate-limit", loginLog.DeviceID)
	require.Equal(t, "trial-rate-limit-test", loginLog.UserAgent)
	require.Equal(t, "请求过于频繁，请稍后再试", loginLog.ErrorMsg)
}

func TestResolveTrialLoginUserRejectsMalformedResults(t *testing.T) {
	tests := []struct {
		name   string
		result *services.CreateTrialLoginSessionResult
	}{
		{name: "nil result"},
		{name: "missing user", result: &services.CreateTrialLoginSessionResult{}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			response := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(response)

			user, ok := resolveTrialLoginUser(c, tt.result)
			require.False(t, ok)
			require.Nil(t, user)
			assertBusinessError(t, response, kit.CodeSystemError, kit.GetErrorMessage(kit.CodeSystemError))
		})
	}
}

func TestClientRegisterUserCreationDoesNotDirectlyUseCoreDB(t *testing.T) {
	body := clientAuthFunctionBody(t, "ClientRegister")
	require.Contains(t, body, "RegisterLicenseUser")
	require.NotContains(t, body, "Model(&models.LicenseUser{})")
	require.NotContains(t, body, "core.DB.Create(&user)")
	require.NotContains(t, body, "bcrypt.GenerateFromPassword")
}

func TestClientCardLoginPreSessionDoesNotDirectlyUseCoreDB(t *testing.T) {
	body := clientAuthFunctionBody(t, "clientCardLogin")
	require.Contains(t, body, "PrepareCardLogin")
	require.Contains(t, body, "CompleteCardLoginPreSession")
	require.Contains(t, body, "CreateCardLoginSession")
	require.NotContains(t, body, "validateCardForLogin")
	require.NotContains(t, body, "findOrCreateUserForCard")
	require.NotContains(t, body, "rechargeCardToUser")
	require.NotContains(t, body, "markCardBound")
	require.NotContains(t, body, "createUserSession")
	require.NotContains(t, body, "Model(user).Updates")
}

func TestClientAuthSupportHelpersDoNotDirectlyUseCoreDB(t *testing.T) {
	expected := map[string]string{
		"CreateTrialRecord":    "CreateTrialRecord",
		"CreateRegisterLog":    "CreateRegisterLog",
		"CheckDeviceBlacklist": "CheckDeviceBlacklist",
	}
	seen := map[string]bool{}

	for name, serviceCall := range expected {
		body := clientAuthFunctionBody(t, name)
		require.Contains(t, body, "serviceProvider().ClientAuth()")
		require.Contains(t, body, serviceCall)
		require.NotContains(t, body, "core.DB")
		require.NotContains(t, body, "models.TrialRecord")
		require.NotContains(t, body, "models.RegisterLog")
		require.NotContains(t, body, "models.LoginLog")
		require.NotContains(t, body, "models.DeviceBlacklist")
		seen[name] = true
	}

	for name := range expected {
		require.True(t, seen[name], "%s function not found", name)
	}
}

func TestClientDeviceUnbindHelpersDoNotDirectlyUseCoreDB(t *testing.T) {
	expected := map[string]string{
		"UnbindDeviceInternal":   "UnbindDeviceInternal",
		"CheckDeviceUnbindLimit": "CheckDeviceUnbindLimit",
	}
	seen := map[string]bool{}

	for name, serviceCall := range expected {
		body := clientAuthFunctionBody(t, name)
		require.Contains(t, body, "serviceProvider().ClientAuth()")
		require.Contains(t, body, serviceCall)
		require.NotContains(t, body, "core.DB")
		require.NotContains(t, body, "models.UnbindLog")
		require.NotContains(t, body, "Save(")
		seen[name] = true
	}

	for name := range expected {
		require.True(t, seen[name], "%s function not found", name)
	}
}
