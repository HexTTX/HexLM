/******************************************************************************
 *  File: api/client_query_test.go
 *  Description: Unit tests for client_query module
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
	"net/http"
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

func setupClientQueryTestEnv(t *testing.T) (*gorm.DB, models.App, models.LicenseUser, models.Card) {
	t.Helper()

	oldDB := core.DB
	oldGlobalCache := kit.GlobalCache
	oldRateLimiter := kit.CurrentRateLimiter()

	t.Cleanup(func() {
		if core.DB != nil {
			if sqlDB, err := core.DB.DB(); err == nil {
				_ = sqlDB.Close()
			}
		}
		core.DB = oldDB
		kit.GlobalCache = oldGlobalCache
		kit.SetGlobalRateLimiter(oldRateLimiter)
	})

	gin.SetMode(gin.TestMode)
	kit.GlobalCache = nil
	kit.SetGlobalRateLimiter(kit.NewDisabledRateLimiter())

	db, err := gorm.Open(sqlite.Open("file:"+t.Name()+"?mode=memory&cache=shared"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&models.App{}, &models.LicenseUser{}, &models.Card{}, &models.AuthQueryLog{}, &models.DeviceBlacklist{}))
	require.NoError(t, db.Exec("ALTER TABLE license_users ADD COLUMN last_query_at datetime").Error)
	require.NoError(t, db.Exec("ALTER TABLE cards ADD COLUMN last_query_at datetime").Error)
	core.DB = db

	app := models.App{
		AppID:      "app-client-query",
		UserID:     "owner-query",
		Name:       "Client Query App",
		Status:     "active",
		BindDevice: true,
		LoginMode:  "account,card",
	}
	require.NoError(t, db.Session(&gorm.Session{SkipHooks: true}).Create(&app).Error)

	user := models.LicenseUser{
		UserID:        "user-client-query",
		AppID:         app.AppID,
		Username:      "query_user",
		Status:        models.UserStatusActive,
		DeviceID:      "device-bound",
		BalanceTime:   120,
		BalancePoints: 30,
	}
	require.NoError(t, db.Create(&user).Error)

	card := models.Card{
		CardID:      "card-client-query",
		AppID:       app.AppID,
		Code:        "QUERY-CARD-1234",
		Type:        "month",
		UsageType:   models.CardUsageRecharge,
		Status:      models.CardStatusUnused,
		TimeValue:   60,
		PointsValue: 7,
		IsPermanent: true,
	}
	require.NoError(t, db.Create(&card).Error)

	return db, app, user, card
}

func TestClientAccountCheckReportsDeviceMismatchAction(t *testing.T) {
	_, app, user, _ := setupClientQueryTestEnv(t)

	resp := invokeJSONHandler(t, ClientAccountCheck, http.MethodPost, "/client/account/check", map[string]any{
		"username":  user.Username,
		"device_id": "device-other",
	}, func(c *gin.Context, _ *http.Request) {
		c.Set("app", &app)
	})

	require.Equal(t, http.StatusOK, resp.Code)
	body := decodeJSONBody(t, resp)
	require.Equal(t, float64(100), body["code"])
	data := body["data"].(map[string]any)
	require.Equal(t, true, data["exists"])
	require.Equal(t, false, data["can_login"])
	require.Equal(t, "device_mismatch", data["reason"])
	require.Equal(t, "device_switch", data["next_action"])
	device := data["device"].(map[string]any)
	require.Equal(t, true, device["needs_switch"])
	// 公开 check 不应泄漏余额与等级字段
	require.NotContains(t, data, "balance_time")
	require.NotContains(t, data, "balance_points")
	require.NotContains(t, data, "vip_level")
	require.NotContains(t, data, "user_id")
}

func TestClientQueryAccountReturnsAccountAndWritesSuccessLog(t *testing.T) {
	db, app, user, _ := setupClientQueryTestEnv(t)

	resp := invokeJSONHandler(t, ClientQueryAccount, http.MethodPost, "/client/query/account", map[string]any{
		"username":       user.Username,
		"device_id":      "device-query",
		"device_info":    "Windows",
		"client_version": "1.0.0",
	}, func(c *gin.Context, req *http.Request) {
		req.RemoteAddr = "127.0.0.41:12345"
		req.Header.Set("User-Agent", "query-account-test")
		c.Set("app", &app)
	})

	require.Equal(t, http.StatusOK, resp.Code)
	body := decodeJSONBody(t, resp)
	require.Equal(t, "查询成功", body["message"])
	data := body["data"].(map[string]any)
	require.Equal(t, user.Username, data["username"])
	require.Equal(t, user.IsPermanent, data["is_permanent"])
	require.Equal(t, user.IsUnlimitedPoints, data["is_unlimited_points"])
	// 公开查询不应泄漏余额与等级字段，需登录后获取
	require.NotContains(t, data, "balance_time")
	require.NotContains(t, data, "balance_points")
	require.NotContains(t, data, "vip_level")
	require.NotContains(t, data, "user_id")
	require.NotContains(t, data, "created_at")

	var log models.AuthQueryLog
	require.NoError(t, db.Where("query_type = ? AND target = ?", "account", user.Username).First(&log).Error)
	require.Equal(t, "success", log.Status)
	require.Equal(t, "device-query", log.DeviceID)
	require.Equal(t, "query-account-test", log.UserAgent)
}

func TestClientCardCheckReportsRechargeAction(t *testing.T) {
	_, app, _, card := setupClientQueryTestEnv(t)

	resp := invokeJSONHandler(t, ClientCardCheck, http.MethodPost, "/client/card/check", map[string]any{
		"card_code": card.Code,
	}, func(c *gin.Context, _ *http.Request) {
		c.Set("app", &app)
	})

	require.Equal(t, http.StatusOK, resp.Code)
	body := decodeJSONBody(t, resp)
	require.Equal(t, float64(100), body["code"])
	data := body["data"].(map[string]any)
	require.Equal(t, true, data["exists"])
	require.Equal(t, true, data["usable"])
	require.Equal(t, true, data["can_recharge"])
	require.Equal(t, false, data["can_login"])
	require.Equal(t, card.IsPermanent, data["is_permanent"])
	require.Equal(t, card.IsUnlimitedPoints, data["is_unlimited_points"])
	require.Equal(t, "recharge", data["next_action"])
	// 公开 check 不应泄漏卡密面值
	require.NotContains(t, data, "balance_time")
	require.NotContains(t, data, "balance_points")
	require.NotContains(t, data, "card_id")
	require.NotContains(t, data, "user_id")
	require.NotContains(t, data, "expires_at")
	require.NotContains(t, data, "unbind_quota")
}

func TestClientQueryCardMasksCodeAndWritesSuccessLog(t *testing.T) {
	db, app, _, card := setupClientQueryTestEnv(t)

	resp := invokeJSONHandler(t, ClientQueryCard, http.MethodPost, "/client/query/card", map[string]any{
		"card_code":      card.Code,
		"device_id":      "device-card-query",
		"device_info":    "Windows",
		"client_version": "1.0.0",
	}, func(c *gin.Context, req *http.Request) {
		req.RemoteAddr = "127.0.0.42:12345"
		req.Header.Set("User-Agent", "query-card-test")
		c.Set("app", &app)
	})

	require.Equal(t, http.StatusOK, resp.Code)
	body := decodeJSONBody(t, resp)
	require.Equal(t, "查询成功", body["message"])
	data := body["data"].(map[string]any)
	require.Equal(t, "QUER****1234", data["code"])
	require.Equal(t, card.IsPermanent, data["is_permanent"])
	require.Equal(t, card.IsUnlimitedPoints, data["is_unlimited_points"])
	// 公开查询不应泄漏卡密面值，需登录后获取
	require.NotContains(t, data, "balance_time")
	require.NotContains(t, data, "balance_points")
	require.NotContains(t, data, "card_id")
	require.NotContains(t, data, "user_id")
	require.NotContains(t, data, "created_at")
	require.NotContains(t, data, "expires_at")

	var log models.AuthQueryLog
	require.NoError(t, db.Where("app_id = ? AND query_type = ?", app.AppID, "card").First(&log).Error)
	require.Equal(t, kit.MaskCardCredential(card.Code), log.Target)
	require.NotContains(t, log.Target, card.Code)
	require.Equal(t, "success", log.Status)
	require.Equal(t, "device-card-query", log.DeviceID)
	require.Equal(t, "query-card-test", log.UserAgent)
}

func TestClientQueryAccountRefreshesMutableState(t *testing.T) {
	db, app, user, _ := setupClientQueryTestEnv(t)
	kit.GlobalCache = kit.NewCacheManager(kit.NewMemoryCache(), nil)

	resp := invokeJSONHandler(t, ClientQueryAccount, http.MethodPost, "/client/query/account", map[string]any{
		"username": user.Username,
	}, func(c *gin.Context, _ *http.Request) { c.Set("app", &app) })
	require.Equal(t, http.StatusOK, resp.Code)
	require.Equal(t, float64(100), decodeJSONBody(t, resp)["code"])

	// A cached account must not hide a status change made after the first query.
	require.NoError(t, db.Model(&models.LicenseUser{}).Where("user_id = ?", user.UserID).
		Update("status", models.UserStatusBanned).Error)
	resp = invokeJSONHandler(t, ClientQueryAccount, http.MethodPost, "/client/query/account", map[string]any{
		"username": user.Username,
	}, func(c *gin.Context, _ *http.Request) { c.Set("app", &app) })
	require.Equal(t, http.StatusOK, resp.Code)
	require.Equal(t, float64(kit.CodeAccountDisabled), decodeJSONBody(t, resp)["code"])
}

func TestClientQueryCardRefreshesMutableState(t *testing.T) {
	db, app, _, card := setupClientQueryTestEnv(t)
	kit.GlobalCache = kit.NewCacheManager(kit.NewMemoryCache(), nil)

	resp := invokeJSONHandler(t, ClientQueryCard, http.MethodPost, "/client/query/card", map[string]any{
		"card_code": card.Code,
	}, func(c *gin.Context, _ *http.Request) { c.Set("app", &app) })
	require.Equal(t, http.StatusOK, resp.Code)
	require.Equal(t, float64(100), decodeJSONBody(t, resp)["code"])

	// Expiration must be evaluated from the current record, not a cached card.
	expiredAt := time.Now().Add(-time.Minute)
	require.NoError(t, db.Model(&models.Card{}).Where("card_id = ?", card.CardID).
		Update("expires_at", expiredAt).Error)
	resp = invokeJSONHandler(t, ClientQueryCard, http.MethodPost, "/client/query/card", map[string]any{
		"card_code": card.Code,
	}, func(c *gin.Context, _ *http.Request) { c.Set("app", &app) })
	require.Equal(t, http.StatusOK, resp.Code)
	require.Equal(t, float64(kit.CodeCardExpired), decodeJSONBody(t, resp)["code"])
}

func TestClientQueryRateLimitAuditDoesNotUseIPAsClientVersion(t *testing.T) {
	db, app, user, card := setupClientQueryTestEnv(t)
	oldLimiter := kit.CurrentRateLimiter()
	t.Cleanup(func() { kit.SetGlobalRateLimiter(oldLimiter) })
	kit.SetGlobalRateLimiter(kit.NewRateLimitManager(kit.RateLimitConfig{
		Enabled:   true,
		Algorithm: "token_bucket",
		Capacity:  1,
		Rate:      0.001,
	}))

	request := func(handler gin.HandlerFunc, path string, body any, ip string) {
		for i := 0; i < 20; i++ {
			resp := invokeJSONHandler(t, handler, http.MethodPost, path, body, func(c *gin.Context, req *http.Request) {
				req.RemoteAddr = ip + ":12345"
				req.Header.Set("User-Agent", "query-rate-limit-test")
				c.Set("app", &app)
			})
			require.NotEqual(t, http.StatusTooManyRequests, resp.Code)
		}
		resp := invokeJSONHandler(t, handler, http.MethodPost, path, body, func(c *gin.Context, req *http.Request) {
			req.RemoteAddr = ip + ":12345"
			req.Header.Set("User-Agent", "query-rate-limit-test")
			c.Set("app", &app)
		})
		require.Equal(t, http.StatusOK, resp.Code)
		require.Equal(t, float64(kit.CodeRateLimited), decodeJSONBody(t, resp)["code"])
	}

	// Exhaust the shared custom limiter once, then verify each endpoint's audit row.
	request(ClientQueryAccount, "/client/query/account", map[string]any{"username": user.Username}, "127.0.0.91")
	var accountLog models.AuthQueryLog
	require.NoError(t, db.Where("app_id = ? AND query_type = ? AND status = ? AND error_msg = ?", app.AppID, "account", "failed", "请求过于频繁，请稍后再试").First(&accountLog).Error)
	require.Equal(t, "127.0.0.91", accountLog.IP)
	require.Empty(t, accountLog.ClientVersion)

	request(ClientQueryCard, "/client/query/card", map[string]any{"card_code": card.Code}, "127.0.0.92")
	var cardLog models.AuthQueryLog
	require.NoError(t, db.Where("app_id = ? AND query_type = ? AND status = ? AND error_msg = ?", app.AppID, "card", "failed", "请求过于频繁，请稍后再试").First(&cardLog).Error)
	require.Equal(t, "127.0.0.92", cardLog.IP)
	require.Empty(t, cardLog.ClientVersion)
}
