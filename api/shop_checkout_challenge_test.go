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
