package termauth_test

import (
	"context"
	"net/url"
	"testing"

	"github.com/HexTTX/HexLM/sdk/go/termv1"
	"hexlm/database/models"
	"hexlm/internal/oauthlogin"
	"hexlm/internal/oidc"
	"hexlm/internal/oidc/oidctest"
	"hexlm/internal/services"
	"hexlm/internal/termsession"

	"github.com/stretchr/testify/require"
)

// perUserHarness opens a line that takes enterprises with a per-user organization of seats seats
// whose identity source is a local OIDC provider.
func perUserHarness(t *testing.T, seats int) (*harness, *models.Organization, *services.OrganizationService, *oidctest.Provider, string) {
	h := newHarness(t, func(h *harness) {
		scanReady(t)(h)
		h.app.EnterpriseEnabled = true
	})
	t.Cleanup(termsession.SetDefault(h.store))
	provider := oidctest.New(t, "hexlm", "s3cret")
	t.Cleanup(services.UseOIDCClient(oidc.NewClient(provider.Client())))
	orgs := services.NewOrganizationService(h.db)
	org, err := orgs.Create(lineID, services.OrganizationInput{Name: "Office", SeatCap: seats, MemberMode: models.OrgMemberPerUser}, h.now)
	require.NoError(t, err)
	source, err := orgs.SaveProvider(context.Background(), lineID, org.OrganizationID,
		services.OrgProviderInput{IssuerURL: provider.Issuer(), ClientID: "hexlm", ClientSecret: "s3cret"}, "owner", h.now)
	require.NoError(t, err)
	return h, org, orgs, provider, source.ProviderID
}

func orgIdentity(providerID, ticket, device string) *termv1.IdentityPlain {
	return &termv1.IdentityPlain{Mode: &termv1.IdentityPlain_Oauth{Oauth: &termv1.OAuthIdentity{ProviderId: providerID, AuthTicket: ticket, DeviceId: device}}}
}

func (h *harness) orgCallback(providerID, state, code string) oauthlogin.Page {
	h.t.Helper()
	cb := &oauthlogin.Callback{DB: h.db, Tickets: h.tickets}
	return cb.Handle(context.Background(), providerID, url.Values{"state": {state}, "code": {code}}, h.now)
}

// orgAuthorize starts a sign-in on the device, has the provider authorize the person and returns
// the ticket to poll with.
func (h *harness) orgAuthorize(provider *oidctest.Provider, providerID, device, subject, name string) string {
	h.t.Helper()
	result, _ := h.signIn(h.wireVersion(), orgIdentity(providerID, "", device))
	require.Equal(h.t, termv1.Status_STATUS_AUTH_PENDING, result.Status)
	pending := result.Reject
	code := "code-" + subject + "-" + device
	provider.Register(code, oidctest.Grant{Subject: subject, Name: name, Nonce: pending.GetNonce(), Challenge: pending.GetCodeChallenge()})
	require.Equal(h.t, oauthlogin.ResultDone, h.orgCallback(providerID, pending.GetState(), code).Result)
	return pending.GetAuthTicket()
}

func TestAMemberSignsInThroughTheOrganizationsIdentitySource(t *testing.T) {
	h, org, orgs, provider, providerID := perUserHarness(t, 2)

	result, _ := h.signIn(h.wireVersion(), orgIdentity(providerID, "", "pc-1"))
	require.Equal(t, termv1.Status_STATUS_AUTH_PENDING, result.Status)
	pending := result.Reject
	require.Equal(t, models.OrgProviderOIDC, pending.GetIssuer())
	require.Equal(t, "hexlm", pending.GetAppId(), "the client ID goes into the authorization request")
	require.NotEmpty(t, pending.GetNonce())
	require.Len(t, pending.GetCodeChallenge(), 43, "an S256 challenge")
	require.Equal(t, publicBase+"/api/oauth/callback/"+providerID, pending.GetRedirectUri())

	provider.Register("code-1", oidctest.Grant{Subject: "sub-zhang", Name: "张三", Nonce: pending.GetNonce(), Challenge: pending.GetCodeChallenge()})
	require.Equal(t, oauthlogin.ResultDone, h.orgCallback(providerID, pending.GetState(), "code-1").Result)
	boot := h.mustSignIn(orgIdentity(providerID, pending.GetAuthTicket(), "pc-1"))
	require.True(t, boot.Rights.GetTimeValid(), "a member's rights are the organization's")

	members, err := orgs.Members(lineID, org.OrganizationID, h.now)
	require.NoError(t, err)
	require.Len(t, members, 1)
	require.Equal(t, "张三", members[0].Name)
	require.Equal(t, services.MemberSourceIdP, members[0].Source)
	logs := h.loginLogs()
	require.Equal(t, "org_oauth", logs[len(logs)-1].LoginMethod)
	trail := h.seatLog()
	require.Equal(t, models.SeatGranted, trail[len(trail)-1].Outcome)
	require.Equal(t, members[0].EndUserID, *trail[len(trail)-1].EndUserID)
}

func TestAPersonTakesOneSeatHoweverManyMachinesTheyUse(t *testing.T) {
	h, org, orgs, provider, providerID := perUserHarness(t, 1)
	h.mustSignIn(orgIdentity(providerID, h.orgAuthorize(provider, providerID, "pc-1", "sub-zhang", "张三"), "pc-1"))
	h.mustSignIn(orgIdentity(providerID, h.orgAuthorize(provider, providerID, "pc-2", "sub-zhang", "张三"), "pc-2"))
	require.Len(t, h.store.List(termsession.Match{OrganizationID: org.OrganizationID}, h.now), 2, "both machines stay online")
	view, err := orgs.View(lineID, org.OrganizationID, h.now)
	require.NoError(t, err)
	require.Equal(t, 1, view.SeatsInUse)

	// Someone else finds the only seat taken.
	result, _ := h.signIn(h.wireVersion(), orgIdentity(providerID, h.orgAuthorize(provider, providerID, "pc-3", "sub-li", "李四"), "pc-3"))
	require.Equal(t, termv1.Status_STATUS_SEAT_POOL_FULL, result.Status)
}

func TestAStoppedMemberIsTurnedAwayUntilResumed(t *testing.T) {
	h, org, orgs, provider, providerID := perUserHarness(t, 2)
	boot := h.mustSignIn(orgIdentity(providerID, h.orgAuthorize(provider, providerID, "pc-1", "sub-zhang", "张三"), "pc-1"))
	session, err := h.store.Get(boot.Session.ID, h.now)
	require.NoError(t, err)
	require.NoError(t, orgs.StopMember(lineID, org.OrganizationID, session.EndUserID, h.now))
	_, err = h.store.Get(boot.Session.ID, h.now)
	require.Error(t, err, "stopping ends the session on the spot")

	ticket := h.orgAuthorize(provider, providerID, "pc-1", "sub-zhang", "张三")
	result, _ := h.signIn(h.wireVersion(), orgIdentity(providerID, ticket, "pc-1"))
	require.Equal(t, termv1.Status_STATUS_SEAT_UNASSIGNED, result.Status)

	require.NoError(t, orgs.ResumeMember(lineID, org.OrganizationID, session.EndUserID, "owner", h.now))
	h.mustSignIn(orgIdentity(providerID, h.orgAuthorize(provider, providerID, "pc-1", "sub-zhang", "张三"), "pc-1"))
}

func TestAnUnreachableIdentitySourceAnswers31(t *testing.T) {
	h, _, _, provider, providerID := perUserHarness(t, 2)
	result, _ := h.signIn(h.wireVersion(), orgIdentity(providerID, "", "pc-1"))
	pending := result.Reject
	// The process caches discovery for an hour, so the token call is what fails.
	provider.Server.Close()
	require.Equal(t, oauthlogin.ResultFailed, h.orgCallback(providerID, pending.GetState(), "code-x").Result)
	result, _ = h.signIn(h.wireVersion(), orgIdentity(providerID, pending.GetAuthTicket(), "pc-1"))
	require.Equal(t, termv1.Status_STATUS_IDP_UNREACHABLE, result.Status)
}

func TestIdentitySourcesOfDisabledOrUnknownOrganizationsAdmitNobody(t *testing.T) {
	h, org, orgs, _, providerID := perUserHarness(t, 2)
	require.Equal(t, termv1.Status_STATUS_AUTH_FAILED, h.status(orgIdentity("opAAAAAAAAAAAAAA", "", "pc-1")))
	_, _, err := orgs.SetStatus(lineID, org.OrganizationID, models.OrgStatusDisabled, h.now)
	require.NoError(t, err)
	require.Equal(t, termv1.Status_STATUS_SEAT_UNASSIGNED, h.status(orgIdentity(providerID, "", "pc-1")))
}
