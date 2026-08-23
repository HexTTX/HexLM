/******************************************************************************
 *  File: api/shop_promotion_quote.go
 *  Description: HTTP API handlers for shop / promotion, providing shopPromotionQuoteRatePolicy and related types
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
	"errors"
	"fmt"
	"strings"
	"time"

	"hexlm/internal/kit"
	"hexlm/internal/services"
)

const shopPromotionQuoteCredentialTTL = 10 * time.Minute

var (
	errShopPromotionQuoteRateLimited    = errors.New("shop promotion quote rate limit exceeded")
	errShopPromotionQuoteProtectionDown = errors.New("shop promotion quote protection unavailable")
	errShopPromotionQuoteReconfirmation = errors.New("shop promotion quote reconfirmation required")
)

type shopPromotionQuoteRatePolicy struct {
	Dimension     string
	RateInterval  time.Duration
	RateBurst     int
	DailyInterval time.Duration
	DailyBurst    int
}

// Coupon validation is intentionally much stricter than order submission: it
// is a public lookup endpoint and therefore an enumeration target.
var shopPromotionQuoteRatePolicies = []shopPromotionQuoteRatePolicy{
	{Dimension: "ip", RateInterval: 10 * time.Second, RateBurst: 3, DailyInterval: 24 * time.Hour / 30, DailyBurst: 30},
	{Dimension: "app", RateInterval: time.Second, RateBurst: 60, DailyInterval: 24 * time.Hour / 2000, DailyBurst: 2000},
	{Dimension: "product", RateInterval: time.Second, RateBurst: 30, DailyInterval: 24 * time.Hour / 500, DailyBurst: 500},
}

var shopPromotionQuoteRateLimiter = kit.NewRateLimitManager(kit.RateLimitConfig{
	Enabled: true, Algorithm: "token_bucket", Capacity: 100, Rate: 100,
})

// shopPromotionQuoteCredential deliberately excludes the code itself. It is a
// short-lived server assertion for channel availability, never an order grant.
type shopPromotionQuoteCredential struct {
	AppID              string    `json:"app_id"`
	ProductID          string    `json:"product_id"`
	Quantity           int       `json:"quantity"`
	PromotionID        string    `json:"promotion_id"`
	DisplayAmountMinor int64     `json:"display_amount_minor"`
	Currency           string    `json:"currency"`
	ExpiresAt          time.Time `json:"expires_at"`
}

func enforceShopPromotionQuoteRateLimits(ctx context.Context, sourceIP, appID, productID string) error {
	return enforceShopPromotionQuoteRateLimitsWithPolicies(ctx, sourceIP, appID, productID, shopPromotionQuoteRatePolicies)
}

func enforceShopPromotionQuoteRateLimitsWithPolicies(ctx context.Context, sourceIP, appID, productID string, policies []shopPromotionQuoteRatePolicy) error {
	if shopPromotionQuoteRateLimiter == nil {
		return errShopPromotionQuoteProtectionDown
	}

	values := map[string]string{}
	for dimension, value := range map[string]string{
		"ip": sourceIP, "app": appID, "product": productID,
	} {
		digest, err := kit.ShopDomainDigest(strings.TrimSpace(value), "shop-promotion-quote-rate-"+dimension)
		if err != nil || digest == "" {
			return errShopPromotionQuoteProtectionDown
		}
		values[dimension] = digest
	}

	shortWindows := make([]kit.RateLimitWindow, 0, len(policies))
	for _, policy := range policies {
		value := values[policy.Dimension]
		if !validShopPromotionQuoteRatePolicy(policy, value) {
			return errShopPromotionQuoteProtectionDown
		}
		shortWindows = append(shortWindows, kit.RateLimitWindow{
			Key:      fmt.Sprintf("shop-promotion-quote:%s:rate:%s", policy.Dimension, value),
			Interval: policy.RateInterval,
			Burst:    policy.RateBurst,
		})
	}
	allowed, err := shopPromotionQuoteRateLimiter.AllowAll(ctx, shortWindows)
	if err != nil {
		return errShopPromotionQuoteProtectionDown
	}
	if !allowed {
		return errShopPromotionQuoteRateLimited
	}

	// The daily windows intentionally remain a separate policy until the
	// approved rate-window atomicity change defines their durable reservation
	// contract.
	for _, policy := range policies {
		value := values[policy.Dimension]
		if err := allowShopPromotionQuoteDailyRatePolicy(ctx, policy, value); err != nil {
			return err
		}
	}
	return nil
}

func validShopPromotionQuoteRatePolicy(policy shopPromotionQuoteRatePolicy, value string) bool {
	return value != "" && policy.RateInterval > 0 && policy.RateBurst > 0 && policy.DailyInterval > 0 && policy.DailyBurst > 0
}

func allowShopPromotionQuoteDailyRatePolicy(ctx context.Context, policy shopPromotionQuoteRatePolicy, value string) error {
	allowed, err := shopPromotionQuoteRateLimiter.AllowWithLimit(
		ctx,
		fmt.Sprintf("shop-promotion-quote:%s:day:%s", policy.Dimension, value),
		policy.DailyInterval,
		policy.DailyBurst,
	)
	if err != nil {
		return errShopPromotionQuoteProtectionDown
	}
	if !allowed {
		return errShopPromotionQuoteRateLimited
	}
	return nil
}

func issueShopPromotionQuoteCredential(ctx context.Context, appID, productID string, quantity int, quote services.ShopGuestQuote, now time.Time) (string, time.Time, error) {
	if quantity < 1 || quote.PromotionID == "" || quote.AmountMinor < 0 || strings.TrimSpace(quote.Currency) == "" {
		return "", time.Time{}, errShopPromotionQuoteProtectionDown
	}
	if now.IsZero() {
		now = time.Now().UTC()
	}
	expiresAt := quote.ExpiresAt.UTC()
	maxExpiresAt := now.Add(shopPromotionQuoteCredentialTTL)
	if expiresAt.IsZero() || expiresAt.After(maxExpiresAt) {
		expiresAt = maxExpiresAt
	}
	ttl := time.Until(expiresAt)
	if ttl <= 0 {
		return "", time.Time{}, errShopPromotionQuoteProtectionDown
	}
	cache, err := shopCheckoutCache()
	if err != nil {
		return "", time.Time{}, errShopPromotionQuoteProtectionDown
	}
	credential := shopPromotionQuoteCredential{
		AppID: appID, ProductID: productID, Quantity: quantity,
		PromotionID: quote.PromotionID, DisplayAmountMinor: quote.AmountMinor,
		Currency: quote.Currency, ExpiresAt: expiresAt,
	}
	for attempt := 0; attempt < 3; attempt++ {
		token, err := kit.GenerateShopGenerationID()
		if err != nil {
			return "", time.Time{}, errShopPromotionQuoteProtectionDown
		}
		stored, err := cache.SetNX(ctx, "shop-promotion-quote:token:"+token, credential, ttl)
		if err != nil {
			return "", time.Time{}, errShopPromotionQuoteProtectionDown
		}
		if stored {
			return token, expiresAt, nil
		}
	}
	return "", time.Time{}, errShopPromotionQuoteProtectionDown
}

func readShopPromotionQuoteCredential(ctx context.Context, token, appID, productID string, quantity int, now time.Time) (shopPromotionQuoteCredential, error) {
	token = strings.TrimSpace(token)
	if token == "" || len(token) > 128 || quantity < 1 {
		return shopPromotionQuoteCredential{}, errShopPromotionQuoteReconfirmation
	}
	cache, err := shopCheckoutCache()
	if err != nil {
		return shopPromotionQuoteCredential{}, errShopPromotionQuoteProtectionDown
	}
	key := "shop-promotion-quote:token:" + token
	exists, err := cache.Exists(ctx, key)
	if err != nil {
		return shopPromotionQuoteCredential{}, errShopPromotionQuoteProtectionDown
	}
	if !exists {
		return shopPromotionQuoteCredential{}, errShopPromotionQuoteReconfirmation
	}
	var credential shopPromotionQuoteCredential
	if err := cache.Get(ctx, key, &credential); err != nil {
		return shopPromotionQuoteCredential{}, errShopPromotionQuoteProtectionDown
	}
	if now.IsZero() {
		now = time.Now().UTC()
	}
	if !now.Before(credential.ExpiresAt.UTC()) || credential.AppID != appID || credential.ProductID != productID || credential.Quantity != quantity || credential.PromotionID == "" || credential.DisplayAmountMinor < 0 || strings.TrimSpace(credential.Currency) == "" {
		return shopPromotionQuoteCredential{}, errShopPromotionQuoteReconfirmation
	}
	return credential, nil
}
