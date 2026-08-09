package api

import (
	"net/http"
	"testing"
	"time"

	"hexlm/config"
	"hexlm/database/core"
	"hexlm/database/models"
	"hexlm/internal/biztime"
	"hexlm/internal/kit"
	"hexlm/internal/services"

	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
	"gorm.io/gorm"
)

func setupShopPaymentLimitTestEnv(t *testing.T) *gorm.DB {
	t.Helper()

	gin.SetMode(gin.TestMode)
	oldDB := core.DB
	oldLimiter := kit.GlobalRateLimiter
	oldCheckoutLimiter := shopCheckoutRateLimiter
	oldConfig := config.ConfigData
	oldGate := guestCardCheckoutV1Enabled
	oldLogger := kit.Logger
	oldSugaredLogger := kit.SugaredLogger

	t.Cleanup(func() {
		if core.DB != nil {
			if sqlDB, err := core.DB.DB(); err == nil {
				require.NoError(t, sqlDB.Close())
			}
		}
		core.DB = oldDB
		kit.GlobalRateLimiter = oldLimiter
		shopCheckoutRateLimiter = oldCheckoutLimiter
		config.ConfigData = oldConfig
		guestCardCheckoutV1Enabled = oldGate
		kit.Logger = oldLogger
		kit.SugaredLogger = oldSugaredLogger
	})

	kit.GlobalRateLimiter = kit.NewDisabledRateLimiter()
	shopCheckoutRateLimiter = kit.NewDisabledRateLimiter()
	guestCardCheckoutV1Enabled = true
	kit.Logger = zap.NewNop()
	kit.SugaredLogger = kit.Logger.Sugar()
	config.ConfigData = config.DefaultConfig()
	config.ConfigData.App.PublicBaseURL = "http://localhost:5173"

	db, err := gorm.Open(sqlite.Open("file:"+t.Name()+"?mode=memory&cache=shared"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(
		&models.App{},
		&models.Product{},
		&models.PaymentChannel{},
		&models.Promotion{},
		&models.PromotionUsage{},
		&models.Order{},
		&models.ShopOrderAccess{},
		&models.ShopOrderSession{},
		&models.PaymentLimitBucket{},
		&models.PaymentLimitReservation{},
		&models.PaymentChannelReconciliationCase{},
	))
	core.DB = db

	require.NoError(t, db.Create(&models.App{
		AppID:         "shop-limit-app",
		UserID:        "admin-shop-limit",
		ShopKey:       shopTestStringPtr("shop-limit-key"),
		Name:          "Shop Limit",
		Status:        "active",
		MarketEnabled: true,
	}).Error)

	return db
}

func TestCreateShopOrderRejectsChannelSingleLimitBeforePayment(t *testing.T) {
	db := setupShopPaymentLimitTestEnv(t)
	require.NoError(t, db.Create(&models.Product{
		ProductID:     "product-limit",
		AppID:         "shop-limit-app",
		Name:          "Limit Product",
		Type:          models.ProductTypeTime,
		TimeValue:     43200,
		CardUsageType: models.CardUsageLogin,
		Price:         60,
		Status:        models.ProductStatusActive,
	}).Error)
	require.NoError(t, db.Create(&models.PaymentChannel{
		ID:           "channel-limit",
		UserID:       "admin-shop-limit",
		Name:         "Limited Alipay",
		Code:         "alipay",
		Type:         "online",
		Status:       models.PaymentChannelStatusActive,
		HealthStatus: "healthy",
		MinAmount:    1,
		MaxAmount:    50,
		Config:       `{"channel_daily_limit":1000}`,
	}).Error)

	resp := invokeJSONHandler(t, CreateShopOrder, http.MethodPost, "/api/shop/orders", map[string]any{
		"app_id":               "shop-limit-app",
		"product_id":           "product-limit",
		"payment_channel_id":   "channel-limit",
		"buyer_email":          "buyer@example.com",
		"query_password":       "password123",
		"promotion_id":         "",
		"display_amount_minor": int64(6000),
	}, nil)

	require.Equal(t, http.StatusBadRequest, resp.Code)
	body := decodeJSONBody(t, resp)
	require.Equal(t, "支付金额超过渠道单笔限额", body["error"])

	var count int64
	require.NoError(t, db.Model(&models.Order{}).Count(&count).Error)
	require.Equal(t, int64(0), count)
}

func TestCreateShopOrderRejectsChannelDailyLimitBeforePayment(t *testing.T) {
	db := setupShopPaymentLimitTestEnv(t)
	now := time.Now()
	require.NoError(t, db.Create(&models.Product{
		ProductID:     "product-daily-limit",
		AppID:         "shop-limit-app",
		Name:          "Daily Limit Product",
		Type:          models.ProductTypeTime,
		TimeValue:     43200,
		CardUsageType: models.CardUsageLogin,
		Price:         20,
		Status:        models.ProductStatusActive,
	}).Error)
	require.NoError(t, db.Create(&models.PaymentChannel{
		ID:           "channel-daily-limit",
		UserID:       "admin-shop-limit",
		Name:         "Daily Limited Alipay",
		Code:         "alipay",
		Type:         "online",
		Status:       models.PaymentChannelStatusActive,
		HealthStatus: "healthy",
		MinAmount:    1,
		MaxAmount:    100,
		Config:       `{"channel_daily_limit":30}`,
	}).Error)
	require.NoError(t, db.Create(&models.Order{
		OrderID:       "order-paid-limit",
		OrderNo:       "ORDER-PAID-LIMIT",
		AppID:         "shop-limit-app",
		UserID:        "buyer-1",
		ProductID:     "old-product",
		ProductName:   "Old Product",
		Quantity:      1,
		UnitPrice:     20,
		TotalAmount:   20,
		PaymentMethod: "alipay",
		Status:        models.OrderStatusPaid,
		Source:        "shop",
		PaidAt:        &now,
	}).Error)
	require.NoError(t, db.Create(&models.PaymentLimitBucket{
		BusinessDate:  biztime.ToBizDateStr(now),
		ScopeType:     models.PaymentLimitScopeChannel,
		ScopeKey:      "channel-daily-limit",
		SettledAmount: 2000,
	}).Error)

	resp := invokeJSONHandler(t, CreateShopOrder, http.MethodPost, "/api/shop/orders", map[string]any{
		"app_id":               "shop-limit-app",
		"product_id":           "product-daily-limit",
		"payment_channel_id":   "channel-daily-limit",
		"buyer_email":          "buyer@example.com",
		"query_password":       "password123",
		"promotion_id":         "",
		"display_amount_minor": int64(2000),
	}, nil)

	require.Equal(t, http.StatusBadRequest, resp.Code)
	body := decodeJSONBody(t, resp)
	require.Equal(t, "支付渠道已达每日限额", body["error"])

	var count int64
	require.NoError(t, db.Model(&models.Order{}).Where("order_no <> ?", "ORDER-PAID-LIMIT").Count(&count).Error)
	require.Equal(t, int64(0), count)
}

func TestCreateShopOrderRejectsOutOfScopePaymentChannelsBeforeWrites(t *testing.T) {
	db := setupShopPaymentLimitTestEnv(t)
	require.NoError(t, db.Create(&models.Product{
		ProductID:     "product-channel-scope",
		AppID:         "shop-limit-app",
		Name:          "Channel Scope Product",
		Type:          models.ProductTypeTime,
		TimeValue:     43200,
		CardUsageType: models.CardUsageLogin,
		Price:         20,
		Status:        models.ProductStatusActive,
		Stock:         3,
	}).Error)
	require.NoError(t, db.Create(&[]models.PaymentChannel{
		{ID: "channel-foreign-owner", UserID: "other-owner", Name: "Foreign", Code: "alipay", Type: "online", Status: models.PaymentChannelStatusActive},
		{ID: "channel-inactive-owner", UserID: "admin-shop-limit", Name: "Inactive", Code: "wechat", Type: "online", Status: models.PaymentChannelStatusInactive},
	}).Error)

	for _, paymentCode := range []string{"channel-foreign-owner", "channel-inactive-owner", "channel-missing"} {
		resp := invokeJSONHandler(t, CreateShopOrder, http.MethodPost, "/api/shop/orders", map[string]any{
			"app_id":               "shop-limit-app",
			"product_id":           "product-channel-scope",
			"payment_channel_id":   paymentCode,
			"buyer_email":          "buyer@example.com",
			"query_password":       "password123",
			"promotion_id":         "",
			"display_amount_minor": int64(2000),
		}, nil)
		require.Equal(t, http.StatusBadRequest, resp.Code, paymentCode)
		require.Equal(t, "支付渠道不可用", decodeJSONBody(t, resp)["error"], paymentCode)
	}

	var orderCount int64
	require.NoError(t, db.Model(&models.Order{}).Count(&orderCount).Error)
	require.Zero(t, orderCount)
	var product models.Product
	require.NoError(t, db.First(&product, "product_id = ?", "product-channel-scope").Error)
	require.Zero(t, product.Sold)
}

func TestCreateShopOrderRejectsUsernameBasedGuestCheckout(t *testing.T) {
	db := setupShopPaymentLimitTestEnv(t)
	now := time.Now()
	previousConfig := services.DefaultPaymentLimitConfig
	services.DefaultPaymentLimitConfig.UserDailyLimit = 100
	t.Cleanup(func() {
		services.DefaultPaymentLimitConfig = previousConfig
	})

	require.NoError(t, db.Create(&models.Product{
		ProductID: "product-user-limit",
		AppID:     "shop-limit-app",
		Name:      "User Limit Product",
		Type:      models.ProductTypeTime,
		TimeValue: 43200,
		Price:     40,
		Status:    models.ProductStatusActive,
	}).Error)
	require.NoError(t, db.Create(&models.PaymentChannel{
		ID:        "channel-user-limit",
		UserID:    "admin-shop-limit",
		Name:      "User Limited Alipay",
		Code:      "alipay",
		Type:      "online",
		Status:    models.PaymentChannelStatusActive,
		MinAmount: 1,
		MaxAmount: 100,
		Config:    `{"channel_daily_limit":1000}`,
	}).Error)
	require.NoError(t, db.Create(&models.Order{
		OrderID:       "order-username-paid",
		OrderNo:       "ORDER-USERNAME-PAID",
		AppID:         "shop-limit-app",
		Username:      "buyer-name",
		ProductID:     "old-product",
		ProductName:   "Old Product",
		Quantity:      1,
		UnitPrice:     70,
		TotalAmount:   70,
		PaymentMethod: "alipay",
		Status:        models.OrderStatusPaid,
		Source:        "shop",
		PaidAt:        &now,
	}).Error)
	require.NoError(t, db.Create(&models.PaymentLimitBucket{
		BusinessDate:  biztime.ToBizDateStr(now),
		ScopeType:     models.PaymentLimitScopeBuyer,
		ScopeKey:      "username:buyer-name",
		SettledAmount: 7000,
	}).Error)

	resp := invokeJSONHandler(t, CreateShopOrder, http.MethodPost, "/api/shop/orders", map[string]any{
		"app_id":             "shop-limit-app",
		"product_id":         "product-user-limit",
		"payment_channel_id": "channel-user-limit",
		"buyer_email":        "buyer@example.com",
		"query_password":     "password123",
		"username":           "buyer-name",
	}, nil)

	require.Equal(t, http.StatusBadRequest, resp.Code)
	body := decodeJSONBody(t, resp)
	require.Equal(t, "参数错误", body["error"])

	var count int64
	require.NoError(t, db.Model(&models.Order{}).Where("order_no <> ?", "ORDER-USERNAME-PAID").Count(&count).Error)
	require.Equal(t, int64(0), count)
}

func TestCreateShopOrderReleasesReservedStockWhenPaymentInitiationFails(t *testing.T) {
	db := setupShopPaymentLimitTestEnv(t)
	require.NoError(t, db.Create(&models.Product{
		ProductID:     "product-payment-fails",
		AppID:         "shop-limit-app",
		Name:          "Payment Fails Product",
		Type:          models.ProductTypeTime,
		TimeValue:     43200,
		CardUsageType: models.CardUsageLogin,
		Price:         20,
		Status:        models.ProductStatusActive,
		Stock:         5,
		Sold:          2,
	}).Error)
	require.NoError(t, db.Create(&models.PaymentChannel{
		ID:           "channel-payment-fails",
		UserID:       "admin-shop-limit",
		Name:         "Broken Alipay",
		Code:         "alipay",
		Type:         "online",
		Status:       models.PaymentChannelStatusActive,
		HealthStatus: "healthy",
		Config:       `{"app_id":""}`,
	}).Error)

	resp := invokeJSONHandler(t, CreateShopOrder, http.MethodPost, "/api/shop/orders", map[string]any{
		"app_id":               "shop-limit-app",
		"product_id":           "product-payment-fails",
		"payment_channel_id":   "channel-payment-fails",
		"buyer_email":          "buyer@example.com",
		"query_password":       "password123",
		"promotion_id":         "",
		"display_amount_minor": int64(2000),
	}, nil)

	require.Equal(t, http.StatusCreated, resp.Code)
	body := decodeJSONBody(t, resp)
	require.Equal(t, "failed", body["payment_init_status"])

	var product models.Product
	require.NoError(t, db.Where("product_id = ?", "product-payment-fails").First(&product).Error)
	require.Equal(t, 2, product.Sold)

	var order models.Order
	require.NoError(t, db.Where("product_id = ?", "product-payment-fails").First(&order).Error)
	require.Equal(t, models.OrderStatusCancelled, order.Status)
	require.NotNil(t, order.CancelledAt)
}

func TestFUL010CreateShopOrderReleasesPromotionUsageWhenPaymentInitiationFails(t *testing.T) {
	db := setupShopPaymentLimitTestEnv(t)
	now := time.Now().UTC()
	startAt := now.Add(-time.Hour)
	endAt := now.Add(time.Hour)
	require.NoError(t, db.Create(&models.Product{
		ProductID:     "product-ful010-payment-fails",
		AppID:         "shop-limit-app",
		Name:          "Promotion Payment Fails Product",
		Type:          models.ProductTypeTime,
		TimeValue:     43200,
		CardUsageType: models.CardUsageLogin,
		Price:         20,
		Status:        models.ProductStatusActive,
		Stock:         5,
		Sold:          2,
	}).Error)
	require.NoError(t, db.Create(&models.Promotion{
		ChannelID:       "promotion-ful010-payment-fails",
		AppID:           "shop-limit-app",
		UserID:          "admin-shop-limit",
		Name:            "Payment Fails Promotion",
		Type:            models.PromotionTypeDiscount,
		DiscountType:    "fixed",
		DiscountValue:   5,
		ApplyToProducts: "all",
		ApplyToUsers:    "all",
		MaxUsageTotal:   1,
		Status:          models.PromotionStatusActive,
		StartAt:         &startAt,
		EndAt:           &endAt,
	}).Error)
	require.NoError(t, db.Create(&models.PaymentChannel{
		ID:           "channel-ful010-payment-fails",
		UserID:       "admin-shop-limit",
		Name:         "Broken Alipay",
		Code:         "alipay",
		Type:         "online",
		Status:       models.PaymentChannelStatusActive,
		HealthStatus: "healthy",
		Config:       `{"app_id":""}`,
	}).Error)
	resp := invokeJSONHandler(t, CreateShopOrder, http.MethodPost, "/api/shop/orders", map[string]any{
		"app_id":               "shop-limit-app",
		"product_id":           "product-ful010-payment-fails",
		"payment_channel_id":   "channel-ful010-payment-fails",
		"buyer_email":          "buyer@example.com",
		"query_password":       "password123",
		"promotion_id":         "promotion-ful010-payment-fails",
		"display_amount_minor": int64(1500),
	}, nil)
	require.Equal(t, http.StatusCreated, resp.Code)

	var order models.Order
	require.NoError(t, db.Where("product_id = ?", "product-ful010-payment-fails").First(&order).Error)
	require.Equal(t, models.OrderStatusCancelled, order.Status)
	require.NotNil(t, order.CancelledAt)

	var usage models.PromotionUsage
	require.NoError(t, db.Where("order_id = ?", order.OrderID).First(&usage).Error)
	require.Equal(t, models.PromotionUsageStatusReleased, usage.Status)
	require.NotNil(t, usage.ReleasedAt)

	var promotion models.Promotion
	require.NoError(t, db.Where("channel_id = ?", "promotion-ful010-payment-fails").First(&promotion).Error)
	require.Zero(t, promotion.UsageCount)
	require.Zero(t, promotion.TotalSaving)

	var product models.Product
	require.NoError(t, db.Where("product_id = ?", "product-ful010-payment-fails").First(&product).Error)
	require.Equal(t, 2, product.Sold)
}

func TestFUL007CreateShopOrderRejectsUsernameBasedProductLimitForGuests(t *testing.T) {
	db := setupShopPaymentLimitTestEnv(t)
	require.NoError(t, db.Create(&models.Product{
		ProductID:     "product-ful007",
		AppID:         "shop-limit-app",
		Name:          "Limited Product",
		Type:          models.ProductTypeTime,
		TimeValue:     43200,
		CardUsageType: models.CardUsageLogin,
		Price:         20,
		Status:        models.ProductStatusActive,
		LimitPerUser:  1,
	}).Error)
	require.NoError(t, db.Create(&models.PaymentChannel{
		ID:     "channel-ful007",
		UserID: "admin-shop-limit",
		Name:   "Broken Alipay",
		Code:   "alipay",
		Type:   "online",
		Status: models.PaymentChannelStatusActive,
		Config: `{"app_id":""}`,
	}).Error)
	require.NoError(t, db.Create(&models.Order{
		OrderID:       "order-ful007-pending",
		OrderNo:       "ORD-FUL007-PENDING",
		AppID:         "shop-limit-app",
		Username:      "buyer-ful007",
		ProductID:     "product-ful007",
		ProductName:   "Limited Product",
		Quantity:      1,
		UnitPrice:     20,
		TotalAmount:   20,
		PaymentMethod: models.PaymentMethodAlipay,
		Status:        models.OrderStatusPending,
		Source:        "shop",
	}).Error)

	request := map[string]any{
		"app_id":               "shop-limit-app",
		"product_id":           "product-ful007",
		"payment_channel_id":   "channel-ful007",
		"buyer_email":          "buyer@example.com",
		"query_password":       "password123",
		"promotion_id":         "",
		"display_amount_minor": int64(2000),
	}
	response := invokeJSONHandler(t, CreateShopOrder, http.MethodPost, "/api/shop/orders", request, nil)
	require.Equal(t, http.StatusBadRequest, response.Code)
	require.Equal(t, "当前商品暂不支持游客购买", decodeJSONBody(t, response)["error"])

	var orderCount int64
	require.NoError(t, db.Model(&models.Order{}).Where("product_id = ? AND username = ?", "product-ful007", "buyer-ful007").Count(&orderCount).Error)
	require.Equal(t, int64(1), orderCount)
}

func TestCreateShopOrderRejectsUntrustedHostBeforeCreatingOrder(t *testing.T) {
	db := setupShopPaymentLimitTestEnv(t)
	config.ConfigData.App.PublicBaseURL = ""
	require.NoError(t, db.Create(&models.Product{
		ProductID:     "product-untrusted-host",
		AppID:         "shop-limit-app",
		Name:          "Untrusted Host Product",
		Type:          models.ProductTypeTime,
		TimeValue:     43200,
		CardUsageType: models.CardUsageLogin,
		Price:         20,
		Status:        models.ProductStatusActive,
		Stock:         5,
		Sold:          2,
	}).Error)
	require.NoError(t, db.Create(&models.PaymentChannel{
		ID:           "channel-untrusted-host",
		UserID:       "admin-shop-limit",
		Name:         "Host Poisoning Alipay",
		Code:         "alipay",
		Type:         "online",
		Status:       models.PaymentChannelStatusActive,
		HealthStatus: "healthy",
		Config:       `{"app_id":"fake"}`,
	}).Error)

	resp := invokeJSONHandler(t, CreateShopOrder, http.MethodPost, "/api/shop/orders", map[string]any{
		"app_id":               "shop-limit-app",
		"product_id":           "product-untrusted-host",
		"payment_channel_id":   "channel-untrusted-host",
		"buyer_email":          "buyer@example.com",
		"query_password":       "password123",
		"promotion_id":         "",
		"display_amount_minor": int64(2000),
	}, func(c *gin.Context, req *http.Request) {
		req.Host = "evil.example"
	})

	require.Equal(t, http.StatusBadRequest, resp.Code)
	body := decodeJSONBody(t, resp)
	require.Equal(t, "支付回调地址未配置", body["error"])

	var orderCount int64
	require.NoError(t, db.Model(&models.Order{}).Count(&orderCount).Error)
	require.Equal(t, int64(0), orderCount)

	var product models.Product
	require.NoError(t, db.Where("product_id = ?", "product-untrusted-host").First(&product).Error)
	require.Equal(t, 2, product.Sold)
}
