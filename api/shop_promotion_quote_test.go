/******************************************************************************
 *  File: api/shop_promotion_quote_test.go
 *  Description: Unit tests for shop_promotion_quote module
 *
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-08-17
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
	"net/http"
	"testing"
	"time"

	"hexlm/database/models"
	"hexlm/internal/kit"
	"hexlm/internal/services"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func setupShopPromotionQuoteTestEnv(t *testing.T) {
	t.Helper()
	db := setupShopCheckoutSecurityTestDB(t)
	oldCache := kit.GlobalCache
	oldLimiter := shopPromotionQuoteRateLimiter
	kit.GlobalCache = kit.NewCacheManager(kit.NewMemoryCache(), nil)
	shopPromotionQuoteRateLimiter = kit.NewRateLimitManager(kit.RateLimitConfig{
		Enabled: true, Algorithm: "token_bucket", Capacity: 100, Rate: 100,
	})
	t.Cleanup(func() {
		if kit.GlobalCache != nil {
			_ = kit.GlobalCache.Close()
		}
		kit.GlobalCache = oldCache
		shopPromotionQuoteRateLimiter = oldLimiter
	})

	now := time.Now().UTC()
	startAt, endAt := now.Add(-time.Hour), now.Add(time.Hour)
	require.NoError(t, db.Create(&models.App{
		AppID: "quote-app", UserID: "quote-owner", Name: "Quote Shop", Status: "active", MarketEnabled: true,
	}).Error)
	require.NoError(t, db.Create(&models.Product{
		ProductID: "quote-product", AppID: "quote-app", Name: "Quote Product",
		Type: models.ProductTypeTime, TimeValue: 60, CardUsageType: models.CardUsageLogin,
		Price: 100, Status: models.ProductStatusActive, MaxQuantityPerOrder: 2,
	}).Error)
	require.NoError(t, db.Create(&models.Product{
		ProductID: "quote-other-product", AppID: "quote-app", Name: "Other Quote Product",
		Type: models.ProductTypeTime, TimeValue: 60, CardUsageType: models.CardUsageLogin,
		Price: 100, Status: models.ProductStatusActive, MaxQuantityPerOrder: 2,
	}).Error)
	require.NoError(t, db.Create(&models.Promotion{
		ChannelID: "quote-promotion", AppID: "quote-app", UserID: "quote-owner", Name: "Quote Coupon", Code: "QUOTE20",
		Type: models.PromotionTypeCoupon, DiscountType: "percent", DiscountValue: 20, ApplyToProducts: "all",
		Status: models.PromotionStatusActive, StartAt: &startAt, EndAt: &endAt,
	}).Error)
	require.NoError(t, db.Create(&models.PaymentChannel{
		ID: "quote-channel", UserID: "quote-owner", Name: "Quote Channel", Code: "alipay", Type: "online",
		Status: models.PaymentChannelStatusActive, HealthStatus: "healthy", MaxAmount: 90,
	}).Error)
}

func quoteRequestSetup(c *gin.Context, req *http.Request) {
	req.RemoteAddr = "198.51.100.20:12345"
}

func TestShopPromotionQuoteRateLimitsRejectEachDimension(t *testing.T) {
	setupShopPromotionQuoteTestEnv(t)
	policies := []shopPromotionQuoteRatePolicy{
		{Dimension: "ip", RateInterval: time.Hour, RateBurst: 2, DailyInterval: 24 * time.Hour, DailyBurst: 100},
		{Dimension: "app", RateInterval: time.Hour, RateBurst: 2, DailyInterval: 24 * time.Hour, DailyBurst: 100},
		{Dimension: "product", RateInterval: time.Hour, RateBurst: 2, DailyInterval: 24 * time.Hour, DailyBurst: 100},
	}

	for _, dimension := range []string{"ip", "app", "product"} {
		t.Run(dimension, func(t *testing.T) {
			for attempt := 0; attempt < 2; attempt++ {
				ip := "198.51.100." + string(rune('1'+attempt))
				appID := "app-" + dimension + string(rune('1'+attempt))
				productID := "product-" + dimension + string(rune('1'+attempt))
				switch dimension {
				case "ip":
					ip = "198.51.100.99"
				case "app":
					appID = "fixed-app-" + dimension
				case "product":
					productID = "fixed-product-" + dimension
				}
				require.NoError(t, enforceShopPromotionQuoteRateLimitsWithPolicies(context.Background(), ip, appID, productID, policies))
			}
			err := enforceShopPromotionQuoteRateLimitsWithPolicies(context.Background(), "198.51.100.99", "fixed-app-"+dimension, "fixed-product-"+dimension, policies)
			require.ErrorIs(t, err, errShopPromotionQuoteRateLimited)
		})
	}
}

func TestShopPromotionQuoteRateLimitsRollbackEarlierDimensions(t *testing.T) {
	setupShopPromotionQuoteTestEnv(t)
	policies := []shopPromotionQuoteRatePolicy{
		{Dimension: "ip", RateInterval: 23 * time.Hour, RateBurst: 1, DailyInterval: 24 * time.Hour, DailyBurst: 1000},
		{Dimension: "app", RateInterval: 23 * time.Hour, RateBurst: 1, DailyInterval: 24 * time.Hour, DailyBurst: 1000},
		{Dimension: "product", RateInterval: 23 * time.Hour, RateBurst: 1, DailyInterval: 24 * time.Hour, DailyBurst: 1000},
	}

	// Exhaust only the later product dimension. The next request must release
	// its earlier IP and app reservations when product is rejected.
	require.NoError(t, enforceShopPromotionQuoteRateLimitsWithPolicies(
		context.Background(), "198.51.100.200", "rollback-seed-app", "rollback-product", policies[2:],
	))
	require.ErrorIs(t, enforceShopPromotionQuoteRateLimitsWithPolicies(
		context.Background(), "198.51.100.201", "rollback-candidate-app", "rollback-product", policies,
	), errShopPromotionQuoteRateLimited)

	require.NoError(t, enforceShopPromotionQuoteRateLimitsWithPolicies(
		context.Background(), "198.51.100.201", "rollback-candidate-app", "rollback-other-product", policies,
	))
}

func TestShopPromotionQuoteRateLimitsRollbackShortWindowsWhenDailyWindowRejects(t *testing.T) {
	setupShopPromotionQuoteTestEnv(t)
	policies := []shopPromotionQuoteRatePolicy{
		{Dimension: "ip", RateInterval: 23 * time.Hour, RateBurst: 2, DailyInterval: 24 * time.Hour, DailyBurst: 1000},
		{Dimension: "app", RateInterval: 23 * time.Hour, RateBurst: 2, DailyInterval: 24 * time.Hour, DailyBurst: 1000},
		{Dimension: "product", RateInterval: 23 * time.Hour, RateBurst: 2, DailyInterval: 24 * time.Hour, DailyBurst: 1},
	}

	// Consume the product's only daily token while leaving one short-window
	// token available. The next request must roll back every earlier window
	// after the product daily window rejects it.
	require.NoError(t, enforceShopPromotionQuoteRateLimitsWithPolicies(
		context.Background(), "198.51.100.210", "daily-seed-app", "daily-limited-product", policies[2:]),
	)
	require.ErrorIs(t, enforceShopPromotionQuoteRateLimitsWithPolicies(
		context.Background(), "198.51.100.211", "daily-candidate-app", "daily-limited-product", policies,
	), errShopPromotionQuoteRateLimited)

	// If the failed attempt had consumed IP/app capacity, this independent
	// product request would be rejected despite having fresh dimensions.
	require.NoError(t, enforceShopPromotionQuoteRateLimitsWithPolicies(
		context.Background(), "198.51.100.211", "daily-candidate-app", "daily-other-product", policies,
	))
}

func TestIssueShopPromotionQuoteCredentialUsesProvidedClockForTTL(t *testing.T) {
	setupShopPromotionQuoteTestEnv(t)
	now := time.Now().UTC().Add(-2 * time.Hour)
	quote := services.ShopGuestQuote{
		PromotionID: "quote-promotion", AmountMinor: 8000, Currency: "CNY", ExpiresAt: now.Add(5 * time.Minute),
	}

	token, expiresAt, err := issueShopPromotionQuoteCredential(context.Background(), "quote-app", "quote-product", 1, quote, now)
	require.NoError(t, err)
	require.Equal(t, quote.ExpiresAt, expiresAt)

	credential, err := readShopPromotionQuoteCredential(context.Background(), token, "quote-app", "quote-product", 1, now)
	require.NoError(t, err)
	require.Equal(t, quote.PromotionID, credential.PromotionID)
}

type quoteCacheGetMiss struct {
	kit.Cache
}

func (quoteCacheGetMiss) Exists(context.Context, string) (bool, error) {
	return true, nil
}

func (quoteCacheGetMiss) Get(context.Context, string, interface{}) error {
	return kit.ErrCacheMiss
}

func TestReadShopPromotionQuoteCredentialClassifiesConcurrentCacheMiss(t *testing.T) {
	setupShopPromotionQuoteTestEnv(t)
	oldCache := kit.GlobalCache
	replacement := quoteCacheGetMiss{Cache: kit.NewMemoryCache()}
	kit.GlobalCache = kit.NewCacheManager(replacement, nil)
	t.Cleanup(func() {
		_ = kit.GlobalCache.Close()
		kit.GlobalCache = oldCache
	})

	_, err := readShopPromotionQuoteCredential(context.Background(), "racy-token", "quote-app", "quote-product", 1, time.Now().UTC())
	require.ErrorIs(t, err, errShopPromotionQuoteReconfirmation)
}

func TestShopPromotionQuoteIssuesBoundCredentialForChannels(t *testing.T) {
	setupShopPromotionQuoteTestEnv(t)
	quoteResponse := invokeJSONHandler(t, GetShopQuote, http.MethodPost, "/api/shop/quote", map[string]any{
		"app_id": "quote-app", "product_id": "quote-product", "quantity": 1, "promotion_code": "QUOTE20",
	}, quoteRequestSetup)
	require.Equal(t, http.StatusOK, quoteResponse.Code)
	require.Equal(t, "no-store", quoteResponse.Header().Get(shopCacheControlHeader))
	require.NotContains(t, quoteResponse.Body.String(), "QUOTE20")
	quoteBody := decodeJSONBody(t, quoteResponse)
	quoteToken, ok := quoteBody["quote_token"].(string)
	require.True(t, ok)
	require.NotEmpty(t, quoteToken)
	require.Equal(t, float64(8000), quoteBody["display_amount_minor"])

	discountedChannels := invokeJSONHandler(t, GetShopChannels, http.MethodPost, "/api/shop/channels", map[string]any{
		"app_id": "quote-app", "product_id": "quote-product", "quantity": 1,
		"quote_token": quoteToken, "promotion_code": "SHOULD-BE-IGNORED",
	}, nil)
	require.Equal(t, http.StatusOK, discountedChannels.Code)
	require.Equal(t, "no-store", discountedChannels.Header().Get(shopCacheControlHeader))
	require.Len(t, decodeJSONBody(t, discountedChannels)["channels"], 1)

	rawCodeChannels := invokeJSONHandler(t, GetShopChannels, http.MethodPost, "/api/shop/channels", map[string]any{
		"app_id": "quote-app", "product_id": "quote-product", "quantity": 1, "promotion_code": "QUOTE20",
	}, nil)
	require.Equal(t, http.StatusOK, rawCodeChannels.Code)
	require.Empty(t, decodeJSONBody(t, rawCodeChannels)["channels"])

	wrongProduct := invokeJSONHandler(t, GetShopChannels, http.MethodPost, "/api/shop/channels", map[string]any{
		"app_id": "quote-app", "product_id": "quote-other-product", "quantity": 1, "quote_token": quoteToken,
	}, nil)
	require.Equal(t, http.StatusConflict, wrongProduct.Code)
	require.Equal(t, "quote_reconfirmation_required", decodeJSONBody(t, wrongProduct)["code"])

	tamperedToken := invokeJSONHandler(t, GetShopChannels, http.MethodPost, "/api/shop/channels", map[string]any{
		"app_id": "quote-app", "product_id": "quote-product", "quantity": 1, "quote_token": quoteToken + "-changed",
	}, nil)
	require.Equal(t, http.StatusConflict, tamperedToken.Code)
	require.Equal(t, "quote_reconfirmation_required", decodeJSONBody(t, tamperedToken)["code"])

	require.NoError(t, kit.GlobalCache.Set(context.Background(), "shop-promotion-quote:token:expired", shopPromotionQuoteCredential{
		AppID: "quote-app", ProductID: "quote-product", Quantity: 1, PromotionID: "quote-promotion",
		DisplayAmountMinor: 8000, Currency: "CNY", ExpiresAt: time.Now().UTC().Add(-time.Minute),
	}, time.Minute))
	expired := invokeJSONHandler(t, GetShopChannels, http.MethodPost, "/api/shop/channels", map[string]any{
		"app_id": "quote-app", "product_id": "quote-product", "quantity": 1, "quote_token": "expired",
	}, nil)
	require.Equal(t, http.StatusConflict, expired.Code)
	require.Equal(t, "quote_reconfirmation_required", decodeJSONBody(t, expired)["code"])
}

func TestShopPromotionQuoteFailsClosedWhenProtectionIsUnavailable(t *testing.T) {
	setupShopPromotionQuoteTestEnv(t)
	oldCache := kit.GlobalCache
	kit.GlobalCache = nil
	t.Cleanup(func() { kit.GlobalCache = oldCache })

	response := invokeJSONHandler(t, GetShopQuote, http.MethodPost, "/api/shop/quote", map[string]any{
		"app_id": "quote-app", "product_id": "quote-product", "promotion_code": "QUOTE20",
	}, quoteRequestSetup)
	require.Equal(t, http.StatusServiceUnavailable, response.Code)
	require.Equal(t, "promotion_quote_unavailable", decodeJSONBody(t, response)["code"])
}
