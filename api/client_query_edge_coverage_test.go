/******************************************************************************
 *  File: api/client_query_edge_coverage_test.go
 *  Description: Supplementary coverage tests for client_query_edge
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

func TestClientQueryHandlersCoverAuthenticationAndBindingFailures(t *testing.T) {
	tests := []struct {
		name    string
		handler gin.HandlerFunc
		path    string
	}{
		{name: "account query", handler: ClientQueryAccount, path: "/client/query/account"},
		{name: "card query", handler: ClientQueryCard, path: "/client/query/card"},
		{name: "account check", handler: ClientAccountCheck, path: "/client/account/check"},
		{name: "card check", handler: ClientCardCheck, path: "/client/card/check"},
	}
	for _, tt := range tests {
		t.Run(tt.name+" requires app", func(t *testing.T) {
			response := invokeJSONHandler(t, tt.handler, http.MethodPost, tt.path, map[string]any{}, nil)
			assertBusinessError(t, response, kit.CodeAppAuthFailed, kit.GetErrorMessage(kit.CodeAppAuthFailed))
		})

		t.Run(tt.name+" rejects malformed json", func(t *testing.T) {
			_, app, _, _ := setupClientQueryTestEnv(t)
			response := invokeJSONHandler(t, tt.handler, http.MethodPost, tt.path, nil, func(c *gin.Context, _ *http.Request) {
				c.Set("app", &app)
			})
			assertBusinessError(t, response, kit.CodeParamError, kit.GetErrorMessage(kit.CodeParamError))
		})
	}
}

func TestClientQueryHandlersCoverDeviceLookupFailures(t *testing.T) {
	tests := []struct {
		name    string
		handler gin.HandlerFunc
		path    string
		body    map[string]any
	}{
		{name: "account query", handler: ClientQueryAccount, path: "/client/query/account", body: map[string]any{"username": "query_user", "device_id": "broken-device"}},
		{name: "card query", handler: ClientQueryCard, path: "/client/query/card", body: map[string]any{"card_code": "QUERY-CARD-1234", "device_id": "broken-device"}},
		{name: "account check", handler: ClientAccountCheck, path: "/client/account/check", body: map[string]any{"username": "query_user", "device_id": "broken-device"}},
		{name: "card check", handler: ClientCardCheck, path: "/client/card/check", body: map[string]any{"card_code": "QUERY-CARD-1234", "device_id": "broken-device"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			db, app, _, _ := setupClientQueryTestEnv(t)
			require.NoError(t, db.Migrator().DropTable(&models.DeviceBlacklist{}))

			response := invokeJSONHandler(t, tt.handler, http.MethodPost, tt.path, tt.body, func(c *gin.Context, _ *http.Request) {
				c.Set("app", &app)
			})
			assertBusinessError(t, response, kit.CodeDeviceCheckFailed, kit.GetErrorMessage(kit.CodeDeviceCheckFailed))
		})
	}
}

func TestClientQueryHandlersCoverMissingAndExpiredResources(t *testing.T) {
	t.Run("account query records missing account", func(t *testing.T) {
		db, app, _, _ := setupClientQueryTestEnv(t)
		response := invokeJSONHandler(t, ClientQueryAccount, http.MethodPost, "/client/query/account", map[string]any{
			"username": "missing-query-user",
		}, func(c *gin.Context, _ *http.Request) { c.Set("app", &app) })
		assertBusinessError(t, response, kit.CodeAccountNotExist, kit.GetErrorMessage(kit.CodeAccountNotExist))

		var audit models.AuthQueryLog
		require.NoError(t, db.Where("app_id = ? AND query_type = ? AND target = ?", app.AppID, authQueryTypeAccount, "missing-query-user").First(&audit).Error)
		require.Equal(t, "账号不存在", audit.ErrorMsg)
	})

	t.Run("card query records missing card", func(t *testing.T) {
		db, app, _, _ := setupClientQueryTestEnv(t)
		response := invokeJSONHandler(t, ClientQueryCard, http.MethodPost, "/client/query/card", map[string]any{
			"card_code": "MISSING-QUERY-CARD",
		}, func(c *gin.Context, _ *http.Request) { c.Set("app", &app) })
		assertBusinessError(t, response, kit.CodeCardNotExist, kit.GetErrorMessage(kit.CodeCardNotExist))

		var audit models.AuthQueryLog
		require.NoError(t, db.Where("app_id = ? AND query_type = ?", app.AppID, "card").First(&audit).Error)
		require.Equal(t, "卡密不存在", audit.ErrorMsg)
	})

	t.Run("card query rejects expired timestamp", func(t *testing.T) {
		db, app, _, card := setupClientQueryTestEnv(t)
		require.NoError(t, db.Model(&models.Card{}).Where("card_id = ?", card.CardID).
			Update("expires_at", time.Now().Add(-time.Minute)).Error)

		response := invokeJSONHandler(t, ClientQueryCard, http.MethodPost, "/client/query/card", map[string]any{
			"card_code": card.Code,
		}, func(c *gin.Context, _ *http.Request) { c.Set("app", &app) })
		assertBusinessError(t, response, kit.CodeCardExpired, kit.GetErrorMessage(kit.CodeCardExpired))
	})
}

func TestClientCheckHandlersCoverMissingResources(t *testing.T) {
	t.Run("account check reports missing account", func(t *testing.T) {
		_, app, _, _ := setupClientQueryTestEnv(t)
		response := invokeJSONHandler(t, ClientAccountCheck, http.MethodPost, "/client/account/check", map[string]any{
			"username": "missing-check-user",
		}, func(c *gin.Context, _ *http.Request) { c.Set("app", &app) })
		body := decodeJSONBody(t, response)
		require.Equal(t, float64(100), body["code"])
		data := body["data"].(map[string]any)
		require.Equal(t, false, data["exists"])
		require.Equal(t, "account_not_exist", data["reason"])
	})

	t.Run("card check reports missing card", func(t *testing.T) {
		_, app, _, _ := setupClientQueryTestEnv(t)
		response := invokeJSONHandler(t, ClientCardCheck, http.MethodPost, "/client/card/check", map[string]any{
			"card_code": "MISSING-CHECK-CARD",
		}, func(c *gin.Context, _ *http.Request) { c.Set("app", &app) })
		body := decodeJSONBody(t, response)
		require.Equal(t, float64(100), body["code"])
		data := body["data"].(map[string]any)
		require.Equal(t, false, data["exists"])
		require.Equal(t, "card_not_exist", data["reason"])
	})
}
