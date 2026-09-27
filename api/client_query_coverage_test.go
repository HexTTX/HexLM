/******************************************************************************
 *  File: api/client_query_coverage_test.go
 *  Description: Supplementary coverage tests for client_query
 *
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-08-24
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

	"hexlm/database/models"
	"hexlm/internal/kit"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestClientAccountCheckRejectsUnauthenticatedAndInvalidRequests(t *testing.T) {
	_, app, _, _ := setupClientQueryTestEnv(t)

	unauthenticated := invokeJSONHandler(t, ClientAccountCheck, http.MethodPost, "/client/account/check", map[string]any{
		"username": "query_user",
	}, nil)
	require.Equal(t, http.StatusOK, unauthenticated.Code)
	require.Equal(t, float64(kit.CodeAppAuthFailed), decodeJSONBody(t, unauthenticated)["code"])

	invalidJSON := invokeJSONHandler(t, ClientAccountCheck, http.MethodPost, "/client/account/check", "invalid payload", func(c *gin.Context, _ *http.Request) {
		c.Set("app", &app)
	})
	require.Equal(t, http.StatusOK, invalidJSON.Code)
	require.Equal(t, float64(kit.CodeParamError), decodeJSONBody(t, invalidJSON)["code"])
}

func TestClientAccountCheckReportsAccountStates(t *testing.T) {
	tests := []struct {
		name        string
		prepare     func(*models.LicenseUser)
		deviceID    string
		blacklisted bool
		wantReason  string
		wantAction  string
	}{
		{name: "banned", prepare: func(user *models.LicenseUser) { user.Status = models.UserStatusBanned }, wantReason: "account_banned"},
		{name: "frozen", prepare: func(user *models.LicenseUser) { user.Status = models.UserStatusFrozen }, wantReason: "account_frozen"},
		{name: "locked", prepare: func(user *models.LicenseUser) {
			until := time.Now().Add(time.Hour)
			user.LockedUntil = &until
		}, wantReason: "account_locked"},
		{name: "expired", prepare: func(user *models.LicenseUser) {
			user.Status = models.UserStatusExpired
			user.BalanceTime = 0
		}, wantReason: "account_expired"},
		{name: "blacklisted device", deviceID: "device-blocked", blacklisted: true, wantReason: "device_banned"},
		{name: "device switch", deviceID: "device-other", wantReason: "device_mismatch", wantAction: "device_switch"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			db, app, user, _ := setupClientQueryTestEnv(t)
			if tt.prepare != nil {
				tt.prepare(&user)
				require.NoError(t, db.Model(&models.LicenseUser{}).Where("user_id = ?", user.UserID).Updates(map[string]any{
					"status": user.Status, "balance_time": user.BalanceTime, "locked_until": user.LockedUntil,
				}).Error)
			}
			if tt.blacklisted {
				require.NoError(t, db.Create(&models.DeviceBlacklist{
					BlacklistID: "blacklist-client-query",
					AppID:       app.AppID,
					DeviceID:    tt.deviceID,
					BannedAt:    time.Now(),
					Status:      models.BlacklistStatusActive,
				}).Error)
			}

			resp := invokeJSONHandler(t, ClientAccountCheck, http.MethodPost, "/client/account/check", map[string]any{
				"username":  user.Username,
				"device_id": tt.deviceID,
			}, func(c *gin.Context, _ *http.Request) { c.Set("app", &app) })
			require.Equal(t, http.StatusOK, resp.Code)
			body := decodeJSONBody(t, resp)
			data := body["data"].(map[string]any)
			require.Equal(t, tt.wantReason, data["reason"])
			require.Equal(t, false, data["can_login"])
			if tt.wantAction != "" {
				require.Equal(t, tt.wantAction, data["next_action"])
			} else {
				require.Equal(t, "", data["next_action"])
			}
		})
	}
}

func TestClientAccountCheckEnforcesMinimumVersion(t *testing.T) {
	_, app, user, _ := setupClientQueryTestEnv(t)
	app.ForceUpdate = true
	app.MinVersion = "2.0.0"

	resp := invokeJSONHandler(t, ClientAccountCheck, http.MethodPost, "/client/account/check", map[string]any{
		"username":       user.Username,
		"client_version": "1.9.0",
	}, func(c *gin.Context, _ *http.Request) { c.Set("app", &app) })
	require.Equal(t, http.StatusOK, resp.Code)
	body := decodeJSONBody(t, resp)
	require.Equal(t, float64(kit.CodeParamError), body["code"])
	require.Contains(t, body["message"], "客户端版本过低")
}

func TestClientCardCheckReportsCardStates(t *testing.T) {
	tests := []struct {
		name         string
		prepare      func(*models.Card)
		deviceID     string
		blacklisted  bool
		wantReason   string
		wantAction   string
		wantLogin    bool
		wantRecharge bool
		wantUnbind   bool
	}{
		{name: "login card", prepare: func(card *models.Card) { card.UsageType = models.CardUsageLogin }, wantLogin: true, wantAction: "login"},
		{name: "unbind card", prepare: func(card *models.Card) { card.UsageType = models.CardUsageUnbind }, wantUnbind: true, wantAction: "device_switch"},
		{name: "bound login card", prepare: func(card *models.Card) {
			card.UsageType = models.CardUsageLogin
			card.Status = models.CardStatusBound
		}, wantLogin: true, wantAction: "login"},
		{name: "disabled card", prepare: func(card *models.Card) { card.Status = models.CardStatusDisabled }, wantReason: "card_disabled"},
		{name: "recharged card", prepare: func(card *models.Card) { card.Status = models.CardStatusRecharged }, wantReason: "card_used"},
		{name: "expired card", prepare: func(card *models.Card) {
			card.ExpiresAt = func() *time.Time { value := time.Now().Add(-time.Hour); return &value }()
		}, wantReason: "card_expired"},
		{name: "blacklisted device", deviceID: "device-card-blocked", blacklisted: true, wantReason: "device_banned"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			db, app, _, card := setupClientQueryTestEnv(t)
			if tt.prepare != nil {
				tt.prepare(&card)
			}
			// Persist the complete card state without relying on model callbacks.
			require.NoError(t, db.Model(&models.Card{}).Where("card_id = ?", card.CardID).Updates(map[string]any{
				"usage_type": card.UsageType, "status": card.Status, "expires_at": card.ExpiresAt,
			}).Error)
			if tt.blacklisted {
				require.NoError(t, db.Create(&models.DeviceBlacklist{
					BlacklistID: "blacklist-card-query",
					AppID:       app.AppID,
					DeviceID:    tt.deviceID,
					BannedAt:    time.Now(),
					Status:      models.BlacklistStatusActive,
				}).Error)
			}

			resp := invokeJSONHandler(t, ClientCardCheck, http.MethodPost, "/client/card/check", map[string]any{
				"card_code": card.Code,
				"device_id": tt.deviceID,
			}, func(c *gin.Context, _ *http.Request) { c.Set("app", &app) })
			require.Equal(t, http.StatusOK, resp.Code)
			body := decodeJSONBody(t, resp)
			require.Equal(t, float64(kit.CodeSuccess), body["code"])
			data := body["data"].(map[string]any)
			if tt.wantReason != "" {
				require.Equal(t, tt.wantReason, data["reason"])
			}
			require.Equal(t, tt.wantAction, data["next_action"])
			require.Equal(t, tt.wantLogin, data["can_login"])
			require.Equal(t, tt.wantRecharge, data["can_recharge"])
			require.Equal(t, tt.wantUnbind, data["can_unbind"])
		})
	}
}

func TestClientCardCheckHandlesMissingCardAndVersion(t *testing.T) {
	_, app, _, _ := setupClientQueryTestEnv(t)

	missing := invokeJSONHandler(t, ClientCardCheck, http.MethodPost, "/client/card/check", map[string]any{
		"card_code": "missing-card",
	}, func(c *gin.Context, _ *http.Request) { c.Set("app", &app) })
	require.Equal(t, http.StatusOK, missing.Code)
	missingBody := decodeJSONBody(t, missing)
	require.Equal(t, float64(kit.CodeSuccess), missingBody["code"])
	missingData := missingBody["data"].(map[string]any)
	require.Equal(t, false, missingData["exists"])
	require.Equal(t, "card_not_exist", missingData["reason"])

	app.ForceUpdate = true
	app.MinVersion = "2.0.0"
	version := invokeJSONHandler(t, ClientCardCheck, http.MethodPost, "/client/card/check", map[string]any{
		"card_code":      "missing-card",
		"client_version": "1.0.0",
	}, func(c *gin.Context, _ *http.Request) { c.Set("app", &app) })
	require.Equal(t, http.StatusOK, version.Code)
	require.Equal(t, float64(kit.CodeParamError), decodeJSONBody(t, version)["code"])
}

func TestClientQueryAccountAndCardReturnNotFoundErrors(t *testing.T) {
	_, app, _, _ := setupClientQueryTestEnv(t)

	account := invokeJSONHandler(t, ClientQueryAccount, http.MethodPost, "/client/query/account", map[string]any{
		"username": "missing-user",
	}, func(c *gin.Context, _ *http.Request) { c.Set("app", &app) })
	require.Equal(t, http.StatusOK, account.Code)
	require.Equal(t, float64(kit.CodeAccountNotExist), decodeJSONBody(t, account)["code"])

	card := invokeJSONHandler(t, ClientQueryCard, http.MethodPost, "/client/query/card", map[string]any{
		"card_code": "missing-card",
	}, func(c *gin.Context, _ *http.Request) { c.Set("app", &app) })
	require.Equal(t, http.StatusOK, card.Code)
	require.Equal(t, float64(kit.CodeCardNotExist), decodeJSONBody(t, card)["code"])
}
