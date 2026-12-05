/******************************************************************************
 *  File: api/captcha_test.go
 *  Description: Unit tests for captcha module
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

package api

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"hexlm/config"
	"hexlm/database/core"
	"hexlm/database/models"

	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func TestBuildLoginCaptchaDriverMatchesLoginCardSize(t *testing.T) {
	oldDB := core.DB
	t.Cleanup(func() {
		core.DB = oldDB
	})

	db, err := gorm.Open(sqlite.Open("file:"+t.Name()+"?mode=memory&cache=shared"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&models.SystemConfig{}))
	core.DB = db

	driver, err := buildLoginCaptchaDriver()

	require.NoError(t, err)
	require.Equal(t, 160, driver.Width)
	require.Equal(t, 48, driver.Height)
	require.Equal(t, 4, driver.Length)
	require.Zero(t, driver.NoiseCount)
}

func TestLoginCaptchaCookieSetsSecureBehindTrustedHTTPSProxy(t *testing.T) {
	oldConfig := config.Current()
	t.Cleanup(func() { config.SetCurrent(oldConfig) })

	cfg := config.DefaultConfig()
	cfg.Server.ProxyMode = "nginx"
	cfg.Server.TrustedProxies = []string{"127.0.0.1"}
	config.SetCurrent(cfg)

	trustedRec := httptest.NewRecorder()
	trustedCtx, _ := gin.CreateTestContext(trustedRec)
	trustedCtx.Request = httptest.NewRequest(http.MethodGet, "/auth/captcha", nil)
	trustedCtx.Request.RemoteAddr = "127.0.0.1:4567"
	trustedCtx.Request.Header.Set("X-Forwarded-Proto", "https")
	setLoginCaptchaCookie(trustedCtx, "captcha-trusted")
	require.Contains(t, trustedRec.Header().Get("Set-Cookie"), "Secure")

	untrustedRec := httptest.NewRecorder()
	untrustedCtx, _ := gin.CreateTestContext(untrustedRec)
	untrustedCtx.Request = httptest.NewRequest(http.MethodGet, "/auth/captcha", nil)
	untrustedCtx.Request.RemoteAddr = "198.51.100.10:4567"
	untrustedCtx.Request.Header.Set("X-Forwarded-Proto", "https")
	setLoginCaptchaCookie(untrustedCtx, "captcha-untrusted")
	require.NotContains(t, untrustedRec.Header().Get("Set-Cookie"), "Secure")
}
