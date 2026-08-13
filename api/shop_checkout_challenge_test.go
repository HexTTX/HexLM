package api

import (
	"context"
	"testing"
	"time"

	"hexlm/internal/kit"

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
