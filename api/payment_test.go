/******************************************************************************
 *  File: api/payment_test.go
 *  Description: Unit tests for payment module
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
	"errors"
	"net/http"
	"net/http/httptest"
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

type paymentRoundTripperFunc func(*http.Request) (*http.Response, error)

func (f paymentRoundTripperFunc) RoundTrip(req *http.Request) (*http.Response, error) {
	return f(req)
}

func setupPaymentAPITestEnv(t *testing.T) *gorm.DB {
	t.Helper()

	gin.SetMode(gin.TestMode)
	oldDB := core.DB
	oldConfig := config.ConfigData

	config.ConfigData = config.DefaultConfig()
	require.NoError(t, kit.InitLogger("", "error", false))

	db, err := gorm.Open(sqlite.Open("file:"+t.Name()+"?mode=memory&cache=shared"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&models.App{}, &models.PaymentChannel{}, &models.Promotion{}, &models.Order{}, &models.PaymentChannelReconciliationCase{}, &models.OperationLog{}))
	core.DB = db

	t.Cleanup(func() {
		if sqlDB, err := db.DB(); err == nil {
			_ = sqlDB.Close()
		}
		core.DB = oldDB
		config.ConfigData = oldConfig
	})

	return db
}

func withPaymentAPIUser(userID string, params ...gin.Param) func(*gin.Context, *http.Request) {
	return func(c *gin.Context, _ *http.Request) {
		c.Set("user_id", userID)
		c.Params = params
	}
}

func TestCreateAndListPaymentChannelsUsesCurrentUserScope(t *testing.T) {
	db := setupPaymentAPITestEnv(t)
	require.NoError(t, db.Create(&models.PaymentChannel{
		ID:        "channel-other",
		UserID:    "owner-other",
		Name:      "Other Channel",
		Code:      "card",
		Type:      "card",
		Status:    models.PaymentChannelStatusActive,
		SortOrder: 1,
	}).Error)

	createResp := invokeJSONHandler(t, CreatePaymentChannel, http.MethodPost, "/api/v1/payment/channels", map[string]any{
		"name":       "Manual Channel",
		"code":       "manual",
		"type":       "offline",
		"sort_order": 3,
	}, withPaymentAPIUser("owner-payment"))
	require.Equal(t, http.StatusOK, createResp.Code)

	created := decodeJSONBody(t, createResp)
	require.NotEmpty(t, created["id"])
	require.Equal(t, "owner-payment", created["user_id"])
	require.Equal(t, models.PaymentChannelStatusActive, created["status"])

	listResp := invokeJSONHandler(t, GetPaymentChannels, http.MethodGet, "/api/v1/payment/channels?status=active&type=offline", nil, withPaymentAPIUser("owner-payment"))
	require.Equal(t, http.StatusOK, listResp.Code)

	list := decodeJSONBody(t, listResp)
	require.Equal(t, float64(1), list["total"])
	items := list["items"].([]any)
	require.Len(t, items, 1)
	item := items[0].(map[string]any)
	require.Equal(t, "Manual Channel", item["name"])
	require.Equal(t, "owner-payment", item["user_id"])
}

func TestPaymentChannelReconciliationAPIEnforcesOwnershipAndAuditsResolution(t *testing.T) {
	db := setupPaymentAPITestEnv(t)
	require.NoError(t, db.Session(&gorm.Session{SkipHooks: true}).Create(&[]models.App{
		{AppID: "app-reconcile-owned", UserID: "owner-payment", Name: "Owned App"},
		{AppID: "app-reconcile-other", UserID: "owner-other", Name: "Other App"},
	}).Error)
	require.NoError(t, db.Create(&models.PaymentChannel{
		ID:     "channel-reconcile-owned",
		UserID: "owner-payment",
		Name:   "Owned Channel",
		Code:   "alipay",
		Type:   "online",
		Status: models.PaymentChannelStatusActive,
	}).Error)
	require.NoError(t, db.Create(&models.Order{
		OrderID:       "order-reconcile-api",
		OrderNo:       "ORDER-RECONCILE-API",
		AppID:         "app-reconcile-owned",
		PaymentMethod: "alipay",
		Status:        models.OrderStatusPaid,
	}).Error)
	require.NoError(t, db.Create(&models.PaymentChannelReconciliationCase{
		CaseID:        "case-reconcile-api",
		OrderID:       "order-reconcile-api",
		OrderNo:       "ORDER-RECONCILE-API",
		AppID:         "app-reconcile-owned",
		PaymentMethod: "alipay",
		Reason:        "ambiguous",
		Status:        models.PaymentChannelReconciliationStatusPending,
	}).Error)

	listResp := invokeJSONHandler(t, GetPaymentChannelReconciliationCases, http.MethodGet, "/api/v1/payment/channels/reconciliation-cases?app_id=app-reconcile-owned", nil,
		withPaymentAPIUser("owner-payment"))
	require.Equal(t, http.StatusOK, listResp.Code)
	items := decodeJSONBody(t, listResp)["items"].([]any)
	require.Len(t, items, 1)

	forbiddenListResp := invokeJSONHandler(t, GetPaymentChannelReconciliationCases, http.MethodGet, "/api/v1/payment/channels/reconciliation-cases?app_id=app-reconcile-owned", nil,
		withPaymentAPIUser("owner-other"))
	require.Equal(t, http.StatusForbidden, forbiddenListResp.Code)

	forbiddenResolveResp := invokeJSONHandler(t, ResolvePaymentChannelReconciliationCase, http.MethodPost, "/api/v1/payment/channels/reconciliation-cases/resolve", map[string]any{
		"order_id":   "order-reconcile-api",
		"channel_id": "channel-reconcile-owned",
	}, withPaymentAPIUser("owner-other"))
	require.Equal(t, http.StatusNotFound, forbiddenResolveResp.Code)

	resolveResp := invokeJSONHandler(t, ResolvePaymentChannelReconciliationCase, http.MethodPost, "/api/v1/payment/channels/reconciliation-cases/resolve", map[string]any{
		"order_id":   "order-reconcile-api",
		"channel_id": "channel-reconcile-owned",
	}, withPaymentAPIUser("owner-payment"))
	require.Equal(t, http.StatusOK, resolveResp.Code)
	require.Equal(t, "对账成功", decodeJSONBody(t, resolveResp)["message"])

	var order models.Order
	require.NoError(t, db.First(&order, "order_id = ?", "order-reconcile-api").Error)
	require.NotNil(t, order.PaymentChannelID)
	require.Equal(t, "channel-reconcile-owned", *order.PaymentChannelID)
	var reconciliationCase models.PaymentChannelReconciliationCase
	require.NoError(t, db.First(&reconciliationCase, "case_id = ?", "case-reconcile-api").Error)
	require.Equal(t, models.PaymentChannelReconciliationStatusResolved, reconciliationCase.Status)
	require.NotNil(t, reconciliationCase.ResolvedBy)
	require.Equal(t, "owner-payment", *reconciliationCase.ResolvedBy)

	var audit models.OperationLog
	require.NoError(t, db.Where("module = ? AND action = ? AND target_id = ? AND success = ?", "payment_channel", "reconcile", "order-reconcile-api", true).First(&audit).Error)
	require.Equal(t, "app-reconcile-owned", audit.AppID)
	require.Equal(t, "owner-payment", audit.UserID)

	listAfterResolveResp := invokeJSONHandler(t, GetPaymentChannelReconciliationCases, http.MethodGet, "/api/v1/payment/channels/reconciliation-cases?app_id=app-reconcile-owned", nil,
		withPaymentAPIUser("owner-payment"))
	require.Equal(t, http.StatusOK, listAfterResolveResp.Code)
	require.Empty(t, decodeJSONBody(t, listAfterResolveResp)["items"])
}

func TestPaymentChannelAPIResponsesRedactConfiguredSecrets(t *testing.T) {
	db := setupPaymentAPITestEnv(t)
	const existingConfig = `{"api_key":"api-key-existing","private_key":"private-key-existing","callback_token":"token-existing","credentials":{"api_key":"api-key-nested","access_token":"token-nested"},"credential_sets":[{"api_key":"api-key-array","access_token":"token-array"}],"merchant_id":"merchant-existing"}`
	require.NoError(t, db.Create(&models.PaymentChannel{
		ID:     "channel-redacted",
		UserID: "owner-payment",
		Name:   "Redacted Channel",
		Code:   "stripe",
		Type:   "online",
		Status: models.PaymentChannelStatusActive,
		Config: existingConfig,
	}).Error)
	require.NoError(t, db.Create(&models.PaymentChannel{
		ID:     "channel-invalid-redacted",
		UserID: "owner-payment",
		Name:   "Invalid Config Channel",
		Code:   "manual",
		Type:   "offline",
		Status: models.PaymentChannelStatusActive,
		Config: "raw-config-should-not-leak",
	}).Error)

	listResp := invokeJSONHandler(t, GetPaymentChannels, http.MethodGet, "/api/v1/payment/channels", nil, withPaymentAPIUser("owner-payment"))
	require.Equal(t, http.StatusOK, listResp.Code)
	assertPaymentChannelResponseDoesNotContainSecrets(t, listResp.Body.String(), "api-key-existing", "private-key-existing", "token-existing", "api-key-nested", "token-nested", "api-key-array", "token-array", "raw-config-should-not-leak")

	getResp := invokeJSONHandler(t, GetPaymentChannel, http.MethodGet, "/api/v1/payment/channels/channel-redacted", nil, withPaymentAPIUser("owner-payment", gin.Param{Key: "id", Value: "channel-redacted"}))
	require.Equal(t, http.StatusOK, getResp.Code)
	assertPaymentChannelResponseDoesNotContainSecrets(t, getResp.Body.String(), "api-key-existing", "private-key-existing", "token-existing", "api-key-nested", "token-nested", "api-key-array", "token-array")

	invalidConfigResp := invokeJSONHandler(t, GetPaymentChannel, http.MethodGet, "/api/v1/payment/channels/channel-invalid-redacted", nil, withPaymentAPIUser("owner-payment", gin.Param{Key: "id", Value: "channel-invalid-redacted"}))
	require.Equal(t, http.StatusOK, invalidConfigResp.Code)
	invalidConfigBody := decodeJSONBody(t, invalidConfigResp)
	require.Equal(t, "{}", invalidConfigBody["config"])

	createResp := invokeJSONHandler(t, CreatePaymentChannel, http.MethodPost, "/api/v1/payment/channels", map[string]any{
		"name":   "Created Channel",
		"code":   "stripe",
		"type":   "online",
		"config": `{"api_key":"api-key-created","private_key":"private-key-created","callback_token":"token-created","credentials":{"api_key":"api-key-created-nested","access_token":"token-created-nested"},"credential_sets":[{"api_key":"api-key-created-array","access_token":"token-created-array"}]}`,
	}, withPaymentAPIUser("owner-payment"))
	require.Equal(t, http.StatusOK, createResp.Code)
	assertPaymentChannelResponseDoesNotContainSecrets(t, createResp.Body.String(), "api-key-created", "private-key-created", "token-created", "api-key-created-nested", "token-created-nested", "api-key-created-array", "token-created-array")

	updateResp := invokeJSONHandler(t, UpdatePaymentChannel, http.MethodPut, "/api/v1/payment/channels/channel-redacted", map[string]any{
		"config": `{"api_key":"api-key-updated","private_key":"private-key-updated","callback_token":"token-updated","credentials":{"api_key":"api-key-updated-nested","access_token":"token-updated-nested"},"credential_sets":[{"api_key":"api-key-updated-array","access_token":"token-updated-array"}],"merchant_id":"merchant-updated"}`,
	}, withPaymentAPIUser("owner-payment", gin.Param{Key: "id", Value: "channel-redacted"}))
	require.Equal(t, http.StatusOK, updateResp.Code)
	assertPaymentChannelResponseDoesNotContainSecrets(t, updateResp.Body.String(), "api-key-updated", "private-key-updated", "token-updated", "api-key-updated-nested", "token-updated-nested", "api-key-updated-array", "token-updated-array")

	var stored models.PaymentChannel
	require.NoError(t, db.Where("id = ?", "channel-redacted").First(&stored).Error)
	require.Contains(t, stored.Config, "api-key-updated")
	require.Contains(t, stored.Config, "private-key-updated")
	require.Contains(t, stored.Config, "token-updated")
	require.Contains(t, stored.Config, "api-key-updated-nested")
	require.Contains(t, stored.Config, "token-updated-nested")
	require.Contains(t, stored.Config, "api-key-updated-array")
	require.Contains(t, stored.Config, "token-updated-array")
}

func assertPaymentChannelResponseDoesNotContainSecrets(t *testing.T, response string, secrets ...string) {
	t.Helper()
	for _, secret := range secrets {
		require.NotContains(t, response, secret)
	}
}

func TestDeletePaymentChannelRemovesItFromAPIResults(t *testing.T) {
	db := setupPaymentAPITestEnv(t)
	require.NoError(t, db.Create(&models.PaymentChannel{
		ID:     "channel-delete",
		UserID: "owner-payment",
		Name:   "Delete Me",
		Code:   "card",
		Type:   "card",
		Status: models.PaymentChannelStatusActive,
	}).Error)

	deleteResp := invokeJSONHandler(t, DeletePaymentChannel, http.MethodDelete, "/api/v1/payment/channels/channel-delete", nil, withPaymentAPIUser("owner-payment", gin.Param{Key: "id", Value: "channel-delete"}))
	require.Equal(t, http.StatusOK, deleteResp.Code)
	require.Equal(t, "删除成功", decodeJSONBody(t, deleteResp)["message"])

	getResp := invokeJSONHandler(t, GetPaymentChannel, http.MethodGet, "/api/v1/payment/channels/channel-delete", nil, withPaymentAPIUser("owner-payment", gin.Param{Key: "id", Value: "channel-delete"}))
	require.Equal(t, http.StatusNotFound, getResp.Code)

	listResp := invokeJSONHandler(t, GetPaymentChannels, http.MethodGet, "/api/v1/payment/channels", nil, withPaymentAPIUser("owner-payment"))
	require.Equal(t, http.StatusOK, listResp.Code)
	body := decodeJSONBody(t, listResp)
	require.Equal(t, float64(0), body["total"])
	require.Empty(t, body["items"])
}

func TestPaymentChannelAPIMutationsRejectOtherOwnerChannels(t *testing.T) {
	db := setupPaymentAPITestEnv(t)
	require.NoError(t, db.Create(&models.PaymentChannel{
		ID:     "channel-other-owner",
		UserID: "owner-other",
		Name:   "Other Owner Channel",
		Code:   "card",
		Type:   "card",
		Status: models.PaymentChannelStatusActive,
	}).Error)

	getResp := invokeJSONHandler(t, GetPaymentChannel, http.MethodGet, "/api/v1/payment/channels/channel-other-owner", nil, withPaymentAPIUser("owner-payment", gin.Param{Key: "id", Value: "channel-other-owner"}))
	require.Equal(t, http.StatusNotFound, getResp.Code)

	updateResp := invokeJSONHandler(t, UpdatePaymentChannel, http.MethodPut, "/api/v1/payment/channels/channel-other-owner", map[string]any{
		"name": "Mutated",
	}, withPaymentAPIUser("owner-payment", gin.Param{Key: "id", Value: "channel-other-owner"}))
	require.Equal(t, http.StatusNotFound, updateResp.Code)

	deleteResp := invokeJSONHandler(t, DeletePaymentChannel, http.MethodDelete, "/api/v1/payment/channels/channel-other-owner", nil, withPaymentAPIUser("owner-payment", gin.Param{Key: "id", Value: "channel-other-owner"}))
	require.Equal(t, http.StatusNotFound, deleteResp.Code)

	var stored models.PaymentChannel
	require.NoError(t, db.Where("id = ?", "channel-other-owner").First(&stored).Error)
	require.Equal(t, "Other Owner Channel", stored.Name)
}

func TestSortPaymentChannelsDoesNotMoveOtherUsersChannels(t *testing.T) {
	db := setupPaymentAPITestEnv(t)
	require.NoError(t, db.Create(&[]models.PaymentChannel{
		{ID: "channel-owned-1", UserID: "owner-payment", Name: "One", Code: "card", Type: "card", Status: models.PaymentChannelStatusActive, SortOrder: 1},
		{ID: "channel-owned-2", UserID: "owner-payment", Name: "Two", Code: "manual", Type: "offline", Status: models.PaymentChannelStatusActive, SortOrder: 2},
		{ID: "channel-other", UserID: "owner-other", Name: "Other", Code: "card", Type: "card", Status: models.PaymentChannelStatusActive, SortOrder: 7},
	}).Error)

	resp := invokeJSONHandler(t, SortPaymentChannels, http.MethodPost, "/api/v1/payment/channels/sort", map[string]any{
		"orders": []map[string]any{
			{"id": "channel-owned-1", "sort_order": 20},
			{"id": "channel-owned-2", "sort_order": 10},
			{"id": "channel-other", "sort_order": 99},
		},
	}, withPaymentAPIUser("owner-payment"))
	require.Equal(t, http.StatusOK, resp.Code)

	var ownedOne, ownedTwo, other models.PaymentChannel
	require.NoError(t, db.Where("id = ?", "channel-owned-1").First(&ownedOne).Error)
	require.NoError(t, db.Where("id = ?", "channel-owned-2").First(&ownedTwo).Error)
	require.NoError(t, db.Where("id = ?", "channel-other").First(&other).Error)
	require.Equal(t, 20, ownedOne.SortOrder)
	require.Equal(t, 10, ownedTwo.SortOrder)
	require.Equal(t, 7, other.SortOrder)
}

func TestTestPaymentChannelHandlesLocalAndInvalidConfigurations(t *testing.T) {
	db := setupPaymentAPITestEnv(t)
	called := false
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		called = true
		w.WriteHeader(http.StatusOK)
	}))
	t.Cleanup(server.Close)
	require.NoError(t, db.Create(&[]models.PaymentChannel{
		{ID: "channel-card", UserID: "owner-payment", Name: "Card", Code: "card", Type: "card", Status: models.PaymentChannelStatusActive, Config: `{}`},
		{ID: "channel-invalid", UserID: "owner-payment", Name: "Invalid", Code: "manual", Type: "offline", Status: models.PaymentChannelStatusActive, Config: `{bad-json`},
		{ID: "channel-unsafe-api", UserID: "owner-payment", Name: "Unsafe API", Code: "custom", Type: "online", Status: models.PaymentChannelStatusActive, Config: `{"api_url":"` + server.URL + `"}`},
	}).Error)

	cardResp := invokeJSONHandler(t, TestPaymentChannel, http.MethodPost, "/api/v1/payment/channels/channel-card/test", nil, withPaymentAPIUser("owner-payment", gin.Param{Key: "id", Value: "channel-card"}))
	require.Equal(t, http.StatusOK, cardResp.Code)
	cardBody := decodeJSONBody(t, cardResp)
	require.Equal(t, true, cardBody["success"])
	require.Equal(t, "卡密支付无需外部连接", cardBody["message"])

	invalidResp := invokeJSONHandler(t, TestPaymentChannel, http.MethodPost, "/api/v1/payment/channels/channel-invalid/test", nil, withPaymentAPIUser("owner-payment", gin.Param{Key: "id", Value: "channel-invalid"}))
	require.Equal(t, http.StatusOK, invalidResp.Code)
	invalidBody := decodeJSONBody(t, invalidResp)
	require.Equal(t, false, invalidBody["success"])
	require.Equal(t, "配置格式错误", invalidBody["message"])

	unsafeResp := invokeJSONHandler(t, TestPaymentChannel, http.MethodPost, "/api/v1/payment/channels/channel-unsafe-api/test", nil, withPaymentAPIUser("owner-payment", gin.Param{Key: "id", Value: "channel-unsafe-api"}))
	require.Equal(t, http.StatusOK, unsafeResp.Code)
	unsafeBody := decodeJSONBody(t, unsafeResp)
	require.Equal(t, false, unsafeBody["success"])
	require.Contains(t, unsafeBody["message"], "API 地址不允许访问")
	require.False(t, called, "unsafe local API URL must be rejected before outbound request")
}

func TestPaymentChannelConnectionRejectsProviderHTTPFailures(t *testing.T) {
	oldTransport := http.DefaultTransport
	t.Cleanup(func() { http.DefaultTransport = oldTransport })

	for _, provider := range []struct {
		code   string
		config map[string]interface{}
	}{
		{code: "wechat", config: map[string]interface{}{"mch_id": "merchant"}},
		{code: "paypal", config: map[string]interface{}{"client_id": "client"}},
		{code: "stripe", config: map[string]interface{}{"api_key": "secret"}},
	} {
		t.Run(provider.code, func(t *testing.T) {
			http.DefaultTransport = paymentRoundTripperFunc(func(req *http.Request) (*http.Response, error) {
				return &http.Response{StatusCode: http.StatusUnauthorized, Body: http.NoBody, Header: make(http.Header), Request: req}, nil
			})

			success, message := testPaymentChannelConnection(provider.code, provider.config)
			require.False(t, success)
			require.Equal(t, "网关响应异常: 401", message)
		})
	}
}

func TestCheckChannelHealthRejectsUnpersistedResult(t *testing.T) {
	db := setupPaymentAPITestEnv(t)
	require.NoError(t, db.Create(&models.PaymentChannel{
		ID:     "channel-health-write-failure",
		UserID: "owner-payment",
		Name:   "Card Health",
		Code:   "card",
		Type:   "card",
		Status: models.PaymentChannelStatusActive,
	}).Error)
	require.NoError(t, db.Callback().Update().Before("gorm:update").Register("fail_api_health_status_write", func(tx *gorm.DB) {
		if tx.Statement.Table == "payment_channels" {
			_ = tx.AddError(errors.New("health status write failed"))
		}
	}))

	response := invokeJSONHandler(t, CheckChannelHealth, http.MethodPost, "/api/v1/payment/channels/channel-health-write-failure/health", nil,
		withPaymentAPIUser("owner-payment", gin.Param{Key: "id", Value: "channel-health-write-failure"}))
	require.Equal(t, http.StatusInternalServerError, response.Code)

	var successfulAudits int64
	require.NoError(t, db.Model(&models.OperationLog{}).Where("module = ? AND action = ? AND success = ?", "payment_channel", "health_check", true).Count(&successfulAudits).Error)
	require.Zero(t, successfulAudits)
}

func TestPaymentConfigValueSupportsFrontendAliases(t *testing.T) {
	config := map[string]interface{}{"wechat_mch_id": "mch-1", "alipay_app_id": "ali-1"}
	require.Equal(t, "mch-1", paymentConfigValue(config, "mch_id", "wechat_mch_id"))
	require.Equal(t, "ali-1", paymentConfigValue(config, "app_id", "alipay_app_id"))
}

func TestPromotionAPICreateUpdateStatusAndDelete(t *testing.T) {
	db := setupPaymentAPITestEnv(t)
	require.NoError(t, db.Session(&gorm.Session{SkipHooks: true}).Create(&models.App{
		AppID:  "app-promo",
		UserID: "owner-payment",
		Name:   "Promotion App",
	}).Error)

	createResp := invokeJSONHandler(t, CreatePromotion, http.MethodPost, "/api/v1/promotions", map[string]any{
		"app_id":         "app-promo",
		"name":           "Launch Promo",
		"type":           models.PromotionTypeDiscount,
		"discount_type":  "percent",
		"discount_value": 15,
		"start_at":       "2026-05-15",
		"end_at":         "2026-05-30T23:59:59Z",
	}, withPaymentAPIUser("owner-payment"))
	require.Equal(t, http.StatusOK, createResp.Code)
	created := decodeJSONBody(t, createResp)
	promotionID := created["channel_id"].(string)
	require.NotEmpty(t, promotionID)
	require.Equal(t, models.PromotionStatusDraft, created["status"])

	updateResp := invokeJSONHandler(t, UpdatePromotion, http.MethodPut, "/api/v1/promotions/"+promotionID, map[string]any{
		"name":     "Launch Promo Updated",
		"start_at": nil,
	}, withPaymentAPIUser("owner-payment", gin.Param{Key: "id", Value: promotionID}))
	require.Equal(t, http.StatusOK, updateResp.Code)
	require.Equal(t, "Launch Promo Updated", decodeJSONBody(t, updateResp)["name"])

	statusResp := invokeJSONHandler(t, UpdatePromotionStatus, http.MethodPost, "/api/v1/promotions/"+promotionID+"/status", map[string]any{
		"status": models.PromotionStatusActive,
	}, withPaymentAPIUser("owner-payment", gin.Param{Key: "id", Value: promotionID}))
	require.Equal(t, http.StatusOK, statusResp.Code)

	deleteResp := invokeJSONHandler(t, DeletePromotion, http.MethodDelete, "/api/v1/promotions/"+promotionID, nil, withPaymentAPIUser("owner-payment", gin.Param{Key: "id", Value: promotionID}))
	require.Equal(t, http.StatusOK, deleteResp.Code)

	var remaining int64
	require.NoError(t, db.Model(&models.Promotion{}).Where("user_id = ?", "owner-payment").Count(&remaining).Error)
	require.Equal(t, int64(0), remaining)
}

func TestPromotionAPIRejectsInvalidInvariants(t *testing.T) {
	for _, test := range []struct {
		name string
		body map[string]any
	}{
		{name: "unsupported status", body: map[string]any{"name": "Invalid", "type": models.PromotionTypeDiscount, "status": "active-nowhere"}},
		{name: "unsupported type", body: map[string]any{"name": "Invalid", "type": "unsupported"}},
		{name: "percent over one hundred", body: map[string]any{"name": "Invalid", "type": models.PromotionTypeDiscount, "discount_type": "percent", "discount_value": 101}},
		{name: "negative usage limit", body: map[string]any{"name": "Invalid", "type": models.PromotionTypeDiscount, "max_usage_user": -1}},
		{name: "end before start", body: map[string]any{"name": "Invalid", "type": models.PromotionTypeDiscount, "start_at": "2026-08-02", "end_at": "2026-08-01"}},
	} {
		t.Run(test.name, func(t *testing.T) {
			db := setupPaymentAPITestEnv(t)
			response := invokeJSONHandler(t, CreatePromotion, http.MethodPost, "/api/v1/promotions", test.body, withPaymentAPIUser("owner-payment"))
			require.Equal(t, http.StatusBadRequest, response.Code)
			var count int64
			require.NoError(t, db.Model(&models.Promotion{}).Count(&count).Error)
			require.Zero(t, count)
		})
	}

	db := setupPaymentAPITestEnv(t)
	promotion := models.Promotion{ChannelID: "promotion-invalid-update", UserID: "owner-payment", Name: "Valid", Type: models.PromotionTypeDiscount, Status: models.PromotionStatusDraft}
	require.NoError(t, db.Create(&promotion).Error)
	response := invokeJSONHandler(t, UpdatePromotion, http.MethodPut, "/api/v1/promotions/"+promotion.ChannelID, map[string]any{"status": "active-nowhere"}, withPaymentAPIUser("owner-payment", gin.Param{Key: "id", Value: promotion.ChannelID}))
	require.Equal(t, http.StatusBadRequest, response.Code)
	var stored models.Promotion
	require.NoError(t, db.First(&stored, "channel_id = ?", promotion.ChannelID).Error)
	require.Equal(t, models.PromotionStatusDraft, stored.Status)
}

func TestFUL008CreatePromotionEnforcesApplicationOwnership(t *testing.T) {
	t.Run("rejects cross-application creation without successful writes", func(t *testing.T) {
		db := setupPaymentAPITestEnv(t)
		require.NoError(t, db.Session(&gorm.Session{SkipHooks: true}).Create(&[]models.App{
			{AppID: "app-ful008-owned", UserID: "owner-payment", Name: "Owned App", Status: "active", PromotionEnabled: true},
			{AppID: "app-ful008-other", UserID: "owner-other", Name: "Other App", Status: "active", PromotionEnabled: true},
		}).Error)

		response := invokeJSONHandler(t, CreatePromotion, http.MethodPost, "/api/v1/promotions", map[string]any{
			"app_id":         "app-ful008-other",
			"name":           "Cross Application Promotion",
			"type":           models.PromotionTypeDiscount,
			"discount_type":  "percent",
			"discount_value": 15,
		}, withPaymentAPIUser("owner-payment"))
		require.Equal(t, http.StatusForbidden, response.Code)

		var promotionCount, successfulAuditCount int64
		require.NoError(t, db.Model(&models.Promotion{}).Count(&promotionCount).Error)
		require.NoError(t, db.Model(&models.OperationLog{}).Where("success = ?", true).Count(&successfulAuditCount).Error)
		require.Equal(t, int64(0), promotionCount)
		require.Equal(t, int64(0), successfulAuditCount)

		var ownedApp, otherApp models.App
		require.NoError(t, db.Session(&gorm.Session{SkipHooks: true}).Where("app_id = ?", "app-ful008-owned").First(&ownedApp).Error)
		require.NoError(t, db.Session(&gorm.Session{SkipHooks: true}).Where("app_id = ?", "app-ful008-other").First(&otherApp).Error)
		require.Equal(t, "app-ful008-owned", ownedApp.AppID)
		require.Equal(t, "owner-payment", ownedApp.UserID)
		require.Equal(t, "Owned App", ownedApp.Name)
		require.Equal(t, "active", ownedApp.Status)
		require.True(t, ownedApp.PromotionEnabled)
		require.Equal(t, "app-ful008-other", otherApp.AppID)
		require.Equal(t, "owner-other", otherApp.UserID)
		require.Equal(t, "Other App", otherApp.Name)
		require.Equal(t, "active", otherApp.Status)
		require.True(t, otherApp.PromotionEnabled)
	})

	t.Run("preserves date validation before application ownership rejection", func(t *testing.T) {
		db := setupPaymentAPITestEnv(t)
		require.NoError(t, db.Session(&gorm.Session{SkipHooks: true}).Create(&[]models.App{
			{AppID: "app-ful008-date-owned", UserID: "owner-payment", Name: "Owned App"},
			{AppID: "app-ful008-date-other", UserID: "owner-other", Name: "Other App"},
		}).Error)

		response := invokeJSONHandler(t, CreatePromotion, http.MethodPost, "/api/v1/promotions", map[string]any{
			"app_id":         "app-ful008-date-other",
			"name":           "Invalid Date Promotion",
			"type":           models.PromotionTypeDiscount,
			"discount_type":  "percent",
			"discount_value": 15,
			"start_at":       "2026-05-15",
			"end_at":         "invalid-end-date",
		}, withPaymentAPIUser("owner-payment"))
		require.Equal(t, http.StatusBadRequest, response.Code)
		require.Equal(t, "结束时间格式错误", decodeJSONBody(t, response)["error"])

		var promotionCount, successfulAuditCount int64
		require.NoError(t, db.Model(&models.Promotion{}).Count(&promotionCount).Error)
		require.NoError(t, db.Model(&models.OperationLog{}).Where("success = ?", true).Count(&successfulAuditCount).Error)
		require.Equal(t, int64(0), promotionCount)
		require.Equal(t, int64(0), successfulAuditCount)
	})

	t.Run("preserves global promotion creation and successful audit", func(t *testing.T) {
		db := setupPaymentAPITestEnv(t)

		response := invokeJSONHandler(t, CreatePromotion, http.MethodPost, "/api/v1/promotions", map[string]any{
			"name":           "Global Promotion",
			"type":           models.PromotionTypeDiscount,
			"discount_type":  "percent",
			"discount_value": 15,
		}, withPaymentAPIUser("owner-payment"))
		require.Equal(t, http.StatusOK, response.Code)

		var promotions []models.Promotion
		require.NoError(t, db.Find(&promotions).Error)
		require.Len(t, promotions, 1)
		require.Equal(t, "owner-payment", promotions[0].UserID)
		require.Empty(t, promotions[0].AppID)

		var successfulAudits []models.OperationLog
		require.NoError(t, db.Where("success = ?", true).Find(&successfulAudits).Error)
		require.Len(t, successfulAudits, 1)
		require.Equal(t, "promotion", successfulAudits[0].Module)
		require.Equal(t, "create", successfulAudits[0].Action)
		require.Empty(t, successfulAudits[0].AppID)
	})

	t.Run("creates promotion for owned application and records successful audit", func(t *testing.T) {
		db := setupPaymentAPITestEnv(t)
		require.NoError(t, db.Session(&gorm.Session{SkipHooks: true}).Create(&models.App{
			AppID:  "app-ful008-owned",
			UserID: "owner-payment",
			Name:   "Owned App",
		}).Error)

		response := invokeJSONHandler(t, CreatePromotion, http.MethodPost, "/api/v1/promotions", map[string]any{
			"app_id":         "app-ful008-owned",
			"name":           "Owned Application Promotion",
			"type":           models.PromotionTypeDiscount,
			"discount_type":  "percent",
			"discount_value": 15,
		}, withPaymentAPIUser("owner-payment"))
		require.Equal(t, http.StatusOK, response.Code)

		var promotions []models.Promotion
		require.NoError(t, db.Find(&promotions).Error)
		require.Len(t, promotions, 1)
		require.Equal(t, "owner-payment", promotions[0].UserID)
		require.Equal(t, "app-ful008-owned", promotions[0].AppID)

		var successfulAudits []models.OperationLog
		require.NoError(t, db.Where("success = ?", true).Find(&successfulAudits).Error)
		require.Len(t, successfulAudits, 1)
		require.Equal(t, "promotion", successfulAudits[0].Module)
		require.Equal(t, "create", successfulAudits[0].Action)
		require.Equal(t, "app-ful008-owned", successfulAudits[0].AppID)
	})
}

func TestGetPaymentChannelCertStatusReportsWxpayCertificateValidity(t *testing.T) {
	db := setupPaymentAPITestEnv(t)
	expireAt := time.Now().Add(48 * time.Hour).UTC()
	require.NoError(t, db.Create(&models.PaymentChannel{
		ID:     "channel-wxpay",
		UserID: "owner-payment",
		Name:   "Wxpay",
		Code:   "wxpay",
		Type:   "online",
		Status: models.PaymentChannelStatusActive,
		Config: `{"platform_certs":[{"serial_no":"serial-1","expire_at":"` + expireAt.Format(time.RFC3339) + `","downloaded_at":"2026-05-15T00:00:00Z"}]}`,
	}).Error)

	resp := invokeJSONHandler(t, GetPaymentChannelCertStatus, http.MethodGet, "/api/v1/payment/channels/channel-wxpay/certs", nil, withPaymentAPIUser("owner-payment", gin.Param{Key: "id", Value: "channel-wxpay"}))
	require.Equal(t, http.StatusOK, resp.Code)

	body := decodeJSONBody(t, resp)
	require.Equal(t, "channel-wxpay", body["channel_id"])
	require.Equal(t, true, body["has_valid_cert"])
	certs := body["certs"].([]any)
	require.Len(t, certs, 1)
	require.Equal(t, "serial-1", certs[0].(map[string]any)["serial_no"])
}

func TestRefreshPaymentChannelCertExecutesRefreshBeforeSuccessAudit(t *testing.T) {
	t.Run("records success only after refresh completes", func(t *testing.T) {
		db := setupPaymentAPITestEnv(t)
		require.NoError(t, db.Create(&models.PaymentChannel{
			ID: "channel-refresh-success", UserID: "owner-payment", Name: "Refresh Success", Code: "wxpay", Type: "online", Status: models.PaymentChannelStatusActive,
		}).Error)
		previousRefresh := refreshPaymentChannelCert
		called := ""
		refreshPaymentChannelCert = func(channelID string) error {
			called = channelID
			return nil
		}
		t.Cleanup(func() { refreshPaymentChannelCert = previousRefresh })

		response := invokeJSONHandler(t, RefreshPaymentChannelCert, http.MethodPost, "/api/v1/payment/channels/channel-refresh-success/certs/refresh", nil, withPaymentAPIUser("owner-payment", gin.Param{Key: "id", Value: "channel-refresh-success"}))
		require.Equal(t, http.StatusOK, response.Code)
		require.Equal(t, "channel-refresh-success", called)
		require.Equal(t, "证书刷新成功", decodeJSONBody(t, response)["message"])
		var audits []models.OperationLog
		require.NoError(t, db.Where("module = ? AND action = ?", "payment_channel", "refresh_cert").Find(&audits).Error)
		require.Len(t, audits, 1)
		require.True(t, audits[0].Success)
	})

	t.Run("returns failure without success audit", func(t *testing.T) {
		db := setupPaymentAPITestEnv(t)
		require.NoError(t, db.Create(&models.PaymentChannel{
			ID: "channel-refresh-failure", UserID: "owner-payment", Name: "Refresh Failure", Code: "wxpay", Type: "online", Status: models.PaymentChannelStatusActive,
		}).Error)
		previousRefresh := refreshPaymentChannelCert
		refreshPaymentChannelCert = func(string) error { return errors.New("download failed") }
		t.Cleanup(func() { refreshPaymentChannelCert = previousRefresh })

		response := invokeJSONHandler(t, RefreshPaymentChannelCert, http.MethodPost, "/api/v1/payment/channels/channel-refresh-failure/certs/refresh", nil, withPaymentAPIUser("owner-payment", gin.Param{Key: "id", Value: "channel-refresh-failure"}))
		require.Equal(t, http.StatusInternalServerError, response.Code)
		require.Equal(t, "证书刷新失败", decodeJSONBody(t, response)["error"])
		var successCount, failureCount int64
		require.NoError(t, db.Model(&models.OperationLog{}).Where("module = ? AND action = ? AND success = ?", "payment_channel", "refresh_cert", true).Count(&successCount).Error)
		require.NoError(t, db.Model(&models.OperationLog{}).Where("module = ? AND action = ? AND success = ?", "payment_channel", "refresh_cert", false).Count(&failureCount).Error)
		require.Zero(t, successCount)
		require.EqualValues(t, 1, failureCount)
	})
}
