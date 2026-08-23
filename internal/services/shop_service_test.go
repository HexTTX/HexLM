/******************************************************************************
 *  File: internal/services/shop_service_test.go
 *  Description: Unit tests for shop_service module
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

package services

import (
	"strings"
	"sync"
	"testing"
	"time"

	"hexlm/database/models"
	"hexlm/internal/biztime"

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
		&models.PromotionUsage{},
		&models.LicenseUser{},
		&models.PaymentChannel{},
		&models.Order{},
		&models.ShopOrderAccess{},
		&models.PaymentLimitBucket{},
		&models.PaymentLimitReservation{},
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

func TestShopServicePromotionSwitchDisablesPublicPromotionEvaluation(t *testing.T) {
	db := setupShopServiceTestDB(t)
	service := NewShopService(db)
	now := time.Now().UTC()
	start, end := now.Add(-time.Hour), now.Add(time.Hour)
	app := &models.App{
		AppID: "promotion-disabled-app", UserID: "promotion-disabled-owner", Name: "Promotion Disabled",
		Status: "active", MarketEnabled: true, PromotionEnabled: false,
	}
	product := &models.Product{
		ProductID: "promotion-disabled-product", AppID: app.AppID, Name: "Promotion Disabled Product",
		Type: models.ProductTypeTime, TimeValue: 30, CardUsageType: models.CardUsageLogin, Price: 100, Status: models.ProductStatusActive,
	}
	require.NoError(t, db.Create(app).Error)
	require.NoError(t, db.Model(&models.App{}).Where("app_id = ?", app.AppID).Update("promotion_enabled", false).Error)
	require.NoError(t, db.Create(product).Error)
	require.NoError(t, db.Create(&models.Promotion{
		ChannelID: "promotion-disabled-coupon", AppID: app.AppID, UserID: app.UserID, Name: "Disabled Coupon",
		Code: "DISABLED20", Type: models.PromotionTypeCoupon, DiscountType: "percent", DiscountValue: 20,
		ApplyToProducts: "all", Status: models.PromotionStatusActive, StartAt: &start, EndAt: &end,
	}).Error)

	promotions, err := service.ListActivePromotions(app.AppID, now)
	require.NoError(t, err)
	require.Empty(t, promotions)

	baseQuote, err := service.QuoteGuestCheckout(product, now)
	require.NoError(t, err)
	require.Empty(t, baseQuote.PromotionID)
	require.EqualValues(t, 10000, baseQuote.AmountMinor)

	_, err = service.QuoteGuestCheckoutWithCode(product, "DISABLED20", now)
	require.ErrorIs(t, err, ErrShopPromotionDisabled)
}

func TestShopServiceQuoteGuestCheckoutWithPromotionCode(t *testing.T) {
	db := setupShopServiceTestDB(t)
	service := NewShopService(db)
	now := time.Now().UTC()
	start, end := now.Add(-time.Hour), now.Add(time.Hour)
	product := &models.Product{ProductID: "coupon-product", AppID: "coupon-app", Name: "Coupon", Type: models.ProductTypeTime, TimeValue: 30, Price: 100, Status: models.ProductStatusActive}
	require.NoError(t, db.Create(product).Error)
	require.NoError(t, db.Create(&models.Promotion{
		ChannelID: "coupon-promotion", AppID: "coupon-app", UserID: "admin", Name: "Welcome", Code: "WELCOME10",
		Type: models.PromotionTypeCoupon, DiscountType: "percent", DiscountValue: 10, ApplyToProducts: "all",
		Status: models.PromotionStatusActive, StartAt: &start, EndAt: &end,
	}).Error)

	quote, err := service.QuoteGuestCheckoutWithCode(product, "welcome10", now)
	require.NoError(t, err)
	require.Equal(t, "coupon-promotion", quote.PromotionID)
	require.Equal(t, "WELCOME10", quote.PromotionCode)
	require.EqualValues(t, 9000, quote.AmountMinor)

	_, err = service.QuoteGuestCheckoutWithCode(product, "NOPE", now)
	require.ErrorIs(t, err, ErrShopPromotionCodeInvalid)
}

func TestShopServiceGuestCouponOrderRecomputesCodeQuoteForQuantity(t *testing.T) {
	db := setupShopServiceTestDB(t)
	service := NewShopService(db)
	now := time.Now().UTC()
	start, end := now.Add(-time.Hour), now.Add(time.Hour)
	app := &models.App{
		AppID: "coupon-order-app", UserID: "coupon-order-owner", Name: "Coupon Order App",
		Status: "active", MarketEnabled: true, LifecycleState: "active",
	}
	product := &models.Product{
		ProductID: "coupon-order-product", AppID: app.AppID, Name: "Coupon Order Product",
		Type: models.ProductTypeCombo, TimeValue: 60, PointsValue: 3, CardUsageType: models.CardUsageLogin,
		Price: 100, Stock: 10, Status: models.ProductStatusActive, MaxQuantityPerOrder: 2,
	}
	channel := &models.PaymentChannel{
		ID: "coupon-order-channel", UserID: app.UserID, Name: "Coupon Order Channel",
		Code: "alipay", Type: "online", Status: models.PaymentChannelStatusActive, HealthStatus: "healthy",
	}
	require.NoError(t, db.Create(app).Error)
	require.NoError(t, db.Create(product).Error)
	require.NoError(t, db.Create(channel).Error)
	require.NoError(t, db.Create(&models.Promotion{
		ChannelID: "coupon-order-promotion", AppID: app.AppID, UserID: app.UserID, Name: "Coupon Order Promotion", Code: "ORDER20",
		Type: models.PromotionTypeCoupon, DiscountType: "percent", DiscountValue: 20, ApplyToProducts: "all",
		GiftTime: 5, GiftPoints: 7,
		Status: models.PromotionStatusActive, StartAt: &start, EndAt: &end,
	}).Error)

	quote, err := service.QuoteGuestCheckoutWithCode(product, "ORDER20", now)
	require.NoError(t, err)
	quote, err = QuoteGuestCheckoutForQuantity(quote, 2)
	require.NoError(t, err)
	require.EqualValues(t, 16000, quote.AmountMinor)

	order := &models.Order{
		AppID: app.AppID, ProductID: product.ProductID, Quantity: 2,
		PaymentMethod: channel.Code, Status: models.OrderStatusPending, Source: "shop",
	}
	require.NoError(t, service.createOrderAndReserveProductWithPromotion(order, quote.PromotionID, now, &quote, nil, channel))
	require.EqualValues(t, 16000, order.TotalAmountMinor)
	require.Equal(t, 40.0, order.DiscountAmount)
	require.Equal(t, 160.0, order.TotalAmount)
	require.Equal(t, 130, order.TimeValue)
	require.Equal(t, 20, order.PointsValue)
	var usage models.PromotionUsage
	require.NoError(t, db.Where("order_id = ?", order.OrderID).First(&usage).Error)
	require.Equal(t, 40.0, usage.DiscountAmount)
}

func TestShopServiceGuestQuoteRejectsExpiredExpectedQuote(t *testing.T) {
	now := time.Date(2026, 8, 23, 10, 0, 0, 0, time.UTC)
	expected := ShopGuestQuote{AmountMinor: 1000, Currency: "CNY", ExpiresAt: now.Add(-time.Second), CheckoutAvailable: true}
	actual := ShopGuestQuote{AmountMinor: 1000, Currency: "CNY", ExpiresAt: now.Add(time.Minute), CheckoutAvailable: true}
	require.False(t, guestQuoteMatches(expected, actual, now))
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
		TimeValue: 43200,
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
		TimeValue:     product.TimeValue,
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

func TestShopServiceCreateOrderRejectsInvalidCardContract(t *testing.T) {
	db := setupShopServiceTestDB(t)
	service := NewShopService(db)
	order := &models.Order{
		AppID:         "shop-contract-app",
		ProductType:   models.ProductTypeTime,
		CardUsageType: models.CardUsageLogin,
		Status:        models.OrderStatusPending,
	}

	require.ErrorIs(t, service.CreateOrder(order), ErrInvalidProductCardContract)
	var count int64
	require.NoError(t, db.Model(&models.Order{}).Count(&count).Error)
	require.Zero(t, count)
}

func TestShopServiceCreateOrderAndReserveProductRejectsSoldOut(t *testing.T) {
	db := setupShopServiceTestDB(t)
	service := NewShopService(db)
	require.NoError(t, db.Create(&models.Product{
		ProductID: "product-stock",
		AppID:     "shop-app",
		Name:      "Stock",
		Type:      models.ProductTypeTime,
		TimeValue: 43200,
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

func TestShopServiceCheckoutPersistsConcreteChannelAndRejectsForeignOwnerBeforeStockWrite(t *testing.T) {
	db := setupShopServiceTestDB(t)
	service := NewShopService(db)
	require.NoError(t, db.Create(&models.App{AppID: "shop-channel-app", UserID: "shop-owner-a", Name: "Channel App", Status: "active"}).Error)
	product := &models.Product{ProductID: "shop-channel-product", AppID: "shop-channel-app", Name: "Channel Product", Type: models.ProductTypeTime, TimeValue: 43200, Price: 10, Stock: 2, Status: models.ProductStatusActive}
	require.NoError(t, db.Create(product).Error)
	validChannel := &models.PaymentChannel{ID: "shop-channel-a", UserID: "shop-owner-a", Name: "A Alipay", Code: "alipay", Type: "online", Status: models.PaymentChannelStatusActive}
	foreignChannel := &models.PaymentChannel{ID: "shop-channel-b", UserID: "shop-owner-b", Name: "B Alipay", Code: "alipay", Type: "online", Status: models.PaymentChannelStatusActive}
	require.NoError(t, db.Create([]*models.PaymentChannel{validChannel, foreignChannel}).Error)

	foreignOrder := &models.Order{AppID: product.AppID, ProductID: product.ProductID, Quantity: 1, UnitPrice: product.Price, TotalAmount: product.Price, PaymentMethod: foreignChannel.Code, Status: models.OrderStatusPending, Source: "shop"}
	require.ErrorIs(t, service.CreateOrderAndReserveProduct(foreignOrder, product, foreignChannel), ErrPaymentChannelMissing)
	var orderCount int64
	require.NoError(t, db.Model(&models.Order{}).Where("app_id = ?", product.AppID).Count(&orderCount).Error)
	require.Zero(t, orderCount)
	var storedProduct models.Product
	require.NoError(t, db.First(&storedProduct, "product_id = ?", product.ProductID).Error)
	require.Zero(t, storedProduct.Sold)

	validOrder := &models.Order{AppID: product.AppID, ProductID: product.ProductID, Quantity: 1, UnitPrice: product.Price, TotalAmount: product.Price, PaymentMethod: validChannel.Code, Status: models.OrderStatusPending, Source: "shop"}
	require.NoError(t, service.CreateOrderAndReserveProduct(validOrder, product, validChannel))
	var paymentChannelID string
	require.NoError(t, db.Raw("SELECT payment_channel_id FROM orders WHERE order_id = ?", validOrder.OrderID).Scan(&paymentChannelID).Error)
	require.Equal(t, validChannel.ID, paymentChannelID)
}

func TestShopServiceGuestCheckoutRejectsDeletingAppBeforeWritingReservations(t *testing.T) {
	db := setupShopServiceTestDB(t)
	service := NewShopService(db)
	app := &models.App{
		AppID: "shop-deleting-app", UserID: "shop-deleting-owner", Name: "Deleting Shop",
		Status: "active", MarketEnabled: true, LifecycleState: "deleting", LifecycleFence: 4,
	}
	product := &models.Product{
		ProductID: "shop-deleting-product", AppID: app.AppID, Name: "Deleting Product",
		Type: models.ProductTypeTime, TimeValue: 60, CardUsageType: models.CardUsageLogin,
		Price: 10, Stock: 5, Status: models.ProductStatusActive,
	}
	channel := &models.PaymentChannel{
		ID: "shop-deleting-channel", UserID: app.UserID, Name: "Deleting Channel",
		Code: "alipay", Type: "online", Status: models.PaymentChannelStatusActive, HealthStatus: "healthy",
	}
	require.NoError(t, db.Create(app).Error)
	require.NoError(t, db.Create(product).Error)
	require.NoError(t, db.Create(channel).Error)
	quote, err := service.QuoteGuestCheckout(product, time.Now().UTC())
	require.NoError(t, err)
	order := &models.Order{
		AppID: app.AppID, ProductID: product.ProductID, Quantity: 1,
		UnitPrice: product.Price, TotalAmount: product.Price,
		PaymentMethod: channel.Code, Status: models.OrderStatusPending, Source: "shop",
	}

	err = service.createOrderAndReserveProduct(order, product, &quote, nil, channel)
	require.ErrorIs(t, err, ErrShopAppUnavailable)

	var orderCount, reservationCount int64
	require.NoError(t, db.Model(&models.Order{}).Where("app_id = ?", app.AppID).Count(&orderCount).Error)
	require.NoError(t, db.Model(&models.PaymentLimitReservation{}).Count(&reservationCount).Error)
	require.Zero(t, orderCount)
	require.Zero(t, reservationCount)
	var storedProduct models.Product
	require.NoError(t, db.First(&storedProduct, "product_id = ?", product.ProductID).Error)
	require.Zero(t, storedProduct.Sold)
}

func TestShopServiceGuestCheckoutCopiesLockedAppLifecycleFence(t *testing.T) {
	db := setupShopServiceTestDB(t)
	service := NewShopService(db)
	app := &models.App{
		AppID: "shop-fenced-app", UserID: "shop-fenced-owner", Name: "Fenced Shop",
		Status: "active", MarketEnabled: true, LifecycleState: "active", LifecycleFence: 7,
	}
	product := &models.Product{
		ProductID: "shop-fenced-product", AppID: app.AppID, Name: "Fenced Product",
		Type: models.ProductTypeTime, TimeValue: 60, CardUsageType: models.CardUsageLogin,
		Price: 10, Stock: 5, Status: models.ProductStatusActive,
	}
	channel := &models.PaymentChannel{
		ID: "shop-fenced-channel", UserID: app.UserID, Name: "Fenced Channel",
		Code: "alipay", Type: "online", Status: models.PaymentChannelStatusActive, HealthStatus: "healthy",
	}
	require.NoError(t, db.Create(app).Error)
	require.NoError(t, db.Create(product).Error)
	require.NoError(t, db.Create(channel).Error)
	quote, err := service.QuoteGuestCheckout(product, time.Now().UTC())
	require.NoError(t, err)
	order := &models.Order{
		AppID: app.AppID, ProductID: product.ProductID, Quantity: 1,
		UnitPrice: product.Price, TotalAmount: product.Price,
		PaymentMethod: channel.Code, Status: models.OrderStatusPending, Source: "shop",
	}

	require.NoError(t, service.createOrderAndReserveProduct(order, product, &quote, nil, channel))
	var stored models.Order
	require.NoError(t, db.First(&stored, "order_id = ?", order.OrderID).Error)
	require.Equal(t, int64(7), stored.LifecycleFence)
}

func TestShopServiceGuestCheckoutPersistsCompatiblePromotionGifts(t *testing.T) {
	testCases := []struct {
		name          string
		productType   string
		promotionType string
		timeValue     int
		pointsValue   int
		giftTime      int
		giftPoints    int
		wantTime      int
		wantPoints    int
	}{
		{
			name: "time gift", productType: models.ProductTypeTime, promotionType: models.PromotionTypeGift,
			timeValue: 30, giftTime: 7, wantTime: 37,
		},
		{
			name: "points gift", productType: models.ProductTypePoints, promotionType: models.PromotionTypeGift,
			pointsValue: 10, giftPoints: 11, wantPoints: 21,
		},
		{
			name: "combo bundle", productType: models.ProductTypeCombo, promotionType: models.PromotionTypeBundle,
			timeValue: 30, pointsValue: 10, giftTime: 7, giftPoints: 11, wantTime: 37, wantPoints: 21,
		},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			db := setupShopServiceTestDB(t)
			service := NewShopService(db)
			now := time.Now().UTC()
			endAt := now.Add(time.Hour)
			appID := "shop-promotion-gift-" + testCase.productType
			productID := "product-promotion-gift-" + testCase.productType
			promotionID := "promotion-gift-" + testCase.productType

			require.NoError(t, db.Create(&models.App{
				AppID: appID, UserID: "owner-" + appID, Name: "Gift Shop",
				Status: "active", MarketEnabled: true, LifecycleState: "active",
			}).Error)
			product := &models.Product{
				ProductID: productID, AppID: appID, Name: "Gift Product",
				Type: testCase.productType, TimeValue: testCase.timeValue, PointsValue: testCase.pointsValue,
				CardUsageType: models.CardUsageLogin, Price: 20, Stock: 1, Status: models.ProductStatusActive,
			}
			require.NoError(t, db.Create(product).Error)
			require.NoError(t, db.Create(&models.Promotion{
				ChannelID: promotionID, AppID: appID, UserID: "owner-" + appID, Name: "Guest Gift",
				Type: testCase.promotionType, DiscountType: "fixed", DiscountValue: 5,
				GiftTime: testCase.giftTime, GiftPoints: testCase.giftPoints,
				ApplyToProducts: "all", ApplyToUsers: "all", Status: models.PromotionStatusActive, EndAt: &endAt,
			}).Error)

			quote, err := service.QuoteGuestCheckout(product, now)
			require.NoError(t, err)
			require.Equal(t, promotionID, quote.PromotionID)
			require.Equal(t, int64(1500), quote.AmountMinor)

			order := &models.Order{
				AppID: appID, ProductID: productID, Quantity: 1,
				PaymentMethod: models.PaymentMethodAlipay, Status: models.OrderStatusPending, Source: "shop",
			}
			require.NoError(t, service.createOrderAndReserveProductWithPromotion(order, promotionID, now, &quote, nil))
			require.Equal(t, testCase.wantTime, order.TimeValue)
			require.Equal(t, testCase.wantPoints, order.PointsValue)
			require.NoError(t, ValidateProductCardContract(ProductCardContractFromOrder(order)))

			var stored models.Order
			require.NoError(t, db.First(&stored, "order_id = ?", order.OrderID).Error)
			require.Equal(t, testCase.wantTime, stored.TimeValue)
			require.Equal(t, testCase.wantPoints, stored.PointsValue)
			require.NoError(t, ValidateProductCardContract(ProductCardContractFromOrder(&stored)))
		})
	}
}

func TestShopServiceGuestCheckoutSelectsStableLowestBundleQuote(t *testing.T) {
	db := setupShopServiceTestDB(t)
	service := NewShopService(db)
	now := time.Now().UTC()
	endAt := now.Add(time.Hour)
	product := &models.Product{
		ProductID: "product-stable-bundle", AppID: "shop-stable-bundle", Name: "Stable Bundle",
		Type: models.ProductTypeCombo, TimeValue: 30, PointsValue: 10, CardUsageType: models.CardUsageLogin,
		Price: 20, Stock: 1, Status: models.ProductStatusActive,
	}
	require.NoError(t, db.Create(product).Error)
	require.NoError(t, db.Create(&[]models.Promotion{
		{
			ChannelID: "promotion-z-gift", AppID: product.AppID, UserID: "owner-stable-bundle", Name: "Higher Gift",
			Type: models.PromotionTypeGift, DiscountType: "fixed", DiscountValue: 4, GiftTime: 1,
			ApplyToProducts: "all", ApplyToUsers: "all", Status: models.PromotionStatusActive, EndAt: &endAt,
		},
		{
			ChannelID: "promotion-z-bundle", AppID: product.AppID, UserID: "owner-stable-bundle", Name: "Lowest Z",
			Type: models.PromotionTypeBundle, DiscountType: "fixed", DiscountValue: 5, GiftTime: 2, GiftPoints: 2,
			ApplyToProducts: "all", ApplyToUsers: "all", Status: models.PromotionStatusActive, EndAt: &endAt,
		},
		{
			ChannelID: "promotion-a-bundle", AppID: product.AppID, UserID: "owner-stable-bundle", Name: "Lowest A",
			Type: models.PromotionTypeBundle, DiscountType: "fixed", DiscountValue: 5, GiftTime: 3, GiftPoints: 3,
			ApplyToProducts: "all", ApplyToUsers: "all", Status: models.PromotionStatusActive, EndAt: &endAt,
		},
	}).Error)

	for range 3 {
		quote, err := service.QuoteGuestCheckout(product, now)
		require.NoError(t, err)
		require.Equal(t, "promotion-a-bundle", quote.PromotionID)
		require.Equal(t, int64(1500), quote.AmountMinor)
	}
}

func TestShopServiceGuestCheckoutRejectsPromotionGiftsForUnbindProduct(t *testing.T) {
	testCases := []struct {
		name          string
		promotionType string
		giftTime      int
		giftPoints    int
	}{
		{name: "gift time", promotionType: models.PromotionTypeGift, giftTime: 1},
		{name: "gift points", promotionType: models.PromotionTypeGift, giftPoints: 1},
		{name: "bundle gifts", promotionType: models.PromotionTypeBundle, giftTime: 1, giftPoints: 1},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			db := setupShopServiceTestDB(t)
			service := NewShopService(db)
			now := time.Now().UTC()
			product := &models.Product{
				ProductID: "product-unbind-gift", AppID: "shop-unbind-gift", Name: "Unbind Gift",
				Type: models.ProductTypeUnbind, CardUsageType: models.CardUsageUnbind, UnbindQuota: 1,
				Price: 20, Stock: 1, Status: models.ProductStatusActive,
			}
			require.NoError(t, db.Create(product).Error)
			require.NoError(t, db.Create(&models.Promotion{
				ChannelID: "promotion-unbind-gift", AppID: product.AppID, UserID: "owner-unbind-gift", Name: "Invalid Gift",
				Type: testCase.promotionType, DiscountType: "fixed", DiscountValue: 5,
				GiftTime: testCase.giftTime, GiftPoints: testCase.giftPoints,
				ApplyToProducts: "all", ApplyToUsers: "all", Status: models.PromotionStatusActive,
			}).Error)

			quote, err := service.QuoteGuestCheckout(product, now)
			require.NoError(t, err)
			require.Empty(t, quote.PromotionID)
			require.Equal(t, int64(2000), quote.AmountMinor)
		})
	}
}

func TestShopServiceListsOnlyChannelsApplicableToAuthoritativeAmount(t *testing.T) {
	db := setupShopServiceTestDB(t)
	service := NewShopService(db)
	channels := []models.PaymentChannel{
		{ID: "channel-applicable", UserID: "shop-channel-owner", Name: "Applicable", Code: "alipay", Type: "online", Status: models.PaymentChannelStatusActive, HealthStatus: "healthy", MinAmount: 1, MaxAmount: 20},
		{ID: "channel-too-small", UserID: "shop-channel-owner", Name: "Too Small", Code: "wxpay", Type: "online", Status: models.PaymentChannelStatusActive, HealthStatus: "healthy", MinAmount: 1, MaxAmount: 5},
		{ID: "channel-too-large", UserID: "shop-channel-owner", Name: "Too Large", Code: "wechat", Type: "online", Status: models.PaymentChannelStatusActive, HealthStatus: "healthy", MinAmount: 15, MaxAmount: 50},
		{ID: "channel-daily-exhausted", UserID: "shop-channel-owner", Name: "Daily Exhausted", Code: "alipay", Type: "online", Status: models.PaymentChannelStatusActive, HealthStatus: "healthy", MinAmount: 1, MaxAmount: 50, Config: `{"channel_daily_limit":15}`},
	}
	require.NoError(t, db.Create(&channels).Error)
	require.NoError(t, db.Create(&models.PaymentLimitBucket{
		BusinessDate: biztime.ToBizDateStr(time.Now()), ScopeType: models.PaymentLimitScopeChannel,
		ScopeKey: "channel-daily-exhausted", ReservedAmount: 600,
	}).Error)

	applicable, err := service.ListApplicablePublicShopPaymentChannels("shop-channel-owner", 1000)
	require.NoError(t, err)
	require.Len(t, applicable, 1)
	require.Equal(t, "channel-applicable", applicable[0].ID)
}

func TestReviewFUL020CancelPendingOrderReleasesPaymentLimitReservationOnlyOnce(t *testing.T) {
	db := setupShopServiceTestDB(t)
	service := NewShopService(db)
	const businessDate = "2026-07-30"
	const buyerKey = "buyer-ful020-cancel"
	const channelKey = "channel-ful020-cancel"
	order := &models.Order{
		OrderID:       "order-ful020-cancel",
		OrderNo:       "ORD-FUL020-CANCEL",
		AppID:         "shop-app",
		Username:      buyerKey,
		PaymentMethod: channelKey,
		Quantity:      1,
		TotalAmount:   60,
		Status:        models.OrderStatusPending,
		Source:        "shop",
	}
	require.NoError(t, db.Create(order).Error)
	seedReviewFUL020Reservation(t, db, businessDate, buyerKey, channelKey, order, 6000)

	require.NoError(t, service.CancelPendingOrderAndReleaseReservations(order))
	require.NoError(t, service.CancelPendingOrderAndReleaseReservations(order))
	requireReviewFUL020BucketAmounts(t, db, businessDate, buyerKey, channelKey, 0, 0)
	requireReviewFUL020ReservationStatus(t, db, order.OrderID, "released")
}

func TestReviewFUL020ShopCheckoutRollsBackOrderAndStockWhenPaymentLimitIsReserved(t *testing.T) {
	previousConfig := DefaultPaymentLimitConfig
	DefaultPaymentLimitConfig = PaymentLimitConfig{
		MinAmount:          1,
		MaxAmount:          100,
		UserDailyLimit:     100,
		ChannelDailyLimit:  100,
		PlatformDailyLimit: 100,
	}
	t.Cleanup(func() { DefaultPaymentLimitConfig = previousConfig })

	db := setupShopServiceTestDB(t)
	service := NewShopService(db)
	require.NoError(t, db.Create(&models.App{AppID: "shop-app", UserID: "admin-shop", Name: "Shop App", Status: "active"}).Error)
	product := &models.Product{
		ProductID: "product-ful020-payment-limit", AppID: "shop-app", Name: "Payment Limit Product",
		Type: models.ProductTypeTime, TimeValue: 43200, Price: 60, Status: models.ProductStatusActive,
	}
	channel := &models.PaymentChannel{
		ID: "channel-ful020-payment-limit", UserID: "admin-shop", Name: "Payment Limit Channel",
		Code: "ful020-payment-limit", Type: "online", Status: models.PaymentChannelStatusActive,
		MinAmount: 1, MaxAmount: 100, Config: `{"channel_daily_limit":100}`,
	}
	require.NoError(t, db.Create(product).Error)
	require.NoError(t, db.Create(channel).Error)

	first := &models.Order{
		AppID: product.AppID, ProductID: product.ProductID, ProductName: product.Name, ProductType: product.Type,
		Username: "buyer-ful020-shop", Quantity: 1, UnitPrice: product.Price, TotalAmount: product.Price,
		PaymentMethod: channel.Code, Status: models.OrderStatusPending, Source: "shop",
	}
	second := &models.Order{
		AppID: product.AppID, ProductID: product.ProductID, ProductName: product.Name, ProductType: product.Type,
		Username: "buyer-ful020-shop", Quantity: 1, UnitPrice: product.Price, TotalAmount: product.Price,
		PaymentMethod: channel.Code, Status: models.OrderStatusPending, Source: "shop",
	}
	require.NoError(t, service.CreateOrderAndReserveProduct(first, product, channel))
	require.ErrorIs(t, service.CreateOrderAndReserveProduct(second, product, channel), ErrDailyLimitExceeded)

	var orderCount int64
	require.NoError(t, db.Model(&models.Order{}).Where("product_id = ?", product.ProductID).Count(&orderCount).Error)
	require.Equal(t, int64(1), orderCount)
	var storedProduct models.Product
	require.NoError(t, db.Where("product_id = ?", product.ProductID).First(&storedProduct).Error)
	require.Equal(t, 1, storedProduct.Sold)
	var reservationCount int64
	require.NoError(t, db.Model(&models.PaymentLimitReservation{}).Count(&reservationCount).Error)
	require.Equal(t, int64(1), reservationCount)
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

func TestShopServiceDoesNotRenumberManagedOrderWithPinnedOrderNo(t *testing.T) {
	db := setupShopServiceTestDB(t)
	service := NewShopService(db)
	require.NoError(t, db.Create(&models.Order{
		OrderID: "existing-managed-order-number",
		OrderNo: "ORD-MANAGED-PINNED",
		AppID:   "shop-app",
		Status:  models.OrderStatusPending,
	}).Error)

	previous := generateOrderNo
	generated := 0
	generateOrderNo = func() string {
		generated++
		return "ORD-MANAGED-MUST-NOT-USE"
	}
	t.Cleanup(func() { generateOrderNo = previous })

	order := &models.Order{
		OrderNo:             "ORD-MANAGED-PINNED",
		AppID:               "shop-app",
		ProductID:           "product-managed-pinned",
		ProductName:         "Managed Pinned Product",
		ProductType:         models.ProductTypeTime,
		CardUsageType:       models.CardUsageLogin,
		TimeValue:           60,
		Status:              models.OrderStatusPending,
		Source:              "shop",
		ShopContractVersion: 1,
	}

	err := service.CreateOrder(order)
	require.ErrorIs(t, err, ErrShopOrderNoConflict)
	require.Equal(t, "ORD-MANAGED-PINNED", order.OrderNo)
	require.Zero(t, generated)

	var count int64
	require.NoError(t, db.Model(&models.Order{}).Where("order_no = ?", "ORD-MANAGED-PINNED").Count(&count).Error)
	require.EqualValues(t, 1, count)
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

func TestShopServicePromotionCheckoutRejectsProductOutsideScope(t *testing.T) {
	db := setupShopServiceTestDB(t)
	service := NewShopService(db)
	now := time.Now()
	startAt := now.Add(-time.Hour)
	endAt := now.Add(time.Hour)

	require.NoError(t, db.Create(&models.Product{
		ProductID: "product-promotion-scope",
		AppID:     "shop-app",
		Name:      "Scoped Product",
		Type:      models.ProductTypeTime,
		Price:     20,
		Status:    models.ProductStatusActive,
		Stock:     1,
	}).Error)
	require.NoError(t, db.Create(&models.Promotion{
		ChannelID:       "promotion-product-scope",
		AppID:           "shop-app",
		UserID:          "admin-shop",
		Name:            "Other Product Only",
		Type:            models.PromotionTypeDiscount,
		DiscountType:    "fixed",
		DiscountValue:   5,
		ApplyToProducts: `["another-product"]`,
		Status:          models.PromotionStatusActive,
		StartAt:         &startAt,
		EndAt:           &endAt,
	}).Error)

	order := &models.Order{
		AppID:         "shop-app",
		ProductID:     "product-promotion-scope",
		Quantity:      1,
		PaymentMethod: models.PaymentMethodAlipay,
		Status:        models.OrderStatusPending,
		Source:        "shop",
	}

	err := service.CreateOrderAndReserveProductWithPromotion(order, "promotion-product-scope", now)
	require.ErrorIs(t, err, ErrShopPromotionProductNotEligible)

	var orderCount int64
	require.NoError(t, db.Model(&models.Order{}).Count(&orderCount).Error)
	require.Zero(t, orderCount)

	var product models.Product
	require.NoError(t, db.Where("product_id = ?", "product-promotion-scope").First(&product).Error)
	require.Zero(t, product.Sold)
}

func TestShopServicePromotionCheckoutRequiresBuyerForVIPScope(t *testing.T) {
	db := setupShopServiceTestDB(t)
	service := NewShopService(db)
	now := time.Now()
	startAt := now.Add(-time.Hour)
	endAt := now.Add(time.Hour)

	require.NoError(t, db.Create(&models.Product{
		ProductID: "product-promotion-vip",
		AppID:     "shop-app",
		Name:      "VIP Product",
		Type:      models.ProductTypeTime,
		Price:     20,
		Status:    models.ProductStatusActive,
		Stock:     1,
	}).Error)
	require.NoError(t, db.Create(&models.Promotion{
		ChannelID:       "promotion-vip",
		AppID:           "shop-app",
		UserID:          "admin-shop",
		Name:            "VIP Only",
		Type:            models.PromotionTypeDiscount,
		DiscountType:    "fixed",
		DiscountValue:   5,
		ApplyToProducts: "all",
		ApplyToUsers:    "vip",
		Status:          models.PromotionStatusActive,
		StartAt:         &startAt,
		EndAt:           &endAt,
	}).Error)

	err := service.CreateOrderAndReserveProductWithPromotion(&models.Order{
		AppID:         "shop-app",
		ProductID:     "product-promotion-vip",
		Quantity:      1,
		PaymentMethod: models.PaymentMethodAlipay,
		Status:        models.OrderStatusPending,
		Source:        "shop",
	}, "promotion-vip", now)
	require.ErrorIs(t, err, ErrShopPromotionBuyerRequired)
}

func TestShopServicePromotionCheckoutStoresUsageAndGifts(t *testing.T) {
	db := setupShopServiceTestDB(t)
	service := NewShopService(db)
	now := time.Now()
	startAt := now.Add(-time.Hour)
	endAt := now.Add(time.Hour)

	require.NoError(t, db.Create(&models.Product{
		ProductID:   "product-promotion-gift",
		AppID:       "shop-app",
		Name:        "Gift Product",
		Type:        models.ProductTypeCombo,
		Price:       20,
		TimeValue:   30,
		PointsValue: 10,
		Status:      models.ProductStatusActive,
		Stock:       2,
	}).Error)
	require.NoError(t, db.Create(&models.Promotion{
		ChannelID:       "promotion-gift",
		AppID:           "shop-app",
		UserID:          "admin-shop",
		Name:            "Gift Promotion",
		Type:            models.PromotionTypeDiscount,
		DiscountType:    "fixed",
		DiscountValue:   5,
		GiftTime:        7,
		GiftPoints:      11,
		ApplyToProducts: "all",
		ApplyToUsers:    "all",
		MaxUsageTotal:   1,
		Status:          models.PromotionStatusActive,
		StartAt:         &startAt,
		EndAt:           &endAt,
	}).Error)

	order := &models.Order{
		AppID:         "shop-app",
		ProductID:     "product-promotion-gift",
		Quantity:      1,
		PaymentMethod: models.PaymentMethodAlipay,
		Status:        models.OrderStatusPending,
		Source:        "shop",
	}
	require.NoError(t, service.CreateOrderAndReserveProductWithPromotion(order, "promotion-gift", now))

	require.Equal(t, 15.0, order.TotalAmount)
	require.Equal(t, 5.0, order.DiscountAmount)
	require.Equal(t, 37, order.TimeValue)
	require.Equal(t, 21, order.PointsValue)
	require.NotEmpty(t, order.OrderID)

	var usage models.PromotionUsage
	require.NoError(t, db.Where("order_id = ?", order.OrderID).First(&usage).Error)
	require.Equal(t, "promotion-gift", usage.PromotionID)
	require.Equal(t, 5.0, usage.DiscountAmount)
	require.Equal(t, 7, usage.GiftTime)
	require.Equal(t, 11, usage.GiftPoints)
	require.Equal(t, models.PromotionUsageStatusReserved, usage.Status)

	var promotion models.Promotion
	require.NoError(t, db.Where("channel_id = ?", "promotion-gift").First(&promotion).Error)
	require.Equal(t, 1, promotion.UsageCount)
	require.Equal(t, 5.0, promotion.TotalSaving)

	var product models.Product
	require.NoError(t, db.Where("product_id = ?", "product-promotion-gift").First(&product).Error)
	require.Equal(t, 1, product.Sold)
}

func TestShopServiceQuotePromotionCheckoutReturnsDiscountedTotal(t *testing.T) {
	db := setupShopServiceTestDB(t)
	service := NewShopService(db)
	now := time.Now()
	startAt := now.Add(-time.Hour)
	endAt := now.Add(time.Hour)

	require.NoError(t, db.Create(&models.Product{
		ProductID: "product-promotion-quote",
		AppID:     "shop-app",
		Name:      "Quoted Promotion Product",
		Type:      models.ProductTypeTime,
		TimeValue: 43200,
		Price:     20,
		Status:    models.ProductStatusActive,
	}).Error)
	require.NoError(t, db.Create(&models.Promotion{
		ChannelID:       "promotion-quote",
		AppID:           "shop-app",
		UserID:          "admin-shop",
		Name:            "Quoted Promotion",
		Type:            models.PromotionTypeDiscount,
		DiscountType:    "fixed",
		DiscountValue:   5,
		ApplyToProducts: "all",
		ApplyToUsers:    "all",
		Status:          models.PromotionStatusActive,
		StartAt:         &startAt,
		EndAt:           &endAt,
	}).Error)

	total, err := service.QuotePromotionCheckout(&models.Order{
		AppID:     "shop-app",
		ProductID: "product-promotion-quote",
	}, "promotion-quote", now)
	require.NoError(t, err)
	require.Equal(t, 15.0, total)
}

func TestShopServiceQuotePromotionCheckoutRejectsInvalidProductContract(t *testing.T) {
	db := setupShopServiceTestDB(t)
	service := NewShopService(db)
	now := time.Now()
	startAt := now.Add(-time.Hour)
	endAt := now.Add(time.Hour)
	require.NoError(t, db.Create(&models.Product{
		ProductID: "product-promotion-invalid-contract",
		AppID:     "shop-app",
		Name:      "Invalid Product",
		Type:      models.ProductTypeTime,
		Price:     20,
		Status:    models.ProductStatusActive,
	}).Error)
	require.NoError(t, db.Create(&models.Promotion{
		ChannelID:       "promotion-invalid-contract",
		AppID:           "shop-app",
		UserID:          "admin-shop",
		Name:            "Invalid Product Promo",
		Type:            models.PromotionTypeDiscount,
		DiscountType:    "fixed",
		DiscountValue:   5,
		ApplyToProducts: "all",
		ApplyToUsers:    "all",
		Status:          models.PromotionStatusActive,
		StartAt:         &startAt,
		EndAt:           &endAt,
	}).Error)

	_, err := service.QuotePromotionCheckout(&models.Order{
		AppID:     "shop-app",
		ProductID: "product-promotion-invalid-contract",
	}, "promotion-invalid-contract", now)
	require.ErrorIs(t, err, ErrInvalidProductCardContract)
}

func TestShopServiceQuotePromotionCheckoutRejectsGiftAdjustedInvalidContract(t *testing.T) {
	db := setupShopServiceTestDB(t)
	service := NewShopService(db)
	now := time.Now()
	startAt := now.Add(-time.Hour)
	endAt := now.Add(time.Hour)

	require.NoError(t, db.Create(&models.Product{
		ProductID:     "product-promotion-gift-invalid",
		AppID:         "shop-app",
		Name:          "Unbind Product",
		Type:          models.ProductTypeUnbind,
		CardUsageType: models.CardUsageUnbind,
		UnbindQuota:   1,
		Price:         20,
		Status:        models.ProductStatusActive,
	}).Error)
	require.NoError(t, db.Create(&models.Promotion{
		ChannelID:       "promotion-gift-invalid",
		AppID:           "shop-app",
		UserID:          "admin-shop",
		Name:            "Invalid Gift Promotion",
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

	_, err := service.QuotePromotionCheckout(&models.Order{
		AppID:     "shop-app",
		ProductID: "product-promotion-gift-invalid",
	}, "promotion-gift-invalid", now)
	require.ErrorIs(t, err, ErrInvalidProductCardContract)
}

func TestShopServicePromotionCheckoutRejectsNonVIPBuyer(t *testing.T) {
	db := setupShopServiceTestDB(t)
	service := NewShopService(db)
	now := time.Now()
	startAt := now.Add(-time.Hour)
	endAt := now.Add(time.Hour)

	require.NoError(t, db.Create(&models.Product{
		ProductID: "product-non-vip",
		AppID:     "shop-app",
		Name:      "VIP Product",
		Type:      models.ProductTypeTime,
		Price:     20,
		Status:    models.ProductStatusActive,
		Stock:     1,
	}).Error)
	require.NoError(t, db.Create(&models.LicenseUser{
		UserID:   "buyer-non-vip",
		AppID:    "shop-app",
		Username: "buyer-non-vip",
		VipLevel: 0,
		Status:   models.UserStatusActive,
	}).Error)
	require.NoError(t, db.Create(&models.Promotion{
		ChannelID:       "promotion-vip-eligibility",
		AppID:           "shop-app",
		UserID:          "admin-shop",
		Name:            "VIP Eligibility",
		Type:            models.PromotionTypeDiscount,
		DiscountType:    "fixed",
		DiscountValue:   5,
		ApplyToProducts: "all",
		ApplyToUsers:    "vip",
		Status:          models.PromotionStatusActive,
		StartAt:         &startAt,
		EndAt:           &endAt,
	}).Error)

	err := service.CreateOrderAndReserveProductWithPromotion(&models.Order{
		AppID:         "shop-app",
		ProductID:     "product-non-vip",
		Username:      "buyer-non-vip",
		Quantity:      1,
		PaymentMethod: models.PaymentMethodAlipay,
		Status:        models.OrderStatusPending,
		Source:        "shop",
	}, "promotion-vip-eligibility", now)
	require.ErrorIs(t, err, ErrShopPromotionUserNotEligible)

	var orderCount int64
	require.NoError(t, db.Model(&models.Order{}).Count(&orderCount).Error)
	require.Zero(t, orderCount)
}

func TestShopServicePromotionCheckoutAllowsVIPBuyer(t *testing.T) {
	db := setupShopServiceTestDB(t)
	service := NewShopService(db)
	now := time.Now()
	startAt := now.Add(-time.Hour)
	endAt := now.Add(time.Hour)

	require.NoError(t, db.Create(&models.Product{
		ProductID: "product-vip-buyer",
		AppID:     "shop-app",
		Name:      "VIP Buyer Product",
		Type:      models.ProductTypeTime,
		TimeValue: 43200,
		Price:     20,
		Status:    models.ProductStatusActive,
		Stock:     1,
	}).Error)
	require.NoError(t, db.Create(&models.LicenseUser{
		UserID:   "vip-buyer",
		AppID:    "shop-app",
		Username: "vip-buyer",
		VipLevel: 1,
		Status:   models.UserStatusActive,
	}).Error)
	require.NoError(t, db.Create(&models.Promotion{
		ChannelID:       "promotion-vip-buyer",
		AppID:           "shop-app",
		UserID:          "admin-shop",
		Name:            "VIP Buyer Promotion",
		Type:            models.PromotionTypeDiscount,
		DiscountType:    "fixed",
		DiscountValue:   5,
		ApplyToProducts: "all",
		ApplyToUsers:    "vip",
		Status:          models.PromotionStatusActive,
		StartAt:         &startAt,
		EndAt:           &endAt,
	}).Error)

	order := &models.Order{
		AppID:         "shop-app",
		ProductID:     "product-vip-buyer",
		Username:      "vip-buyer",
		Quantity:      1,
		PaymentMethod: models.PaymentMethodAlipay,
		Status:        models.OrderStatusPending,
		Source:        "shop",
	}
	require.NoError(t, service.CreateOrderAndReserveProductWithPromotion(order, "promotion-vip-buyer", now))
	require.Equal(t, 15.0, order.TotalAmount)
}

func TestShopServicePromotionCheckoutRejectsExistingPaidBuyerForNewScope(t *testing.T) {
	db := setupShopServiceTestDB(t)
	service := NewShopService(db)
	now := time.Now()
	startAt := now.Add(-time.Hour)
	endAt := now.Add(time.Hour)

	require.NoError(t, db.Create(&models.Product{
		ProductID: "product-new-buyer",
		AppID:     "shop-app",
		Name:      "New Buyer Product",
		Type:      models.ProductTypeTime,
		TimeValue: 43200,
		Price:     20,
		Status:    models.ProductStatusActive,
		Stock:     1,
	}).Error)
	require.NoError(t, db.Create(&models.Order{
		OrderID:       "existing-paid-shop-order",
		OrderNo:       "ORD-EXISTING-PAID",
		AppID:         "shop-app",
		Username:      "returning-buyer",
		ProductID:     "old-product",
		ProductName:   "Old Product",
		Quantity:      1,
		UnitPrice:     20,
		TotalAmount:   20,
		PaymentMethod: models.PaymentMethodAlipay,
		Status:        models.OrderStatusRefunded,
		Source:        "shop",
	}).Error)
	require.NoError(t, db.Create(&models.Promotion{
		ChannelID:       "promotion-new-buyer",
		AppID:           "shop-app",
		UserID:          "admin-shop",
		Name:            "New Buyer Only",
		Type:            models.PromotionTypeDiscount,
		DiscountType:    "fixed",
		DiscountValue:   5,
		ApplyToProducts: "all",
		ApplyToUsers:    "new",
		Status:          models.PromotionStatusActive,
		StartAt:         &startAt,
		EndAt:           &endAt,
	}).Error)

	err := service.CreateOrderAndReserveProductWithPromotion(&models.Order{
		AppID:         "shop-app",
		ProductID:     "product-new-buyer",
		Username:      "returning-buyer",
		Quantity:      1,
		PaymentMethod: models.PaymentMethodAlipay,
		Status:        models.OrderStatusPending,
		Source:        "shop",
	}, "promotion-new-buyer", now)
	require.ErrorIs(t, err, ErrShopPromotionUserNotEligible)

	var orderCount int64
	require.NoError(t, db.Model(&models.Order{}).Where("product_id = ?", "product-new-buyer").Count(&orderCount).Error)
	require.Zero(t, orderCount)
}

func TestShopServicePromotionCheckoutAllowsBuyerWithOnlyCancelledShopOrdersForNewScope(t *testing.T) {
	db := setupShopServiceTestDB(t)
	service := NewShopService(db)
	now := time.Now()
	startAt := now.Add(-time.Hour)
	endAt := now.Add(time.Hour)

	require.NoError(t, db.Create(&models.Product{
		ProductID: "product-new-cancelled-buyer",
		AppID:     "shop-app",
		Name:      "New Buyer Product",
		Type:      models.ProductTypeTime,
		TimeValue: 43200,
		Price:     20,
		Status:    models.ProductStatusActive,
		Stock:     1,
	}).Error)
	require.NoError(t, db.Create(&models.Order{
		OrderID:       "cancelled-shop-order",
		OrderNo:       "ORD-CANCELLED-SHOP",
		AppID:         "shop-app",
		Username:      "new-after-cancel",
		ProductID:     "old-product",
		ProductName:   "Old Product",
		Quantity:      1,
		UnitPrice:     20,
		TotalAmount:   20,
		PaymentMethod: models.PaymentMethodAlipay,
		Status:        models.OrderStatusCancelled,
		Source:        "shop",
	}).Error)
	require.NoError(t, db.Create(&models.Promotion{
		ChannelID:       "promotion-new-cancelled-buyer",
		AppID:           "shop-app",
		UserID:          "admin-shop",
		Name:            "New Buyer After Cancellation",
		Type:            models.PromotionTypeDiscount,
		DiscountType:    "fixed",
		DiscountValue:   5,
		ApplyToProducts: "all",
		ApplyToUsers:    "new",
		Status:          models.PromotionStatusActive,
		StartAt:         &startAt,
		EndAt:           &endAt,
	}).Error)

	order := &models.Order{
		AppID:         "shop-app",
		ProductID:     "product-new-cancelled-buyer",
		Username:      "new-after-cancel",
		Quantity:      1,
		PaymentMethod: models.PaymentMethodAlipay,
		Status:        models.OrderStatusPending,
		Source:        "shop",
	}
	require.NoError(t, service.CreateOrderAndReserveProductWithPromotion(order, "promotion-new-cancelled-buyer", now))
	require.Equal(t, 15.0, order.TotalAmount)
}

func TestShopServicePromotionCheckoutRejectsUnknownUserScope(t *testing.T) {
	db := setupShopServiceTestDB(t)
	service := NewShopService(db)
	now := time.Now()
	startAt := now.Add(-time.Hour)
	endAt := now.Add(time.Hour)

	require.NoError(t, db.Create(&models.Product{
		ProductID: "product-invalid-user-scope",
		AppID:     "shop-app",
		Name:      "Invalid User Scope Product",
		Type:      models.ProductTypeTime,
		Price:     20,
		Status:    models.ProductStatusActive,
		Stock:     1,
	}).Error)
	require.NoError(t, db.Create(&models.Promotion{
		ChannelID:       "promotion-invalid-user-scope",
		AppID:           "shop-app",
		UserID:          "admin-shop",
		Name:            "Invalid User Scope Promotion",
		Type:            models.PromotionTypeDiscount,
		DiscountType:    "fixed",
		DiscountValue:   5,
		ApplyToProducts: "all",
		ApplyToUsers:    "staff",
		Status:          models.PromotionStatusActive,
		StartAt:         &startAt,
		EndAt:           &endAt,
	}).Error)

	err := service.CreateOrderAndReserveProductWithPromotion(&models.Order{
		AppID:         "shop-app",
		ProductID:     "product-invalid-user-scope",
		Quantity:      1,
		PaymentMethod: models.PaymentMethodAlipay,
		Status:        models.OrderStatusPending,
		Source:        "shop",
	}, "promotion-invalid-user-scope", now)
	require.ErrorIs(t, err, ErrShopPromotionInvalidUserScope)
}

func TestShopServicePromotionCheckoutRejectsUnavailableTimeAndMinimumPurchase(t *testing.T) {
	cases := []struct {
		name        string
		startOffset time.Duration
		endOffset   time.Duration
		minPurchase float64
	}{
		{name: "not started", startOffset: time.Hour, endOffset: 2 * time.Hour},
		{name: "expired", startOffset: -2 * time.Hour, endOffset: -time.Hour},
		{name: "below minimum purchase", startOffset: -time.Hour, endOffset: time.Hour, minPurchase: 21},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			db := setupShopServiceTestDB(t)
			service := NewShopService(db)
			now := time.Now()
			startAt := now.Add(tc.startOffset)
			endAt := now.Add(tc.endOffset)

			require.NoError(t, db.Create(&models.Product{
				ProductID: "product-unavailable-promotion-" + tc.name,
				AppID:     "shop-app",
				Name:      "Unavailable Promotion Product",
				Type:      models.ProductTypeTime,
				Price:     20,
				Status:    models.ProductStatusActive,
				Stock:     1,
			}).Error)
			require.NoError(t, db.Create(&models.Promotion{
				ChannelID:       "promotion-unavailable-" + tc.name,
				AppID:           "shop-app",
				UserID:          "admin-shop",
				Name:            "Unavailable Promotion",
				Type:            models.PromotionTypeDiscount,
				DiscountType:    "fixed",
				DiscountValue:   5,
				ApplyToProducts: "all",
				ApplyToUsers:    "all",
				MinPurchase:     tc.minPurchase,
				Status:          models.PromotionStatusActive,
				StartAt:         &startAt,
				EndAt:           &endAt,
			}).Error)

			err := service.CreateOrderAndReserveProductWithPromotion(&models.Order{
				AppID:         "shop-app",
				ProductID:     "product-unavailable-promotion-" + tc.name,
				Quantity:      1,
				PaymentMethod: models.PaymentMethodAlipay,
				Status:        models.OrderStatusPending,
				Source:        "shop",
			}, "promotion-unavailable-"+tc.name, now)
			require.ErrorIs(t, err, ErrShopPromotionUsageLimit)

			var orderCount int64
			require.NoError(t, db.Model(&models.Order{}).Count(&orderCount).Error)
			require.Zero(t, orderCount)
		})
	}
}

func TestShopServicePromotionCheckoutEnforcesPerBuyerUsageLimit(t *testing.T) {
	db := setupShopServiceTestDB(t)
	service := NewShopService(db)
	now := time.Now()
	startAt := now.Add(-time.Hour)
	endAt := now.Add(time.Hour)

	require.NoError(t, db.Create(&models.Product{
		ProductID: "product-per-buyer-limit",
		AppID:     "shop-app",
		Name:      "Per Buyer Limit Product",
		Type:      models.ProductTypeTime,
		TimeValue: 43200,
		Price:     20,
		Status:    models.ProductStatusActive,
		Stock:     2,
	}).Error)
	require.NoError(t, db.Create(&models.Promotion{
		ChannelID:       "promotion-per-buyer-limit",
		AppID:           "shop-app",
		UserID:          "admin-shop",
		Name:            "One Per Buyer",
		Type:            models.PromotionTypeDiscount,
		DiscountType:    "fixed",
		DiscountValue:   5,
		ApplyToProducts: "all",
		ApplyToUsers:    "all",
		MaxUsageUser:    1,
		Status:          models.PromotionStatusActive,
		StartAt:         &startAt,
		EndAt:           &endAt,
	}).Error)

	createOrder := func(orderNo string) *models.Order {
		return &models.Order{
			OrderNo:       orderNo,
			AppID:         "shop-app",
			ProductID:     "product-per-buyer-limit",
			Username:      "limited-buyer",
			Quantity:      1,
			PaymentMethod: models.PaymentMethodAlipay,
			Status:        models.OrderStatusPending,
			Source:        "shop",
		}
	}
	require.NoError(t, service.CreateOrderAndReserveProductWithPromotion(createOrder("ORD-PER-BUYER-ONE"), "promotion-per-buyer-limit", now))
	require.ErrorIs(t, service.CreateOrderAndReserveProductWithPromotion(createOrder("ORD-PER-BUYER-TWO"), "promotion-per-buyer-limit", now), ErrShopPromotionBuyerUsageLimit)

	var usageCount int64
	require.NoError(t, db.Model(&models.PromotionUsage{}).Count(&usageCount).Error)
	require.Equal(t, int64(1), usageCount)

	var promotion models.Promotion
	require.NoError(t, db.Where("channel_id = ?", "promotion-per-buyer-limit").First(&promotion).Error)
	require.Equal(t, 1, promotion.UsageCount)

	var product models.Product
	require.NoError(t, db.Where("product_id = ?", "product-per-buyer-limit").First(&product).Error)
	require.Equal(t, 1, product.Sold)
}

func TestShopServicePromotionCheckoutAtomicallyEnforcesTotalUsageLimit(t *testing.T) {
	db := setupShopServiceTestDB(t)
	service := NewShopService(db)
	now := time.Now()
	startAt := now.Add(-time.Hour)
	endAt := now.Add(time.Hour)
	require.NoError(t, db.Create(&models.Product{
		ProductID: "product-total-limit",
		AppID:     "shop-app",
		Name:      "Total Limit Product",
		Type:      models.ProductTypeTime,
		TimeValue: 43200,
		Price:     20,
		Status:    models.ProductStatusActive,
		Stock:     2,
	}).Error)
	require.NoError(t, db.Create(&models.Promotion{
		ChannelID:       "promotion-total-limit",
		AppID:           "shop-app",
		UserID:          "admin-shop",
		Name:            "One Total Use",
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

	orders := []*models.Order{
		{OrderNo: "ORD-TOTAL-LIMIT-ONE", AppID: "shop-app", ProductID: "product-total-limit", Username: "buyer-one", Quantity: 1, PaymentMethod: models.PaymentMethodAlipay, Status: models.OrderStatusPending, Source: "shop"},
		{OrderNo: "ORD-TOTAL-LIMIT-TWO", AppID: "shop-app", ProductID: "product-total-limit", Username: "buyer-two", Quantity: 1, PaymentMethod: models.PaymentMethodAlipay, Status: models.OrderStatusPending, Source: "shop"},
	}

	start := make(chan struct{})
	errs := make(chan error, len(orders))
	var wg sync.WaitGroup
	for _, order := range orders {
		wg.Add(1)
		go func(order *models.Order) {
			defer wg.Done()
			<-start
			errs <- service.CreateOrderAndReserveProductWithPromotion(order, "promotion-total-limit", now)
		}(order)
	}
	close(start)
	wg.Wait()
	close(errs)

	successCount := 0
	for err := range errs {
		if err == nil {
			successCount++
			continue
		}
		require.ErrorIs(t, err, ErrShopPromotionTotalUsageLimit)
	}
	require.Equal(t, 1, successCount)

	var orderCount int64
	require.NoError(t, db.Model(&models.Order{}).Count(&orderCount).Error)
	require.Equal(t, int64(1), orderCount)

	var usageCount int64
	require.NoError(t, db.Model(&models.PromotionUsage{}).Count(&usageCount).Error)
	require.Equal(t, int64(1), usageCount)

	var promotion models.Promotion
	require.NoError(t, db.Where("channel_id = ?", "promotion-total-limit").First(&promotion).Error)
	require.Equal(t, 1, promotion.UsageCount)
	require.Equal(t, 5.0, promotion.TotalSaving)

	var product models.Product
	require.NoError(t, db.Where("product_id = ?", "product-total-limit").First(&product).Error)
	require.Equal(t, 1, product.Sold)
}

func TestShopServicePromotionCheckoutAtomicallyEnforcesPerBuyerUsageLimit(t *testing.T) {
	db := setupShopServiceTestDB(t)
	service := NewShopService(db)
	now := time.Now()
	startAt := now.Add(-time.Hour)
	endAt := now.Add(time.Hour)
	require.NoError(t, db.Create(&models.Product{
		ProductID: "product-concurrent-buyer-limit",
		AppID:     "shop-app",
		Name:      "Concurrent Buyer Limit Product",
		Type:      models.ProductTypeTime,
		TimeValue: 43200,
		Price:     20,
		Status:    models.ProductStatusActive,
		Stock:     2,
	}).Error)
	require.NoError(t, db.Create(&models.Promotion{
		ChannelID:       "promotion-concurrent-buyer-limit",
		AppID:           "shop-app",
		UserID:          "admin-shop",
		Name:            "One Per Concurrent Buyer",
		Type:            models.PromotionTypeDiscount,
		DiscountType:    "fixed",
		DiscountValue:   5,
		ApplyToProducts: "all",
		ApplyToUsers:    "all",
		MaxUsageUser:    1,
		Status:          models.PromotionStatusActive,
		StartAt:         &startAt,
		EndAt:           &endAt,
	}).Error)

	orders := []*models.Order{
		{OrderNo: "ORD-CONCURRENT-BUYER-ONE", AppID: "shop-app", ProductID: "product-concurrent-buyer-limit", Username: "same-buyer", Quantity: 1, PaymentMethod: models.PaymentMethodAlipay, Status: models.OrderStatusPending, Source: "shop"},
		{OrderNo: "ORD-CONCURRENT-BUYER-TWO", AppID: "shop-app", ProductID: "product-concurrent-buyer-limit", Username: "same-buyer", Quantity: 1, PaymentMethod: models.PaymentMethodAlipay, Status: models.OrderStatusPending, Source: "shop"},
	}

	start := make(chan struct{})
	errs := make(chan error, len(orders))
	var wg sync.WaitGroup
	for _, order := range orders {
		wg.Add(1)
		go func(order *models.Order) {
			defer wg.Done()
			<-start
			errs <- service.CreateOrderAndReserveProductWithPromotion(order, "promotion-concurrent-buyer-limit", now)
		}(order)
	}
	close(start)
	wg.Wait()
	close(errs)

	successCount := 0
	for err := range errs {
		if err == nil {
			successCount++
			continue
		}
		require.ErrorIs(t, err, ErrShopPromotionUsageLimit)
	}
	require.Equal(t, 1, successCount)

	var usageCount int64
	require.NoError(t, db.Model(&models.PromotionUsage{}).Where("buyer_key = ?", "same-buyer").Count(&usageCount).Error)
	require.Equal(t, int64(1), usageCount)
}

func TestShopServicePromotionCheckoutRejectsMalformedProductScope(t *testing.T) {
	db := setupShopServiceTestDB(t)
	service := NewShopService(db)
	now := time.Now()
	startAt := now.Add(-time.Hour)
	endAt := now.Add(time.Hour)

	require.NoError(t, db.Create(&models.Product{
		ProductID: "product-malformed-promotion-scope",
		AppID:     "shop-app",
		Name:      "Malformed Scope Product",
		Type:      models.ProductTypeTime,
		Price:     20,
		Status:    models.ProductStatusActive,
		Stock:     1,
	}).Error)
	require.NoError(t, db.Create(&models.Promotion{
		ChannelID:       "promotion-malformed-product-scope",
		AppID:           "shop-app",
		UserID:          "admin-shop",
		Name:            "Malformed Product Scope",
		Type:            models.PromotionTypeDiscount,
		DiscountType:    "fixed",
		DiscountValue:   5,
		ApplyToProducts: `not-json`,
		ApplyToUsers:    "all",
		Status:          models.PromotionStatusActive,
		StartAt:         &startAt,
		EndAt:           &endAt,
	}).Error)

	err := service.CreateOrderAndReserveProductWithPromotion(&models.Order{
		AppID:         "shop-app",
		ProductID:     "product-malformed-promotion-scope",
		Quantity:      1,
		PaymentMethod: models.PaymentMethodAlipay,
		Status:        models.OrderStatusPending,
		Source:        "shop",
	}, "promotion-malformed-product-scope", now)
	require.ErrorIs(t, err, ErrShopPromotionInvalidProductScope)

	var orderCount int64
	require.NoError(t, db.Model(&models.Order{}).Count(&orderCount).Error)
	require.Zero(t, orderCount)

	var product models.Product
	require.NoError(t, db.Where("product_id = ?", "product-malformed-promotion-scope").First(&product).Error)
	require.Zero(t, product.Sold)
}

func TestShopServicePromotionCheckoutRejectsNonStringProductScope(t *testing.T) {
	db := setupShopServiceTestDB(t)
	service := NewShopService(db)
	now := time.Now()
	startAt := now.Add(-time.Hour)
	endAt := now.Add(time.Hour)

	require.NoError(t, db.Create(&models.Product{
		ProductID: "product-non-string-promotion-scope",
		AppID:     "shop-app",
		Name:      "Non-String Scope Product",
		Type:      models.ProductTypeTime,
		Price:     20,
		Status:    models.ProductStatusActive,
		Stock:     1,
	}).Error)
	require.NoError(t, db.Create(&models.Promotion{
		ChannelID:       "promotion-non-string-product-scope",
		AppID:           "shop-app",
		UserID:          "admin-shop",
		Name:            "Non-String Product Scope",
		Type:            models.PromotionTypeDiscount,
		DiscountType:    "fixed",
		DiscountValue:   5,
		ApplyToProducts: `[42]`,
		ApplyToUsers:    "all",
		Status:          models.PromotionStatusActive,
		StartAt:         &startAt,
		EndAt:           &endAt,
	}).Error)

	err := service.CreateOrderAndReserveProductWithPromotion(&models.Order{
		AppID:         "shop-app",
		ProductID:     "product-non-string-promotion-scope",
		Quantity:      1,
		PaymentMethod: models.PaymentMethodAlipay,
		Status:        models.OrderStatusPending,
		Source:        "shop",
	}, "promotion-non-string-product-scope", now)
	require.ErrorIs(t, err, ErrShopPromotionInvalidProductScope)
}

func TestShopServicePromotionCheckoutRejectsQuantityAboveProductMaximum(t *testing.T) {
	db := setupShopServiceTestDB(t)
	service := NewShopService(db)
	now := time.Now()
	startAt := now.Add(-time.Hour)
	endAt := now.Add(time.Hour)

	require.NoError(t, db.Create(&models.Product{
		ProductID:           "product-promotion-quantity-limit",
		AppID:               "shop-app",
		Name:                "Promotion Quantity Limit Product",
		Type:                models.ProductTypeTime,
		TimeValue:           43200,
		Price:               20,
		Status:              models.ProductStatusActive,
		Stock:               3,
		Sold:                1,
		MaxQuantityPerOrder: 1,
	}).Error)
	require.NoError(t, db.Create(&models.Promotion{
		ChannelID:       "promotion-product-quantity-limit",
		AppID:           "shop-app",
		UserID:          "admin-shop",
		Name:            "Promotion With Product Quantity Limit",
		Type:            models.PromotionTypeDiscount,
		DiscountType:    "fixed",
		DiscountValue:   5,
		ApplyToProducts: "all",
		ApplyToUsers:    "all",
		Status:          models.PromotionStatusActive,
		StartAt:         &startAt,
		EndAt:           &endAt,
	}).Error)

	err := service.CreateOrderAndReserveProductWithPromotion(&models.Order{
		AppID:         "shop-app",
		ProductID:     "product-promotion-quantity-limit",
		Quantity:      2,
		PaymentMethod: models.PaymentMethodAlipay,
		Status:        models.OrderStatusPending,
		Source:        "shop",
	}, "promotion-product-quantity-limit", now)
	require.ErrorIs(t, err, ErrShopProductQuantityInvalid)

	var promotion models.Promotion
	require.NoError(t, db.Where("channel_id = ?", "promotion-product-quantity-limit").First(&promotion).Error)
	require.Zero(t, promotion.UsageCount)

	var product models.Product
	require.NoError(t, db.Where("product_id = ?", "product-promotion-quantity-limit").First(&product).Error)
	require.Equal(t, 1, product.Sold)
}

func TestShopServiceCancelPendingOrderRollsBackWhenReservedStockIsMissing(t *testing.T) {
	db := setupShopServiceTestDB(t)
	service := NewShopService(db)
	require.NoError(t, db.Create(&models.Product{
		ProductID: "product-missing-reservation",
		AppID:     "shop-app",
		Name:      "Missing Reservation Product",
		Type:      models.ProductTypeTime,
		Price:     20,
		Status:    models.ProductStatusActive,
		Stock:     1,
		Sold:      0,
	}).Error)
	order := &models.Order{
		OrderID:       "order-missing-reservation",
		OrderNo:       "ORD-MISSING-RESERVATION",
		AppID:         "shop-app",
		ProductID:     "product-missing-reservation",
		ProductName:   "Missing Reservation Product",
		Quantity:      1,
		UnitPrice:     20,
		TotalAmount:   20,
		PaymentMethod: models.PaymentMethodAlipay,
		Status:        models.OrderStatusPending,
		Source:        "shop",
	}
	require.NoError(t, db.Create(order).Error)

	require.ErrorIs(t, service.CancelPendingOrderAndReleaseReservations(order), ErrShopProductSoldOut)

	var storedOrder models.Order
	require.NoError(t, db.Where("order_id = ?", order.OrderID).First(&storedOrder).Error)
	require.Equal(t, models.OrderStatusPending, storedOrder.Status)
	require.Nil(t, storedOrder.CancelledAt)
}

func TestShopServiceCancelPendingOrderUsesStoredReservationFacts(t *testing.T) {
	db := setupShopServiceTestDB(t)
	service := NewShopService(db)
	product := &models.Product{
		ProductID: "product-stored-reservation", AppID: "shop-app", Name: "Stored Reservation",
		Type: models.ProductTypeTime, Price: 20, Status: models.ProductStatusActive, Stock: 1, Sold: 1,
	}
	storedOrder := &models.Order{
		OrderID: "order-stored-reservation", OrderNo: "ORD-STORED-RESERVATION", AppID: product.AppID,
		ProductID: product.ProductID, ProductName: product.Name, Quantity: 1, UnitPrice: 20, TotalAmount: 20,
		PaymentMethod: models.PaymentMethodAlipay, Status: models.OrderStatusPending, Source: "shop",
	}
	require.NoError(t, db.Create(product).Error)
	require.NoError(t, db.Create(storedOrder).Error)

	callerOrder := &models.Order{OrderID: storedOrder.OrderID, AppID: "stale-app", ProductID: "stale-product", Quantity: 99}
	require.NoError(t, service.CancelPendingOrderAndReleaseReservations(callerOrder))

	var storedProduct models.Product
	require.NoError(t, db.Where("product_id = ?", product.ProductID).First(&storedProduct).Error)
	require.Equal(t, 0, storedProduct.Sold)
	var cancelled models.Order
	require.NoError(t, db.Where("order_id = ?", storedOrder.OrderID).First(&cancelled).Error)
	require.Equal(t, models.OrderStatusCancelled, cancelled.Status)
}

func TestShopServiceQuoteWithEmptyCodeDelegatesToPlainQuote(t *testing.T) {
	db := setupShopServiceTestDB(t)
	service := NewShopService(db)
	now := time.Now().UTC()
	app := &models.App{AppID: "empty-code-app", UserID: "empty-code-owner", Name: "Empty Code App", Status: "active", MarketEnabled: true, PromotionEnabled: true}
	product := &models.Product{
		ProductID: "empty-code-product", AppID: app.AppID, Name: "Empty Code Product",
		Type: models.ProductTypeTime, TimeValue: 30, CardUsageType: models.CardUsageLogin, Price: 100, Status: models.ProductStatusActive,
	}
	require.NoError(t, db.Create(app).Error)
	require.NoError(t, db.Create(product).Error)

	// Empty (or whitespace-only) code falls through to the plain guest quote.
	quote, err := service.QuoteGuestCheckoutWithCode(product, "   ", now)
	require.NoError(t, err)
	require.Equal(t, product.Price, quote.Amount)
	require.Empty(t, quote.PromotionCode)

	// promotionEnabledForApp tolerates a nil DB / empty app id.
	enabled, err := promotionEnabledForApp(nil, "")
	require.NoError(t, err)
	require.True(t, enabled)
}

func TestShopServiceQuoteRejectsOverlongPromotionCode(t *testing.T) {
	db := setupShopServiceTestDB(t)
	service := NewShopService(db)
	now := time.Now().UTC()
	app := &models.App{AppID: "long-code-app", UserID: "long-code-owner", Name: "Long Code App", Status: "active", MarketEnabled: true, PromotionEnabled: true}
	product := &models.Product{
		ProductID: "long-code-product", AppID: app.AppID, Name: "Long Code Product",
		Type: models.ProductTypeTime, TimeValue: 30, CardUsageType: models.CardUsageLogin, Price: 100, Status: models.ProductStatusActive,
	}
	require.NoError(t, db.Create(app).Error)
	require.NoError(t, db.Create(product).Error)

	_, err := service.QuoteGuestCheckoutWithCode(product, strings.Repeat("x", 65), now)
	require.ErrorIs(t, err, ErrShopPromotionCodeInvalid)
}

func TestShopServiceCouponFullDiscountYieldsZeroAmountCheckout(t *testing.T) {
	db := setupShopServiceTestDB(t)
	service := NewShopService(db)
	now := time.Now().UTC()
	start, end := now.Add(-time.Hour), now.Add(time.Hour)
	product := &models.Product{ProductID: "free-product", AppID: "free-app", Name: "Free", Type: models.ProductTypeTime, TimeValue: 30, Price: 100, Status: models.ProductStatusActive}
	require.NoError(t, db.Create(product).Error)
	require.NoError(t, db.Create(&models.Promotion{
		ChannelID: "free-promotion", AppID: "free-app", UserID: "admin", Name: "Free100", Code: "FULLFREE",
		Type: models.PromotionTypeCoupon, DiscountType: "percent", DiscountValue: 100, ApplyToProducts: "all",
		Status: models.PromotionStatusActive, StartAt: &start, EndAt: &end,
	}).Error)

	quote, err := service.QuoteGuestCheckoutWithCode(product, "fullfree", now)
	require.NoError(t, err)
	require.False(t, quote.CheckoutAvailable)
	require.Equal(t, "zero_amount_checkout", quote.UnavailableCode)
	require.EqualValues(t, 0, quote.AmountMinor)
}

func TestShopServiceQuoteRejectsUnknownCardUsageType(t *testing.T) {
	db := setupShopServiceTestDB(t)
	service := NewShopService(db)
	now := time.Now().UTC()
	product := &models.Product{ProductID: "bad-usage-product", AppID: "bad-usage-app", Name: "Bad", Type: models.ProductTypeTime, TimeValue: 30, Price: 100, CardUsageType: "bogus", Status: models.ProductStatusActive}
	require.NoError(t, db.Create(product).Error)

	quote, err := service.QuoteGuestCheckout(product, now)
	require.NoError(t, err)
	require.False(t, quote.CheckoutAvailable)
	require.Equal(t, "invalid_product_contract", quote.UnavailableCode)
}
