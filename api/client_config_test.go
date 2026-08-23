/******************************************************************************
 *  File: api/client_config_test.go
 *  Description: Unit tests for client_config module
 *  
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-07-15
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
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"sync"
	"testing"
	"time"

	"hexlm/database/core"
	"hexlm/database/models"
	"hexlm/internal/kit"

	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
	"gorm.io/gorm"
)

func setupClientConfigTestEnv(t *testing.T) models.App {
	t.Helper()

	oldDB := core.DB
	oldCache := core.Cache
	oldGlobalCache := kit.GlobalCache
	oldRateLimiter := kit.CurrentRateLimiter()
	oldLogger := kit.Logger
	t.Cleanup(func() {
		if sqlDB, err := core.DB.DB(); err == nil {
			_ = sqlDB.Close()
		}
		core.DB = oldDB
		core.Cache = oldCache
		kit.GlobalCache = oldGlobalCache
		kit.SetGlobalRateLimiter(oldRateLimiter)
		kit.Logger = oldLogger
	})

	gin.SetMode(gin.TestMode)
	kit.Logger = zap.NewNop()
	kit.SetGlobalRateLimiter(kit.NewDisabledRateLimiter())
	kit.GlobalCache = kit.NewCacheManager(kit.NewMemoryCache(), nil)
	core.Cache = nil

	db, err := gorm.Open(sqlite.Open("file:"+t.Name()+"?mode=memory&cache=shared"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&models.App{}, &models.AppVersion{}, &models.Announcement{}, &models.ClientConfigNonce{}))
	core.DB = db

	app := models.App{
		AppID:             "app-client-config",
		UserID:            "owner-client-config",
		Name:              "Client Config Test App",
		Status:            "active",
		EncryptionMode:    "lightweight",
		HeartbeatInterval: 60,
		LoginMode:         "account",
		BillingMode:       "time",
	}
	require.NoError(t, db.Session(&gorm.Session{SkipHooks: true}).Create(&app).Error)
	require.NoError(t, db.Create(&models.AppVersion{
		ID:          "version-client-config",
		AppID:       app.AppID,
		Version:     "v1.0.0",
		VersionCode: 100,
		VersionKey:  "client-config-signing-key",
		Status:      models.AppVersionStatusActive,
		UserID:      app.UserID,
	}).Error)

	return app
}

func newClientConfigRequest(app models.App, nonce string) *http.Request {
	req := httptest.NewRequest(http.MethodGet, "/public/client/config", nil)
	req.RemoteAddr = "192.0.2.10:1234"
	req.Header.Set("X-App-ID", app.AppID)
	req.Header.Set("X-Timestamp", strconv.FormatInt(time.Now().Unix(), 10))
	req.Header.Set("X-Nonce", nonce)
	req.Header.Set("X-Device-ID", "device-client-config")
	req.Header.Set("X-Version-ID", "v1.0.0")
	return req
}

func invokeClientConfig(t *testing.T, app models.App, nonce string) *httptest.ResponseRecorder {
	t.Helper()
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = newClientConfigRequest(app, nonce)
	ClientGetConfig(c)
	return w
}

func clientConfigResponseCode(t *testing.T, w *httptest.ResponseRecorder) kit.ErrorCode {
	t.Helper()
	var body struct {
		Code kit.ErrorCode `json:"code"`
	}
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &body))
	return body.Code
}

func TestClientGetConfigRejectsReusedNonce(t *testing.T) {
	app := setupClientConfigTestEnv(t)

	first := invokeClientConfig(t, app, "nonce-reused")
	require.Equal(t, kit.CodeSuccess, clientConfigResponseCode(t, first))

	second := invokeClientConfig(t, app, "nonce-reused")
	require.Equal(t, kit.CodeNonceUsed, clientConfigResponseCode(t, second))
}

func TestClientGetConfigFailsClosedWhenNonceStoreWriteFails(t *testing.T) {
	app := setupClientConfigTestEnv(t)
	require.NoError(t, core.DB.Migrator().DropTable(&models.ClientConfigNonce{}))

	response := invokeClientConfig(t, app, "nonce-store-error")
	require.Equal(t, kit.CodeSystemError, clientConfigResponseCode(t, response))
	var body map[string]json.RawMessage
	require.NoError(t, json.Unmarshal(response.Body.Bytes(), &body))
	require.NotContains(t, body, "data")
}

func TestClientGetConfigUsesDatabaseNonceStoreWhenCacheIsUninitialized(t *testing.T) {
	app := setupClientConfigTestEnv(t)
	kit.GlobalCache = nil

	response := invokeClientConfig(t, app, "nonce-cache-uninitialized")
	require.Equal(t, kit.CodeSuccess, clientConfigResponseCode(t, response))
}

func TestClientGetConfigDoesNotConsumeNonceForUnknownApp(t *testing.T) {
	app := setupClientConfigTestEnv(t)
	app.AppID = "app-client-config-missing"

	response := invokeClientConfig(t, app, "nonce-unknown-app")
	require.NotEqual(t, kit.CodeSuccess, clientConfigResponseCode(t, response))
	require.EqualValues(t, 0, clientConfigNonceCount(t))
}

func TestClientGetConfigDoesNotConsumeNonceForUnknownVersion(t *testing.T) {
	app := setupClientConfigTestEnv(t)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = newClientConfigRequest(app, "nonce-unknown-version")
	c.Request.Header.Set("X-Version-ID", "missing-version")

	ClientGetConfig(c)
	require.Equal(t, kit.CodeVersionNotExist, clientConfigResponseCode(t, w))
	require.EqualValues(t, 0, clientConfigNonceCount(t))
}

func TestClientGetConfigConcurrentDuplicateNonceAllowsOnlyOneSuccess(t *testing.T) {
	app := setupClientConfigTestEnv(t)
	const requests = 32
	router := gin.New()
	router.GET("/public/client/config", ClientGetConfig)

	responses := make(chan *httptest.ResponseRecorder, requests)
	start := make(chan struct{})
	var waitGroup sync.WaitGroup
	for range requests {
		waitGroup.Add(1)
		go func() {
			defer waitGroup.Done()
			<-start
			response := httptest.NewRecorder()
			router.ServeHTTP(response, newClientConfigRequest(app, "nonce-concurrent"))
			responses <- response
		}()
	}
	close(start)
	waitGroup.Wait()
	close(responses)

	successes := 0
	rejected := 0
	for response := range responses {
		code := clientConfigResponseCode(t, response)
		if code == kit.CodeSuccess {
			successes++
			continue
		}
		require.Equal(t, kit.CodeNonceUsed, code)
		rejected++
	}
	require.Equal(t, 1, successes)
	require.Equal(t, requests-1, rejected)
}

func clientConfigNonceCount(t *testing.T) int64 {
	t.Helper()
	var count int64
	require.NoError(t, core.DB.Model(&models.ClientConfigNonce{}).Count(&count).Error)
	return count
}
