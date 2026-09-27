/******************************************************************************
 *  File: api/shop_checkout_security_test.go
 *  Description: Unit tests for shop_checkout_security module
 *
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-08-09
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
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"hexlm/config"
	"hexlm/database/core"
	"hexlm/database/models"
	"hexlm/internal/kit"
	"hexlm/internal/services"
	"hexlm/payment"

	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func setupShopCheckoutSecurityTestDB(t *testing.T) *gorm.DB {
	t.Helper()
	oldDB, oldConfig, oldConfigPath, oldGate, oldOrderNoGenerator, oldLimiter, oldCheckoutLimiter, oldRecoveryLimiter, oldQuoteLimiter := core.DB, config.ConfigData, config.ConfigPath, guestCardCheckoutV1Enabled, generateShopCheckoutOrderNo, kit.CurrentRateLimiter(), shopCheckoutRateLimiter, shopRecoveryRateLimiter, shopPromotionQuoteRateLimiter
	tempDir := t.TempDir()
	config.ConfigData = config.DefaultConfig()
	config.ConfigPath = filepath.Join(tempDir, "config.yaml")
	config.ConfigData.Database.Path = filepath.Join(tempDir, "data", "test.db")
	config.ConfigData.App.PublicBaseURL = "http://localhost:5173"
	guestCardCheckoutV1Enabled = false
	kit.SetGlobalRateLimiter(kit.NewDisabledRateLimiter())
	shopCheckoutRateLimiter = kit.NewDisabledRateLimiter()
	shopRecoveryRateLimiter = kit.NewDisabledRateLimiter()
	shopPromotionQuoteRateLimiter = kit.NewDisabledRateLimiter()
	db, err := gorm.Open(sqlite.Open("file:"+strings.NewReplacer("/", "_", " ", "_").Replace(t.Name())+"?mode=memory&cache=shared"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(
		&models.App{}, &models.Product{}, &models.PaymentChannel{}, &models.Order{},
		&models.PaymentLimitBucket{}, &models.PaymentLimitReservation{}, &models.Promotion{}, &models.PromotionUsage{},
		&models.ShopOrderAccess{}, &models.ShopOrderSession{}, &models.OrderFulfillment{}, &models.Card{}, &models.RedeemCode{}, &models.ShopNotificationDelivery{}, &models.ShopNotificationDeliverySequence{},
		&models.ShopOrderPasswordFailure{},
	))
	core.DB = db
	t.Cleanup(func() {
		guestCardCheckoutV1Enabled = oldGate
		generateShopCheckoutOrderNo = oldOrderNoGenerator
		config.ConfigData = oldConfig
		config.ConfigPath = oldConfigPath
		core.DB = oldDB
		kit.SetGlobalRateLimiter(oldLimiter)
		shopCheckoutRateLimiter = oldCheckoutLimiter
		shopRecoveryRateLimiter = oldRecoveryLimiter
		shopPromotionQuoteRateLimiter = oldQuoteLimiter
		if sqlDB, err := db.DB(); err == nil {
			_ = sqlDB.Close()
		}
	})
	return db
}

func TestShopCheckoutRateLimitsRejectEachDimension(t *testing.T) {
	oldLimiter := shopCheckoutRateLimiter
	shopCheckoutRateLimiter = kit.NewRateLimitManager(kit.RateLimitConfig{
		Enabled: true, Algorithm: "token_bucket", Capacity: 100, Rate: 100,
	})
	t.Cleanup(func() { shopCheckoutRateLimiter = oldLimiter })
	policies := []shopCheckoutRatePolicy{
		{Dimension: "ip", RateInterval: time.Hour, RateBurst: 2, DailyInterval: 24 * time.Hour, DailyBurst: 100},
		{Dimension: "app", RateInterval: time.Hour, RateBurst: 2, DailyInterval: 24 * time.Hour, DailyBurst: 100},
		{Dimension: "product", RateInterval: time.Hour, RateBurst: 2, DailyInterval: 24 * time.Hour, DailyBurst: 100},
		{Dimension: "email", RateInterval: time.Hour, RateBurst: 2, DailyInterval: 24 * time.Hour, DailyBurst: 100},
	}

	for _, dimension := range []string{"ip", "app", "product", "email"} {
		t.Run(dimension, func(t *testing.T) {
			values := func(attempt int) (string, string, string, string) {
				suffix := fmt.Sprintf("%s-%d-%s", dimension, attempt, t.Name())
				ip, appID, productID, emailDigest := "ip-"+suffix, "app-"+suffix, "product-"+suffix, "email-"+suffix
				switch dimension {
				case "ip":
					ip = "fixed-ip-" + t.Name()
				case "app":
					appID = "fixed-app-" + t.Name()
				case "product":
					productID = "fixed-product-" + t.Name()
				case "email":
					emailDigest = "fixed-email-" + t.Name()
				}
				return ip, appID, productID, emailDigest
			}
			for attempt := 0; attempt < 2; attempt++ {
				ip, appID, productID, emailDigest := values(attempt)
				require.NoError(t, enforceShopCheckoutRateLimitsWithPolicies(context.Background(), ip, appID, productID, emailDigest, policies))
			}
			ip, appID, productID, emailDigest := values(2)
			require.ErrorIs(t, enforceShopCheckoutRateLimitsWithPolicies(context.Background(), ip, appID, productID, emailDigest, policies), errShopCheckoutRateLimited)
		})
	}
}

func TestGuestCheckoutReleaseGateDoesNotCreateOrderOrAccess(t *testing.T) {
	db := setupShopCheckoutSecurityTestDB(t)
	require.NoError(t, db.Create(&models.App{AppID: "checkout-gate-app", UserID: "checkout-gate-owner", Status: "active", MarketEnabled: true}).Error)
	require.NoError(t, db.Create(&models.Product{ProductID: "checkout-gate-product", AppID: "checkout-gate-app", Type: models.ProductTypeTime, TimeValue: 60, CardUsageType: models.CardUsageLogin, Price: 10, Status: models.ProductStatusActive}).Error)
	resp := invokeJSONHandler(t, CreateShopOrder, http.MethodPost, "/api/shop/orders", map[string]any{
		"app_id": "checkout-gate-app", "product_id": "checkout-gate-product", "payment_channel_id": "channel-missing",
		"buyer_email": "buyer@example.com", "query_password": "strong-pass-1",
	}, nil)
	require.Equal(t, http.StatusServiceUnavailable, resp.Code)
	var orders, accesses int64
	require.NoError(t, db.Model(&models.Order{}).Count(&orders).Error)
	require.NoError(t, db.Model(&models.ShopOrderAccess{}).Count(&accesses).Error)
	require.Zero(t, orders)
	require.Zero(t, accesses)
}

func TestShopRecoveryUsesNonEnumerableAcceptedResponseAndCreatesDurableTask(t *testing.T) {
	db := setupShopCheckoutSecurityTestDB(t)
	order := &models.Order{OrderID: "shop-recovery-api-order", OrderNo: "ORD-RECOVERY-API", AppID: "shop-recovery-api-app", Source: "shop", ShopContractVersion: 1, Status: models.OrderStatusPending, CreatedAt: time.Now().UTC(), UpdatedAt: time.Now().UTC()}
	require.NoError(t, db.Create(order).Error)
	security := services.NewShopOrderSecurityService(db)
	_, err := security.CreateOrderAccess(services.ShopOrderAccessInput{OrderID: order.OrderID, AppID: order.AppID, BuyerEmail: "buyer@example.test", QueryPassword: "strong-pass-1"})
	require.NoError(t, err)
	setup := func(c *gin.Context, _ *http.Request) { c.Params = gin.Params{{Key: "order_no", Value: order.OrderNo}} }
	matched := invokeJSONHandler(t, RecoverShopOrder, http.MethodPost, "/api/shop/orders/"+order.OrderNo+"/recover", map[string]any{"email": "buyer@example.test"}, setup)
	unknown := invokeJSONHandler(t, RecoverShopOrder, http.MethodPost, "/api/shop/orders/UNKNOWN/recover", map[string]any{"email": "nobody@example.test"}, func(c *gin.Context, _ *http.Request) {
		c.Params = gin.Params{{Key: "order_no", Value: "UNKNOWN"}}
	})
	require.Equal(t, http.StatusAccepted, matched.Code)
	require.Equal(t, http.StatusAccepted, unknown.Code)
	matchedBody := decodeJSONBody(t, matched)
	unknownBody := decodeJSONBody(t, unknown)
	require.NotEmpty(t, matchedBody["recovery_id"])
	require.NotEmpty(t, unknownBody["recovery_id"])
	require.Equal(t, matchedBody["message"], unknownBody["message"])
	require.NotContains(t, matched.Body.String(), "buyer@example.test")
	var delivery models.ShopNotificationDelivery
	require.NoError(t, db.Where("order_id = ? AND event_type = ?", order.OrderID, services.ShopRecoveryNotificationEvent).First(&delivery).Error)
	require.Equal(t, matchedBody["recovery_id"], delivery.GenerationID)
	require.Equal(t, models.ShopNotificationDeliveryStatusPending, delivery.Status)
}

func TestShopEmailOrderAccessReturnsScopedRecentOrderTokens(t *testing.T) {
	db := setupShopCheckoutSecurityTestDB(t)
	appID := "email-access-api-app"
	require.NoError(t, db.Create(&models.App{AppID: appID, UserID: "email-access-owner", Status: "active", MarketEnabled: true}).Error)
	for index := 0; index < services.ShopEmailOrderLookupLimit+1; index++ {
		order := &models.Order{
			OrderID: fmt.Sprintf("email-access-order-%d", index), OrderNo: fmt.Sprintf("ORD-EMAIL-ACCESS-%d", index),
			AppID: appID, Source: "shop", ShopContractVersion: 1, Status: models.OrderStatusPending,
			ProductName: fmt.Sprintf("Email Product %d", index), ProductType: models.ProductTypePoints, PointsValue: 100,
			TotalAmountMinor: 1990, Currency: "CNY", CreatedAt: time.Now().UTC().Add(time.Duration(index) * time.Minute), UpdatedAt: time.Now().UTC(),
		}
		require.NoError(t, db.Create(order).Error)
		_, err := services.NewShopOrderSecurityService(db).CreateOrderAccess(services.ShopOrderAccessInput{
			OrderID: order.OrderID, AppID: appID, BuyerEmail: "buyer@example.test", QueryPassword: "EmailPass123",
		})
		require.NoError(t, err)
	}

	matched := invokeJSONHandler(t, CreateShopEmailOrderAccess, http.MethodPost, "/api/shop/orders/email-access", map[string]any{
		"app_id": appID, "email": "buyer@example.test", "query_password": "EmailPass123",
	}, nil)
	require.Equal(t, http.StatusOK, matched.Code)
	matchedBody := decodeJSONBody(t, matched)
	orders, ok := matchedBody["orders"].([]any)
	require.True(t, ok)
	require.Len(t, orders, services.ShopEmailOrderLookupLimit)
	firstOrder, ok := orders[0].(map[string]any)
	require.True(t, ok)
	require.Equal(t, "Email Product 5", firstOrder["product_name"])
	require.Equal(t, "100 点", firstOrder["data"])
	require.NotContains(t, matched.Body.String(), "buyer@example.test")
	require.NotContains(t, matched.Body.String(), "query_password_hash")
	require.NotContains(t, matched.Body.String(), "card_code")

	unknown := invokeJSONHandler(t, CreateShopEmailOrderAccess, http.MethodPost, "/api/shop/orders/email-access", map[string]any{
		"app_id": appID, "email": "unknown@example.test", "query_password": "EmailPass123",
	}, nil)
	wrongPassword := invokeJSONHandler(t, CreateShopEmailOrderAccess, http.MethodPost, "/api/shop/orders/email-access", map[string]any{
		"app_id": appID, "email": "buyer@example.test", "query_password": "WrongPass123",
	}, nil)
	require.Equal(t, http.StatusUnauthorized, unknown.Code)
	require.Equal(t, http.StatusUnauthorized, wrongPassword.Code)
	require.Equal(t, unknown.Body.String(), wrongPassword.Body.String())
}

func TestShopRecoveryResetRevokesAllExistingOrderSessions(t *testing.T) {
	db := setupShopCheckoutSecurityTestDB(t)
	order := &models.Order{OrderID: "shop-recovery-reset-order", OrderNo: "ORD-RECOVERY-RESET", AppID: "shop-recovery-reset-app", Source: "shop", ShopContractVersion: 1, Status: models.OrderStatusPending, CreatedAt: time.Now().UTC(), UpdatedAt: time.Now().UTC()}
	require.NoError(t, db.Create(order).Error)
	security := services.NewShopOrderSecurityService(db)
	_, err := security.CreateOrderAccess(services.ShopOrderAccessInput{OrderID: order.OrderID, AppID: order.AppID, BuyerEmail: "reset@example.test", QueryPassword: "old-pass-1"})
	require.NoError(t, err)
	_, _, err = security.IssueOrderSession(order.OrderID, order.AppID, time.Now().UTC(), time.Hour)
	require.NoError(t, err)
	access, err := security.BeginRecovery(order.OrderID, "reset@example.test", time.Now().UTC().Add(time.Minute))
	require.NoError(t, err)
	require.NotNil(t, access)
	code, err := security.RecoveryCode(access)
	require.NoError(t, err)
	resp := invokeJSONHandler(t, ResetShopOrderQueryPassword, http.MethodPost, "/api/shop/orders/"+order.OrderNo+"/reset-query-password", map[string]any{
		"recovery_id": access.RecoveryGenerationID, "code": code, "password": "new-pass-1",
	}, func(c *gin.Context, _ *http.Request) { c.Params = gin.Params{{Key: "order_no", Value: order.OrderNo}} })
	require.Equal(t, http.StatusOK, resp.Code)
	var activeSessions int64
	require.NoError(t, db.Model(&models.ShopOrderSession{}).Where("order_id = ? AND revoked_at IS NULL", order.OrderID).Count(&activeSessions).Error)
	require.Zero(t, activeSessions)
	verified, err := security.VerifyOrderPassword(order.OrderID, "new-pass-1")
	require.NoError(t, err)
	require.NotNil(t, verified)
}

func TestGuestCheckoutCreatesAccessAndSessionBeforePaymentOutcome(t *testing.T) {
	db := setupShopCheckoutSecurityTestDB(t)
	guestCardCheckoutV1Enabled = true
	require.NoError(t, db.Create(&models.App{AppID: "checkout-session-app", UserID: "checkout-session-owner", Status: "active", MarketEnabled: true}).Error)
	require.NoError(t, db.Create(&models.Product{ProductID: "checkout-session-product", AppID: "checkout-session-app", Type: models.ProductTypeTime, TimeValue: 60, CardUsageType: models.CardUsageLogin, Price: 10, Status: models.ProductStatusActive}).Error)
	require.NoError(t, db.Create(&models.PaymentChannel{ID: "checkout-session-channel", UserID: "checkout-session-owner", Code: "alipay", Type: "online", Status: models.PaymentChannelStatusActive, HealthStatus: "healthy", Config: `{"app_id":""}`}).Error)
	resp := invokeJSONHandler(t, CreateShopOrder, http.MethodPost, "/api/shop/orders", map[string]any{
		"app_id": "checkout-session-app", "product_id": "checkout-session-product", "payment_channel_id": "checkout-session-channel",
		"buyer_email": "buyer@example.com", "query_password": "strong-pass-1", "promotion_id": "", "display_amount_minor": 1000,
	}, nil)
	require.Equal(t, http.StatusCreated, resp.Code)
	body := decodeJSONBody(t, resp)
	require.NotEmpty(t, body["order_no"])
	require.NotEmpty(t, body["order_token"])
	require.EqualValues(t, 1000, body["total_amount_minor"])
	require.NotContains(t, body, "amount_minor")
	require.NotContains(t, body, "expire_at")
	require.NotEmpty(t, body["expires_at"])
	require.Equal(t, "failed", body["payment_init_status"])
	var orders, accesses, sessions int64
	require.NoError(t, db.Model(&models.Order{}).Count(&orders).Error)
	require.NoError(t, db.Model(&models.ShopOrderAccess{}).Count(&accesses).Error)
	require.NoError(t, db.Model(&models.ShopOrderSession{}).Count(&sessions).Error)
	require.EqualValues(t, 1, orders)
	require.EqualValues(t, 1, accesses)
	require.EqualValues(t, 1, sessions)
}

func TestGuestCheckoutRebuildsOrderNumberURLsAndSnapshotAfterCollision(t *testing.T) {
	db := setupShopCheckoutSecurityTestDB(t)
	guestCardCheckoutV1Enabled = true
	require.NoError(t, db.Create(&models.App{AppID: "checkout-collision-app", UserID: "checkout-collision-owner", Status: "active", MarketEnabled: true}).Error)
	require.NoError(t, db.Create(&models.Product{ProductID: "checkout-collision-product", AppID: "checkout-collision-app", Name: "Collision Product", Type: models.ProductTypeTime, TimeValue: 60, CardUsageType: models.CardUsageLogin, Price: 10, Stock: 5, Status: models.ProductStatusActive}).Error)
	require.NoError(t, db.Create(&models.PaymentChannel{ID: "checkout-collision-channel", UserID: "checkout-collision-owner", Code: "alipay", Type: "online", Status: models.PaymentChannelStatusActive, HealthStatus: "healthy"}).Error)

	generatedOrderNos := []string{"ORD-COLLISION-FIRST", "ORD-COLLISION-REBUILT"}
	generateShopCheckoutOrderNo = func() string {
		orderNo := generatedOrderNos[0]
		generatedOrderNos = generatedOrderNos[1:]
		return orderNo
	}

	callbackName := t.Name()
	orderCreateAttempts := 0
	firstOrderNo := ""
	require.NoError(t, db.Callback().Create().Before("gorm:create").Register(callbackName, func(tx *gorm.DB) {
		if tx.Statement == nil || tx.Statement.Table != (models.Order{}).TableName() {
			return
		}
		orderCreateAttempts++
		if orderCreateAttempts != 1 {
			return
		}
		if candidate, ok := tx.Statement.Dest.(*models.Order); ok {
			firstOrderNo = candidate.OrderNo
		}
		_ = tx.AddError(gorm.ErrDuplicatedKey)
	}))
	t.Cleanup(func() { require.NoError(t, db.Callback().Create().Remove(callbackName)) })

	providerOrderNo := ""
	providerReturnURL := ""
	executionSnapshotReturnURL := ""
	previousInitiator := shopPaymentInitiator
	shopPaymentInitiator = func(order *models.Order, channel *models.PaymentChannel, _ string, returnURL string) (*payment.CreatePaymentResponse, error) {
		providerOrderNo = order.OrderNo
		providerReturnURL = returnURL
		var providerConfig payment.AlipayConfig
		require.NoError(t, json.Unmarshal([]byte(channel.Config), &providerConfig))
		executionSnapshotReturnURL = providerConfig.ReturnURL
		return &payment.CreatePaymentResponse{PayURL: "https://pay.example.com/collision"}, nil
	}
	t.Cleanup(func() { shopPaymentInitiator = previousInitiator })

	response := invokeJSONHandler(t, CreateShopOrder, http.MethodPost, "/api/shop/orders", map[string]any{
		"app_id": "checkout-collision-app", "product_id": "checkout-collision-product", "payment_channel_id": "checkout-collision-channel",
		"buyer_email": "buyer@example.com", "query_password": "strong-pass-1", "promotion_id": "", "display_amount_minor": 1000,
	}, nil)
	require.Equal(t, http.StatusCreated, response.Code)
	body := decodeJSONBody(t, response)
	finalOrderNo := body["order_no"].(string)
	require.Equal(t, "ORD-COLLISION-FIRST", firstOrderNo)
	require.Equal(t, "ORD-COLLISION-REBUILT", finalOrderNo)
	require.Equal(t, finalOrderNo, providerOrderNo)

	shopKey := body["shop_key"].(string)
	expectedReturnURL := "http://localhost:5173/shop/" + shopKey + "/orders/" + finalOrderNo
	require.Equal(t, expectedReturnURL, providerReturnURL)
	require.Equal(t, expectedReturnURL, executionSnapshotReturnURL)

	var stored models.Order
	require.NoError(t, db.Where("order_no = ?", finalOrderNo).First(&stored).Error)
	plaintext, err := kit.DecryptShopSecret(stored.PaymentChannelSnapshotEncrypted, "payment-channel-snapshot")
	require.NoError(t, err)
	var storedSnapshot struct {
		Config string `json:"config"`
	}
	require.NoError(t, json.Unmarshal([]byte(plaintext), &storedSnapshot))
	var storedProviderConfig payment.AlipayConfig
	require.NoError(t, json.Unmarshal([]byte(storedSnapshot.Config), &storedProviderConfig))
	require.Equal(t, expectedReturnURL, storedProviderConfig.ReturnURL)
	require.Equal(t, 2, orderCreateAttempts)
}

func TestGuestCheckoutEmailRateLimitStopsBeforeNewReservationOrPaymentInitialization(t *testing.T) {
	db := setupShopCheckoutSecurityTestDB(t)
	guestCardCheckoutV1Enabled = true
	shopCheckoutRateLimiter = kit.NewRateLimitManager(kit.RateLimitConfig{
		Enabled: true, Algorithm: "token_bucket", Capacity: 100, Rate: 100,
	})
	app := &models.App{AppID: "checkout-rate-app", UserID: "checkout-rate-owner", Status: "active", MarketEnabled: true, LifecycleState: "active"}
	product := &models.Product{ProductID: "checkout-rate-product", AppID: app.AppID, Type: models.ProductTypeTime, TimeValue: 60, CardUsageType: models.CardUsageLogin, Price: 10, Stock: 10, Status: models.ProductStatusActive}
	channel := &models.PaymentChannel{ID: "checkout-rate-channel", UserID: app.UserID, Code: "alipay", Type: "online", Status: models.PaymentChannelStatusActive, HealthStatus: "healthy"}
	require.NoError(t, db.Create(app).Error)
	require.NoError(t, db.Create(product).Error)
	require.NoError(t, db.Create(channel).Error)
	previousInitiator := shopPaymentInitiator
	initiations := 0
	shopPaymentInitiator = func(*models.Order, *models.PaymentChannel, string, string) (*payment.CreatePaymentResponse, error) {
		initiations++
		return &payment.CreatePaymentResponse{PayURL: "https://pay.example.com/entry"}, nil
	}
	t.Cleanup(func() { shopPaymentInitiator = previousInitiator })
	payload := map[string]any{
		"app_id": app.AppID, "product_id": product.ProductID, "payment_channel_id": channel.ID,
		"buyer_email": "rate-limited@example.com", "query_password": "strong-pass-1",
		"promotion_id": "", "display_amount_minor": 1000,
	}

	for attempt := 0; attempt < 8; attempt++ {
		response := invokeJSONHandler(t, CreateShopOrder, http.MethodPost, "/api/shop/orders", payload, nil)
		require.Equal(t, http.StatusCreated, response.Code)
	}
	limited := invokeJSONHandler(t, CreateShopOrder, http.MethodPost, "/api/shop/orders", payload, nil)
	require.Equal(t, http.StatusTooManyRequests, limited.Code)
	require.Equal(t, 8, initiations)
	var orders, accesses, reservations int64
	require.NoError(t, db.Model(&models.Order{}).Count(&orders).Error)
	require.NoError(t, db.Model(&models.ShopOrderAccess{}).Count(&accesses).Error)
	require.NoError(t, db.Model(&models.PaymentLimitReservation{}).Count(&reservations).Error)
	require.EqualValues(t, 8, orders)
	require.EqualValues(t, 8, accesses)
	require.EqualValues(t, 8, reservations)
}

func TestGuestCheckoutKeepsReservationsWhenPaymentPresentationIsInvalid(t *testing.T) {
	db := setupShopCheckoutSecurityTestDB(t)
	guestCardCheckoutV1Enabled = true
	require.NoError(t, db.Create(&models.App{AppID: "checkout-presentation-app", UserID: "checkout-presentation-owner", Status: "active", MarketEnabled: true}).Error)
	require.NoError(t, db.Create(&models.Product{ProductID: "checkout-presentation-product", AppID: "checkout-presentation-app", Type: models.ProductTypeTime, TimeValue: 60, CardUsageType: models.CardUsageLogin, Price: 10, Stock: 5, Status: models.ProductStatusActive}).Error)
	require.NoError(t, db.Create(&models.PaymentChannel{ID: "checkout-presentation-channel", UserID: "checkout-presentation-owner", Code: "alipay", Type: "online", Status: models.PaymentChannelStatusActive, HealthStatus: "healthy"}).Error)
	previousInitiator := shopPaymentInitiator
	shopPaymentInitiator = func(*models.Order, *models.PaymentChannel, string, string) (*payment.CreatePaymentResponse, error) {
		return &payment.CreatePaymentResponse{PayURL: "javascript:alert(1)"}, nil
	}
	t.Cleanup(func() { shopPaymentInitiator = previousInitiator })

	response := invokeJSONHandler(t, CreateShopOrder, http.MethodPost, "/api/shop/orders", map[string]any{
		"app_id": "checkout-presentation-app", "product_id": "checkout-presentation-product", "payment_channel_id": "checkout-presentation-channel",
		"buyer_email": "buyer@example.com", "query_password": "strong-pass-1", "promotion_id": "", "display_amount_minor": 1000,
	}, nil)
	require.Equal(t, http.StatusAccepted, response.Code)
	body := decodeJSONBody(t, response)
	require.Equal(t, models.OrderStatusPending, body["status"])
	require.Equal(t, "unknown", body["payment_init_status"])
	require.Empty(t, body["pay_url"])

	var order models.Order
	require.NoError(t, db.Where("product_id = ?", "checkout-presentation-product").First(&order).Error)
	require.Equal(t, models.OrderStatusPending, order.Status)
	require.Equal(t, "unknown", order.PaymentInitStatus)
	var reservation models.PaymentLimitReservation
	require.NoError(t, db.Where("order_id = ?", order.OrderID).First(&reservation).Error)
	require.Equal(t, models.PaymentLimitReservationStatusReserved, reservation.Status)
	var product models.Product
	require.NoError(t, db.First(&product, "product_id = ?", "checkout-presentation-product").Error)
	require.Equal(t, 1, product.Sold)
}

func TestGuestCheckoutDoesNotExtendServerExpiryFromProviderResponse(t *testing.T) {
	db := setupShopCheckoutSecurityTestDB(t)
	guestCardCheckoutV1Enabled = true
	require.NoError(t, db.Create(&models.App{AppID: "checkout-expiry-app", UserID: "checkout-expiry-owner", Status: "active", MarketEnabled: true}).Error)
	require.NoError(t, db.Create(&models.Product{ProductID: "checkout-expiry-product", AppID: "checkout-expiry-app", Type: models.ProductTypeTime, TimeValue: 60, CardUsageType: models.CardUsageLogin, Price: 10, Stock: 5, Status: models.ProductStatusActive}).Error)
	require.NoError(t, db.Create(&models.PaymentChannel{ID: "checkout-expiry-channel", UserID: "checkout-expiry-owner", Code: "alipay", Type: "online", Status: models.PaymentChannelStatusActive, HealthStatus: "healthy"}).Error)

	var serverExpiry time.Time
	previousInitiator := shopPaymentInitiator
	shopPaymentInitiator = func(order *models.Order, _ *models.PaymentChannel, _, _ string) (*payment.CreatePaymentResponse, error) {
		require.NotNil(t, order.ExpiresAt)
		serverExpiry = order.ExpiresAt.UTC()
		providerExpiry := serverExpiry.Add(time.Hour)
		return &payment.CreatePaymentResponse{PayURL: "https://pay.example.com/entry", ExpireAt: &providerExpiry}, nil
	}
	t.Cleanup(func() { shopPaymentInitiator = previousInitiator })

	response := invokeJSONHandler(t, CreateShopOrder, http.MethodPost, "/api/shop/orders", map[string]any{
		"app_id": "checkout-expiry-app", "product_id": "checkout-expiry-product", "payment_channel_id": "checkout-expiry-channel",
		"buyer_email": "buyer@example.com", "query_password": "strong-pass-1", "promotion_id": "", "display_amount_minor": 1000,
	}, nil)
	require.Equal(t, http.StatusCreated, response.Code)
	body := decodeJSONBody(t, response)
	responseExpiry, err := time.Parse(time.RFC3339, body["expires_at"].(string))
	require.NoError(t, err)
	require.WithinDuration(t, serverExpiry, responseExpiry, time.Second)

	var stored models.Order
	require.NoError(t, db.Where("product_id = ?", "checkout-expiry-product").First(&stored).Error)
	require.NotNil(t, stored.ExpiresAt)
	require.WithinDuration(t, serverExpiry, stored.ExpiresAt.UTC(), time.Second)
}

func TestGuestCheckoutDoesNotReportCancelledWhenReservationReleaseFails(t *testing.T) {
	db := setupShopCheckoutSecurityTestDB(t)
	guestCardCheckoutV1Enabled = true
	require.NoError(t, db.Create(&models.App{AppID: "checkout-release-app", UserID: "checkout-release-owner", Status: "active", MarketEnabled: true}).Error)
	require.NoError(t, db.Create(&models.Product{ProductID: "checkout-release-product", AppID: "checkout-release-app", Type: models.ProductTypeTime, TimeValue: 60, CardUsageType: models.CardUsageLogin, Price: 10, Stock: 5, Status: models.ProductStatusActive}).Error)
	require.NoError(t, db.Create(&models.PaymentChannel{ID: "checkout-release-channel", UserID: "checkout-release-owner", Code: "alipay", Type: "online", Status: models.PaymentChannelStatusActive, HealthStatus: "healthy"}).Error)
	previousInitiator := shopPaymentInitiator
	shopPaymentInitiator = func(*models.Order, *models.PaymentChannel, string, string) (*payment.CreatePaymentResponse, error) {
		require.NoError(t, db.Model(&models.PaymentLimitBucket{}).Where("reserved_amount > 0").Update("reserved_amount", 0).Error)
		return nil, payment.NewPaymentError(payment.ErrCodeConfigInvalid, "invalid payment configuration")
	}
	t.Cleanup(func() { shopPaymentInitiator = previousInitiator })

	response := invokeJSONHandler(t, CreateShopOrder, http.MethodPost, "/api/shop/orders", map[string]any{
		"app_id": "checkout-release-app", "product_id": "checkout-release-product", "payment_channel_id": "checkout-release-channel",
		"buyer_email": "buyer@example.com", "query_password": "strong-pass-1", "promotion_id": "", "display_amount_minor": 1000,
	}, nil)
	require.Equal(t, http.StatusAccepted, response.Code)
	body := decodeJSONBody(t, response)
	require.Equal(t, models.OrderStatusPending, body["status"])
	require.Equal(t, "unknown", body["payment_init_status"])

	var order models.Order
	require.NoError(t, db.Where("product_id = ?", "checkout-release-product").First(&order).Error)
	require.Equal(t, models.OrderStatusPending, order.Status)
	require.Equal(t, "unknown", order.PaymentInitStatus)
	var reservation models.PaymentLimitReservation
	require.NoError(t, db.Where("order_id = ?", order.OrderID).First(&reservation).Error)
	require.Equal(t, models.PaymentLimitReservationStatusReserved, reservation.Status)
	var product models.Product
	require.NoError(t, db.First(&product, "product_id = ?", "checkout-release-product").Error)
	require.Equal(t, 1, product.Sold)
}

func TestGuestCheckoutReloadsStateWhenPaymentCallbackWinsCancellationRace(t *testing.T) {
	db := setupShopCheckoutSecurityTestDB(t)
	guestCardCheckoutV1Enabled = true
	require.NoError(t, db.Create(&models.App{AppID: "checkout-race-app", UserID: "checkout-race-owner", Status: "active", MarketEnabled: true}).Error)
	require.NoError(t, db.Create(&models.Product{ProductID: "checkout-race-product", AppID: "checkout-race-app", Type: models.ProductTypeTime, TimeValue: 60, CardUsageType: models.CardUsageLogin, Price: 10, Stock: 5, Status: models.ProductStatusActive}).Error)
	require.NoError(t, db.Create(&models.PaymentChannel{ID: "checkout-race-channel", UserID: "checkout-race-owner", Code: "alipay", Type: "online", Status: models.PaymentChannelStatusActive, HealthStatus: "healthy"}).Error)
	previousInitiator := shopPaymentInitiator
	shopPaymentInitiator = func(order *models.Order, _ *models.PaymentChannel, _, _ string) (*payment.CreatePaymentResponse, error) {
		require.NoError(t, db.Model(&models.Order{}).Where("order_id = ?", order.OrderID).Updates(map[string]any{
			"status": models.OrderStatusPaid, "payment_init_status": "ready", "payment_no": "race-trade",
		}).Error)
		return nil, payment.NewPaymentError(payment.ErrCodeConfigInvalid, "invalid payment configuration")
	}
	t.Cleanup(func() { shopPaymentInitiator = previousInitiator })

	response := invokeJSONHandler(t, CreateShopOrder, http.MethodPost, "/api/shop/orders", map[string]any{
		"app_id": "checkout-race-app", "product_id": "checkout-race-product", "payment_channel_id": "checkout-race-channel",
		"buyer_email": "buyer@example.com", "query_password": "strong-pass-1", "promotion_id": "", "display_amount_minor": 1000,
	}, nil)
	require.Equal(t, http.StatusAccepted, response.Code)
	body := decodeJSONBody(t, response)
	require.Equal(t, models.OrderStatusPaid, body["status"])
	require.Equal(t, "ready", body["payment_init_status"])

	var stored models.Order
	require.NoError(t, db.Where("product_id = ?", "checkout-race-product").First(&stored).Error)
	require.Equal(t, models.OrderStatusPaid, stored.Status)
	require.Equal(t, "race-trade", stored.PaymentNo)
}

func TestShopOrderStatusRequiresBearerSessionAndReturnsDeliveredCard(t *testing.T) {
	db := setupShopCheckoutSecurityTestDB(t)
	order := &models.Order{OrderID: "checkout-status-order", OrderNo: "ORD-CHECKOUT-STATUS", AppID: "checkout-status-app", ProductName: "Monthly Card", ProductType: models.ProductTypeTime, TimeValue: 43200, Quantity: 1, TotalAmount: 10, TotalAmountMinor: 1000, Currency: "CNY", Status: models.OrderStatusDelivered, Source: "shop", ShopContractVersion: 1, PaymentInitStatus: "ready"}
	require.NoError(t, db.Create(order).Error)
	require.NoError(t, db.Create(&models.ShopOrderAccess{OrderID: order.OrderID, AppID: order.AppID, EmailCiphertext: "cipher", EmailDigest: "digest", EmailPreview: "b***@example.com", QueryPasswordHash: "hash"}).Error)
	fulfillmentID := "checkout-status-fulfillment"
	now := time.Now().UTC()
	card := &models.RedeemCode{RedeemCodeID: "checkout-status-card", PurchaseID: order.OrderID, AppID: order.AppID, CodeHash: "checkout-status-hash", Kind: models.RedeemCodeKindPaid, CreatedAt: now, ExpiresAt: now.Add(time.Hour)}
	require.NoError(t, db.Create(card).Error)
	require.NoError(t, db.Create(&models.OrderFulfillment{FulfillmentID: fulfillmentID, OrderID: order.OrderID, AppID: order.AppID, OrderNo: order.OrderNo, CardID: &card.RedeemCodeID, Status: models.OrderFulfillmentStatusDelivered}).Error)
	require.NoError(t, db.Create(&models.ShopNotificationDelivery{
		DeliveryID: "checkout-status-delivery-old", AppID: order.AppID, OrderID: order.OrderID,
		EventType: "order.delivered", GenerationID: "generation-old", MessageID: "message-old",
		Status: models.ShopNotificationDeliveryStatusFailed, CreatedAt: now.Add(-time.Minute), UpdatedAt: now.Add(-time.Minute),
	}).Error)
	require.NoError(t, db.Create(&models.ShopNotificationDelivery{
		DeliveryID: "checkout-status-delivery-new", AppID: order.AppID, OrderID: order.OrderID,
		EventType: "order.delivered", GenerationID: "generation-new", MessageID: "message-new",
		Status: models.ShopNotificationDeliveryStatusSent, CreatedAt: now, UpdatedAt: now,
	}).Error)
	security := services.NewShopOrderSecurityService(db)
	_, token, err := security.IssueOrderSession(order.OrderID, order.AppID, time.Now().UTC(), time.Hour)
	require.NoError(t, err)
	router := gin.New()
	RegisterShopRoutes(router)
	unauthorized := performJSONRequest(t, router, http.MethodGet, "/api/shop/orders/"+order.OrderNo, nil, nil)
	require.Equal(t, http.StatusUnauthorized, unauthorized.Code)
	authorized := performJSONRequest(t, router, http.MethodGet, "/api/shop/orders/"+order.OrderNo, nil, map[string]string{"Authorization": "Bearer " + token})
	require.Equal(t, http.StatusOK, authorized.Code)
	body := decodeJSONBody(t, authorized)
	require.Equal(t, models.OrderFulfillmentStatusDelivered, body["fulfillment_status"])
	require.Equal(t, "1 月", body["data"])
	require.EqualValues(t, 1000, body["total_amount_minor"])
	require.NotContains(t, body, "amount_minor")
	notifications := body["notifications"].(map[string]any)
	require.Equal(t, models.ShopNotificationDeliveryStatusSent, notifications["delivery"])
	require.NotContains(t, notifications, "order.delivered")
	code, err := kit.DeriveCardCode(card.RedeemCodeID)
	require.NoError(t, err)
	require.Equal(t, code, body["card_code"])
	require.Equal(t, code, body["card"].(map[string]any)["code"])
	require.Equal(t, services.RedeemCodeStateUnused, body["card_status"])
	require.Equal(t, "no-store", authorized.Header().Get("Cache-Control"))

	// Once redeemed, the order page reports the card but never shows its number again.
	require.NoError(t, db.Model(&models.RedeemCode{}).Where("redeem_code_id = ?", card.RedeemCodeID).Update("redeemed_at", now).Error)
	redeemed := performJSONRequest(t, router, http.MethodGet, "/api/shop/orders/"+order.OrderNo, nil, map[string]string{"Authorization": "Bearer " + token})
	require.Equal(t, http.StatusOK, redeemed.Code)
	body = decodeJSONBody(t, redeemed)
	require.Equal(t, services.RedeemCodeStateRedeemed, body["card_status"])
	require.NotContains(t, body, "card_code")
	require.NotContains(t, body["card"].(map[string]any), "code")
}

func TestShopOrderStatusDoesNotExposeExpiredPaymentEntry(t *testing.T) {
	db := setupShopCheckoutSecurityTestDB(t)
	now := time.Now().UTC()
	expired := now.Add(-time.Minute)
	order := &models.Order{OrderID: "checkout-expired-order", OrderNo: "ORD-CHECKOUT-EXPIRED", AppID: "checkout-expired-app", TotalAmount: 10, TotalAmountMinor: 1000, Currency: "CNY", Status: models.OrderStatusPending, Source: "shop", ShopContractVersion: 1, PaymentInitStatus: "ready", ExpiresAt: &expired}
	require.NoError(t, db.Create(order).Error)
	require.NoError(t, db.Create(&models.ShopOrderAccess{OrderID: order.OrderID, AppID: order.AppID, EmailCiphertext: "cipher", EmailDigest: "digest", EmailPreview: "b***@example.com", QueryPasswordHash: "hash"}).Error)
	payload, err := kit.EncryptShopSecret(`{"pay_url":"https://pay.example.com/entry"}`, "payment-payload")
	require.NoError(t, err)
	require.NoError(t, db.Model(&models.Order{}).Where("order_id = ?", order.OrderID).Update("payment_payload_encrypted", payload).Error)
	security := services.NewShopOrderSecurityService(db)
	_, token, err := security.IssueOrderSession(order.OrderID, order.AppID, now, time.Hour)
	require.NoError(t, err)
	router := gin.New()
	RegisterShopRoutes(router)
	response := performJSONRequest(t, router, http.MethodGet, "/api/shop/orders/"+order.OrderNo, nil, map[string]string{"Authorization": "Bearer " + token})
	require.Equal(t, http.StatusOK, response.Code)
	body := decodeJSONBody(t, response)
	parsedExpiry, err := time.Parse(time.RFC3339, body["expires_at"].(string))
	require.NoError(t, err)
	require.WithinDuration(t, expired.UTC(), parsedExpiry, time.Second)
	require.NotContains(t, body, "pay_url")
	require.NotContains(t, body, "qr_code")
}

func TestShopOrderStatusDoesNotExposeCardFromDifferentFulfillment(t *testing.T) {
	db := setupShopCheckoutSecurityTestDB(t)
	order := &models.Order{OrderID: "checkout-mismatched-card-order", OrderNo: "ORD-CHECKOUT-MISMATCHED-CARD", AppID: "checkout-mismatched-card-app", TotalAmount: 10, TotalAmountMinor: 1000, Currency: "CNY", Status: models.OrderStatusDelivered, Source: "shop", ShopContractVersion: 1, PaymentInitStatus: "ready"}
	require.NoError(t, db.Create(order).Error)
	require.NoError(t, db.Create(&models.ShopOrderAccess{OrderID: order.OrderID, AppID: order.AppID, EmailCiphertext: "cipher", EmailDigest: "digest", EmailPreview: "b***@example.com", QueryPasswordHash: "hash"}).Error)
	cardID, fulfillmentID, otherFulfillmentID := "checkout-mismatched-card", "checkout-mismatched-fulfillment", "checkout-other-fulfillment"
	now := time.Now().UTC()
	require.NoError(t, db.Create(&models.RedeemCode{RedeemCodeID: cardID, PurchaseID: otherFulfillmentID, AppID: order.AppID, CodeHash: "other-order-hash", Kind: models.RedeemCodeKindPaid, CreatedAt: now, ExpiresAt: now.Add(time.Hour)}).Error)
	require.NoError(t, db.Create(&models.OrderFulfillment{FulfillmentID: fulfillmentID, OrderID: order.OrderID, AppID: order.AppID, OrderNo: order.OrderNo, CardID: &cardID, Status: models.OrderFulfillmentStatusDelivered}).Error)
	security := services.NewShopOrderSecurityService(db)
	_, token, err := security.IssueOrderSession(order.OrderID, order.AppID, time.Now().UTC(), time.Hour)
	require.NoError(t, err)
	router := gin.New()
	RegisterShopRoutes(router)
	response := performJSONRequest(t, router, http.MethodGet, "/api/shop/orders/"+order.OrderNo, nil, map[string]string{"Authorization": "Bearer " + token})
	require.Equal(t, http.StatusOK, response.Code)
	body := decodeJSONBody(t, response)
	require.Equal(t, models.OrderFulfillmentStatusManualReview, body["fulfillment_status"])
	require.NotContains(t, body, "card")
	require.NotContains(t, body, "card_code")
}

func TestShopOrderStatusReturnsTemporaryErrorWhenFulfillmentReadFails(t *testing.T) {
	db := setupShopCheckoutSecurityTestDB(t)
	order := &models.Order{OrderID: "checkout-fulfillment-query-error-order", OrderNo: "ORD-CHECKOUT-FULFILLMENT-QUERY-ERROR", AppID: "checkout-fulfillment-query-error-app", TotalAmount: 10, TotalAmountMinor: 1000, Currency: "CNY", Status: models.OrderStatusDelivered, Source: "shop", ShopContractVersion: 1, PaymentInitStatus: "ready"}
	require.NoError(t, db.Create(order).Error)
	require.NoError(t, db.Create(&models.ShopOrderAccess{OrderID: order.OrderID, AppID: order.AppID, EmailCiphertext: "cipher", EmailDigest: "digest", EmailPreview: "b***@example.com", QueryPasswordHash: "hash"}).Error)
	security := services.NewShopOrderSecurityService(db)
	_, token, err := security.IssueOrderSession(order.OrderID, order.AppID, time.Now().UTC(), time.Hour)
	require.NoError(t, err)
	require.NoError(t, db.Callback().Query().Before("gorm:query").Register("fail-public-shop-fulfillment-read", func(tx *gorm.DB) {
		if tx.Statement.Table == "order_fulfillments" {
			require.Error(t, tx.AddError(errors.New("fulfillment read unavailable")))
		}
	}))

	router := gin.New()
	RegisterShopRoutes(router)
	response := performJSONRequest(t, router, http.MethodGet, "/api/shop/orders/"+order.OrderNo, nil, map[string]string{"Authorization": "Bearer " + token})
	require.Equal(t, http.StatusServiceUnavailable, response.Code)
	require.Equal(t, "订单信息暂时不可用，请稍后重试", decodeJSONBody(t, response)["error"])
}
