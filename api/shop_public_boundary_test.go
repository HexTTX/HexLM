package api

import (
	"net/http"
	"strings"
	"testing"

	"hexlm/config"
	"hexlm/database/core"
	"hexlm/database/models"
	"hexlm/internal/kit"

	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func setupShopPublicBoundaryAPITestEnv(t *testing.T) *gorm.DB {
	t.Helper()

	gin.SetMode(gin.TestMode)
	oldDB := core.DB
	oldConfig := config.ConfigData

	config.ConfigData = config.DefaultConfig()
	require.NoError(t, kit.InitLogger("", "error", false))

	db, err := gorm.Open(sqlite.Open("file:"+strings.NewReplacer("/", "_", " ", "_").Replace(t.Name())+"?mode=memory&cache=shared"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&models.App{}, &models.Product{}, &models.PaymentChannel{}, &models.Promotion{}, &models.Order{}))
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

func TestShopPublicReadsRequireActiveMarketEnabledAppAndActiveRecords(t *testing.T) {
	db := setupShopPublicBoundaryAPITestEnv(t)
	require.NoError(t, db.Create(&[]models.App{
		{AppID: "shop-active", UserID: "owner-shop", Name: "Shop Active", Status: "active", MarketEnabled: true},
		{AppID: "shop-disabled", UserID: "owner-shop", Name: "Shop Disabled", Status: "active", MarketEnabled: false},
	}).Error)
	require.NoError(t, db.Model(&models.App{}).Where("app_id = ?", "shop-disabled").Update("market_enabled", false).Error)
	require.NoError(t, db.Create(&[]models.Product{
		{ProductID: "product-visible", AppID: "shop-active", Name: "Visible", Type: models.ProductTypeTime, Price: 10, Status: models.ProductStatusActive},
		{ProductID: "product-hidden", AppID: "shop-active", Name: "Hidden", Type: models.ProductTypeTime, Price: 20, Status: models.ProductStatusInactive},
	}).Error)
	require.NoError(t, db.Create(&[]models.PaymentChannel{
		{ID: "channel-visible", UserID: "owner-shop", Name: "Visible Channel", Code: "card", Type: "card", Status: models.PaymentChannelStatusActive, HealthStatus: "healthy"},
		{ID: "channel-hidden", UserID: "owner-shop", Name: "Hidden Channel", Code: "manual", Type: "offline", Status: models.PaymentChannelStatusInactive, HealthStatus: "healthy"},
	}).Error)

	router := gin.New()
	RegisterShopRoutes(router)

	disabledResp := performJSONRequest(t, router, http.MethodGet, "/api/shop/products?app_id=shop-disabled", nil, nil)
	require.Equal(t, http.StatusNotFound, disabledResp.Code)

	productsResp := performJSONRequest(t, router, http.MethodGet, "/api/shop/products?app_id=shop-active", nil, nil)
	require.Equal(t, http.StatusOK, productsResp.Code)
	productsBody := decodeJSONBody(t, productsResp)
	products := productsBody["products"].([]any)
	require.Len(t, products, 1)
	require.Equal(t, "product-visible", products[0].(map[string]any)["id"])

	channelsResp := performJSONRequest(t, router, http.MethodGet, "/api/shop/channels?app_id=shop-active", nil, nil)
	require.Equal(t, http.StatusOK, channelsResp.Code)
	channelsBody := decodeJSONBody(t, channelsResp)
	channels := channelsBody["channels"].([]any)
	require.Len(t, channels, 1)
	require.Equal(t, "channel-visible", channels[0].(map[string]any)["id"])
}

func TestShopOrderStatusResponseStaysMinimal(t *testing.T) {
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
	require.Equal(t, http.StatusOK, resp.Code)

	body := decodeJSONBody(t, resp)
	require.Equal(t, "ORD-PUBLIC-STATUS", body["order_no"])
	require.Equal(t, models.OrderStatusPaid, body["status"])
	require.Equal(t, "Status Product", body["product_name"])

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
