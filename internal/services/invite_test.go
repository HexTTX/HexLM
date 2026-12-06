package services

import (
	"strings"
	"testing"
	"time"

	"hexlm/config"
	"hexlm/database/models"
	"hexlm/internal/kit"

	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

// setupInviteTest is the sign-up line with invites on: two hours a reward, two a month.
func setupInviteTest(t *testing.T) *gorm.DB {
	t.Helper()
	db, _ := setupSignUpTest(t, 10, models.SignupPolicy{InviteEnabled: true, InviteMinutes: 120, InviteCoin: 40, InviteMonthlyCap: 2})
	require.NoError(t, db.AutoMigrate(&models.Purchase{}, &models.RedeemCode{}, &models.InviteReward{}, &models.Appeal{}, &models.ReissueCredential{}))
	return db
}

func signUpInvited(t *testing.T, db *gorm.DB, email, code string) *Identity {
	t.Helper()
	contact, err := NewCodeContact(kit.ContactEmail, email)
	require.NoError(t, err)
	var app models.App
	require.NoError(t, db.Take(&app, "app_id = ?", "line-1").Error)
	identity, _, err := NewIdentityService(db).SignUp(SignUpInput{App: &app, Contact: contact, Password: "Correct-Horse-9", InviteCode: code, Now: identityTestNow})
	require.NoError(t, err)
	return identity
}

func invitedBy(t *testing.T, db *gorm.DB, endUserID string) *string {
	t.Helper()
	var endUser models.EndUser
	require.NoError(t, db.Take(&endUser, "end_user_id = ?", endUserID).Error)
	return endUser.InvitedBy
}

func rewardOf(t *testing.T, db *gorm.DB, inviteeID string) models.InviteReward {
	t.Helper()
	var reward models.InviteReward
	require.NoError(t, db.Take(&reward, "invitee_id = ?", inviteeID).Error)
	return reward
}

func TestAnIdentityGetsOneCodeAndASignUpRemembersWhoseCodeItCarried(t *testing.T) {
	db := setupInviteTest(t)
	amy, _ := signUp(t, db, "line-1", "amy@example.com", identityTestNow)

	info, err := NewInviteService(db).Info(amy, identityTestNow)
	require.NoError(t, err)
	require.True(t, info.Enabled)
	require.Len(t, info.Code, inviteCodeLength)
	for _, char := range info.Code {
		require.True(t, strings.ContainsRune(inviteCodeAlphabet, char), info.Code)
	}
	again, err := NewInviteService(db).Info(amy, identityTestNow)
	require.NoError(t, err)
	require.Equal(t, info.Code, again.Code, "the code is made once")

	bob := signUpInvited(t, db, "bob@example.com", " "+strings.ToLower(info.Code)+" ")
	require.Equal(t, amy.EndUser.EndUserID, *invitedBy(t, db, bob.EndUser.EndUserID), "case and spaces do not matter")
	carol := signUpInvited(t, db, "carol@example.com", "WRONGCDE")
	require.Nil(t, invitedBy(t, db, carol.EndUser.EndUserID), "a wrong code signs up all the same")

	require.NoError(t, db.Model(&models.SignupPolicy{}).Where("app_id = ?", "line-1").Update("invite_enabled", false).Error)
	dave := signUpInvited(t, db, "dave@example.com", info.Code)
	require.Nil(t, invitedBy(t, db, dave.EndUser.EndUserID), "a line with invites off records nobody")
	off, err := NewInviteService(db).Info(amy, identityTestNow)
	require.NoError(t, err)
	require.False(t, off.Enabled)
	require.Empty(t, off.Code)

	organization := "org-1"
	member := &Identity{EndUser: amy.EndUser, Credential: models.Credential{OrganizationID: &organization}}
	enterprise, err := NewInviteService(db).Info(member, identityTestNow)
	require.NoError(t, err)
	require.False(t, enterprise.Enabled, "an enterprise identity has no code")
}

func TestTheFirstPaymentOfAnInviteeRewardsItsInviterOnce(t *testing.T) {
	db := setupInviteTest(t)
	amy, _ := signUp(t, db, "line-1", "amy@example.com", identityTestNow)
	info, err := NewInviteService(db).Info(amy, identityTestNow)
	require.NoError(t, err)
	invitees := map[string]*Identity{}
	for _, name := range []string{"bob", "carol", "dave", "erin", "frank"} {
		invitees[name] = signUpInvited(t, db, name+"@example.com", info.Code)
	}
	pay := func(name string, at time.Time) models.InviteReward {
		t.Helper()
		require.NoError(t, db.Transaction(func(tx *gorm.DB) error {
			return rewardInviterInTx(tx, "line-1", invitees[name].EndUser.EndUserID, at)
		}))
		return rewardOf(t, db, invitees[name].EndUser.EndUserID)
	}

	bob := pay("bob", identityTestNow)
	require.Equal(t, models.InviteRewardIssued, bob.Status)
	require.Equal(t, amy.EndUser.EndUserID, bob.InviterID)
	var batch models.Purchase
	require.NoError(t, db.Take(&batch, "purchase_id = ?", *bob.PurchaseID).Error)
	require.Equal(t, models.PurchaseChannelInvite, batch.Channel)
	require.Equal(t, amy.EndUser.EndUserID, *batch.EndUserID)
	require.Equal(t, models.TimeTierCustom+":120", batch.ItemCode)
	require.Zero(t, batch.AmountMinor)
	var cards []models.RedeemCode
	require.NoError(t, db.Find(&cards, "purchase_id = ?", batch.PurchaseID).Error)
	require.Len(t, cards, 1)
	require.Equal(t, models.RedeemCodeKindTrial, cards[0].Kind)

	// Paying again rewards nothing more.
	pay("bob", identityTestNow.Add(time.Hour))
	var rows int64
	require.NoError(t, db.Model(&models.InviteReward{}).Where("invitee_id = ?", invitees["bob"].EndUser.EndUserID).Count(&rows).Error)
	require.EqualValues(t, 1, rows)

	require.Equal(t, models.InviteRewardIssued, pay("carol", identityTestNow).Status)
	require.Equal(t, models.InviteRewardMonthFull, pay("dave", identityTestNow).Status, "two a month")

	// Signed in on one device with the inviter: no reward.
	for _, owner := range []string{amy.EndUser.EndUserID, invitees["erin"].EndUser.EndUserID} {
		require.NoError(t, db.Create(&models.ReissueCredential{ChainID: "chain-" + owner, ReissueKeyID: "key-" + owner, EndUserID: owner, AppID: "line-1", DeviceID: "shared-pc",
			ExpiresAt: identityTestNow.AddDate(0, 0, 30), CreatedAt: identityTestNow}).Error)
	}
	nextMonth := identityTestNow.AddDate(0, 1, 0)
	require.Equal(t, models.InviteRewardSameDevice, pay("erin", nextMonth).Status)

	// A full trial cap does not block or forfeit a paid referral's invite reward.
	config.ConfigData.CardIssue.TrialCap = 1
	_, err = NewTrialCardService(db).Issue(IssueTrialCardsInput{AppID: "line-1", ItemCode: models.TimeTierCustom + ":60", Count: 1, Now: nextMonth})
	require.NoError(t, err)
	require.Equal(t, models.InviteRewardIssued, pay("frank", nextMonth).Status)

	info, err = NewInviteService(db).Info(amy, identityTestNow)
	require.NoError(t, err)
	require.EqualValues(t, 5, info.Invited)
	require.EqualValues(t, 3, info.Rewarded)
	require.EqualValues(t, 2, info.Skipped)
	require.Zero(t, info.MonthLeft)
	require.Len(t, info.Cards, 3, "the reward cards it can still redeem")

	counts, err := NewEndUserAdminService(db).InvitesOf("line-1", amy.EndUser.EndUserID, identityTestNow)
	require.NoError(t, err)
	require.EqualValues(t, 5, counts.Invited)
	require.EqualValues(t, 3, counts.Rewarded)
	require.Nil(t, counts.InvitedBy)
	counts, err = NewEndUserAdminService(db).InvitesOf("line-1", invitees["bob"].EndUser.EndUserID, identityTestNow)
	require.NoError(t, err)
	require.NotNil(t, counts.InvitedBy)
	require.Equal(t, amy.EndUser.EndUserID, counts.InvitedBy.ID)
}

func TestAnInviteRewardFollowsTheLinesBillingAxis(t *testing.T) {
	policy := models.SignupPolicy{InviteMinutes: 90, InviteCoin: 40}
	itemType, itemCode, ok := inviteRewardItem(policy, models.BillingModePoints)
	require.True(t, ok)
	require.Equal(t, models.ItemTypeCoin, itemType)
	grant, err := ParseItemCode(itemCode)
	require.NoError(t, err)
	require.EqualValues(t, 40, grant.Coins)
	itemType, itemCode, ok = inviteRewardItem(policy, models.BillingModeTime)
	require.True(t, ok)
	require.Equal(t, models.ItemTypeTime, itemType)
	grant, err = ParseItemCode(itemCode)
	require.NoError(t, err)
	require.EqualValues(t, 90*60, grant.Seconds)
	_, _, ok = inviteRewardItem(models.SignupPolicy{}, models.BillingModeTime)
	require.False(t, ok, "no amount, no reward")
}

func TestPaidInviteRewardIsNotBlockedByOldOrFullCoinSignupGifts(t *testing.T) {
	db, _ := setupSignUpTest(t, 2, models.SignupPolicy{GiftEnabled: true, GiftCoin: 50, InviteEnabled: true, InviteCoin: 40, InviteMonthlyCap: 5})
	require.NoError(t, db.AutoMigrate(&models.Purchase{}, &models.RedeemCode{}, &models.InviteReward{}, &models.Appeal{}, &models.ReissueCredential{}))

	// Fill coin-line with 210 old (>30d) unspent coin gifts and 2 live recent gifts (hitting cap=2).
	oldTime := identityTestNow.AddDate(0, 0, -45)
	for i := range 210 {
		id := "dormant-coin-" + strings.Repeat("0", 3-len(string(rune('0'+i%10)))) + string(rune('a'+i/26)) + string(rune('a'+i%26))
		require.NoError(t, db.Create(&models.Entitlement{
			EntitlementID: "ent-" + id, AppID: "coin-line", EndUserID: id,
			CoinBalance: 50, TrialGrant: true, CreatedAt: oldTime, UpdatedAt: oldTime,
		}).Error)
	}
	inviter, gifted := signUp(t, db, "coin-line", "inviter@example.com", identityTestNow)
	require.True(t, gifted)
	info, err := NewInviteService(db).Info(inviter, identityTestNow)
	require.NoError(t, err)

	contact, err := NewCodeContact(kit.ContactEmail, "buyer@example.com")
	require.NoError(t, err)
	var coinApp models.App
	require.NoError(t, db.Take(&coinApp, "app_id = ?", "coin-line").Error)
	invitee, gifted, err := NewIdentityService(db).SignUp(SignUpInput{
		App: &coinApp, Contact: contact, Password: "Correct-Horse-9", InviteCode: info.Code, Now: identityTestNow,
	})
	require.NoError(t, err)
	require.True(t, gifted, "cap=2 now full with 2 recent gifts")

	// Even with TrialCap completely saturated by recent signup gifts, a paid referral still issues
	// its InviteReward and records TriggerPurchaseID.
	triggerID := "puTriggerCoin00001"
	require.NoError(t, db.Transaction(func(tx *gorm.DB) error {
		return rewardInviterInTx(tx, "coin-line", invitee.EndUser.EndUserID, identityTestNow, triggerID)
	}))
	reward := rewardOf(t, db, invitee.EndUser.EndUserID)
	require.Equal(t, models.InviteRewardIssued, reward.Status)
	require.NotNil(t, reward.TriggerPurchaseID)
	require.Equal(t, triggerID, *reward.TriggerPurchaseID)
	require.NotNil(t, reward.PurchaseID)
}
