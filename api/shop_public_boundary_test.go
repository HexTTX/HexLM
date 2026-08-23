/******************************************************************************
 *  File: api/shop_public_boundary_test.go
 *  Description: Unit tests for shop_public_boundary module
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

func shopTestStringPtr(value string) *string { return &value }

func setupShopPublicBoundaryAPITestEnv(t *testing.T) *gorm.DB {
	t.Helper()

	gin.SetMode(gin.TestMode)
	oldDB := core.DB
	oldConfig := config.ConfigData
	oldLimiter := kit.CurrentRateLimiter()
	oldCheckoutLimiter := shopCheckoutRateLimiter
	oldGate := guestCardCheckoutV1Enabled

	config.ConfigData = config.DefaultConfig()
	require.NoError(t, kit.InitLogger("", "error", false))
	kit.SetGlobalRateLimiter(kit.NewDisabledRateLimiter())
	shopCheckoutRateLimiter = kit.NewDisabledRateLimiter()

	db, err := gorm.Open(sqlite.Open("file:"+strings.NewReplacer("/", "_", " ", "_").Replace(t.Name())+"?mode=memory&cache=shared"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(
		&models.App{},
		&models.ShopLink{},
		&models.Product{},
		&models.PaymentChannel{},
		&models.Promotion{},
		&models.PromotionUsage{},
		&models.Order{},
		&models.ShopOrderAccess{},
		&models.ShopOrderSession{},
		&models.PaymentLimitBucket{},
		&models.PaymentLimitReservation{},
	))
	core.DB = db
	guestCardCheckoutV1Enabled = true

	t.Cleanup(func() {
		if sqlDB, err := db.DB(); err == nil {
			_ = sqlDB.Close()
		}
		core.DB = oldDB
		config.ConfigData = oldConfig
		kit.SetGlobalRateLimiter(oldLimiter)
		shopCheckoutRateLimiter = oldCheckoutLimiter
		guestCardCheckoutV1Enabled = oldGate
	})

	return db
}

func TestShopPublicReadsRequireActiveMarketEnabledAppAndActiveRecords(t *testing.T) {
	db := setupShopPublicBoundaryAPITestEnv(t)
	require.NoError(t, db.Create(&[]models.App{
		{AppID: "shop-active", UserID: "owner-shop", Name: "Shop Active", Icon: "data:image/svg+xml;base64,shop-icon", Status: "active", MarketEnabled: true},
		{AppID: "shop-disabled", UserID: "owner-shop", Name: "Shop Disabled", Status: "active", MarketEnabled: false},
	}).Error)
	require.NoError(t, db.Create(&[]models.ShopLink{
		{AppID: "shop-active", OwnerType: models.ShopLinkOwnerAdmin, OwnerID: "owner-shop", Sequence: 1, RawKey: "shop-active-ad01", PublicCode: "shop-a001", Status: models.ShopLinkStatusActive},
		{AppID: "shop-disabled", OwnerType: models.ShopLinkOwnerAdmin, OwnerID: "owner-shop", Sequence: 1, RawKey: "shop-disabled-ad01", PublicCode: "shop-d001", Status: models.ShopLinkStatusActive},
	}).Error)
	require.NoError(t, db.Model(&models.App{}).Where("app_id = ?", "shop-disabled").Update("market_enabled", false).Error)
	require.NoError(t, db.Create(&[]models.Product{
		{ProductID: "product-visible", AppID: "shop-active", Name: "Visible", Type: models.ProductTypeTime, Price: 10, IsPermanent: true, Status: models.ProductStatusActive},
		{ProductID: "product-hidden", AppID: "shop-active", Name: "Hidden", Type: models.ProductTypeTime, Price: 20, Status: models.ProductStatusInactive},
	}).Error)
	require.NoError(t, db.Create(&[]models.PaymentChannel{
		{ID: "channel-visible", UserID: "owner-shop", Name: "Visible Channel", Code: "alipay", Type: "online", Status: models.PaymentChannelStatusActive, HealthStatus: "healthy", Config: `{"app_id":""}`},
		{ID: "channel-amount-inapplicable", UserID: "owner-shop", Name: "Too Small", Code: "wxpay", Type: "online", Status: models.PaymentChannelStatusActive, HealthStatus: "healthy", MaxAmount: 5, Config: `{"app_id":""}`},
		{ID: "channel-hidden", UserID: "owner-shop", Name: "Hidden Channel", Code: "manual", Type: "offline", Status: models.PaymentChannelStatusInactive, HealthStatus: "healthy"},
	}).Error)

	router := gin.New()
	RegisterShopRoutes(router)

	disabledResp := performJSONRequest(t, router, http.MethodGet, "/api/shop/products?shop_key=shop-d001", nil, nil)
	require.Equal(t, http.StatusNotFound, disabledResp.Code)

	productsResp := performJSONRequest(t, router, http.MethodGet, "/api/shop/products?shop_key=shop-a001", nil, nil)
	require.Equal(t, http.StatusOK, productsResp.Code)
	productsBody := decodeJSONBody(t, productsResp)
	require.Equal(t, "data:image/svg+xml;base64,shop-icon", productsBody["app_icon"])
	products := productsBody["products"].([]any)
	require.Len(t, products, 1)
	require.Equal(t, "product-visible", products[0].(map[string]any)["id"])
	require.Equal(t, true, products[0].(map[string]any)["is_permanent"])

	missingProductChannels := performJSONRequest(t, router, http.MethodPost, "/api/shop/channels", map[string]any{"shop_key": "shop-a001"}, nil)
	require.Equal(t, http.StatusBadRequest, missingProductChannels.Code)
	channelsResp := performJSONRequest(t, router, http.MethodPost, "/api/shop/channels", map[string]any{"shop_key": "shop-a001", "product_id": "product-visible"}, nil)
	require.Equal(t, http.StatusOK, channelsResp.Code)
	channelsBody := decodeJSONBody(t, channelsResp)
	channels := channelsBody["channels"].([]any)
	require.Len(t, channels, 1)
	require.Equal(t, "channel-visible", channels[0].(map[string]any)["id"])
}

func TestShopPublicPromotionSwitchHidesAndRejectsPromotionInputs(t *testing.T) {
	db := setupShopPublicBoundaryAPITestEnv(t)
	now := time.Now().UTC()
	startAt, endAt := now.Add(-time.Hour), now.Add(time.Hour)
	require.NoError(t, db.Create(&models.App{
		AppID: "shop-promotion-disabled", UserID: "owner-promotion-disabled", Name: "Promotion Disabled",
		Status: "active", MarketEnabled: true, PromotionEnabled: false,
	}).Error)
	require.NoError(t, db.Model(&models.App{}).Where("app_id = ?", "shop-promotion-disabled").Update("promotion_enabled", false).Error)
	require.NoError(t, db.Create(&models.Product{
		ProductID: "product-promotion-disabled", AppID: "shop-promotion-disabled", Name: "Base Product",
		Type: models.ProductTypeTime, Price: 100, Status: models.ProductStatusActive,
	}).Error)
	require.NoError(t, db.Create(&models.Promotion{
		ChannelID: "promotion-disabled", AppID: "shop-promotion-disabled", UserID: "owner-promotion-disabled",
		Name: "Disabled Coupon", Code: "DISABLED20", Type: models.PromotionTypeCoupon,
		DiscountType: "percent", DiscountValue: 20, ApplyToProducts: "all",
		Status: models.PromotionStatusActive, StartAt: &startAt, EndAt: &endAt,
	}).Error)

	router := gin.New()
	RegisterShopRoutes(router)

	precheck := performJSONRequest(t, router, http.MethodGet, "/api/shop/precheck?app_id=shop-promotion-disabled", nil, nil)
	require.Equal(t, http.StatusOK, precheck.Code)
	require.Equal(t, false, decodeJSONBody(t, precheck)["promotion_enabled"])

	products := performJSONRequest(t, router, http.MethodGet, "/api/shop/products?app_id=shop-promotion-disabled", nil, nil)
	require.Equal(t, http.StatusOK, products.Code)
	productsBody := decodeJSONBody(t, products)
	require.Equal(t, false, productsBody["promotion_enabled"])
	product := productsBody["products"].([]any)[0].(map[string]any)
	require.Equal(t, float64(100), product["price"])
	require.Empty(t, product["promotion_id"])

	promotions := performJSONRequest(t, router, http.MethodGet, "/api/shop/promotions?app_id=shop-promotion-disabled", nil, nil)
	require.Equal(t, http.StatusOK, promotions.Code)
	require.Empty(t, decodeJSONBody(t, promotions)["promotions"])

	quote := performJSONRequest(t, router, http.MethodPost, "/api/shop/quote", map[string]any{
		"app_id": "shop-promotion-disabled", "product_id": "product-promotion-disabled", "promotion_code": "DISABLED20",
	}, nil)
	require.Equal(t, http.StatusForbidden, quote.Code)
	require.Equal(t, shopCodePromotionDisabled, decodeJSONBody(t, quote)["code"])

	channels := performJSONRequest(t, router, http.MethodPost, "/api/shop/channels", map[string]any{
		"app_id": "shop-promotion-disabled", "product_id": "product-promotion-disabled", "quote_token": "stale-token",
	}, nil)
	require.Equal(t, http.StatusForbidden, channels.Code)
	require.Equal(t, shopCodePromotionDisabled, decodeJSONBody(t, channels)["code"])
}

func TestShopPublicReadsResolveLegacyLongShopKey(t *testing.T) {
	db := setupShopPublicBoundaryAPITestEnv(t)
	shortKey := "demo-1234"
	legacyKey := "d35448d1835a416896187076a71bbeff"
	require.NoError(t, db.Create(&models.App{
		AppID:         "shop-legacy",
		UserID:        "owner-legacy",
		Name:          "Shop Legacy",
		Status:        "active",
		MarketEnabled: true,
		ShopKey:       &shortKey,
		LegacyShopKey: &legacyKey,
	}).Error)
	require.NoError(t, db.Create(&models.ShopLink{
		AppID:      "shop-legacy",
		OwnerType:  models.ShopLinkOwnerAdmin,
		OwnerID:    "owner-legacy",
		Sequence:   1,
		RawKey:     "shop-legacy-ad01",
		PublicCode: shortKey,
		LegacyCode: &legacyKey,
		Status:     models.ShopLinkStatusActive,
	}).Error)
	require.NoError(t, db.Create(&models.Product{
		ProductID: "product-legacy",
		AppID:     "shop-legacy",
		Name:      "Legacy Visible",
		Type:      models.ProductTypeTime,
		TimeValue: 43200,
		Price:     10,
		Status:    models.ProductStatusActive,
	}).Error)

	router := gin.New()
	RegisterShopRoutes(router)

	resp := performJSONRequest(t, router, http.MethodGet, "/api/shop/products?shop_key="+legacyKey, nil, nil)
	require.Equal(t, http.StatusOK, resp.Code)
	body := decodeJSONBody(t, resp)
	products := body["products"].([]any)
	require.Len(t, products, 1)
	require.Equal(t, "product-legacy", products[0].(map[string]any)["id"])
}

func TestFUL009PercentPromotionDisplaysTheCheckoutAmount(t *testing.T) {
	db := setupShopPublicBoundaryAPITestEnv(t)
	config.ConfigData.App.PublicBaseURL = "http://localhost:5173"
	now := time.Now().UTC()
	startAt := now.Add(-time.Hour)
	endAt := now.Add(time.Hour)
	require.NoError(t, db.Create(&models.App{
		AppID:         "shop-ful009",
		UserID:        "owner-ful009",
		ShopKey:       shopTestStringPtr("shop-ful009-key"),
		Name:          "Promotion Shop",
		Status:        "active",
		MarketEnabled: true,
	}).Error)
	require.NoError(t, db.Create(&models.Product{
		ProductID:     "product-ful009",
		AppID:         "shop-ful009",
		Name:          "Promotion Product",
		Type:          models.ProductTypeTime,
		TimeValue:     43200,
		CardUsageType: models.CardUsageLogin,
		Price:         100,
		Status:        models.ProductStatusActive,
	}).Error)
	require.NoError(t, db.Create(&models.Promotion{
		ChannelID:       "promotion-ful009",
		AppID:           "shop-ful009",
		UserID:          "owner-ful009",
		Name:            "Twenty Percent Off",
		Type:            models.PromotionTypeDiscount,
		DiscountType:    "percent",
		DiscountValue:   20,
		ApplyToProducts: "all",
		StartAt:         &startAt,
		EndAt:           &endAt,
		Status:          models.PromotionStatusActive,
	}).Error)
	require.NoError(t, db.Create(&models.PaymentChannel{
		ID:           "channel-ful009",
		UserID:       "owner-ful009",
		Name:         "Broken Alipay",
		Code:         "alipay",
		Type:         "online",
		Status:       models.PaymentChannelStatusActive,
		HealthStatus: "healthy",
		Config:       `{"app_id":""}`,
	}).Error)

	router := gin.New()
	RegisterShopRoutes(router)
	productsResponse := performJSONRequest(t, router, http.MethodGet, "/api/shop/products?app_id=shop-ful009", nil, nil)
	require.Equal(t, http.StatusOK, productsResponse.Code)
	products := decodeJSONBody(t, productsResponse)["products"].([]any)
	require.Len(t, products, 1)
	require.Equal(t, float64(80), products[0].(map[string]any)["price"])

	orderResponse := invokeJSONHandler(t, CreateShopOrder, http.MethodPost, "/api/shop/orders", map[string]any{
		"app_id":               "shop-ful009",
		"product_id":           "product-ful009",
		"payment_channel_id":   "channel-ful009",
		"buyer_email":          "buyer@example.com",
		"query_password":       "password123",
		"promotion_id":         "promotion-ful009",
		"display_amount_minor": int64(8000),
	}, nil)
	require.Equal(t, http.StatusCreated, orderResponse.Code)

	var order models.Order
	require.NoError(t, db.Where("product_id = ?", "product-ful009").First(&order).Error)
	require.Equal(t, 80.0, order.TotalAmount)
	require.Equal(t, 20.0, order.DiscountAmount)
}

func TestCreateShopOrderRejectsGiftAdjustedInvalidProductContract(t *testing.T) {
	db := setupShopPublicBoundaryAPITestEnv(t)
	now := time.Now()
	startAt := now.Add(-time.Hour)
	endAt := now.Add(time.Hour)
	require.NoError(t, db.Create(&models.App{
		AppID:         "shop-gift-contract",
		UserID:        "owner-gift-contract",
		ShopKey:       shopTestStringPtr("shop-gift-contract-key"),
		Name:          "Gift Contract Shop",
		Status:        "active",
		MarketEnabled: true,
	}).Error)
	require.NoError(t, db.Create(&models.Product{
		ProductID:     "product-gift-contract",
		AppID:         "shop-gift-contract",
		Name:          "Unbind Product",
		Type:          models.ProductTypeUnbind,
		CardUsageType: models.CardUsageUnbind,
		UnbindQuota:   1,
		Price:         20,
		Status:        models.ProductStatusActive,
	}).Error)
	require.NoError(t, db.Create(&models.Promotion{
		ChannelID:       "promotion-gift-contract",
		AppID:           "shop-gift-contract",
		UserID:          "owner-gift-contract",
		Name:            "Gift Contract Promotion",
		Type:            models.PromotionTypeDiscount,
		DiscountType:    "fixed",
		DiscountValue:   5,
		GiftTime:        1,
		ApplyToProducts: "all",
		ApplyToUsers:    "all",
		Status:          models.PromotionStatusActive,
		StartAt:         &startAt,
		EndAt:           &endAt,
	}).Error)

	resp := invokeJSONHandler(t, CreateShopOrder, http.MethodPost, "/api/shop/orders", map[string]any{
		"app_id":             "shop-gift-contract",
		"product_id":         "product-gift-contract",
		"payment_channel_id": "unused-channel",
		"buyer_email":        "buyer@example.com",
		"query_password":     "password123",
		"promotion_id":       "promotion-gift-contract",
	}, nil)
	require.Equal(t, http.StatusConflict, resp.Code)
	require.Equal(t, "price_changed", decodeJSONBody(t, resp)["code"])

	var orderCount int64
	require.NoError(t, db.Model(&models.Order{}).Count(&orderCount).Error)
	require.Zero(t, orderCount)
}

func TestFUL010CreateShopOrderRejectsPromotionOutsideProductScope(t *testing.T) {
	db := setupShopPublicBoundaryAPITestEnv(t)
	config.ConfigData.App.PublicBaseURL = "http://localhost:5173"
	now := time.Now()
	startAt := now.Add(-time.Hour)
	endAt := now.Add(time.Hour)

	require.NoError(t, db.Create(&models.App{
		AppID:         "shop-ful010",
		UserID:        "owner-ful010",
		ShopKey:       shopTestStringPtr("shop-ful010-key"),
		Name:          "Promotion Eligibility Shop",
		Status:        "active",
		MarketEnabled: true,
	}).Error)
	require.NoError(t, db.Create(&models.Product{
		ProductID:     "product-ful010",
		AppID:         "shop-ful010",
		Name:          "Scoped Product",
		Type:          models.ProductTypeTime,
		TimeValue:     43200,
		CardUsageType: models.CardUsageLogin,
		Price:         20,
		Status:        models.ProductStatusActive,
		Stock:         1,
	}).Error)
	require.NoError(t, db.Create(&models.Promotion{
		ChannelID:       "promotion-ful010",
		AppID:           "shop-ful010",
		UserID:          "owner-ful010",
		Name:            "Other Product Promotion",
		Type:            models.PromotionTypeDiscount,
		DiscountType:    "fixed",
		DiscountValue:   5,
		ApplyToProducts: `["other-product"]`,
		Status:          models.PromotionStatusActive,
		StartAt:         &startAt,
		EndAt:           &endAt,
	}).Error)
	require.NoError(t, db.Create(&models.PaymentChannel{
		ID:     "channel-ful010",
		UserID: "owner-ful010",
		Name:   "Broken Alipay",
		Code:   "alipay",
		Type:   "online",
		Status: models.PaymentChannelStatusActive,
		Config: `{"app_id":""}`,
	}).Error)

	resp := invokeJSONHandler(t, CreateShopOrder, http.MethodPost, "/api/shop/orders", map[string]any{
		"app_id":               "shop-ful010",
		"product_id":           "product-ful010",
		"payment_channel_id":   "channel-ful010",
		"buyer_email":          "buyer@example.com",
		"query_password":       "password123",
		"promotion_id":         "promotion-ful010",
		"display_amount_minor": int64(2000),
	}, nil)
	require.Equal(t, http.StatusConflict, resp.Code)
	require.Equal(t, "price_changed", decodeJSONBody(t, resp)["code"])

	var orderCount int64
	require.NoError(t, db.Model(&models.Order{}).Count(&orderCount).Error)
	require.Zero(t, orderCount)

	var usageCount int64
	require.NoError(t, db.Model(&models.PromotionUsage{}).Count(&usageCount).Error)
	require.Zero(t, usageCount)
}

func TestFUL010CreateShopOrderRejectsMalformedPromotionProductScope(t *testing.T) {
	db := setupShopPublicBoundaryAPITestEnv(t)
	config.ConfigData.App.PublicBaseURL = "http://localhost:5173"
	now := time.Now()
	startAt := now.Add(-time.Hour)
	endAt := now.Add(time.Hour)

	require.NoError(t, db.Create(&models.App{
		AppID:         "shop-ful010-malformed-scope",
		UserID:        "owner-ful010-malformed-scope",
		ShopKey:       shopTestStringPtr("shop-ful010-malformed-key"),
		Name:          "Malformed Promotion Scope Shop",
		Status:        "active",
		MarketEnabled: true,
	}).Error)
	require.NoError(t, db.Create(&models.Product{
		ProductID:     "product-ful010-malformed-scope",
		AppID:         "shop-ful010-malformed-scope",
		Name:          "Promotion Product",
		Type:          models.ProductTypeTime,
		TimeValue:     43200,
		CardUsageType: models.CardUsageLogin,
		Price:         20,
		Status:        models.ProductStatusActive,
		Stock:         1,
	}).Error)
	require.NoError(t, db.Create(&models.Promotion{
		ChannelID:       "promotion-ful010-malformed-scope",
		AppID:           "shop-ful010-malformed-scope",
		UserID:          "owner-ful010-malformed-scope",
		Name:            "Malformed Product Scope Promotion",
		Type:            models.PromotionTypeDiscount,
		DiscountType:    "fixed",
		DiscountValue:   5,
		ApplyToProducts: `not-json`,
		Status:          models.PromotionStatusActive,
		StartAt:         &startAt,
		EndAt:           &endAt,
	}).Error)
	require.NoError(t, db.Create(&models.PaymentChannel{
		ID:     "channel-ful010-malformed-scope",
		UserID: "owner-ful010-malformed-scope",
		Name:   "Broken Alipay",
		Code:   "alipay",
		Type:   "online",
		Status: models.PaymentChannelStatusActive,
		Config: `{"app_id":""}`,
	}).Error)

	resp := invokeJSONHandler(t, CreateShopOrder, http.MethodPost, "/api/shop/orders", map[string]any{
		"app_id":               "shop-ful010-malformed-scope",
		"product_id":           "product-ful010-malformed-scope",
		"payment_channel_id":   "channel-ful010-malformed-scope",
		"buyer_email":          "buyer@example.com",
		"query_password":       "password123",
		"promotion_id":         "promotion-ful010-malformed-scope",
		"display_amount_minor": int64(2000),
	}, nil)
	require.Equal(t, http.StatusConflict, resp.Code)
	require.Equal(t, "price_changed", decodeJSONBody(t, resp)["code"])

	var orderCount int64
	require.NoError(t, db.Model(&models.Order{}).Count(&orderCount).Error)
	require.Zero(t, orderCount)
}

func TestFUL010CreateShopOrderRejectsUnavailablePromotion(t *testing.T) {
	db := setupShopPublicBoundaryAPITestEnv(t)
	config.ConfigData.App.PublicBaseURL = "http://localhost:5173"
	require.NoError(t, db.Create(&models.App{
		AppID:         "shop-ful010-unavailable",
		UserID:        "owner-ful010-unavailable",
		ShopKey:       shopTestStringPtr("shop-ful010-unavailable-key"),
		Name:          "Unavailable Promotion Shop",
		Status:        "active",
		MarketEnabled: true,
	}).Error)
	require.NoError(t, db.Create(&models.Product{
		ProductID:     "product-ful010-unavailable",
		AppID:         "shop-ful010-unavailable",
		Name:          "Promotion Product",
		Type:          models.ProductTypeTime,
		TimeValue:     43200,
		CardUsageType: models.CardUsageLogin,
		Price:         20,
		Status:        models.ProductStatusActive,
		Stock:         1,
	}).Error)
	require.NoError(t, db.Create(&models.PaymentChannel{
		ID:     "channel-ful010-unavailable",
		UserID: "owner-ful010-unavailable",
		Name:   "Broken Alipay",
		Code:   "alipay",
		Type:   "online",
		Status: models.PaymentChannelStatusActive,
		Config: `{"app_id":""}`,
	}).Error)

	resp := invokeJSONHandler(t, CreateShopOrder, http.MethodPost, "/api/shop/orders", map[string]any{
		"app_id":               "shop-ful010-unavailable",
		"product_id":           "product-ful010-unavailable",
		"payment_channel_id":   "channel-ful010-unavailable",
		"buyer_email":          "buyer@example.com",
		"query_password":       "password123",
		"promotion_id":         "promotion-not-found",
		"display_amount_minor": int64(2000),
	}, nil)
	require.Equal(t, http.StatusConflict, resp.Code)
	require.Equal(t, "price_changed", decodeJSONBody(t, resp)["code"])

	var orderCount int64
	require.NoError(t, db.Model(&models.Order{}).Count(&orderCount).Error)
	require.Zero(t, orderCount)
}

func TestCreateShopOrderUsesShopKeyWithoutPublicAppID(t *testing.T) {
	db := setupShopPublicBoundaryAPITestEnv(t)
	config.ConfigData.App.PublicBaseURL = "http://localhost:5173"
	require.NoError(t, db.Create(&models.App{
		AppID:         "shop-order-app",
		UserID:        "owner-shop-order",
		ShopKey:       shopTestStringPtr("shop-order-key"),
		Name:          "Shop Order App",
		Status:        "active",
		MarketEnabled: true,
	}).Error)
	require.NoError(t, db.Create(&models.ShopLink{
		AppID:      "shop-order-app",
		OwnerType:  models.ShopLinkOwnerAdmin,
		OwnerID:    "owner-shop-order",
		Sequence:   1,
		RawKey:     "shop-order-ad01",
		PublicCode: "ordr-k001",
		Status:     models.ShopLinkStatusActive,
	}).Error)
	require.NoError(t, db.Create(&models.Product{
		ProductID:     "product-shop-key",
		AppID:         "shop-order-app",
		Name:          "Shop Key Product",
		Type:          models.ProductTypeTime,
		TimeValue:     43200,
		CardUsageType: models.CardUsageLogin,
		Price:         10,
		Status:        models.ProductStatusActive,
	}).Error)
	require.NoError(t, db.Create(&models.PaymentChannel{
		ID:           "channel-shop-key",
		UserID:       "owner-shop-order",
		Name:         "Shop Key Channel",
		Code:         "alipay",
		Type:         "online",
		Status:       models.PaymentChannelStatusActive,
		HealthStatus: "healthy",
		Config:       `{"app_id":""}`,
	}).Error)

	resp := invokeJSONHandler(t, CreateShopOrder, http.MethodPost, "/api/shop/orders", map[string]any{
		"shop_key":             "ordr-k001",
		"product_id":           "product-shop-key",
		"payment_channel_id":   "channel-shop-key",
		"buyer_email":          "buyer@example.com",
		"query_password":       "password123",
		"promotion_id":         "",
		"display_amount_minor": int64(1000),
	}, nil)

	require.Equal(t, http.StatusCreated, resp.Code)
	var order models.Order
	require.NoError(t, db.Where("product_id = ?", "product-shop-key").First(&order).Error)
	require.Equal(t, "shop-order-app", order.AppID)
}

func TestShopOrderStatusRequiresOrderBearerToken(t *testing.T) {
	db := setupShopPublicBoundaryAPITestEnv(t)
	require.NoError(t, db.Create(&models.Order{
		OrderID:       "order-public-status",
		OrderNo:       "ORD-PUBLIC-STATUS",
		AppID:         "shop-active",
		UserID:        "user-secret",
		Username:      "secret-user",
		ProductID:     "product-status",
		ProductName:   "Status Product",
		ProductType:   models.ProductTypeTime,
		Quantity:      1,
		UnitPrice:     12,
		TotalAmount:   12,
		PaymentMethod: models.PaymentMethodAlipay,
		Status:        models.OrderStatusPaid,
		Source:        "shop",
		AdminRemark:   "private admin remark",
	}).Error)

	router := gin.New()
	RegisterShopRoutes(router)

	resp := performJSONRequest(t, router, http.MethodGet, "/api/shop/orders/ORD-PUBLIC-STATUS", nil, nil)
	require.Equal(t, http.StatusUnauthorized, resp.Code)

	body := decodeJSONBody(t, resp)
	require.Equal(t, "订单凭证无效", body["error"])

	for _, forbiddenField := range []string{
		"user_id",
		"username",
		"admin_remark",
		"channel_config",
		"card_code",
		"secret_key",
		"token",
	} {
		require.NotContains(t, body, forbiddenField)
	}
}
