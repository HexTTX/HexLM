/******************************************************************************
 *  File: api/client_recharge_test.go
 *  Description: Unit tests for client_recharge module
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
	"go/ast"
	"go/parser"
	"go/token"
	"net/http"
	"os"
	"testing"

	"hexlm/database/core"
	"hexlm/database/models"
	"hexlm/internal/kit"

	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func setupClientRechargeTestEnv(t *testing.T) (*gorm.DB, models.App, models.LicenseUser, models.Card) {
	t.Helper()

	oldDB := core.DB
	t.Cleanup(func() {
		if core.DB != nil {
			if sqlDB, err := core.DB.DB(); err == nil {
				require.NoError(t, sqlDB.Close())
			}
		}
		core.DB = oldDB
	})

	gin.SetMode(gin.TestMode)
	db, err := gorm.Open(sqlite.Open("file:"+t.Name()+"?mode=memory&cache=shared"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&models.App{}, &models.LicenseUser{}, &models.Card{}, &models.RechargeLog{}, &models.BalanceLog{}, &models.TransferLog{}, &models.DeviceBlacklist{}))
	core.DB = db

	app := models.App{
		AppID:       "app-client-recharge",
		UserID:      "owner",
		Name:        "Client Recharge App",
		Status:      "active",
		BillingMode: "time",
	}
	require.NoError(t, db.Session(&gorm.Session{SkipHooks: true}).Create(&app).Error)

	user := models.LicenseUser{
		UserID:        "user-client-recharge",
		AppID:         app.AppID,
		Username:      "recharge_user",
		Status:        models.UserStatusActive,
		BalanceTime:   10,
		BalancePoints: 5,
	}
	require.NoError(t, db.Create(&user).Error)

	card := models.Card{
		AppID:       app.AppID,
		Code:        "RECHARGE-CARD",
		Type:        "month",
		UsageType:   models.CardUsageRecharge,
		Status:      models.CardStatusUnused,
		TimeValue:   60,
		PointsValue: 7,
	}
	require.NoError(t, db.Create(&card).Error)

	return db, app, user, card
}

func TestClientRechargePreviewUsesRechargeServiceAndKeepsResponseShape(t *testing.T) {
	_, app, user, card := setupClientRechargeTestEnv(t)

	resp := invokeJSONHandler(t, ClientRechargePreview, http.MethodPost, "/client/recharge/preview", map[string]any{
		"cardCode": card.Code,
	}, func(c *gin.Context, req *http.Request) {
		req.RemoteAddr = "127.0.0.10:12345"
		c.Set("app", &app)
		c.Set("user", &user)
	})

	body := decodeJSONBody(t, resp)
	require.Equal(t, http.StatusOK, resp.Code)
	require.Equal(t, float64(100), body["code"])

	data, ok := body["data"].(map[string]any)
	require.True(t, ok)
	require.Equal(t, true, data["can_recharge"])
	require.Equal(t, "", data["reason"])
	require.Equal(t, "充值卡可用", data["message"])
	require.Equal(t, card.CardID, data["card_id"])
	require.Equal(t, "RECH****CARD", data["code"])
	require.Equal(t, "month", data["type"])
	require.Equal(t, models.CardUsageRecharge, data["usage_type"])
	require.Equal(t, models.CardStatusUnused, data["status"])
	require.Equal(t, float64(60), data["added_time"])
	require.Equal(t, float64(7), data["added_points"])
	require.Equal(t, float64(10), data["before_time"])
	require.Equal(t, float64(5), data["before_points"])
	require.Equal(t, float64(70), data["after_time"])
	require.Equal(t, float64(12), data["after_points"])
	require.Equal(t, "/client/recharge", data["confirm_api"])
}

func TestClientRechargeUsesRechargeServiceAndKeepsResponseShape(t *testing.T) {
	db, app, user, card := setupClientRechargeTestEnv(t)

	resp := invokeJSONHandler(t, ClientRecharge, http.MethodPost, "/client/recharge", map[string]any{
		"cardCode":       card.Code,
		"device_id":      "device-recharge",
		"device_info":    "Windows",
		"client_version": "1.0.0",
	}, func(c *gin.Context, req *http.Request) {
		req.RemoteAddr = "127.0.0.11:12345"
		req.Header.Set("User-Agent", "recharge-test")
		c.Set("app", &app)
		c.Set("user", &user)
	})

	body := decodeJSONBody(t, resp)
	require.Equal(t, http.StatusOK, resp.Code)
	require.Equal(t, float64(100), body["code"])
	require.Equal(t, "充值成功", body["message"])

	data, ok := body["data"].(map[string]any)
	require.True(t, ok)
	require.Equal(t, float64(60), data["added_time"])
	require.Equal(t, float64(7), data["added_points"])
	require.Equal(t, float64(70), data["balance_time"])
	require.Equal(t, float64(12), data["balance_points"])

	var storedUser models.LicenseUser
	require.NoError(t, db.Where("user_id = ?", user.UserID).First(&storedUser).Error)
	require.Equal(t, 70, storedUser.BalanceTime)
	require.Equal(t, 12, storedUser.BalancePoints)

	var storedCard models.Card
	require.NoError(t, db.Where("code = ?", card.Code).First(&storedCard).Error)
	require.Equal(t, models.CardStatusRecharged, storedCard.Status)

	var log models.RechargeLog
	require.NoError(t, db.Where("app_id = ? AND user_id = ?", app.AppID, user.UserID).First(&log).Error)
	require.Equal(t, kit.MaskCardCredential(card.Code), log.CardCode)
	require.NotContains(t, log.CardCode, card.Code)
	require.Equal(t, "success", log.Status)
	require.Equal(t, "device-recharge", log.DeviceID)
	require.Equal(t, "recharge-test", log.UserAgent)

	var balanceLogs []models.BalanceLog
	require.NoError(t, db.Where("app_id = ? AND license_user_id = ?", app.AppID, user.UserID).Find(&balanceLogs).Error)
	require.Len(t, balanceLogs, 1)
	require.Equal(t, models.BalanceLogTypeRecharge, balanceLogs[0].Type)
	require.Equal(t, card.CardID, balanceLogs[0].RelatedID)
	require.Equal(t, "card", balanceLogs[0].RelatedType)
}

func TestClientTransferAccountUsesTransferServiceAndKeepsResponseShape(t *testing.T) {
	db, app, user, _ := setupClientRechargeTestEnv(t)
	target := models.LicenseUser{
		UserID:        "user-transfer-target",
		AppID:         app.AppID,
		Username:      "target_user",
		Status:        models.UserStatusActive,
		BalanceTime:   20,
		BalancePoints: 7,
	}
	require.NoError(t, db.Create(&target).Error)

	resp := invokeJSONHandler(t, ClientTransferAccount, http.MethodPost, "/client/transfer/account", map[string]any{
		"username":       user.Username,
		"to_username":    target.Username,
		"device_id":      "device-transfer",
		"device_info":    "Windows",
		"client_version": "1.0.0",
	}, func(c *gin.Context, req *http.Request) {
		req.RemoteAddr = "127.0.0.12:12345"
		req.Header.Set("User-Agent", "transfer-test")
		c.Set("app", &app)
		c.Set("user", &user)
	})

	body := decodeJSONBody(t, resp)
	require.Equal(t, http.StatusOK, resp.Code)
	require.Equal(t, float64(100), body["code"])
	require.Equal(t, "转赠成功", body["message"])

	data, ok := body["data"].(map[string]any)
	require.True(t, ok)
	require.Equal(t, user.Username, data["from_username"])
	require.Equal(t, target.Username, data["to_username"])
	require.Equal(t, float64(10), data["transferred_time"])
	require.Equal(t, float64(5), data["transferred_points"])
	require.Equal(t, float64(0), data["from_balance_time"])
	require.Equal(t, float64(0), data["from_balance_points"])
	require.Equal(t, float64(30), data["to_balance_time"])
	require.Equal(t, float64(12), data["to_balance_points"])

	var storedUser models.LicenseUser
	require.NoError(t, db.Where("user_id = ?", user.UserID).First(&storedUser).Error)
	require.Equal(t, 0, storedUser.BalanceTime)
	require.Equal(t, 0, storedUser.BalancePoints)

	var storedTarget models.LicenseUser
	require.NoError(t, db.Where("user_id = ?", target.UserID).First(&storedTarget).Error)
	require.Equal(t, 30, storedTarget.BalanceTime)
	require.Equal(t, 12, storedTarget.BalancePoints)

	var log models.TransferLog
	require.NoError(t, db.Where("transfer_type = ?", "account").First(&log).Error)
	require.Equal(t, "success", log.Status)
	require.Equal(t, "device-transfer", log.DeviceID)
}

func TestClientTransferCardUsesTransferServiceAndKeepsResponseShape(t *testing.T) {
	db, app, user, _ := setupClientRechargeTestEnv(t)
	userID := user.UserID
	fromCard := models.Card{AppID: app.AppID, Code: "FROM-CARD", Type: "month", UsageType: models.CardUsageRecharge, Status: models.CardStatusUnused, UsedBy: &userID, TimeValue: 10, PointsValue: 5}
	toCard := models.Card{AppID: app.AppID, Code: "TO-CARD", Type: "month", UsageType: models.CardUsageRecharge, Status: models.CardStatusUnused, TimeValue: 20, PointsValue: 7}
	require.NoError(t, db.Create(&fromCard).Error)
	require.NoError(t, db.Create(&toCard).Error)

	resp := invokeJSONHandler(t, ClientTransferCard, http.MethodPost, "/client/transfer/card", map[string]any{
		"card_code":      fromCard.Code,
		"to_card_code":   toCard.Code,
		"device_id":      "device-card-transfer",
		"device_info":    "Windows",
		"client_version": "1.0.0",
	}, func(c *gin.Context, req *http.Request) {
		req.RemoteAddr = "127.0.0.13:12345"
		req.Header.Set("User-Agent", "card-transfer-test")
		c.Set("app", &app)
		c.Set("user", &user)
	})

	body := decodeJSONBody(t, resp)
	require.Equal(t, http.StatusOK, resp.Code)
	require.Equal(t, float64(100), body["code"])
	require.Equal(t, "转赠成功", body["message"])

	data, ok := body["data"].(map[string]any)
	require.True(t, ok)
	require.Equal(t, "FROM****CARD", data["from_card_code"])
	require.Equal(t, "TO-C****", data["to_card_code"])
	require.Equal(t, float64(10), data["transferred_time"])
	require.Equal(t, float64(5), data["transferred_points"])
	require.Equal(t, float64(0), data["from_balance_time"])
	require.Equal(t, float64(0), data["from_balance_points"])
	require.Equal(t, float64(30), data["to_balance_time"])
	require.Equal(t, float64(12), data["to_balance_points"])

	var storedFrom models.Card
	require.NoError(t, db.Where("code = ?", fromCard.Code).First(&storedFrom).Error)
	require.Equal(t, 0, storedFrom.TimeValue)
	require.Equal(t, 0, storedFrom.PointsValue)

	var storedTo models.Card
	require.NoError(t, db.Where("code = ?", toCard.Code).First(&storedTo).Error)
	require.Equal(t, 30, storedTo.TimeValue)
	require.Equal(t, 12, storedTo.PointsValue)

	var log models.TransferLog
	require.NoError(t, db.Where("transfer_type = ?", "card").First(&log).Error)
	require.Equal(t, "success", log.Status)
	require.Equal(t, "device-card-transfer", log.DeviceID)
}

func TestMigratedClientRechargeHandlersDoNotDirectlyUseCoreDB(t *testing.T) {
	assertRechargeHandlerUsesService(t, "ClientRechargePreview", "Preview")
	assertRechargeHandlerUsesService(t, "ClientRecharge", "Recharge")
	assertRechargeHandlerUsesService(t, "ClientTransferAccount", "TransferAccount")
	assertRechargeHandlerUsesService(t, "ClientTransferCard", "TransferCard")
}

func assertRechargeHandlerUsesService(t *testing.T, handlerName, serviceCall string) {
	t.Helper()

	for _, path := range []string{"client_recharge.go", "client_transfer.go"} {
		source, err := os.ReadFile(path)
		require.NoError(t, err)

		fileSet := token.NewFileSet()
		file, err := parser.ParseFile(fileSet, path, source, 0)
		require.NoError(t, err)

		for _, decl := range file.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok || fn.Name.Name != handlerName {
				continue
			}

			start := fileSet.Position(fn.Pos()).Offset
			end := fileSet.Position(fn.End()).Offset
			body := string(source[start:end])
			require.NotContains(t, body, "core.DB")
			require.Contains(t, body, serviceCall)
			return
		}
	}

	require.Failf(t, "handler function not found", "%s function not found", handlerName)
}
