package services

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"hexlm/config"
	"hexlm/database/core"
	"hexlm/database/models"
	"hexlm/internal/kit"
	"hexlm/internal/termsession"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// Organization limits.
const (
	maxOrganizationNameRunes = 64
	maxOrganizationSeats     = 100000
)

// Errors of the organization service.
var (
	ErrOrganizationNotFound  = errors.New("organization not found")
	ErrOrganizationNameTaken = errors.New("organization name is already used on the line")
	ErrOrganizationInvalid   = errors.New("organization needs a name and a seat count in range")
	// ErrOrganizationSeatRaise is returned for more seats on the enterprise page: seats are bought.
	ErrOrganizationSeatRaise  = errors.New("seats are raised by an add-on order")
	ErrEnterpriseClosed       = errors.New("the line does not take enterprise authorization")
	ErrOrganizationActive     = errors.New("organization must be disabled first")
	ErrChainNotInOrganization = errors.New("device chain is not a live chain of the organization")
	ErrChainCapReached        = errors.New("organization has registered every device chain it may")
)

// OrganizationService keeps the enterprises of a line: their seats and end date, their shared
// credentials, the machines on their lists, and the trail of the seat gate.
type OrganizationService struct {
	db *gorm.DB
}

// NewOrganizationService creates an organization store. A DB may be injected for tests.
func NewOrganizationService(db ...*gorm.DB) *OrganizationService {
	return &OrganizationService{db: selectServiceDB(db...)}
}

// WithContext returns a service whose database work honors ctx.
func (s *OrganizationService) WithContext(ctx context.Context) *OrganizationService {
	if ctx == nil {
		return s
	}
	return &OrganizationService{db: s.db.WithContext(ctx)}
}

// OrganizationInput opens an organization. The console opens it with a name only and no seats,
// which its first renewal brings; the seats and end date stay for the
// organizations made before seat packs and for tests. A nil ExpiresAt never ends.
type OrganizationInput struct {
	Name      string
	SeatCap   int
	ExpiresAt *time.Time
	// MemberMode is shared or per_user; empty is shared. It never changes afterwards.
	MemberMode string
}

func (in OrganizationInput) normalized() (OrganizationInput, error) {
	in.Name = strings.TrimSpace(in.Name)
	if in.Name == "" || utf8.RuneCountInString(in.Name) > maxOrganizationNameRunes || in.SeatCap < 0 || in.SeatCap > maxOrganizationSeats {
		return in, ErrOrganizationInvalid
	}
	switch in.MemberMode {
	case "":
		in.MemberMode = models.OrgMemberShared
	case models.OrgMemberShared, models.OrgMemberPerUser:
	default:
		return in, ErrMemberModeInvalid
	}
	return in, nil
}

// Create opens an organization on a line that takes enterprise authorization, shared or per-user
// for good.
func (s *OrganizationService) Create(appID string, in OrganizationInput, now time.Time) (*models.Organization, error) {
	in, err := in.normalized()
	if err != nil {
		return nil, err
	}
	org := &models.Organization{
		OrganizationID: uuid.NewString(), AppID: appID, Name: in.Name, SeatCap: in.SeatCap,
		MemberMode: in.MemberMode, Status: models.OrgStatusActive, ExpiresAt: in.ExpiresAt,
		CreatedAt: now, UpdatedAt: now,
	}
	err = s.db.Transaction(func(tx *gorm.DB) error {
		app, err := LoadTerminalApp(tx, appID)
		if err != nil {
			return err
		}
		if !app.EnterpriseEnabled {
			return ErrEnterpriseClosed
		}
		if err := nameFree(tx, appID, in.Name, ""); err != nil {
			return err
		}
		return tx.Create(org).Error
	})
	if err != nil {
		return nil, err
	}
	return org, nil
}

func nameFree(tx *gorm.DB, appID, name, except string) error {
	var taken int64
	query := tx.Model(&models.Organization{}).Where("app_id = ? AND name = ?", appID, name)
	if except != "" {
		query = query.Where("organization_id <> ?", except)
	}
	if err := query.Count(&taken).Error; err != nil {
		return err
	}
	if taken > 0 {
		return ErrOrganizationNameTaken
	}
	return nil
}

// Get returns an organization of the line.
func (s *OrganizationService) Get(appID, orgID string) (*models.Organization, error) {
	return getOrganizationInTx(s.db, appID, orgID)
}

func getOrganizationInTx(tx *gorm.DB, appID, orgID string) (*models.Organization, error) {
	var org models.Organization
	err := tx.Where("app_id = ? AND organization_id = ?", appID, orgID).Take(&org).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrOrganizationNotFound
	}
	if err != nil {
		return nil, err
	}
	return &org, nil
}

// ForCredential returns the organization a credential belongs to, or nil for a personal one. A
// credential naming an organization that is gone reads as ErrOrganizationNotFound.
func (s *OrganizationService) ForCredential(appID string, credential *models.Credential) (*models.Organization, error) {
	if credential.OrganizationID == nil || *credential.OrganizationID == "" {
		return nil, nil
	}
	return s.Get(appID, *credential.OrganizationID)
}

// Update changes the name and lowers the seats; more seats come from an add-on order and the end
// date only from renewals. Fewer seats kick nobody: whoever goes offline
// cannot come back while the others still fill them.
func (s *OrganizationService) Update(appID, orgID, name string, seatCap int, now time.Time) (*models.Organization, error) {
	in, err := OrganizationInput{Name: name, SeatCap: seatCap}.normalized()
	if err != nil {
		return nil, err
	}
	var org *models.Organization
	err = s.db.Transaction(func(tx *gorm.DB) error {
		found, err := getOrganizationInTx(tx, appID, orgID)
		if err != nil {
			return err
		}
		if err := nameFree(tx, appID, in.Name, orgID); err != nil {
			return err
		}
		if in.SeatCap > found.SeatCap {
			return ErrOrganizationSeatRaise
		}
		found.Name, found.SeatCap, found.UpdatedAt = in.Name, in.SeatCap, now
		org = found
		return tx.Model(&models.Organization{}).Where("organization_id = ?", orgID).
			Updates(map[string]any{"name": in.Name, "seat_cap": in.SeatCap, "updated_at": now}).Error
	})
	if err != nil {
		return nil, err
	}
	return org, nil
}

// SetStatus enables or disables an organization and returns how many sessions that ended.
// Disabling ends every session it holds on the spot; afterwards its machines get SeatUnassigned
// until it is enabled again with its list intact.
func (s *OrganizationService) SetStatus(appID, orgID, status string, now time.Time) (*models.Organization, int, error) {
	if status != models.OrgStatusActive && status != models.OrgStatusDisabled {
		return nil, 0, ErrOrganizationInvalid
	}
	org, err := s.Get(appID, orgID)
	if err != nil {
		return nil, 0, err
	}
	if err := s.db.Model(&models.Organization{}).Where("organization_id = ?", orgID).
		Updates(map[string]any{"status": status, "updated_at": now}).Error; err != nil {
		return nil, 0, err
	}
	org.Status, org.UpdatedAt = status, now
	ended := 0
	if status == models.OrgStatusDisabled {
		ended = termsession.Default().End(termsession.Match{AppIDs: []string{appID}, OrganizationID: orgID}, termsession.EndSeatRevoked, now)
	}
	return org, ended, nil
}

// Delete removes a disabled organization. Its shared credentials are erased by the erase rules,
// and one under enforcement that has not ended stops the whole deletion before anything goes;
// the seat trail stays, unlinked from what was erased.
func (s *OrganizationService) Delete(appID, orgID string, now time.Time) error {
	org, err := s.Get(appID, orgID)
	if err != nil {
		return err
	}
	if org.Active() {
		return ErrOrganizationActive
	}
	var members []string
	if err := s.db.Model(&models.Credential{}).Where("app_id = ? AND organization_id = ?", appID, orgID).
		Pluck("end_user_id", &members).Error; err != nil {
		return err
	}
	if len(members) > 0 {
		var running int64
		if err := s.db.Model(&models.EnforcementRecord{}).
			Where("app_id = ? AND end_user_id IN ? AND status = ? AND (expires_at IS NULL OR expires_at > ?)", appID, members, models.EnforceStatusActive, now).
			Count(&running).Error; err != nil {
			return err
		}
		if running > 0 {
			return ErrEraseBlocked
		}
	}
	identities := NewIdentityService(s.db)
	for _, member := range members {
		if err := identities.Erase(appID, member, now); err != nil && !errors.Is(err, ErrEndUserNotFound) {
			return err
		}
	}
	var admins []string
	err = s.db.Transaction(func(tx *gorm.DB) error {
		orgs := tx.Model(&models.Organization{}).Select("organization_id").Where("organization_id = ?", orgID)
		if admins, err = deleteOrgAdminsTx(tx, orgs); err != nil {
			return err
		}
		if err := tx.Where("organization_id = ?", orgID).Delete(&models.OrgProvider{}).Error; err != nil {
			return err
		}
		return tx.Where("app_id = ? AND organization_id = ?", appID, orgID).Delete(&models.Organization{}).Error
	})
	if err != nil {
		return err
	}
	for _, admin := range admins {
		core.RefreshAdminCache(admin)
	}
	return nil
}

// CreateSharedAccount opens a user name and password for the organization: shared by its machines,
// or one member's own in a per-user organization, who is on the list at once.
func (s *OrganizationService) CreateSharedAccount(appID, orgID, userName, password, grantedBy string, now time.Time) (*Identity, error) {
	org, err := s.Get(appID, orgID)
	if err != nil {
		return nil, err
	}
	identity, err := NewIdentityService(s.db).CreateEndUser(CreateEndUserInput{
		AppID: appID, Mode: models.EndUserModeAccount, UserName: userName, Password: password, OrganizationID: orgID, Now: now,
	})
	if err != nil || !PerUser(org) {
		return identity, err
	}
	if err := grantMemberInTx(s.db, appID, orgID, identity.EndUser.EndUserID, grantedBy, now); err != nil {
		return nil, err
	}
	return identity, nil
}

// CreateSharedCard opens a shared card number for the organization and returns it; the number is
// shown this once and kept only as a hash. It signs in like any card identity but is no redeem
// code, so it can never be redeemed.
func (s *OrganizationService) CreateSharedCard(appID, orgID string, now time.Time) (*Identity, string, error) {
	org, err := s.Get(appID, orgID)
	if err != nil {
		return nil, "", err
	}
	if PerUser(org) {
		return nil, "", ErrOrganizationPerUserAccounts
	}
	seed := make([]byte, 16)
	if _, err := rand.Read(seed); err != nil {
		return nil, "", err
	}
	code, err := kit.DeriveCardCode(fmt.Sprintf("shared:%x", seed))
	if err != nil {
		return nil, "", err
	}
	identity, err := NewIdentityService(s.db).CreateEndUser(CreateEndUserInput{
		AppID: appID, Mode: models.EndUserModeOneCard, CardCode: code, OrganizationID: orgID, Now: now,
	})
	if err != nil {
		return nil, "", err
	}
	return identity, code, nil
}

// EnrollSharedDogs registers dogs as shared credentials of the organization, each independent of
// the others like the user list's enrollment.
func (s *OrganizationService) EnrollSharedDogs(appID, orgID string, dogs []DogInput, now time.Time) ([]DogEnrollment, error) {
	org, err := s.Get(appID, orgID)
	if err != nil {
		return nil, err
	}
	if PerUser(org) {
		return nil, ErrOrganizationPerUserAccounts
	}
	return NewIdentityService(s.db).enrollDogs(appID, orgID, dogs, now), nil
}

// liveOrgChainsInTx counts the live chains of the organization's credentials.
func liveOrgChainsInTx(tx *gorm.DB, orgID string, now time.Time) (int64, error) {
	var count int64
	err := tx.Model(&models.ReissueCredential{}).
		Where("revoked_at IS NULL AND expires_at > ? AND end_user_id IN (?)", now,
			tx.Model(&models.Credential{}).Select("end_user_id").Where("organization_id = ?", orgID)).
		Count(&count).Error
	return count, err
}

// LiveChainCount returns how many device chains the organization holds against its chain cap.
func (s *OrganizationService) LiveChainCount(orgID string, now time.Time) (int64, error) {
	return liveOrgChainsInTx(s.db, orgID, now)
}

// followSeatGrantTx moves a grant still in effect on an earlier chain of the identity on the same
// device to its new chain, so a machine assigned once stays assigned through retries, reinstalls
// and chain expiry. Grants removed from the list, or revoked with their chain, stay behind.
func followSeatGrantTx(tx *gorm.DB, endUserID, deviceID, newChainID string, now time.Time) error {
	var grants []models.SeatGrant
	earlier := tx.Model(&models.ReissueCredential{}).Select("chain_id").
		Where("end_user_id = ? AND device_id = ? AND chain_id <> ?", endUserID, deviceID, newChainID)
	if err := tx.Where("revoked_at IS NULL AND chain_id IN (?)", earlier).Order("granted_at DESC").Find(&grants).Error; err != nil {
		return err
	}
	for i, grant := range grants {
		update := map[string]any{"chain_id": newChainID}
		if i > 0 {
			// One grant per chain: older leftovers end where they are.
			update = map[string]any{"revoked_at": now}
		}
		if err := tx.Model(&models.SeatGrant{}).Where("grant_id = ?", grant.GrantID).Updates(update).Error; err != nil {
			return err
		}
	}
	return nil
}

// revokeChainGrantsTx ends the grants in effect on the chains the query selects.
func revokeChainGrantsTx(tx *gorm.DB, chains *gorm.DB, now time.Time) error {
	return tx.Model(&models.SeatGrant{}).Where("revoked_at IS NULL AND chain_id IN (?)", chains).Update("revoked_at", now).Error
}

// orgChainInTx returns a live chain of one of the organization's credentials.
func orgChainInTx(tx *gorm.DB, org *models.Organization, chainID string, now time.Time) (*models.ReissueCredential, error) {
	var chain models.ReissueCredential
	err := tx.Where("chain_id = ? AND app_id = ? AND revoked_at IS NULL AND expires_at > ? AND end_user_id IN (?)", chainID, org.AppID, now,
		tx.Model(&models.Credential{}).Select("end_user_id").Where("organization_id = ?", org.OrganizationID)).
		Take(&chain).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrChainNotInOrganization
	}
	if err != nil {
		return nil, err
	}
	return &chain, nil
}

// Grant puts a live chain of the organization on its list. A chain already on it keeps its grant.
func (s *OrganizationService) Grant(appID, orgID, chainID, grantedBy string, now time.Time) (*models.SeatGrant, error) {
	var grant *models.SeatGrant
	err := s.db.Transaction(func(tx *gorm.DB) error {
		org, err := getOrganizationInTx(tx, appID, orgID)
		if err != nil {
			return err
		}
		if _, err := orgChainInTx(tx, org, chainID, now); err != nil {
			return err
		}
		var existing models.SeatGrant
		err = tx.Where("chain_id = ? AND revoked_at IS NULL", chainID).Take(&existing).Error
		if err == nil {
			grant = &existing
			return nil
		}
		if !errors.Is(err, gorm.ErrRecordNotFound) {
			return err
		}
		chain := chainID
		grant = &models.SeatGrant{
			GrantID: uuid.NewString(), OrganizationID: orgID, AppID: appID, GrantedBy: grantedBy,
			ChainID: &chain, GrantedAt: now,
		}
		return tx.Create(grant).Error
	})
	if err != nil {
		return nil, err
	}
	return grant, nil
}

// Ungrant takes a chain off the list and ends its session on the spot; the chain itself stays
// registered. Taking off a chain that is not on the list changes nothing.
func (s *OrganizationService) Ungrant(appID, orgID, chainID string, now time.Time) error {
	if _, err := s.Get(appID, orgID); err != nil {
		return err
	}
	if err := s.db.Model(&models.SeatGrant{}).
		Where("organization_id = ? AND chain_id = ? AND revoked_at IS NULL", orgID, chainID).
		Update("revoked_at", now).Error; err != nil {
		return err
	}
	// Only a session of this organization ends, whatever chain the caller names.
	termsession.Default().End(termsession.Match{AppIDs: []string{appID}, OrganizationID: orgID, ChainID: chainID}, termsession.EndSeatRevoked, now)
	return nil
}

// DropChain clears an old machine out: its chain is revoked with its grant and its session ends,
// which frees a place under the chain cap. The machine has to sign in again and be assigned anew.
func (s *OrganizationService) DropChain(appID, orgID, chainID string, now time.Time) error {
	err := s.db.Transaction(func(tx *gorm.DB) error {
		org, err := getOrganizationInTx(tx, appID, orgID)
		if err != nil {
			return err
		}
		if _, err := orgChainInTx(tx, org, chainID, now); err != nil {
			return err
		}
		return revokeChainInTx(tx, chainID, now)
	})
	if err != nil {
		return err
	}
	termsession.Default().End(termsession.Match{ChainID: chainID}, termsession.EndDisconnected, now)
	return nil
}

// HasGrant reports whether the chain is on its organization's list.
func (s *OrganizationService) HasGrant(chainID string) (bool, error) {
	var count int64
	err := s.db.Model(&models.SeatGrant{}).Where("chain_id = ? AND revoked_at IS NULL", chainID).Limit(1).Count(&count).Error
	return count > 0, err
}

// RecordGate writes one decision of the seat gate. A refusal right after a refusal of the same
// machine with the same outcome adds to that row instead, so a machine retrying in a loop cannot
// grow the table; the row moves to the machine's newest chain, since every first authentication
// gives it one. In a per-user organization the same person stands for the same machine. An
// admission always starts a row of its own.
func (s *OrganizationService) RecordGate(org *models.Organization, chainID, outcome string, now time.Time) error {
	var owner *models.ReissueCredential
	var found models.ReissueCredential
	if err := s.db.Select("end_user_id", "device_id").Where("chain_id = ?", chainID).Take(&found).Error; err == nil {
		owner = &found
	} else if !errors.Is(err, gorm.ErrRecordNotFound) {
		return err
	}
	if outcome != models.SeatGranted {
		var last models.SeatLog
		rows := sameMachineRows(s.db, chainID, owner)
		if PerUser(org) && owner != nil {
			rows = s.db.Where("organization_id = ? AND end_user_id = ?", org.OrganizationID, owner.EndUserID)
		}
		err := rows.Order("occurred_at DESC").Order("seat_log_id DESC").Take(&last).Error
		switch {
		case err == nil && last.Outcome == outcome:
			return s.db.Model(&models.SeatLog{}).Where("seat_log_id = ?", last.SeatLogID).
				Updates(map[string]any{"repeat_count": gorm.Expr("repeat_count + 1"), "last_at": now, "chain_id": chainID}).Error
		case err != nil && !errors.Is(err, gorm.ErrRecordNotFound):
			return err
		}
	}
	chain := chainID
	row := &models.SeatLog{
		SeatLogID: uuid.NewString(), OrganizationID: org.OrganizationID, AppID: org.AppID, Outcome: outcome,
		Repeat: 1, OccurredAt: now, LastAt: &now, ChainID: &chain,
	}
	if owner != nil {
		row.EndUserID = &owner.EndUserID
	}
	return s.db.Create(row).Error
}

// sameMachineRows selects the seat log rows of every chain the identity held on the device the
// chain belongs to; for a chain the table does not know, the rows of that chain alone.
func sameMachineRows(db *gorm.DB, chainID string, owner *models.ReissueCredential) *gorm.DB {
	if owner == nil {
		return db.Where("chain_id = ?", chainID)
	}
	return db.Where("chain_id IN (?)", db.Model(&models.ReissueCredential{}).Select("chain_id").
		Where("end_user_id = ? AND device_id = ?", owner.EndUserID, owner.DeviceID))
}

// SweepSeatLogs deletes the seat log rows whose last decision is older than the retention.
func (s *OrganizationService) SweepSeatLogs(now time.Time) (int64, error) {
	result := s.db.Where("last_at < ?", now.Add(-config.GetSeatLogRetention())).Delete(&models.SeatLog{})
	return result.RowsAffected, result.Error
}

// ActiveOrganizationCount returns how many organizations of the line are not disabled.
func (s *OrganizationService) ActiveOrganizationCount(appID string) (int64, error) {
	var count int64
	err := s.db.Model(&models.Organization{}).Where("app_id = ? AND status = ?", appID, models.OrgStatusActive).Count(&count).Error
	return count, err
}
