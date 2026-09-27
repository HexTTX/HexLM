/******************************************************************************
 *  File: api/shop_checkout_challenge.go
 *  Description: HTTP API handlers for shop / challenge, providing shopCheckoutRiskDecision and related types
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
	"crypto/subtle"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"hexlm/database/models"
	"hexlm/internal/kit"
	"hexlm/internal/services"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/mojocn/base64Captcha"
)

const (
	shopCheckoutChallengeTTL             = 5 * time.Minute
	shopCheckoutPassTTL                  = 2 * time.Minute
	shopCheckoutRiskTTL                  = time.Minute
	shopCheckoutPromotionDisabledMessage = "优惠活动当前未启用"
	shopCheckoutPromotionRejectedMessage = "优惠代码无效或暂不可用"
)

var (
	errShopCheckoutChallengeRequired = errors.New("shop checkout challenge required")
	errShopCheckoutProtectionDown    = errors.New("shop checkout protection unavailable")
)

type shopCheckoutRiskDecision string

const (
	shopCheckoutRiskAllow             shopCheckoutRiskDecision = "allow"
	shopCheckoutRiskChallengeRequired shopCheckoutRiskDecision = "challenge_required"
	shopCheckoutRiskRateLimited       shopCheckoutRiskDecision = "rate_limited"
)

type shopCheckoutRiskPolicy struct {
	Dimension      string
	ChallengeBurst int
	HardBurst      int
}

var shopCheckoutRiskLimiter = kit.NewRateLimitManager(kit.RateLimitConfig{
	Enabled: true, Algorithm: "token_bucket", Capacity: 100, Rate: 100,
})

var shopCheckoutRiskPolicies = []shopCheckoutRiskPolicy{
	{Dimension: "ip", ChallengeBurst: 3, HardBurst: 8},
	{Dimension: "app", ChallengeBurst: 20, HardBurst: 80},
	{Dimension: "product", ChallengeBurst: 10, HardBurst: 40},
	{Dimension: "email", ChallengeBurst: 3, HardBurst: 8},
}

type shopCheckoutScope struct {
	AppID       string `json:"app_id"`
	ProductID   string `json:"product_id"`
	IPDigest    string `json:"ip_digest"`
	EmailDigest string `json:"email_digest"`
	AmountMinor int64  `json:"amount_minor"`
	Quantity    int    `json:"quantity"`
}

type shopCheckoutChallenge struct {
	Scope        shopCheckoutScope `json:"scope"`
	AnswerDigest string            `json:"answer_digest"`
}

type shopCheckoutChallengeRequest struct {
	AppID              string `json:"app_id"`
	ShopKey            string `json:"shop_key"`
	ProductID          string `json:"product_id"`
	BuyerEmail         string `json:"buyer_email"`
	PromotionID        string `json:"promotion_id"`
	PromotionCode      string `json:"promotion_code"`
	DisplayAmountMinor int64  `json:"display_amount_minor"`
	Quantity           int    `json:"quantity"`
}

type shopCheckoutChallengeVerifyRequest struct {
	ChallengeID        string `json:"challenge_id"`
	Answer             string `json:"answer"`
	AppID              string `json:"app_id"`
	ShopKey            string `json:"shop_key"`
	ProductID          string `json:"product_id"`
	BuyerEmail         string `json:"buyer_email"`
	PromotionID        string `json:"promotion_id"`
	PromotionCode      string `json:"promotion_code"`
	DisplayAmountMinor int64  `json:"display_amount_minor"`
	Quantity           int    `json:"quantity"`
}

func shopCheckoutCache() (*kit.CacheManager, error) {
	cache := kit.GlobalCacheManager()
	if cache == nil {
		return nil, errShopCheckoutProtectionDown
	}
	return cache, nil
}

func shopCheckoutScopeFor(c *gin.Context, appID, productID, normalizedEmail string, amountMinor int64, quantity int) (shopCheckoutScope, error) {
	ipDigest, err := kit.ShopDomainDigest(strings.TrimSpace(c.ClientIP()), "shop-checkout-risk-ip")
	if err != nil {
		return shopCheckoutScope{}, err
	}
	emailDigest, err := kit.ShopDomainDigest(normalizedEmail, "shop-checkout-risk-email")
	if err != nil {
		return shopCheckoutScope{}, err
	}
	return shopCheckoutScope{
		AppID: appID, ProductID: productID, IPDigest: ipDigest, EmailDigest: emailDigest,
		AmountMinor: amountMinor, Quantity: quantity,
	}, nil
}

func (scope shopCheckoutScope) matches(other shopCheckoutScope) bool {
	return scope.AppID == other.AppID &&
		scope.ProductID == other.ProductID &&
		scope.IPDigest == other.IPDigest &&
		scope.EmailDigest == other.EmailDigest &&
		scope.AmountMinor == other.AmountMinor &&
		scope.Quantity == other.Quantity
}

func (scope shopCheckoutScope) challengeMarkerKey() (string, error) {
	value := fmt.Sprintf("%s:%s:%s:%s:%d:%d", scope.AppID, scope.ProductID, scope.IPDigest, scope.EmailDigest, scope.AmountMinor, scope.Quantity)
	digest, err := kit.ShopDomainDigest(value, "shop-checkout-challenge-marker")
	if err != nil {
		return "", err
	}
	return "shop-checkout:challenge-required:" + digest, nil
}

func markShopCheckoutChallengeRequired(ctx context.Context, scope shopCheckoutScope) error {
	cache, err := shopCheckoutCache()
	if err != nil {
		return err
	}
	key, err := scope.challengeMarkerKey()
	if err != nil {
		return errShopCheckoutProtectionDown
	}
	if err := cache.Set(ctx, key, "1", shopCheckoutChallengeTTL); err != nil {
		return errShopCheckoutProtectionDown
	}
	return nil
}

func isShopCheckoutChallengeRequired(ctx context.Context, scope shopCheckoutScope) (bool, error) {
	cache, err := shopCheckoutCache()
	if err != nil {
		return false, err
	}
	key, err := scope.challengeMarkerKey()
	if err != nil {
		return false, errShopCheckoutProtectionDown
	}
	return cache.Exists(ctx, key)
}

func evaluateShopCheckoutRisk(ctx context.Context, scope shopCheckoutScope) (shopCheckoutRiskDecision, error) {
	if shopCheckoutRiskLimiter == nil {
		return shopCheckoutRiskRateLimited, errShopCheckoutProtectionDown
	}
	values := map[string]string{
		"ip": scope.IPDigest, "app": scope.AppID, "product": scope.ProductID, "email": scope.EmailDigest,
	}
	challengeRequired := false
	for _, policy := range shopCheckoutRiskPolicies {
		value := strings.TrimSpace(values[policy.Dimension])
		if value == "" || policy.ChallengeBurst < 1 || policy.HardBurst <= policy.ChallengeBurst {
			return shopCheckoutRiskRateLimited, errShopCheckoutProtectionDown
		}
		hardAllowed, err := shopCheckoutRiskLimiter.AllowWithLimit(ctx, fmt.Sprintf("shop-checkout-risk:%s:hard:%s", policy.Dimension, value), shopCheckoutRiskTTL, policy.HardBurst)
		if err != nil {
			return shopCheckoutRiskRateLimited, errShopCheckoutProtectionDown
		}
		if !hardAllowed {
			return shopCheckoutRiskRateLimited, nil
		}
		challengeAllowed, err := shopCheckoutRiskLimiter.AllowWithLimit(ctx, fmt.Sprintf("shop-checkout-risk:%s:challenge:%s", policy.Dimension, value), shopCheckoutRiskTTL, policy.ChallengeBurst)
		if err != nil {
			return shopCheckoutRiskRateLimited, errShopCheckoutProtectionDown
		}
		if !challengeAllowed {
			challengeRequired = true
		}
	}
	if challengeRequired {
		return shopCheckoutRiskChallengeRequired, nil
	}
	return shopCheckoutRiskAllow, nil
}

func buildShopCheckoutCaptchaDriver() *base64Captcha.DriverString {
	return &base64Captcha.DriverString{
		Height: 48, Width: 160, NoiseCount: 0, ShowLineOptions: 2, Length: 4,
		Source: "ABCDEFGHJKMNPQRSTUVWXYZabcdefghjkmnpqrstuvwxyz23456789",
	}
}

func issueShopCheckoutChallenge(ctx context.Context, scope shopCheckoutScope) (string, string, error) {
	cache, err := shopCheckoutCache()
	if err != nil {
		return "", "", err
	}
	driver := buildShopCheckoutCaptchaDriver()
	challengeID, question, answer := driver.GenerateIdQuestionAnswer()
	item, err := driver.DrawCaptcha(question)
	if err != nil {
		return "", "", err
	}
	answerDigest, err := kit.ShopDomainDigest(strings.ToLower(strings.TrimSpace(answer)), "shop-checkout-captcha-answer")
	if err != nil {
		return "", "", err
	}
	if err := cache.Set(ctx, "shop-checkout:challenge:"+challengeID, shopCheckoutChallenge{Scope: scope, AnswerDigest: answerDigest}, shopCheckoutChallengeTTL); err != nil {
		return "", "", errShopCheckoutProtectionDown
	}
	return challengeID, item.EncodeB64string(), nil
}

func verifyShopCheckoutChallenge(ctx context.Context, challengeID, answer string, scope shopCheckoutScope) (string, error) {
	cache, err := shopCheckoutCache()
	if err != nil {
		return "", err
	}
	challengeID = strings.TrimSpace(challengeID)
	answer = strings.TrimSpace(answer)
	if challengeID == "" || answer == "" {
		return "", errShopCheckoutChallengeRequired
	}
	var challenge shopCheckoutChallenge
	if err := cache.Get(ctx, "shop-checkout:challenge:"+challengeID, &challenge); err != nil {
		return "", errShopCheckoutChallengeRequired
	}
	consumed, err := cache.SetNX(ctx, "shop-checkout:challenge-consumed:"+challengeID, "1", shopCheckoutChallengeTTL)
	if err != nil {
		return "", errShopCheckoutProtectionDown
	}
	if !consumed || !challenge.Scope.matches(scope) {
		return "", errShopCheckoutChallengeRequired
	}
	answerDigest, err := kit.ShopDomainDigest(strings.ToLower(answer), "shop-checkout-captcha-answer")
	if err != nil {
		return "", errShopCheckoutProtectionDown
	}
	if len(answerDigest) != len(challenge.AnswerDigest) || subtle.ConstantTimeCompare([]byte(answerDigest), []byte(challenge.AnswerDigest)) != 1 {
		return "", errShopCheckoutChallengeRequired
	}
	pass := uuid.NewString()
	if err := cache.Set(ctx, "shop-checkout:pass:"+pass, scope, shopCheckoutPassTTL); err != nil {
		return "", errShopCheckoutProtectionDown
	}
	return pass, nil
}

func consumeShopCheckoutPass(ctx context.Context, pass string, scope shopCheckoutScope) error {
	cache, err := shopCheckoutCache()
	if err != nil {
		return err
	}
	pass = strings.TrimSpace(pass)
	if pass == "" {
		return errShopCheckoutChallengeRequired
	}
	var stored shopCheckoutScope
	if err := cache.Get(ctx, "shop-checkout:pass:"+pass, &stored); err != nil || !stored.matches(scope) {
		return errShopCheckoutChallengeRequired
	}
	consumed, err := cache.SetNX(ctx, "shop-checkout:pass-consumed:"+pass, "1", shopCheckoutPassTTL)
	if err != nil {
		return errShopCheckoutProtectionDown
	}
	if !consumed {
		return errShopCheckoutChallengeRequired
	}
	return nil
}

func normalizeShopCheckoutChallengeQuantity(input *shopCheckoutChallengeRequest) (int, gin.H) {
	if input.Quantity == 0 {
		input.Quantity = 1
	}
	if input.Quantity < 1 {
		return http.StatusBadRequest, gin.H{"error": shopErrorInvalidQuantity, "code": "invalid_quantity"}
	}
	return 0, nil
}

func writeShopCheckoutChallengeQuoteError(err error, hasPromotionCode bool) (int, gin.H) {
	if errors.Is(err, services.ErrShopPromotionDisabled) {
		return http.StatusForbidden, gin.H{"error": shopCheckoutPromotionDisabledMessage, "code": shopCodePromotionDisabled}
	}
	if !hasPromotionCode {
		return http.StatusConflict, gin.H{"error": "商品报价已变化", "code": "price_changed"}
	}
	code := "promotion_code_invalid"
	status := http.StatusBadRequest
	if errors.Is(err, services.ErrShopPromotionUnavailable) {
		code = "promotion_expired"
	} else if errors.Is(err, services.ErrShopPromotionTotalUsageLimit) || errors.Is(err, services.ErrShopPromotionUsageLimit) {
		code = "promotion_usage_limit"
		status = http.StatusConflict
	} else if errors.Is(err, services.ErrShopPromotionProductNotEligible) {
		code = "promotion_not_applicable"
	}
	return status, gin.H{"error": shopCheckoutPromotionRejectedMessage, "code": code}
}

func resolveShopCheckoutChallengeQuote(input shopCheckoutChallengeRequest, app *models.App, product *models.Product) (services.ShopGuestQuote, int, gin.H) {
	shopService := serviceProvider().Shop()
	quote, err := shopService.QuoteGuestCheckoutWithCode(product, input.PromotionCode, time.Now().UTC())
	if err != nil {
		status, body := writeShopCheckoutChallengeQuoteError(err, strings.TrimSpace(input.PromotionCode) != "")
		return services.ShopGuestQuote{}, status, body
	}
	if !quote.CheckoutAvailable {
		return services.ShopGuestQuote{}, http.StatusConflict, gin.H{"error": "商品报价已变化", "code": "price_changed"}
	}
	quote, err = services.QuoteGuestCheckoutForQuantity(quote, input.Quantity)
	if err != nil {
		return services.ShopGuestQuote{}, http.StatusConflict, gin.H{"error": "商品价格已变化", "code": "price_changed"}
	}
	if !app.PromotionEnabled && input.DisplayAmountMinor != quote.AmountMinor {
		return services.ShopGuestQuote{}, http.StatusForbidden, gin.H{"error": shopCheckoutPromotionDisabledMessage, "code": shopCodePromotionDisabled}
	}
	if quote.AmountMinor != input.DisplayAmountMinor || strings.TrimSpace(input.PromotionID) != quote.PromotionID {
		return services.ShopGuestQuote{}, http.StatusConflict, gin.H{"error": "商品价格已变化", "code": "price_changed"}
	}
	return quote, 0, nil
}

func resolveShopCheckoutChallengeScope(c *gin.Context, input shopCheckoutChallengeRequest) (shopCheckoutScope, int, gin.H) {
	if status, errBody := normalizeShopCheckoutChallengeQuantity(&input); errBody != nil {
		return shopCheckoutScope{}, status, errBody
	}
	normalizedEmail, err := kit.NormalizeShopBuyerEmail(input.BuyerEmail)
	if err != nil {
		return shopCheckoutScope{}, http.StatusBadRequest, gin.H{"error": "邮箱格式无效"}
	}
	app, status, errBody := getShopAccessibleAppByRef(input.ShopKey, input.AppID)
	if errBody != nil {
		return shopCheckoutScope{}, status, errBody
	}
	if !app.PromotionEnabled && shopPromotionInputProvided(input.PromotionID, input.PromotionCode) {
		return shopCheckoutScope{}, http.StatusForbidden, gin.H{"error": shopCheckoutPromotionDisabledMessage, "code": shopCodePromotionDisabled}
	}
	product, err := serviceProvider().Shop().GetActiveProduct(input.ProductID, app.AppID)
	if err != nil {
		return shopCheckoutScope{}, http.StatusNotFound, gin.H{"error": shopErrorProductUnavailable}
	}
	if input.Quantity > product.MaxQuantityPerOrder {
		return shopCheckoutScope{}, http.StatusBadRequest, gin.H{"error": shopErrorQuantityExceeded, "code": "quantity_exceeds_limit"}
	}
	quote, status, errBody := resolveShopCheckoutChallengeQuote(input, app, product)
	if errBody != nil {
		return shopCheckoutScope{}, status, errBody
	}
	scope, err := shopCheckoutScopeFor(c, app.AppID, product.ProductID, normalizedEmail, quote.AmountMinor, input.Quantity)
	if err != nil {
		return shopCheckoutScope{}, http.StatusServiceUnavailable, gin.H{"error": shopErrorCheckoutProtectionShort, "code": "checkout_protection_unavailable"}
	}
	return scope, 0, nil
}

func CreateShopCheckoutChallenge(c *gin.Context) {
	var request shopCheckoutChallengeRequest
	if err := c.ShouldBindJSON(&request); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "参数错误"})
		return
	}
	scope, status, errBody := resolveShopCheckoutChallengeScope(c, request)
	if errBody != nil {
		c.JSON(status, errBody)
		return
	}
	required, err := isShopCheckoutChallengeRequired(c.Request.Context(), scope)
	if err != nil {
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": shopErrorCheckoutProtectionShort, "code": "checkout_protection_unavailable"})
		return
	}
	if !required {
		c.JSON(http.StatusConflict, gin.H{"error": "当前无需验证，请直接提交订单", "code": "checkout_challenge_not_required"})
		return
	}
	challengeID, image, err := issueShopCheckoutChallenge(c.Request.Context(), scope)
	if err != nil {
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": shopErrorCheckoutProtectionShort, "code": "checkout_protection_unavailable"})
		return
	}
	c.Header(shopCacheControlHeader, shopCacheControlNoStore)
	c.JSON(http.StatusOK, gin.H{"challenge_id": challengeID, "image": image, "expires_in": int(shopCheckoutChallengeTTL.Seconds())})
}

func VerifyShopCheckoutChallenge(c *gin.Context) {
	var request shopCheckoutChallengeVerifyRequest
	if err := c.ShouldBindJSON(&request); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "参数错误"})
		return
	}
	scope, status, errBody := resolveShopCheckoutChallengeScope(c, shopCheckoutChallengeRequest{
		AppID: request.AppID, ShopKey: request.ShopKey, ProductID: request.ProductID,
		BuyerEmail: request.BuyerEmail, PromotionID: request.PromotionID, PromotionCode: request.PromotionCode,
		DisplayAmountMinor: request.DisplayAmountMinor, Quantity: request.Quantity,
	})
	if errBody != nil {
		c.JSON(status, errBody)
		return
	}
	pass, err := verifyShopCheckoutChallenge(c.Request.Context(), request.ChallengeID, request.Answer, scope)
	if err != nil {
		if errors.Is(err, errShopCheckoutProtectionDown) {
			c.JSON(http.StatusServiceUnavailable, gin.H{"error": shopErrorCheckoutProtectionShort, "code": "checkout_protection_unavailable"})
			return
		}
		c.JSON(http.StatusBadRequest, gin.H{"error": "验证码错误或已过期", "code": "checkout_challenge_invalid"})
		return
	}
	c.Header(shopCacheControlHeader, shopCacheControlNoStore)
	c.JSON(http.StatusOK, gin.H{"checkout_pass": pass, "expires_in": int(shopCheckoutPassTTL.Seconds())})
}
