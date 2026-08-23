/******************************************************************************
 *  File: internal/middleware/admin_auth_test.go
 *  Description: Unit tests for admin_auth module
 *  
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-07-08
 *  
 *  Dependencies: none
 *  
 *  Notes:
 *    - (see code for details)
 *  
 *  (c) 2026 Devin Bell. All rights reserved.
 ******************************************************************************/

package middleware

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"hexlm/config"
	"hexlm/database/core"
	"hexlm/database/models"
	"hexlm/internal/kit"

	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func setupAdminAuthMiddlewareTest(t *testing.T) *gorm.DB {
	t.Helper()

	gin.SetMode(gin.TestMode)

	oldDB := core.DB
	oldCache := core.Cache
	oldConfig := config.ConfigData
	oldSecret := kit.SecretKey

	config.ConfigData = config.DefaultConfig()
	config.ConfigData.JWT.Secret = "test-admin-auth-secret-32-bytes-long"
	config.ConfigData.JWT.Version = 1
	config.ConfigData.JWT.AccessTokenExpire = 3600
	config.ConfigData.JWT.RefreshTokenExpire = 86400
	kit.SecretKey = []byte(config.ConfigData.JWT.Secret)
	core.Cache = nil

	require.NoError(t, kit.InitLogger("", "error", false))

	db, err := gorm.Open(sqlite.Open("file:"+strings.NewReplacer("/", "_", " ", "_").Replace(t.Name())+"?mode=memory&cache=shared"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&models.User{}, &models.Session{}))
	core.DB = db

	t.Cleanup(func() {
		if sqlDB, err := db.DB(); err == nil {
			_ = sqlDB.Close()
		}
		core.DB = oldDB
		core.Cache = oldCache
		config.ConfigData = oldConfig
		kit.SecretKey = oldSecret
	})

	return db
}

func adminAuthTestRouter() *gin.Engine {
	router := gin.New()
	router.GET("/admin", AdminAuthMiddleware(), func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"user_id": c.GetString("user_id")})
	})
	return router
}

func TestAdminAuthMiddlewareRejectsRevokedAdminSession(t *testing.T) {
	db := setupAdminAuthMiddlewareTest(t)
	require.NoError(t, db.Create(&models.User{
		UserID:       "admin-revoked",
		Username:     "revoked_admin",
		PasswordHash: "hash",
		Role:         models.UserRoleAdmin,
		Status:       models.AdminAccountStatusEnabled,
	}).Error)

	accessToken, refreshToken, err := kit.GenerateTokenPair("admin-revoked", "revoked_admin", models.UserRoleAdmin)
	require.NoError(t, err)
	refreshClaims, err := kit.ParseToken(refreshToken)
	require.NoError(t, err)
	require.NotEmpty(t, refreshClaims.ID)
	require.NoError(t, db.Create(&models.Session{
		SessionID:       "session-admin-revoked",
		AppID:           models.AdminConsoleAppID,
		UserID:          "admin-revoked",
		SessionToken:    refreshClaims.ID,
		Status:          models.SessionStatusOffline,
		LastHeartbeatAt: time.Now(),
	}).Error)

	req := httptest.NewRequest(http.MethodGet, "/admin", nil)
	req.Header.Set("Authorization", "Bearer "+accessToken)
	rec := httptest.NewRecorder()

	adminAuthTestRouter().ServeHTTP(rec, req)

	require.Equal(t, http.StatusUnauthorized, rec.Code)
	require.Contains(t, rec.Body.String(), "会话已失效")
}

func TestAdminAuthMiddlewareRejectsAdminTokenWithoutSessionID(t *testing.T) {
	db := setupAdminAuthMiddlewareTest(t)
	require.NoError(t, db.Create(&models.User{
		UserID:       "admin-no-session-id",
		Username:     "no_session_id_admin",
		PasswordHash: "hash",
		Role:         models.UserRoleAdmin,
		Status:       models.AdminAccountStatusEnabled,
	}).Error)

	accessToken, err := kit.GenerateToken("admin-no-session-id", "no_session_id_admin", models.UserRoleAdmin)
	require.NoError(t, err)

	req := httptest.NewRequest(http.MethodGet, "/admin", nil)
	req.Header.Set("Authorization", "Bearer "+accessToken)
	rec := httptest.NewRecorder()

	adminAuthTestRouter().ServeHTTP(rec, req)

	require.Equal(t, http.StatusUnauthorized, rec.Code)
	require.Contains(t, rec.Body.String(), "会话已失效")
}

func TestAdminAuthMiddlewareRejectsDisabledAdminAccount(t *testing.T) {
	db := setupAdminAuthMiddlewareTest(t)
	require.NoError(t, db.Create(&models.User{
		UserID:       "admin-disabled",
		Username:     "disabled_admin",
		PasswordHash: "hash",
		Role:         models.UserRoleAdmin,
		Status:       models.AdminAccountStatusDisabled,
	}).Error)

	accessToken, refreshToken, err := kit.GenerateTokenPair("admin-disabled", "disabled_admin", models.UserRoleAdmin)
	require.NoError(t, err)
	refreshClaims, err := kit.ParseToken(refreshToken)
	require.NoError(t, err)
	require.NoError(t, db.Create(&models.Session{
		SessionID:       "session-admin-disabled",
		AppID:           models.AdminConsoleAppID,
		UserID:          "admin-disabled",
		SessionToken:    refreshClaims.ID,
		Status:          models.SessionStatusOnline,
		LastHeartbeatAt: time.Now(),
	}).Error)

	req := httptest.NewRequest(http.MethodGet, "/admin", nil)
	req.Header.Set("Authorization", "Bearer "+accessToken)
	rec := httptest.NewRecorder()

	adminAuthTestRouter().ServeHTTP(rec, req)

	require.Equal(t, http.StatusForbidden, rec.Code)
	require.Contains(t, rec.Body.String(), "账户已停用")
}

func TestAdminAuthMiddlewareRejectsForcedPasswordChange(t *testing.T) {
	db := setupAdminAuthMiddlewareTest(t)
	require.NoError(t, db.Create(&models.User{
		UserID:              "admin-force-password",
		Username:            "force_password_admin",
		PasswordHash:        "hash",
		Role:                models.UserRoleAdmin,
		Status:              models.AdminAccountStatusEnabled,
		ForcePasswordChange: true,
	}).Error)

	accessToken, refreshToken, err := kit.GenerateTokenPair("admin-force-password", "force_password_admin", models.UserRoleAdmin)
	require.NoError(t, err)
	refreshClaims, err := kit.ParseToken(refreshToken)
	require.NoError(t, err)
	require.NoError(t, db.Create(&models.Session{
		SessionID:       "session-admin-force-password",
		AppID:           models.AdminConsoleAppID,
		UserID:          "admin-force-password",
		SessionToken:    refreshClaims.ID,
		Status:          models.SessionStatusOnline,
		LastHeartbeatAt: time.Now(),
	}).Error)

	req := httptest.NewRequest(http.MethodGet, "/admin", nil)
	req.Header.Set("Authorization", "Bearer "+accessToken)
	rec := httptest.NewRecorder()

	adminAuthTestRouter().ServeHTTP(rec, req)

	require.Equal(t, http.StatusForbidden, rec.Code)
	require.Contains(t, rec.Body.String(), "请先修改密码")
}
