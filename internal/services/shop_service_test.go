package services

import (
	"testing"
	"time"

	"hexlm/database/models"

	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func setupShopServiceTestDB(t *testing.T) *gorm.DB {
	t.Helper()

	db, err := gorm.Open(sqlite.Open("file:"+t.Name()+"?mode=memory&cache=shared"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(
		&models.App{},
		&models.Product{},
		&models.Promotion{},
		&models.PaymentChannel{},
		&models.Order{},
	))
	return db
}

func TestShopServicePublicQueries(t *testing.T) {
	db := setupShopServiceTestDB(t)
	service := NewShopService(db)
	now := time.Now()
	start := now.Add(-time.Hour)
	end := now.Add(time.Hour)

	require.NoError(t, db.Create(&models.App{
		AppID:         "shop-app",
		UserID:        "admin-shop",
		Name:          "Shop App",
		Status:        "active",
		MarketEnabled: true,
	}).Error)
	require.NoError(t, db.Create(&[]models.Product{
		{ProductID: "product-1", AppID: "shop-app", Name: "One", Type: models.ProductTypeTime, Price: 10, Status: models.ProductStatusActive, SortOrder: 2},
		{ProductID: "product-2", AppID: "shop-app", Name: "Two", Type: models.ProductTypePoints, Price: 20, Status: models.ProductStatusActive, SortOrder: 1},
		{ProductID: "product-hidden", AppID: "shop-app", Name: "Hidden", Type: models.ProductTypeTime, Price: 30, Status: models.ProductStatusInactive},
	}).Error)
	require.NoError(t, db.Create(&[]models.Promotion{
		{ChannelID: "promo-active", AppID: "shop-app", UserID: "admin-shop", Name: "Active", Type: models.PromotionTypeDiscount, DiscountType: "fixed", DiscountValue: 5, Status: models.PromotionStatusActive, StartAt: &start, EndAt: &end},
		{ChannelID: "promo-ended", AppID: "shop-app", UserID: "admin-shop", Name: "Ended", Type: models.PromotionTypeDiscount, Status: models.PromotionStatusEnded, StartAt: &start, EndAt: &end},
	}).Error)
	require.NoError(t, db.Create(&[]models.PaymentChannel{
		{ID: "channel-1", UserID: "admin-shop", Name: "Alipay", Code: "alipay", Type: "online", Status: models.PaymentChannelStatusActive, SortOrder: 2},
		{ID: "channel-2", UserID: "admin-shop", Name: "Wechat", Code: "wechat", Type: "online", Status: models.PaymentChannelStatusActive, SortOrder: 1},
		{ID: "channel-hidden", UserID: "admin-shop", Name: "Hidden", Code: "card", Type: "card", Status: models.PaymentChannelStatusInactive},
	}).Error)

	app, err := service.GetApp("shop-app")
	require.NoError(t, err)
	require.Equal(t, "Shop App", app.Name)

	products, err := service.ListActiveProducts("shop-app")
	require.NoError(t, err)
	require.Len(t, products, 2)
	require.Equal(t, "product-2", products[0].ProductID)

	promotions, err := service.ListActivePromotions("shop-app", now)
	require.NoError(t, err)
	require.Len(t, promotions, 1)
	require.Equal(t, "promo-active", promotions[0].ChannelID)

	channels, err := service.ListActivePaymentChannels("admin-shop")
	require.NoError(t, err)
	require.Len(t, channels, 2)
	require.Equal(t, "channel-2", channels[0].ID)
}

func TestShopServiceOrderDependencyQueries(t *testing.T) {
	db := setupShopServiceTestDB(t)
	service := NewShopService(db)
	now := time.Now()
	start := now.Add(-time.Hour)
	end := now.Add(time.Hour)

	require.NoError(t, db.Create(&models.Product{
		ProductID: "product-active",
		AppID:     "shop-app",
		Name:      "Active",
		Type:      models.ProductTypeTime,
		Price:     10,
		Status:    models.ProductStatusActive,
	}).Error)
	require.NoError(t, db.Create(&models.Promotion{
		ChannelID:     "promo-active",
		AppID:         "shop-app",
		UserID:        "admin-shop",
		Name:          "Active Promo",
		Type:          models.PromotionTypeDiscount,
		DiscountType:  "percent",
		DiscountValue: 90,
		Status:        models.PromotionStatusActive,
		StartAt:       &start,
		EndAt:         &end,
	}).Error)
	require.NoError(t, db.Create(&models.PaymentChannel{
		ID:     "channel-active",
		UserID: "admin-shop",
		Name:   "Alipay",
		Code:   "alipay",
		Type:   "online",
		Status: models.PaymentChannelStatusActive,
	}).Error)

	product, err := service.GetActiveProduct("product-active", "shop-app")
	require.NoError(t, err)
	require.Equal(t, "Active", product.Name)

	promotion, err := service.GetActivePromotion("promo-active", "shop-app")
	require.NoError(t, err)
	require.Equal(t, "Active Promo", promotion.Name)

	channel, err := service.GetActivePaymentChannel("channel-active", "admin-shop")
	require.NoError(t, err)
	require.Equal(t, "alipay", channel.Code)
}

func TestShopServiceCreateOrderAndIncrementSold(t *testing.T) {
	db := setupShopServiceTestDB(t)
	service := NewShopService(db)
	require.NoError(t, db.Create(&models.Product{
		ProductID: "product-sold",
		AppID:     "shop-app",
		Name:      "Sold",
		Type:      models.ProductTypeTime,
		Price:     10,
		Status:    models.ProductStatusActive,
		Sold:      3,
	}).Error)

	product, err := service.GetActiveProduct("product-sold", "shop-app")
	require.NoError(t, err)

	order := &models.Order{
		AppID:         "shop-app",
		ProductID:     product.ProductID,
		ProductName:   product.Name,
		ProductType:   product.Type,
		Quantity:      1,
		UnitPrice:     product.Price,
		TotalAmount:   product.Price,
		PaymentMethod: models.PaymentMethodAlipay,
		Status:        models.OrderStatusPending,
		Source:        "shop",
	}
	require.NoError(t, service.CreateOrder(order))
	require.NotEmpty(t, order.OrderNo)

	require.NoError(t, service.IncrementProductSold(product))
	updatedProduct, err := service.GetActiveProduct("product-sold", "shop-app")
	require.NoError(t, err)
	require.Equal(t, 4, updatedProduct.Sold)
}

func TestShopServiceCreateOrderAndReserveProductRejectsSoldOut(t *testing.T) {
	db := setupShopServiceTestDB(t)
	service := NewShopService(db)
	require.NoError(t, db.Create(&models.Product{
		ProductID: "product-stock",
		AppID:     "shop-app",
		Name:      "Stock",
		Type:      models.ProductTypeTime,
		Price:     10,
		Status:    models.ProductStatusActive,
		Stock:     1,
		Sold:      0,
	}).Error)

	product, err := service.GetActiveProduct("product-stock", "shop-app")
	require.NoError(t, err)

	firstOrder := &models.Order{
		AppID:         "shop-app",
		ProductID:     product.ProductID,
		ProductName:   product.Name,
		ProductType:   product.Type,
		Quantity:      1,
		UnitPrice:     product.Price,
		TotalAmount:   product.Price,
		PaymentMethod: models.PaymentMethodAlipay,
		Status:        models.OrderStatusPending,
		Source:        "shop",
	}
	require.NoError(t, service.CreateOrderAndReserveProduct(firstOrder, product))

	secondOrder := &models.Order{
		AppID:         "shop-app",
		ProductID:     product.ProductID,
		ProductName:   product.Name,
		ProductType:   product.Type,
		Quantity:      1,
		UnitPrice:     product.Price,
		TotalAmount:   product.Price,
		PaymentMethod: models.PaymentMethodAlipay,
		Status:        models.OrderStatusPending,
		Source:        "shop",
	}
	require.ErrorIs(t, service.CreateOrderAndReserveProduct(secondOrder, product), ErrShopProductSoldOut)

	var orderCount int64
	require.NoError(t, db.Model(&models.Order{}).Where("product_id = ?", product.ProductID).Count(&orderCount).Error)
	require.Equal(t, int64(1), orderCount)

	updatedProduct, err := service.GetActiveProduct("product-stock", "shop-app")
	require.NoError(t, err)
	require.Equal(t, 1, updatedProduct.Sold)
}

func TestShopServiceReleaseReservedProductStock(t *testing.T) {
	db := setupShopServiceTestDB(t)
	service := NewShopService(db)
	require.NoError(t, db.Create(&models.Product{
		ProductID: "product-release-stock",
		AppID:     "shop-app",
		Name:      "Release Stock",
		Type:      models.ProductTypeTime,
		Price:     10,
		Status:    models.ProductStatusActive,
		Stock:     10,
		Sold:      4,
	}).Error)

	product, err := service.GetActiveProduct("product-release-stock", "shop-app")
	require.NoError(t, err)
	require.NoError(t, service.ReleaseReservedProductStock(product, 3))

	updatedProduct, err := service.GetActiveProduct("product-release-stock", "shop-app")
	require.NoError(t, err)
	require.Equal(t, 1, updatedProduct.Sold)
}

func TestShopServiceCreateOrderRetriesDuplicateOrderNo(t *testing.T) {
	db := setupShopServiceTestDB(t)
	service := NewShopService(db)
	require.NoError(t, db.Create(&models.Order{
		OrderID: "existing-order",
		OrderNo: "ORD-DUPLICATE",
		AppID:   "shop-app",
		Status:  models.OrderStatusPending,
	}).Error)

	previous := generateOrderNo
	attempt := 0
	generateOrderNo = func() string {
		attempt++
		if attempt == 1 {
			return "ORD-DUPLICATE"
		}
		return "ORD-UNIQUE"
	}
	t.Cleanup(func() {
		generateOrderNo = previous
	})

	order := &models.Order{
		AppID:       "shop-app",
		ProductID:   "product-retry",
		ProductName: "Retry Product",
		Status:      models.OrderStatusPending,
	}
	require.NoError(t, service.CreateOrder(order))
	require.Equal(t, "ORD-UNIQUE", order.OrderNo)
	require.Equal(t, 2, attempt)
}

func TestShopServiceGetOrderByNo(t *testing.T) {
	db := setupShopServiceTestDB(t)
	service := NewShopService(db)
	require.NoError(t, db.Create(&models.Order{
		OrderID:       "order-status",
		OrderNo:       "ORD-SHOP-STATUS",
		AppID:         "shop-app",
		ProductID:     "product-status",
		ProductName:   "Status Product",
		Quantity:      1,
		UnitPrice:     10,
		TotalAmount:   10,
		PaymentMethod: models.PaymentMethodAlipay,
		Status:        models.OrderStatusPaid,
		Source:        "shop",
	}).Error)

	order, err := service.GetOrderByNo("ORD-SHOP-STATUS")
	require.NoError(t, err)
	require.Equal(t, models.OrderStatusPaid, order.Status)
	require.Equal(t, "Status Product", order.ProductName)
}
