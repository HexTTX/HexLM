/******************************************************************************
 *  File: api/card_test.go
 *  Description: Unit tests for card module
 *
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-06-29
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
	"io"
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

func setupCardAPITestEnv(t *testing.T) *gorm.DB {
	t.Helper()

	gin.SetMode(gin.TestMode)
	oldDB := core.DB
	oldCache := core.Cache
	oldConfig := config.ConfigData

	config.ConfigData = config.DefaultConfig()
	core.Cache = nil
	require.NoError(t, kit.InitLogger("", "error", false))

	db, err := gorm.Open(sqlite.Open("file:"+strings.NewReplacer("/", "_", " ", "_").Replace(t.Name())+"?mode=memory&cache=shared"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&models.App{}, &models.Card{}, &models.OperationLog{}))
	core.DB = db

	t.Cleanup(func() {
		if sqlDB, err := db.DB(); err == nil {
			_ = sqlDB.Close()
		}
		core.DB = oldDB
		core.Cache = oldCache
		config.ConfigData = oldConfig
	})

	return db
}

func withCardAPIUser(userID string, params ...gin.Param) func(*gin.Context, *http.Request) {
	return func(c *gin.Context, _ *http.Request) {
		c.Set("user_id", userID)
		c.Params = params
	}
}

func TestUpdateCardAPIUpdatesUnusedCard(t *testing.T) {
	db := setupCardAPITestEnv(t)
	require.NoError(t, db.Create(&models.App{AppID: "app-card-owned", UserID: "owner-card", Name: "Owned App"}).Error)
	require.NoError(t, db.Create(&models.Card{
		CardID:      "card-editable",
		AppID:       "app-card-owned",
		Code:        "CARD-OLD",
		Type:        "month",
		UsageType:   models.CardUsageLogin,
		TimeValue:   43200,
		PointsValue: 0,
		UnbindQuota: 1,
		Status:      models.CardStatusUnused,
	}).Error)

	resp := invokeJSONHandler(t, UpdateCard, http.MethodPut, "/api/v1/license/cards/card-editable", map[string]any{
		"code":         "CARD-NEW",
		"type":         "points_100",
		"usage_type":   models.CardUsageRecharge,
		"time_value":   0,
		"points_value": 100,
		"unbind_quota": 2,
		"expires_at":   "2026-08-01",
		"remark":       "manual update",
	}, withCardAPIUser("owner-card", gin.Param{Key: "id", Value: "card-editable"}))
	require.Equal(t, http.StatusOK, resp.Code)

	var body struct {
		Card models.Card `json:"card"`
	}
	require.NoError(t, json.Unmarshal(resp.Body.Bytes(), &body))
	require.Equal(t, "CARD-NEW", body.Card.Code)
	require.Equal(t, models.CardUsageRecharge, body.Card.UsageType)

	var stored models.Card
	require.NoError(t, db.Where("card_id = ?", "card-editable").First(&stored).Error)
	require.Equal(t, "CARD-NEW", stored.Code)
	require.Equal(t, "points_100", stored.Type)
	require.Equal(t, 100, stored.PointsValue)
	require.Equal(t, 2, stored.UnbindQuota)
	require.Equal(t, "manual update", stored.Remark)
	require.NotNil(t, stored.ExpiresAt)
}

func TestGenerateCardsAPIValidatesUnbindContract(t *testing.T) {
	db := setupCardAPITestEnv(t)
	require.NoError(t, db.Create(&models.App{AppID: "app-card-unbind-generate", UserID: "owner-card", Name: "Owned App"}).Error)

	oldGenerate := generateAdminCardCode
	generateAdminCardCode = func(string) (string, error) { return "UNBIND-GENERATED", nil }
	t.Cleanup(func() { generateAdminCardCode = oldGenerate })

	invalid := invokeJSONHandler(t, GenerateCards, http.MethodPost, "/api/v1/license/cards/generate", map[string]any{
		"app_id":       "app-card-unbind-generate",
		"type":         models.ProductTypeUnbind,
		"usage_type":   models.CardUsageUnbind,
		"unbind_quota": 0,
		"count":        1,
	}, withCardAPIUser("owner-card"))
	require.Equal(t, http.StatusBadRequest, invalid.Code)

	valid := invokeJSONHandler(t, GenerateCards, http.MethodPost, "/api/v1/license/cards/generate", map[string]any{
		"app_id":       "app-card-unbind-generate",
		"type":         models.ProductTypeUnbind,
		"usage_type":   models.CardUsageUnbind,
		"unbind_quota": 2,
		"count":        1,
	}, withCardAPIUser("owner-card"))
	require.Equal(t, http.StatusOK, valid.Code)

	var card models.Card
	require.NoError(t, db.Where("code = ?", "UNBIND-GENERATED").First(&card).Error)
	require.Equal(t, models.CardUsageUnbind, card.UsageType)
	require.Equal(t, models.ProductTypeUnbind, card.Type)
	require.Equal(t, 2, card.UnbindQuota)
	require.Zero(t, card.TimeValue)
	require.Zero(t, card.PointsValue)
}

func TestCreateAndUpdateCardAPISupportUnbindContract(t *testing.T) {
	db := setupCardAPITestEnv(t)
	require.NoError(t, db.Create(&models.App{AppID: "app-card-unbind", UserID: "owner-card", Name: "Owned App"}).Error)

	created := invokeJSONHandler(t, CreateCard, http.MethodPost, "/api/v1/license/cards", map[string]any{
		"app_id":       "app-card-unbind",
		"code":         "UNBIND-MANUAL",
		"type":         models.ProductTypeUnbind,
		"usage_type":   models.CardUsageUnbind,
		"unbind_quota": 3,
	}, withCardAPIUser("owner-card"))
	require.Equal(t, http.StatusOK, created.Code)

	legacy := models.Card{CardID: "card-to-unbind", AppID: "app-card-unbind", Code: "LEGACY-TO-UNBIND", Type: "month", UsageType: models.CardUsageLogin, TimeValue: 43200, Status: models.CardStatusUnused}
	require.NoError(t, db.Create(&legacy).Error)
	updated := invokeJSONHandler(t, UpdateCard, http.MethodPut, "/api/v1/license/cards/"+legacy.CardID, map[string]any{
		"type":                models.ProductTypeUnbind,
		"usage_type":          models.CardUsageUnbind,
		"time_value":          0,
		"points_value":        0,
		"unbind_quota":        4,
		"is_permanent":        false,
		"is_unlimited_points": false,
	}, withCardAPIUser("owner-card", gin.Param{Key: "id", Value: legacy.CardID}))
	require.Equal(t, http.StatusOK, updated.Code)

	var stored models.Card
	require.NoError(t, db.Where("card_id = ?", legacy.CardID).First(&stored).Error)
	require.Equal(t, models.CardUsageUnbind, stored.UsageType)
	require.Equal(t, 4, stored.UnbindQuota)
	require.Zero(t, stored.TimeValue)

	rejected := invokeJSONHandler(t, UpdateCard, http.MethodPut, "/api/v1/license/cards/"+legacy.CardID, map[string]any{
		"unbind_quota": 0,
	}, withCardAPIUser("owner-card", gin.Param{Key: "id", Value: legacy.CardID}))
	require.Equal(t, http.StatusBadRequest, rejected.Code)
}

func TestCreateCardAPISupportComboPermanentEntitlement(t *testing.T) {
	db := setupCardAPITestEnv(t)
	require.NoError(t, db.Create(&models.App{AppID: "app-card-combo", UserID: "owner-card", Name: "Combo App"}).Error)

	permanent := invokeJSONHandler(t, CreateCard, http.MethodPost, "/api/v1/license/cards", map[string]any{
		"app_id":       "app-card-combo",
		"code":         "COMBO-PERMANENT",
		"type":         models.ProductTypeCombo,
		"usage_type":   models.CardUsageLogin,
		"is_permanent": true,
		"points_value": 512,
	}, withCardAPIUser("owner-card"))
	require.Equal(t, http.StatusOK, permanent.Code)

	oldGenerate := generateAdminCardCode
	generateAdminCardCode = func(string) (string, error) { return "COMBO-UNLIMITED", nil }
	t.Cleanup(func() { generateAdminCardCode = oldGenerate })
	unlimited := invokeJSONHandler(t, GenerateCards, http.MethodPost, "/api/v1/license/cards/generate", map[string]any{
		"app_id":              "app-card-combo",
		"type":                models.ProductTypeCombo,
		"usage_type":          models.CardUsageRecharge,
		"time_value":          1440,
		"is_unlimited_points": true,
		"count":               1,
	}, withCardAPIUser("owner-card"))
	require.Equal(t, http.StatusOK, unlimited.Code)

	invalid := invokeJSONHandler(t, CreateCard, http.MethodPost, "/api/v1/license/cards", map[string]any{
		"app_id":              "app-card-combo",
		"code":                "COMBO-BOTH",
		"type":                models.ProductTypeCombo,
		"is_permanent":        true,
		"is_unlimited_points": true,
	}, withCardAPIUser("owner-card"))
	require.Equal(t, http.StatusBadRequest, invalid.Code)

	var cards []models.Card
	require.NoError(t, db.Where("app_id = ?", "app-card-combo").Order("code").Find(&cards).Error)
	require.Len(t, cards, 2)
	require.True(t, cards[0].IsPermanent)
	require.Zero(t, cards[0].TimeValue)
	require.Equal(t, 512, cards[0].PointsValue)
	require.True(t, cards[1].IsUnlimitedPoints)
	require.Equal(t, 1440, cards[1].TimeValue)
	require.Zero(t, cards[1].PointsValue)
}

func TestCreateCardAPIRejectsInvalidExpiryAndDuplicateCode(t *testing.T) {
	db := setupCardAPITestEnv(t)
	require.NoError(t, db.Create(&models.App{AppID: "app-card-validation", UserID: "owner-card", Name: "Validation App"}).Error)
	require.NoError(t, db.Create(&models.Card{
		AppID: "app-card-validation", Code: "EXISTING-CARD", Type: "month", Status: models.CardStatusUnused,
	}).Error)

	duplicate := invokeJSONHandler(t, CreateCard, http.MethodPost, "/api/v1/license/cards", map[string]any{
		"app_id": "app-card-validation",
		"code":   "EXISTING-CARD",
		"type":   "month",
	}, withCardAPIUser("owner-card"))
	require.Equal(t, http.StatusBadRequest, duplicate.Code)

	invalidExpiry := invokeJSONHandler(t, CreateCard, http.MethodPost, "/api/v1/license/cards", map[string]any{
		"app_id":     "app-card-validation",
		"code":       "INVALID-EXPIRY",
		"type":       "month",
		"expires_at": "2026-02-30",
	}, withCardAPIUser("owner-card"))
	require.Equal(t, http.StatusBadRequest, invalidExpiry.Code)

	var count int64
	require.NoError(t, db.Model(&models.Card{}).Count(&count).Error)
	require.Equal(t, int64(1), count)
}

func TestShopOrderCardIsRevealedOnlyByAnAuditedActionWhileRedeemable(t *testing.T) {
	db := setupCardAPITestEnv(t)
	require.NoError(t, db.AutoMigrate(&models.Order{}, &models.OrderFulfillment{}, &models.RedeemCode{}))
	app := &models.App{AppID: "shop-card-app", UserID: "owner-card", Name: "Shop Card App"}
	require.NoError(t, db.Create(app).Error)
	now := time.Now().UTC()
	orders := []models.Order{
		{OrderID: "shop-card-order", OrderNo: "ORD-SHOP-CARD", AppID: app.AppID, Status: models.OrderStatusDelivered, Source: "shop", ShopContractVersion: 1},
		{OrderID: "trial-card-order", OrderNo: "ORD-TRIAL-CARD", AppID: app.AppID, Status: models.OrderStatusDelivered, Source: models.OrderSourceTrialIssue},
	}
	require.NoError(t, db.Create(&orders).Error)
	require.NoError(t, db.Create(&[]models.RedeemCode{
		{RedeemCodeID: "shop-card", PurchaseID: "shop-card-order", AppID: app.AppID, CodeHash: "shop-card-hash", Kind: models.RedeemCodeKindPaid, CreatedAt: now, ExpiresAt: now.Add(time.Hour)},
		{RedeemCodeID: "trial-card", PurchaseID: "trial-card-order", AppID: app.AppID, CodeHash: "trial-card-hash", Kind: models.RedeemCodeKindTrial, CreatedAt: now, ExpiresAt: now.Add(time.Hour)},
	}).Error)
	code, err := kit.DeriveCardCode("shop-card")
	require.NoError(t, err)
	reveal := func(owner, id string) *httptest.ResponseRecorder {
		return invokeJSONHandler(t, RevealShopCardCode, http.MethodPost, "/api/v1/license/cards/"+id+"/reveal", map[string]any{"purpose": "copy"}, withCardAPIUser(owner, gin.Param{Key: "id", Value: id}))
	}

	listed := invokeJSONHandler(t, GetCards, http.MethodGet, "/api/v1/license/cards?app_id="+app.AppID, nil, withCardAPIUser("owner-card"))
	require.Equal(t, http.StatusOK, listed.Code)
	require.NotContains(t, listed.Body.String(), code)

	revealed := reveal("owner-card", "shop-card")
	require.Equal(t, http.StatusOK, revealed.Code)
	require.Equal(t, "no-store", revealed.Header().Get("Cache-Control"))
	require.Equal(t, code, decodeJSONBody(t, revealed)["code"])
	var audit models.OperationLog
	require.NoError(t, db.Where("module = ? AND action = ? AND target_id = ?", "card", "copy", "shop-card").First(&audit).Error)

	require.Equal(t, http.StatusForbidden, reveal("someone-else", "shop-card").Code)
	require.Equal(t, http.StatusBadRequest, reveal("owner-card", "trial-card").Code, "only shop orders reveal here")
	require.Equal(t, http.StatusNotFound, reveal("owner-card", "missing-card").Code)
	require.NoError(t, db.Model(&models.RedeemCode{}).Where("redeem_code_id = ?", "shop-card").Update("redeemed_at", now).Error)
	require.Equal(t, http.StatusConflict, reveal("owner-card", "shop-card").Code, "a redeemed card has no number to show")
}

func TestUpdateCardAPIRejectsUsedAndDuplicateCards(t *testing.T) {
	db := setupCardAPITestEnv(t)
	require.NoError(t, db.Create(&models.App{AppID: "app-card-owned", UserID: "owner-card", Name: "Owned App"}).Error)
	require.NoError(t, db.Create(&[]models.Card{
		{CardID: "card-used", AppID: "app-card-owned", Code: "USED-CARD", Type: "month", Status: models.CardStatusBound},
		{CardID: "card-unused", AppID: "app-card-owned", Code: "UNUSED-CARD", Type: "month", Status: models.CardStatusUnused},
		{CardID: "card-other", AppID: "app-card-owned", Code: "DUPLICATE-CODE", Type: "month", Status: models.CardStatusUnused},
	}).Error)

	usedResp := invokeJSONHandler(t, UpdateCard, http.MethodPut, "/api/v1/license/cards/card-used", map[string]any{
		"remark": "should fail",
	}, withCardAPIUser("owner-card", gin.Param{Key: "id", Value: "card-used"}))
	require.Equal(t, http.StatusBadRequest, usedResp.Code)

	duplicateResp := invokeJSONHandler(t, UpdateCard, http.MethodPut, "/api/v1/license/cards/card-unused", map[string]any{
		"code": "DUPLICATE-CODE",
	}, withCardAPIUser("owner-card", gin.Param{Key: "id", Value: "card-unused"}))
	require.Equal(t, http.StatusBadRequest, duplicateResp.Code)
}

func TestUpdateCardAPINormalizesPermanentTimeEntitlement(t *testing.T) {
	db := setupCardAPITestEnv(t)
	require.NoError(t, db.Create(&models.App{AppID: "app-card-permanent", UserID: "owner-card", Name: "Owned App"}).Error)
	require.NoError(t, db.Create(&models.Card{CardID: "card-permanent", AppID: "app-card-permanent", Code: "PERMANENT-CARD", Type: models.ProductTypeTime, UsageType: models.CardUsageRecharge, TimeValue: 60, Status: models.CardStatusUnused}).Error)

	resp := invokeJSONHandler(t, UpdateCard, http.MethodPut, "/api/v1/license/cards/card-permanent", map[string]any{
		"is_permanent": true,
		"time_value":   60,
	}, withCardAPIUser("owner-card", gin.Param{Key: "id", Value: "card-permanent"}))
	require.Equal(t, http.StatusOK, resp.Code)

	var stored models.Card
	require.NoError(t, db.Where("card_id = ?", "card-permanent").First(&stored).Error)
	require.True(t, stored.IsPermanent)
	require.Zero(t, stored.TimeValue)
}

type failingAPICardRandomReader struct{}

func (failingAPICardRandomReader) Read(_ []byte) (int, error) {
	return 0, io.ErrUnexpectedEOF
}

func TestGenerateCardsAPIFailsWhenRandomSourceFails(t *testing.T) {
	db := setupCardAPITestEnv(t)
	require.NoError(t, db.Create(&models.App{AppID: "app-card-owned", UserID: "owner-card", Name: "Owned App"}).Error)

	oldGenerate := generateAdminCardCode
	generateAdminCardCode = func(string) (string, error) {
		_, err := failingAPICardRandomReader{}.Read(nil)
		return "", err
	}
	t.Cleanup(func() {
		generateAdminCardCode = oldGenerate
	})

	resp := invokeJSONHandler(t, GenerateCards, http.MethodPost, "/api/v1/license/cards/generate", map[string]any{
		"app_id": "app-card-owned",
		"type":   "month",
		"count":  2,
	}, withCardAPIUser("owner-card"))

	require.Equal(t, http.StatusInternalServerError, resp.Code)

	var body map[string]string
	require.NoError(t, json.Unmarshal(resp.Body.Bytes(), &body))
	require.Equal(t, "生成卡密失败，请稍后再试", body["error"])

	var count int64
	require.NoError(t, db.Model(&models.Card{}).Count(&count).Error)
	require.Zero(t, count)
}
