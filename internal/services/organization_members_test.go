package services

import (
	"context"
	"testing"
	"time"

	"hexlm/database/models"
	"hexlm/internal/oidc"
	"hexlm/internal/oidc/oidctest"
	"hexlm/internal/termsession"

	"github.com/stretchr/testify/require"
)

func openPerUserOrg(t *testing.T, orgs *OrganizationService, name string, seats int) *models.Organization {
	t.Helper()
	org, err := orgs.Create(orgTestLine, OrganizationInput{Name: name, SeatCap: seats, MemberMode: models.OrgMemberPerUser}, identityTestNow)
	require.NoError(t, err)
	return org
}

func TestPerUserOrganizationsOpenAccountsOnTheList(t *testing.T) {
	useFastIdentityKdf(t, 8)
	db, orgs, _ := setupOrganizationTest(t)
	_, err := orgs.Create(orgTestLine, OrganizationInput{Name: "Bad", MemberMode: "everyone"}, identityTestNow)
	require.ErrorIs(t, err, ErrMemberModeInvalid)
	office := openPerUserOrg(t, orgs, "Office", 2)
	require.Equal(t, models.OrgMemberPerUser, office.MemberMode)

	// Only accounts: a per-user organization has no shared cards or dogs.
	_, _, err = orgs.CreateSharedCard(orgTestLine, office.OrganizationID, identityTestNow)
	require.ErrorIs(t, err, ErrOrganizationPerUserAccounts)
	_, err = orgs.EnrollSharedDogs(orgTestLine, office.OrganizationID, []DogInput{{Serial: "D1"}}, identityTestNow)
	require.ErrorIs(t, err, ErrOrganizationPerUserAccounts)

	lisi, err := orgs.CreateSharedAccount(orgTestLine, office.OrganizationID, "lisi", "Correct-Horse-9", "owner", identityTestNow)
	require.NoError(t, err)
	listed, err := orgs.HasMemberGrant(office.OrganizationID, lisi.EndUser.EndUserID)
	require.NoError(t, err)
	require.True(t, listed, "an account the owner opens is on the list at once")

	members, err := orgs.Members(orgTestLine, office.OrganizationID, identityTestNow)
	require.NoError(t, err)
	require.Equal(t, []MemberView{{
		EndUserID: lisi.EndUser.EndUserID, Source: MemberSourceAccount, Name: "lisi", Status: MemberActive, JoinedAt: identityTestNow,
	}}, members)
	view, err := orgs.View(orgTestLine, office.OrganizationID, identityTestNow)
	require.NoError(t, err)
	require.Equal(t, int64(1), view.Listed, "a per-user organization lists people")

	// Stopping ends the member's sessions and takes them off; resuming puts them back once.
	store := termsession.Default()
	_, err = store.CreateSeated(termsession.Session{
		SessionID: "s1", AppID: orgTestLine, EndUserID: lisi.EndUser.EndUserID, OrganizationID: office.OrganizationID,
		ChainID: "c1", SeatKey: lisi.EndUser.EndUserID, ExpiresAt: identityTestNow.Add(time.Hour), HardExpiresAt: identityTestNow.Add(time.Hour),
	}, 2, identityTestNow)
	require.NoError(t, err)
	require.NoError(t, orgs.StopMember(orgTestLine, office.OrganizationID, lisi.EndUser.EndUserID, identityTestNow))
	require.Empty(t, store.List(termsession.Match{OrganizationID: office.OrganizationID}, identityTestNow))
	members, err = orgs.Members(orgTestLine, office.OrganizationID, identityTestNow)
	require.NoError(t, err)
	require.Equal(t, MemberStopped, members[0].Status)
	require.NoError(t, orgs.ResumeMember(orgTestLine, office.OrganizationID, lisi.EndUser.EndUserID, "owner", identityTestNow))
	require.NoError(t, orgs.ResumeMember(orgTestLine, office.OrganizationID, lisi.EndUser.EndUserID, "owner", identityTestNow))
	var grants int64
	require.NoError(t, db.Model(&models.SeatGrant{}).Where("end_user_id = ?", lisi.EndUser.EndUserID).Count(&grants).Error)
	require.Equal(t, int64(2), grants, "the stopped grant stays as history, the resumed one is new")

	// A shared organization has no members.
	lab := openOrg(t, orgs, "Lab", 1)
	_, err = orgs.Members(orgTestLine, lab.OrganizationID, identityTestNow)
	require.ErrorIs(t, err, ErrOrganizationNotPerUser)
	require.ErrorIs(t, orgs.StopMember(orgTestLine, lab.OrganizationID, lisi.EndUser.EndUserID, identityTestNow), ErrOrganizationNotPerUser)
}

func TestMemberSignInMakesTheMemberOnceAndKeepsTheirName(t *testing.T) {
	useFastIdentityKdf(t, 8)
	db, orgs, app := setupOrganizationTest(t)
	office := openPerUserOrg(t, orgs, "Office", 2)
	identities := NewIdentityService(db)
	input := MemberSignInInput{App: app, Org: office, ProviderID: "opAAAAAAAAAAAAAA", Subject: "sub-1", Name: "张三", Now: identityTestNow}
	first, err := identities.MemberSignIn(input)
	require.NoError(t, err)
	require.Equal(t, models.EndUserModeOAuthID, first.EndUser.Mode)
	require.Equal(t, office.OrganizationID, *first.Credential.OrganizationID)
	listed, err := orgs.HasMemberGrant(office.OrganizationID, first.EndUser.EndUserID)
	require.NoError(t, err)
	require.True(t, listed, "the first sign-in puts the person on the list")

	input.Name = "张三丰"
	again, err := identities.MemberSignIn(input)
	require.NoError(t, err)
	require.Equal(t, first.EndUser.EndUserID, again.EndUser.EndUserID)
	members, err := orgs.Members(orgTestLine, office.OrganizationID, identityTestNow)
	require.NoError(t, err)
	require.Len(t, members, 1)
	require.Equal(t, MemberSourceIdP, members[0].Source)
	require.Equal(t, "张三丰", members[0].Name, "the name follows the latest sign-in")

	// The key is the identity itself, never a personal key on the user detail.
	bindings, err := identities.OAuthBindings(orgTestLine, first.EndUser.EndUserID)
	require.NoError(t, err)
	require.Empty(t, bindings)

	// A stopped member who signs in again stays stopped.
	require.NoError(t, orgs.StopMember(orgTestLine, office.OrganizationID, first.EndUser.EndUserID, identityTestNow))
	_, err = identities.MemberSignIn(input)
	require.NoError(t, err)
	listed, err = orgs.HasMemberGrant(office.OrganizationID, first.EndUser.EndUserID)
	require.NoError(t, err)
	require.False(t, listed)
}

func TestPerUserSeatTrailMergesBySamePerson(t *testing.T) {
	useFastIdentityKdf(t, 8)
	db, orgs, app := setupOrganizationTest(t)
	office := openPerUserOrg(t, orgs, "Office", 1)
	member, err := orgs.CreateSharedAccount(orgTestLine, office.OrganizationID, "wang", "Correct-Horse-9", "owner", identityTestNow)
	require.NoError(t, err)
	a, err := openOrgChain(t, db, app, office, member.EndUser.EndUserID, "pc-a", identityTestNow)
	require.NoError(t, err)
	b, err := openOrgChain(t, db, app, office, member.EndUser.EndUserID, "pc-b", identityTestNow)
	require.NoError(t, err)
	require.NoError(t, orgs.RecordGate(office, a.Chain.ChainID, models.SeatPoolFull, identityTestNow))
	require.NoError(t, orgs.RecordGate(office, b.Chain.ChainID, models.SeatPoolFull, identityTestNow.Add(time.Minute)))
	rows, total, err := orgs.SeatLogs(SeatLogFilter{AppID: orgTestLine, OrganizationID: office.OrganizationID})
	require.NoError(t, err)
	require.Equal(t, int64(1), total, "one person refused on two machines is one row")
	require.Equal(t, int64(2), rows[0].Repeat)
	require.Equal(t, "wang", rows[0].CredentialName)
}

func TestIdentitySourcesAreSavedOnlyWhenDiscoveryAnswers(t *testing.T) {
	useFastIdentityKdf(t, 8)
	db, orgs, app := setupOrganizationTest(t)
	provider := oidctest.New(t, "hexlm", "s3cret")
	t.Cleanup(UseOIDCClient(oidc.NewClient(provider.Client())))
	office := openPerUserOrg(t, orgs, "Office", 2)
	ctx := context.Background()

	view, err := orgs.Provider(orgTestLine, office.OrganizationID)
	require.NoError(t, err)
	require.Nil(t, view)
	_, err = orgs.SaveProvider(ctx, orgTestLine, office.OrganizationID, OrgProviderInput{IssuerURL: "http://sso.test", ClientID: "hexlm", ClientSecret: "x"}, "owner", identityTestNow)
	require.ErrorIs(t, err, ErrOrgProviderInvalid)
	_, err = orgs.SaveProvider(ctx, orgTestLine, office.OrganizationID, OrgProviderInput{IssuerURL: provider.Issuer(), ClientID: "hexlm"}, "owner", identityTestNow)
	require.ErrorIs(t, err, ErrOrgProviderInvalid, "a new source needs its secret")
	_, err = orgs.SaveProvider(ctx, orgTestLine, office.OrganizationID, OrgProviderInput{IssuerURL: "https://127.0.0.1:1/none", ClientID: "hexlm", ClientSecret: "x"}, "owner", identityTestNow)
	require.ErrorIs(t, err, ErrOrgProviderUnreachable)

	saved, err := orgs.SaveProvider(ctx, orgTestLine, office.OrganizationID, OrgProviderInput{IssuerURL: provider.Issuer() + "/", ClientID: "hexlm", ClientSecret: "s3cret"}, "owner", identityTestNow)
	require.NoError(t, err)
	require.True(t, IsOrgProviderID(saved.ProviderID))
	require.Equal(t, provider.Issuer(), saved.IssuerURL)
	require.Equal(t, provider.Issuer()+"/authorize", saved.AuthorizationEndpoint)
	require.Contains(t, saved.CallbackURL, "/api/oauth/callback/"+saved.ProviderID)

	// Saving again without a secret keeps it; rotating replaces it.
	again, err := orgs.SaveProvider(ctx, orgTestLine, office.OrganizationID, OrgProviderInput{IssuerURL: provider.Issuer(), ClientID: "hexlm-2"}, "owner", identityTestNow)
	require.NoError(t, err)
	require.Equal(t, saved.ProviderID, again.ProviderID)
	source, err := OrgProviderForSignIn(db, orgTestLine, saved.ProviderID)
	require.NoError(t, err)
	require.Equal(t, "s3cret", source.ClientSecret)
	require.Equal(t, "hexlm-2", source.Provider.ClientID)
	_, err = orgs.RotateProviderSecret(orgTestLine, office.OrganizationID, "new secret", "admin", identityTestNow)
	require.ErrorIs(t, err, ErrOrgProviderInvalid)
	_, err = orgs.RotateProviderSecret(orgTestLine, office.OrganizationID, "n3w", "admin", identityTestNow)
	require.NoError(t, err)
	source, err = OrgProviderForSignIn(db, orgTestLine, saved.ProviderID)
	require.NoError(t, err)
	require.Equal(t, "n3w", source.ClientSecret)
	_, err = OrgProviderForSignIn(db, "other-line", saved.ProviderID)
	require.ErrorIs(t, err, ErrOrgProviderNotFound, "a source answers only on its own line")

	// A shared organization has no identity source; deleting the organization removes it.
	lab := openOrg(t, orgs, "Lab", 1)
	_, err = orgs.SaveProvider(ctx, orgTestLine, lab.OrganizationID, OrgProviderInput{IssuerURL: provider.Issuer(), ClientID: "hexlm", ClientSecret: "s"}, "owner", identityTestNow)
	require.ErrorIs(t, err, ErrOrganizationNotPerUser)
	_, _, err = orgs.SetStatus(orgTestLine, office.OrganizationID, models.OrgStatusDisabled, identityTestNow)
	require.NoError(t, err)
	require.NoError(t, orgs.Delete(orgTestLine, office.OrganizationID, identityTestNow))
	var left int64
	require.NoError(t, db.Model(&models.OrgProvider{}).Count(&left).Error)
	require.Zero(t, left)
	_ = app
}
