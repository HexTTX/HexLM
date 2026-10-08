package termauth_test

import (
	"testing"
	"time"

	"github.com/HexTTX/HexLM/sdk/go/termclient"
	"github.com/HexTTX/HexLM/sdk/go/termv1"
	"hexlm/database/models"
	"hexlm/internal/services"
	"hexlm/internal/termsession"

	"github.com/stretchr/testify/require"
)

// enterpriseHarness opens a line that takes enterprises with one organization of seats seats and
// a shared account "lab" in it. The organization service ends sessions in the default store, so
// the harness store stands in for it.
func enterpriseHarness(t *testing.T, seats int, configure func(*harness)) (*harness, *models.Organization, *services.OrganizationService) {
	h := newHarness(t, func(h *harness) {
		h.app.EnterpriseEnabled = true
		if configure != nil {
			configure(h)
		}
	})
	t.Cleanup(termsession.SetDefault(h.store))
	orgs := services.NewOrganizationService(h.db)
	org, err := orgs.Create(lineID, services.OrganizationInput{Name: "Lab", SeatCap: seats}, h.now)
	require.NoError(t, err)
	_, err = orgs.CreateSharedAccount(lineID, org.OrganizationID, "lab", password, "", h.now)
	require.NoError(t, err)
	return h, org, orgs
}

// latestChain is the newest live chain of the shared account, which is how the console names a
// machine that just registered.
func (h *harness) latestChain() string {
	h.t.Helper()
	var chain models.ReissueCredential
	require.NoError(h.t, h.db.Joins("JOIN credentials ON credentials.end_user_id = reissue_credentials.end_user_id").
		Where("credentials.user_name = ? AND reissue_credentials.revoked_at IS NULL", "lab").
		Order("reissue_credentials.created_at DESC").Take(&chain).Error)
	return chain.ChainID
}

// register signs a machine in once so it registers, and puts its chain on the list.
func (h *harness) register(orgs *services.OrganizationService, org *models.Organization, device string) {
	h.t.Helper()
	// The clock stands still otherwise, and the newest chain is how the machine is found.
	h.now = h.now.Add(time.Millisecond)
	require.Equal(h.t, termv1.Status_STATUS_SEAT_UNASSIGNED, h.status(accountIdentity("lab", password, device)))
	_, err := orgs.Grant(lineID, org.OrganizationID, h.latestChain(), "owner", h.now)
	require.NoError(h.t, err)
}

func (h *harness) seatLog() []models.SeatLog {
	h.t.Helper()
	var rows []models.SeatLog
	require.NoError(h.t, h.db.Order("occurred_at").Order("seat_log_id").Find(&rows).Error)
	return rows
}

func TestAMachineSignsInOnceItIsOnTheList(t *testing.T) {
	h, org, orgs := enterpriseHarness(t, 2, func(h *harness) {
		one := 1
		h.app.SessionQuota = &one
	})

	// The password alone gets a registered machine nowhere.
	require.Equal(t, termv1.Status_STATUS_SEAT_UNASSIGNED, h.status(accountIdentity("lab", password, "pc-1")))
	require.Equal(t, termv1.Status_STATUS_SEAT_UNASSIGNED, h.status(accountIdentity("lab", password, "pc-1")), "retrying alone changes nothing")
	_, err := orgs.Grant(lineID, org.OrganizationID, h.latestChain(), "owner", h.now)
	require.NoError(t, err)

	// The retry replaces the chain and the grant follows the machine.
	first := h.mustSignIn(accountIdentity("lab", password, "pc-1"))
	require.True(t, first.Rights.GetTimeValid())
	require.Equal(t, termv1.TimeTier_TIME_TIER_LIFE, first.Rights.GetActiveTier(), "an organization without an end never runs out")
	require.Nil(t, first.Rights.Level, "enterprise identities carry no level")
	session, err := h.store.Get(first.Session.ID, h.now)
	require.NoError(t, err)
	require.Equal(t, org.OrganizationID, session.OrganizationID)

	// The line's one-session cap is not the room's: a second machine on the list signs in too,
	// and the device quota of one does not apply either.
	h.register(orgs, org, "pc-2")
	second := h.mustSignIn(accountIdentity("lab", password, "pc-2"))
	require.Equal(t, termv1.Status_STATUS_SUCCESS, h.heartbeat(first.Session))
	require.Equal(t, termv1.Status_STATUS_SUCCESS, h.heartbeat(second.Session))

	outcomes := map[string][]int64{}
	for _, row := range h.seatLog() {
		outcomes[row.Outcome] = append(outcomes[row.Outcome], row.Repeat)
	}
	require.ElementsMatch(t, []int64{2, 1}, outcomes[models.SeatUnassigned], "refusals of one chain merge; pc-2 was refused once")
	require.ElementsMatch(t, []int64{1, 1}, outcomes[models.SeatGranted])
	logs := h.loginLogs()
	require.Equal(t, "seat_unassigned", logs[0].ErrorMsg)
}

func TestSeatsAreTakenByChainAndComeBackWhenASessionEnds(t *testing.T) {
	h, org, orgs := enterpriseHarness(t, 1, nil)
	h.register(orgs, org, "pc-1")
	h.register(orgs, org, "pc-2")
	first := h.mustSignIn(accountIdentity("lab", password, "pc-1"))

	result, _ := h.signIn(h.wireVersion(), accountIdentity("lab", password, "pc-2"))
	require.Equal(t, termv1.Status_STATUS_SEAT_POOL_FULL, result.Status)
	require.EqualValues(t, h.now.Add(30*time.Second).UnixMilli(), result.Reject.GetRetryAfter())
	// The machine already in its seat signs in again without taking a second one.
	again := h.mustSignIn(accountIdentity("lab", password, "pc-1"))
	require.Equal(t, termv1.Status_STATUS_SESSION_KICKED, h.heartbeat(first.Session), "its old session gave way to the new one")

	h.store.EndOne(again.Session.ID, termsession.EndLoggedOut, h.now)
	h.mustSignIn(accountIdentity("lab", password, "pc-2"))
	require.Equal(t, termv1.Status_STATUS_SEAT_POOL_FULL, h.status(accountIdentity("lab", password, "pc-1")))
	// A machine that stops beating loses its seat once the session runs out.
	h.now = h.now.Add(10 * time.Minute)
	h.mustSignIn(accountIdentity("lab", password, "pc-1"))
}

func TestTheChainCapTurnsNewMachinesAway(t *testing.T) {
	h, org, orgs := enterpriseHarness(t, 1, nil)
	for _, device := range []string{"pc-1", "pc-2", "pc-3", "pc-4", "pc-5"} {
		require.Equal(t, termv1.Status_STATUS_SEAT_UNASSIGNED, h.status(accountIdentity("lab", password, device)))
		h.now = h.now.Add(time.Millisecond)
	}
	require.Equal(t, termv1.Status_STATUS_CHAIN_CAP_REACHED, h.status(accountIdentity("lab", password, "pc-6")))
	require.Equal(t, termv1.Status_STATUS_SEAT_UNASSIGNED, h.status(accountIdentity("lab", password, "pc-1")), "a registered machine is no new one")
	require.NoError(t, orgs.DropChain(lineID, org.OrganizationID, h.latestChain(), h.now))
	require.Equal(t, termv1.Status_STATUS_SEAT_UNASSIGNED, h.status(accountIdentity("lab", password, "pc-6")))
	require.Equal(t, "chain_cap_reached", h.loginLogs()[5].ErrorMsg)
}

func TestADisabledOrganizationAdmitsNobody(t *testing.T) {
	h, org, orgs := enterpriseHarness(t, 2, nil)
	h.register(orgs, org, "pc-1")
	// The grant must come after the refusal that registered the machine, or the trail could not
	// tell which of the two was the latest.
	h.now = h.now.Add(time.Millisecond)
	boot := h.mustSignIn(accountIdentity("lab", password, "pc-1"))
	chain := h.latestChain()

	_, _, err := orgs.SetStatus(lineID, org.OrganizationID, models.OrgStatusDisabled, h.now)
	require.NoError(t, err)
	require.Equal(t, termv1.Status_STATUS_SESSION_EXPIRED, h.heartbeat(boot.Session))
	before := len(h.seatLog())
	h.now = h.now.Add(time.Millisecond)
	result, _ := h.rebuild(boot)
	require.Equal(t, termv1.Status_STATUS_SEAT_UNASSIGNED, result.Status)
	trail := h.seatLog()
	require.Len(t, trail, before+1, "the refused rebuild is on the trail")
	require.Equal(t, models.SeatUnassigned, trail[len(trail)-1].Outcome)
	require.Equal(t, chain, *trail[len(trail)-1].ChainID)

	_, _, err = orgs.SetStatus(lineID, org.OrganizationID, models.OrgStatusActive, h.now)
	require.NoError(t, err)
	rebuilt, _ := h.rebuild(boot)
	require.Equal(t, termv1.Status_STATUS_SUCCESS, rebuilt.Status, "enabled again, the list is as it was")
}

func TestADisabledOrganizationStillRegistersTheMachinesItTurnsAway(t *testing.T) {
	h, org, orgs := enterpriseHarness(t, 2, nil)
	h.register(orgs, org, "pc-1")
	listed := h.latestChain()
	_, _, err := orgs.SetStatus(lineID, org.OrganizationID, models.OrgStatusDisabled, h.now)
	require.NoError(t, err)

	before := len(h.seatLog())
	h.now = h.now.Add(time.Millisecond)
	require.Equal(t, termv1.Status_STATUS_SEAT_UNASSIGNED, h.status(accountIdentity("lab", password, "pc-2")))
	chain := h.latestChain()
	require.NotEqual(t, listed, chain, "the new machine got a chain of its own")
	trail := h.seatLog()
	require.Len(t, trail, before+1)
	require.Equal(t, models.SeatUnassigned, trail[len(trail)-1].Outcome)
	require.Equal(t, chain, *trail[len(trail)-1].ChainID)
	logs := h.loginLogs()
	require.Equal(t, "org_disabled", logs[len(logs)-1].ErrorMsg)

	// A listed machine is turned away too, and its place on the list follows its new chain.
	h.now = h.now.Add(time.Millisecond)
	require.Equal(t, termv1.Status_STATUS_SEAT_UNASSIGNED, h.status(accountIdentity("lab", password, "pc-1")))
	_, _, err = orgs.SetStatus(lineID, org.OrganizationID, models.OrgStatusActive, h.now)
	require.NoError(t, err)
	h.mustSignIn(accountIdentity("lab", password, "pc-1"))
}

func TestTheChainCapComesBeforeADisabledOrganization(t *testing.T) {
	h, org, orgs := enterpriseHarness(t, 1, nil)
	for _, device := range []string{"pc-1", "pc-2", "pc-3", "pc-4", "pc-5"} {
		require.Equal(t, termv1.Status_STATUS_SEAT_UNASSIGNED, h.status(accountIdentity("lab", password, device)))
		h.now = h.now.Add(time.Millisecond)
	}
	_, _, err := orgs.SetStatus(lineID, org.OrganizationID, models.OrgStatusDisabled, h.now)
	require.NoError(t, err)

	before := len(h.seatLog())
	require.Equal(t, termv1.Status_STATUS_CHAIN_CAP_REACHED, h.status(accountIdentity("lab", password, "pc-6")))
	require.Len(t, h.seatLog(), before, "a machine that never registered is not on the trail")
	logs := h.loginLogs()
	require.Equal(t, "chain_cap_reached", logs[len(logs)-1].ErrorMsg)
}

func TestARebuildWaitsForASeatWithoutTurningItsKey(t *testing.T) {
	h, org, orgs := enterpriseHarness(t, 1, nil)
	h.register(orgs, org, "pc-1")
	h.register(orgs, org, "pc-2")
	first := h.mustSignIn(accountIdentity("lab", password, "pc-1"))
	h.now = h.now.Add(10 * time.Minute)
	second := h.mustSignIn(accountIdentity("lab", password, "pc-2"))

	result, _ := h.rebuild(first)
	require.Equal(t, termv1.Status_STATUS_SEAT_POOL_FULL, result.Status)
	require.EqualValues(t, h.now.Add(30*time.Second).UnixMilli(), result.Reject.GetRetryAfter())

	// The key never turned, so the same one works once the seat is free.
	h.store.EndOne(second.Session.ID, termsession.EndLoggedOut, h.now)
	rebuilt, boot := h.rebuild(first)
	require.Equal(t, termv1.Status_STATUS_SUCCESS, rebuilt.Status)
	require.NotEqual(t, first.ReissueKeyID, boot.ReissueKeyID)

	// Off the list, the machine cannot rebuild either.
	require.NoError(t, orgs.Ungrant(lineID, org.OrganizationID, h.sessionChain(boot.Session.ID), h.now))
	require.Equal(t, termv1.Status_STATUS_SESSION_EXPIRED, h.heartbeat(boot.Session), "taking it off the list ends its session")
	refused, _ := h.rebuild(boot)
	require.Equal(t, termv1.Status_STATUS_SEAT_UNASSIGNED, refused.Status)
}

func TestSharedCardsGoThroughTheSameGate(t *testing.T) {
	h, org, orgs := enterpriseHarness(t, 1, nil)
	_, code, err := orgs.CreateSharedCard(lineID, org.OrganizationID, h.now)
	require.NoError(t, err)
	require.Equal(t, termv1.Status_STATUS_SEAT_UNASSIGNED, h.status(cardIdentity(code, "pc-1")))
	var chain models.ReissueCredential
	require.NoError(t, h.db.Where("revoked_at IS NULL").Order("created_at DESC").Take(&chain).Error)
	_, err = orgs.Grant(lineID, org.OrganizationID, chain.ChainID, "owner", h.now)
	require.NoError(t, err)
	boot := h.mustSignIn(cardIdentity(code, "pc-1"))
	require.NotEmpty(t, boot.Session.ID)
}

var _ = termclient.WireID
