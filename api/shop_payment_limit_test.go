package api

import (
	"net/http"
	"testing"
	"time"

	"hexmlm/config"
	"hexmlm/database/core"
	"hexmlm/database/models"
	"hexmlm/internal/kit"

	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func setupShopPaymentLimitTestEnv(t *testing.T) *gorm.DB {
	t.Helper()

	gin.SetMode(gin.TestMode)
	oldDB := core.DB
	oldLimiter := kit.GlobalRateLimiter
	oldConfig := config.ConfigData

	t.Cleanup(func() {
		if core.DB != nil {
			if sqlDB, err := core.DB.DB(); err == nil {
				sqlDB.Close()
			}
		}
		core.DB = oldDB
		kit.GlobalRateLimiter = oldLimiter
		config.ConfigData = oldConfig
	})

	kit.GlobalRateLimiter = nil
	config.ConfigData = config.DefaultConfig()

	db, err := gorm.Open(sqlite.Open("file:"+t.Name()+"?mode=memory&cache=shared"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&models.App{}, &models.Product{}, &models.PaymentChannel{}, &models.Order{}))
	core.DB = db

	require.NoError(t, db.Create(&models.App{
		AppID:         "shop-limit-app",
		UserID:        "admin-shop-limit",
		Name:          "Shop Limit",
		Status:        "active",
		MarketEnabled: true,
	}).Error)

	return db
}

func TestCreateShopOrderRejectsChannelSingleLimitBeforePayment(t *testing.T) {
	db := setupShopPaymentLimitTestEnv(t)
	require.NoError(t, db.Create(&models.Product{
		ProductID: "product-limit",
		AppID:     "shop-limit-app",
		Name:      "Limit Product",
		Type:      models.ProductTypeTime,
		Price:     60,
		Status:    models.ProductStatusActive,
	}).Error)
	require.NoError(t, db.Create(&models.PaymentChannel{
		ID:        "channel-limit",
		UserID:    "admin-shop-limit",
		Name:      "Limited Alipay",
		Code:      "alipay",
		Type:      "online",
		Status:    models.PaymentChannelStatusActive,
		MinAmount: 1,
		MaxAmount: 50,
		Config:    `{"channel_daily_limit":1000}`,
	}).Error)

	resp := invokeJSONHandler(t, CreateShopOrder, http.MethodPost, "/api/shop/orders", map[string]any{
		"app_id":       "shop-limit-app",
		"product_id":   "product-limit",
		"payment_code": "channel-limit",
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
		ProductID: "product-daily-limit",
		AppID:     "shop-limit-app",
		Name:      "Daily Limit Product",
		Type:      models.ProductTypeTime,
		Price:     20,
		Status:    models.ProductStatusActive,
	}).Error)
	require.NoError(t, db.Create(&models.PaymentChannel{
		ID:        "channel-daily-limit",
		UserID:    "admin-shop-limit",
		Name:      "Daily Limited Alipay",
		Code:      "alipay",
		Type:      "online",
		Status:    models.PaymentChannelStatusActive,
		MinAmount: 1,
		MaxAmount: 100,
		Config:    `{"channel_daily_limit":30}`,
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

	resp := invokeJSONHandler(t, CreateShopOrder, http.MethodPost, "/api/shop/orders", map[string]any{
		"app_id":       "shop-limit-app",
		"product_id":   "product-daily-limit",
		"payment_code": "channel-daily-limit",
	}, nil)

	require.Equal(t, http.StatusBadRequest, resp.Code)
	body := decodeJSONBody(t, resp)
	require.Equal(t, "支付渠道已达每日限额", body["error"])

	var count int64
	require.NoError(t, db.Model(&models.Order{}).Where("order_no <> ?", "ORDER-PAID-LIMIT").Count(&count).Error)
	require.Equal(t, int64(0), count)
}
