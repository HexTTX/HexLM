/******************************************************************************
 *  File: internal/middleware/session_auth_token_test.go
 *  Description: Unit tests for session_auth_token module
 *  
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-06-30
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
	"strconv"
	"testing"
	"time"

	"hexlm/database/core"
	"hexlm/database/models"
	"hexlm/internal/kit"

	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

// SessionToken 只能通过 X-Session-Token 头传递，不接受 URL query。
// query 参数会泄漏到访问日志、Referer、浏览器历史与代理日志中。
func TestSessionAuthRejectsTokenFromQuery(t *testing.T) {
	gin.SetMode(gin.TestMode)

	router := gin.New()
	router.Use(SessionAuth())
	router.GET("/protected", func(c *gin.Context) { c.String(http.StatusOK, "ok") })

	req := httptest.NewRequest(http.MethodGet, "/protected?token=session_secret_from_url", nil)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	require.Equal(t, http.StatusUnauthorized, rec.Code, "query token 不应被接受")
	require.Contains(t, rec.Body.String(), "未登录", "应走到空 token 路径，而非会话校验路径")
}

func TestSessionAuthRejectsTokenFromDifferentClientApp(t *testing.T) {
	gin.SetMode(gin.TestMode)
	require.NoError(t, kit.InitLogger("", "error", false))

	oldDB := core.DB
	oldCache := core.Cache
	core.Cache = nil
	t.Cleanup(func() {
		if core.DB != nil {
			if sqlDB, err := core.DB.DB(); err == nil {
				_ = sqlDB.Close()
			}
		}
		core.DB = oldDB
		core.Cache = oldCache
	})

	db, err := gorm.Open(sqlite.Open("file:"+t.Name()+"?mode=memory&cache=shared"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&models.App{}, &models.LicenseUser{}, &models.Session{}))
	core.DB = db

	require.NoError(t, db.Create(&models.App{AppID: "app-client-auth", UserID: "owner-a", Name: "Client Auth App", Status: "active", EncryptionMode: "plain", SignKey: plainTestSignKey}).Error)
	require.NoError(t, db.Create(&models.App{AppID: "app-session-token", UserID: "owner-b", Name: "Session App", Status: "active", EncryptionMode: "plain"}).Error)
	require.NoError(t, db.Create(&models.LicenseUser{UserID: "user-session-token", AppID: "app-session-token", Username: "session_user", Status: models.UserStatusActive, BalanceTime: 60}).Error)
	require.NoError(t, db.Create(&models.Session{
		SessionID:       "session-cross-app",
		AppID:           "app-session-token",
		UserID:          "user-session-token",
		SessionToken:    "token-cross-app",
		Status:          models.SessionStatusOnline,
		LastHeartbeatAt: time.Now(),
		CreatedAt:       time.Now(),
	}).Error)

	router := gin.New()
	router.POST("/client/protected", ClientAuth(), SessionAuth(), func(c *gin.Context) {
		c.String(http.StatusOK, "ok")
	})

	req := httptest.NewRequest(http.MethodPost, "/client/protected", nil)
	req.Header.Set("X-App-ID", "app-client-auth")
	req.Header.Set("X-Timestamp", strconv.FormatInt(time.Now().Unix(), 10))
	req.Header.Set("X-Nonce", "nonce-cross-app")
	req.Header.Set("X-Sign", computeTestRequestSign("/client/protected", "", req.Header.Get("X-Timestamp"), req.Header.Get("X-Nonce"), plainTestSignKey))
	req.Header.Set("X-Session-Token", "token-cross-app")
	rec := httptest.NewRecorder()

	router.ServeHTTP(rec, req)

	require.Equal(t, http.StatusUnauthorized, rec.Code)
	require.Contains(t, rec.Body.String(), "会话应用不匹配")
}
