package services

import (
	"strings"
	"testing"
	"time"

	"github.com/HexTTX/HexLM/sdk/go/termcrypto"
	"hexlm/database/models"
	"hexlm/internal/termkeys"
	"hexlm/internal/termsession"

	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func setupEndUserAdminTestDB(t *testing.T) *gorm.DB {
	t.Helper()
	useFastIdentityKdf(t, 8)
	db := setupIdentityServiceTestDB(t)
	require.NoError(t, db.AutoMigrate(&models.App{}, &models.Purchase{}, &models.WebhookConfig{}, &models.WebhookDelivery{}, &models.LevelPolicy{}, &models.LevelCredit{}, &models.LevelTrial{}, &models.LevelLedger{}, &models.ActiveDay{}, &models.InviteReward{}, &models.Appeal{}, &models.Session{}, &models.LoginLog{}))
	return db
}

// endUserFixture creates an identity and lets the test shape what it holds.
func endUserFixture(t *testing.T, db *gorm.DB, input CreateEndUserInput, change func(*models.Entitlement)) string {
	t.Helper()
	if input.AppID == "" {
		input.AppID = "line-1"
	}
	if input.Now.IsZero() {
		input.Now = identityTestNow
	}
	identity, err := NewIdentityService(db).CreateEndUser(input)
	require.NoError(t, err)
	if change != nil {
		entitlement := identity.Entitlement
		change(&entitlement)
		require.NoError(t, db.Save(&entitlement).Error)
	}
	return identity.EndUser.EndUserID
}

func TestEndUserListFiltersByStateModeAndSearch(t *testing.T) {
	db := setupEndUserAdminTestDB(t)
	service := NewEndUserAdminService(db)
	now := identityTestNow
	future, past := now.Add(time.Hour), now.Add(-time.Hour)
	card := testCardCode(t, "list-card")

	active := endUserFixture(t, db, CreateEndUserInput{Mode: models.EndUserModeAccount, UserName: "alice", Email: "alice@example.com", Password: "Correct-Horse-9", Now: now.Add(-3 * time.Hour)}, func(e *models.Entitlement) {
		e.ExpiresAt, e.ActiveTier = &future, models.TimeTierMonth
	})
	coins := endUserFixture(t, db, CreateEndUserInput{Mode: models.EndUserModeOneCard, CardCode: card, Now: now.Add(-2 * time.Hour)}, func(e *models.Entitlement) {
		e.CoinBalance = 5
	})
	pausedInput := dogInput("DOG-7")
	pausedInput.Now = now.Add(-time.Hour)
	paused := endUserFixture(t, db, pausedInput, func(e *models.Entitlement) {
		e.ExpiresAt, e.FreezeUntil, e.CoinBalance = &future, &future, 3
	})
	expired := endUserFixture(t, db, CreateEndUserInput{Mode: models.EndUserModeOAuthID, Now: now}, func(e *models.Entitlement) {
		e.ExpiresAt = &past
	})
	endUserFixture(t, db, CreateEndUserInput{AppID: "line-2", Mode: models.EndUserModeOAuthID}, nil)
	_, err := NewEnforcementService(db).Hold("line-1", expired, now)
	require.NoError(t, err)

	list := func(filter EndUserListFilter) []string {
		t.Helper()
		filter.AppIDs, filter.Now = []string{"line-1"}, now
		items, total, err := service.List(filter)
		require.NoError(t, err)
		require.EqualValues(t, len(items), total)
		ids := make([]string, len(items))
		for i, item := range items {
			ids[i] = item.ID
		}
		return ids
	}
	require.Equal(t, []string{expired, paused, coins, active}, list(EndUserListFilter{}), "newest first")
	require.ElementsMatch(t, []string{active, coins}, list(EndUserListFilter{Status: EndUserStateActive}), "coins keep an identity active")
	require.Equal(t, []string{paused}, list(EndUserListFilter{Status: EndUserStatePaused}), "paused wins over coins")
	require.Equal(t, []string{expired}, list(EndUserListFilter{Status: EndUserStateExpired}))
	require.Equal(t, []string{expired}, list(EndUserListFilter{Status: EndUserFilterHeld}))
	require.Equal(t, []string{paused}, list(EndUserListFilter{Mode: models.EndUserModeHardKey}))
	require.Equal(t, []string{active}, list(EndUserListFilter{Field: EndUserSearchUserName, Keyword: "lic"}))
	require.Equal(t, []string{active}, list(EndUserListFilter{Field: EndUserSearchEmail, Keyword: "ALICE@example.com"}))
	require.Empty(t, list(EndUserListFilter{Field: EndUserSearchEmail, Keyword: "alice"}), "contacts only match exactly")
	require.Equal(t, []string{coins}, list(EndUserListFilter{Field: EndUserSearchCard, Keyword: card}))
	require.Equal(t, []string{paused}, list(EndUserListFilter{Field: EndUserSearchDog, Keyword: "dog-7"}))
	require.Equal(t, []string{expired}, list(EndUserListFilter{Field: EndUserSearchID, Keyword: expired}))

	items, total, err := service.List(EndUserListFilter{AppIDs: []string{"line-1"}, Page: 2, PageSize: 3, Now: now})
	require.NoError(t, err)
	require.EqualValues(t, 4, total)
	require.Len(t, items, 1)
	require.Equal(t, active, items[0].ID)

	for _, filter := range []EndUserListFilter{{Status: "banned"}, {Mode: "guest"}, {Field: "nickname", Keyword: "x"}} {
		filter.AppIDs = []string{"line-1"}
		_, _, err := service.List(filter)
		require.ErrorIs(t, err, ErrEndUserFilterInvalid)
	}
}

func TestEndUserListItemsMaskContactsAndReportState(t *testing.T) {
	db := setupEndUserAdminTestDB(t)
	service := NewEndUserAdminService(db)
	future := identityTestNow.Add(time.Hour)
	id := endUserFixture(t, db, CreateEndUserInput{Mode: models.EndUserModeAccount, Email: "Bob@Example.com", Phone: "13800001234", Password: "Correct-Horse-9"}, func(e *models.Entitlement) {
		e.ActiveTier, e.TrialGrant = models.TimeTierLife, true
		e.FreezeUntil = &future
	})

	items, _, err := service.List(EndUserListFilter{AppIDs: []string{"line-1"}, Now: identityTestNow})
	require.NoError(t, err)
	require.Len(t, items, 1)
	item := items[0]
	require.Equal(t, id, item.ID)
	require.Nil(t, item.UserName)
	require.NotContains(t, item.EmailMasked, "bob@example.com")
	require.Contains(t, item.EmailMasked, "*")
	require.Equal(t, "138****1234", item.PhoneMasked)
	require.True(t, item.Entitlement.Permanent)
	require.True(t, item.Entitlement.TrialGrant)
	require.Equal(t, EndUserStatePaused, item.State)
	require.False(t, item.Held)
}

func TestEndUserProfileRedemptionsAndSessions(t *testing.T) {
	db := setupEndUserAdminTestDB(t)
	service := NewEndUserAdminService(db)
	id := endUserFixture(t, db, CreateEndUserInput{Mode: models.EndUserModeAccount, UserName: "carol", Password: "Correct-Horse-9"}, nil)
	_, err := NewEnforcementService(db).Hold("line-1", id, identityTestNow)
	require.NoError(t, err)

	purchase := createTestPurchase(t, db, models.Purchase{
		AppID: "line-1", Channel: models.PurchaseChannelStore, ItemType: models.ItemTypeTime, ItemCode: models.TimeTierMonth, AmountMinor: 2990,
	})
	redeemedAt := identityTestNow.Add(-time.Hour)
	require.NoError(t, db.Create(&models.RedeemCode{
		RedeemCodeID: "card-1", PurchaseID: purchase.PurchaseID, AppID: "line-1", CodeHash: "hash-card-1", Kind: models.RedeemCodeKindPaid,
		CreatedAt: identityTestNow.Add(-24 * time.Hour), ExpiresAt: identityTestNow.Add(24 * time.Hour), RedeemedByEndUserID: &id, RedeemedAt: &redeemedAt,
	}).Error)
	seedTerminalSessions(t, useSessionStore(t), []models.Session{
		{SessionID: "session-live", AppID: "line-1", UserID: id, SessionToken: "token-live", IP: "10.0.0.1", Status: models.SessionStatusOnline, LastHeartbeatAt: identityTestNow.Add(-time.Minute)},
		{SessionID: "session-stale", AppID: "line-1", UserID: id, SessionToken: "token-stale", Status: models.SessionStatusOnline, LastHeartbeatAt: identityTestNow.Add(-time.Hour)},
	}...)

	profile, err := service.Profile("line-1", id, identityTestNow)
	require.NoError(t, err)
	require.True(t, profile.Held)
	require.NotNil(t, profile.Hold)
	require.True(t, profile.HasPassword)
	require.Equal(t, "carol", *profile.UserName)
	require.Nil(t, profile.ActiveEditionName, "no edition, no name")
	_, err = service.Profile("line-2", id, identityTestNow)
	require.ErrorIs(t, err, ErrEndUserNotFound)

	redemptions, err := service.Redemptions("line-1", id)
	require.NoError(t, err)
	require.Equal(t, []EndUserRedemption{{
		RedeemCodeID: "card-1", PurchaseID: purchase.PurchaseID, Kind: models.RedeemCodeKindPaid, RedeemedAt: redemptions[0].RedeemedAt,
		OrderNo: purchase.DisplayCode, Source: CardBatchSourceShop, ItemType: models.ItemTypeTime, ItemCode: models.TimeTierMonth,
		Grant: &CardBatchGrant{Kind: GrantTime, Tier: models.TimeTierMonth, Minutes: 30 * 24 * 60},
	}}, redemptions)

	enforcements, err := service.Enforcements("line-1", id)
	require.NoError(t, err)
	require.Len(t, enforcements, 1)

	sessions, err := service.Sessions("line-1", id, identityTestNow)
	require.NoError(t, err)
	require.Len(t, sessions, 2)
	require.Equal(t, SessionStatusOnline, sessions[0].Status)
	require.Equal(t, "内网地址", sessions[0].Location)
	require.Equal(t, SessionStatusLost, sessions[1].Status, "a session whose heartbeat stopped reads as lost")

	appID, err := service.AppIDOf(id)
	require.NoError(t, err)
	require.Equal(t, "line-1", appID)
	_, err = service.AppIDOf("missing")
	require.ErrorIs(t, err, ErrEndUserNotFound)
}

func TestEndUserExportCarriesPlaintextContactsButNoSecrets(t *testing.T) {
	db := setupEndUserAdminTestDB(t)
	service := NewEndUserAdminService(db)
	id := endUserFixture(t, db, CreateEndUserInput{Mode: models.EndUserModeAccount, Email: "dave@example.com", Phone: "+8613900001111", Password: "Correct-Horse-9"}, func(e *models.Entitlement) {
		e.CoinBalance = 10
	})
	_, err := NewEntitlementService(db).DeductCoins(CoinDeductInput{AppID: "line-1", EndUserID: id, OpID: "op-1", Amount: 4, Now: identityTestNow})
	require.NoError(t, err)

	export, err := service.Export("line-1", id, identityTestNow)
	require.NoError(t, err)
	require.Equal(t, id, export.Identity.ID)
	require.Equal(t, "dave@example.com", export.Credential.Email)
	require.Equal(t, "+8613900001111", export.Credential.Phone)
	require.True(t, export.Credential.HasPassword)
	require.False(t, export.Credential.HasCard)
	require.EqualValues(t, 6, export.Entitlement.CoinBalance)
	require.Len(t, export.CoinSpends, 1)
	require.Empty(t, export.Redemptions)
}

func TestOwnerAppIDsListsOwnedLines(t *testing.T) {
	db := setupEndUserAdminTestDB(t)
	require.NoError(t, db.Create(&[]models.App{
		{AppID: "line-a", UserID: "owner-1", Name: "A"},
		{AppID: "line-b", UserID: "owner-2", Name: "B"},
	}).Error)
	appIDs, err := NewEndUserAdminService(db).OwnerAppIDs("owner-1")
	require.NoError(t, err)
	require.Equal(t, []string{"line-a"}, appIDs)
}

func TestResetPasswordAppliesToAccountsOnly(t *testing.T) {
	db := setupEndUserAdminTestDB(t)
	service := NewIdentityService(db)
	account := endUserFixture(t, db, CreateEndUserInput{Mode: models.EndUserModeAccount, UserName: "erin", Password: "Correct-Horse-9"}, nil)
	oauth := endUserFixture(t, db, CreateEndUserInput{Mode: models.EndUserModeOAuthID}, nil)

	require.NoError(t, service.ResetPassword("line-1", account, "Fresh-Horse-7", identityTestNow))
	identity, err := service.Get("line-1", account)
	require.NoError(t, err)
	ok, err := service.VerifyPassword(identity, "Fresh-Horse-7")
	require.NoError(t, err)
	require.True(t, ok)

	require.Error(t, service.ResetPassword("line-1", account, "weak", identityTestNow))
	require.ErrorIs(t, service.ResetPassword("line-1", oauth, "Fresh-Horse-7", identityTestNow), ErrPasswordNotApplicable)
	require.ErrorIs(t, service.ResetPassword("line-2", account, "Fresh-Horse-7", identityTestNow), ErrEndUserNotFound)
}

func TestReportLostDogClearsTheDogOnce(t *testing.T) {
	db := setupEndUserAdminTestDB(t)
	service := NewIdentityService(db)
	hardkey := endUserFixture(t, db, dogInput("DOG-LOST"), nil)
	account := endUserFixture(t, db, CreateEndUserInput{Mode: models.EndUserModeAccount, UserName: "frank", Password: "Correct-Horse-9"}, nil)

	require.NoError(t, service.ReportLostDog("line-1", hardkey, identityTestNow))
	_, err := service.FindByDogID("line-1", testDogKey("DOG-LOST"))
	require.ErrorIs(t, err, ErrEndUserNotFound, "the lost dog signs nobody in")
	_, err = service.FindByDogSerial("line-1", "DOG-LOST")
	require.ErrorIs(t, err, ErrEndUserNotFound, "its serial goes with it")
	require.ErrorIs(t, service.ReportLostDog("line-1", hardkey, identityTestNow), ErrDogNotBound)
	require.ErrorIs(t, service.ReportLostDog("line-1", account, identityTestNow), ErrDogNotBound)
}

func TestSwapDogBindsTheNewDogAndEndsTheChains(t *testing.T) {
	db := setupEndUserAdminTestDB(t)
	service := NewIdentityService(db)
	app := models.App{AppID: "line-1", UserID: "owner", Name: "Line"}
	require.NoError(t, db.Session(&gorm.Session{SkipHooks: true}).Create(&app).Error)
	hardkey := endUserFixture(t, db, dogInput("DOG-OLD"), nil)
	endUserFixture(t, db, dogInput("DOG-TAKEN"), nil)
	account := endUserFixture(t, db, CreateEndUserInput{Mode: models.EndUserModeAccount, UserName: "hank", Password: "Correct-Horse-9"}, nil)
	_, err := NewDeviceChainService(db).OpenChain(OpenChainInput{App: &app, EndUserID: hardkey, DeviceID: testDogKey("DOG-OLD"), Now: identityTestNow})
	require.NoError(t, err)

	// A lost dog is swapped like one still in hand.
	require.NoError(t, service.ReportLostDog("line-1", hardkey, identityTestNow))
	swapped, err := service.SwapDog("line-1", hardkey, DogInput{Serial: " dog-new ", PublicKey: strings.ToUpper(testDogKey("DOG-NEW")), KeyVer: "ED25519"}, identityTestNow)
	require.NoError(t, err)
	require.Equal(t, "DOG-NEW", *swapped.Credential.DogSerial)
	require.Equal(t, testDogKey("DOG-NEW"), *swapped.Credential.DogID)
	require.Equal(t, termcrypto.DogKeyEd25519, *swapped.Credential.DogKeyVer)
	found, err := service.FindByDogSerial("line-1", "DOG-NEW")
	require.NoError(t, err)
	require.Equal(t, hardkey, found.EndUser.EndUserID)
	live, err := NewDeviceChainService(db).CountLiveChains(hardkey, identityTestNow)
	require.NoError(t, err)
	require.Zero(t, live)

	_, err = service.SwapDog("line-1", hardkey, DogInput{Serial: "DOG-TAKEN", PublicKey: testDogKey("DOG-X"), KeyVer: "ed25519"}, identityTestNow)
	require.ErrorIs(t, err, ErrDogSerialTaken)
	_, err = service.SwapDog("line-1", hardkey, DogInput{Serial: "DOG-X", PublicKey: testDogKey("DOG-TAKEN"), KeyVer: "ed25519"}, identityTestNow)
	require.ErrorIs(t, err, ErrDogIDTaken)
	_, err = service.SwapDog("line-1", hardkey, DogInput{Serial: "DOG-X", PublicKey: "beef", KeyVer: "ed25519"}, identityTestNow)
	require.ErrorIs(t, err, termkeys.ErrDogKeyInvalid)
	_, err = service.SwapDog("line-1", account, DogInput{Serial: "DOG-X", PublicKey: testDogKey("DOG-X"), KeyVer: "ed25519"}, identityTestNow)
	require.ErrorIs(t, err, ErrNotHardKey)
}

func TestEraseDeletesTheIdentityAndUnlinksSharedFacts(t *testing.T) {
	db := setupEndUserAdminTestDB(t)
	service := NewIdentityService(db)
	id := endUserFixture(t, db, CreateEndUserInput{Mode: models.EndUserModeAccount, UserName: "gina", Password: "Correct-Horse-9"}, func(e *models.Entitlement) {
		e.CoinBalance = 5
	})
	_, err := NewEntitlementService(db).DeductCoins(CoinDeductInput{AppID: "line-1", EndUserID: id, OpID: "op-1", Amount: 1, Now: identityTestNow})
	require.NoError(t, err)
	redeemedAt := identityTestNow
	require.NoError(t, db.Create(&models.RedeemCode{
		RedeemCodeID: "card-erase", PurchaseID: "order", AppID: "line-1", CodeHash: "hash-erase", Kind: models.RedeemCodeKindPaid,
		CreatedAt: identityTestNow, ExpiresAt: identityTestNow.Add(time.Hour), RedeemedByEndUserID: &id, RedeemedAt: &redeemedAt,
	}).Error)
	sessionStore := useSessionStore(t)
	seedTerminalSessions(t, sessionStore, models.Session{SessionID: "session-erase", AppID: "line-1", UserID: id, Status: models.SessionStatusOnline, LastHeartbeatAt: identityTestNow})
	require.NoError(t, db.Create(&models.LoginLog{AppID: "line-1", UserID: id, Username: "gina", IP: "10.0.0.1"}).Error)
	enforcement := NewEnforcementService(db)
	_, err = enforcement.Hold("line-1", id, identityTestNow)
	require.NoError(t, err)

	require.ErrorIs(t, service.Erase("line-1", id, identityTestNow), ErrEraseBlocked, "a running hold blocks erasure")
	require.NoError(t, enforcement.Release("line-1", id, identityTestNow))
	require.NoError(t, service.Erase("line-1", id, identityTestNow))

	for name, model := range map[string]any{
		"end_users": &models.EndUser{}, "credentials": &models.Credential{}, "entitlements": &models.Entitlement{},
	} {
		var count int64
		require.NoError(t, db.Model(model).Where("end_user_id = ?", id).Count(&count).Error, name)
		require.Zero(t, count, name)
	}
	require.Empty(t, sessionStore.List(termsession.Match{EndUserID: id}, identityTestNow), "erasure takes the sessions")
	for name, model := range map[string]any{"login_logs": &models.LoginLog{}} {
		var count int64
		require.NoError(t, db.Model(model).Where("user_id = ?", id).Count(&count).Error, name)
		require.Zero(t, count, name)
	}
	var card models.RedeemCode
	require.NoError(t, db.Where("redeem_code_id = ?", "card-erase").Take(&card).Error)
	require.Nil(t, card.RedeemedByEndUserID)
	require.NotNil(t, card.RedeemedAt, "the redemption itself stays")
	var spend models.CoinSpend
	require.NoError(t, db.Where("op_id = ?", "op-1").Take(&spend).Error)
	require.Nil(t, spend.EndUserID)
	var record models.EnforcementRecord
	require.NoError(t, db.Take(&record).Error)
	require.Nil(t, record.EndUserID)
	require.ErrorIs(t, service.Erase("line-1", id, identityTestNow), ErrEndUserNotFound)
}

func TestEraseDeletesLevelRowsAndUnlinksPurchasesAppealsAndInvites(t *testing.T) {
	db := setupEndUserAdminTestDB(t)
	service := NewIdentityService(db)
	id := endUserFixture(t, db, CreateEndUserInput{Mode: models.EndUserModeAccount, UserName: "ivan", Password: "Correct-Horse-9"}, nil)
	other := endUserFixture(t, db, CreateEndUserInput{Mode: models.EndUserModeAccount, UserName: "olga", Password: "Correct-Horse-9"}, nil)
	inviter := endUserFixture(t, db, CreateEndUserInput{Mode: models.EndUserModeAccount, UserName: "inez", Password: "Correct-Horse-9"}, nil)
	require.NoError(t, db.Model(&models.EndUser{}).Where("end_user_id = ?", other).Update("invited_by", id).Error)
	day := identityTestNow.Truncate(24 * time.Hour)
	for _, owner := range []string{id, other} {
		require.NoError(t, db.Create(&models.LevelLedger{LedgerID: "ledger-" + owner, AppID: "line-1", EndUserID: owner, SettleDay: day}).Error)
		require.NoError(t, db.Create(&models.ActiveDay{EndUserID: owner, Day: day, AppID: "line-1"}).Error)
		require.NoError(t, db.Create(&models.LevelCredit{CreditID: "credit-" + owner, AppID: "line-1", EndUserID: owner, PurchaseID: "p", CreatedAt: identityTestNow}).Error)
		require.NoError(t, db.Create(&models.LevelTrial{TrialID: "trial-" + owner, AppID: "line-1", EndUserID: owner, EditionID: "e", StartedAt: identityTestNow, EndsAt: identityTestNow}).Error)
	}
	owners := map[string]string{"erased": id, "other": other}
	for key, owner := range owners {
		require.NoError(t, db.Session(&gorm.Session{SkipHooks: true}).Create(&models.Purchase{PurchaseID: "purchase-" + key, AppID: "line-1", EndUserID: &owner}).Error)
		require.NoError(t, db.Session(&gorm.Session{SkipHooks: true}).Create(&models.Appeal{AppealID: "appeal-" + key, RecordID: "record-" + key, AppID: "line-1", EndUserID: &owner}).Error)
	}
	require.NoError(t, db.Create(&models.InviteReward{RewardID: "reward-as-inviter", AppID: "line-1", InviterID: id, InviteeID: other, Status: models.InviteRewardIssued, CreatedAt: identityTestNow}).Error)
	require.NoError(t, db.Create(&models.InviteReward{RewardID: "reward-as-invitee", AppID: "line-1", InviterID: inviter, InviteeID: id, Status: models.InviteRewardIssued, CreatedAt: identityTestNow}).Error)

	require.NoError(t, service.Erase("line-1", id, identityTestNow))

	for name, model := range map[string]any{
		"level_ledgers": &models.LevelLedger{}, "active_days": &models.ActiveDay{}, "level_credits": &models.LevelCredit{}, "level_trials": &models.LevelTrial{},
		"purchases": &models.Purchase{}, "appeals": &models.Appeal{},
	} {
		var count int64
		require.NoError(t, db.Model(model).Where("end_user_id = ?", id).Count(&count).Error, name)
		require.Zero(t, count, name)
		require.NoError(t, db.Model(model).Where("end_user_id = ?", other).Count(&count).Error, name)
		require.EqualValues(t, 1, count, "another identity's %s stay", name)
	}
	var purchase models.Purchase
	require.NoError(t, db.Where("purchase_id = ?", "purchase-erased").Take(&purchase).Error)
	require.Nil(t, purchase.EndUserID, "the purchase stays without its buyer")
	var appeal models.Appeal
	require.NoError(t, db.Where("appeal_id = ?", "appeal-erased").Take(&appeal).Error)
	require.Nil(t, appeal.EndUserID, "the appeal stays without its author")
	var invited models.EndUser
	require.NoError(t, db.Where("end_user_id = ?", other).Take(&invited).Error)
	require.Nil(t, invited.InvitedBy)
	var rewards []models.InviteReward
	require.NoError(t, db.Order("reward_id").Find(&rewards).Error)
	require.Len(t, rewards, 1, "only the inviter-side rewards go")
	require.Equal(t, "reward-as-invitee", rewards[0].RewardID)
}

func TestEndUserProfileNamesTheActiveEdition(t *testing.T) {
	db := setupEndUserAdminTestDB(t)
	require.NoError(t, db.AutoMigrate(&models.Edition{}))
	require.NoError(t, db.Create(&models.Edition{EditionID: "edition-pro", AppID: "line-1", Rank: 1, Code: "PRO", Name: "专业版", Kind: "tier"}).Error)
	editionID := "edition-pro"
	id := endUserFixture(t, db, CreateEndUserInput{Mode: models.EndUserModeOAuthID}, func(entitlement *models.Entitlement) {
		entitlement.ActiveEditionID = &editionID
	})

	profile, err := NewEndUserAdminService(db).Profile("line-1", id, identityTestNow)
	require.NoError(t, err)
	require.Equal(t, "专业版", *profile.ActiveEditionName)

	gone := "edition-deleted"
	require.NoError(t, db.Model(&models.Entitlement{}).Where("end_user_id = ?", id).Update("active_edition_id", gone).Error)
	profile, err = NewEndUserAdminService(db).Profile("line-1", id, identityTestNow)
	require.NoError(t, err)
	require.Nil(t, profile.ActiveEditionName, "a deleted edition has no name to show")
}

func TestEndUserDevicesSummarizeSlotsAndFreeSwitches(t *testing.T) {
	db := setupEndUserAdminTestDB(t)
	require.NoError(t, db.AutoMigrate(&models.EditionBase{}, &models.Edition{}))
	useSessionStore(t)
	app := models.App{AppID: "line-1", UserID: "owner", Name: "Line", DeviceQuota: 2}
	require.NoError(t, db.Session(&gorm.Session{SkipHooks: true}).Create(&app).Error)
	now := identityTestNow
	periodStart := FreeSwitchesAt(&app, &models.Entitlement{}, 0, now).PeriodStart
	lastSwitch := now.Add(-24 * time.Hour)
	id := endUserFixture(t, db, CreateEndUserInput{Mode: models.EndUserModeAccount, UserName: "erin", Password: "Correct-Horse-9"}, func(e *models.Entitlement) {
		e.RebindFreeUsed, e.RebindPeriodStart, e.RebindLastAt = 1, &periodStart, &lastSwitch
	})
	chains := NewDeviceChainService(db)
	first, err := chains.OpenChain(OpenChainInput{App: &app, EndUserID: id, DeviceID: "pc-1", DeviceLabel: " Office PC\t", Now: now.Add(-2 * time.Hour)})
	require.NoError(t, err)
	_, err = chains.OpenChain(OpenChainInput{App: &app, EndUserID: id, DeviceID: "pc-2", Now: now.Add(-time.Hour)})
	require.NoError(t, err)

	service := NewEndUserAdminService(db)
	devices, err := service.Devices("line-1", id, now)
	require.NoError(t, err)
	require.Len(t, devices.Items, 2)
	require.Equal(t, first.Chain.ChainID, devices.Items[0].ChainID, "earliest bound first")
	require.Equal(t, SessionStatusOffline, devices.Items[0].Status, "a bound device without a session is offline")
	require.Equal(t, "Office PC", devices.Items[0].DeviceInfo, "the reported name stays on the chain while offline")
	require.Nil(t, devices.Items[0].LastHeartbeatAt)
	summary := devices.Summary
	require.Equal(t, 2, summary.Bound)
	require.Equal(t, 2, *summary.Quota)
	require.Equal(t, 1, *summary.FreeUsed)
	require.Equal(t, 2, *summary.FreeQuota)
	require.NotNil(t, summary.NextFreeAt, "ten days must pass between free switches")
	require.True(t, summary.NextFreeAt.Equal(lastSwitch.AddDate(0, 0, 10)))

	require.NoError(t, service.UnbindDevice("line-1", id, first.Chain.ChainID, now))
	require.ErrorIs(t, service.UnbindDevice("line-1", id, first.Chain.ChainID, now), ErrDeviceNotBound)
	require.ErrorIs(t, service.UnbindDevice("line-2", id, "missing", now), ErrDeviceNotBound)
	devices, err = service.Devices("line-1", id, now)
	require.NoError(t, err)
	require.Len(t, devices.Items, 1)
	require.Equal(t, 1, *devices.Summary.FreeUsed, "unbinding takes no free switch")

	require.NoError(t, db.Model(&models.App{}).Where("app_id = ?", "line-1").Update("rebind_strategy", RebindStrategyPaid).Error)
	devices, err = service.Devices("line-1", id, now)
	require.NoError(t, err)
	require.NotNil(t, devices.Summary.Quota)
	require.Nil(t, devices.Summary.FreeUsed, "a line that only sells switches has no free ones to count")

	enterprise := endUserFixture(t, db, CreateEndUserInput{Mode: models.EndUserModeAccount, UserName: "frank", Password: "Correct-Horse-9", OrganizationID: "org-1"}, nil)
	devices, err = service.Devices("line-1", enterprise, now)
	require.NoError(t, err)
	require.Empty(t, devices.Items)
	require.Nil(t, devices.Summary.Quota, "the device quota does not bind enterprise identities")
	require.Nil(t, devices.Summary.FreeQuota)
}

func TestEndUserAdminListAndMatchingIDsIncludeNullExpiryZeroCoinUsersUnderExpired(t *testing.T) {
	db := setupEndUserAdminTestDB(t)
	service := NewEndUserAdminService(db)
	now := identityTestNow

	// A user with expires_at IS NULL and coin_balance == 0 must match status=expired (not dropped by SQL 3VL NULL).
	nullExpiryUser := endUserFixture(t, db, CreateEndUserInput{Mode: models.EndUserModeAccount, UserName: "null-exp", Password: "Correct-Horse-9"}, nil)
	activeUser := endUserFixture(t, db, CreateEndUserInput{Mode: models.EndUserModeAccount, UserName: "has-coins", Password: "Correct-Horse-9"}, func(e *models.Entitlement) {
		e.CoinBalance = 10
	})

	expiredItems, total, err := service.List(EndUserListFilter{AppIDs: []string{"line-1"}, Status: EndUserStateExpired, Now: now})
	require.NoError(t, err)
	require.EqualValues(t, 1, total)
	require.Len(t, expiredItems, 1)
	require.Equal(t, nullExpiryUser, expiredItems[0].ID)

	expiredIDs, err := service.MatchingIDs(EndUserListFilter{AppIDs: []string{"line-1"}, Status: EndUserStateExpired, Now: now})
	require.NoError(t, err)
	require.Equal(t, []string{nullExpiryUser}, expiredIDs)

	activeIDs, err := service.MatchingIDs(EndUserListFilter{AppIDs: []string{"line-1"}, Status: EndUserStateActive, Now: now})
	require.NoError(t, err)
	require.Equal(t, []string{activeUser}, activeIDs)
}
