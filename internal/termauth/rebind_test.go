package termauth_test

import (
	"testing"
	"time"

	"hexlm/database/models"
	"hexlm/internal/biztime"
	"hexlm/internal/services"
	termv1 "hexlm/proto/hexlm/term/v1"

	"github.com/stretchr/testify/require"
)

// midMonth pins the clock inside one business month, so a test that moves it by days stays in a
// single free-switch period.
func midMonth(h *harness) {
	h.now = time.Date(2026, 10, 3, 10, 0, 0, 0, biztime.GetBizLocation())
}

func confirmed(identity *termv1.IdentityPlain) *termv1.IdentityPlain {
	identity.RebindConfirm = true
	return identity
}

func withCard(identity *termv1.IdentityPlain, code string) *termv1.IdentityPlain {
	identity.RebindCode = code
	return identity
}

// mintRebindCard issues one rebind card: a card whose order sells a device switch.
func (h *harness) mintRebindCard() string {
	h.t.Helper()
	orderID := "order-rebind-" + h.now.Format("150405.000000000")
	require.NoError(h.t, h.db.Create(&models.Order{OrderID: orderID, AppID: lineID, OrderNo: orderID, ProductType: models.ProductTypeUnbind, Status: "paid"}).Error)
	minted, err := services.NewOrderRedeemCodeService(h.db).Mint(services.MintInput{
		AppID: lineID, PurchaseID: orderID, Kind: models.RedeemCodeKindPaid, Count: 1, ExpiresAt: h.now.Add(24 * time.Hour), Now: h.now,
	})
	require.NoError(h.t, err)
	h.now = h.now.Add(time.Microsecond)
	return minted[0].Code
}

func (h *harness) status(identity *termv1.IdentityPlain) termv1.Status {
	h.t.Helper()
	result, _ := h.signIn(h.wireVersion(), identity)
	return result.Status
}

func (h *harness) entitlementOf(endUserID string) models.Entitlement {
	h.t.Helper()
	var entitlement models.Entitlement
	require.NoError(h.t, h.db.Take(&entitlement, "end_user_id = ?", endUserID).Error)
	return entitlement
}

func (h *harness) liveChains(endUserID string) int64 {
	h.t.Helper()
	count, err := services.NewDeviceChainService(h.db).CountLiveChains(endUserID, h.now)
	require.NoError(h.t, err)
	return count
}

func TestRejectLinesSwitchOnlyOnConfirmationFreeCodesFirst(t *testing.T) {
	// The line keeps the stored defaults: one device, reject new devices, mixed strategy with two
	// free switches a month ten days apart, then rebind cards.
	h := newHarness(t, midMonth)
	alice := h.createAccount("alice")
	first := h.mustSignIn(accountIdentity("alice", password, "pc-1"))

	require.Equal(t, termv1.Status_STATUS_DEVICE_QUOTA_FULL, h.status(accountIdentity("alice", password, "pc-2")), "no switch without consent")
	second := h.mustSignIn(confirmed(accountIdentity("alice", password, "pc-2")))
	require.Equal(t, termv1.Status_STATUS_SESSION_EXPIRED, h.heartbeat(first.Session), "the device switched out loses its session")
	require.Equal(t, termv1.Status_STATUS_SUCCESS, h.heartbeat(second.Session))
	require.EqualValues(t, 1, h.liveChains(alice.EndUser.EndUserID))
	entitlement := h.entitlementOf(alice.EndUser.EndUserID)
	require.Equal(t, 1, entitlement.RebindFreeUsed)
	require.NotNil(t, entitlement.RebindLastAt)

	// Inside the ten-day interval the free code waits; a rebind card pays instead.
	h.now = h.now.Add(24 * time.Hour)
	require.Equal(t, termv1.Status_STATUS_DEVICE_QUOTA_FULL, h.status(confirmed(accountIdentity("alice", password, "pc-3"))))
	require.Equal(t, termv1.Status_STATUS_DEVICE_QUOTA_FULL, h.status(withCard(accountIdentity("alice", password, "pc-3"), "ABCDE-FGHJK-MNPQR-STVWX")), "an unusable card is no card")
	card := h.mintRebindCard()
	h.mustSignIn(withCard(accountIdentity("alice", password, "pc-3"), card))
	spent, err := services.NewOrderRedeemCodeService(h.db).FindCard(lineID, card)
	require.NoError(t, err)
	require.Equal(t, alice.EndUser.EndUserID, *spent.RedeemedByEndUserID)
	require.Equal(t, 1, h.entitlementOf(alice.EndUser.EndUserID).RebindFreeUsed, "a paid switch takes no free code")
	require.Equal(t, termv1.Status_STATUS_DEVICE_QUOTA_FULL, h.status(withCard(accountIdentity("alice", password, "pc-4"), card)), "a card pays once")

	// Past the interval the second free code is used; the month has none left after that.
	h.now = h.now.Add(10 * 24 * time.Hour)
	h.mustSignIn(confirmed(accountIdentity("alice", password, "pc-4")))
	require.Equal(t, 2, h.entitlementOf(alice.EndUser.EndUserID).RebindFreeUsed)
	h.now = h.now.Add(11 * 24 * time.Hour)
	require.Equal(t, termv1.Status_STATUS_DEVICE_QUOTA_FULL, h.status(confirmed(accountIdentity("alice", password, "pc-5"))))

	// Signing in again on a bound device is no switch at all.
	require.Equal(t, termv1.Status_STATUS_SUCCESS, h.status(accountIdentity("alice", password, "pc-4")))
}

func TestEvictLinesSwitchByThemselvesWithFreeCodesOnly(t *testing.T) {
	h := newHarness(t, func(h *harness) {
		midMonth(h)
		h.app.DeviceOverflow, h.app.RebindStrategy, h.app.FreeRebindQuota = "evict", "free", 1
	})
	alice := h.createAccount("alice")
	first := h.mustSignIn(accountIdentity("alice", password, "pc-1"))
	h.mustSignIn(accountIdentity("alice", password, "pc-2"))
	require.Equal(t, termv1.Status_STATUS_SESSION_EXPIRED, h.heartbeat(first.Session))
	require.Equal(t, 1, h.entitlementOf(alice.EndUser.EndUserID).RebindFreeUsed)

	h.now = h.now.Add(11 * 24 * time.Hour)
	card := h.mintRebindCard()
	require.Equal(t, termv1.Status_STATUS_DEVICE_QUOTA_FULL, h.status(confirmed(withCard(accountIdentity("alice", password, "pc-3"), card))), "evicting never charges")
}

func TestPaidSwitchesExchangeCoinsOrTime(t *testing.T) {
	h := newHarness(t, func(h *harness) {
		midMonth(h)
		h.app.BillingMode, h.app.RebindStrategy, h.app.RebindOverflow, h.app.RebindCostPoints = models.BillingModePoints, "paid", "deduct", 5
	})
	alice := h.createAccount("alice")
	_, err := services.NewEntitlementService(h.db).ApplyGrant(lineID, alice.EndUser.EndUserID, services.Grant{Kind: services.GrantCoin, Coins: 7}, h.now)
	require.NoError(t, err)
	h.mustSignIn(accountIdentity("alice", password, "pc-1"))
	h.mustSignIn(confirmed(accountIdentity("alice", password, "pc-2")))
	require.EqualValues(t, 2, h.entitlementOf(alice.EndUser.EndUserID).CoinBalance)
	var spends int64
	require.NoError(t, h.db.Model(&models.CoinSpend{}).Where("end_user_id = ? AND op_id LIKE ?", alice.EndUser.EndUserID, "rebind:%").Count(&spends).Error)
	require.EqualValues(t, 1, spends)
	require.Equal(t, termv1.Status_STATUS_DEVICE_QUOTA_FULL, h.status(confirmed(accountIdentity("alice", password, "pc-3"))), "not enough coins, nothing taken")
	require.EqualValues(t, 2, h.entitlementOf(alice.EndUser.EndUserID).CoinBalance)

	t.Run("time", func(t *testing.T) {
		timedSwitch(t)
	})
}

// timedSwitch pays a switch with a day off the expiry on a time-billed line.
func timedSwitch(t *testing.T) {
	timed := newHarness(t, func(h *harness) {
		midMonth(h)
		h.app.RebindStrategy, h.app.RebindOverflow, h.app.RebindCostSeconds = "paid", "deduct", 86400
	})
	bob := timed.createAccount("bob")
	expires := timed.now.Add(36 * time.Hour)
	require.NoError(t, timed.db.Model(&models.Entitlement{}).Where("end_user_id = ?", bob.EndUser.EndUserID).
		Updates(map[string]any{"expires_at": expires, "active_tier": models.TimeTierDays}).Error)
	timed.mustSignIn(accountIdentity("bob", password, "pc-1"))
	timed.mustSignIn(confirmed(accountIdentity("bob", password, "pc-2")))
	require.True(t, timed.entitlementOf(bob.EndUser.EndUserID).ExpiresAt.Equal(expires.Add(-24*time.Hour)))
	var timeSpend models.TimeSpend
	require.NoError(t, timed.db.Take(&timeSpend, "end_user_id = ?", bob.EndUser.EndUserID).Error)
	require.EqualValues(t, 86400, timeSpend.Seconds)
	require.Equal(t, models.TimeSpendReasonRebind, timeSpend.Reason)
	require.Equal(t, termv1.Status_STATUS_DEVICE_QUOTA_FULL, timed.status(confirmed(accountIdentity("bob", password, "pc-3"))), "a day would use up the time left")
}

func TestDevicesAboveTheQuotaWaitRatherThanSwitch(t *testing.T) {
	h := newHarness(t, midMonth)
	alice := h.createAccount("alice")
	editionID := "edition-duo"
	require.NoError(t, h.db.Create(&models.Edition{EditionID: editionID, AppID: lineID, Rank: 1, Code: "duo", Name: "Duo", Kind: "sale", DeviceBonus: 1}).Error)
	expires := h.now.Add(24 * time.Hour)
	require.NoError(t, h.db.Model(&models.Entitlement{}).Where("end_user_id = ?", alice.EndUser.EndUserID).
		Updates(map[string]any{"active_edition_id": editionID, "expires_at": expires, "active_tier": models.TimeTierDays}).Error)
	h.mustSignIn(accountIdentity("alice", password, "pc-1"))
	h.mustSignIn(accountIdentity("alice", password, "pc-2"))

	// The edition lapses with the time: one slot, two bound devices.
	h.now = h.now.Add(48 * time.Hour)
	require.Equal(t, termv1.Status_STATUS_DEVICE_QUOTA_FULL, h.status(confirmed(accountIdentity("alice", password, "pc-3"))))
	require.EqualValues(t, 2, h.liveChains(alice.EndUser.EndUserID), "nobody was switched out")
	require.Equal(t, termv1.Status_STATUS_SUCCESS, h.status(accountIdentity("alice", password, "pc-1")), "bound devices sign in as before")
}

func TestARestrictionClosesFreeSwitchesAndLeavesPaidOnes(t *testing.T) {
	h := newHarness(t, midMonth)
	alice := h.createAccount("alice")
	h.mustSignIn(accountIdentity("alice", password, "pc-1"))
	owner := alice.EndUser.EndUserID
	require.NoError(t, h.db.Create(&models.EnforcementRecord{
		RecordID: "restrict-1", EndUserID: &owner, AppID: lineID, Action: models.EnforceRestrictDevice,
		TriggeredByTag: models.EnforceTagCardRevoke, OccurredAt: h.now, Status: models.EnforceStatusActive,
	}).Error)

	require.Equal(t, termv1.Status_STATUS_DEVICE_QUOTA_FULL, h.status(confirmed(accountIdentity("alice", password, "pc-2"))), "the free code stays unused")
	require.Zero(t, h.entitlementOf(owner).RebindFreeUsed)
	card := h.mintRebindCard()
	h.mustSignIn(withCard(accountIdentity("alice", password, "pc-2"), card))
	require.Equal(t, termv1.Status_STATUS_SUCCESS, h.status(accountIdentity("alice", password, "pc-2")), "a bound device is no switch")

	_, err := services.NewRiskService(h.db).ReleaseRecord(lineID, owner, "restrict-1", h.now)
	require.NoError(t, err)
	h.mustSignIn(confirmed(accountIdentity("alice", password, "pc-3")))
	require.Equal(t, 1, h.entitlementOf(owner).RebindFreeUsed, "released, the free code works again")
}

func TestRebindCardsNeitherSignInNorRedeem(t *testing.T) {
	h := newHarness(t, midMonth)
	card := h.mintRebindCard()
	require.Equal(t, termv1.Status_STATUS_AUTH_FAILED, h.status(cardIdentity(card, "pc-1")))
}
