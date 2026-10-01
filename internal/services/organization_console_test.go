package services

import (
	"errors"
	"testing"
	"time"

	"hexlm/database/models"
	"hexlm/internal/termsession"

	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

// registerMachine opens a chain of the shared credential on a device, as a first sign-in does.
func registerMachine(t *testing.T, db *gorm.DB, app *models.App, org *models.Organization, endUserID, device string, at time.Time) string {
	t.Helper()
	issued, err := openOrgChain(t, db, app, org, endUserID, device, at)
	require.NoError(t, err)
	return issued.Chain.ChainID
}

func TestTheConsoleListCountsSeatsListsAndMachines(t *testing.T) {
	useFastIdentityKdf(t, 8)
	db, orgs, app := setupOrganizationTest(t)
	lab := openOrg(t, orgs, "Lab", 2)
	office, err := orgs.Create(orgTestLine, OrganizationInput{Name: "Office", SeatCap: 1}, identityTestNow.Add(time.Second))
	require.NoError(t, err)
	ended := identityTestNow.Add(-time.Hour)
	_, err = orgs.Update(orgTestLine, office.OrganizationID, OrganizationInput{Name: "Office", SeatCap: 1, ExpiresAt: &ended}, identityTestNow)
	require.NoError(t, err)
	closed, err := orgs.Create(orgTestLine, OrganizationInput{Name: "Closed", SeatCap: 1}, identityTestNow.Add(2*time.Second))
	require.NoError(t, err)
	_, _, err = orgs.SetStatus(orgTestLine, closed.OrganizationID, models.OrgStatusDisabled, identityTestNow)
	require.NoError(t, err)

	shared := sharedAccount(t, orgs, lab, "lab_shared").EndUser.EndUserID
	first := registerMachine(t, db, app, lab, shared, "pc-1", identityTestNow)
	registerMachine(t, db, app, lab, shared, "pc-2", identityTestNow.Add(time.Second))
	_, err = orgs.Grant(orgTestLine, lab.OrganizationID, first, "owner", identityTestNow)
	require.NoError(t, err)
	_, err = termsession.Default().CreateSeated(seated(lab, shared, first), lab.SeatCap, identityTestNow)
	require.NoError(t, err)

	all, err := orgs.List(OrganizationFilter{AppID: orgTestLine, Now: identityTestNow})
	require.NoError(t, err)
	require.Len(t, all, 3)
	require.Equal(t, "Lab", all[0].Name)
	require.Equal(t, 1, all[0].SeatsInUse)
	require.EqualValues(t, 1, all[0].Listed)
	require.EqualValues(t, 2, all[0].Registered)
	require.Equal(t, 10, all[0].ChainCap)
	require.True(t, all[1].Expired, "an enabled organization past its end date reads as expired")
	require.False(t, all[2].Expired, "a disabled one is only disabled")

	for status, want := range map[string]string{OrgFilterActive: "Lab", OrgFilterExpired: "Office", OrgFilterDisabled: "Closed"} {
		found, err := orgs.List(OrganizationFilter{AppID: orgTestLine, Status: status, Now: identityTestNow})
		require.NoError(t, err)
		require.Len(t, found, 1, status)
		require.Equal(t, want, found[0].Name, status)
	}
	found, err := orgs.List(OrganizationFilter{AppID: orgTestLine, Keyword: "ffi", Now: identityTestNow})
	require.NoError(t, err)
	require.Len(t, found, 1)
	_, err = orgs.List(OrganizationFilter{AppID: orgTestLine, Status: "gone", Now: identityTestNow})
	require.ErrorIs(t, err, ErrOrganizationFilterInvalid)

	looked, err := orgs.Lookup(lab.OrganizationID)
	require.NoError(t, err)
	require.Equal(t, orgTestLine, looked.AppID)
	_, err = orgs.Lookup("missing")
	require.ErrorIs(t, err, ErrOrganizationNotFound)
}

func TestTheMachineListPutsTheUnlistedFirst(t *testing.T) {
	useFastIdentityKdf(t, 8)
	db, orgs, app := setupOrganizationTest(t)
	lab := openOrg(t, orgs, "Lab", 2)
	shared := sharedAccount(t, orgs, lab, "lab_shared").EndUser.EndUserID
	enrolled, err := orgs.EnrollSharedDogs(orgTestLine, lab.OrganizationID, []DogInput{{Serial: "hk-lab-1", PublicKey: testDogKey("HK-LAB-1"), KeyVer: "ed25519"}}, identityTestNow.Add(time.Second))
	require.NoError(t, err)
	dog := enrolled[0].EndUserID

	listed := registerMachine(t, db, app, lab, shared, "pc-1", identityTestNow)
	waiting := registerMachine(t, db, app, lab, dog, "pc-2", identityTestNow.Add(time.Second))
	_, err = orgs.Grant(orgTestLine, lab.OrganizationID, listed, "owner", identityTestNow)
	require.NoError(t, err)
	session := seated(lab, shared, listed)
	session.IP = "10.0.0.8"
	_, err = termsession.Default().CreateSeated(session, lab.SeatCap, identityTestNow)
	require.NoError(t, err)

	devices, err := orgs.Devices(orgTestLine, lab.OrganizationID, true, identityTestNow)
	require.NoError(t, err)
	require.Len(t, devices.Items, 2)
	require.Equal(t, waiting, devices.Items[0].ChainID, "a machine waiting for the list comes first")
	require.False(t, devices.Items[0].Listed)
	require.Equal(t, "HK-LAB-1", devices.Items[0].CredentialName)
	require.Equal(t, models.EndUserModeHardKey, devices.Items[0].CredentialMode)
	require.Equal(t, SessionStatusOffline, devices.Items[0].Status)
	require.True(t, devices.Items[1].Listed)
	require.Equal(t, SessionStatusOnline, devices.Items[1].Status)
	require.Equal(t, "10.0.0.8", devices.Items[1].IP)
	require.Equal(t, "lab_shared", devices.Items[1].CredentialName)
	require.Equal(t, 1, devices.Summary.SeatsInUse)

	hidden, err := orgs.Devices(orgTestLine, lab.OrganizationID, false, identityTestNow)
	require.NoError(t, err)
	require.Empty(t, hidden.Items[1].IP, "viewers without addresses never get them")
	require.NotNil(t, hidden.Items[1].LastHeartbeatAt)

	credentials, err := orgs.SharedCredentials(orgTestLine, lab.OrganizationID, identityTestNow)
	require.NoError(t, err)
	require.Len(t, credentials, 2)
	require.Equal(t, "lab_shared", credentials[0].Name)
	require.Equal(t, 1, credentials[0].Registered)
	require.Equal(t, 1, credentials[0].Online)
	require.Equal(t, "HK-LAB-1", credentials[1].Name)
	require.Zero(t, credentials[1].Online)
}

func TestTakingAMachineOffTheListEndsOnlyThatOrganizationsSession(t *testing.T) {
	useFastIdentityKdf(t, 8)
	db, orgs, app := setupOrganizationTest(t)
	lab := openOrg(t, orgs, "Lab", 1)
	office := openOrg(t, orgs, "Office", 1)
	shared := sharedAccount(t, orgs, office, "office_shared").EndUser.EndUserID
	chain := registerMachine(t, db, app, office, shared, "pc-1", identityTestNow)
	session := seated(office, shared, chain)
	_, err := termsession.Default().CreateSeated(session, office.SeatCap, identityTestNow)
	require.NoError(t, err)

	require.NoError(t, orgs.Ungrant(orgTestLine, lab.OrganizationID, chain, identityTestNow))
	_, err = termsession.Default().Get(session.SessionID, identityTestNow)
	require.NoError(t, err, "a chain of another organization keeps its session")
}

func TestTheSeatTrailNamesItsMachines(t *testing.T) {
	useFastIdentityKdf(t, 8)
	db, orgs, app := setupOrganizationTest(t)
	lab := openOrg(t, orgs, "Lab", 1)
	shared := sharedAccount(t, orgs, lab, "lab_shared").EndUser.EndUserID
	chain := registerMachine(t, db, app, lab, shared, "pc-1", identityTestNow)
	require.NoError(t, db.Model(&models.ReissueCredential{}).Where("chain_id = ?", chain).Update("device_label", "Front desk").Error)

	require.NoError(t, orgs.RecordGate(lab, chain, models.SeatUnassigned, identityTestNow))
	require.NoError(t, orgs.RecordGate(lab, chain, models.SeatUnassigned, identityTestNow.Add(time.Minute)))
	require.NoError(t, orgs.RecordGate(lab, chain, models.SeatGranted, identityTestNow.Add(2*time.Minute)))
	require.NoError(t, orgs.RecordGate(lab, "gone-chain", models.SeatPoolFull, identityTestNow.Add(3*time.Minute)))

	rows, total, err := orgs.SeatLogs(SeatLogFilter{AppID: orgTestLine, OrganizationID: lab.OrganizationID})
	require.NoError(t, err)
	require.EqualValues(t, 3, total)
	require.Equal(t, models.SeatPoolFull, rows[0].Outcome, "the latest decision comes first")
	require.Empty(t, rows[0].DeviceInfo, "a chain the table does not know names no machine")
	require.Equal(t, models.SeatGranted, rows[1].Outcome)
	require.Equal(t, "Front desk", rows[1].DeviceInfo)
	require.Equal(t, "lab_shared", rows[1].CredentialName)
	require.Equal(t, shared, rows[1].EndUserID)
	require.EqualValues(t, 2, rows[2].Repeat)

	var granted models.SeatLog
	require.NoError(t, db.Where("outcome = ?", models.SeatGranted).Take(&granted).Error)
	require.Equal(t, shared, *granted.EndUserID, "rows keep whose machine it was")

	refused, total, err := orgs.SeatLogs(SeatLogFilter{AppID: orgTestLine, OrganizationID: lab.OrganizationID, Outcome: models.SeatUnassigned})
	require.NoError(t, err)
	require.EqualValues(t, 1, total)
	require.Len(t, refused, 1)
	paged, _, err := orgs.SeatLogs(SeatLogFilter{AppID: orgTestLine, OrganizationID: lab.OrganizationID, Page: 2, PageSize: 2})
	require.NoError(t, err)
	require.Len(t, paged, 1)
	_, _, err = orgs.SeatLogs(SeatLogFilter{AppID: orgTestLine, OrganizationID: lab.OrganizationID, Outcome: "maybe"})
	require.ErrorIs(t, err, ErrOrganizationFilterInvalid)
}

func TestOneSharedCredentialCanBeResetOrErasedOnItsOwn(t *testing.T) {
	useFastIdentityKdf(t, 8)
	db, orgs, app := setupOrganizationTest(t)
	lab := openOrg(t, orgs, "Lab", 2)
	shared := sharedAccount(t, orgs, lab, "lab_shared").EndUser.EndUserID
	other := sharedAccount(t, orgs, lab, "lab_other").EndUser.EndUserID
	card, _, err := orgs.CreateSharedCard(orgTestLine, lab.OrganizationID, identityTestNow)
	require.NoError(t, err)
	personal, err := NewIdentityService(db).CreateEndUser(CreateEndUserInput{
		AppID: orgTestLine, Mode: models.EndUserModeAccount, UserName: "alone", Password: "Correct-Horse-9", Now: identityTestNow,
	})
	require.NoError(t, err)

	password, err := orgs.ResetSharedPassword(orgTestLine, lab.OrganizationID, shared, identityTestNow)
	require.NoError(t, err)
	require.Len(t, password, 12)
	_, err = orgs.ResetSharedPassword(orgTestLine, lab.OrganizationID, card.EndUser.EndUserID, identityTestNow)
	require.ErrorIs(t, err, ErrPasswordNotApplicable, "a card has no password")
	_, err = orgs.ResetSharedPassword(orgTestLine, lab.OrganizationID, personal.EndUser.EndUserID, identityTestNow)
	require.ErrorIs(t, err, ErrSharedCredentialNotFound, "a personal identity is not the organization's")

	chain := registerMachine(t, db, app, lab, shared, "pc-1", identityTestNow)
	_, err = orgs.Grant(orgTestLine, lab.OrganizationID, chain, "owner", identityTestNow)
	require.NoError(t, err)
	session := seated(lab, shared, chain)
	_, err = termsession.Default().CreateSeated(session, lab.SeatCap, identityTestNow)
	require.NoError(t, err)
	_, err = NewEnforcementService(db).Hold(orgTestLine, shared, identityTestNow)
	require.NoError(t, err)
	require.ErrorIs(t, orgs.EraseShared(orgTestLine, lab.OrganizationID, shared, identityTestNow), ErrEraseBlocked)
	require.NoError(t, NewEnforcementService(db).Release(orgTestLine, shared, identityTestNow))

	require.NoError(t, orgs.EraseShared(orgTestLine, lab.OrganizationID, shared, identityTestNow))
	require.True(t, errors.Is(db.Take(&models.EndUser{}, "end_user_id = ?", shared).Error, gorm.ErrRecordNotFound))
	_, err = termsession.Default().Get(session.SessionID, identityTestNow)
	require.Error(t, err, "its machines go offline")
	var grant models.SeatGrant
	require.NoError(t, db.Take(&grant).Error)
	require.NotNil(t, grant.RevokedAt)
	require.Nil(t, grant.ChainID)
	_, err = orgs.SharedCredential(orgTestLine, lab.OrganizationID, other)
	require.NoError(t, err, "the other credentials stay")
	require.ErrorIs(t, orgs.EraseShared(orgTestLine, lab.OrganizationID, personal.EndUser.EndUserID, identityTestNow), ErrSharedCredentialNotFound)
}
