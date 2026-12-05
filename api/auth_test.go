/******************************************************************************
 *  File: api/auth_test.go
 *  Description: Unit tests for auth module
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
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"hexlm/config"
	"hexlm/database/core"
	"hexlm/database/models"
	"hexlm/internal/kit"
	"hexlm/internal/middleware"

	"github.com/alicebob/miniredis/v2"
	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"github.com/golang-jwt/jwt/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"
)

// ========== 测试环境设置 ==========

type authTestEnv struct {
	app1       models.App
	app2       models.App
	admin      models.User
	adminToken string
	db         *gorm.DB
}

func setupAuthTestEnv(t *testing.T) *authTestEnv {
	t.Helper()

	gin.SetMode(gin.TestMode)

	// 保存原始状态
	oldDB := core.DB
	oldConfig := config.ConfigData
	oldSecret := kit.GetSecretKey()
	oldInstalled := core.IsRuntimeInstalled()

	t.Cleanup(func() {
		if core.DB != nil {
			if sqlDB, err := core.DB.DB(); err == nil {
				require.NoError(t, sqlDB.Close())
			}
		}
		core.DB = oldDB
		config.ConfigData = oldConfig
		kit.SetSecretKeyBytes(oldSecret)
		core.SetRuntimeInstalled(oldInstalled)
	})

	// 设置测试配置
	config.ConfigData = config.DefaultConfig()
	config.ConfigData.JWT.Secret = "test-secret-key-32-bytes-long!!"
	config.ConfigData.JWT.Version = 1
	config.ConfigData.JWT.AccessTokenExpire = 3600
	kit.SetSecretKey(config.ConfigData.JWT.Secret)
	core.SetRuntimeInstalled(true)

	// 初始化 logger（避免 nil pointer）
	if err := kit.InitLogger("", "error", false); err != nil {
		t.Logf("警告: logger 初始化失败: %v", err)
	}

	// 创建内存数据库
	dsn := "file:auth_test?mode=memory&cache=shared"
	db, err := gorm.Open(sqlite.Open(dsn), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(
		&models.App{},
		&models.User{},
		&models.Session{},
		&models.SystemConfig{},
		&models.Agent{},
	))
	core.DB = db

	// 创建管理员
	passwordHash, err := bcrypt.GenerateFromPassword([]byte("Admin123"), bcrypt.DefaultCost)
	require.NoError(t, err)

	admin := models.User{
		UserID:       "admin-001",
		Username:     "admin",
		Email:        "admin@example.test",
		PasswordHash: string(passwordHash),
		Role:         models.UserRoleAdmin,
	}
	require.NoError(t, db.Create(&admin).Error)

	// 创建测试应用
	app1 := models.App{
		AppID:  "app-test-001",
		UserID: admin.UserID,
		Name:   "Test App 1",
		Status: "active",
	}
	require.NoError(t, db.Create(&app1).Error)

	app2 := models.App{
		AppID:  "app-test-002",
		UserID: admin.UserID,
		Name:   "Test App 2",
		Status: "active",
	}
	require.NoError(t, db.Create(&app2).Error)

	// 添加系统配置（禁用登录验证码以便测试）
	loginCaptchaDisabled := models.SystemConfig{
		Key:   "login_captcha_enabled",
		Value: "false",
	}
	require.NoError(t, db.Create(&loginCaptchaDisabled).Error)

	// 生成带后台会话绑定的管理员 token
	token, refreshToken, err := kit.GenerateTokenPair(admin.UserID, admin.Username, admin.Role)
	require.NoError(t, err)
	refreshClaims, err := kit.ParseToken(refreshToken)
	require.NoError(t, err)
	require.NoError(t, db.Create(&models.Session{
		SessionID:       "session-auth-env-admin",
		AppID:           models.AdminConsoleAppID,
		UserID:          admin.UserID,
		SessionToken:    refreshClaims.ID,
		Status:          models.SessionStatusOnline,
		LastHeartbeatAt: time.Now(),
	}).Error)

	return &authTestEnv{
		app1:       app1,
		app2:       app2,
		admin:      admin,
		adminToken: token,
		db:         db,
	}
}

// ========== 登录测试 ==========

func TestLoginSuccess(t *testing.T) {
	env := setupAuthTestEnv(t)

	// 创建登录路由
	r := gin.New()
	r.POST("/auth/login", Login)

	body := map[string]any{
		"username": "admin",
		"password": "Admin123",
	}
	jsonBody, _ := json.Marshal(body)
	req := httptest.NewRequest(http.MethodPost, "/auth/login", bytes.NewReader(jsonBody))
	req.Header.Set("Content-Type", "application/json")

	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	assert.Equal(t, http.StatusOK, w.Code)

	var resp map[string]any
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))

	assert.NotEmpty(t, resp["access_token"])
	assert.Equal(t, float64(3600), resp["expires_in"])
	user, ok := resp["user"].(map[string]any)
	require.True(t, ok)
	require.Equal(t, env.admin.Email, user["email"])

	refreshToken := requireRefreshTokenCookie(t, w.Result())
	refreshClaims, err := kit.ParseToken(refreshToken)
	require.NoError(t, err)

	var sessionCount int64
	require.NoError(t, env.db.Model(&models.Session{}).
		Where("app_id = ? AND user_id = ? AND session_token = ? AND status = ?", "admin", env.admin.UserID, refreshClaims.ID, models.SessionStatusOnline).
		Count(&sessionCount).Error)
	require.Equal(t, int64(1), sessionCount)
}

func TestLoginSupersedesPreviousCookieSession(t *testing.T) {
	env := setupAuthTestEnv(t)

	r := gin.New()
	r.POST("/auth/login", Login)

	login := func(cookieValue, userAgent string) (string, string) {
		jsonBody, _ := json.Marshal(map[string]any{"username": "admin", "password": "Admin123"})
		req := httptest.NewRequest(http.MethodPost, "/auth/login", bytes.NewReader(jsonBody))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("User-Agent", userAgent)
		if cookieValue != "" {
			req.AddCookie(&http.Cookie{Name: refreshTokenCookieName, Value: cookieValue})
		}
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		require.Equal(t, http.StatusOK, w.Code)
		rt := requireRefreshTokenCookie(t, w.Result())
		claims, err := kit.ParseRefreshToken(rt)
		require.NoError(t, err)
		return rt, claims.ID
	}

	firstCookie, firstID := login("", "BrowserA/1.0")
	_, secondID := login(firstCookie, "BrowserA/2.0")
	_, otherDeviceID := login("", "BrowserB/1.0")

	var sessions []models.Session
	require.NoError(t, env.db.Where("app_id = ? AND user_id = ?", models.AdminConsoleAppID, env.admin.UserID).Find(&sessions).Error)
	tokens := make([]string, 0, len(sessions))
	for _, s := range sessions {
		tokens = append(tokens, s.SessionToken)
	}
	require.NotContains(t, tokens, firstID, "previous browser cookie session should be removed on re-login")
	require.Contains(t, tokens, secondID, "latest browser session should remain active")
	require.Contains(t, tokens, otherDeviceID, "separate device session should remain active")
}

func TestLoginIncludesForcePasswordChangeFlag(t *testing.T) {
	env := setupAuthTestEnv(t)
	require.NoError(t, env.db.Model(&models.User{}).
		Where("user_id = ?", env.admin.UserID).
		Update("force_password_change", true).Error)

	r := gin.New()
	r.POST("/auth/login", Login)

	body := map[string]any{
		"username": "admin",
		"password": "Admin123",
	}
	jsonBody, _ := json.Marshal(body)
	req := httptest.NewRequest(http.MethodPost, "/auth/login", bytes.NewReader(jsonBody))
	req.Header.Set("Content-Type", "application/json")

	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	require.Equal(t, http.StatusOK, w.Code)

	var resp map[string]any
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
	user, ok := resp["user"].(map[string]any)
	require.True(t, ok)
	require.Equal(t, true, user["force_password_change"])
}

func TestLoginWrongPassword(t *testing.T) {
	_ = setupAuthTestEnv(t)

	r := gin.New()
	r.POST("/auth/login", Login)

	body := map[string]any{
		"username": "admin",
		"password": "WrongPassword",
	}
	jsonBody, _ := json.Marshal(body)
	req := httptest.NewRequest(http.MethodPost, "/auth/login", bytes.NewReader(jsonBody))
	req.Header.Set("Content-Type", "application/json")

	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	assert.Equal(t, http.StatusUnauthorized, w.Code)

	var resp map[string]any
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
	assert.Contains(t, resp["error"], "账号或密码错误")
}

func TestLoginUserNotFound(t *testing.T) {
	_ = setupAuthTestEnv(t)

	r := gin.New()
	r.POST("/auth/login", Login)

	body := map[string]any{
		"username": "nonexistent",
		"password": "AnyPassword",
	}
	jsonBody, _ := json.Marshal(body)
	req := httptest.NewRequest(http.MethodPost, "/auth/login", bytes.NewReader(jsonBody))
	req.Header.Set("Content-Type", "application/json")

	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	assert.Equal(t, http.StatusUnauthorized, w.Code)
}

func TestUpdateProfileClearsForcePasswordChangeWhenPasswordChanges(t *testing.T) {
	env := setupAuthTestEnv(t)
	require.NoError(t, env.db.Model(&models.User{}).
		Where("user_id = ?", env.admin.UserID).
		Update("force_password_change", true).Error)

	r := gin.New()
	r.PUT("/auth/me", UpdateProfile)

	body := map[string]any{
		"old_password": "Admin123",
		"new_password": "NewSecret123",
	}
	jsonBody, _ := json.Marshal(body)
	req := httptest.NewRequest(http.MethodPut, "/auth/me", bytes.NewReader(jsonBody))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+env.adminToken)

	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	require.Equal(t, http.StatusOK, w.Code)

	var user models.User
	require.NoError(t, env.db.Where("user_id = ?", env.admin.UserID).First(&user).Error)
	require.False(t, user.ForcePasswordChange)
	require.NoError(t, bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte("NewSecret123")))
}

func TestUpdateProfileRejectsUnchangedAdminPassword(t *testing.T) {
	env := setupAuthTestEnv(t)
	require.NoError(t, env.db.Model(&models.User{}).
		Where("user_id = ?", env.admin.UserID).
		Update("force_password_change", true).Error)

	r := gin.New()
	r.PUT("/auth/me", UpdateProfile)

	body := map[string]any{
		"old_password": "Admin123",
		"new_password": "Admin123",
	}
	jsonBody, _ := json.Marshal(body)
	req := httptest.NewRequest(http.MethodPut, "/auth/me", bytes.NewReader(jsonBody))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+env.adminToken)

	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	require.Equal(t, http.StatusBadRequest, w.Code)

	var resp map[string]any
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
	require.Contains(t, resp["error"], "新密码不能与当前密码相同")

	var user models.User
	require.NoError(t, env.db.Where("user_id = ?", env.admin.UserID).First(&user).Error)
	require.True(t, user.ForcePasswordChange)
	require.NoError(t, bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte("Admin123")))
}

func TestUpdateProfileRejectsAdminPasswordOutsidePolicy(t *testing.T) {
	env := setupAuthTestEnv(t)

	r := gin.New()
	r.PUT("/auth/me", UpdateProfile)

	body := map[string]any{
		"old_password": "Admin123",
		"new_password": "Secret12345678901",
	}
	jsonBody, _ := json.Marshal(body)
	req := httptest.NewRequest(http.MethodPut, "/auth/me", bytes.NewReader(jsonBody))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+env.adminToken)

	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	require.Equal(t, http.StatusBadRequest, w.Code)

	var resp map[string]any
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
	require.Contains(t, resp["error"], "8-16 位")

	var user models.User
	require.NoError(t, env.db.Where("user_id = ?", env.admin.UserID).First(&user).Error)
	require.NoError(t, bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte("Admin123")))
}

func TestUpdateProfileRejectsAgentPasswordOutsidePolicy(t *testing.T) {
	env := setupAuthTestEnv(t)
	passwordHash, err := bcrypt.GenerateFromPassword([]byte("Agent123"), bcrypt.DefaultCost)
	require.NoError(t, err)
	require.NoError(t, env.db.Create(&models.Agent{
		AgentID:      "agent-profile-weak-password",
		UserID:       env.admin.UserID,
		Name:         "Profile Weak Password",
		Username:     "agent_profile_weak_password",
		PasswordHash: string(passwordHash),
		Status:       models.AgentStatusActive,
	}).Error)
	token, err := kit.GenerateToken("agent-profile-weak-password", "agent_profile_weak_password", models.UserRoleAgent)
	require.NoError(t, err)

	r := gin.New()
	r.PUT("/auth/me", UpdateProfile)

	body := map[string]any{
		"old_password": "Agent123",
		"new_password": "secret123",
	}
	jsonBody, _ := json.Marshal(body)
	req := httptest.NewRequest(http.MethodPut, "/auth/me", bytes.NewReader(jsonBody))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+token)

	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	require.Equal(t, http.StatusBadRequest, w.Code)

	var resp map[string]any
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
	require.Contains(t, resp["error"], "8-16 位")

	var agent models.Agent
	require.NoError(t, env.db.Where("agent_id = ?", "agent-profile-weak-password").First(&agent).Error)
	require.NoError(t, bcrypt.CompareHashAndPassword([]byte(agent.PasswordHash), []byte("Agent123")))
}

// ========== JWT Token 验证测试 ==========

func TestJWTTokenValidation(t *testing.T) {
	env := setupAuthTestEnv(t)

	r := gin.New()
	r.Use(middleware.AdminAuthMiddleware())
	r.GET("/protected", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"message": "success"})
	})

	t.Run("valid token", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/protected", nil)
		req.Header.Set("Authorization", "Bearer "+env.adminToken)
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		assert.Equal(t, http.StatusOK, w.Code)
	})

	t.Run("missing token", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/protected", nil)
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		assert.Equal(t, http.StatusUnauthorized, w.Code)
	})

	t.Run("invalid token", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/protected", nil)
		req.Header.Set("Authorization", "Bearer invalid-token")
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		assert.Equal(t, http.StatusUnauthorized, w.Code)
	})
}

// ========== 刷新 Token 测试 ==========

func TestRefreshToken(t *testing.T) {
	env := setupAuthTestEnv(t)

	// 先登录获取 refresh token
	r := gin.New()
	r.POST("/auth/login", Login)
	r.POST("/auth/refresh", RefreshToken)

	// 登录
	body := map[string]any{
		"username": "admin",
		"password": "Admin123",
	}
	jsonBody, _ := json.Marshal(body)
	req := httptest.NewRequest(http.MethodPost, "/auth/login", bytes.NewReader(jsonBody))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	require.Equal(t, http.StatusOK, w.Code)

	// refresh_token 通过 cookie 设置
	refreshToken := requireRefreshTokenCookie(t, w.Result())
	oldRefreshClaims, err := kit.ParseToken(refreshToken)
	require.NoError(t, err)

	var sessionBefore models.Session
	require.NoError(t, env.db.Where("app_id = ? AND user_id = ? AND session_token = ?", "admin", env.admin.UserID, oldRefreshClaims.ID).First(&sessionBefore).Error)

	// 刷新 token
	refreshBody := map[string]any{
		"refresh_token": refreshToken,
	}
	jsonRefreshBody, _ := json.Marshal(refreshBody)
	req = httptest.NewRequest(http.MethodPost, "/auth/refresh", bytes.NewReader(jsonRefreshBody))
	req.Header.Set("Content-Type", "application/json")
	w = httptest.NewRecorder()
	r.ServeHTTP(w, req)

	assert.Equal(t, http.StatusOK, w.Code)
	var refreshResp map[string]any
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &refreshResp))
	assert.NotEmpty(t, refreshResp["access_token"])

	newRefreshToken := requireRefreshTokenCookie(t, w.Result())
	newRefreshClaims, err := kit.ParseToken(newRefreshToken)
	require.NoError(t, err)
	require.NotEqual(t, oldRefreshClaims.ID, newRefreshClaims.ID)

	var sessionAfter models.Session
	require.NoError(t, env.db.Where("session_id = ?", sessionBefore.SessionID).First(&sessionAfter).Error)
	require.Equal(t, newRefreshClaims.ID, sessionAfter.SessionToken)
	require.Equal(t, models.SessionStatusOnline, sessionAfter.Status)
}

func TestRefreshTokenKeepsAdminSessionWhenRotationClaimFails(t *testing.T) {
	originalConfig := config.ConfigData
	var originalRedisConfig config.RedisConfig
	if originalConfig != nil {
		originalRedisConfig = originalConfig.Redis
	}
	t.Cleanup(func() {
		if originalConfig != nil && config.ConfigData != nil {
			config.ConfigData.Redis = originalRedisConfig
		}
		require.NoError(t, kit.InitJWTBlacklist())
	})

	env := setupAuthTestEnv(t)

	r := gin.New()
	r.POST("/auth/login", Login)
	r.POST("/auth/refresh", RefreshToken)

	loginBody, err := json.Marshal(map[string]any{
		"username": "admin",
		"password": "Admin123",
	})
	require.NoError(t, err)
	loginRequest := httptest.NewRequest(http.MethodPost, "/auth/login", bytes.NewReader(loginBody))
	loginRequest.Header.Set("Content-Type", "application/json")
	loginResponse := httptest.NewRecorder()
	r.ServeHTTP(loginResponse, loginRequest)
	require.Equal(t, http.StatusOK, loginResponse.Code)

	refreshToken := requireRefreshTokenCookie(t, loginResponse.Result())
	refreshClaims, err := kit.ParseToken(refreshToken)
	require.NoError(t, err)
	var sessionBefore models.Session
	require.NoError(t, env.db.Where("app_id = ? AND user_id = ? AND session_token = ?", models.AdminConsoleAppID, env.admin.UserID, refreshClaims.ID).First(&sessionBefore).Error)

	server := miniredis.RunT(t)
	config.ConfigData.Redis.Enabled = true
	config.ConfigData.Redis.Addr = server.Addr()
	require.NoError(t, kit.InitJWTBlacklist())
	server.RequireAuth("rotation-claim-failure")

	refreshBody, err := json.Marshal(map[string]any{"refresh_token": refreshToken})
	require.NoError(t, err)
	refreshRequest := httptest.NewRequest(http.MethodPost, "/auth/refresh", bytes.NewReader(refreshBody))
	refreshRequest.Header.Set("Content-Type", "application/json")
	refreshResponse := httptest.NewRecorder()
	r.ServeHTTP(refreshResponse, refreshRequest)

	require.Equal(t, http.StatusUnauthorized, refreshResponse.Code)
	var sessionAfter models.Session
	require.NoError(t, env.db.Where("session_id = ?", sessionBefore.SessionID).First(&sessionAfter).Error)
	require.Equal(t, sessionBefore.SessionToken, sessionAfter.SessionToken)

	cookieCleared := false
	for _, cookie := range refreshResponse.Result().Cookies() {
		if cookie.Name == refreshTokenCookieName {
			cookieCleared = true
			require.Empty(t, cookie.Value)
			require.Negative(t, cookie.MaxAge)
		}
	}
	require.True(t, cookieCleared, "failed refresh must clear the refresh token cookie")
}

func TestRefreshTokenRejectsInactiveAgent(t *testing.T) {
	env := setupAuthTestEnv(t)
	passwordHash, err := bcrypt.GenerateFromPassword([]byte("Agent123"), bcrypt.DefaultCost)
	require.NoError(t, err)
	require.NoError(t, env.db.Create(&models.Agent{
		AgentID:      "agent-refresh-inactive",
		UserID:       env.admin.UserID,
		Name:         "Refresh Inactive",
		Username:     "agent_refresh_inactive",
		PasswordHash: string(passwordHash),
		Status:       models.AgentStatusInactive,
	}).Error)

	refreshToken, err := kit.GenerateRefreshToken("agent-refresh-inactive", "agent_refresh_inactive", models.UserRoleAgent)
	require.NoError(t, err)

	r := gin.New()
	r.POST("/auth/refresh", RefreshToken)
	body := map[string]any{"refresh_token": refreshToken}
	jsonBody, _ := json.Marshal(body)
	req := httptest.NewRequest(http.MethodPost, "/auth/refresh", bytes.NewReader(jsonBody))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	require.Equal(t, http.StatusForbidden, w.Code)
	require.Contains(t, w.Body.String(), "账户未激活")
}

func TestRefreshTokenRejectsRevokedAdminSession(t *testing.T) {
	env := setupAuthTestEnv(t)

	r := gin.New()
	r.POST("/auth/login", Login)
	r.POST("/auth/refresh", RefreshToken)

	body := map[string]any{
		"username": "admin",
		"password": "Admin123",
	}
	jsonBody, _ := json.Marshal(body)
	req := httptest.NewRequest(http.MethodPost, "/auth/login", bytes.NewReader(jsonBody))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	require.Equal(t, http.StatusOK, w.Code)

	refreshToken := requireRefreshTokenCookie(t, w.Result())
	refreshClaims, err := kit.ParseToken(refreshToken)
	require.NoError(t, err)
	require.NoError(t, env.db.Model(&models.Session{}).
		Where("app_id = ? AND user_id = ? AND session_token = ?", "admin", env.admin.UserID, refreshClaims.ID).
		Update("status", models.SessionStatusOffline).Error)

	refreshBody := map[string]any{"refresh_token": refreshToken}
	jsonRefreshBody, _ := json.Marshal(refreshBody)
	req = httptest.NewRequest(http.MethodPost, "/auth/refresh", bytes.NewReader(jsonRefreshBody))
	req.Header.Set("Content-Type", "application/json")
	w = httptest.NewRecorder()
	r.ServeHTTP(w, req)

	require.Equal(t, http.StatusUnauthorized, w.Code)
	var session models.Session
	require.NoError(t, env.db.Where("app_id = ? AND user_id = ? AND session_token = ?", "admin", env.admin.UserID, refreshClaims.ID).First(&session).Error)
	require.Equal(t, models.SessionStatusOffline, session.Status)
}

func TestRefreshTokenRejectsMissingAdminSession(t *testing.T) {
	env := setupAuthTestEnv(t)

	r := gin.New()
	r.POST("/auth/login", Login)
	r.POST("/auth/refresh", RefreshToken)

	body := map[string]any{
		"username": "admin",
		"password": "Admin123",
	}
	jsonBody, _ := json.Marshal(body)
	req := httptest.NewRequest(http.MethodPost, "/auth/login", bytes.NewReader(jsonBody))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	require.Equal(t, http.StatusOK, w.Code)

	refreshToken := requireRefreshTokenCookie(t, w.Result())
	refreshClaims, err := kit.ParseToken(refreshToken)
	require.NoError(t, err)
	require.NoError(t, env.db.Where("app_id = ? AND user_id = ? AND session_token = ?", models.AdminConsoleAppID, env.admin.UserID, refreshClaims.ID).Delete(&models.Session{}).Error)

	refreshBody := map[string]any{"refresh_token": refreshToken}
	jsonRefreshBody, _ := json.Marshal(refreshBody)
	req = httptest.NewRequest(http.MethodPost, "/auth/refresh", bytes.NewReader(jsonRefreshBody))
	req.Header.Set("Content-Type", "application/json")
	w = httptest.NewRecorder()
	r.ServeHTTP(w, req)

	require.Equal(t, http.StatusUnauthorized, w.Code)
	var sessionCount int64
	require.NoError(t, env.db.Model(&models.Session{}).
		Where("app_id = ? AND user_id = ?", models.AdminConsoleAppID, env.admin.UserID).
		Count(&sessionCount).Error)
	require.Equal(t, int64(1), sessionCount)
}

func TestLogoutMarksAdminSessionOffline(t *testing.T) {
	env := setupAuthTestEnv(t)

	r := gin.New()
	r.POST("/auth/login", Login)
	r.POST("/auth/logout", Logout)

	body := map[string]any{
		"username": "admin",
		"password": "Admin123",
	}
	jsonBody, _ := json.Marshal(body)
	req := httptest.NewRequest(http.MethodPost, "/auth/login", bytes.NewReader(jsonBody))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	require.Equal(t, http.StatusOK, w.Code)

	var loginResp map[string]any
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &loginResp))
	accessToken, ok := loginResp["access_token"].(string)
	require.True(t, ok)
	require.NotEmpty(t, accessToken)

	refreshToken := requireRefreshTokenCookie(t, w.Result())
	refreshClaims, err := kit.ParseToken(refreshToken)
	require.NoError(t, err)

	logoutBody := map[string]any{"refresh_token": refreshToken}
	jsonLogoutBody, _ := json.Marshal(logoutBody)
	req = httptest.NewRequest(http.MethodPost, "/auth/logout", bytes.NewReader(jsonLogoutBody))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+accessToken)
	w = httptest.NewRecorder()
	r.ServeHTTP(w, req)
	require.Equal(t, http.StatusOK, w.Code)

	var session models.Session
	require.NoError(t, env.db.Where("app_id = ? AND user_id = ? AND session_token = ?", "admin", env.admin.UserID, refreshClaims.ID).First(&session).Error)
	require.Equal(t, models.SessionStatusOffline, session.Status)
}

func TestGetProfileRejectsInactiveAgent(t *testing.T) {
	env := setupAuthTestEnv(t)
	require.NoError(t, env.db.Create(&models.Agent{
		AgentID:      "agent-profile-inactive",
		UserID:       env.admin.UserID,
		Name:         "Profile Inactive",
		Username:     "agent_profile_inactive",
		PasswordHash: "hash",
		Status:       models.AgentStatusInactive,
	}).Error)
	token, err := kit.GenerateToken("agent-profile-inactive", "agent_profile_inactive", models.UserRoleAgent)
	require.NoError(t, err)

	r := gin.New()
	r.GET("/auth/profile", GetProfile)
	req := httptest.NewRequest(http.MethodGet, "/auth/profile", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	require.Equal(t, http.StatusForbidden, w.Code)
	require.Contains(t, w.Body.String(), "您的账户未激活")
}

func TestGetCSRFTokenReturnsTokenPayload(t *testing.T) {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	router.GET("/auth/csrf-token", GetCSRFToken)
	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/auth/csrf-token", nil))

	require.Equal(t, http.StatusOK, recorder.Code)
	require.Contains(t, recorder.Body.String(), "csrf_token")
	require.Len(t, recorder.Header().Values("Set-Cookie"), 1)
}

func TestGetProfileRejectsRevokedAdminSession(t *testing.T) {
	env := setupAuthTestEnv(t)

	r := gin.New()
	r.POST("/auth/login", Login)
	r.GET("/auth/me", GetProfile)

	body := map[string]any{
		"username": "admin",
		"password": "Admin123",
	}
	jsonBody, _ := json.Marshal(body)
	req := httptest.NewRequest(http.MethodPost, "/auth/login", bytes.NewReader(jsonBody))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	require.Equal(t, http.StatusOK, w.Code)

	var loginResp map[string]any
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &loginResp))
	accessToken, ok := loginResp["access_token"].(string)
	require.True(t, ok)

	refreshToken := requireRefreshTokenCookie(t, w.Result())
	refreshClaims, err := kit.ParseToken(refreshToken)
	require.NoError(t, err)
	require.NoError(t, env.db.Model(&models.Session{}).
		Where("app_id = ? AND user_id = ? AND session_token = ?", models.AdminConsoleAppID, env.admin.UserID, refreshClaims.ID).
		Update("status", models.SessionStatusOffline).Error)

	req = httptest.NewRequest(http.MethodGet, "/auth/me", nil)
	req.Header.Set("Authorization", "Bearer "+accessToken)
	w = httptest.NewRecorder()
	r.ServeHTTP(w, req)

	require.Equal(t, http.StatusUnauthorized, w.Code)
	require.Contains(t, w.Body.String(), "会话已失效")
}

func TestUpdateProfileAllowsForcedAdminPasswordChange(t *testing.T) {
	env := setupAuthTestEnv(t)
	require.NoError(t, env.db.Model(&models.User{}).
		Where("user_id = ?", env.admin.UserID).
		Update("force_password_change", true).Error)

	r := gin.New()
	r.POST("/auth/login", Login)
	r.PUT("/auth/me", UpdateProfile)

	loginBody := map[string]any{
		"username": "admin",
		"password": "Admin123",
	}
	jsonLoginBody, _ := json.Marshal(loginBody)
	req := httptest.NewRequest(http.MethodPost, "/auth/login", bytes.NewReader(jsonLoginBody))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	require.Equal(t, http.StatusOK, w.Code)

	var loginResp map[string]any
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &loginResp))
	accessToken, ok := loginResp["access_token"].(string)
	require.True(t, ok)

	updateBody := map[string]any{
		"old_password": "Admin123",
		"new_password": "NewAdmin123",
	}
	jsonUpdateBody, _ := json.Marshal(updateBody)
	req = httptest.NewRequest(http.MethodPut, "/auth/me", bytes.NewReader(jsonUpdateBody))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+accessToken)
	w = httptest.NewRecorder()
	r.ServeHTTP(w, req)

	require.Equal(t, http.StatusOK, w.Code)
	var user models.User
	require.NoError(t, env.db.Where("user_id = ?", env.admin.UserID).First(&user).Error)
	require.False(t, user.ForcePasswordChange)
	require.NoError(t, bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte("NewAdmin123")))
}

// ========== 中间件测试 ==========

func TestInstallGuard(t *testing.T) {
	_ = setupAuthTestEnv(t) // 确保测试环境初始化
	// 保存状态
	oldInstalled := core.IsRuntimeInstalled()
	defer core.SetRuntimeInstalled(oldInstalled)

	// 测试未安装状态
	core.SetRuntimeInstalled(false)
	r := gin.New()
	r.Use(middleware.InstallGuard())
	r.GET("/test", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"message": "ok"})
	})

	req := httptest.NewRequest(http.MethodGet, "/test", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	// 未安装时只有安装向导白名单可访问，普通已注册路由必须被阻断。
	assert.Equal(t, http.StatusServiceUnavailable, w.Code)
	assert.Contains(t, w.Body.String(), "install_required")
}

func TestValidateEmailRejectsSMTPDelimiters(t *testing.T) {
	for _, email := range []string{
		"user@example.com",
		"user+tag@example.com",
	} {
		require.NoError(t, validateEmail(email), email)
	}
	for _, email := range []string{
		"user,other@example.com",
		"user;other@example.com",
		"user<other>@example.com",
		"user@example",
		"Display Name <user@example.com>",
	} {
		require.Error(t, validateEmail(email), email)
	}
}

func TestLoginAndGetProfileReturnRolePermissionsAndAllowReadOnlyRoles(t *testing.T) {
	env := setupAuthTestEnv(t)

	hash, err := bcrypt.GenerateFromPassword([]byte("AuditPass1"), bcrypt.MinCost)
	require.NoError(t, err)
	for _, account := range []models.User{
		{
			UserID:       "auditor-user-1",
			Username:     "auditor1",
			Email:        "auditor1@example.com",
			PasswordHash: string(hash),
			Role:         models.UserRoleAuditor,
			Status:       models.AdminAccountStatusEnabled,
		},
		{
			UserID:       "readonly-user-1",
			Username:     "readonly1",
			Email:        "readonly1@example.com",
			PasswordHash: string(hash),
			Role:         models.UserRoleReadonlyOps,
			Status:       models.AdminAccountStatusEnabled,
		},
	} {
		require.NoError(t, env.db.Create(&account).Error)
	}

	r := gin.New()
	r.POST("/auth/login", Login)
	r.GET("/auth/me", GetProfile)

	loginAndCheck := func(username, password, expectedRole string, mustHave, mustNotHave []string) {
		t.Helper()
		body, _ := json.Marshal(map[string]any{"username": username, "password": password})
		req := httptest.NewRequest(http.MethodPost, "/auth/login", bytes.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		require.Equal(t, http.StatusOK, w.Code, w.Body.String())

		var loginResp struct {
			AccessToken string `json:"access_token"`
			User        struct {
				Role        string   `json:"role"`
				Permissions []string `json:"permissions"`
			} `json:"user"`
		}
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &loginResp))
		require.NotEmpty(t, loginResp.AccessToken)
		require.Equal(t, expectedRole, loginResp.User.Role)
		for _, p := range mustHave {
			require.Contains(t, loginResp.User.Permissions, p)
		}
		for _, p := range mustNotHave {
			require.NotContains(t, loginResp.User.Permissions, p)
		}

		meReq := httptest.NewRequest(http.MethodGet, "/auth/me", nil)
		meReq.Header.Set("Authorization", "Bearer "+loginResp.AccessToken)
		meW := httptest.NewRecorder()
		r.ServeHTTP(meW, meReq)
		require.Equal(t, http.StatusOK, meW.Code, meW.Body.String())

		var meResp struct {
			Role        string   `json:"role"`
			Permissions []string `json:"permissions"`
		}
		require.NoError(t, json.Unmarshal(meW.Body.Bytes(), &meResp))
		require.Equal(t, expectedRole, meResp.Role)
		require.Equal(t, loginResp.User.Permissions, meResp.Permissions)
	}

	loginAndCheck("auditor1", "AuditPass1", models.UserRoleAuditor,
		[]string{models.PermissionDashboardView, models.PermissionAuditView, models.PermissionLedgerRead, models.PermissionRefundView},
		[]string{models.PermissionAppView, models.PermissionSystemView, models.PermissionPaymentView, models.PermissionRefundWrite, models.PermissionLedgerResolve},
	)
	loginAndCheck("readonly1", "AuditPass1", models.UserRoleReadonlyOps,
		[]string{models.PermissionDashboardView, models.PermissionSystemView, models.PermissionSystemDiagnostic, models.PermissionPaymentView},
		[]string{models.PermissionSystemUpdate, models.PermissionPaymentUpdate, models.PermissionRefundWrite},
	)
	loginAndCheck("admin", "Admin123", models.UserRoleAdmin,
		[]string{models.PermissionSystemUpdate, models.PermissionLedgerResolve, models.PermissionPaymentView, models.PermissionRefundView},
		[]string{models.PermissionPaymentUpdate, models.PermissionRefundWrite, models.PermissionSystemDiagnostic},
	)
}

func requireRefreshTokenCookie(t *testing.T, response *http.Response) string {
	t.Helper()
	for _, c := range response.Cookies() {
		if c.Name == refreshTokenCookieName {
			require.NotEmpty(t, c.Value, "refresh_token cookie should be set")
			return c.Value
		}
	}
	require.FailNow(t, "refresh_token cookie should be set")
	return ""
}

func TestLogoutWithExpiredAccessTokenStillRevokesRefreshTokenAndSession(t *testing.T) {
	env := setupAuthTestEnv(t)

	r := gin.New()
	r.POST("/auth/login", Login)
	r.POST("/auth/logout", Logout)

	loginBody, _ := json.Marshal(map[string]any{"username": "admin", "password": "Admin123"})
	req := httptest.NewRequest(http.MethodPost, "/auth/login", bytes.NewReader(loginBody))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	require.Equal(t, http.StatusOK, w.Code)

	refreshToken := requireRefreshTokenCookie(t, w.Result())
	refreshClaims, err := kit.ParseRefreshToken(refreshToken)
	require.NoError(t, err)

	expiredAccess, err := jwt.NewWithClaims(jwt.SigningMethodHS256, kit.Claims{
		UserID:    env.admin.UserID,
		Username:  env.admin.Username,
		Role:      env.admin.Role,
		Version:   config.GetJWTVersion(),
		TokenType: "access",
		SessionID: refreshClaims.ID,
		RegisteredClaims: jwt.RegisteredClaims{
			ID:        "expired-logout-access",
			ExpiresAt: jwt.NewNumericDate(time.Now().Add(-time.Minute)),
			IssuedAt:  jwt.NewNumericDate(time.Now().Add(-2 * time.Hour)),
		},
	}).SignedString(kit.GetSecretKey())
	require.NoError(t, err)

	logoutReq := httptest.NewRequest(http.MethodPost, "/auth/logout", nil)
	logoutReq.Header.Set("Authorization", "Bearer "+expiredAccess)
	logoutReq.AddCookie(&http.Cookie{Name: refreshTokenCookieName, Value: refreshToken})
	logoutW := httptest.NewRecorder()
	r.ServeHTTP(logoutW, logoutReq)
	require.Equal(t, http.StatusOK, logoutW.Code, logoutW.Body.String())

	require.True(t, kit.IsTokenBlacklisted(refreshToken), "refresh token must be blacklisted on logout even with expired access token")
	var session models.Session
	require.NoError(t, env.db.Where("app_id = ? AND session_token = ?", models.AdminConsoleAppID, refreshClaims.ID).First(&session).Error)
	require.Equal(t, models.SessionStatusOffline, session.Status)

	cleared := false
	for _, cookie := range logoutW.Result().Cookies() {
		if cookie.Name == refreshTokenCookieName && cookie.MaxAge < 0 {
			cleared = true
		}
	}
	require.True(t, cleared, "refresh_token cookie must be cleared")
}

func TestAuthCookieUsesSecureFlagBehindTrustedHTTPSProxy(t *testing.T) {
	_ = setupAuthTestEnv(t)

	cfg := config.DefaultConfig()
	cfg.Server.ProxyMode = "nginx"
	cfg.Server.TrustedProxies = []string{"127.0.0.1"}
	config.SetCurrent(cfg)

	trustedRec := httptest.NewRecorder()
	trustedCtx, _ := gin.CreateTestContext(trustedRec)
	trustedCtx.Request = httptest.NewRequest(http.MethodPost, "/auth/login", nil)
	trustedCtx.Request.RemoteAddr = "127.0.0.1:4567"
	trustedCtx.Request.Header.Set("X-Forwarded-Proto", "https")
	setRefreshTokenCookie(trustedCtx, "trusted-refresh")
	require.Contains(t, trustedRec.Header().Get("Set-Cookie"), "Secure")

	untrustedRec := httptest.NewRecorder()
	untrustedCtx, _ := gin.CreateTestContext(untrustedRec)
	untrustedCtx.Request = httptest.NewRequest(http.MethodPost, "/auth/login", nil)
	untrustedCtx.Request.RemoteAddr = "198.51.100.10:4567"
	untrustedCtx.Request.Header.Set("X-Forwarded-Proto", "https")
	setRefreshTokenCookie(untrustedCtx, "untrusted-refresh")
	require.NotContains(t, untrustedRec.Header().Get("Set-Cookie"), "Secure")
}

func TestUpdateProfilePasswordChangeInvalidatesSessionAndCookiesForAdminAndAgent(t *testing.T) {
	env := setupAuthTestEnv(t)

	r := gin.New()
	r.POST("/auth/login", Login)
	r.PUT("/auth/me", UpdateProfile)
	r.POST("/auth/refresh", RefreshToken)

	// Admin password change must blacklist tokens, revoke sessions, clear refresh cookie, and block refresh.
	loginBody, _ := json.Marshal(map[string]any{"username": "admin", "password": "Admin123"})
	req := httptest.NewRequest(http.MethodPost, "/auth/login", bytes.NewReader(loginBody))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	require.Equal(t, http.StatusOK, w.Code)
	var adminLogin map[string]any
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &adminLogin))
	adminAccess := adminLogin["access_token"].(string)
	adminRefresh := requireRefreshTokenCookie(t, w.Result())

	pwBody, _ := json.Marshal(map[string]any{"old_password": "Admin123", "new_password": "NewAdminPass9"})
	pwReq := httptest.NewRequest(http.MethodPut, "/auth/me", bytes.NewReader(pwBody))
	pwReq.Header.Set("Content-Type", "application/json")
	pwReq.Header.Set("Authorization", "Bearer "+adminAccess)
	pwReq.AddCookie(&http.Cookie{Name: refreshTokenCookieName, Value: adminRefresh})
	pwW := httptest.NewRecorder()
	r.ServeHTTP(pwW, pwReq)
	require.Equal(t, http.StatusOK, pwW.Code, pwW.Body.String())

	require.True(t, kit.IsTokenBlacklisted(adminAccess), "bearer access token must be blacklisted after password change")
	require.True(t, kit.IsTokenBlacklisted(adminRefresh), "refresh cookie token must be blacklisted after password change")
	var onlineCount int64
	require.NoError(t, env.db.Model(&models.Session{}).
		Where("app_id = ? AND user_id = ? AND status = ?", models.AdminConsoleAppID, env.admin.UserID, models.SessionStatusOnline).
		Count(&onlineCount).Error)
	require.Zero(t, onlineCount, "active admin sessions must be marked offline after password change")

	refreshReq := httptest.NewRequest(http.MethodPost, "/auth/refresh", nil)
	refreshReq.AddCookie(&http.Cookie{Name: refreshTokenCookieName, Value: adminRefresh})
	refreshW := httptest.NewRecorder()
	r.ServeHTTP(refreshW, refreshReq)
	require.Equal(t, http.StatusUnauthorized, refreshW.Code)

	// Agent password change must also clear cookie and blacklist both tokens.
	agentHash, err := bcrypt.GenerateFromPassword([]byte("AgentPass123"), bcrypt.MinCost)
	require.NoError(t, err)
	require.NoError(t, env.db.Create(&models.Agent{
		AgentID:      "agent-pw-1",
		UserID:       env.admin.UserID,
		Name:         "Agent PW",
		Username:     "agent_pw_user",
		Email:        "agentpw@example.test",
		PasswordHash: string(agentHash),
		Status:       models.AgentStatusActive,
	}).Error)

	agentLoginBody, _ := json.Marshal(map[string]any{"username": "agent_pw_user", "password": "AgentPass123"})
	req = httptest.NewRequest(http.MethodPost, "/auth/login", bytes.NewReader(agentLoginBody))
	req.Header.Set("Content-Type", "application/json")
	w = httptest.NewRecorder()
	r.ServeHTTP(w, req)
	require.Equal(t, http.StatusOK, w.Code)
	var agentLogin map[string]any
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &agentLogin))
	agentAccess := agentLogin["access_token"].(string)
	agentRefresh := requireRefreshTokenCookie(t, w.Result())

	agentPWBody, _ := json.Marshal(map[string]any{"old_password": "AgentPass123", "new_password": "AgentNewPass9"})
	pwReq = httptest.NewRequest(http.MethodPut, "/auth/me", bytes.NewReader(agentPWBody))
	pwReq.Header.Set("Content-Type", "application/json")
	pwReq.Header.Set("Authorization", "Bearer "+agentAccess)
	pwReq.AddCookie(&http.Cookie{Name: refreshTokenCookieName, Value: agentRefresh})
	pwW = httptest.NewRecorder()
	r.ServeHTTP(pwW, pwReq)
	require.Equal(t, http.StatusOK, pwW.Code, pwW.Body.String())

	require.True(t, kit.IsTokenBlacklisted(agentAccess))
	require.True(t, kit.IsTokenBlacklisted(agentRefresh))
	cleared := false
	for _, cookie := range pwW.Result().Cookies() {
		if cookie.Name == refreshTokenCookieName && cookie.MaxAge < 0 {
			cleared = true
		}
	}
	require.True(t, cleared, "agent refresh_token cookie must be cleared after password change")
}

func TestUpdateProfileChecksStatusBeforeEmailAndRejectsCrossTableUsernameCollision(t *testing.T) {
	env := setupAuthTestEnv(t)

	// Create an active agent and a disabled agent.
	require.NoError(t, env.db.Create(&models.Agent{
		AgentID:      "agent-active-u",
		UserID:       env.admin.UserID,
		Name:         "Active Agent",
		Username:     "agent_unique",
		Email:        "taken_agent@example.test",
		PasswordHash: "hash",
		Status:       models.AgentStatusActive,
	}).Error)
	require.NoError(t, env.db.Create(&models.Agent{
		AgentID:      "agent-disabled-u",
		UserID:       env.admin.UserID,
		Name:         "Disabled Agent",
		Username:     "agent_disabled",
		Email:        "disabled@example.test",
		PasswordHash: "hash",
		Status:       models.AgentStatusInactive,
	}).Error)

	r := gin.New()
	r.PUT("/auth/me", UpdateProfile)

	// Disabled agent probing another agent's email must get 403 (inactive), NOT 400 (email taken).
	disabledToken, err := kit.GenerateToken("agent-disabled-u", "agent_disabled", models.UserRoleAgent)
	require.NoError(t, err)
	probeBody, _ := json.Marshal(map[string]any{"email": "taken_agent@example.test"})
	req := httptest.NewRequest(http.MethodPut, "/auth/me", bytes.NewReader(probeBody))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+disabledToken)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	require.Equal(t, http.StatusForbidden, w.Code, "inactive agent must be rejected before email uniqueness check")

	// Agent attempting to rename to existing admin username ("admin") must get 409 Conflict (cross-table check).
	activeAgentToken, err := kit.GenerateToken("agent-active-u", "agent_unique", models.UserRoleAgent)
	require.NoError(t, err)
	clashBody, _ := json.Marshal(map[string]any{"username": "admin"})
	req = httptest.NewRequest(http.MethodPut, "/auth/me", bytes.NewReader(clashBody))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+activeAgentToken)
	w = httptest.NewRecorder()
	r.ServeHTTP(w, req)
	require.Equal(t, http.StatusConflict, w.Code)

	// Admin attempting to rename to existing agent username ("agent_unique") must also get 409 Conflict.
	adminClashBody, _ := json.Marshal(map[string]any{"username": "agent_unique"})
	req = httptest.NewRequest(http.MethodPut, "/auth/me", bytes.NewReader(adminClashBody))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+env.adminToken)
	w = httptest.NewRecorder()
	r.ServeHTTP(w, req)
	require.Equal(t, http.StatusConflict, w.Code)
}
