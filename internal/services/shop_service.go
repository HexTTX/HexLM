/******************************************************************************
 *  File: internal/services/shop_service.go
 *  Description: Business service for shop / service, providing ShopGuestQuote and related types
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
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"strings"
	"time"

	"hexlm/database/models"
	"hexlm/payment"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// shopOrderStatusPredicate 是商城订单按状态查询的公共 SQL 谓词。
const shopOrderStatusPredicate = "order_id = ? AND status = ?"

const (
	createOrderMaxAttempts               = 5
	promotionCheckoutTransactionAttempts = 5
	guestShopQuoteTTL                    = 5 * time.Minute
	shopAppIDScope                       = "app_id = ?"
	shopActiveProductScope               = "product_id = ? AND app_id = ? AND status = ?"
)

var generateOrderNo = models.GenerateOrderNo

var (
	ErrShopProductSoldOut               = errors.New("shop product sold out")
	ErrShopProductPurchaseLimit         = errors.New("shop product purchase limit reached")
	ErrShopProductBuyerRequired         = errors.New("shop product buyer identity required")
	ErrShopPromotionUnavailable         = errors.New("shop promotion is unavailable")
	ErrShopPromotionInvalidProductScope = errors.New("shop promotion has an invalid product scope")
	ErrShopPromotionProductNotEligible  = errors.New("shop promotion does not apply to product")
	ErrShopPromotionBuyerRequired       = errors.New("shop promotion buyer identity required")
	ErrShopPromotionUserNotEligible     = errors.New("shop promotion buyer is not eligible")
	ErrShopPromotionInvalidUserScope    = errors.New("shop promotion has an invalid user scope")
	ErrShopPromotionUsageLimit          = errors.New("shop promotion usage limit reached")
	ErrShopPromotionTotalUsageLimit     = fmt.Errorf("shop promotion total usage limit reached: %w", ErrShopPromotionUsageLimit)
	ErrShopPromotionBuyerUsageLimit     = fmt.Errorf("shop promotion buyer usage limit reached: %w", ErrShopPromotionUsageLimit)
	ErrShopPromotionCodeInvalid         = errors.New("shop promotion code is invalid")
	ErrShopPromotionCodeConflict        = errors.New("shop promotion code already exists")
	ErrShopPromotionDisabled            = errors.New("shop promotions are disabled")
	ErrShopQuoteChanged                 = errors.New("shop checkout quote changed")
	ErrShopProductQuantityInvalid       = errors.New("shop product quantity is invalid")
	ErrShopAppUnavailable               = errors.New("shop application is unavailable for checkout")
	ErrShopOrderNoConflict              = errors.New("managed shop order number already exists")
)

// ShopGuestQuote is the authoritative anonymous checkout quote. The amount is
// represented in both legacy display units and exact integer minor units so a
// checkout transaction can reject a stale client quote before reserving stock.
type ShopGuestQuote struct {
	PromotionID       string
	PromotionCode     string
	Amount            float64
	AmountMinor       int64
	Currency          string
	ExpiresAt         time.Time
	CheckoutAvailable bool
	UnavailableCode   string
}

// ShopService 管理公开商城 DB 访问。
type ShopService struct {
	db *gorm.DB
}

// NewShopService 创建公开商城服务实例。允许注入 DB，便于测试；无参时使用默认 DB。
func NewShopService(db ...*gorm.DB) *ShopService {
	selectedDB := selectServiceDB(db...)
	return &ShopService{db: selectedDB}
}

// GetApp 获取应用基础信息。
func (s *ShopService) GetApp(appID string) (*models.App, error) {
	var app models.App
	if err := s.db.Where(shopAppIDScope, appID).First(&app).Error; err != nil {
		return nil, err
	}
	return &app, nil
}

// GetAppByShopKey 获取公开商城入口对应的应用。
func (s *ShopService) GetAppByShopKey(shopKey string) (*models.App, error) {
	if shopKey == "" {
		return nil, gorm.ErrRecordNotFound
	}
	app, _, err := NewShopLinkService(s.db).Resolve(shopKey)
	if err == nil {
		return app, nil
	}
	if err != nil && err != gorm.ErrRecordNotFound {
		return nil, err
	}

	var legacyApp models.App
	if err := s.db.Where("shop_key = ? OR legacy_shop_key = ?", shopKey, shopKey).First(&legacyApp).Error; err != nil {
		return nil, err
	}
	return &legacyApp, nil
}

// ListActiveProducts 获取上架商品列表。
func (s *ShopService) ListActiveProducts(appID string) ([]models.Product, error) {
	var products []models.Product
	if err := s.db.Where("app_id = ? AND status = ?", appID, models.ProductStatusActive).
		Order("sort_order ASC, created_at DESC").
		Find(&products).Error; err != nil {
		return nil, err
	}
	return products, nil
}

// ListActivePromotions 获取当前有效优惠活动。
func (s *ShopService) ListActivePromotions(appID string, now time.Time) ([]models.Promotion, error) {
	enabled, err := promotionEnabledForApp(s.db, appID)
	if err != nil {
		return nil, err
	}
	if !enabled {
		return []models.Promotion{}, nil
	}
	var promotions []models.Promotion
	if err := s.db.Where("app_id = ? AND status = ? AND (start_at IS NULL OR start_at <= ?) AND (end_at IS NULL OR end_at >= ?)",
		appID, models.PromotionStatusActive, now, now).
		Order("end_at ASC, channel_id ASC").
		Find(&promotions).Error; err != nil {
		return nil, err
	}
	return promotions, nil
}

// QuoteGuestCheckout selects the one public-safe promotion a guest may use.
// Anonymous quotes may include deterministic discount and gift entitlements,
// but never depend on buyer state or coupon redemption input.
func (s *ShopService) QuoteGuestCheckout(product *models.Product, now time.Time) (ShopGuestQuote, error) {
	if product == nil || strings.TrimSpace(product.AppID) == "" || strings.TrimSpace(product.ProductID) == "" {
		return ShopGuestQuote{}, gorm.ErrRecordNotFound
	}
	return quoteGuestCheckout(s.db, *product, now)
}

// QuoteGuestCheckoutWithCode applies one explicitly entered coupon code. The
// automatic public quote remains unchanged when code is empty.
func (s *ShopService) QuoteGuestCheckoutWithCode(product *models.Product, code string, now time.Time) (ShopGuestQuote, error) {
	code = strings.TrimSpace(code)
	if code == "" {
		return s.QuoteGuestCheckout(product, now)
	}
	if product == nil || strings.TrimSpace(product.AppID) == "" || strings.TrimSpace(product.ProductID) == "" {
		return ShopGuestQuote{}, gorm.ErrRecordNotFound
	}
	enabled, err := promotionEnabledForApp(s.db, product.AppID)
	if err != nil {
		return ShopGuestQuote{}, err
	}
	if !enabled {
		return ShopGuestQuote{}, ErrShopPromotionDisabled
	}
	if len([]rune(code)) > 64 {
		return ShopGuestQuote{}, ErrShopPromotionCodeInvalid
	}
	return quoteGuestCheckoutWithCode(s.db, *product, code, now)
}

// promotionEnabledForApp reads the application feature gate used by public
// promotion evaluation. Missing app rows are tolerated for service-level
// tests and legacy callers; public handlers resolve the app before reaching
// this layer and therefore always enforce the persisted value.
func promotionEnabledForApp(db *gorm.DB, appID string) (bool, error) {
	if db == nil || strings.TrimSpace(appID) == "" {
		return true, nil
	}
	var app models.App
	if err := db.Select("app_id", "promotion_enabled").Where(shopAppIDScope, appID).First(&app).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return true, nil
		}
		return false, err
	}
	return app.PromotionEnabled, nil
}

func quoteGuestCheckoutWithCode(db *gorm.DB, product models.Product, code string, now time.Time) (ShopGuestQuote, error) {
	if now.IsZero() {
		now = time.Now().UTC()
	}
	if err := ValidateProductCardContract(ProductCardContractFromProduct(&product)); err != nil {
		return ShopGuestQuote{}, err
	}
	enabled, err := promotionEnabledForApp(db, product.AppID)
	if err != nil {
		return ShopGuestQuote{}, err
	}
	if !enabled {
		return ShopGuestQuote{}, ErrShopPromotionDisabled
	}
	promotion, err := findGuestCouponPromotion(db, product.AppID, code)
	if err != nil {
		return ShopGuestQuote{}, err
	}
	if err := validateGuestCouponPromotion(promotion, product, now); err != nil {
		return ShopGuestQuote{}, err
	}
	return buildGuestCouponQuote(product, promotion, now)
}

func findGuestCouponPromotion(db *gorm.DB, appID, code string) (models.Promotion, error) {
	var promotions []models.Promotion
	if err := db.Where("app_id = ? AND type = ?", appID, models.PromotionTypeCoupon).Find(&promotions).Error; err != nil {
		return models.Promotion{}, err
	}
	for _, promotion := range promotions {
		if strings.EqualFold(strings.TrimSpace(promotion.Code), code) {
			return promotion, nil
		}
	}
	return models.Promotion{}, ErrShopPromotionCodeInvalid
}

func validateGuestCouponPromotion(promotion models.Promotion, product models.Product, now time.Time) error {
	if promotion.Status != models.PromotionStatusActive || (promotion.StartAt != nil && promotion.StartAt.After(now)) || (promotion.EndAt != nil && promotion.EndAt.Before(now)) {
		return ErrShopPromotionUnavailable
	}
	if promotion.MaxUsageTotal > 0 && promotion.UsageCount >= promotion.MaxUsageTotal {
		return ErrShopPromotionTotalUsageLimit
	}
	if promotion.MinPurchase > 0 && product.Price < promotion.MinPurchase {
		return ErrShopPromotionProductNotEligible
	}
	applies, err := promotionAppliesToProduct(promotion, product.ProductID)
	if err != nil {
		return ErrShopPromotionInvalidProductScope
	}
	if !applies {
		return ErrShopPromotionProductNotEligible
	}
	return nil
}

func buildGuestCouponQuote(product models.Product, promotion models.Promotion, now time.Time) (ShopGuestQuote, error) {
	amount := math.Max(0, product.Price-shopPromotionDiscountAmount(product.Price, promotion))
	_, amountMinor, err := payment.CanonicalCreateAmount(&payment.CreatePaymentRequest{Amount: amount, Currency: "CNY"})
	if err != nil {
		return ShopGuestQuote{}, err
	}
	quote := ShopGuestQuote{PromotionID: promotion.ChannelID, PromotionCode: strings.TrimSpace(promotion.Code), Amount: float64(amountMinor) / 100, AmountMinor: amountMinor, Currency: "CNY", ExpiresAt: guestQuoteExpiresAt(now, promotion.EndAt), CheckoutAvailable: amountMinor > 0}
	if !quote.CheckoutAvailable {
		quote.UnavailableCode = "zero_amount_checkout"
	}
	return quote, nil
}

func quoteGuestCheckout(db *gorm.DB, product models.Product, now time.Time) (ShopGuestQuote, error) {
	if now.IsZero() {
		now = time.Now().UTC()
	}
	quote := ShopGuestQuote{
		Amount:            product.Price,
		Currency:          "CNY",
		ExpiresAt:         now.Add(guestShopQuoteTTL),
		CheckoutAvailable: true,
	}
	if err := ValidateProductCardContract(ProductCardContractFromProduct(&product)); err != nil {
		quote.CheckoutAvailable = false
		quote.UnavailableCode = "invalid_product_contract"
		return quote, nil
	}

	_, baseMinor, err := payment.CanonicalCreateAmount(&payment.CreatePaymentRequest{Amount: product.Price, Currency: quote.Currency})
	if err != nil {
		return ShopGuestQuote{}, err
	}
	quote.AmountMinor = baseMinor
	quote.Amount = float64(baseMinor) / 100

	var promotions []models.Promotion
	enabled, err := promotionEnabledForApp(db, product.AppID)
	if err != nil {
		return ShopGuestQuote{}, err
	}
	if !enabled {
		return quote, nil
	}
	if err := db.Where("app_id = ? AND status = ? AND (start_at IS NULL OR start_at <= ?) AND (end_at IS NULL OR end_at >= ?)",
		product.AppID, models.PromotionStatusActive, now, now).
		Find(&promotions).Error; err != nil {
		return ShopGuestQuote{}, err
	}

	for _, promotion := range promotions {
		if !isGuestEligiblePromotion(promotion, product) {
			continue
		}
		amount := math.Max(0, product.Price-shopPromotionDiscountAmount(product.Price, promotion))
		_, amountMinor, err := payment.CanonicalCreateAmount(&payment.CreatePaymentRequest{Amount: amount, Currency: quote.Currency})
		if err != nil {
			return ShopGuestQuote{}, err
		}
		candidate := ShopGuestQuote{
			PromotionID:       promotion.ChannelID,
			Amount:            float64(amountMinor) / 100,
			AmountMinor:       amountMinor,
			Currency:          quote.Currency,
			ExpiresAt:         guestQuoteExpiresAt(now, promotion.EndAt),
			CheckoutAvailable: true,
		}
		if shouldSelectGuestQuote(candidate, quote) {
			quote = candidate
		}
	}

	if quote.AmountMinor <= 0 {
		quote.CheckoutAvailable = false
		quote.UnavailableCode = "zero_amount_checkout"
	}
	return quote, nil
}

func isGuestEligiblePromotion(promotion models.Promotion, product models.Product) bool {
	switch promotion.Type {
	case models.PromotionTypeDiscount, models.PromotionTypeGift, models.PromotionTypeBundle:
	default:
		return false
	}
	if scope := strings.TrimSpace(promotion.ApplyToUsers); scope != "" && scope != "all" {
		return false
	}
	if promotion.MaxUsageUser > 0 || (promotion.MaxUsageTotal > 0 && promotion.UsageCount >= promotion.MaxUsageTotal) {
		return false
	}
	if promotion.MinPurchase > 0 && product.Price < promotion.MinPurchase {
		return false
	}
	applies, err := promotionAppliesToProduct(promotion, product.ProductID)
	if err != nil || !applies {
		return false
	}

	// Keep public quote eligibility identical to the snapshot persisted by the
	// checkout transaction. This rejects incompatible gifts, including every
	// time or points gift applied to an unbind product.
	var quoteOrder models.Order
	discountAmount := shopPromotionDiscountAmount(product.Price, promotion)
	return populatePromotionOrder(&quoteOrder, product, promotion, 1, discountAmount) == nil
}

func guestQuoteExpiresAt(now time.Time, promotionEnd *time.Time) time.Time {
	if promotionEnd != nil && !promotionEnd.IsZero() {
		return promotionEnd.UTC()
	}
	return now.Add(guestShopQuoteTTL)
}

// QuoteGuestCheckoutForQuantity derives a total quote from the server-selected unit quote.
func QuoteGuestCheckoutForQuantity(quote ShopGuestQuote, quantity int) (ShopGuestQuote, error) {
	if quantity < 1 || quote.AmountMinor < 0 {
		return ShopGuestQuote{}, ErrShopProductQuantityInvalid
	}
	if quote.AmountMinor > math.MaxInt64/int64(quantity) {
		return ShopGuestQuote{}, ErrShopProductQuantityInvalid
	}
	quote.AmountMinor *= int64(quantity)
	quote.Amount = float64(quote.AmountMinor) / 100
	return quote, nil
}

func shouldSelectGuestQuote(candidate, current ShopGuestQuote) bool {
	if candidate.AmountMinor != current.AmountMinor {
		return candidate.AmountMinor < current.AmountMinor
	}
	if candidate.PromotionID == "" {
		return false
	}
	if current.PromotionID == "" {
		return true
	}
	if !candidate.ExpiresAt.Equal(current.ExpiresAt) {
		return candidate.ExpiresAt.Before(current.ExpiresAt)
	}
	return candidate.PromotionID < current.PromotionID
}

func guestQuoteMatches(expected, actual ShopGuestQuote, now time.Time) bool {
	if now.IsZero() {
		now = time.Now().UTC()
	}
	return expected.CheckoutAvailable && actual.CheckoutAvailable &&
		expected.ExpiresAt.After(now) && actual.ExpiresAt.After(now) &&
		expected.PromotionID == actual.PromotionID &&
		expected.PromotionCode == actual.PromotionCode &&
		expected.AmountMinor == actual.AmountMinor &&
		expected.Currency == actual.Currency
}

// ListActivePaymentChannels 获取管理员可用支付渠道。
func (s *ShopService) ListActivePaymentChannels(userID string) ([]models.PaymentChannel, error) {
	var channels []models.PaymentChannel
	if err := s.db.Where("user_id = ? AND status = ?", userID, models.PaymentChannelStatusActive).
		Order("sort_order ASC").
		Find(&channels).Error; err != nil {
		return nil, err
	}
	return channels, nil
}

// ListPublicShopPaymentChannels returns only channels the public checkout can
// actually initialize. Keeping this filter beside the order-side validation
// prevents a visible option from failing later as an unsupported provider.
func (s *ShopService) ListPublicShopPaymentChannels(userID string) ([]models.PaymentChannel, error) {
	channels, err := s.ListActivePaymentChannels(userID)
	if err != nil {
		return nil, err
	}
	filtered := make([]models.PaymentChannel, 0, len(channels))
	for _, channel := range channels {
		if isPublicShopPaymentChannel(channel) {
			filtered = append(filtered, channel)
		}
	}
	return filtered, nil
}

// ListApplicablePublicShopPaymentChannels filters public channels against the
// server quote and the currently reserved/settled channel limits. Checkout
// repeats the same checks transactionally before committing an order.
func (s *ShopService) ListApplicablePublicShopPaymentChannels(userID string, amountMinor int64) ([]models.PaymentChannel, error) {
	channels, err := s.ListPublicShopPaymentChannels(userID)
	if err != nil {
		return nil, err
	}
	limitService := NewPaymentLimitService(DefaultPaymentLimitConfig, s.db)
	now := time.Now()
	filtered := make([]models.PaymentChannel, 0, len(channels))
	for index := range channels {
		channel := &channels[index]
		err := limitService.checkCheckoutAvailability(channel, NewAmountFromFen(amountMinor), now)
		if err == nil {
			filtered = append(filtered, *channel)
			continue
		}
		if isPublicChannelUnavailableForAmount(err) {
			continue
		}
		return nil, err
	}
	return filtered, nil
}

func isPublicChannelUnavailableForAmount(err error) bool {
	return errors.Is(err, ErrAmountTooSmall) ||
		errors.Is(err, ErrAmountTooLarge) ||
		errors.Is(err, ErrDailyLimitExceeded) ||
		errors.Is(err, ErrChannelLimitExceeded) ||
		errors.Is(err, ErrPlatformLimitExceeded) ||
		errors.Is(err, ErrPaymentChannelMissing) ||
		errors.Is(err, ErrPaymentChannelReconciliationPending) ||
		errors.Is(err, ErrPaymentChannelInvalid) ||
		errors.Is(err, ErrPaymentAmountInvalid)
}

// GetActiveProduct 获取上架商品。
func (s *ShopService) GetActiveProduct(productID, appID string) (*models.Product, error) {
	var product models.Product
	if err := s.db.Where(shopActiveProductScope,
		productID, appID, models.ProductStatusActive).First(&product).Error; err != nil {
		return nil, err
	}
	return &product, nil
}

// GetActivePromotion 获取可用优惠活动。
func (s *ShopService) GetActivePromotion(channelID, appID string) (*models.Promotion, error) {
	var promotion models.Promotion
	if err := s.db.Where("channel_id = ? AND app_id = ? AND status = ?",
		channelID, appID, models.PromotionStatusActive).First(&promotion).Error; err != nil {
		return nil, err
	}
	return &promotion, nil
}

// GetActivePaymentChannel 获取可用支付渠道。
func (s *ShopService) GetActivePaymentChannel(channelID, userID string) (*models.PaymentChannel, error) {
	var channel models.PaymentChannel
	if err := s.db.Where("id = ? AND user_id = ? AND status = ?",
		channelID, userID, models.PaymentChannelStatusActive).First(&channel).Error; err != nil {
		return nil, err
	}
	return &channel, nil
}

// GetPublicShopPaymentChannel applies the exact same availability rules used
// by the public channel list before a reservation can be created.
func (s *ShopService) GetPublicShopPaymentChannel(channelID, userID string) (*models.PaymentChannel, error) {
	channel, err := s.GetActivePaymentChannel(channelID, userID)
	if err != nil || !isPublicShopPaymentChannel(*channel) {
		return nil, gorm.ErrRecordNotFound
	}
	return channel, nil
}

func isPublicShopPaymentChannel(channel models.PaymentChannel) bool {
	health := strings.TrimSpace(strings.ToLower(channel.HealthStatus))
	if health != "" && health != "healthy" {
		return false
	}
	switch strings.TrimSpace(strings.ToLower(channel.Code)) {
	case "alipay", "wxpay", "wechat":
		return true
	default:
		return false
	}
}

// CreateOrder 创建商城订单。
func (s *ShopService) CreateOrder(order *models.Order) error {
	if err := PrepareOrderCardContract(order); err != nil {
		return err
	}
	if err := createOrderWithRetry(s.db, order); err != nil {
		return err
	}
	NewOrderService(s.db).ClearOrderStatsCache(order.AppID)
	return nil
}

// CreateOrderAndReserveProduct 在同一事务内预占商品库存并创建商城订单。
func (s *ShopService) CreateOrderAndReserveProduct(order *models.Order, product *models.Product, paymentChannels ...*models.PaymentChannel) error {
	return s.createOrderAndReserveProduct(order, product, nil, nil, paymentChannels...)
}

// CreateGuestOrderAndReserveProduct creates an order only when the quote seen
// by the guest still matches the locked product and promotion state.
func (s *ShopService) CreateGuestOrderAndReserveProduct(ctx context.Context, order *models.Order, product *models.Product, quote ShopGuestQuote, access ShopOrderAccessInput, now time.Time, paymentChannels ...*models.PaymentChannel) error {
	if !quote.CheckoutAvailable {
		return ErrShopQuoteChanged
	}
	if quote.PromotionID == "" {
		return s.createOrderAndReserveProduct(order, product, &quote, guestAccessAfterCreate(ctx, order, access), paymentChannels...)
	}
	return s.createOrderAndReserveProductWithPromotion(order, quote.PromotionID, now, &quote, guestAccessAfterCreate(ctx, order, access), paymentChannels...)
}

func guestAccessAfterCreate(ctx context.Context, order *models.Order, access ShopOrderAccessInput) func(*gorm.DB) error {
	return func(tx *gorm.DB) error {
		access.OrderID = order.OrderID
		access.AppID = order.AppID
		_, err := NewShopOrderSecurityService(tx).CreateOrderAccessContext(ctx, access)
		return err
	}
}

func (s *ShopService) createOrderAndReserveProduct(order *models.Order, product *models.Product, expectedQuote *ShopGuestQuote, afterCreate func(*gorm.DB) error, paymentChannels ...*models.PaymentChannel) error {
	if order == nil {
		return gorm.ErrRecordNotFound
	}
	if product == nil {
		return gorm.ErrRecordNotFound
	}
	if err := ValidateProductCardContract(ProductCardContractFromProduct(product)); err != nil {
		return err
	}
	quantity, err := validateShopOrderQuantity(order.Quantity, product.MaxQuantityPerOrder)
	if err != nil {
		return err
	}
	order.Quantity = float64(quantity)
	reservedProduct := *product
	selectedChannel := selectedPaymentChannel(paymentChannels)

	if err := s.reserveProductCheckout(order, product, &reservedProduct, quantity, selectedChannel, expectedQuote, afterCreate); err != nil {
		return err
	}
	product.Sold = reservedProduct.Sold
	NewOrderService(s.db).ClearOrderStatsCache(order.AppID)
	invalidateScopedProductListCache()
	return nil
}

func (s *ShopService) reserveProductCheckout(order *models.Order, product, reservedProduct *models.Product, quantity int, selectedChannel *models.PaymentChannel, expectedQuote *ShopGuestQuote, afterCreate func(*gorm.DB) error) error {
	return s.db.Transaction(func(tx *gorm.DB) error {
		currentProduct, validatedChannel, err := s.prepareProductCheckout(tx, order, product, selectedChannel, expectedQuote)
		if err != nil {
			return err
		}
		*reservedProduct = currentProduct
		return s.persistProductCheckoutReservation(tx, order, reservedProduct, &currentProduct, quantity, validatedChannel, afterCreate)
	})
}

func (s *ShopService) prepareProductCheckout(tx *gorm.DB, order *models.Order, product *models.Product, selectedChannel *models.PaymentChannel, expectedQuote *ShopGuestQuote) (models.Product, *models.PaymentChannel, error) {
	if err := lockGuestCheckoutApp(tx, order, expectedQuote != nil, expectedQuote != nil && expectedQuote.PromotionID != ""); err != nil {
		return models.Product{}, nil, err
	}
	var currentProduct models.Product
	if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
		Where(shopActiveProductScope, product.ProductID, order.AppID, models.ProductStatusActive).
		First(&currentProduct).Error; err != nil {
		return models.Product{}, nil, err
	}
	if err := ValidateProductCardContract(ProductCardContractFromProduct(&currentProduct)); err != nil {
		return models.Product{}, nil, err
	}
	if _, err := validateShopOrderQuantity(order.Quantity, currentProduct.MaxQuantityPerOrder); err != nil {
		return models.Product{}, nil, err
	}
	if expectedQuote != nil {
		checkoutNow := time.Now().UTC()
		actualQuote, err := quoteGuestCheckout(tx, currentProduct, checkoutNow)
		if expectedQuote.PromotionCode != "" {
			actualQuote, err = quoteGuestCheckoutWithCode(tx, currentProduct, expectedQuote.PromotionCode, checkoutNow)
		}
		if err != nil {
			return models.Product{}, nil, err
		}
		actualQuote, err = QuoteGuestCheckoutForQuantity(actualQuote, int(order.Quantity))
		if err != nil {
			return models.Product{}, nil, err
		}
		if !guestQuoteMatches(*expectedQuote, actualQuote, checkoutNow) {
			return models.Product{}, nil, ErrShopQuoteChanged
		}
		order.TotalAmount = actualQuote.Amount
		order.TotalAmountMinor = actualQuote.AmountMinor
		order.Currency = actualQuote.Currency
	}
	applyProductCardSnapshotToOrder(order, &currentProduct)
	validatedChannel, err := s.prepareCheckoutPaymentChannel(tx, order, selectedChannel, expectedQuote != nil)
	if err != nil {
		return models.Product{}, nil, err
	}
	return currentProduct, validatedChannel, nil
}

func (s *ShopService) persistProductCheckoutReservation(tx *gorm.DB, order *models.Order, reservedProduct, currentProduct *models.Product, quantity int, selectedChannel *models.PaymentChannel, afterCreate func(*gorm.DB) error) error {
	// The conditional stock update serializes checkout attempts for this product
	// before the order creation is evaluated.
	if err := reserveProductStock(tx, reservedProduct, quantity); err != nil {
		return err
	}
	if err := createOrderWithRetry(tx, order); err != nil {
		return err
	}
	if afterCreate != nil {
		if err := afterCreate(tx); err != nil {
			return err
		}
	}
	return s.reserveCheckoutPaymentLimit(tx, order, selectedChannel)
}

func (s *ShopService) prepareCheckoutPaymentChannel(tx *gorm.DB, order *models.Order, requested *models.PaymentChannel, requirePublic bool) (*models.PaymentChannel, error) {
	if requested == nil {
		return nil, nil
	}
	return s.validateCheckoutPaymentChannel(tx, order, requested, requirePublic)
}

func (s *ShopService) reserveCheckoutPaymentLimit(tx *gorm.DB, order *models.Order, selectedChannel *models.PaymentChannel) error {
	if selectedChannel == nil {
		return nil
	}
	return NewPaymentLimitService(DefaultPaymentLimitConfig, s.db).ReserveCheckout(tx, order, selectedChannel, time.Now())
}

// CreateOrderAndReserveProductWithPromotion validates the requested promotion
// before the promotional checkout flow reserves stock and creates an order.
func (s *ShopService) CreateOrderAndReserveProductWithPromotion(order *models.Order, promotionID string, now time.Time, paymentChannels ...*models.PaymentChannel) error {
	return s.createOrderAndReserveProductWithPromotion(order, promotionID, now, nil, nil, paymentChannels...)
}

func (s *ShopService) createOrderAndReserveProductWithPromotion(order *models.Order, promotionID string, now time.Time, expectedQuote *ShopGuestQuote, afterCreate func(*gorm.DB) error, paymentChannels ...*models.PaymentChannel) error {
	if order == nil {
		return gorm.ErrRecordNotFound
	}
	order.Username = strings.TrimSpace(order.Username)

	if err := s.retryPromotionCheckout(order, promotionID, now, expectedQuote, afterCreate, paymentChannels); err != nil {
		return err
	}
	NewOrderService(s.db).ClearOrderStatsCache(order.AppID)
	invalidateScopedProductListCache()
	return nil
}

func (s *ShopService) retryPromotionCheckout(order *models.Order, promotionID string, now time.Time, expectedQuote *ShopGuestQuote, afterCreate func(*gorm.DB) error, paymentChannels []*models.PaymentChannel) error {
	var err error
	for attempt := 0; attempt < promotionCheckoutTransactionAttempts; attempt++ {
		err = s.reservePromotionCheckout(order, promotionID, now, expectedQuote, afterCreate, paymentChannels)
		if err == nil || !isShopSQLiteLockError(err) || attempt == promotionCheckoutTransactionAttempts-1 {
			break
		}
		time.Sleep(time.Duration(attempt+1) * time.Millisecond)
	}
	return err
}

func (s *ShopService) reservePromotionCheckout(order *models.Order, promotionID string, now time.Time, expectedQuote *ShopGuestQuote, afterCreate func(*gorm.DB) error, paymentChannels []*models.PaymentChannel) error {
	return s.db.Transaction(func(tx *gorm.DB) error {
		return s.reservePromotionCheckoutInTransaction(tx, order, promotionID, now, expectedQuote, afterCreate, paymentChannels)
	})
}

func (s *ShopService) reservePromotionCheckoutInTransaction(tx *gorm.DB, order *models.Order, promotionID string, now time.Time, expectedQuote *ShopGuestQuote, afterCreate func(*gorm.DB) error, paymentChannels []*models.PaymentChannel) error {
	selectedChannel, product, promotion, err := s.preparePromotionCheckout(tx, order, promotionID, now, expectedQuote, paymentChannels)
	if err != nil {
		return err
	}
	quantity := normalizeOrderQuantity(order.Quantity)
	if err := reservePromotionProduct(tx, order, &product, quantity); err != nil {
		return err
	}
	discountAmount, err := reservePromotionUsage(tx, order, product.Price, promotion, now)
	if err != nil {
		return err
	}
	if err := populatePromotionOrder(order, product, promotion, quantity, discountAmount); err != nil {
		return err
	}
	if expectedQuote != nil {
		order.TotalAmount = expectedQuote.Amount
		order.TotalAmountMinor = expectedQuote.AmountMinor
		order.Currency = expectedQuote.Currency
	}
	if err := s.createPromotionOrder(tx, order, selectedChannel, now, afterCreate); err != nil {
		return err
	}
	return createPromotionUsage(tx, order, promotion, order.DiscountAmount)
}

func (s *ShopService) preparePromotionCheckout(tx *gorm.DB, order *models.Order, promotionID string, now time.Time, expectedQuote *ShopGuestQuote, paymentChannels []*models.PaymentChannel) (*models.PaymentChannel, models.Product, models.Promotion, error) {
	if err := lockGuestCheckoutApp(tx, order, expectedQuote != nil, expectedQuote != nil); err != nil {
		return nil, models.Product{}, models.Promotion{}, err
	}
	selectedChannel, err := s.preparePromotionCheckoutChannel(tx, order, paymentChannels, expectedQuote != nil)
	if err != nil {
		return nil, models.Product{}, models.Promotion{}, err
	}
	product, promotion, err := loadPromotionCheckoutContext(tx, order, promotionID, now)
	if err != nil {
		return nil, models.Product{}, models.Promotion{}, err
	}
	if err := ValidateProductCardContract(ProductCardContractFromProduct(&product)); err != nil {
		return nil, models.Product{}, models.Promotion{}, err
	}
	if _, err := validateShopOrderQuantity(order.Quantity, product.MaxQuantityPerOrder); err != nil {
		return nil, models.Product{}, models.Promotion{}, err
	}
	if expectedQuote != nil {
		actualQuote, err := quoteGuestCheckout(tx, product, now)
		if expectedQuote.PromotionCode != "" {
			actualQuote, err = quoteGuestCheckoutWithCode(tx, product, expectedQuote.PromotionCode, now)
		}
		if err != nil {
			return nil, models.Product{}, models.Promotion{}, err
		}
		actualQuote, err = QuoteGuestCheckoutForQuantity(actualQuote, normalizeOrderQuantity(order.Quantity))
		if err != nil {
			return nil, models.Product{}, models.Promotion{}, err
		}
		if !guestQuoteMatches(*expectedQuote, actualQuote, now) {
			return nil, models.Product{}, models.Promotion{}, ErrShopQuoteChanged
		}
	}
	return selectedChannel, product, promotion, nil
}

func lockGuestCheckoutApp(tx *gorm.DB, order *models.Order, required, requirePromotionEnabled bool) error {
	if !required {
		return nil
	}
	if tx == nil || order == nil || strings.TrimSpace(order.AppID) == "" {
		return ErrShopAppUnavailable
	}
	var app models.App
	err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
		Select("app_id", "status", "market_enabled", "promotion_enabled", "lifecycle_state", "lifecycle_fence").
		Where(shopAppIDScope, order.AppID).
		First(&app).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return ErrShopAppUnavailable
		}
		return err
	}
	if app.Status != "active" || !app.MarketEnabled || app.LifecycleState != "active" {
		return ErrShopAppUnavailable
	}
	if requirePromotionEnabled && !app.PromotionEnabled {
		return ErrShopPromotionDisabled
	}
	order.LifecycleFence = app.LifecycleFence
	return nil
}

func (s *ShopService) preparePromotionCheckoutChannel(tx *gorm.DB, order *models.Order, paymentChannels []*models.PaymentChannel, requirePublic bool) (*models.PaymentChannel, error) {
	requested := selectedPaymentChannel(paymentChannels)
	if requested == nil {
		return nil, nil
	}
	return s.validateCheckoutPaymentChannel(tx, order, requested, requirePublic)
}

func reservePromotionProduct(tx *gorm.DB, order *models.Order, product *models.Product, quantity int) error {
	return reserveProductStock(tx, product, quantity)
}

func reservePromotionUsage(tx *gorm.DB, order *models.Order, productPrice float64, promotion models.Promotion, now time.Time) (float64, error) {
	discountAmount := shopPromotionDiscountAmount(productPrice, promotion)
	quantity := normalizeOrderQuantity(order.Quantity)
	totalDiscount := discountAmount * float64(quantity)
	usageResult := tx.Model(&models.Promotion{}).
		Where("channel_id = ? AND app_id = ? AND status = ? AND (start_at IS NULL OR start_at <= ?) AND (end_at IS NULL OR end_at >= ?) AND (max_usage_total = 0 OR usage_count < max_usage_total)",
			promotion.ChannelID, order.AppID, models.PromotionStatusActive, now, now).
		Updates(map[string]interface{}{
			"usage_count":  gorm.Expr("usage_count + ?", 1),
			"total_saving": gorm.Expr("total_saving + ?", totalDiscount),
		})
	if usageResult.Error != nil {
		return 0, usageResult.Error
	}
	if usageResult.RowsAffected == 0 {
		return 0, ErrShopPromotionTotalUsageLimit
	}
	if err := checkPromotionBuyerUsageLimit(tx, order, promotion); err != nil {
		return 0, err
	}
	return discountAmount, nil
}

func checkPromotionBuyerUsageLimit(tx *gorm.DB, order *models.Order, promotion models.Promotion) error {
	if promotion.MaxUsageUser <= 0 {
		return nil
	}
	var buyerUsageCount int64
	if err := tx.Model(&models.PromotionUsage{}).
		Where("promotion_id = ? AND buyer_key = ? AND status IN ?", promotion.ChannelID, order.Username,
			[]string{models.PromotionUsageStatusReserved, models.PromotionUsageStatusConsumed}).
		Count(&buyerUsageCount).Error; err != nil {
		return err
	}
	if buyerUsageCount >= int64(promotion.MaxUsageUser) {
		return ErrShopPromotionBuyerUsageLimit
	}
	return nil
}

func populatePromotionOrder(order *models.Order, product models.Product, promotion models.Promotion, quantity int, discountAmount float64) error {
	if quantity < 1 {
		quantity = 1
	}
	applyProductCardSnapshotToOrder(order, &product)
	order.Quantity = float64(quantity)
	order.UnitPrice = product.Price
	order.DiscountAmount = discountAmount * float64(quantity)
	order.TotalAmount = math.Max(0, product.Price-discountAmount) * float64(quantity)
	order.TimeValue = (product.TimeValue + promotion.GiftTime) * quantity
	order.PointsValue = (product.PointsValue + promotion.GiftPoints) * quantity
	return ValidateProductCardContract(ProductCardContractFromOrder(order))
}

func applyProductCardSnapshotToOrder(order *models.Order, product *models.Product) {
	order.ProductID = product.ProductID
	order.ProductName = product.Name
	order.ProductType = product.Type
	order.TimeValue = product.TimeValue
	order.PointsValue = product.PointsValue
	order.IsPermanent = product.IsPermanent
	order.IsUnlimitedPoints = product.IsUnlimitedPoints
	order.CardUsageType = product.CardUsageType
	order.UnbindQuota = product.UnbindQuota
}

func (s *ShopService) createPromotionOrder(tx *gorm.DB, order *models.Order, selectedChannel *models.PaymentChannel, now time.Time, afterCreate func(*gorm.DB) error) error {
	if err := createOrderWithRetry(tx, order); err != nil {
		return err
	}
	if afterCreate != nil {
		if err := afterCreate(tx); err != nil {
			return err
		}
	}
	if selectedChannel == nil {
		return nil
	}
	return NewPaymentLimitService(DefaultPaymentLimitConfig, s.db).ReserveCheckout(tx, order, selectedChannel, now)
}

func createPromotionUsage(tx *gorm.DB, order *models.Order, promotion models.Promotion, discountAmount float64) error {
	return tx.Create(&models.PromotionUsage{
		PromotionID:    promotion.ChannelID,
		AppID:          order.AppID,
		OrderID:        order.OrderID,
		BuyerKey:       order.Username,
		DiscountAmount: discountAmount,
		GiftTime:       promotion.GiftTime,
		GiftPoints:     promotion.GiftPoints,
		Status:         models.PromotionUsageStatusReserved,
	}).Error
}

// QuotePromotionCheckout returns the final amount after validating the
// promotion's non-reservation conditions. The checkout transaction repeats
// this validation before it reserves stock and promotion capacity.
func (s *ShopService) QuotePromotionCheckout(order *models.Order, promotionID string, now time.Time) (float64, error) {
	if order == nil {
		return 0, gorm.ErrRecordNotFound
	}
	quote := *order
	quote.Username = strings.TrimSpace(quote.Username)
	product, promotion, err := loadPromotionCheckoutContext(s.db, &quote, promotionID, now)
	if err != nil {
		return 0, err
	}
	if err := ValidateProductCardContract(ProductCardContractFromProduct(&product)); err != nil {
		return 0, err
	}

	// Validate the same gift-adjusted snapshot that checkout will persist. A
	// promotion gift must not turn a valid product into an impossible card
	// contract (for example, adding time to an unbind card).
	discountAmount := shopPromotionDiscountAmount(product.Price, promotion)
	if err := populatePromotionOrder(&quote, product, promotion, normalizeOrderQuantity(quote.Quantity), discountAmount); err != nil {
		return 0, err
	}
	return quote.TotalAmount, nil
}

func loadPromotionCheckoutContext(db *gorm.DB, order *models.Order, promotionID string, now time.Time) (models.Product, models.Promotion, error) {
	var product models.Product
	if err := db.Where(shopActiveProductScope, order.ProductID, order.AppID, models.ProductStatusActive).
		First(&product).Error; err != nil {
		return models.Product{}, models.Promotion{}, err
	}

	var promotion models.Promotion
	if err := db.Where("channel_id = ? AND app_id = ? AND status = ?", promotionID, order.AppID, models.PromotionStatusActive).
		First(&promotion).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return models.Product{}, models.Promotion{}, ErrShopPromotionUnavailable
		}
		return models.Product{}, models.Promotion{}, err
	}
	applies, err := promotionAppliesToProduct(promotion, product.ProductID)
	if err != nil {
		return models.Product{}, models.Promotion{}, err
	}
	if !applies {
		return models.Product{}, models.Promotion{}, ErrShopPromotionProductNotEligible
	}
	if err := validatePromotionBuyerScope(db, promotion, order); err != nil {
		return models.Product{}, models.Promotion{}, err
	}
	if promotion.StartAt != nil && promotion.StartAt.After(now) {
		return models.Product{}, models.Promotion{}, ErrShopPromotionUsageLimit
	}
	if promotion.EndAt != nil && promotion.EndAt.Before(now) {
		return models.Product{}, models.Promotion{}, ErrShopPromotionUsageLimit
	}
	if promotion.MinPurchase > 0 && product.Price < promotion.MinPurchase {
		return models.Product{}, models.Promotion{}, ErrShopPromotionUsageLimit
	}
	if promotion.MaxUsageUser > 0 && order.Username == "" {
		return models.Product{}, models.Promotion{}, ErrShopPromotionBuyerRequired
	}
	return product, promotion, nil
}

func shopPromotionDiscountAmount(totalAmount float64, promotion models.Promotion) float64 {
	var discountAmount float64
	switch promotion.DiscountType {
	case "percent":
		discountAmount = totalAmount * promotion.DiscountValue / 100
	case "fixed":
		discountAmount = promotion.DiscountValue
	}
	return math.Max(0, math.Min(discountAmount, totalAmount))
}

func isShopSQLiteLockError(err error) bool {
	if err == nil {
		return false
	}
	message := strings.ToLower(err.Error())
	return strings.Contains(message, "database is locked") ||
		strings.Contains(message, "database table is locked") ||
		strings.Contains(message, "database is busy") ||
		strings.Contains(message, "database is deadlocked")
}

func validatePromotionBuyerScope(tx *gorm.DB, promotion models.Promotion, order *models.Order) error {
	switch strings.TrimSpace(promotion.ApplyToUsers) {
	case "", "all":
		return nil
	case "vip":
		if order.Username == "" {
			return ErrShopPromotionBuyerRequired
		}

		var vipUserCount int64
		if err := tx.Model(&models.LicenseUser{}).
			Where("app_id = ? AND username = ? AND vip_level > 0", order.AppID, order.Username).
			Count(&vipUserCount).Error; err != nil {
			return err
		}
		if vipUserCount == 0 {
			return ErrShopPromotionUserNotEligible
		}
		return nil
	case "new":
		if order.Username == "" {
			return ErrShopPromotionBuyerRequired
		}

		paidStatuses := append([]string{}, GetPaidStatuses()...)
		paidStatuses = append(paidStatuses, models.OrderStatusRefundFailed)
		var paidOrderCount int64
		if err := tx.Model(&models.Order{}).
			Where("app_id = ? AND username = ? AND source = ? AND status IN ?", order.AppID, order.Username, "shop", paidStatuses).
			Count(&paidOrderCount).Error; err != nil {
			return err
		}
		if paidOrderCount > 0 {
			return ErrShopPromotionUserNotEligible
		}
		return nil
	default:
		return ErrShopPromotionInvalidUserScope
	}
}

func promotionAppliesToProduct(promotion models.Promotion, productID string) (bool, error) {
	scope := strings.TrimSpace(promotion.ApplyToProducts)
	if scope == "" || scope == "all" {
		return true, nil
	}

	var productIDs []string
	if err := json.Unmarshal([]byte(scope), &productIDs); err != nil {
		return false, ErrShopPromotionInvalidProductScope
	}
	if productIDs == nil {
		return false, ErrShopPromotionInvalidProductScope
	}
	for _, candidate := range productIDs {
		if candidate == productID {
			return true, nil
		}
	}
	return false, nil
}

// IncrementProductSold 递增商品销量。
func (s *ShopService) IncrementProductSold(product *models.Product) error {
	if err := reserveProductStock(s.db, product, 1); err != nil {
		return err
	}
	invalidateScopedProductListCache()
	return nil
}

// ReleaseReservedProductStock 释放已预占但未完成支付的商品库存。
func (s *ShopService) ReleaseReservedProductStock(product *models.Product, quantity int) error {
	if err := releaseReservedProductStock(s.db, product, quantity); err != nil {
		return err
	}
	invalidateScopedProductListCache()
	return nil
}

// CancelPendingOrderAndReleaseReservations cancels a still-pending shop order
// and releases its product and promotion reservations in one transaction.
func (s *ShopService) CancelPendingOrderAndReleaseReservations(order *models.Order) error {
	return s.cancelPendingOrderAndReleaseReservations(order, "")
}

// CancelPendingOrderAndReleaseReservationsWithReason records the trusted
// cancellation reason required by the late-payment guard before releasing
// stock, promotion and payment-limit reservations.
func (s *ShopService) CancelPendingOrderAndReleaseReservationsWithReason(order *models.Order, reason string) error {
	return s.cancelPendingOrderAndReleaseReservations(order, reason)
}

func (s *ShopService) cancelPendingOrderAndReleaseReservations(order *models.Order, reason string) error {
	if order == nil || order.OrderID == "" {
		return gorm.ErrRecordNotFound
	}

	normalizedReason := strings.TrimSpace(reason)
	cancelled := false
	cancelledAppID := order.AppID
	err := s.db.Transaction(func(tx *gorm.DB) error {
		now := time.Now()
		var err error
		cancelled, err = s.cancelPendingOrder(tx, order, normalizedReason, now)
		if err != nil || !cancelled {
			return err
		}

		// The caller may have loaded a stale or partial order. Re-read the row
		// after the conditional cancellation so every release uses durable facts.
		var cancelledOrder models.Order
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
			Where(shopOrderStatusPredicate, order.OrderID, models.OrderStatusCancelled).
			First(&cancelledOrder).Error; err != nil {
			return err
		}
		cancelledAppID = cancelledOrder.AppID
		return s.releaseCancelledOrderReservations(tx, &cancelledOrder, now)
	})
	if err != nil {
		return err
	}
	if cancelled {
		applyCancelledOrderState(order, normalizedReason)
		NewOrderService(s.db).ClearOrderStatsCache(cancelledAppID)
		invalidateScopedProductListCache()
	}
	return nil
}

func (s *ShopService) cancelPendingOrder(tx *gorm.DB, order *models.Order, reason string, now time.Time) (bool, error) {
	result := tx.Model(&models.Order{}).
		Where(shopOrderStatusPredicate, order.OrderID, models.OrderStatusPending).
		Updates(pendingOrderCancellationUpdates(reason, now))
	if result.Error != nil {
		return false, result.Error
	}
	return result.RowsAffected > 0, nil
}

func pendingOrderCancellationUpdates(reason string, now time.Time) map[string]interface{} {
	updates := map[string]interface{}{
		"status":       models.OrderStatusCancelled,
		"cancelled_at": now,
	}
	if reason == "" {
		return updates
	}
	updates["cancel_reason"] = reason
	if reason == "payment_init_failed" {
		updates["payment_init_status"] = "failed"
		updates["payment_next_check_at"] = nil
	}
	return updates
}

func (s *ShopService) releaseCancelledOrderReservations(tx *gorm.DB, order *models.Order, now time.Time) error {
	if order.Source == "shop" {
		if _, err := NewPaymentLimitService(DefaultPaymentLimitConfig, s.db).ReleaseReservation(tx, order, now); err != nil {
			return err
		}
	}
	if err := releaseCancelledProductStock(tx, order); err != nil {
		return err
	}
	return releasePromotionUsageReservation(tx, order, now)
}

func releaseCancelledProductStock(tx *gorm.DB, order *models.Order) error {
	if order.ProductID == "" {
		return nil
	}
	quantity := normalizeOrderQuantity(order.Quantity)
	result := tx.Model(&models.Product{}).
		Where("product_id = ? AND app_id = ? AND sold >= ?", order.ProductID, order.AppID, quantity).
		UpdateColumn("sold", gorm.Expr("sold - ?", quantity))
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		return ErrShopProductSoldOut
	}
	return nil
}

func applyCancelledOrderState(order *models.Order, reason string) {
	order.Status = models.OrderStatusCancelled
	if reason == "" {
		return
	}
	order.CancelReason = reason
	if reason == "payment_init_failed" {
		order.PaymentInitStatus = "failed"
	}
}

func selectedPaymentChannel(channels []*models.PaymentChannel) *models.PaymentChannel {
	if len(channels) == 0 {
		return nil
	}
	return channels[0]
}

func (s *ShopService) validateCheckoutPaymentChannel(tx *gorm.DB, order *models.Order, requested *models.PaymentChannel, requirePublic bool) (*models.PaymentChannel, error) {
	if order == nil || requested == nil || strings.TrimSpace(requested.ID) == "" {
		return nil, ErrPaymentChannelMissing
	}
	var app models.App
	if err := tx.Select("user_id").Where(shopAppIDScope, order.AppID).First(&app).Error; err != nil {
		return nil, ErrPaymentChannelMissing
	}
	var channel models.PaymentChannel
	if err := tx.Where("id = ? AND user_id = ? AND status = ?", requested.ID, app.UserID, models.PaymentChannelStatusActive).
		First(&channel).Error; err != nil {
		return nil, ErrPaymentChannelMissing
	}
	if requirePublic && !isPublicShopPaymentChannel(channel) {
		return nil, ErrPaymentChannelMissing
	}
	channelID := channel.ID
	order.PaymentChannelID = &channelID
	order.PaymentMethod = channel.Code
	return &channel, nil
}

func releasePromotionUsageReservation(tx *gorm.DB, order *models.Order, now time.Time) error {
	var usage models.PromotionUsage
	err := tx.Where(shopOrderStatusPredicate, order.OrderID, models.PromotionUsageStatusReserved).
		First(&usage).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil
	}
	if err != nil {
		return err
	}

	result := tx.Model(&models.PromotionUsage{}).
		Where("usage_id = ? AND status = ?", usage.UsageID, models.PromotionUsageStatusReserved).
		Updates(map[string]interface{}{
			"status":      models.PromotionUsageStatusReleased,
			"released_at": now,
		})
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		return nil
	}

	return tx.Model(&models.Promotion{}).
		Where("channel_id = ? AND app_id = ?", usage.PromotionID, usage.AppID).
		Updates(map[string]interface{}{
			"usage_count":  gorm.Expr("CASE WHEN usage_count > 0 THEN usage_count - 1 ELSE 0 END"),
			"total_saving": gorm.Expr("CASE WHEN total_saving >= ? THEN total_saving - ? ELSE 0 END", usage.DiscountAmount, usage.DiscountAmount),
		}).Error
}

func consumePromotionUsageReservation(tx *gorm.DB, order *models.Order, now time.Time) error {
	return tx.Model(&models.PromotionUsage{}).
		Where(shopOrderStatusPredicate, order.OrderID, models.PromotionUsageStatusReserved).
		Updates(map[string]interface{}{
			"status":      models.PromotionUsageStatusConsumed,
			"consumed_at": now,
		}).Error
}

func reserveProductStock(db *gorm.DB, product *models.Product, quantity int) error {
	if product == nil {
		return gorm.ErrRecordNotFound
	}
	if quantity <= 0 {
		quantity = 1
	}
	result := db.Model(&models.Product{}).
		Where("product_id = ? AND app_id = ? AND status = ? AND (stock <= 0 OR sold + ? <= stock)",
			product.ProductID, product.AppID, models.ProductStatusActive, quantity).
		UpdateColumn("sold", gorm.Expr("sold + ?", quantity))
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		return ErrShopProductSoldOut
	}
	product.Sold += quantity
	return nil
}

func releaseReservedProductStock(db *gorm.DB, product *models.Product, quantity int) error {
	if product == nil {
		return gorm.ErrRecordNotFound
	}
	if quantity <= 0 {
		quantity = 1
	}
	result := db.Model(&models.Product{}).
		Where("product_id = ? AND app_id = ? AND sold >= ?", product.ProductID, product.AppID, quantity).
		UpdateColumn("sold", gorm.Expr("sold - ?", quantity))
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		return ErrShopProductSoldOut
	}
	product.Sold -= quantity
	return nil
}

func normalizeOrderQuantity(quantity float64) int {
	return int(quantity)
}

func validateShopOrderQuantity(quantity float64, maxQuantity int) (int, error) {
	if math.IsNaN(quantity) || math.IsInf(quantity, 0) || quantity < 1 || math.Trunc(quantity) != quantity {
		return 0, ErrShopProductQuantityInvalid
	}
	if maxQuantity < 1 {
		maxQuantity = 1
	}
	if quantity > float64(maxQuantity) {
		return 0, ErrShopProductQuantityInvalid
	}
	return int(quantity), nil
}

// GetOrderByNo 按订单号读取订单。
func (s *ShopService) GetOrderByNo(orderNo string) (*models.Order, error) {
	var order models.Order
	if err := s.db.Where("order_no = ?", orderNo).First(&order).Error; err != nil {
		return nil, err
	}
	return &order, nil
}

func createOrderWithRetry(db *gorm.DB, order *models.Order) error {
	pinnedManagedOrderNo := order.OrderNo != "" && isManagedShopOrder(order)
	for attempt := 0; attempt < createOrderMaxAttempts; attempt++ {
		if order.OrderNo == "" {
			order.OrderNo = generateOrderNo()
		}
		err := db.Create(order).Error
		if err == nil {
			return nil
		}
		if !isDuplicateOrderNoError(err) {
			return err
		}
		if pinnedManagedOrderNo {
			return fmt.Errorf("%w: %v", ErrShopOrderNoConflict, err)
		}
		order.OrderID = ""
		order.OrderNo = ""
	}
	return gorm.ErrDuplicatedKey
}

func isDuplicateOrderNoError(err error) bool {
	if err == nil {
		return false
	}
	if errors.Is(err, gorm.ErrDuplicatedKey) {
		return true
	}
	errText := strings.ToLower(err.Error())
	return strings.Contains(errText, "orders.order_no") ||
		strings.Contains(errText, "idx_orders_order_no") ||
		strings.Contains(errText, "unique constraint failed") ||
		strings.Contains(errText, "duplicate") ||
		strings.Contains(errText, "duplicated")
}
