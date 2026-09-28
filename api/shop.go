/******************************************************************************
 *  File: api/shop.go
 *  Description: HTTP API handlers for shop, providing ShopProductResponse and related types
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

package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"hexlm/config"
	"hexlm/database/models"
	"hexlm/internal/kit"
	"hexlm/internal/middleware"
	"hexlm/internal/services"
	"hexlm/payment"
	"hexlm/payment/alipay"
	"hexlm/payment/wxpay"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
	"gorm.io/gorm"
)

// ========== 公开 API（销售页面使用）==========

const (
	shopCacheControlHeader           = "Cache-Control"
	shopCacheControlNoStore          = "no-store"
	shopPragmaHeader                 = "Pragma"
	shopPragmaNoCache                = "no-cache"
	shopReferrerPolicyHeader         = "Referrer-Policy"
	shopReferrerNoReferrer           = "no-referrer"
	shopCodeCheckoutUnavailable      = "checkout_unavailable"
	shopCodePromotionDisabled        = "promotion_disabled"
	shopErrorCreateOrder             = "创建订单失败"
	shopErrorPageNotFound            = "页面不存在"
	shopErrorQuoteFailed             = "计算商品报价失败"
	shopErrorInvalidQuantity         = "购买数量无效"
	shopErrorProductUnavailable      = "商品不存在或已下架"
	shopErrorQuantityExceeded        = "购买数量超过商品单笔上限"
	shopErrorCheckoutProtection      = "下单保护暂时不可用，请稍后重试"
	shopErrorCheckoutProtectionShort = "下单保护暂时不可用"
	shopErrorPromotionUnavailable    = "优惠代码暂时不可用，请稍后重试"
	shopErrorPromotionRejected       = "优惠代码无效或暂不可用"
	shopOrderLookupWhere             = "order_id = ? AND app_id = ?" // #nosec G101 -- fixed SQL predicate, not a credential value.
	shopResponseTimeLayout           = "2006-01-02 15:04:05"
	shopResponseExpiresAt            = "expires_at"
	shopResponseFulfillment          = "fulfillment_status"
	shopResponseTotal                = "total"
)

// ShopProductResponse 销售页面商品响应
type ShopProductResponse struct {
	ProductID               string  `json:"id"`
	Name                    string  `json:"name"`
	Description             string  `json:"description"`
	Type                    string  `json:"type"`
	Price                   float64 `json:"price"`
	OriginalPrice           float64 `json:"original_price"`
	TimeValue               int     `json:"time_value"`
	PointsValue             int     `json:"points_value"`
	IsPermanent             bool    `json:"is_permanent"`
	IsUnlimitedPoints       bool    `json:"is_unlimited_points"`
	CardUsageType           string  `json:"card_usage_type"`
	UnbindQuota             int     `json:"unbind_quota"`
	Stock                   int     `json:"stock"`
	Sold                    int     `json:"sold"`
	SortOrder               int     `json:"sort_order"`
	MaxQuantityPerOrder     int     `json:"max_quantity_per_order"`
	HasDiscount             bool    `json:"has_discount"`
	DiscountRate            float64 `json:"discount_rate"` // 折扣比例 (0-1)
	PromotionID             string  `json:"promotion_id"`
	DisplayAmountMinor      int64   `json:"display_amount_minor"`
	Currency                string  `json:"currency"`
	QuoteExpiresAt          string  `json:"quote_expires_at"`
	CheckoutAvailable       bool    `json:"checkout_available"`
	CheckoutUnavailableCode string  `json:"checkout_unavailable_code,omitempty"`
}

// ShopChannelResponse 销售页面支付渠道响应
type ShopChannelResponse struct {
	ID           string `json:"id"`
	Name         string `json:"name"`
	Code         string `json:"code"`
	Icon         string `json:"icon"`
	FeeRate      string `json:"fee_rate"`
	MinAmount    string `json:"min_amount"`
	MaxAmount    string `json:"max_amount"`
	DailyLimit   string `json:"daily_limit"`
	HealthStatus string `json:"health_status"`
	LatencyMs    int    `json:"latency_ms"`
}

// ShopPromotionResponse 销售页面优惠活动响应
type ShopPromotionResponse struct {
	ChannelID     string     `json:"id"`
	Name          string     `json:"name"`
	Description   string     `json:"description"`
	Banner        string     `json:"banner"`
	Type          string     `json:"type"`
	DiscountType  string     `json:"discount_type"`
	DiscountValue float64    `json:"discount_value"`
	GiftTime      int        `json:"gift_time"`
	GiftPoints    int        `json:"gift_points"`
	MinPurchase   float64    `json:"min_purchase"`
	EndAt         *time.Time `json:"end_at"`
}

// CreateShopOrderRequest 创建销售订单请求
type CreateShopOrderRequest struct {
	AppID              string `json:"app_id"`
	ShopKey            string `json:"shop_key"`
	ProductID          string `json:"product_id" binding:"required"`
	PaymentChannelID   string `json:"payment_channel_id"`
	BuyerEmail         string `json:"buyer_email"`
	QueryPassword      string `json:"query_password"`
	PromotionID        string `json:"promotion_id"`   // 优惠活动ID（可选）
	PromotionCode      string `json:"promotion_code"` // 游客输入的优惠代码（可选）
	DisplayAmountMinor int64  `json:"display_amount_minor"`
	Quantity           int    `json:"quantity"`
	CheckoutPass       string `json:"checkout_pass"`
}

type shopQuoteRequest struct {
	AppID         string `json:"app_id"`
	ShopKey       string `json:"shop_key"`
	ProductID     string `json:"product_id" binding:"required"`
	PromotionCode string `json:"promotion_code"`
	Quantity      int    `json:"quantity"`
}

type shopChannelsRequest struct {
	AppID         string `json:"app_id"`
	ShopKey       string `json:"shop_key"`
	ProductID     string `json:"product_id" binding:"required"`
	Quantity      int    `json:"quantity"`
	PromotionCode string `json:"promotion_code"`
	QuoteToken    string `json:"quote_token"`
}

// CreateShopOrderResponse 创建销售订单响应
type CreateShopOrderResponse struct {
	OrderNo             string `json:"order_no"`
	ShopKey             string `json:"shop_key"`
	OrderToken          string `json:"order_token"`
	OrderTokenExpiresAt string `json:"order_token_expires_at"`
	Status              string `json:"status"`
	TotalAmount         string `json:"total_amount"`
	Currency            string `json:"currency"`
	TotalAmountMinor    int64  `json:"total_amount_minor"`
	PaymentInitStatus   string `json:"payment_init_status"`
	PayURL              string `json:"pay_url"`    // H5支付跳转URL
	QRCode              string `json:"qr_code"`    // Native支付二维码
	ExpiresAt           string `json:"expires_at"` // 过期时间
}

// The release gate is deliberately process-internal. It is enabled only after
// payment, fulfillment, notification, and refund paths are released together.
var guestCardCheckoutV1Enabled = true
var shopPaymentInitiator = initiatePayment
var generateShopCheckoutOrderNo = models.GenerateOrderNo
var shopCheckoutRateLimiter = kit.NewRateLimitManager(kit.RateLimitConfig{
	Enabled: true, Algorithm: "token_bucket", Capacity: 100, Rate: 100,
})
var shopRecoveryRateLimiter = kit.NewRateLimitManager(kit.RateLimitConfig{
	Enabled: true, Algorithm: "token_bucket", Capacity: 100, Rate: 100,
})

const maxShopCheckoutRequestBytes int64 = 16 << 10
const shopCheckoutOrderCreateAttempts = 5

var (
	errShopCheckoutRateLimited            = errors.New("shop checkout rate limit exceeded")
	errShopCheckoutRateLimiterUnavailable = errors.New("shop checkout rate limiter unavailable")
	errShopRecoveryRateLimited            = errors.New("shop recovery rate limit exceeded")
	errShopOrderReturnURLInvalid          = errors.New("shop order return url invalid")
	errShopOrderPaymentChannelInvalid     = errors.New("shop order payment channel invalid")
)

type shopCheckoutRatePolicy struct {
	Dimension     string
	RateInterval  time.Duration
	RateBurst     int
	DailyInterval time.Duration
	DailyBurst    int
}

var shopCheckoutRatePolicies = []shopCheckoutRatePolicy{
	// The short-window thresholds are aligned with the risk layer's hard
	// ceiling, leaving its lower challenge threshold room to be solved once.
	{Dimension: "ip", RateInterval: 6 * time.Second, RateBurst: 8, DailyInterval: 24 * time.Hour / 30, DailyBurst: 30},
	{Dimension: "app", RateInterval: 500 * time.Millisecond, RateBurst: 80, DailyInterval: 24 * time.Hour / 2000, DailyBurst: 2000},
	{Dimension: "product", RateInterval: time.Second, RateBurst: 40, DailyInterval: 24 * time.Hour / 500, DailyBurst: 500},
	{Dimension: "email", RateInterval: 20 * time.Second, RateBurst: 8, DailyInterval: 24 * time.Hour / 10, DailyBurst: 10},
}

func enforceShopCheckoutRateLimits(ctx context.Context, sourceIP, appID, productID, emailDigest string) error {
	return enforceShopCheckoutRateLimitsWithPolicies(ctx, sourceIP, appID, productID, emailDigest, shopCheckoutRatePolicies)
}

func enforceShopCheckoutRateLimitsWithPolicies(ctx context.Context, sourceIP, appID, productID, emailDigest string, policies []shopCheckoutRatePolicy) error {
	if shopCheckoutRateLimiter == nil {
		return errShopCheckoutRateLimiterUnavailable
	}
	dimensionValues := map[string]string{
		"ip": sourceIP, "app": appID, "product": productID, "email": emailDigest,
	}
	for _, policy := range policies {
		value := strings.TrimSpace(dimensionValues[policy.Dimension])
		if value == "" || policy.RateInterval <= 0 || policy.RateBurst <= 0 || policy.DailyInterval <= 0 || policy.DailyBurst <= 0 {
			return errShopCheckoutRateLimiterUnavailable
		}
		for _, window := range []struct {
			name     string
			interval time.Duration
			burst    int
		}{
			{name: "rate", interval: policy.RateInterval, burst: policy.RateBurst},
			{name: "day", interval: policy.DailyInterval, burst: policy.DailyBurst},
		} {
			key := fmt.Sprintf("shop-checkout:%s:%s:%s", policy.Dimension, window.name, value)
			allowed, err := shopCheckoutRateLimiter.AllowWithLimit(ctx, key, window.interval, window.burst)
			if err != nil {
				return errShopCheckoutRateLimiterUnavailable
			}
			if !allowed {
				return errShopCheckoutRateLimited
			}
		}
	}
	return nil
}

func enforceShopRecoveryRateLimit(ctx context.Context, sourceIP, orderID, generationID string, reset bool) error {
	if shopRecoveryRateLimiter == nil {
		return errShopRecoveryRateLimited
	}
	parts := []string{sourceIP, orderID}
	if reset {
		parts = append(parts, generationID)
	}
	for index, value := range parts {
		digest, err := kit.ShopDomainDigest(strings.TrimSpace(value), fmt.Sprintf("shop-recovery-rate-%d", index))
		if err != nil {
			return errShopRecoveryRateLimited
		}
		burst := 10
		if index > 0 {
			burst = 5
		}
		for _, window := range []struct {
			name     string
			interval time.Duration
			burst    int
		}{
			{name: "minute", interval: time.Minute, burst: burst},
			{name: "day", interval: 24 * time.Hour, burst: burst * 5},
		} {
			allowed, err := shopRecoveryRateLimiter.AllowWithLimit(ctx, fmt.Sprintf("shop-recovery:%t:%d:%s:%s", reset, index, window.name, digest), window.interval, window.burst)
			if err != nil || !allowed {
				return errShopRecoveryRateLimited
			}
		}
	}
	return nil
}

func bindCreateShopOrderRequest(c *gin.Context) (CreateShopOrderRequest, error) {
	var request CreateShopOrderRequest
	body, err := io.ReadAll(http.MaxBytesReader(c.Writer, c.Request.Body, maxShopCheckoutRequestBytes))
	if err != nil {
		return request, err
	}
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(body, &raw); err != nil || raw == nil {
		if err == nil {
			err = errors.New("shop checkout payload must be an object")
		}
		return request, err
	}
	for field := range raw {
		switch strings.ToLower(strings.TrimSpace(field)) {
		case "payment_code", "username", "return_url", "client_ip", "source", "shop_contract_version":
			return request, fmt.Errorf("unsupported checkout field: %s", field)
		}
	}
	if err := json.Unmarshal(body, &request); err != nil {
		return request, err
	}
	if strings.TrimSpace(request.ProductID) == "" {
		return request, errors.New("product_id is required")
	}
	if request.Quantity == 0 {
		request.Quantity = 1
	}
	if request.Quantity < 1 {
		return request, errors.New("quantity must be a positive integer")
	}
	return request, nil
}

// ShopPrecheckResponse 销售页面预检响应
type ShopPrecheckResponse struct {
	Exists            bool `json:"exists"`
	Active            bool `json:"active"`
	MarketEnabled     bool `json:"market_enabled"`
	PromotionEnabled  bool `json:"promotion_enabled"`
	CheckoutAvailable bool `json:"checkout_available"`
}

func getShopAccessibleAppByRef(shopKey, appID string) (*models.App, int, gin.H) {
	if shopKey == "" && appID == "" {
		return nil, http.StatusBadRequest, gin.H{"error": "缺少商城参数"}
	}

	shopService := serviceProvider().Shop()
	var app *models.App
	var err error
	if shopKey != "" {
		app, err = shopService.GetAppByShopKey(shopKey)
	} else {
		app, err = shopService.GetApp(appID)
	}
	if err != nil {
		return nil, http.StatusNotFound, gin.H{"error": shopErrorPageNotFound}
	}

	if app.Status != "active" {
		return nil, http.StatusNotFound, gin.H{"error": shopErrorPageNotFound}
	}

	if !app.MarketEnabled {
		return nil, http.StatusNotFound, gin.H{"error": shopErrorPageNotFound}
	}

	return app, 0, nil
}

func writeShopPromotionDisabled(c *gin.Context) {
	c.JSON(http.StatusForbidden, gin.H{"error": "优惠活动当前未启用", "code": shopCodePromotionDisabled})
}

func shopPromotionInputProvided(values ...string) bool {
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			return true
		}
	}
	return false
}

func rejectDisabledShopPromotion(c *gin.Context, app *models.App, values ...string) bool {
	if app == nil || app.PromotionEnabled || !shopPromotionInputProvided(values...) {
		return false
	}
	writeShopPromotionDisabled(c)
	return true
}

func GetShopPrecheck(c *gin.Context) {
	writeShopSensitiveResponseHeaders(c)
	app, status, errBody := getShopAccessibleAppByRef(c.Query("shop_key"), c.Query("app_id"))
	if errBody != nil {
		c.JSON(status, errBody)
		return
	}
	c.JSON(http.StatusOK, ShopPrecheckResponse{
		Exists:            true,
		Active:            app.Status == "active",
		MarketEnabled:     app.MarketEnabled,
		PromotionEnabled:  app.PromotionEnabled,
		CheckoutAvailable: guestCardCheckoutV1Enabled,
	})
}

// GetShopProducts 获取销售页面商品列表
func GetShopProducts(c *gin.Context) {
	writeShopSensitiveResponseHeaders(c)
	app, status, errBody := getShopAccessibleAppByRef(c.Query("shop_key"), c.Query("app_id"))
	if errBody != nil {
		c.JSON(status, errBody)
		return
	}

	// 获取商品列表（只返回上架商品）
	shopService := serviceProvider().Shop()
	products, err := shopService.ListActiveProducts(app.AppID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "获取商品失败"})
		return
	}

	var response []ShopProductResponse
	for _, p := range products {
		quote, err := shopService.QuoteGuestCheckout(&p, time.Now().UTC())
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": shopErrorQuoteFailed})
			return
		}
		if !guestCardCheckoutV1Enabled {
			quote.CheckoutAvailable = false
			quote.UnavailableCode = shopCodeCheckoutUnavailable
		}
		response = append(response, buildShopProductResponse(p, quote))
	}

	c.JSON(http.StatusOK, gin.H{
		"products":           response,
		"app_name":           app.Name,
		"app_icon":           app.Icon,
		shopResponseTotal:    len(response),
		"promotion_enabled":  app.PromotionEnabled,
		"checkout_available": guestCardCheckoutV1Enabled,
	})
}

func buildShopProductResponse(product models.Product, quote services.ShopGuestQuote) ShopProductResponse {
	item := ShopProductResponse{
		ProductID:               product.ProductID,
		Name:                    product.Name,
		Description:             product.Description,
		Type:                    product.Type,
		Price:                   product.Price,
		OriginalPrice:           product.OriginalPrice,
		TimeValue:               product.TimeValue,
		PointsValue:             product.PointsValue,
		IsPermanent:             product.IsPermanent,
		IsUnlimitedPoints:       product.IsUnlimitedPoints,
		CardUsageType:           product.CardUsageType,
		UnbindQuota:             product.UnbindQuota,
		Stock:                   product.Stock,
		Sold:                    product.Sold,
		SortOrder:               product.SortOrder,
		MaxQuantityPerOrder:     product.MaxQuantityPerOrder,
		PromotionID:             quote.PromotionID,
		DisplayAmountMinor:      quote.AmountMinor,
		Currency:                quote.Currency,
		QuoteExpiresAt:          quote.ExpiresAt.UTC().Format(time.RFC3339),
		CheckoutAvailable:       quote.CheckoutAvailable,
		CheckoutUnavailableCode: quote.UnavailableCode,
	}
	item.Price = quote.Amount
	if quote.PromotionID == "" || quote.Amount >= product.Price {
		return item
	}
	item.HasDiscount = true
	if product.Price > 0 {
		item.DiscountRate = (product.Price - quote.Amount) / product.Price
	}
	return item
}

// GetShopChannels returns the channels available to the server-calculated
// product amount. A discounted amount is accepted only through quote_token.
func GetShopChannels(c *gin.Context) {
	writeShopSensitiveResponseHeaders(c)
	var request shopChannelsRequest
	if err := c.ShouldBindJSON(&request); err != nil || strings.TrimSpace(request.ProductID) == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "参数错误", "code": "invalid_channels_request"})
		return
	}
	if request.Quantity == 0 {
		request.Quantity = 1
	}
	if request.Quantity < 1 {
		c.JSON(http.StatusBadRequest, gin.H{"error": shopErrorInvalidQuantity, "code": "invalid_quantity"})
		return
	}
	app, status, errBody := getShopAccessibleAppByRef(request.ShopKey, request.AppID)
	if errBody != nil {
		c.JSON(status, errBody)
		return
	}
	if rejectDisabledShopPromotion(c, app, request.PromotionCode, request.QuoteToken) {
		return
	}

	// The product ID is resolved server-side so a client cannot make an
	// otherwise inapplicable channel appear by submitting a lower amount.
	shopService := serviceProvider().Shop()
	product, err := shopService.GetActiveProduct(strings.TrimSpace(request.ProductID), app.AppID)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": shopErrorProductUnavailable})
		return
	}
	if request.Quantity > product.MaxQuantityPerOrder {
		c.JSON(http.StatusBadRequest, gin.H{"error": shopErrorQuantityExceeded, "code": "quantity_exceeds_limit"})
		return
	}

	quote, status, errBody := resolveShopChannelsQuote(c, request, app, product, shopService)
	if errBody != nil {
		c.JSON(status, errBody)
		return
	}
	channels := []models.PaymentChannel{}
	if quote.CheckoutAvailable {
		channels, err = shopService.ListApplicablePublicShopPaymentChannels(app.UserID, quote.AmountMinor)
	}
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "获取支付渠道失败"})
		return
	}

	// 过滤健康的渠道
	var response []ShopChannelResponse
	for _, ch := range channels {
		response = append(response, ShopChannelResponse{
			ID:           ch.ID,
			Name:         ch.Name,
			Code:         ch.Code,
			Icon:         ch.Icon,
			FeeRate:      fmt.Sprintf("%.2f%%", ch.FeeRate),
			MinAmount:    formatAmount(ch.MinAmount),
			MaxAmount:    formatAmount(ch.MaxAmount),
			DailyLimit:   formatAmount(paymentChannelDailyLimit(ch.Config)),
			HealthStatus: ch.HealthStatus,
			LatencyMs:    ch.LatencyMs,
		})
	}

	c.JSON(http.StatusOK, gin.H{
		"channels":        response,
		shopResponseTotal: len(response),
	})
}

func resolveShopChannelsQuote(c *gin.Context, request shopChannelsRequest, app *models.App, product *models.Product, shopService *services.ShopService) (services.ShopGuestQuote, int, gin.H) {
	token := strings.TrimSpace(request.QuoteToken)
	if token != "" {
		credential, err := readShopPromotionQuoteCredential(c.Request.Context(), token, app.AppID, product.ProductID, request.Quantity, time.Now().UTC())
		if errors.Is(err, errShopPromotionQuoteReconfirmation) {
			return services.ShopGuestQuote{}, http.StatusConflict, gin.H{"error": "优惠报价已失效，请重新确认", "code": "quote_reconfirmation_required"}
		}
		if err != nil {
			return services.ShopGuestQuote{}, http.StatusServiceUnavailable, gin.H{"error": "优惠报价暂时不可用，请稍后重试", "code": "promotion_quote_unavailable"}
		}
		return services.ShopGuestQuote{PromotionID: credential.PromotionID, AmountMinor: credential.DisplayAmountMinor, Amount: float64(credential.DisplayAmountMinor) / 100, Currency: credential.Currency, ExpiresAt: credential.ExpiresAt, CheckoutAvailable: true}, 0, nil
	}
	quote, err := shopService.QuoteGuestCheckout(product, time.Now().UTC())
	if err != nil {
		return services.ShopGuestQuote{}, http.StatusInternalServerError, gin.H{"error": shopErrorQuoteFailed}
	}
	quote, err = services.QuoteGuestCheckoutForQuantity(quote, request.Quantity)
	if err != nil {
		return services.ShopGuestQuote{}, http.StatusBadRequest, gin.H{"error": shopErrorInvalidQuantity, "code": "invalid_quantity"}
	}
	return quote, 0, nil
}

// GetShopQuote validates an explicitly entered coupon code and returns a
// short-lived server quote. Sensitive checkout fields are intentionally not
// accepted or returned.
func GetShopQuote(c *gin.Context) {
	writeShopSensitiveResponseHeaders(c)
	var request shopQuoteRequest
	if err := c.ShouldBindJSON(&request); err != nil || strings.TrimSpace(request.ProductID) == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "参数错误", "code": "invalid_quote_request"})
		return
	}
	if request.Quantity == 0 {
		request.Quantity = 1
	}
	if request.Quantity < 1 {
		c.JSON(http.StatusBadRequest, gin.H{"error": shopErrorInvalidQuantity, "code": "invalid_quantity"})
		return
	}
	app, status, errBody := getShopAccessibleAppByRef(request.ShopKey, request.AppID)
	if errBody != nil {
		c.JSON(status, errBody)
		return
	}
	if rejectDisabledShopPromotion(c, app, request.PromotionCode) {
		return
	}
	product, quote, quoteToken, expiresAt, ok := prepareShopPromotionQuote(c, request, app)
	if !ok {
		return
	}
	writeShopPromotionQuote(c, product, quote, quoteToken, expiresAt, request.Quantity)
}

func prepareShopPromotionQuote(c *gin.Context, request shopQuoteRequest, app *models.App) (*models.Product, services.ShopGuestQuote, string, time.Time, bool) {
	code := strings.TrimSpace(request.PromotionCode)
	if code == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "请输入优惠代码", "code": "promotion_code_required"})
		return nil, services.ShopGuestQuote{}, "", time.Time{}, false
	}
	shopService := serviceProvider().Shop()
	product, err := shopService.GetActiveProduct(request.ProductID, app.AppID)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": shopErrorProductUnavailable})
		return nil, services.ShopGuestQuote{}, "", time.Time{}, false
	}
	if request.Quantity > product.MaxQuantityPerOrder {
		c.JSON(http.StatusBadRequest, gin.H{"error": shopErrorQuantityExceeded, "code": "quantity_exceeds_limit"})
		return nil, services.ShopGuestQuote{}, "", time.Time{}, false
	}
	if err := enforceShopPromotionQuoteRateLimits(c.Request.Context(), c.ClientIP(), app.AppID, product.ProductID); err != nil {
		if errors.Is(err, errShopPromotionQuoteRateLimited) {
			c.JSON(http.StatusTooManyRequests, gin.H{"error": shopErrorPromotionUnavailable, "code": "promotion_quote_rate_limited"})
			return nil, services.ShopGuestQuote{}, "", time.Time{}, false
		}
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": shopErrorPromotionUnavailable, "code": "promotion_quote_unavailable"})
		return nil, services.ShopGuestQuote{}, "", time.Time{}, false
	}
	quote, err := shopService.QuoteGuestCheckoutWithCode(product, code, time.Now().UTC())
	if err != nil {
		if errors.Is(err, services.ErrShopPromotionDisabled) {
			writeShopPromotionDisabled(c)
		} else {
			c.JSON(http.StatusBadRequest, gin.H{"error": shopErrorPromotionRejected, "code": "promotion_quote_rejected"})
		}
		return nil, services.ShopGuestQuote{}, "", time.Time{}, false
	}
	quote, err = services.QuoteGuestCheckoutForQuantity(quote, request.Quantity)
	if err != nil || !quote.CheckoutAvailable {
		c.JSON(http.StatusBadRequest, gin.H{"error": shopErrorPromotionRejected, "code": "promotion_quote_rejected"})
		return nil, services.ShopGuestQuote{}, "", time.Time{}, false
	}
	quoteToken, expiresAt, err := issueShopPromotionQuoteCredential(c.Request.Context(), app.AppID, product.ProductID, request.Quantity, quote, time.Now().UTC())
	if err != nil {
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": shopErrorPromotionUnavailable, "code": "promotion_quote_unavailable"})
		return nil, services.ShopGuestQuote{}, "", time.Time{}, false
	}
	return product, quote, quoteToken, expiresAt, true
}

func writeShopPromotionQuote(c *gin.Context, product *models.Product, quote services.ShopGuestQuote, quoteToken string, expiresAt time.Time, quantity int) {
	unitPrice := quote.Amount / float64(quantity)
	discountRate := 0.0
	if product.Price > 0 {
		discountRate = (product.Price - unitPrice) / product.Price
	}
	c.JSON(http.StatusOK, gin.H{"promotion_id": quote.PromotionID, "quote_token": quoteToken, "display_amount_minor": quote.AmountMinor, "currency": quote.Currency, "quote_expires_at": expiresAt.UTC().Format(time.RFC3339), "price": unitPrice, "original_price": product.Price, "has_discount": unitPrice < product.Price, "discount_rate": discountRate})
}

// GetShopPromotions 获取销售页面优惠活动
func GetShopPromotions(c *gin.Context) {
	writeShopSensitiveResponseHeaders(c)
	app, status, errBody := getShopAccessibleAppByRef(c.Query("shop_key"), c.Query("app_id"))
	if errBody != nil {
		c.JSON(status, errBody)
		return
	}
	if !app.PromotionEnabled {
		c.JSON(http.StatusOK, gin.H{"promotions": []ShopPromotionResponse{}, shopResponseTotal: 0})
		return
	}

	now := time.Now()
	shopService := serviceProvider().Shop()
	promotions, err := shopService.ListActivePromotions(app.AppID, now)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "获取优惠活动失败"})
		return
	}

	var response []ShopPromotionResponse
	for _, p := range promotions {
		response = append(response, ShopPromotionResponse{
			ChannelID:     p.ChannelID,
			Name:          p.Name,
			Description:   p.Description,
			Banner:        p.Banner,
			Type:          p.Type,
			DiscountType:  p.DiscountType,
			DiscountValue: p.DiscountValue,
			GiftTime:      p.GiftTime,
			GiftPoints:    p.GiftPoints,
			MinPurchase:   p.MinPurchase,
			EndAt:         p.EndAt,
		})
	}

	c.JSON(http.StatusOK, gin.H{
		"promotions":      response,
		shopResponseTotal: len(response),
	})
}

type shopOrderPreparation struct {
	req             CreateShopOrderRequest
	app             *models.App
	product         *models.Product
	quote           services.ShopGuestQuote
	channel         *models.PaymentChannel
	normalizedEmail string
	emailDigest     string
	notifyURLBase   string
	shopKey         string
	accessInput     services.ShopOrderAccessInput
	finalAmount     float64
}

func validateCreateShopOrderInput(c *gin.Context, req CreateShopOrderRequest) (string, string, bool) {
	normalizedEmail, err := kit.NormalizeShopBuyerEmail(req.BuyerEmail)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "邮箱格式无效"})
		return "", "", false
	}
	if err := services.ValidateShopQueryPassword(req.QueryPassword); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "查询密码长度应为8-64个字符"})
		return "", "", false
	}
	paymentChannelID := strings.TrimSpace(req.PaymentChannelID)
	if paymentChannelID == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "请选择收款渠道"})
		return "", "", false
	}
	return normalizedEmail, paymentChannelID, true
}

func prepareShopOrderProduct(c *gin.Context, req CreateShopOrderRequest, app *models.App, shopService *services.ShopService) (*models.Product, services.ShopGuestQuote, bool) {
	product, err := shopService.GetActiveProduct(req.ProductID, app.AppID)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": shopErrorProductUnavailable})
		return nil, services.ShopGuestQuote{}, false
	}
	if err := services.ValidateProductCardContract(services.ProductCardContractFromProduct(product)); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "商品的制卡配置无效"})
		return nil, services.ShopGuestQuote{}, false
	}
	if product.Stock > 0 && product.Sold >= product.Stock {
		c.JSON(http.StatusBadRequest, gin.H{"error": "商品已售罄"})
		return nil, services.ShopGuestQuote{}, false
	}
	quote, err := shopService.QuoteGuestCheckoutWithCode(product, req.PromotionCode, time.Now().UTC())
	if err != nil {
		if strings.TrimSpace(req.PromotionCode) != "" {
			writeShopPromotionCodeError(c, err)
			return nil, services.ShopGuestQuote{}, false
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": shopErrorQuoteFailed})
		return nil, services.ShopGuestQuote{}, false
	}
	if req.Quantity > product.MaxQuantityPerOrder {
		c.JSON(http.StatusBadRequest, gin.H{"error": shopErrorQuantityExceeded, "code": "quantity_exceeds_limit"})
		return nil, services.ShopGuestQuote{}, false
	}
	quote, err = services.QuoteGuestCheckoutForQuantity(quote, req.Quantity)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": shopErrorInvalidQuantity, "code": "invalid_quantity"})
		return nil, services.ShopGuestQuote{}, false
	}
	if !app.PromotionEnabled && req.DisplayAmountMinor != quote.AmountMinor {
		writeShopPromotionDisabled(c)
		return nil, services.ShopGuestQuote{}, false
	}
	if !quote.CheckoutAvailable {
		writeShopQuoteUnavailable(c, quote)
		return nil, services.ShopGuestQuote{}, false
	}
	if strings.TrimSpace(req.PromotionID) != quote.PromotionID || req.DisplayAmountMinor != quote.AmountMinor {
		writeShopQuoteChanged(c, quote)
		return nil, services.ShopGuestQuote{}, false
	}
	return product, quote, true
}

func prepareShopOrderRisk(c *gin.Context, state *shopOrderPreparation) bool {
	var err error
	state.emailDigest, err = kit.ShopDomainDigest(state.normalizedEmail, "buyer-email")
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": shopErrorCreateOrder})
		return false
	}
	scope, err := shopCheckoutScopeFor(c, state.app.AppID, state.product.ProductID, state.normalizedEmail, state.quote.AmountMinor, state.req.Quantity)
	if err != nil {
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": shopErrorCheckoutProtection, "code": "checkout_protection_unavailable"})
		return false
	}
	decision, err := evaluateShopCheckoutRisk(c.Request.Context(), scope)
	if err != nil {
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": shopErrorCheckoutProtection, "code": "checkout_protection_unavailable"})
		return false
	}
	if decision == shopCheckoutRiskRateLimited {
		c.Header("Retry-After", "60")
		c.JSON(http.StatusTooManyRequests, gin.H{"error": "下单请求过于频繁，请稍后重试", "code": "checkout_rate_limited"})
		return false
	}
	if decision == shopCheckoutRiskChallengeRequired {
		if err := markShopCheckoutChallengeRequired(c.Request.Context(), scope); err != nil {
			c.JSON(http.StatusServiceUnavailable, gin.H{"error": shopErrorCheckoutProtection, "code": "checkout_protection_unavailable"})
			return false
		}
		if err := consumeShopCheckoutPass(c.Request.Context(), state.req.CheckoutPass, scope); err != nil {
			if errors.Is(err, errShopCheckoutProtectionDown) {
				c.JSON(http.StatusServiceUnavailable, gin.H{"error": shopErrorCheckoutProtection, "code": "checkout_protection_unavailable"})
				return false
			}
			c.JSON(http.StatusForbidden, gin.H{"error": "请先完成图形验证", "code": "checkout_challenge_required"})
			return false
		}
	}
	if err := enforceShopCheckoutRateLimits(c.Request.Context(), c.ClientIP(), state.app.AppID, state.product.ProductID, state.emailDigest); err != nil {
		if errors.Is(err, errShopCheckoutRateLimited) {
			c.JSON(http.StatusTooManyRequests, gin.H{"error": "下单请求过于频繁，请稍后重试", "code": "checkout_rate_limited"})
			return false
		}
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": shopErrorCheckoutProtection, "code": "checkout_protection_unavailable"})
		return false
	}
	return true
}

func prepareShopOrderRouting(c *gin.Context, state *shopOrderPreparation) bool {
	var err error
	state.notifyURLBase, err = shopPaymentNotifyURLBase(c)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "支付回调地址未配置"})
		return false
	}
	state.shopKey, err = shopReturnKey(state.app, state.req.ShopKey)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "商城入口未配置"})
		return false
	}
	if _, err := shopPaymentReturnURL(c, state.shopKey, "pending"); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "支付回跳地址未配置"})
		return false
	}
	return true
}

func prepareShopOrder(c *gin.Context, req CreateShopOrderRequest) (*shopOrderPreparation, bool) {
	normalizedEmail, paymentChannelID, ok := validateCreateShopOrderInput(c, req)
	if !ok {
		return nil, false
	}
	app, status, errBody := getShopAccessibleAppByRef(req.ShopKey, req.AppID)
	if errBody != nil {
		c.JSON(status, errBody)
		return nil, false
	}
	if rejectDisabledShopPromotion(c, app, req.PromotionID, req.PromotionCode) {
		return nil, false
	}
	shopService := serviceProvider().Shop()
	product, quote, ok := prepareShopOrderProduct(c, req, app, shopService)
	if !ok {
		return nil, false
	}
	channel, err := shopService.GetPublicShopPaymentChannel(paymentChannelID, app.UserID)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "支付渠道不可用"})
		return nil, false
	}
	state := &shopOrderPreparation{
		req: req, app: app, product: product, quote: quote, channel: channel,
		normalizedEmail: normalizedEmail, finalAmount: quote.Amount,
		accessInput: services.ShopOrderAccessInput{AppID: app.AppID, BuyerEmail: normalizedEmail, QueryPassword: req.QueryPassword},
	}
	if !prepareShopOrderRisk(c, state) || !prepareShopOrderRouting(c, state) {
		return nil, false
	}
	return state, true
}

func reservePreparedShopOrder(c *gin.Context, state *shopOrderPreparation) (models.Order, *models.PaymentChannel, string, error) {
	channelID := state.channel.ID
	var order models.Order
	var returnURL string
	var executionChannel *models.PaymentChannel
	var err error
	for attempt := 0; attempt < shopCheckoutOrderCreateAttempts; attempt++ {
		order = models.Order{
			OrderNo:           generateShopCheckoutOrderNo(),
			AppID:             state.app.AppID,
			UserID:            "",
			Username:          "",
			ProductID:         state.product.ProductID,
			ProductName:       state.product.Name,
			ProductType:       state.product.Type,
			TimeValue:         state.product.TimeValue,
			PointsValue:       state.product.PointsValue,
			IsPermanent:       state.product.IsPermanent,
			IsUnlimitedPoints: state.product.IsUnlimitedPoints,
			CardUsageType:     state.product.CardUsageType,
			UnbindQuota:       state.product.UnbindQuota,
			Quantity:          float64(state.req.Quantity),
			UnitPrice:         state.quote.Amount / float64(state.req.Quantity),
			TotalAmount:       state.finalAmount,
			TotalAmountMinor:  state.quote.AmountMinor,
			Currency:          state.quote.Currency,
			PaymentMethod:     state.channel.Code,
			PaymentChannelID:  &channelID,
			Status:            models.OrderStatusPending,
			Source:            "shop",
			IP:                c.ClientIP(),
		}
		returnURL, err = shopPaymentReturnURL(c, state.shopKey, order.OrderNo)
		if err != nil {
			return order, nil, "", fmt.Errorf("%w: %v", errShopOrderReturnURLInvalid, err)
		}
		executionChannel, err = shopPaymentExecutionChannel(state.channel, state.notifyURLBase, returnURL)
		if err != nil {
			return order, nil, "", fmt.Errorf("%w: %v", errShopOrderPaymentChannelInvalid, err)
		}
		if err = services.PrepareShopPaymentOrder(&order, executionChannel, time.Now().UTC()); err != nil {
			return order, nil, "", err
		}
		shopService := serviceProvider().Shop()
		err = shopService.CreateGuestOrderAndReserveProduct(c.Request.Context(), &order, state.product, state.quote, state.accessInput, time.Now().UTC(), state.channel)
		if !errors.Is(err, services.ErrShopOrderNoConflict) {
			break
		}
	}
	return order, executionChannel, returnURL, err
}

func writeShopOrderReservationError(c *gin.Context, state *shopOrderPreparation, orderErr error) bool {
	shopService := serviceProvider().Shop()
	if errors.Is(orderErr, services.ErrShopQuoteChanged) {
		latestProduct, latestErr := shopService.GetActiveProduct(state.req.ProductID, state.app.AppID)
		if latestErr == nil {
			latestQuote, quoteErr := shopService.QuoteGuestCheckout(latestProduct, time.Now().UTC())
			if quoteErr == nil {
				writeShopQuoteChanged(c, latestQuote)
				return true
			}
		}
		c.JSON(http.StatusConflict, gin.H{"error": "商品价格已变化", "code": "price_changed"})
		return true
	}
	if errors.Is(orderErr, services.ErrShopProductSoldOut) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "商品已售罄"})
		return true
	}
	if errors.Is(orderErr, services.ErrShopAppUnavailable) {
		c.JSON(http.StatusConflict, gin.H{"error": "商城状态已变化，请刷新后重试", "code": shopCodeCheckoutUnavailable})
		return true
	}
	if errors.Is(orderErr, services.ErrShopProductQuantityInvalid) {
		c.JSON(http.StatusBadRequest, gin.H{"error": shopErrorQuantityExceeded, "code": "quantity_exceeds_limit"})
		return true
	}
	if isProductCardContractError(orderErr) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "商品或优惠活动的制卡配置无效"})
		return true
	}
	if writeShopPromotionCheckoutError(c, orderErr) || writeShopPaymentLimitError(c, orderErr) {
		return true
	}
	c.JSON(http.StatusInternalServerError, gin.H{"error": shopErrorCreateOrder})
	return true
}

// CreateShopOrder 创建销售订单
func CreateShopOrder(c *gin.Context) {
	req, err := bindCreateShopOrderRequest(c)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "参数错误"})
		return
	}
	if !guestCardCheckoutV1Enabled {
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "商城购买功能暂未开放", "code": shopCodeCheckoutUnavailable})
		return
	}
	state, ok := prepareShopOrder(c, req)
	if !ok {
		return
	}

	// 创建订单。订单号参与可信回跳地址和不可变渠道快照；发生唯一
	// 冲突时必须整笔重建，不能让 service 只替换数据库中的订单号。
	order, executionChannel, returnURL, err := reservePreparedShopOrder(c, state)
	if err != nil {
		if errors.Is(err, errShopOrderReturnURLInvalid) {
			c.JSON(http.StatusBadRequest, gin.H{"error": "支付回跳地址未配置"})
			return
		}
		if errors.Is(err, errShopOrderPaymentChannelInvalid) {
			c.JSON(http.StatusBadRequest, gin.H{"error": "支付渠道配置无效"})
			return
		}
		if errors.Is(err, services.ErrShopOrderNoConflict) {
			c.JSON(http.StatusInternalServerError, gin.H{"error": shopErrorCreateOrder})
			return
		}
		if writeShopOrderReservationError(c, state, err) {
			return
		}
	}
	finalizeShopOrderPayment(c, state, &order, executionChannel, returnURL)
}

func logShopPaymentInitiationFailure(c *gin.Context, state *shopOrderPreparation, order *models.Order, paymentErr error) {
	fields := append(kit.LogRequestFields(c, order.OrderNo),
		zap.String(kit.LogFieldAppID, state.app.AppID),
		zap.String(kit.LogFieldProductID, state.product.ProductID),
		zap.String(kit.LogFieldOrderNo, order.OrderNo),
		zap.String(kit.LogFieldPaymentChannelID, state.channel.ID),
		kit.LogErrorCode(kit.CodePaymentFailed),
		zap.Error(paymentErr),
	)
	if kit.Logger != nil {
		kit.Logger.Error("shop order payment initiation failed", fields...)
	}
}

func markShopPaymentInitializationUnknown(order *models.Order, cause error, message string) {
	if stateErr := services.MarkShopPaymentInitializationUnknown(serviceProvider().DB(), order.OrderID, cause, time.Now().UTC()); stateErr != nil && kit.Logger != nil {
		kit.Logger.Warn(message, zap.String(kit.LogFieldOrderNo, order.OrderNo), zap.Error(stateErr))
	}
}

func restoreShopOrderAfterDefinitivePaymentFailure(state *shopOrderPreparation, order *models.Order) {
	shopService := serviceProvider().Shop()
	releaseErr := shopService.CancelPendingOrderAndReleaseReservationsWithReason(order, "payment_init_failed")
	if releaseErr != nil {
		if kit.Logger != nil {
			kit.Logger.Warn("shop order reservation release failed", zap.String(kit.LogFieldAppID, state.app.AppID), zap.String(kit.LogFieldProductID, state.product.ProductID), zap.String(kit.LogFieldOrderNo, order.OrderNo), zap.Error(releaseErr))
		}
		markShopPaymentInitializationUnknown(order, releaseErr, "shop order cancellation uncertainty persistence failed")
	}
	persisted, readErr := shopService.GetOrderByNo(order.OrderNo)
	if readErr == nil {
		*order = *persisted
		return
	}
	order.Status = models.OrderStatusPending
	order.PaymentInitStatus = "unknown"
	if kit.Logger != nil {
		kit.Logger.Warn("shop cancellation result reload failed", zap.String(kit.LogFieldOrderNo, order.OrderNo), zap.Error(readErr))
	}
}

func handleShopPaymentInitiationFailure(c *gin.Context, state *shopOrderPreparation, order *models.Order, input shopOrderResponseInput, paymentErr error) {
	logShopPaymentInitiationFailure(c, state, order, paymentErr)
	if isDefinitiveShopPaymentInitError(paymentErr) {
		restoreShopOrderAfterDefinitivePaymentFailure(state, order)
	} else {
		markShopPaymentInitializationUnknown(order, paymentErr, "shop payment unknown state persistence failed")
		order.Status = models.OrderStatusPending
		order.PaymentInitStatus = "unknown"
	}
	statusCode := http.StatusAccepted
	if order.Status == models.OrderStatusCancelled && order.PaymentInitStatus == "failed" {
		statusCode = http.StatusCreated
	}
	writeShopOrderResponse(c, statusCode, order, input)
}

func issueShopOrderResponseInput(c *gin.Context, state *shopOrderPreparation, order *models.Order) (shopOrderResponseInput, bool) {
	shopService := serviceProvider().Shop()
	security := services.NewShopOrderSecurityService(serviceProvider().DB())
	session, orderToken, err := security.IssueOrderSession(order.OrderID, order.AppID, time.Now().UTC(), services.ShopOrderSessionTTL)
	if err == nil {
		return shopOrderResponseInput{ShopKey: state.shopKey, Token: orderToken, TokenExpiresAt: session.ExpiresAt, FinalAmount: order.TotalAmount}, true
	}
	if cancelErr := shopService.CancelPendingOrderAndReleaseReservationsWithReason(order, "payment_init_failed"); cancelErr != nil && kit.Logger != nil {
		kit.Logger.Error("shop order access session failure left cancellation pending", zap.String(kit.LogFieldOrderNo, order.OrderNo), zap.Error(cancelErr))
	}
	c.JSON(http.StatusInternalServerError, gin.H{"error": "创建订单访问凭据失败"})
	return shopOrderResponseInput{}, false
}

func writeShopPaymentUnknownResponse(c *gin.Context, order *models.Order, input shopOrderResponseInput, cause error, message string) {
	if kit.Logger != nil && message != "" {
		kit.Logger.Error(message, zap.String(kit.LogFieldOrderNo, order.OrderNo), zap.Error(cause))
	}
	markShopPaymentInitializationUnknown(order, cause, "shop payment unknown state persistence failed")
	order.Status = models.OrderStatusPending
	order.PaymentInitStatus = "unknown"
	writeShopOrderResponse(c, http.StatusAccepted, order, input)
}

func updateShopOrderPaymentExpiry(order *models.Order, paymentResponse *payment.CreatePaymentResponse) {
	if paymentResponse.ExpireAt == nil || paymentResponse.ExpireAt.IsZero() {
		return
	}
	providerExpiry := paymentResponse.ExpireAt.UTC()
	if order.ExpiresAt == nil || providerExpiry.Before(order.ExpiresAt.UTC()) {
		order.ExpiresAt = &providerExpiry
	}
}

func finalizeShopOrderPayment(c *gin.Context, state *shopOrderPreparation, order *models.Order, executionChannel *models.PaymentChannel, returnURL string) {
	responseInput, ok := issueShopOrderResponseInput(c, state, order)
	if !ok {
		return
	}
	paymentResponse, err := shopPaymentInitiator(order, executionChannel, state.notifyURLBase, returnURL)
	if err != nil {
		handleShopPaymentInitiationFailure(c, state, order, responseInput, err)
		return
	}
	if err := validateShopPaymentPresentation(paymentResponse); err != nil {
		writeShopPaymentUnknownResponse(c, order, responseInput, err, "")
		return
	}
	if err := services.MarkShopPaymentInitialized(serviceProvider().DB(), order.OrderID, paymentResponse, time.Now().UTC()); err != nil {
		writeShopPaymentUnknownResponse(c, order, responseInput, err, "shop payment initialization persistence failed")
		return
	}
	order.PaymentInitStatus = "ready"
	updateShopOrderPaymentExpiry(order, paymentResponse)
	writeShopOrderResponse(c, http.StatusCreated, order, shopOrderResponseInput{ShopKey: responseInput.ShopKey, Token: responseInput.Token, TokenExpiresAt: responseInput.TokenExpiresAt, FinalAmount: responseInput.FinalAmount, PaymentResponse: paymentResponse})
}

type shopOrderResponseInput struct {
	ShopKey         string
	Token           string
	TokenExpiresAt  time.Time
	PaymentResponse *payment.CreatePaymentResponse
	FinalAmount     float64
}

func writeShopOrderResponse(c *gin.Context, status int, order *models.Order, input shopOrderResponseInput) {
	if order == nil {
		return
	}
	writeShopSensitiveResponseHeaders(c)
	payURL, qrCode := "", ""
	if input.PaymentResponse != nil {
		payURL, qrCode = input.PaymentResponse.PayURL, input.PaymentResponse.QRCode
	}
	expireText := ""
	if order.ExpiresAt != nil {
		expireText = order.ExpiresAt.UTC().Format(time.RFC3339)
	}
	orderTokenExpiresAt := input.TokenExpiresAt.UTC().Format(time.RFC3339)
	c.JSON(status, CreateShopOrderResponse{
		OrderNo: order.OrderNo, ShopKey: input.ShopKey, OrderToken: input.Token, OrderTokenExpiresAt: orderTokenExpiresAt,
		Status: order.Status, TotalAmount: fmt.Sprintf("%.2f", input.FinalAmount), Currency: order.Currency,
		TotalAmountMinor: order.TotalAmountMinor, PaymentInitStatus: order.PaymentInitStatus,
		PayURL: payURL, QRCode: qrCode, ExpiresAt: expireText,
	})
}

func writeShopSensitiveResponseHeaders(c *gin.Context) {
	c.Header(shopCacheControlHeader, shopCacheControlNoStore)
	c.Header(shopPragmaHeader, shopPragmaNoCache)
	c.Header(shopReferrerPolicyHeader, shopReferrerNoReferrer)
}

func writeShopQuoteChanged(c *gin.Context, quote services.ShopGuestQuote) {
	c.JSON(http.StatusConflict, gin.H{
		"error":                "商品价格已变化，请确认最新金额",
		"code":                 "price_changed",
		"promotion_id":         quote.PromotionID,
		"display_amount_minor": quote.AmountMinor,
		"currency":             quote.Currency,
		"quote_expires_at":     quote.ExpiresAt.UTC().Format(time.RFC3339),
		"checkout_available":   quote.CheckoutAvailable,
	})
}

func writeShopQuoteUnavailable(c *gin.Context, quote services.ShopGuestQuote) {
	message := "当前商品暂不支持游客购买"
	if quote.UnavailableCode == "zero_amount_checkout" {
		message = "当前商品不支持零元结算"
	}
	c.JSON(http.StatusBadRequest, gin.H{"error": message, "code": quote.UnavailableCode})
}

func shopReturnKey(app *models.App, requested string) (string, error) {
	if strings.TrimSpace(requested) != "" {
		return strings.TrimSpace(requested), nil
	}
	if app != nil && app.ShopKey != nil && strings.TrimSpace(*app.ShopKey) != "" {
		return strings.TrimSpace(*app.ShopKey), nil
	}
	return "", errShopNotifyURLUntrustedHost
}

func shopPaymentReturnURL(c *gin.Context, shopKey, orderNo string) (string, error) {
	base := strings.TrimRight(config.GetAppPublicBaseURL(), "/")
	if base == "" {
		if !isTrustedFallbackNotifyHost(c.Request.Host) {
			return "", errShopNotifyURLUntrustedHost
		}
		scheme := "http"
		if c.Request.TLS != nil {
			scheme = "https"
		}
		base = fmt.Sprintf("%s://%s", scheme, c.Request.Host)
	}
	parsed, err := url.Parse(base)
	if err != nil || parsed.Scheme == "" || parsed.Host == "" || (parsed.Scheme != "http" && parsed.Scheme != "https") {
		return "", errShopNotifyURLUntrustedHost
	}
	return fmt.Sprintf("%s/shop/%s/orders/%s", base, url.PathEscape(shopKey), url.PathEscape(orderNo)), nil
}

func validateShopPaymentPresentation(response *payment.CreatePaymentResponse) error {
	return services.ValidateShopPaymentPresentation(response)
}

func isDefinitiveShopPaymentInitError(err error) bool {
	if err != nil && strings.Contains(strings.ToLower(err.Error()), "unsupported payment channel") {
		return true
	}
	code := payment.GetErrorCode(err)
	return code == payment.ErrCodeConfigInvalid || code == payment.ErrCodeChannelNotSupport
}

var errShopNotifyURLUntrustedHost = errors.New("untrusted shop payment notify host")

func shopPaymentNotifyURLBase(c *gin.Context) (string, error) {
	if publicBaseURL := config.GetAppPublicBaseURL(); publicBaseURL != "" {
		parsed, err := url.Parse(publicBaseURL)
		if err != nil || parsed.Scheme == "" || parsed.Host == "" || (parsed.Scheme != "http" && parsed.Scheme != "https") {
			return "", errShopNotifyURLUntrustedHost
		}
		return strings.TrimRight(publicBaseURL, "/") + "/payment/callback", nil
	}

	host := c.Request.Host
	if !isTrustedFallbackNotifyHost(host) {
		return "", errShopNotifyURLUntrustedHost
	}

	scheme := "http"
	if c.Request.TLS != nil {
		scheme = "https"
	}
	return fmt.Sprintf("%s://%s/payment/callback", scheme, host), nil
}

func isTrustedFallbackNotifyHost(host string) bool {
	if host == "" {
		return false
	}
	hostname := host
	if parsedHost, _, err := net.SplitHostPort(host); err == nil {
		hostname = parsedHost
	} else if strings.Count(host, ":") == 1 {
		parsedHost, _, _ := strings.Cut(host, ":")
		hostname = parsedHost
	}
	hostname = strings.Trim(hostname, "[]")
	return hostname == "localhost" || hostname == "127.0.0.1" || hostname == "::1"
}

// GetShopOrderStatus 查询订单状态
func GetShopOrderStatus(c *gin.Context) {
	order, ok := authorizedShopOrder(c)
	if !ok {
		return
	}
	db := serviceProvider().DB()
	fulfillment, ok := readShopOrderFulfillment(c, db, order)
	if !ok {
		return
	}
	fulfillmentStatus := ""
	if fulfillment != nil {
		fulfillmentStatus = fulfillment.Status
	}
	response := shopOrderStatusResponse(order, fulfillmentStatus)
	addShopOrderPaymentPresentation(response, order)
	notifications := readShopOrderNotifications(db, order)
	response["notifications"] = notifications
	if status, exists := notifications["delivery"]; exists {
		response["notification_status"] = status
	}
	if !addShopOrderCardResponse(c, db, order, fulfillment, response) {
		return
	}
	writeShopSensitiveResponseHeaders(c)
	c.JSON(http.StatusOK, response)
}

func authorizedShopOrder(c *gin.Context) (*models.Order, bool) {
	orderNo := c.Param("order_no")
	if orderNo == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "缺少订单号"})
		return nil, false
	}
	token, ok := shopOrderBearerToken(c)
	if !ok {
		writeShopOrderUnauthorized(c)
		return nil, false
	}
	order, err := serviceProvider().Shop().GetOrderByNo(orderNo)
	if err != nil {
		writeShopOrderUnauthorized(c)
		return nil, false
	}
	security := services.NewShopOrderSecurityService(serviceProvider().DB())
	if _, err := security.ValidateOrderSession(order.OrderID, token, time.Now().UTC()); err != nil {
		writeShopOrderUnauthorized(c)
		return nil, false
	}
	return order, true
}

func readShopOrderFulfillment(c *gin.Context, db *gorm.DB, order *models.Order) (*models.OrderFulfillment, bool) {
	fulfillment := &models.OrderFulfillment{}
	err := db.Where(shopOrderLookupWhere, order.OrderID, order.AppID).First(fulfillment).Error
	if err == nil {
		return fulfillment, true
	}
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, true
	}
	writeShopOrderTemporarilyUnavailable(c)
	return nil, false
}

func shopOrderStatusResponse(order *models.Order, fulfillmentStatus string) gin.H {
	return gin.H{
		"order_no":              order.OrderNo,
		"status":                order.Status,
		"data":                  shopOrderData(order),
		"total_amount":          order.TotalAmount,
		"currency":              order.Currency,
		"total_amount_minor":    order.TotalAmountMinor,
		"payment_init_status":   order.PaymentInitStatus,
		"payment_method":        order.PaymentMethod,
		"product_name":          order.ProductName,
		shopResponseFulfillment: fulfillmentStatus,
		"created_at":            order.CreatedAt.Format(shopResponseTimeLayout),
		"paid_at":               formatTime(order.PaidAt),
		"delivered_at":          formatTime(order.DeliveredAt),
		"completed_at":          formatTime(order.CompletedAt),
		shopResponseExpiresAt:   formatRFC3339Time(order.ExpiresAt),
	}
}

func shopOrderData(order *models.Order) string {
	if order == nil {
		return ""
	}
	quantity := int(order.Quantity)
	if quantity < 1 {
		quantity = 1
	}

	parts := make([]string, 0, 3)
	if order.IsPermanent {
		parts = append(parts, "永久")
	} else if order.TimeValue > 0 {
		parts = append(parts, formatShopOrderMinutes(order.TimeValue*quantity))
	}
	if order.IsUnlimitedPoints {
		parts = append(parts, "无限点数")
	} else if order.PointsValue > 0 {
		parts = append(parts, fmt.Sprintf("%d 点", order.PointsValue*quantity))
	}
	if order.UnbindQuota > 0 {
		parts = append(parts, fmt.Sprintf("%d 次解绑", order.UnbindQuota*quantity))
	}
	if len(parts) > 0 {
		return strings.Join(parts, " + ")
	}
	return fmt.Sprintf("%d 件", quantity)
}

func formatShopOrderMinutes(minutes int) string {
	if minutes <= 0 {
		return ""
	}
	if minutes >= 43200 && minutes%43200 == 0 {
		return fmt.Sprintf("%d 月", minutes/43200)
	}
	if minutes >= 1440 && minutes%1440 == 0 {
		return fmt.Sprintf("%d 天", minutes/1440)
	}
	if minutes >= 60 && minutes%60 == 0 {
		return fmt.Sprintf("%d 小时", minutes/60)
	}
	return fmt.Sprintf("%d 分钟", minutes)
}

func addShopOrderPaymentPresentation(response gin.H, order *models.Order) {
	if order.Status != models.OrderStatusPending || order.PaymentInitStatus != "ready" || order.ExpiresAt == nil || !time.Now().UTC().Before(order.ExpiresAt.UTC()) {
		return
	}
	presentation, err := services.ReadShopPaymentPresentation(order)
	if err != nil {
		return
	}
	if validateShopPaymentPresentation(&payment.CreatePaymentResponse{PayURL: presentation.PayURL, QRCode: presentation.QRCode}) != nil {
		return
	}
	response["pay_url"] = presentation.PayURL
	response["qr_code"] = presentation.QRCode
}

func readShopOrderNotifications(db *gorm.DB, order *models.Order) map[string]string {
	notifications := map[string]string{}
	var deliveries []models.ShopNotificationDelivery
	if err := db.Where(shopOrderLookupWhere, order.OrderID, order.AppID).
		Order("created_at ASC, delivery_id ASC").Find(&deliveries).Error; err != nil {
		return notifications
	}
	for _, delivery := range deliveries {
		if bucket, ok := shopNotificationResponseBucket(delivery.EventType); ok {
			notifications[bucket] = delivery.Status
		}
	}
	return notifications
}

func addShopOrderCardResponse(c *gin.Context, db *gorm.DB, order *models.Order, fulfillment *models.OrderFulfillment, response gin.H) bool {
	if order.Status != models.OrderStatusDelivered && order.Status != models.OrderStatusCompleted {
		return true
	}
	if fulfillment == nil || fulfillment.Status != models.OrderFulfillmentStatusDelivered || fulfillment.RedeemCodeID == nil || strings.TrimSpace(*fulfillment.RedeemCodeID) == "" {
		response[shopResponseFulfillment] = models.OrderFulfillmentStatusManualReview
		return true
	}
	card, err := services.NewOrderRedeemCodeService(db).FindInPurchase(order.AppID, order.OrderID, *fulfillment.RedeemCodeID)
	if errors.Is(err, services.ErrRedeemCodeNotFound) {
		response[shopResponseFulfillment] = models.OrderFulfillmentStatusManualReview
		return true
	}
	if err != nil {
		writeShopOrderTemporarilyUnavailable(c)
		return false
	}
	if err := addShopOrderCardDetails(response, order, card, time.Now()); err != nil {
		writeShopOrderTemporarilyUnavailable(c)
		return false
	}
	return true
}

// addShopOrderCardDetails describes the order's card. The number is derived only while the card
// can still be redeemed; once it is redeemed, revoked or past its deadline it is not shown again.
func addShopOrderCardDetails(response gin.H, order *models.Order, card *models.RedeemCode, now time.Time) error {
	state := services.RedeemCodeState(card, now)
	code := ""
	if state == services.RedeemCodeStateUnused {
		derived, err := kit.DeriveCardCode(card.RedeemCodeID)
		if err != nil {
			return err
		}
		code = derived
	}
	response["card_status"] = state
	response["card_expires_at"] = formatTime(&card.ExpiresAt)
	response["card_usage_type"] = order.CardUsageType
	details := gin.H{
		"id": card.RedeemCodeID, "usage_type": order.CardUsageType,
		"type": order.ProductType, "time_value": order.TimeValue, "points_value": order.PointsValue,
		"is_permanent": order.IsPermanent, "is_unlimited_points": order.IsUnlimitedPoints,
		"unbind_quota": order.UnbindQuota, "status": state,
		shopResponseExpiresAt: formatTime(&card.ExpiresAt),
	}
	if code != "" {
		response["card_code"] = code
		details["code"] = code
	}
	response["card"] = details
	return nil
}

func shopNotificationResponseBucket(eventType string) (string, bool) {
	switch eventType {
	case "order.delivered":
		return "delivery", true
	case "order.refunded", "order.refund_failed":
		return "refund", true
	default:
		return "", false
	}
}

type shopOrderAccessRequest struct {
	QueryPassword string `json:"query_password" binding:"required"`
}

type shopOrderEmailAccessRequest struct {
	AppID         string `json:"app_id"`
	ShopKey       string `json:"shop_key"`
	Email         string `json:"email" binding:"required"`
	QueryPassword string `json:"query_password" binding:"required"`
}

type shopOrderRecoveryRequest struct {
	Email string `json:"email" binding:"required"`
}

type shopOrderResetQueryPasswordRequest struct {
	RecoveryID string `json:"recovery_id" binding:"required"`
	Code       string `json:"code" binding:"required"`
	Password   string `json:"password" binding:"required"`
}

// CreateShopOrderAccess authorizes a guest with the query password and issues
// a new session without revoking other payment-page sessions.
func CreateShopOrderAccess(c *gin.Context) {
	orderNo := strings.TrimSpace(c.Param("order_no"))
	if orderNo == "" {
		writeShopOrderUnauthorized(c)
		return
	}
	var req shopOrderAccessRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		writeShopOrderUnauthorized(c)
		return
	}
	security := services.NewShopOrderSecurityService(serviceProvider().DB())
	order, err := serviceProvider().Shop().GetOrderByNo(orderNo)
	if err != nil {
		// Unknown order numbers deliberately take the same bounded bcrypt path
		// as known orders. The opaque order identifier here only selects a
		// domain-separated failure bucket; it never reaches a response or log.
		_, verifyErr := security.VerifyOrderPasswordFromIPAtContext(c.Request.Context(), orderNo, req.QueryPassword, c.ClientIP(), time.Now().UTC())
		writeShopOrderAccessError(c, verifyErr)
		return
	}
	access, err := security.VerifyOrderPasswordFromIPAtContext(c.Request.Context(), order.OrderID, req.QueryPassword, c.ClientIP(), time.Now().UTC())
	if err != nil || access == nil {
		writeShopOrderAccessError(c, err)
		return
	}
	session, token, err := security.IssueOrderSession(order.OrderID, access.AppID, time.Now().UTC(), services.ShopOrderSessionTTL)
	if err != nil {
		writeShopOrderUnauthorized(c)
		return
	}
	writeShopSensitiveResponseHeaders(c)
	c.JSON(http.StatusOK, gin.H{"order_no": orderNo, "order_token": token, shopResponseExpiresAt: session.ExpiresAt.UTC().Format(time.RFC3339)})
}

// CreateShopEmailOrderAccess authorizes recent guest orders with a buyer email
// and query password while keeping the lookup scoped to the public shop.
func CreateShopEmailOrderAccess(c *gin.Context) {
	var req shopOrderEmailAccessRequest
	if err := c.ShouldBindJSON(&req); err != nil || strings.TrimSpace(req.Email) == "" || req.QueryPassword == "" {
		writeShopOrderUnauthorized(c)
		return
	}
	app, status, errBody := getShopAccessibleAppByRef(strings.TrimSpace(req.ShopKey), strings.TrimSpace(req.AppID))
	if errBody != nil {
		c.JSON(status, errBody)
		return
	}

	security := services.NewShopOrderSecurityService(serviceProvider().DB())
	accesses, err := security.VerifyOrdersByEmailFromIPAtContext(c.Request.Context(), app.AppID, req.Email, req.QueryPassword, c.ClientIP(), time.Now().UTC())
	if err != nil || len(accesses) == 0 {
		writeShopOrderAccessError(c, err)
		return
	}

	orders := make([]gin.H, 0, len(accesses))
	for _, access := range accesses {
		if access == nil || access.AppID != app.AppID {
			continue
		}
		var order models.Order
		if err := serviceProvider().DB().Where(shopOrderLookupWhere, access.OrderID, app.AppID).First(&order).Error; err != nil {
			continue
		}
		session, token, err := security.IssueOrderSessionContext(c.Request.Context(), order.OrderID, app.AppID, time.Now().UTC(), services.ShopOrderSessionTTL)
		if err != nil {
			writeShopOrderTemporarilyUnavailable(c)
			return
		}
		orders = append(orders, gin.H{
			"order_no":            order.OrderNo,
			"status":              order.Status,
			"product_name":        order.ProductName,
			"data":                shopOrderData(&order),
			"created_at":          order.CreatedAt.Format(shopResponseTimeLayout),
			"total_amount_minor":  order.TotalAmountMinor,
			"currency":            order.Currency,
			"order_token":         token,
			shopResponseExpiresAt: session.ExpiresAt.UTC().Format(time.RFC3339),
		})
	}
	if len(orders) == 0 {
		writeShopOrderUnauthorized(c)
		return
	}
	writeShopSensitiveResponseHeaders(c)
	c.JSON(http.StatusOK, gin.H{"orders": orders})
}

// RecoverShopOrder creates an email recovery task without revealing whether
// an order number or buyer email exists. The opaque recovery ID is always
// returned so response shape cannot become an enumeration oracle.
func RecoverShopOrder(c *gin.Context) {
	orderNo := strings.TrimSpace(c.Param("order_no"))
	var req shopOrderRecoveryRequest
	if orderNo == "" || c.ShouldBindJSON(&req) != nil {
		writeShopRecoveryAccepted(c, newShopRecoveryResponseID())
		return
	}

	recoveryID := newShopRecoveryResponseID()
	if enforceShopRecoveryRateLimit(c.Request.Context(), c.ClientIP(), orderNo, "", false) == nil {
		shopService := serviceProvider().Shop()
		if order, err := shopService.GetOrderByNo(orderNo); err == nil {
			security := services.NewShopOrderSecurityService(serviceProvider().DB())
			if access, err := security.BeginRecoveryContext(c.Request.Context(), order.OrderID, req.Email, time.Now().UTC()); err == nil && access != nil {
				recoveryID = access.RecoveryGenerationID
				_, _ = serviceProvider().ShopNotificationDelivery().Ensure(c.Request.Context(), services.ShopNotificationDeliveryInput{
					AppID: order.AppID, OrderID: order.OrderID, EventType: services.ShopRecoveryNotificationEvent,
					GenerationID: access.RecoveryGenerationID, TemplateID: services.ShopRecoveryNotificationTemplate,
					RecipientPreview: access.EmailPreview, LifecycleFence: order.LifecycleFence,
				})
			}
		}
	}
	writeShopRecoveryAccepted(c, recoveryID)
}

// ResetShopOrderQueryPassword consumes one recovery generation and revokes
// every existing order session before the buyer can authorize again.
func ResetShopOrderQueryPassword(c *gin.Context) {
	orderNo := strings.TrimSpace(c.Param("order_no"))
	var req shopOrderResetQueryPasswordRequest
	if orderNo == "" || c.ShouldBindJSON(&req) != nil || enforceShopRecoveryRateLimit(c.Request.Context(), c.ClientIP(), orderNo, req.RecoveryID, true) != nil {
		writeShopRecoveryResetInvalid(c)
		return
	}
	order, err := serviceProvider().Shop().GetOrderByNo(orderNo)
	if err != nil {
		writeShopRecoveryResetInvalid(c)
		return
	}
	security := services.NewShopOrderSecurityService(serviceProvider().DB())
	if err := security.ResetQueryPasswordContext(c.Request.Context(), order.OrderID, req.RecoveryID, req.Code, req.Password, time.Now().UTC()); err != nil {
		writeShopRecoveryResetInvalid(c)
		return
	}
	writeShopSensitiveResponseHeaders(c)
	c.JSON(http.StatusOK, gin.H{"message": "查询密码已更新"})
}

func newShopRecoveryResponseID() string {
	id, err := kit.GenerateShopGenerationID()
	if err != nil {
		return "pending"
	}
	return id
}

func writeShopRecoveryAccepted(c *gin.Context, recoveryID string) {
	writeShopSensitiveResponseHeaders(c)
	c.JSON(http.StatusAccepted, gin.H{
		"message":     "如订单信息匹配，验证码将发送至预留邮箱。",
		"recovery_id": recoveryID,
	})
}

func writeShopRecoveryResetInvalid(c *gin.Context) {
	writeShopSensitiveResponseHeaders(c)
	c.JSON(http.StatusBadRequest, gin.H{"error": "验证码或新密码无效"})
}

func shopOrderBearerToken(c *gin.Context) (string, bool) {
	value := strings.TrimSpace(c.GetHeader("Authorization"))
	parts := strings.SplitN(value, " ", 2)
	if len(parts) != 2 || !strings.EqualFold(parts[0], "Bearer") || strings.TrimSpace(parts[1]) == "" {
		return "", false
	}
	token := strings.TrimSpace(parts[1])
	if len(token) > 512 {
		return "", false
	}
	return token, true
}

func writeShopOrderUnauthorized(c *gin.Context) {
	writeShopSensitiveResponseHeaders(c)
	c.JSON(http.StatusUnauthorized, gin.H{"error": "订单凭证无效"})
}

func writeShopOrderTemporarilyUnavailable(c *gin.Context) {
	c.Header(shopCacheControlHeader, shopCacheControlNoStore)
	c.Header(shopPragmaHeader, shopPragmaNoCache)
	c.Header(shopReferrerPolicyHeader, shopReferrerNoReferrer)
	c.JSON(http.StatusServiceUnavailable, gin.H{"error": "订单信息暂时不可用，请稍后重试"})
}

func writeShopOrderAccessError(c *gin.Context, err error) {
	if errors.Is(err, services.ErrShopQueryPasswordRateLimited) {
		writeShopSensitiveResponseHeaders(c)
		c.Header("Retry-After", strconv.Itoa(int(services.ShopOrderPasswordCooldown/time.Second)))
		// Keep the body identical to the invalid/unknown-order response so the
		// cooldown never becomes an order-existence oracle.
		c.JSON(http.StatusTooManyRequests, gin.H{"error": "订单凭证无效"})
		return
	}
	writeShopOrderUnauthorized(c)
}

func shopPaymentExecutionChannel(channel *models.PaymentChannel, notifyURLBase, returnURL string) (*models.PaymentChannel, error) {
	if channel == nil || strings.TrimSpace(channel.ID) == "" || strings.TrimSpace(notifyURLBase) == "" {
		return nil, services.ErrShopPaymentEvidenceInvalid
	}
	executionChannel := *channel
	var config string
	var err error
	switch normalizeShopPaymentCode(channel.Code) {
	case "alipay":
		config, err = shopAlipayExecutionConfig(channel, notifyURLBase, returnURL)
	case "wxpay":
		config, err = shopWxpayExecutionConfig(channel, notifyURLBase)
	default:
		return nil, fmt.Errorf("unsupported payment channel: %s", channel.Code)
	}
	if err != nil {
		return nil, err
	}
	executionChannel.Config = config
	return &executionChannel, nil
}

func shopAlipayExecutionConfig(channel *models.PaymentChannel, notifyURLBase, returnURL string) (string, error) {
	providerConfig := &payment.AlipayConfig{}
	if strings.TrimSpace(channel.Config) != "" {
		if err := json.Unmarshal([]byte(channel.Config), providerConfig); err != nil {
			return "", fmt.Errorf("parse alipay config: %w", err)
		}
	}
	providerConfig.NotifyURL = strings.TrimRight(notifyURLBase, "/") + "/alipay/" + channel.ID
	providerConfig.ReturnURL = returnURL
	// #nosec G117 -- request-local provider config is passed directly to the payment SDK and never returned or logged.
	encoded, err := json.Marshal(providerConfig)
	if err != nil {
		return "", err
	}
	return string(encoded), nil
}

func shopWxpayExecutionConfig(channel *models.PaymentChannel, notifyURLBase string) (string, error) {
	providerConfig := &payment.WxpayConfig{}
	if strings.TrimSpace(channel.Config) != "" {
		if err := json.Unmarshal([]byte(channel.Config), providerConfig); err != nil {
			return "", fmt.Errorf("parse wxpay config: %w", err)
		}
	}
	providerConfig.NotifyURL = strings.TrimRight(notifyURLBase, "/") + "/wxpay/" + channel.ID
	// #nosec G117 -- request-local provider config is passed directly to the payment SDK and never returned or logged.
	encoded, err := json.Marshal(providerConfig)
	if err != nil {
		return "", err
	}
	return string(encoded), nil
}

func normalizeShopPaymentCode(code string) string {
	switch strings.ToLower(strings.TrimSpace(code)) {
	case "wechat", "wxpay":
		return "wxpay"
	default:
		return strings.ToLower(strings.TrimSpace(code))
	}
}

// initiatePayment 发起支付
func initiatePayment(order *models.Order, channel *models.PaymentChannel, notifyURLBase, returnURL string) (*payment.CreatePaymentResponse, error) {
	switch channel.Code {
	case "alipay":
		return initiateAlipayPayment(order, channel, notifyURLBase, returnURL)
	case "wxpay", "wechat":
		return initiateWxpayPayment(order, channel, notifyURLBase, returnURL)
	default:
		return nil, fmt.Errorf("unsupported payment channel: %s", channel.Code)
	}
}

func initiateAlipayPayment(order *models.Order, channel *models.PaymentChannel, notifyURLBase, returnURL string) (*payment.CreatePaymentResponse, error) {
	config := &payment.AlipayConfig{}
	if channel.Config != "" {
		if err := json.Unmarshal([]byte(channel.Config), config); err != nil {
			return nil, fmt.Errorf("parse alipay config: %w", err)
		}
	}
	config.NotifyURL = notifyURLBase + "/alipay/" + channel.ID
	if returnURL != "" {
		config.ReturnURL = returnURL
	}
	provider, err := alipay.New(config)
	if err != nil {
		return nil, fmt.Errorf("create provider: %w", err)
	}
	response, err := provider.CreatePayment(newShopPaymentRequest(order, config.NotifyURL, returnURL))
	if err != nil {
		return nil, fmt.Errorf("create payment: %w", err)
	}
	return response, nil
}

func initiateWxpayPayment(order *models.Order, channel *models.PaymentChannel, notifyURLBase, returnURL string) (*payment.CreatePaymentResponse, error) {
	config := &payment.WxpayConfig{}
	if channel.Config != "" {
		if err := json.Unmarshal([]byte(channel.Config), config); err != nil {
			return nil, fmt.Errorf("parse wxpay config: %w", err)
		}
	}
	config.NotifyURL = notifyURLBase + "/wxpay/" + channel.ID
	provider, err := wxpay.New(config)
	if err != nil {
		return nil, fmt.Errorf("create provider: %w", err)
	}
	response, err := provider.CreatePayment(newShopPaymentRequest(order, config.NotifyURL, returnURL))
	if err != nil {
		return nil, fmt.Errorf("create payment: %w", err)
	}
	return response, nil
}

func newShopPaymentRequest(order *models.Order, notifyURL, returnURL string) *payment.CreatePaymentRequest {
	return &payment.CreatePaymentRequest{
		OrderNo:     order.OrderNo,
		Amount:      order.TotalAmount,
		Currency:    order.Currency,
		AmountMinor: order.TotalAmountMinor,
		Subject:     order.ProductName,
		Description: fmt.Sprintf("购买: %s", order.ProductName),
		PaymentType: payment.PaymentTypeNative,
		NotifyURL:   notifyURL,
		ReturnURL:   returnURL,
		ClientIP:    order.IP,
	}
}

func writeShopPromotionCheckoutError(c *gin.Context, err error) bool {
	switch {
	case errors.Is(err, services.ErrShopPromotionDisabled):
		writeShopPromotionDisabled(c)
	case errors.Is(err, services.ErrShopPromotionUnavailable):
		c.JSON(http.StatusBadRequest, gin.H{"error": "优惠活动不存在或当前不可用"})
	case errors.Is(err, services.ErrShopPromotionInvalidProductScope):
		c.JSON(http.StatusBadRequest, gin.H{"error": "优惠活动商品范围配置无效"})
	case errors.Is(err, services.ErrShopPromotionProductNotEligible):
		c.JSON(http.StatusBadRequest, gin.H{"error": "优惠活动不适用于当前商品"})
	case errors.Is(err, services.ErrShopPromotionBuyerRequired):
		c.JSON(http.StatusBadRequest, gin.H{"error": "该优惠活动需要提供用户名"})
	case errors.Is(err, services.ErrShopPromotionUserNotEligible):
		c.JSON(http.StatusBadRequest, gin.H{"error": "当前用户不满足优惠活动条件"})
	case errors.Is(err, services.ErrShopPromotionInvalidUserScope):
		c.JSON(http.StatusBadRequest, gin.H{"error": "优惠活动用户范围配置无效"})
	case errors.Is(err, services.ErrShopPromotionUsageLimit):
		c.JSON(http.StatusBadRequest, gin.H{"error": "优惠活动已达到使用上限或当前不可用"})
	default:
		return false
	}
	return true
}

func writeShopPromotionCodeError(c *gin.Context, err error) {
	if errors.Is(err, services.ErrShopPromotionDisabled) {
		writeShopPromotionDisabled(c)
		return
	}
	statusCode := http.StatusBadRequest
	code := "promotion_code_invalid"
	switch {
	case errors.Is(err, services.ErrShopPromotionUnavailable):
		code = "promotion_expired"
	case errors.Is(err, services.ErrShopPromotionTotalUsageLimit), errors.Is(err, services.ErrShopPromotionUsageLimit):
		statusCode = http.StatusConflict
		code = "promotion_usage_limit"
	case errors.Is(err, services.ErrShopPromotionProductNotEligible):
		code = "promotion_not_applicable"
	case errors.Is(err, services.ErrShopPromotionInvalidProductScope):
		code = "promotion_invalid_scope"
	}
	c.JSON(statusCode, gin.H{"error": shopErrorPromotionRejected, "code": code})
}

// formatAmount 格式化金额显示
func formatAmount(amount float64) string {
	if amount == 0 {
		return "不限"
	}
	return fmt.Sprintf("%.2f", amount)
}

func paymentChannelDailyLimit(config string) float64 {
	if config == "" {
		return services.DefaultPaymentLimitConfig.ChannelDailyLimit
	}
	var data map[string]interface{}
	if err := json.Unmarshal([]byte(config), &data); err != nil {
		return services.DefaultPaymentLimitConfig.ChannelDailyLimit
	}
	raw, ok := data["channel_daily_limit"]
	if !ok || raw == nil {
		return services.DefaultPaymentLimitConfig.ChannelDailyLimit
	}
	switch value := raw.(type) {
	case float64:
		if value > 0 {
			return value
		}
	case string:
		if parsed, err := strconv.ParseFloat(value, 64); err == nil && parsed > 0 {
			return parsed
		}
	}
	return services.DefaultPaymentLimitConfig.ChannelDailyLimit
}

func paymentLimitErrorMessage(err error) string {
	switch {
	case errors.Is(err, services.ErrAmountTooSmall):
		return "支付金额低于渠道最小限额"
	case errors.Is(err, services.ErrAmountTooLarge):
		return "支付金额超过渠道单笔限额"
	case errors.Is(err, services.ErrDailyLimitExceeded):
		return "已超过用户每日支付限额"
	case errors.Is(err, services.ErrChannelLimitExceeded):
		return "支付渠道已达每日限额"
	case errors.Is(err, services.ErrPlatformLimitExceeded):
		return "平台已达每日限额"
	case errors.Is(err, services.ErrPaymentChannelMissing):
		return "支付渠道不可用"
	case errors.Is(err, services.ErrPaymentChannelReconciliationPending):
		return "支付渠道历史归属待对账"
	case errors.Is(err, services.ErrPaymentChannelInvalid):
		return "支付渠道限额配置无效"
	default:
		return "支付限额校验失败"
	}
}

func writeShopPaymentLimitError(c *gin.Context, err error) bool {
	switch {
	case errors.Is(err, services.ErrAmountTooSmall),
		errors.Is(err, services.ErrAmountTooLarge),
		errors.Is(err, services.ErrDailyLimitExceeded),
		errors.Is(err, services.ErrChannelLimitExceeded),
		errors.Is(err, services.ErrPlatformLimitExceeded),
		errors.Is(err, services.ErrPaymentChannelMissing),
		errors.Is(err, services.ErrPaymentChannelReconciliationPending),
		errors.Is(err, services.ErrPaymentChannelInvalid),
		errors.Is(err, services.ErrPaymentAmountInvalid):
		c.JSON(http.StatusBadRequest, gin.H{"error": paymentLimitErrorMessage(err)})
		return true
	default:
		return false
	}
}

// formatTime 格式化时间
func formatTime(t *time.Time) string {
	if t == nil {
		return ""
	}
	return t.Format(shopResponseTimeLayout)
}

func formatRFC3339Time(t *time.Time) string {
	if t == nil {
		return ""
	}
	return t.UTC().Format(time.RFC3339)
}

// RegisterShopRoutes 注册销售页面路由（公开访问）
func RegisterShopRoutes(r *gin.Engine) {
	shop := r.Group("/api/shop")
	{
		shop.GET("/precheck", middleware.GlobalRateLimitMiddleware(100*time.Millisecond, 30), GetShopPrecheck)
		shop.GET("/products", middleware.GlobalRateLimitMiddleware(100*time.Millisecond, 30), GetShopProducts)
		shop.GET("/payment/channels/available", middleware.GlobalRateLimitMiddleware(100*time.Millisecond, 30), GetAvailableChannels)
		shop.GET("/announcement", middleware.GlobalRateLimitMiddleware(100*time.Millisecond, 30), GetShopAnnouncementPublic)
		shop.GET("/announcement/asset/:app_id/:filename", middleware.GlobalRateLimitMiddleware(100*time.Millisecond, 30), GetShopAnnouncementAssetPublic)
		shop.POST("/channels", middleware.GlobalRateLimitMiddleware(100*time.Millisecond, 30), GetShopChannels)
		shop.GET("/promotions", middleware.GlobalRateLimitMiddleware(100*time.Millisecond, 30), GetShopPromotions)
		shop.POST("/quote", middleware.GlobalRateLimitMiddleware(500*time.Millisecond, 10), GetShopQuote)
		shop.POST("/checkout-challenges", middleware.GlobalRateLimitMiddleware(time.Second, 3), CreateShopCheckoutChallenge)
		shop.POST("/checkout-challenges/verify", middleware.GlobalRateLimitMiddleware(time.Second, 5), VerifyShopCheckoutChallenge)
		shop.POST("/orders", middleware.GlobalRateLimitMiddleware(3*time.Second, 10), CreateShopOrder)
		shop.POST("/orders/:order_no/access", middleware.GlobalRateLimitMiddleware(500*time.Millisecond, 10), CreateShopOrderAccess)
		shop.POST("/orders/email-access", middleware.GlobalRateLimitMiddleware(500*time.Millisecond, 10), CreateShopEmailOrderAccess)
		shop.POST("/orders/:order_no/recover", middleware.GlobalRateLimitMiddleware(500*time.Millisecond, 10), RecoverShopOrder)
		shop.POST("/orders/:order_no/reset-query-password", middleware.GlobalRateLimitMiddleware(500*time.Millisecond, 10), ResetShopOrderQueryPassword)
		shop.GET("/orders/:order_no", middleware.GlobalRateLimitMiddleware(200*time.Millisecond, 20), GetShopOrderStatus)
	}
}
