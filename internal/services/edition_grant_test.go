package services

import (
	"testing"
	"time"

	"hexlm/database/models"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

// setupEditionLine gives line-1 two sale editions above the main line and month prices of 20,
// 30 and 60 yuan; only the main line and the top edition sell a year.
func setupEditionLine(t *testing.T) (*gorm.DB, *EntitlementService, string) {
	t.Helper()
	db := setupIdentityServiceTestDB(t)
	require.NoError(t, db.AutoMigrate(&models.Edition{}, &models.Pricing{}))
	for _, edition := range []models.Edition{
		{EditionID: "ed-pro", AppID: "line-1", Rank: 1, Code: "pro", Name: "专业版", Kind: models.EditionKindSale, UpdatedAt: identityTestNow},
		{EditionID: "ed-max", AppID: "line-1", Rank: 2, Code: "max", Name: "旗舰版", Kind: models.EditionKindSale, UpdatedAt: identityTestNow},
	} {
		require.NoError(t, db.Create(&edition).Error)
	}
	for _, row := range []struct {
		edition, code string
		amount        int64
	}{
		{"", models.TimeTierMonth, 2000}, {"ed-pro", models.TimeTierMonth, 3000}, {"ed-max", models.TimeTierMonth, 6000},
		{"", models.TimeTierYear, 20000}, {"ed-max", models.TimeTierYear, 50000},
	} {
		require.NoError(t, db.Create(&models.Pricing{PriceID: uuid.NewString(), AppID: "line-1", ItemType: models.ItemTypeTime,
			ItemCode: row.code, EditionID: row.edition, AmountMinor: row.amount, Currency: models.CurrencyCNY,
			CreatedAt: identityTestNow, UpdatedAt: identityTestNow}).Error)
	}
	return db, NewEntitlementService(db), newOAuthIdentity(t, db, "line-1").EndUser.EndUserID
}

func editionGrant(grant Grant, editionID string) Grant {
	grant.EditionID = editionID
	return grant
}

func requireEdition(t *testing.T, want string, got *models.Entitlement) {
	t.Helper()
	if want == "" {
		require.Nil(t, got.ActiveEditionID)
		return
	}
	require.NotNil(t, got.ActiveEditionID)
	require.Equal(t, want, *got.ActiveEditionID)
}

func TestAHigherEditionConvertsTheTimeLeftAtThePriceRatio(t *testing.T) {
	_, service, id := setupEditionLine(t)
	_, err := service.ApplyGrant("line-1", id, monthGrant, identityTestNow)
	require.NoError(t, err)

	// Twenty main-line days left are worth 20 x 2000 / 3000 professional days, then the month.
	now := daysAfter(identityTestNow, 10)
	entitlement, err := service.ApplyGrant("line-1", id, editionGrant(monthGrant, "ed-pro"), now)
	require.NoError(t, err)
	requireEdition(t, "ed-pro", entitlement)
	left := time.Duration(20*24*2000/3000) * time.Hour
	requireSameTime(t, now.Add(left+30*24*time.Hour), entitlement.ExpiresAt)

	// A main-line month bought on top is worth a third of a professional month, the edition stays.
	end := *entitlement.ExpiresAt
	entitlement, err = service.ApplyGrant("line-1", id, monthGrant, now)
	require.NoError(t, err)
	requireEdition(t, "ed-pro", entitlement)
	requireSameTime(t, end.Add(20*24*time.Hour), entitlement.ExpiresAt)
}

func TestEditionConversionFallsBackToTheMonthThenToOneForOne(t *testing.T) {
	db, service, id := setupEditionLine(t)
	_, err := service.ApplyGrant("line-1", id, Grant{Kind: GrantTime, Tier: models.TimeTierYear, Seconds: 365 * day}, identityTestNow)
	require.NoError(t, err)

	// The professional edition sells no year, so the month prices set the ratio.
	entitlement, err := service.ApplyGrant("line-1", id, editionGrant(Grant{Kind: GrantTime, Tier: models.TimeTierYear, Seconds: 365 * day}, "ed-pro"), identityTestNow)
	require.NoError(t, err)
	requireSameTime(t, identityTestNow.Add(time.Duration(365*24*2000/3000)*time.Hour+365*24*time.Hour), entitlement.ExpiresAt)

	// With no price in common the time carries over one for one.
	require.NoError(t, db.Where("app_id = ? AND edition_id = ?", "line-1", "ed-max").Delete(&models.Pricing{}).Error)
	end := *entitlement.ExpiresAt
	entitlement, err = service.ApplyGrant("line-1", id, editionGrant(weekGrant, "ed-max"), identityTestNow)
	require.NoError(t, err)
	requireEdition(t, "ed-max", entitlement)
	requireSameTime(t, end.Add(7*24*time.Hour), entitlement.ExpiresAt)
}

func TestAnEditionEndsWithItsTimeAndAFrozenSpanStays(t *testing.T) {
	_, service, id := setupEditionLine(t)
	entitlement, err := service.ApplyGrant("line-1", id, editionGrant(monthGrant, "ed-max"), identityTestNow)
	require.NoError(t, err)
	requireEdition(t, "ed-max", entitlement)

	// Once the time ran out the old edition no longer counts: a main-line month replaces it.
	later := daysAfter(identityTestNow, 40)
	entitlement, err = service.ApplyGrant("line-1", id, monthGrant, later)
	require.NoError(t, err)
	requireEdition(t, "", entitlement)
	requireSameTime(t, daysAfter(later, 30), entitlement.ExpiresAt)

	// Upgrading during a freeze converts only the time after it and keeps the freeze.
	_, err = service.ApplyGrant("line-1", id, freezeGrant(5), later)
	require.NoError(t, err)
	entitlement, err = service.ApplyGrant("line-1", id, editionGrant(monthGrant, "ed-pro"), later)
	require.NoError(t, err)
	requireSameTime(t, daysAfter(later, 5), entitlement.FreezeUntil)
	requireSameTime(t, daysAfter(later, 5).Add(time.Duration(30*24*2000/3000)*time.Hour+30*24*time.Hour), entitlement.ExpiresAt)
}

func TestPermanentTimeTakesOnlyAPermanentGrantOfTheSameOrAHigherEdition(t *testing.T) {
	_, service, id := setupEditionLine(t)
	_, err := service.ApplyGrant("line-1", id, editionGrant(lifeGrant, "ed-pro"), identityTestNow)
	require.NoError(t, err)

	for name, grant := range map[string]Grant{
		"main-line time":          monthGrant,
		"timed higher edition":    editionGrant(monthGrant, "ed-max"),
		"permanent lower edition": lifeGrant,
	} {
		_, err := service.ApplyGrant("line-1", id, grant, identityTestNow)
		require.ErrorIs(t, err, ErrEditionNotApplicable, name)
	}
	entitlement, err := service.ApplyGrant("line-1", id, editionGrant(lifeGrant, "ed-max"), identityTestNow)
	require.NoError(t, err)
	requireEdition(t, "ed-max", entitlement)
	require.Equal(t, models.TimeTierLife, entitlement.ActiveTier)
}

func TestTakingAnEditionGrantBackUsesTheEditionHeldNow(t *testing.T) {
	_, service, id := setupEditionLine(t)
	_, err := service.ApplyGrant("line-1", id, editionGrant(monthGrant, "ed-pro"), identityTestNow)
	require.NoError(t, err)
	// Upgraded since: a professional month is worth half a flagship month (3000 / 6000).
	upgraded, err := service.ApplyGrant("line-1", id, editionGrant(monthGrant, "ed-max"), identityTestNow)
	require.NoError(t, err)
	end := *upgraded.ExpiresAt

	entitlement, err := service.Reclaim("line-1", id, editionGrant(monthGrant, "ed-pro"), identityTestNow)
	require.NoError(t, err)
	requireEdition(t, "ed-max", entitlement)
	requireSameTime(t, end.Add(-15*24*time.Hour), entitlement.ExpiresAt)

	// The edition's own month comes off as it is; the edition stays and runs out with the time.
	entitlement, err = service.Reclaim("line-1", id, editionGrant(monthGrant, "ed-max"), identityTestNow)
	require.NoError(t, err)
	requireEdition(t, "ed-max", entitlement)
	requireSameTime(t, end.Add(-45*24*time.Hour), entitlement.ExpiresAt)
}

func TestTakingAPermanentOrCoinEditionBackFallsToTheMainLine(t *testing.T) {
	_, service, id := setupEditionLine(t)
	_, err := service.ApplyGrant("line-1", id, editionGrant(lifeGrant, "ed-pro"), identityTestNow)
	require.NoError(t, err)
	entitlement, err := service.Reclaim("line-1", id, editionGrant(lifeGrant, "ed-pro"), identityTestNow)
	require.NoError(t, err)
	requireEdition(t, "", entitlement)
	require.Empty(t, entitlement.ActiveTier)

	_, err = service.ApplyGrant("line-1", id, editionGrant(coinGrant(100), "ed-pro"), identityTestNow)
	require.NoError(t, err)
	_, err = service.ApplyGrant("line-1", id, editionGrant(coinGrant(100), "ed-max"), identityTestNow)
	require.NoError(t, err)
	entitlement, err = service.Reclaim("line-1", id, editionGrant(coinGrant(100), "ed-pro"), identityTestNow)
	require.NoError(t, err)
	requireEdition(t, "ed-max", entitlement) // a higher edition bought since stays
	entitlement, err = service.Reclaim("line-1", id, editionGrant(coinGrant(100), "ed-max"), identityTestNow)
	require.NoError(t, err)
	requireEdition(t, "", entitlement)
	require.Zero(t, entitlement.CoinBalance)
}

func TestACoinLineEditionIsKeptAndOnlyAHigherOneReplacesIt(t *testing.T) {
	_, service, id := setupEditionLine(t)
	entitlement, err := service.ApplyGrant("line-1", id, editionGrant(coinGrant(100), "ed-max"), identityTestNow)
	require.NoError(t, err)
	requireEdition(t, "ed-max", entitlement)
	entitlement, err = service.ApplyGrant("line-1", id, editionGrant(coinGrant(50), "ed-pro"), daysAfter(identityTestNow, 400))
	require.NoError(t, err)
	requireEdition(t, "ed-max", entitlement)
	require.EqualValues(t, 150, entitlement.CoinBalance)
}

func TestApplyTimeAndFreezeGrantRejectDurationOverflow(t *testing.T) {
	_, service, id := setupEditionLine(t)
	initial, err := service.ApplyGrant("line-1", id, monthGrant, identityTestNow)
	require.NoError(t, err)

	// 153722868 minutes == 9,223,372,080 seconds > math.MaxInt64/1e9, which previously wrapped to 1734.
	overflowTime, err := ParseItemCode("Time-Cstm:153722868")
	require.NoError(t, err)
	_, err = service.ApplyGrant("line-1", id, overflowTime, identityTestNow)
	require.ErrorIs(t, err, ErrItemCodeInvalid)

	overflowFreeze := Grant{Kind: GrantFreeze, Seconds: 153722868 * 60}
	_, err = service.ApplyGrant("line-1", id, overflowFreeze, identityTestNow)
	require.ErrorIs(t, err, ErrItemCodeInvalid)

	stored, err := service.Get("line-1", id)
	require.NoError(t, err)
	requireSameTime(t, *initial.ExpiresAt, stored.ExpiresAt)

	// Adding two large valid spans whose sum exceeds 292 years must not wrap int64 nanoseconds.
	twoHundredYears := Grant{Kind: GrantTime, Tier: models.TimeTierCustom, Seconds: 200 * 365 * day}
	first, err := service.ApplyGrant("line-1", id, twoHundredYears, identityTestNow)
	require.NoError(t, err)
	second, err := service.ApplyGrant("line-1", id, twoHundredYears, identityTestNow)
	require.NoError(t, err)
	require.True(t, second.ExpiresAt.After(*first.ExpiresAt), "sequential Add must advance expiry without int64 wrap")
}

func TestEditionTimeRatioPrefersCanonicalMonthOrLongestSharedTierOverShortCard(t *testing.T) {
	db, service, id := setupEditionLine(t)
	// Add skewed short-tier Days prices (500 vs 600 -> 5/6) alongside Month (2000 vs 6000 -> 1/3).
	for _, row := range []struct {
		edition string
		amount  int64
	}{
		{"", 500},
		{"ed-max", 600},
	} {
		require.NoError(t, db.Create(&models.Pricing{
			PriceID: uuid.NewString(), AppID: "line-1", ItemType: models.ItemTypeTime,
			ItemCode: models.TimeTierDays, EditionID: row.edition, AmountMinor: row.amount,
			Currency: models.CurrencyCNY, CreatedAt: identityTestNow, UpdatedAt: identityTestNow,
		}).Error)
	}

	// Hold 30 main-line days, then upgrade with a 1-day ed-max card. Conversion must use Month
	// (2000/6000 = 1/3 -> 10 days), NOT Days (500/600 -> 25 days).
	_, err := service.ApplyGrant("line-1", id, monthGrant, identityTestNow)
	require.NoError(t, err)
	dayGrant := Grant{Kind: GrantTime, Tier: models.TimeTierDays, Seconds: day}
	entitlement, err := service.ApplyGrant("line-1", id, editionGrant(dayGrant, "ed-max"), identityTestNow)
	require.NoError(t, err)
	requireEdition(t, "ed-max", entitlement)
	requireSameTime(t, identityTestNow.Add(10*24*time.Hour+24*time.Hour), entitlement.ExpiresAt)

	// Without Month on either side, Year (20000/50000 = 2/5) must still beat Days (500/600).
	require.NoError(t, db.Where("app_id = ? AND item_code = ?", "line-1", models.TimeTierMonth).Delete(&models.Pricing{}).Error)
	id2 := newOAuthIdentity(t, db, "line-1").EndUser.EndUserID
	_, err = service.ApplyGrant("line-1", id2, monthGrant, identityTestNow)
	require.NoError(t, err)
	entitlement, err = service.ApplyGrant("line-1", id2, editionGrant(dayGrant, "ed-max"), identityTestNow)
	require.NoError(t, err)
	requireSameTime(t, identityTestNow.Add(12*24*time.Hour+24*time.Hour), entitlement.ExpiresAt)
}

func TestEditionTimeRatioUsesUnitPriceWhenEditionsHaveDisjointTiers(t *testing.T) {
	db, service, id := setupEditionLine(t)
	require.NoError(t, db.Where("app_id = ?", "line-1").Delete(&models.Pricing{}).Error)
	// Main line only sells Week at 700 fen (100 fen/day); ed-pro only sells Month at 6000 fen (200 fen/day).
	// Disjoint tiers must convert by per-second unit price ratio (1/2), not blindly 1:1.
	for _, row := range []struct {
		edition, code string
		amount        int64
	}{
		{"", models.TimeTierWeek, 700},
		{"ed-pro", models.TimeTierMonth, 6000},
	} {
		require.NoError(t, db.Create(&models.Pricing{
			PriceID: uuid.NewString(), AppID: "line-1", ItemType: models.ItemTypeTime,
			ItemCode: row.code, EditionID: row.edition, AmountMinor: row.amount,
			Currency: models.CurrencyCNY, CreatedAt: identityTestNow, UpdatedAt: identityTestNow,
		}).Error)
	}

	_, err := service.ApplyGrant("line-1", id, Grant{Kind: GrantTime, Tier: models.TimeTierCustom, Seconds: 10 * day}, identityTestNow)
	require.NoError(t, err)
	entitlement, err := service.ApplyGrant("line-1", id, editionGrant(monthGrant, "ed-pro"), identityTestNow)
	require.NoError(t, err)
	requireEdition(t, "ed-pro", entitlement)
	// 10 base days * (1/2) = 5 pro days + 30 pro days = 35 days.
	requireSameTime(t, identityTestNow.Add(35*24*time.Hour), entitlement.ExpiresAt)
}
