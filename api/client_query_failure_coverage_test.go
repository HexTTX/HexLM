/******************************************************************************
 *  File: api/client_query_failure_coverage_test.go
 *  Description: Supplementary coverage tests for client_query_failure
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

func TestClientQueryAccountRecordsVersionAndDeviceRejectionAudits(t *testing.T) {
	t.Run("outdated client version", func(t *testing.T) {
		db, app, user, _ := setupClientQueryTestEnv(t)
		app.ForceUpdate = true
		app.MinVersion = "2.0.0"

		response := invokeJSONHandler(t, ClientQueryAccount, http.MethodPost, "/client/query/account", map[string]any{
			"username":       user.Username,
			"client_version": "1.0.0",
		}, func(c *gin.Context, request *http.Request) {
			request.RemoteAddr = "127.0.0.94:12345"
			c.Set("app", &app)
		})
		require.Equal(t, http.StatusOK, response.Code)
		body := decodeJSONBody(t, response)
		require.Equal(t, float64(kit.CodeParamError), body["code"])
		require.Equal(t, "客户端版本过低，最低要求：2.0.0", body["message"])

		var audit models.AuthQueryLog
		require.NoError(t, db.Where("app_id = ? AND query_type = ? AND target = ?", app.AppID, authQueryTypeAccount, user.Username).First(&audit).Error)
		require.Equal(t, authQueryStatusFailed, audit.Status)
		require.Equal(t, "客户端版本过低，最低要求：2.0.0", audit.ErrorMsg)
	})

	t.Run("blacklisted device", func(t *testing.T) {
		db, app, user, _ := setupClientQueryTestEnv(t)
		const deviceID = "query-coverage-banned-device"
		require.NoError(t, db.Create(&models.DeviceBlacklist{
			BlacklistID: "query-coverage-blacklist",
			AppID:       app.AppID,
			DeviceID:    deviceID,
			BannedAt:    time.Now(),
			Status:      models.BlacklistStatusActive,
		}).Error)

		response := invokeJSONHandler(t, ClientQueryAccount, http.MethodPost, "/client/query/account", map[string]any{
			"username":  user.Username,
			"device_id": deviceID,
		}, func(c *gin.Context, request *http.Request) {
			request.RemoteAddr = "127.0.0.95:12345"
			c.Set("app", &app)
		})
		assertBusinessError(t, response, kit.CodeDeviceBanned, kit.GetErrorMessage(kit.CodeDeviceBanned))

		var audit models.AuthQueryLog
		require.NoError(t, db.Where("app_id = ? AND query_type = ? AND device_id = ?", app.AppID, authQueryTypeAccount, deviceID).First(&audit).Error)
		require.Equal(t, authQueryStatusFailed, audit.Status)
		require.Equal(t, "设备已被封禁", audit.ErrorMsg)
	})
}

func TestClientQueryAccountAndCardRecordTerminalStateAudits(t *testing.T) {
	t.Run("disabled account", func(t *testing.T) {
		db, app, user, _ := setupClientQueryTestEnv(t)
		require.NoError(t, db.Model(&models.LicenseUser{}).Where("user_id = ?", user.UserID).Update("status", models.UserStatusBanned).Error)

		response := invokeJSONHandler(t, ClientQueryAccount, http.MethodPost, "/client/query/account", map[string]any{
			"username": user.Username,
		}, func(c *gin.Context, _ *http.Request) {
			c.Set("app", &app)
		})
		assertBusinessError(t, response, kit.CodeAccountDisabled, kit.GetErrorMessage(kit.CodeAccountDisabled))

		var audit models.AuthQueryLog
		require.NoError(t, db.Where("app_id = ? AND query_type = ? AND target = ?", app.AppID, authQueryTypeAccount, user.Username).First(&audit).Error)
		require.Equal(t, authQueryStatusFailed, audit.Status)
		require.Equal(t, "账号已被封禁", audit.ErrorMsg)
		require.Equal(t, user.UserID, audit.UserID)
		require.Equal(t, user.Username, audit.Username)
	})

	t.Run("expired card", func(t *testing.T) {
		db, app, _, card := setupClientQueryTestEnv(t)
		require.NoError(t, db.Model(&models.Card{}).Where("card_id = ?", card.CardID).Update("status", models.CardStatusDisabled).Error)

		response := invokeJSONHandler(t, ClientQueryCard, http.MethodPost, "/client/query/card", map[string]any{
			"card_code": card.Code,
		}, func(c *gin.Context, _ *http.Request) {
			c.Set("app", &app)
		})
		assertBusinessError(t, response, kit.CodeCardExpired, kit.GetErrorMessage(kit.CodeCardExpired))

		var audit models.AuthQueryLog
		require.NoError(t, db.Where("app_id = ? AND query_type = ?", app.AppID, "card").First(&audit).Error)
		require.Equal(t, authQueryStatusFailed, audit.Status)
		require.Equal(t, "卡密已失效", audit.ErrorMsg)
		require.Equal(t, kit.MaskCardCredential(card.Code), audit.Target)
	})
}
