/******************************************************************************
 *  File: api/shop_checkout_challenge_test.go
 *  Description: Unit tests for shop_checkout_challenge module
 *  
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-08-13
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
	"net/http/httptest"
	"testing"
	"time"

	"hexlm/database/models"
	"hexlm/internal/kit"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func setupShopCheckoutChallengeCache(t *testing.T) {
	t.Helper()
	oldCache := kit.GlobalCache
	oldLimiter := shopCheckoutRiskLimiter
	kit.GlobalCache = kit.NewCacheManager(kit.NewMemoryCache(), nil)
	shopCheckoutRiskLimiter = kit.NewRateLimitManager(kit.RateLimitConfig{
		Enabled: true, Algorithm: "token_bucket", Capacity: 100, Rate: 100,
	})
	t.Cleanup(func() {
		if kit.GlobalCache != nil {
			_ = kit.GlobalCache.Close()
		}
		kit.GlobalCache = oldCache
		shopCheckoutRiskLimiter = oldLimiter
	})
}

func testShopCheckoutScope() shopCheckoutScope {
	return shopCheckoutScope{
		AppID: "challenge-app", ProductID: "challenge-product", IPDigest: "ip-digest",
		EmailDigest: "email-digest", AmountMinor: 1200, Quantity: 1,
	}
}

func TestShopCheckoutChallengeCacheUnavailable(t *testing.T) {
	oldCache := kit.GlobalCache
	kit.GlobalCache = nil
	t.Cleanup(func() { kit.GlobalCache = oldCache })

	ctx := context.Background()
	scope := testShopCheckoutScope()
	required, err := isShopCheckoutChallengeRequired(ctx, scope)
	require.False(t, required)
	require.ErrorIs(t, err, errShopCheckoutProtectionDown)
	require.ErrorIs(t, markShopCheckoutChallengeRequired(ctx, scope), errShopCheckoutProtectionDown)
	_, _, err = issueShopCheckoutChallenge(ctx, scope)
	require.ErrorIs(t, err, errShopCheckoutProtectionDown)
	require.ErrorIs(t, consumeShopCheckoutPass(ctx, "pass", scope), errShopCheckoutProtectionDown)
}

func TestShopCheckoutChallengeMarkerAndIssue(t *testing.T) {
	setupShopCheckoutChallengeCache(t)
	ctx := context.Background()
	scope := testShopCheckoutScope()

	required, err := isShopCheckoutChallengeRequired(ctx, scope)
	require.NoError(t, err)
	require.False(t, required)
	require.NoError(t, markShopCheckoutChallengeRequired(ctx, scope))
	required, err = isShopCheckoutChallengeRequired(ctx, scope)
	require.NoError(t, err)
	require.True(t, required)

	challengeID, image, err := issueShopCheckoutChallenge(ctx, scope)
	require.NoError(t, err)
	require.NotEmpty(t, challengeID)
	require.NotEmpty(t, image)
}

func TestShopCheckoutChallengeRejectsInvalidAnswerAndPass(t *testing.T) {
	setupShopCheckoutChallengeCache(t)
	ctx := context.Background()
	scope := testShopCheckoutScope()
	answerDigest, err := kit.ShopDomainDigest("abc4", "shop-checkout-captcha-answer")
	require.NoError(t, err)
	require.NoError(t, kit.GlobalCache.Set(ctx, "shop-checkout:challenge:invalid", shopCheckoutChallenge{
		Scope: scope, AnswerDigest: answerDigest,
	}, time.Minute))

	_, err = verifyShopCheckoutChallenge(ctx, "", "abc4", scope)
	require.ErrorIs(t, err, errShopCheckoutChallengeRequired)
	_, err = verifyShopCheckoutChallenge(ctx, "invalid", "wrong", scope)
	require.ErrorIs(t, err, errShopCheckoutChallengeRequired)
	_, err = verifyShopCheckoutChallenge(ctx, "missing", "abc4", scope)
	require.ErrorIs(t, err, errShopCheckoutChallengeRequired)
	require.ErrorIs(t, consumeShopCheckoutPass(ctx, "", scope), errShopCheckoutChallengeRequired)
	require.ErrorIs(t, consumeShopCheckoutPass(ctx, "missing", scope), errShopCheckoutChallengeRequired)
}

func TestShopCheckoutChallengePassIsScopedAndSingleUse(t *testing.T) {
	setupShopCheckoutChallengeCache(t)
	ctx := context.Background()
	scope := testShopCheckoutScope()
	answerDigest, err := kit.ShopDomainDigest("abc4", "shop-checkout-captcha-answer")
	require.NoError(t, err)
	require.NoError(t, kit.GlobalCache.Set(ctx, "shop-checkout:challenge:test", shopCheckoutChallenge{
		Scope: scope, AnswerDigest: answerDigest,
	}, time.Minute))

	pass, err := verifyShopCheckoutChallenge(ctx, "test", "AbC4", scope)
	require.NoError(t, err)
	require.NotEmpty(t, pass)
	require.NoError(t, consumeShopCheckoutPass(ctx, pass, scope))
	require.ErrorIs(t, consumeShopCheckoutPass(ctx, pass, scope), errShopCheckoutChallengeRequired)
}

func TestShopCheckoutChallengeRejectsMismatchedScope(t *testing.T) {
	setupShopCheckoutChallengeCache(t)
	ctx := context.Background()
	scope := testShopCheckoutScope()
	answerDigest, err := kit.ShopDomainDigest("abc4", "shop-checkout-captcha-answer")
	require.NoError(t, err)
	require.NoError(t, kit.GlobalCache.Set(ctx, "shop-checkout:challenge:mismatch", shopCheckoutChallenge{
		Scope: scope, AnswerDigest: answerDigest,
	}, time.Minute))

	mismatched := scope
	mismatched.Quantity = 2
	_, err = verifyShopCheckoutChallenge(ctx, "mismatch", "abc4", mismatched)
	require.ErrorIs(t, err, errShopCheckoutChallengeRequired)
}

func TestShopCheckoutRiskRejectsUnavailableOrInvalidPolicy(t *testing.T) {
	setupShopCheckoutChallengeCache(t)
	oldLimiter := shopCheckoutRiskLimiter
	oldPolicies := shopCheckoutRiskPolicies
	t.Cleanup(func() {
		shopCheckoutRiskLimiter = oldLimiter
		shopCheckoutRiskPolicies = oldPolicies
	})

	shopCheckoutRiskLimiter = nil
	decision, err := evaluateShopCheckoutRisk(context.Background(), testShopCheckoutScope())
	require.Equal(t, shopCheckoutRiskRateLimited, decision)
	require.ErrorIs(t, err, errShopCheckoutProtectionDown)

	shopCheckoutRiskLimiter = kit.NewDisabledRateLimiter()
	shopCheckoutRiskPolicies = []shopCheckoutRiskPolicy{{Dimension: "missing", ChallengeBurst: 1, HardBurst: 2}}
	decision, err = evaluateShopCheckoutRisk(context.Background(), testShopCheckoutScope())
	require.Equal(t, shopCheckoutRiskRateLimited, decision)
	require.ErrorIs(t, err, errShopCheckoutProtectionDown)
}

func TestShopCheckoutChallengeHandlersRequireOrIssueCaptcha(t *testing.T) {
	db := setupShopPaymentLimitTestEnv(t)
	setupShopCheckoutChallengeCache(t)
	require.NoError(t, db.Create(&models.Product{
		ProductID: "challenge-handler-product", AppID: "shop-limit-app", Name: "Challenge Product",
		Type: models.ProductTypeTime, TimeValue: 3600, CardUsageType: models.CardUsageLogin,
		Price: 20, Status: models.ProductStatusActive, MaxQuantityPerOrder: 1,
	}).Error)

	request := map[string]any{
		"app_id": "shop-limit-app", "product_id": "challenge-handler-product",
		"buyer_email": "buyer@example.test", "display_amount_minor": int64(2000), "quantity": 1,
	}
	setupClientIP := func(c *gin.Context, req *http.Request) {
		req.RemoteAddr = "198.51.100.10:12345"
	}

	notRequired := invokeJSONHandler(t, CreateShopCheckoutChallenge, http.MethodPost, "/api/shop/checkout-challenges", request, setupClientIP)
	require.Equal(t, http.StatusConflict, notRequired.Code)
	require.Equal(t, "checkout_challenge_not_required", decodeJSONBody(t, notRequired)["code"])

	ctx, _ := gin.CreateTestContext(httptest.NewRecorder())
	ctx.Request = httptest.NewRequest(http.MethodPost, "/api/shop/checkout-challenges", nil)
	ctx.Request.RemoteAddr = "198.51.100.10:12345"
	scope, status, errBody := resolveShopCheckoutChallengeScope(ctx, shopCheckoutChallengeRequest{
		AppID: "shop-limit-app", ProductID: "challenge-handler-product", BuyerEmail: "buyer@example.test",
		DisplayAmountMinor: 2000, Quantity: 1,
	})
	require.Nil(t, errBody)
	require.Zero(t, status)
	require.NoError(t, markShopCheckoutChallengeRequired(context.Background(), scope))

	issued := invokeJSONHandler(t, CreateShopCheckoutChallenge, http.MethodPost, "/api/shop/checkout-challenges", request, setupClientIP)
	issuedBody := decodeJSONBody(t, issued)
	require.Equal(t, http.StatusOK, issued.Code)
	require.NotEmpty(t, issuedBody["challenge_id"])
	require.NotEmpty(t, issuedBody["image"])
	require.Equal(t, "no-store", issued.Header().Get(shopCacheControlHeader))

	answerDigest, err := kit.ShopDomainDigest("a1b2", "shop-checkout-captcha-answer")
	require.NoError(t, err)
	require.NoError(t, kit.GlobalCache.Set(context.Background(), "shop-checkout:challenge:verify-handler", shopCheckoutChallenge{
		Scope: scope, AnswerDigest: answerDigest,
	}, time.Minute))
	verifyRequest := map[string]any{
		"app_id": "shop-limit-app", "product_id": "challenge-handler-product",
		"buyer_email": "buyer@example.test", "display_amount_minor": int64(2000), "quantity": 1,
		"challenge_id": "verify-handler", "answer": "A1B2",
	}
	verified := invokeJSONHandler(t, VerifyShopCheckoutChallenge, http.MethodPost, "/api/shop/checkout-challenges/verify", verifyRequest, setupClientIP)
	verifiedBody := decodeJSONBody(t, verified)
	require.Equal(t, http.StatusOK, verified.Code)
	require.NotEmpty(t, verifiedBody["checkout_pass"])
	require.Equal(t, float64(shopCheckoutPassTTL.Seconds()), verifiedBody["expires_in"])
	require.Equal(t, "no-store", verified.Header().Get(shopCacheControlHeader))
}

func TestShopCheckoutChallengeHandlersRejectMalformedOrInvalidRequests(t *testing.T) {
	db := setupShopPaymentLimitTestEnv(t)
	setupShopCheckoutChallengeCache(t)
	require.NoError(t, db.Create(&models.Product{
		ProductID: "challenge-invalid-product", AppID: "shop-limit-app", Name: "Invalid Challenge Product",
		Type: models.ProductTypeTime, TimeValue: 3600, CardUsageType: models.CardUsageLogin,
		Price: 20, Status: models.ProductStatusActive, MaxQuantityPerOrder: 1,
	}).Error)

	malformed := invokeJSONHandler(t, CreateShopCheckoutChallenge, http.MethodPost, "/api/shop/checkout-challenges", nil, nil)
	require.Equal(t, http.StatusBadRequest, malformed.Code)
	require.Equal(t, "参数错误", decodeJSONBody(t, malformed)["error"])

	malformedVerify := invokeJSONHandler(t, VerifyShopCheckoutChallenge, http.MethodPost, "/api/shop/checkout-challenges/verify", nil, nil)
	require.Equal(t, http.StatusBadRequest, malformedVerify.Code)
	require.Equal(t, "参数错误", decodeJSONBody(t, malformedVerify)["error"])

	request := map[string]any{
		"app_id": "shop-limit-app", "product_id": "challenge-invalid-product",
		"buyer_email": "buyer@example.test", "display_amount_minor": int64(2000), "quantity": 1,
		"challenge_id": "expired", "answer": "a1b2",
	}
	invalid := invokeJSONHandler(t, VerifyShopCheckoutChallenge, http.MethodPost, "/api/shop/checkout-challenges/verify", request, func(c *gin.Context, req *http.Request) {
		req.RemoteAddr = "198.51.100.20:12345"
	})
	require.Equal(t, http.StatusBadRequest, invalid.Code)
	invalidBody := decodeJSONBody(t, invalid)
	require.Equal(t, "checkout_challenge_invalid", invalidBody["code"])
	require.Equal(t, "验证码错误或已过期", invalidBody["error"])

	request["buyer_email"] = "invalid"
	invalidScope := invokeJSONHandler(t, VerifyShopCheckoutChallenge, http.MethodPost, "/api/shop/checkout-challenges/verify", request, nil)
	require.Equal(t, http.StatusBadRequest, invalidScope.Code)
	require.Equal(t, "邮箱格式无效", decodeJSONBody(t, invalidScope)["error"])
}

func TestShopCheckoutChallengeHandlersRejectScopeValidationFailures(t *testing.T) {
	db := setupShopPaymentLimitTestEnv(t)
	setupShopCheckoutChallengeCache(t)
	require.NoError(t, db.Create(&models.Product{
		ProductID: "challenge-scope-product", AppID: "shop-limit-app", Name: "Scope Product",
		Type: models.ProductTypeTime, TimeValue: 3600, CardUsageType: models.CardUsageLogin,
		Price: 20, Status: models.ProductStatusActive, MaxQuantityPerOrder: 1,
	}).Error)
	base := map[string]any{
		"app_id": "shop-limit-app", "product_id": "challenge-scope-product",
		"buyer_email": "buyer@example.test", "display_amount_minor": int64(2000), "quantity": 1,
	}
	tests := []struct {
		name     string
		override map[string]any
		status   int
		code     string
	}{
		{name: "default quantity", override: map[string]any{"quantity": 0}, status: http.StatusConflict, code: "checkout_challenge_not_required"},
		{name: "invalid quantity", override: map[string]any{"quantity": -1}, status: http.StatusBadRequest, code: "invalid_quantity"},
		{name: "quantity exceeds product limit", override: map[string]any{"quantity": 2, "display_amount_minor": int64(4000)}, status: http.StatusBadRequest, code: "quantity_exceeds_limit"},
		{name: "invalid email", override: map[string]any{"buyer_email": "invalid"}, status: http.StatusBadRequest},
		{name: "missing product", override: map[string]any{"product_id": "missing-product"}, status: http.StatusNotFound},
		{name: "stale quote", override: map[string]any{"display_amount_minor": int64(9999)}, status: http.StatusConflict, code: "price_changed"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			request := make(map[string]any, len(base)+len(test.override))
			for key, value := range base {
				request[key] = value
			}
			for key, value := range test.override {
				request[key] = value
			}
			response := invokeJSONHandler(t, CreateShopCheckoutChallenge, http.MethodPost, "/api/shop/checkout-challenges", request, nil)
			require.Equal(t, test.status, response.Code)
			if test.code != "" {
				require.Equal(t, test.code, decodeJSONBody(t, response)["code"])
			}
		})
	}
}

func TestShopCheckoutChallengeHandlersFailClosedWithoutCache(t *testing.T) {
	db := setupShopPaymentLimitTestEnv(t)
	require.NoError(t, db.Create(&models.Product{
		ProductID: "challenge-cache-product", AppID: "shop-limit-app", Name: "Cache Product",
		Type: models.ProductTypeTime, TimeValue: 3600, CardUsageType: models.CardUsageLogin,
		Price: 20, Status: models.ProductStatusActive, MaxQuantityPerOrder: 1,
	}).Error)
	oldCache := kit.GlobalCache
	kit.GlobalCache = nil
	t.Cleanup(func() { kit.GlobalCache = oldCache })
	request := map[string]any{
		"app_id": "shop-limit-app", "product_id": "challenge-cache-product",
		"buyer_email": "buyer@example.test", "display_amount_minor": int64(2000), "quantity": 1,
	}

	created := invokeJSONHandler(t, CreateShopCheckoutChallenge, http.MethodPost, "/api/shop/checkout-challenges", request, nil)
	require.Equal(t, http.StatusServiceUnavailable, created.Code)
	require.Equal(t, "checkout_protection_unavailable", decodeJSONBody(t, created)["code"])

	request["challenge_id"] = "unused"
	request["answer"] = "a1b2"
	verified := invokeJSONHandler(t, VerifyShopCheckoutChallenge, http.MethodPost, "/api/shop/checkout-challenges/verify", request, nil)
	require.Equal(t, http.StatusServiceUnavailable, verified.Code)
	require.Equal(t, "checkout_protection_unavailable", decodeJSONBody(t, verified)["code"])
}

func TestShopCheckoutRiskEscalatesFromAllowToChallengeAndRateLimit(t *testing.T) {
	setupShopCheckoutChallengeCache(t)
	oldPolicies := shopCheckoutRiskPolicies
	shopCheckoutRiskPolicies = []shopCheckoutRiskPolicy{{Dimension: "ip", ChallengeBurst: 1, HardBurst: 3}}
	t.Cleanup(func() { shopCheckoutRiskPolicies = oldPolicies })

	ctx := context.Background()
	scope := testShopCheckoutScope()
	decision, err := evaluateShopCheckoutRisk(ctx, scope)
	require.NoError(t, err)
	require.Equal(t, shopCheckoutRiskAllow, decision)
	decision, err = evaluateShopCheckoutRisk(ctx, scope)
	require.NoError(t, err)
	require.Equal(t, shopCheckoutRiskChallengeRequired, decision)
	decision, err = evaluateShopCheckoutRisk(ctx, scope)
	require.NoError(t, err)
	require.Equal(t, shopCheckoutRiskChallengeRequired, decision)
	decision, err = evaluateShopCheckoutRisk(ctx, scope)
	require.NoError(t, err)
	require.Equal(t, shopCheckoutRiskRateLimited, decision)
}
