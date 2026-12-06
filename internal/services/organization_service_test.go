package services

import (
	"context"
	"errors"
	"testing"
	"time"

	"hexlm/database/core"
	"hexlm/database/models"
	"hexlm/internal/termsession"

	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

const orgTestLine = "line-org"

func setupOrganizationTest(t *testing.T) (*gorm.DB, *OrganizationService, *models.App) {
	t.Helper()
	db := setupIdentityServiceTestDB(t)
	require.NoError(t, db.AutoMigrate(&models.App{}, &models.EditionBase{}, &models.LoginLog{}, &models.User{}, &models.Session{}))
	core.InitMemoryCache()
	t.Cleanup(termsession.SetDefault(termsession.NewMemoryStore()))
	day := 24 * 3600
	app := &models.App{AppID: orgTestLine, UserID: "owner", Name: "Line", Status: "active", EnterpriseEnabled: true, ReissueTTLSeconds: &day}
	require.NoError(t, db.Session(&gorm.Session{SkipHooks: true}).Create(app).Error)
	return db, NewOrganizationService(db), app
}

func openOrg(t *testing.T, orgs *OrganizationService, name string, seats int) *models.Organization {
	t.Helper()
	org, err := orgs.Create(orgTestLine, OrganizationInput{Name: name, SeatCap: seats}, identityTestNow)
	require.NoError(t, err)
	return org
}

func sharedAccount(t *testing.T, orgs *OrganizationService, org *models.Organization, name string) *Identity {
	t.Helper()
	identity, err := orgs.CreateSharedAccount(orgTestLine, org.OrganizationID, name, "Correct-Horse-9", "", identityTestNow)
	require.NoError(t, err)
	return identity
}

func openOrgChain(t *testing.T, db *gorm.DB, app *models.App, org *models.Organization, endUserID, device string, now time.Time) (*IssuedChain, error) {
	t.Helper()
	return NewDeviceChainService(db).OpenChain(OpenChainInput{App: app, EndUserID: endUserID, DeviceID: device, Now: now, Organization: org})
}

func TestOrganizationsOpenOnlyOnLinesThatTakeThem(t *testing.T) {
	useFastIdentityKdf(t, 8)
	db, orgs, _ := setupOrganizationTest(t)
	_, err := orgs.Create(orgTestLine, OrganizationInput{Name: "  ", SeatCap: 2}, identityTestNow)
	require.ErrorIs(t, err, ErrOrganizationInvalid)
	_, err = orgs.Create(orgTestLine, OrganizationInput{Name: "Lab", SeatCap: -1}, identityTestNow)
	require.ErrorIs(t, err, ErrOrganizationInvalid)

	lab := openOrg(t, orgs, " Lab ", 2)
	require.Equal(t, "Lab", lab.Name)
	require.Equal(t, models.OrgMemberShared, lab.MemberMode)
	require.True(t, lab.Active())
	require.Equal(t, 10, lab.ChainCap(), "five chains a seat")
	_, err = orgs.Create(orgTestLine, OrganizationInput{Name: "Lab", SeatCap: 1}, identityTestNow)
	require.ErrorIs(t, err, ErrOrganizationNameTaken)

	other := openOrg(t, orgs, "Office", 1)
	_, err = orgs.Update(orgTestLine, other.OrganizationID, "Lab", 1, identityTestNow)
	require.ErrorIs(t, err, ErrOrganizationNameTaken)
	_, err = orgs.Update(orgTestLine, other.OrganizationID, "Office", 5, identityTestNow)
	require.ErrorIs(t, err, ErrOrganizationSeatRaise, "seats are raised by an add-on order")
	updated, err := orgs.Update(orgTestLine, other.OrganizationID, "Office Two", 0, identityTestNow.Add(time.Hour))
	require.NoError(t, err)
	require.Zero(t, updated.SeatCap, "lowering is allowed down to none")
	require.Equal(t, "Office Two", updated.Name)
	fresh, err := orgs.Create(orgTestLine, OrganizationInput{Name: "Fresh"}, identityTestNow)
	require.NoError(t, err)
	require.Zero(t, fresh.SeatCap, "a new organization waits for its first renewal")
	require.Nil(t, fresh.ExpiresAt)

	require.NoError(t, db.Model(&models.App{}).Where("app_id = ?", orgTestLine).Update("enterprise_enabled", false).Error)
	_, err = orgs.Create(orgTestLine, OrganizationInput{Name: "Late", SeatCap: 1}, identityTestNow)
	require.ErrorIs(t, err, ErrEnterpriseClosed)
	_, err = orgs.Get(orgTestLine, "missing")
	require.ErrorIs(t, err, ErrOrganizationNotFound)
}

func TestSharedCredentialsAreMadeInsideTheirOrganization(t *testing.T) {
	useFastIdentityKdf(t, 8)
	db, orgs, _ := setupOrganizationTest(t)
	lab := openOrg(t, orgs, "Lab", 2)

	account := sharedAccount(t, orgs, lab, "lab_shared")
	require.Equal(t, lab.OrganizationID, *account.Credential.OrganizationID)

	card, code, err := orgs.CreateSharedCard(orgTestLine, lab.OrganizationID, identityTestNow)
	require.NoError(t, err)
	require.Len(t, code, 23)
	found, err := NewIdentityService(db).FindByCardCode(orgTestLine, code)
	require.NoError(t, err)
	require.Equal(t, card.EndUser.EndUserID, found.EndUser.EndUserID)
	require.Equal(t, models.EndUserModeOneCard, found.EndUser.Mode)
	require.NoError(t, db.AutoMigrate(&models.Purchase{}))
	_, err = NewPurchaseRedeemCodeService(db).FindCard(orgTestLine, code)
	require.ErrorIs(t, err, ErrRedeemCodeNotFound, "a shared card number is no redeem code")

	enrolled, err := orgs.EnrollSharedDogs(orgTestLine, lab.OrganizationID, []DogInput{{Serial: "hk-lab-1", PublicKey: testDogKey("HK-LAB-1"), KeyVer: "ed25519"}}, identityTestNow)
	require.NoError(t, err)
	require.NoError(t, enrolled[0].Err)
	var dog models.Credential
	require.NoError(t, db.Take(&dog, "end_user_id = ?", enrolled[0].EndUserID).Error)
	require.Equal(t, lab.OrganizationID, *dog.OrganizationID)

	_, err = orgs.CreateSharedAccount(orgTestLine, "missing", "nobody", "Correct-Horse-9", "", identityTestNow)
	require.ErrorIs(t, err, ErrOrganizationNotFound)
}

func TestAGrantFollowsTheMachineToItsNextChain(t *testing.T) {
	useFastIdentityKdf(t, 8)
	db, orgs, app := setupOrganizationTest(t)
	lab := openOrg(t, orgs, "Lab", 2)
	shared := sharedAccount(t, orgs, lab, "lab_shared").EndUser.EndUserID
	hasGrant := func(chainID string) bool {
		listed, err := orgs.HasGrant(chainID)
		require.NoError(t, err)
		return listed
	}

	first, err := openOrgChain(t, db, app, lab, shared, "pc-1", identityTestNow)
	require.NoError(t, err)
	require.False(t, hasGrant(first.Chain.ChainID), "a new machine is only registered")
	_, err = orgs.Grant(orgTestLine, lab.OrganizationID, first.Chain.ChainID, "owner", identityTestNow)
	require.NoError(t, err)
	again, err := orgs.Grant(orgTestLine, lab.OrganizationID, first.Chain.ChainID, "owner", identityTestNow)
	require.NoError(t, err)
	var grants int64
	require.NoError(t, db.Model(&models.SeatGrant{}).Count(&grants).Error)
	require.EqualValues(t, 1, grants, "granting twice keeps one grant")
	require.Equal(t, first.Chain.ChainID, *again.ChainID)

	// Signing in again on the same machine replaces the chain; the grant goes with it.
	second, err := openOrgChain(t, db, app, lab, shared, "pc-1", identityTestNow.Add(time.Minute))
	require.NoError(t, err)
	require.True(t, hasGrant(second.Chain.ChainID))
	require.False(t, hasGrant(first.Chain.ChainID))
	other, err := openOrgChain(t, db, app, lab, shared, "pc-2", identityTestNow.Add(time.Minute))
	require.NoError(t, err)
	require.False(t, hasGrant(other.Chain.ChainID), "another machine needs its own grant")

	// Closing the line keeps grants, so the machine walks back in when it opens again.
	_, err = NewDeviceChainService(db).RevokeLineChains(orgTestLine, identityTestNow.Add(2*time.Minute))
	require.NoError(t, err)
	third, err := openOrgChain(t, db, app, lab, shared, "pc-1", identityTestNow.Add(3*time.Minute))
	require.NoError(t, err)
	require.True(t, hasGrant(third.Chain.ChainID))

	// Off the list, the grant stays behind; dropped with its chain, it stays behind as well.
	require.NoError(t, orgs.Ungrant(orgTestLine, lab.OrganizationID, third.Chain.ChainID, identityTestNow.Add(4*time.Minute)))
	fourth, err := openOrgChain(t, db, app, lab, shared, "pc-1", identityTestNow.Add(5*time.Minute))
	require.NoError(t, err)
	require.False(t, hasGrant(fourth.Chain.ChainID))
	_, err = orgs.Grant(orgTestLine, lab.OrganizationID, fourth.Chain.ChainID, "owner", identityTestNow.Add(5*time.Minute))
	require.NoError(t, err)
	require.NoError(t, orgs.DropChain(orgTestLine, lab.OrganizationID, fourth.Chain.ChainID, identityTestNow.Add(6*time.Minute)))
	fifth, err := openOrgChain(t, db, app, lab, shared, "pc-1", identityTestNow.Add(7*time.Minute))
	require.NoError(t, err)
	require.False(t, hasGrant(fifth.Chain.ChainID))
	require.ErrorIs(t, orgs.DropChain(orgTestLine, lab.OrganizationID, fourth.Chain.ChainID, identityTestNow.Add(8*time.Minute)), ErrChainNotInOrganization)

	personal := newOAuthIdentity(t, db, orgTestLine).EndUser.EndUserID
	stranger, err := NewDeviceChainService(db).OpenChain(OpenChainInput{App: app, EndUserID: personal, DeviceID: "pc-9", Now: identityTestNow})
	require.NoError(t, err)
	_, err = orgs.Grant(orgTestLine, lab.OrganizationID, stranger.Chain.ChainID, "owner", identityTestNow)
	require.ErrorIs(t, err, ErrChainNotInOrganization, "only the organization's own machines go on its list")
}

func TestTheChainCapCountsTheLiveChainsOfTheOrganization(t *testing.T) {
	useFastIdentityKdf(t, 8)
	db, orgs, app := setupOrganizationTest(t)
	lab := openOrg(t, orgs, "Lab", 1)
	shared := sharedAccount(t, orgs, lab, "lab_shared").EndUser.EndUserID
	second := sharedAccount(t, orgs, lab, "lab_second").EndUser.EndUserID
	var chains []string
	for i, device := range []string{"pc-1", "pc-2", "pc-3", "pc-4"} {
		issued, err := openOrgChain(t, db, app, lab, shared, device, identityTestNow.Add(time.Duration(i)*time.Second))
		require.NoError(t, err)
		chains = append(chains, issued.Chain.ChainID)
	}
	_, err := openOrgChain(t, db, app, lab, second, "pc-5", identityTestNow.Add(5*time.Second))
	require.NoError(t, err, "every shared credential of the organization fills the same cap")
	_, err = openOrgChain(t, db, app, lab, shared, "pc-6", identityTestNow.Add(6*time.Second))
	require.ErrorIs(t, err, ErrChainCapReached)
	_, err = openOrgChain(t, db, app, lab, shared, "pc-1", identityTestNow.Add(7*time.Second))
	require.NoError(t, err, "a registered machine signing in again is no new chain")

	require.NoError(t, orgs.DropChain(orgTestLine, lab.OrganizationID, chains[1], identityTestNow.Add(8*time.Second)))
	count, err := orgs.LiveChainCount(lab.OrganizationID, identityTestNow.Add(8*time.Second))
	require.NoError(t, err)
	require.EqualValues(t, 4, count)
	_, err = openOrgChain(t, db, app, lab, shared, "pc-6", identityTestNow.Add(9*time.Second))
	require.NoError(t, err, "a dropped chain makes room")
}

func TestTheSeatLogMergesRepeatedRefusalsOfOneChain(t *testing.T) {
	db, orgs, _ := setupOrganizationTest(t)
	lab := openOrg(t, orgs, "Lab", 1)
	record := func(outcome string, at time.Time) {
		require.NoError(t, orgs.RecordGate(lab, "chain-1", outcome, at))
	}
	record(models.SeatUnassigned, identityTestNow)
	record(models.SeatUnassigned, identityTestNow.Add(time.Minute))
	record(models.SeatUnassigned, identityTestNow.Add(2*time.Minute))
	record(models.SeatGranted, identityTestNow.Add(3*time.Minute))
	record(models.SeatGranted, identityTestNow.Add(4*time.Minute))
	record(models.SeatPoolFull, identityTestNow.Add(5*time.Minute))
	record(models.SeatUnassigned, identityTestNow.Add(6*time.Minute))
	require.NoError(t, orgs.RecordGate(lab, "chain-2", models.SeatUnassigned, identityTestNow.Add(7*time.Minute)))

	var rows []models.SeatLog
	require.NoError(t, db.Order("occurred_at").Find(&rows).Error)
	require.Len(t, rows, 6)
	require.Equal(t, models.SeatUnassigned, rows[0].Outcome)
	require.EqualValues(t, 3, rows[0].Repeat)
	require.True(t, rows[0].LastAt.Equal(identityTestNow.Add(2*time.Minute)))
	require.Equal(t, []string{models.SeatGranted, models.SeatGranted, models.SeatPoolFull, models.SeatUnassigned, models.SeatUnassigned},
		[]string{rows[1].Outcome, rows[2].Outcome, rows[3].Outcome, rows[4].Outcome, rows[5].Outcome})

	deleted, err := orgs.SweepSeatLogs(identityTestNow.Add(180*24*time.Hour + 150*time.Second))
	require.NoError(t, err)
	require.EqualValues(t, 1, deleted, "the merged row ages from its last refusal")
}

func TestDisablingEndsTheSessionsAndDeletingErasesTheCredentials(t *testing.T) {
	useFastIdentityKdf(t, 8)
	db, orgs, app := setupOrganizationTest(t)
	lab := openOrg(t, orgs, "Lab", 2)
	shared := sharedAccount(t, orgs, lab, "lab_shared").EndUser.EndUserID
	issued, err := openOrgChain(t, db, app, lab, shared, "pc-1", identityTestNow)
	require.NoError(t, err)
	_, err = orgs.Grant(orgTestLine, lab.OrganizationID, issued.Chain.ChainID, "owner", identityTestNow)
	require.NoError(t, err)
	require.NoError(t, orgs.RecordGate(lab, issued.Chain.ChainID, models.SeatGranted, identityTestNow))
	session := seated(lab, shared, issued.Chain.ChainID)
	_, err = termsession.Default().CreateSeated(session, lab.SeatCap, identityTestNow)
	require.NoError(t, err)

	require.ErrorIs(t, orgs.Delete(orgTestLine, lab.OrganizationID, identityTestNow), ErrOrganizationActive)
	disabled, _, err := orgs.SetStatus(orgTestLine, lab.OrganizationID, models.OrgStatusDisabled, identityTestNow.Add(time.Minute))
	require.NoError(t, err)
	require.False(t, disabled.Active())
	_, err = termsession.Default().Get(session.SessionID, identityTestNow.Add(time.Minute))
	var ended *termsession.EndedError
	require.True(t, errors.As(err, &ended))
	require.Equal(t, termsession.EndSeatRevoked, ended.Reason)
	active, err := orgs.ActiveOrganizationCount(orgTestLine)
	require.NoError(t, err)
	require.Zero(t, active)

	// A credential under an enforcement that has not ended holds the whole deletion back.
	hold, err := NewEnforcementService(db).Hold(orgTestLine, shared, identityTestNow)
	require.NoError(t, err)
	require.ErrorIs(t, orgs.Delete(orgTestLine, lab.OrganizationID, identityTestNow.Add(2*time.Minute)), ErrEraseBlocked)
	require.NoError(t, NewEnforcementService(db).Release(orgTestLine, shared, identityTestNow.Add(2*time.Minute)))
	require.NotEmpty(t, hold.RecordID)

	require.NoError(t, orgs.Delete(orgTestLine, lab.OrganizationID, identityTestNow.Add(3*time.Minute)))
	_, err = orgs.Get(orgTestLine, lab.OrganizationID)
	require.ErrorIs(t, err, ErrOrganizationNotFound)
	require.True(t, errors.Is(db.Take(&models.EndUser{}, "end_user_id = ?", shared).Error, gorm.ErrRecordNotFound))
	var grant models.SeatGrant
	require.NoError(t, db.Take(&grant).Error)
	require.Nil(t, grant.ChainID, "the trail stays but loses the erased chain")
	require.NotNil(t, grant.RevokedAt)
	var log models.SeatLog
	require.NoError(t, db.Take(&log).Error)
	require.Nil(t, log.ChainID)
}

func seated(org *models.Organization, endUserID, chainID string) termsession.Session {
	return termsession.Session{
		SessionID: "session-" + chainID, AppID: org.AppID, EndUserID: endUserID, ChainID: chainID, OrganizationID: org.OrganizationID,
		CreatedAt: identityTestNow, LastSeenAt: identityTestNow, ExpiresAt: identityTestNow.Add(time.Hour), HardExpiresAt: identityTestNow.Add(time.Hour),
	}
}

func TestEnterpriseRightsComeFromTheOrganization(t *testing.T) {
	useFastIdentityKdf(t, 8)
	db, orgs, app := setupOrganizationTest(t)
	require.NoError(t, db.Create(&models.EditionBase{AppID: orgTestLine, FeatCodes: "basic,print"}).Error)
	ends := identityTestNow.Add(24 * time.Hour)
	lab, err := orgs.Create(orgTestLine, OrganizationInput{Name: "Lab", SeatCap: 1, ExpiresAt: &ends}, identityTestNow)
	require.NoError(t, err)
	shared := sharedAccount(t, orgs, lab, "lab_shared")
	app.BillingMode = models.BillingModePoints
	policies := NewLinePolicyService(db)

	require.True(t, lab.ActiveAt(identityTestNow))
	require.False(t, lab.ActiveAt(ends))
	require.False(t, lab.ActiveAt(ends.Add(time.Second)))

	rights, err := policies.TerminalRightsFor(app, shared, identityTestNow)
	require.NoError(t, err)
	require.True(t, rights.TimeBilled, "an enterprise identity counts time even on a coin line")
	require.True(t, rights.TimeValid)
	require.True(t, rights.ExpiresAt.Equal(ends))
	require.Zero(t, rights.CoinBalance)
	require.False(t, rights.Personal)
	require.Equal(t, []string{"basic", "print"}, rights.FeatCodes)

	rights, err = policies.TerminalRightsFor(app, shared, ends)
	require.NoError(t, err)
	require.False(t, rights.TimeValid, "at the exact end time the organization is expired")
	require.Empty(t, rights.FeatCodes, "an expired organization keeps no base features")

	rights, err = policies.TerminalRightsFor(app, shared, ends.Add(time.Second))
	require.NoError(t, err)
	require.False(t, rights.TimeValid, "the organization's end is the credential's end")
	require.Empty(t, rights.FeatCodes)

	require.NoError(t, db.Model(&models.Organization{}).Where("organization_id = ?", lab.OrganizationID).Update("expires_at", nil).Error)
	rights, err = policies.TerminalRightsFor(app, shared, ends.Add(time.Hour))
	require.NoError(t, err)
	require.True(t, rights.TimeValid)
	require.Nil(t, rights.ExpiresAt)
	require.Equal(t, models.TimeTierLife, rights.ActiveTier)
	require.Equal(t, []string{"basic", "print"}, rights.FeatCodes)

	disabled, _, err := orgs.SetStatus(orgTestLine, lab.OrganizationID, models.OrgStatusDisabled, identityTestNow)
	require.NoError(t, err)
	require.False(t, disabled.Active())
	require.False(t, disabled.ActiveAt(identityTestNow))
	rights, err = policies.TerminalRightsFor(app, shared, identityTestNow)
	require.NoError(t, err)
	require.False(t, rights.TimeValid, "a disabled organization holds no valid time")
	require.Empty(t, rights.FeatCodes, "a disabled organization keeps no base features")
}

func TestAFailStreakOnAnEnterpriseMachineOnlyTakesThatMachine(t *testing.T) {
	useFastIdentityKdf(t, 8)
	db, orgs, app := setupOrganizationTest(t)
	lab := openOrg(t, orgs, "Lab", 2)
	shared := sharedAccount(t, orgs, lab, "lab_shared").EndUser.EndUserID
	var chains []string
	for _, device := range []string{"pc-1", "pc-2"} {
		issued, err := openOrgChain(t, db, app, lab, shared, device, identityTestNow)
		require.NoError(t, err)
		_, err = orgs.Grant(orgTestLine, lab.OrganizationID, issued.Chain.ChainID, "owner", identityTestNow)
		require.NoError(t, err)
		_, err = termsession.Default().CreateSeated(seated(lab, shared, issued.Chain.ChainID), lab.SeatCap, identityTestNow)
		require.NoError(t, err)
		chains = append(chains, issued.Chain.ChainID)
	}

	NewRiskService(db).FailStreak(context.Background(), seated(lab, shared, chains[0]), identityTestNow.Add(time.Minute))
	listed, err := orgs.HasGrant(chains[0])
	require.NoError(t, err)
	require.False(t, listed, "the machine has to be put back on the list")
	listed, err = orgs.HasGrant(chains[1])
	require.NoError(t, err)
	require.True(t, listed, "the rest of the room carries on")
	live, err := orgs.LiveChainCount(lab.OrganizationID, identityTestNow.Add(time.Minute))
	require.NoError(t, err)
	require.EqualValues(t, 1, live)
	_, err = termsession.Default().Get("session-"+chains[0], identityTestNow.Add(time.Minute))
	require.Error(t, err)
	_, err = termsession.Default().Get("session-"+chains[1], identityTestNow.Add(time.Minute))
	require.NoError(t, err)

	var record models.EnforcementRecord
	require.NoError(t, db.Take(&record, "end_user_id = ?", shared).Error)
	require.Equal(t, models.EnforceRevoke, record.Action)
	require.Equal(t, models.EnforceStatusExpired, record.Status, "the act is over and blocks no erasure")
	require.EqualValues(t, 1, countSignals(t, db, shared, models.SignalFailStreak))
}
