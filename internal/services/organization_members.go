package services

import (
	"errors"
	"sort"
	"strings"
	"time"

	"hexlm/database/models"
	"hexlm/internal/termsession"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// Errors of per-user organizations.
var (
	// ErrOrganizationNotPerUser refuses member and identity-source actions on a shared organization.
	ErrOrganizationNotPerUser = errors.New("organization keeps shared credentials, not members")
	// ErrOrganizationPerUserAccounts refuses shared cards and dogs on a per-user organization, which
	// opens accounts only.
	ErrOrganizationPerUserAccounts = errors.New("per-user organization opens accounts only")
	ErrMemberModeInvalid           = errors.New("member mode is invalid")
)

// Member sources: the organization's identity source, or an account the owner opened.
const (
	MemberSourceIdP     = "idp"
	MemberSourceAccount = "account"
)

// Member states: on the list, or stopped.
const (
	MemberActive  = "active"
	MemberStopped = "stopped"
)

// PerUser reports whether the organization's members each have an identity of their own.
func PerUser(org *models.Organization) bool {
	return org != nil && org.MemberMode == models.OrgMemberPerUser
}

// MemberView is one member of a per-user organization as the console shows it.
type MemberView struct {
	EndUserID  string     `json:"end_user_id"`
	Source     string     `json:"source"`
	Name       string     `json:"name"`
	Status     string     `json:"status"`
	JoinedAt   time.Time  `json:"joined_at"`
	Online     int        `json:"online"`
	LastSeenAt *time.Time `json:"last_seen_at"`
}

// Members lists the members of a per-user organization: those on the list first, each group by
// when they joined.
func (s *OrganizationService) Members(appID, orgID string, now time.Time) ([]MemberView, error) {
	org, err := s.Get(appID, orgID)
	if err != nil {
		return nil, err
	}
	if !PerUser(org) {
		return nil, ErrOrganizationNotPerUser
	}
	credentials, err := s.sharedCredentials(appID, orgID)
	if err != nil {
		return nil, err
	}
	var granted []string
	if err := s.db.Model(&models.SeatGrant{}).Where("organization_id = ? AND revoked_at IS NULL AND end_user_id IS NOT NULL", orgID).
		Pluck("end_user_id", &granted).Error; err != nil {
		return nil, err
	}
	active := map[string]bool{}
	for _, id := range granted {
		active[id] = true
	}
	var seen []models.EndUser
	if err := s.db.Select("end_user_id", "last_seen_at").Where("end_user_id IN (?)", orgMembers(s.db, orgID)).Find(&seen).Error; err != nil {
		return nil, err
	}
	lastSeen := map[string]*time.Time{}
	for _, user := range seen {
		lastSeen[user.EndUserID] = user.LastSeenAt
	}
	online := map[string]int{}
	for _, session := range termsession.Default().List(termsession.Match{AppIDs: []string{appID}, OrganizationID: orgID}, now) {
		online[session.EndUserID]++
	}
	members := make([]MemberView, 0, len(credentials))
	for _, credential := range credentials {
		member := MemberView{
			EndUserID: credential.EndUserID, Source: MemberSourceAccount, Name: credential.Name, Status: MemberStopped,
			JoinedAt: credential.CreatedAt, Online: online[credential.EndUserID], LastSeenAt: lastSeen[credential.EndUserID],
		}
		if credential.Mode == models.EndUserModeOAuthID {
			member.Source = MemberSourceIdP
		}
		if active[credential.EndUserID] {
			member.Status = MemberActive
		}
		members = append(members, member)
	}
	sort.SliceStable(members, func(i, j int) bool {
		return members[i].Status == MemberActive && members[j].Status != MemberActive
	})
	return members, nil
}

// member returns the per-user organization and checks the identity is one of its members.
func (s *OrganizationService) member(tx *gorm.DB, appID, orgID, endUserID string) (*models.Organization, error) {
	org, err := getOrganizationInTx(tx, appID, orgID)
	if err != nil {
		return nil, err
	}
	if !PerUser(org) {
		return nil, ErrOrganizationNotPerUser
	}
	var count int64
	if err := tx.Model(&models.Credential{}).Where("app_id = ? AND organization_id = ? AND end_user_id = ?", appID, orgID, endUserID).
		Count(&count).Error; err != nil {
		return nil, err
	}
	if count == 0 {
		return nil, ErrSharedCredentialNotFound
	}
	return org, nil
}

// StopMember takes a member off the list and ends every session of theirs on the spot; they get
// SeatUnassigned until resumed. Stopping someone already stopped changes nothing.
func (s *OrganizationService) StopMember(appID, orgID, endUserID string, now time.Time) error {
	if _, err := s.member(s.db, appID, orgID, endUserID); err != nil {
		return err
	}
	if err := s.db.Model(&models.SeatGrant{}).Where("organization_id = ? AND end_user_id = ? AND revoked_at IS NULL", orgID, endUserID).
		Update("revoked_at", now).Error; err != nil {
		return err
	}
	termsession.Default().End(termsession.Match{AppIDs: []string{appID}, OrganizationID: orgID, EndUserID: endUserID}, termsession.EndSeatRevoked, now)
	return nil
}

// ResumeMember puts a stopped member back on the list with a grant of its own; one already on it
// keeps the grant they have.
func (s *OrganizationService) ResumeMember(appID, orgID, endUserID, grantedBy string, now time.Time) error {
	return s.db.Transaction(func(tx *gorm.DB) error {
		if _, err := s.member(tx, appID, orgID, endUserID); err != nil {
			return err
		}
		return grantMemberInTx(tx, appID, orgID, endUserID, grantedBy, now)
	})
}

// grantMemberInTx gives a member a grant unless one is in effect already.
func grantMemberInTx(tx *gorm.DB, appID, orgID, endUserID, grantedBy string, now time.Time) error {
	var count int64
	if err := tx.Model(&models.SeatGrant{}).Where("organization_id = ? AND end_user_id = ? AND revoked_at IS NULL", orgID, endUserID).
		Count(&count).Error; err != nil {
		return err
	}
	if count > 0 {
		return nil
	}
	member := endUserID
	return tx.Create(&models.SeatGrant{
		GrantID: uuid.NewString(), OrganizationID: orgID, AppID: appID, GrantedBy: grantedBy, EndUserID: &member, GrantedAt: now,
	}).Error
}

// HasMemberGrant reports whether a member of a per-user organization is on its list.
func (s *OrganizationService) HasMemberGrant(orgID, endUserID string) (bool, error) {
	var count int64
	err := s.db.Model(&models.SeatGrant{}).Where("organization_id = ? AND end_user_id = ? AND revoked_at IS NULL", orgID, endUserID).
		Limit(1).Count(&count).Error
	return count > 0, err
}

// Admits reports whether the seat list lets an identity of the organization in on a chain: the
// chain for a shared organization, the person for a per-user one.
func (s *OrganizationService) Admits(org *models.Organization, endUserID, chainID string) (bool, error) {
	if PerUser(org) {
		return s.HasMemberGrant(org.OrganizationID, endUserID)
	}
	return s.HasGrant(chainID)
}

// SeatKey is what a session of the organization holds its seat by: its chain in a shared
// organization, its person in a per-user one, so one person online on several machines takes one.
func SeatKey(org *models.Organization, endUserID, chainID string) string {
	if PerUser(org) {
		return endUserID
	}
	return chainID
}

// MemberSignInInput is a person the organization's identity source signed in.
type MemberSignInInput struct {
	App        *models.App
	Org        *models.Organization
	ProviderID string
	Subject    string
	Name       string
	Now        time.Time
}

// MemberSignIn returns the identity the identity source's person holds, refreshing the name the
// list shows, or makes it on their first sign-in: an identity of the organization with the key
// and a grant, so they are on the list at once. Two first sign-ins of one person at the same time
// end with the same identity.
func (s *IdentityService) MemberSignIn(input MemberSignInInput) (*Identity, error) {
	name := strings.TrimSpace(input.Name)
	found, err := s.FindByOAuth(input.App.AppID, input.ProviderID, input.Subject)
	if err == nil {
		if err := s.db.Model(&models.OAuthBinding{}).
			Where("app_id = ? AND issuer = ? AND subject_id = ? AND display_name <> ?", input.App.AppID, input.ProviderID, input.Subject, name).
			Update("display_name", name).Error; err != nil {
			return nil, err
		}
		return found, nil
	}
	if !errors.Is(err, ErrEndUserNotFound) {
		return nil, err
	}
	create := CreateEndUserInput{AppID: input.App.AppID, Mode: models.EndUserModeOAuthID, OrganizationID: input.Org.OrganizationID, Now: input.Now}
	credential, err := buildCredential(create)
	if err != nil {
		return nil, err
	}
	var identity *Identity
	err = s.db.Transaction(func(tx *gorm.DB) error {
		created, err := createEndUserInTx(tx, create, credential)
		if err != nil {
			return err
		}
		identity = created
		if err := bindOAuthInTx(tx, BindOAuthInput{
			App: input.App, EndUserID: created.EndUser.EndUserID, Issuer: input.ProviderID, Subject: input.Subject,
			DisplayName: name, Now: input.Now,
		}); err != nil {
			return err
		}
		return grantMemberInTx(tx, input.App.AppID, input.Org.OrganizationID, created.EndUser.EndUserID, "", input.Now)
	})
	if errors.Is(err, ErrOAuthSubjectTaken) {
		return s.FindByOAuth(input.App.AppID, input.ProviderID, input.Subject)
	}
	if err != nil {
		return nil, err
	}
	return identity, nil
}
