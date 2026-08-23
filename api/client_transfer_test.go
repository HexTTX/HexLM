/******************************************************************************
 *  File: api/client_transfer_test.go
 *  Description: Unit tests for client_transfer module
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

	"hexlm/database/models"
	"hexlm/internal/kit"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestClientTransferAccountRejectsSelfTransferAndWritesFailureLog(t *testing.T) {
	db, app, user, _ := setupClientRechargeTestEnv(t)

	resp := invokeJSONHandler(t, ClientTransferAccount, http.MethodPost, "/client/transfer/account", map[string]any{
		"username":       user.Username,
		"to_username":    user.Username,
		"device_id":      "device-self-transfer",
		"device_info":    "Windows",
		"client_version": "1.0.0",
	}, func(c *gin.Context, req *http.Request) {
		req.RemoteAddr = "127.0.0.51:12345"
		req.Header.Set("User-Agent", "self-transfer-test")
		c.Set("app", &app)
		c.Set("user", &user)
	})

	assertBusinessError(t, resp, kit.CodeCannotTransferToSelf, "不能转赠给自己")

	var storedUser models.LicenseUser
	require.NoError(t, db.Where("user_id = ?", user.UserID).First(&storedUser).Error)
	require.Equal(t, 10, storedUser.BalanceTime)
	require.Equal(t, 5, storedUser.BalancePoints)

	var log models.TransferLog
	require.NoError(t, db.Where("transfer_type = ? AND source = ? AND target = ?", "account", user.Username, user.Username).First(&log).Error)
	require.Equal(t, "failed", log.Status)
	require.Equal(t, "不能转赠给自己", log.ErrorMsg)
	require.Equal(t, "device-self-transfer", log.DeviceID)
	require.Equal(t, "self-transfer-test", log.UserAgent)
}

func TestClientTransferCardRejectsSelfTransferAndWritesFailureLog(t *testing.T) {
	db, app, user, card := setupClientRechargeTestEnv(t)

	resp := invokeJSONHandler(t, ClientTransferCard, http.MethodPost, "/client/transfer/card", map[string]any{
		"card_code":      card.Code,
		"to_card_code":   card.Code,
		"device_id":      "device-card-self-transfer",
		"device_info":    "Windows",
		"client_version": "1.0.0",
	}, func(c *gin.Context, req *http.Request) {
		req.RemoteAddr = "127.0.0.52:12345"
		req.Header.Set("User-Agent", "card-self-transfer-test")
		c.Set("app", &app)
		c.Set("user", &user)
	})

	assertBusinessError(t, resp, kit.CodeCannotTransferToSelf, "不能转赠给自己")

	var storedCard models.Card
	require.NoError(t, db.Where("code = ?", card.Code).First(&storedCard).Error)
	require.Equal(t, 60, storedCard.TimeValue)
	require.Equal(t, 7, storedCard.PointsValue)

	var log models.TransferLog
	require.NoError(t, db.Where("app_id = ? AND transfer_type = ?", app.AppID, "card").First(&log).Error)
	require.Equal(t, kit.MaskCardCredential(card.Code), log.Source)
	require.Equal(t, kit.MaskCardCredential(card.Code), log.Target)
	require.Equal(t, kit.MaskCardCredential(card.Code), log.CardCode)
	require.NotContains(t, log.Source, card.Code)
	require.NotContains(t, log.Target, card.Code)
	require.NotContains(t, log.CardCode, card.Code)
	require.Equal(t, "failed", log.Status)
	require.Equal(t, "不能转赠给自己", log.ErrorMsg)
	require.Equal(t, "device-card-self-transfer", log.DeviceID)
	require.Equal(t, "card-self-transfer-test", log.UserAgent)
}
