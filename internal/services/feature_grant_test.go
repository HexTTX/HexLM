package services

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"hexlm/database/models"

	"github.com/stretchr/testify/require"
)

func TestBoughtFeaturesAreKeptForGoodAndLockedBackOnReclaim(t *testing.T) {
	db := setupIdentityServiceTestDB(t)
	service := NewEntitlementService(db)
	id := newOAuthIdentity(t, db, "line-1").EndUser.EndUserID
	export := Grant{Kind: GrantFeat, Feat: "export"}

	entitlement, err := service.ApplyGrant("line-1", id, export, identityTestNow)
	require.NoError(t, err)
	require.Equal(t, "export", entitlement.FeatCodes)
	require.False(t, entitlement.TrialGrant, "a bought feature is a paid grant")
	entitlement, err = service.ApplyGrant("line-1", id, Grant{Kind: GrantFeat, Feat: "ocr"}, identityTestNow)
	require.NoError(t, err)
	require.Equal(t, "export,ocr", entitlement.FeatCodes)

	_, err = service.ApplyGrant("line-1", id, export, identityTestNow)
	require.ErrorIs(t, err, ErrFeatAlreadyOwned, "a second card of an owned feature is refused")
	stored, err := service.Get("line-1", id)
	require.NoError(t, err)
	require.Equal(t, "export,ocr", stored.FeatCodes)

	entitlement, err = service.Reclaim("line-1", id, export, identityTestNow)
	require.NoError(t, err)
	require.Equal(t, "ocr", entitlement.FeatCodes)
	entitlement, err = service.Reclaim("line-1", id, export, identityTestNow)
	require.NoError(t, err, "locking a feature that is gone already is a no-op")
	require.Equal(t, "ocr", entitlement.FeatCodes)
}

func TestBoughtFeaturesStopWhenTheColumnIsFull(t *testing.T) {
	db := setupIdentityServiceTestDB(t)
	service := NewEntitlementService(db)
	id := newOAuthIdentity(t, db, "line-1").EndUser.EndUserID
	// Twenty-one 32-character codes take 692 of the 700 characters; one more cannot fit.
	codes := make([]string, 0, 21)
	for i := range 21 {
		codes = append(codes, fmt.Sprintf("f%031d", i))
	}
	require.NoError(t, db.Model(&models.Entitlement{}).Where("end_user_id = ?", id).Update("feat_codes", strings.Join(codes, ",")).Error)

	_, err := service.ApplyGrant("line-1", id, Grant{Kind: GrantFeat, Feat: "one_more_feature"}, identityTestNow)
	require.ErrorIs(t, err, ErrFeatCodesFull)
}

func TestTierBundleCountsOnlyWhileTheTimeRuns(t *testing.T) {
	db := setupIdentityServiceTestDB(t)
	require.NoError(t, db.AutoMigrate(&models.EditionBase{}, &models.Edition{}))
	require.NoError(t, db.Create(&models.TierFeatureMap{MapID: "map-1", AppID: "line-1", Tier: models.TimeTierMonth, FeatCodes: "vip,cloud", UpdatedAt: identityTestNow}).Error)
	policies := NewLinePolicyService(db)
	expires := identityTestNow.Add(48 * time.Hour)
	identity := &Identity{
		EndUser:     models.EndUser{EndUserID: "alice", AppID: "line-1"},
		Entitlement: models.Entitlement{ExpiresAt: &expires, ActiveTier: models.TimeTierMonth, FeatCodes: "bought"},
	}
	timeLine := &models.App{AppID: "line-1", BillingMode: models.BillingModeTime}

	rights, err := policies.TerminalRightsFor(timeLine, identity, identityTestNow)
	require.NoError(t, err)
	require.Equal(t, []string{"bought", "cloud", "vip"}, rights.FeatCodes)

	rights, err = policies.TerminalRightsFor(timeLine, identity, expires.Add(time.Second))
	require.NoError(t, err)
	require.Equal(t, []string{"bought"}, rights.FeatCodes, "the bundle goes when the time runs out; bought features stay")

	frozenUntil := identityTestNow.Add(time.Hour)
	frozen := *identity
	frozen.Entitlement.FreezeUntil = &frozenUntil
	rights, err = policies.TerminalRightsFor(timeLine, &frozen, identityTestNow)
	require.NoError(t, err)
	require.Equal(t, []string{"bought"}, rights.FeatCodes, "a frozen subscription bundles nothing")

	otherTier := *identity
	otherTier.Entitlement.ActiveTier = models.TimeTierYear
	rights, err = policies.TerminalRightsFor(timeLine, &otherTier, identityTestNow)
	require.NoError(t, err)
	require.Equal(t, []string{"bought"}, rights.FeatCodes, "only the identity's own tier counts")

	coinLine := &models.App{AppID: "line-1", BillingMode: models.BillingModePoints}
	rights, err = policies.TerminalRightsFor(coinLine, identity, identityTestNow)
	require.NoError(t, err)
	require.Equal(t, []string{"bought"}, rights.FeatCodes, "a coin line has no tiers to bundle")
}

func TestSecondCardOfAnOwnedFeatureStaysUnspent(t *testing.T) {
	db := setupIdentityServiceTestDB(t)
	require.NoError(t, db.AutoMigrate(&models.Purchase{}))
	service := NewPurchaseRedeemCodeService(db)
	purchase := models.Purchase{
		AppID: "line-1", Channel: models.PurchaseChannelStore, ItemType: models.ItemTypeFeatCode, ItemCode: "Feat:export",
		AmountMinor: 990, Status: models.PurchaseStatusFulfilled,
	}
	PreparePurchase(&purchase, identityTestNow)
	require.NoError(t, db.Create(&purchase).Error)
	cards, err := service.Mint(MintInput{
		AppID: "line-1", PurchaseID: purchase.PurchaseID, Kind: models.RedeemCodeKindPaid, Count: 2,
		ExpiresAt: identityTestNow.Add(24 * time.Hour), Now: identityTestNow,
	})
	require.NoError(t, err)
	user := newOAuthIdentity(t, db, "line-1").EndUser.EndUserID

	result, err := service.Redeem(RedeemInput{AppID: "line-1", Code: cards[0].Code, EndUserID: user, Now: identityTestNow})
	require.NoError(t, err)
	require.Equal(t, "export", result.Entitlement.FeatCodes)
	_, err = service.Redeem(RedeemInput{AppID: "line-1", Code: cards[1].Code, EndUserID: user, Now: identityTestNow})
	require.ErrorIs(t, err, ErrFeatAlreadyOwned)
	requireCardUnspent(t, db, cards[1].RedeemCodeID)

	revoked, err := service.RevokeCard("line-1", purchase.PurchaseID, cards[0].RedeemCodeID, identityTestNow)
	require.NoError(t, err)
	require.Equal(t, 1, revoked.Reclaimed)
	entitlement, err := NewEntitlementService(db).Get("line-1", user)
	require.NoError(t, err)
	require.Empty(t, entitlement.FeatCodes, "revoking the card locks the feature again")
}
