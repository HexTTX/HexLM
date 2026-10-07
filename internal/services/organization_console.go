package services

import (
	"errors"
	"sort"
	"strings"
	"time"

	"hexlm/database/models"
	"hexlm/internal/kit"
	"hexlm/internal/termsession"

	"gorm.io/gorm"
)

// Status filters of the console's organization list. Expired is an enabled organization past its
// end date; a disabled one counts as disabled whatever its date.
const (
	OrgFilterActive   = "active"
	OrgFilterExpired  = "expired"
	OrgFilterDisabled = "disabled"
)

// Errors of the organization console.
var (
	ErrOrganizationFilterInvalid = errors.New("organization filter is invalid")
	ErrSharedCredentialNotFound  = errors.New("identity is not a shared credential of the organization")
)

// OrganizationView is an organization as the console shows it, with where its seats stand.
type OrganizationView struct {
	OrganizationID string     `json:"organization_id"`
	Name           string     `json:"name"`
	SeatCap        int        `json:"seat_cap"`
	MemberMode     string     `json:"member_mode"`
	Status         string     `json:"status"`
	Expired        bool       `json:"expired"`
	ExpiresAt      *time.Time `json:"expires_at"`
	// SeatsInUse counts the seats taken: live sessions by chain, or by person in a per-user
	// organization. Listed counts live chains on the list, or members on it; Registered all live
	// chains.
	SeatsInUse int       `json:"seats_in_use"`
	Listed     int64     `json:"listed"`
	Registered int64     `json:"registered"`
	ChainCap   int       `json:"chain_cap"`
	CreatedAt  time.Time `json:"created_at"`
}

// OrganizationFilter narrows the console list to one line.
type OrganizationFilter struct {
	AppID   string
	Status  string
	Keyword string
	Now     time.Time
}

// Lookup finds an organization by its ID alone, so a caller can check who owns its line.
func (s *OrganizationService) Lookup(orgID string) (*models.Organization, error) {
	var org models.Organization
	err := s.db.Where("organization_id = ?", orgID).Take(&org).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrOrganizationNotFound
	}
	if err != nil {
		return nil, err
	}
	return &org, nil
}

// EnterpriseEnabled reports whether the line takes enterprise authorization.
func (s *OrganizationService) EnterpriseEnabled(appID string) (bool, error) {
	app, err := LoadTerminalApp(s.db, appID)
	if err != nil {
		return false, err
	}
	return app.EnterpriseEnabled, nil
}

// LineName returns the name of the line, which the enterprise admin's console shows in its header.
func (s *OrganizationService) LineName(appID string) (string, error) {
	var app models.App
	if err := s.db.Select("name").Where("app_id = ?", appID).Take(&app).Error; err != nil {
		return "", err
	}
	return app.Name, nil
}

// List returns the organizations of a line, oldest first, with their seat counts.
func (s *OrganizationService) List(filter OrganizationFilter) ([]OrganizationView, error) {
	query := s.db.Where("app_id = ?", filter.AppID)
	switch filter.Status {
	case "", "all":
	case OrgFilterActive:
		query = query.Where("status = ? AND (expires_at IS NULL OR expires_at > ?)", models.OrgStatusActive, filter.Now)
	case OrgFilterExpired:
		query = query.Where("status = ? AND expires_at IS NOT NULL AND expires_at <= ?", models.OrgStatusActive, filter.Now)
	case OrgFilterDisabled:
		query = query.Where("status = ?", models.OrgStatusDisabled)
	default:
		return nil, ErrOrganizationFilterInvalid
	}
	if keyword := kit.SanitizeSearchKeyword(strings.TrimSpace(filter.Keyword)); keyword != "" {
		query = query.Where("name LIKE ?", "%"+keyword+"%")
	}
	var orgs []models.Organization
	if err := query.Order("created_at").Order("organization_id").Find(&orgs).Error; err != nil {
		return nil, err
	}
	return s.views(filter.AppID, orgs, filter.Now)
}

// View returns one organization of the line with its seat counts.
func (s *OrganizationService) View(appID, orgID string, now time.Time) (*OrganizationView, error) {
	org, err := s.Get(appID, orgID)
	if err != nil {
		return nil, err
	}
	views, err := s.views(appID, []models.Organization{*org}, now)
	if err != nil {
		return nil, err
	}
	return &views[0], nil
}

type orgTally struct {
	OrganizationID string
	Total          int64
}

func (s *OrganizationService) views(appID string, orgs []models.Organization, now time.Time) ([]OrganizationView, error) {
	views := make([]OrganizationView, 0, len(orgs))
	if len(orgs) == 0 {
		return views, nil
	}
	var registered, listed []orgTally
	if err := s.db.Model(&models.ReissueCredential{}).
		Select("credentials.organization_id AS organization_id, COUNT(*) AS total").
		Joins("JOIN credentials ON credentials.end_user_id = reissue_credentials.end_user_id").
		Where("credentials.app_id = ? AND credentials.organization_id IS NOT NULL", appID).
		Where("reissue_credentials.revoked_at IS NULL AND reissue_credentials.expires_at > ?", now).
		Group("credentials.organization_id").Scan(&registered).Error; err != nil {
		return nil, err
	}
	if err := s.db.Model(&models.SeatGrant{}).
		Select("seat_grants.organization_id AS organization_id, COUNT(*) AS total").
		Joins("JOIN reissue_credentials ON reissue_credentials.chain_id = seat_grants.chain_id").
		Where("seat_grants.app_id = ? AND seat_grants.revoked_at IS NULL", appID).
		Where("reissue_credentials.revoked_at IS NULL AND reissue_credentials.expires_at > ?", now).
		Group("seat_grants.organization_id").Scan(&listed).Error; err != nil {
		return nil, err
	}
	var members []orgTally
	if err := s.db.Model(&models.SeatGrant{}).Select("organization_id, COUNT(*) AS total").
		Where("app_id = ? AND revoked_at IS NULL AND end_user_id IS NOT NULL AND chain_id IS NULL", appID).
		Group("organization_id").Scan(&members).Error; err != nil {
		return nil, err
	}
	held := map[string]map[string]bool{}
	for _, session := range termsession.Default().List(termsession.Match{AppIDs: []string{appID}}, now) {
		if session.OrganizationID != "" {
			if held[session.OrganizationID] == nil {
				held[session.OrganizationID] = map[string]bool{}
			}
			held[session.OrganizationID][session.SeatHolder()] = true
		}
	}
	for _, org := range orgs {
		listedHere := tallyOf(listed, org.OrganizationID)
		if PerUser(&org) {
			listedHere = tallyOf(members, org.OrganizationID)
		}
		views = append(views, OrganizationView{
			OrganizationID: org.OrganizationID, Name: org.Name, SeatCap: org.SeatCap, MemberMode: org.MemberMode,
			Status: org.Status, Expired: org.Active() && org.ExpiresAt != nil && !now.Before(*org.ExpiresAt),
			ExpiresAt: org.ExpiresAt, SeatsInUse: len(held[org.OrganizationID]), Listed: listedHere,
			Registered: tallyOf(registered, org.OrganizationID), ChainCap: org.ChainCap(), CreatedAt: org.CreatedAt,
		})
	}
	return views, nil
}

func tallyOf(tallies []orgTally, orgID string) int64 {
	for _, tally := range tallies {
		if tally.OrganizationID == orgID {
			return tally.Total
		}
	}
	return 0
}

// SharedCredentialView is one shared credential of an organization. Name is the user name or the
// dog serial; a card has none, since its number is shown only when it is made.
type SharedCredentialView struct {
	EndUserID  string    `json:"end_user_id"`
	Mode       string    `json:"mode"`
	Name       string    `json:"name"`
	CreatedAt  time.Time `json:"created_at"`
	Registered int       `json:"registered"`
	Online     int       `json:"online"`
}

// SharedCredentials lists the organization's shared credentials, oldest first, with how many
// machines each has registered and has online.
func (s *OrganizationService) SharedCredentials(appID, orgID string, now time.Time) ([]SharedCredentialView, error) {
	if _, err := s.Get(appID, orgID); err != nil {
		return nil, err
	}
	credentials, err := s.sharedCredentials(appID, orgID)
	if err != nil {
		return nil, err
	}
	var chains []models.ReissueCredential
	if err := s.db.Select("chain_id", "end_user_id").
		Where("app_id = ? AND revoked_at IS NULL AND expires_at > ? AND end_user_id IN (?)", appID, now, orgMembers(s.db, orgID)).
		Find(&chains).Error; err != nil {
		return nil, err
	}
	registered := map[string]int{}
	for _, chain := range chains {
		registered[chain.EndUserID]++
	}
	online := map[string]int{}
	for _, session := range termsession.Default().List(termsession.Match{AppIDs: []string{appID}, OrganizationID: orgID}, now) {
		online[session.EndUserID]++
	}
	for i := range credentials {
		credentials[i].Registered = registered[credentials[i].EndUserID]
		credentials[i].Online = online[credentials[i].EndUserID]
	}
	return credentials, nil
}

// SharedCredential returns one shared credential of the organization.
func (s *OrganizationService) SharedCredential(appID, orgID, endUserID string) (*SharedCredentialView, error) {
	if _, err := s.Get(appID, orgID); err != nil {
		return nil, err
	}
	credentials, err := s.sharedCredentials(appID, orgID, endUserID)
	if err != nil {
		return nil, err
	}
	if len(credentials) == 0 {
		return nil, ErrSharedCredentialNotFound
	}
	return &credentials[0], nil
}

// sharedCredentials reads the organization's credentials with their modes, all of them or the
// identities named.
func (s *OrganizationService) sharedCredentials(appID, orgID string, endUserIDs ...string) ([]SharedCredentialView, error) {
	query := s.db.Model(&models.Credential{}).
		Select("credentials.end_user_id", "credentials.user_name", "credentials.dog_serial", "end_users.mode", "end_users.created_at").
		Joins("JOIN end_users ON end_users.end_user_id = credentials.end_user_id").
		Where("credentials.app_id = ? AND credentials.organization_id = ?", appID, orgID)
	if len(endUserIDs) > 0 {
		query = query.Where("credentials.end_user_id IN ?", endUserIDs)
	}
	var rows []struct {
		EndUserID string
		UserName  *string
		DogSerial *string
		Mode      string
		CreatedAt time.Time
	}
	if err := query.Order("end_users.created_at").Order("credentials.end_user_id").Scan(&rows).Error; err != nil {
		return nil, err
	}
	// A member from the identity source is named by what the source last called them.
	var named []models.OAuthBinding
	if err := s.db.Select("end_user_id", "display_name").Where("app_id = ? AND end_user_id IN (?)", appID, orgMembers(s.db, orgID)).
		Where("display_name <> ''").Find(&named).Error; err != nil {
		return nil, err
	}
	names := map[string]string{}
	for _, binding := range named {
		names[binding.EndUserID] = binding.DisplayName
	}
	credentials := make([]SharedCredentialView, 0, len(rows))
	for _, row := range rows {
		credential := SharedCredentialView{EndUserID: row.EndUserID, Mode: row.Mode, CreatedAt: row.CreatedAt}
		switch {
		case row.UserName != nil:
			credential.Name = *row.UserName
		case row.DogSerial != nil:
			credential.Name = *row.DogSerial
		default:
			credential.Name = names[row.EndUserID]
		}
		credentials = append(credentials, credential)
	}
	return credentials, nil
}

// orgMembers selects the identities of the organization's credentials.
func orgMembers(db *gorm.DB, orgID string) *gorm.DB {
	return db.Model(&models.Credential{}).Select("end_user_id").Where("organization_id = ?", orgID)
}

// ResetSharedPassword gives a shared account a new generated password and returns it; it is shown
// this once. Machines already signed in stay: only new sign-ins need it.
func (s *OrganizationService) ResetSharedPassword(appID, orgID, endUserID string, now time.Time) (string, error) {
	if _, err := s.SharedCredential(appID, orgID, endUserID); err != nil {
		return "", err
	}
	password, err := kit.GenerateAccountPassword()
	if err != nil {
		return "", err
	}
	if err := NewIdentityService(s.db).ResetPassword(appID, endUserID, password, now); err != nil {
		return "", err
	}
	return password, nil
}

// EraseShared erases one shared credential by the erase rules: its chains and their grants go,
// its sessions end, and the seat trail stays unlinked. Enforcement that has not ended refuses it.
func (s *OrganizationService) EraseShared(appID, orgID, endUserID string, now time.Time) error {
	if _, err := s.SharedCredential(appID, orgID, endUserID); err != nil {
		return err
	}
	return NewIdentityService(s.db).Erase(appID, endUserID, now)
}

// OrganizationDevice is one machine registered under the organization: a live chain of one of its
// shared credentials, with the session on it when there is one. Address fields are left empty for
// viewers who may not see where a machine is.
type OrganizationDevice struct {
	ChainID          string     `json:"chain_id"`
	DeviceInfo       string     `json:"device_info"`
	EndUserID        string     `json:"end_user_id"`
	CredentialMode   string     `json:"credential_mode"`
	CredentialName   string     `json:"credential_name"`
	RegisteredAt     time.Time  `json:"registered_at"`
	Listed           bool       `json:"listed"`
	Status           string     `json:"status"`
	IP               string     `json:"ip,omitempty"`
	Location         string     `json:"location,omitempty"`
	Carrier          string     `json:"carrier,omitempty"`
	LastHeartbeatAt  *time.Time `json:"last_heartbeat_at"`
	SessionExpiresAt *time.Time `json:"session_expires_at"`
}

// OrganizationDevices is the organization's machine list with its seat counts.
type OrganizationDevices struct {
	Summary OrganizationView     `json:"summary"`
	Items   []OrganizationDevice `json:"items"`
}

// Devices lists the machines registered under the organization: those not on the list first, then
// the listed ones, each group earliest registered first.
func (s *OrganizationService) Devices(appID, orgID string, withAddress bool, now time.Time) (*OrganizationDevices, error) {
	summary, err := s.View(appID, orgID, now)
	if err != nil {
		return nil, err
	}
	credentials, err := s.sharedCredentials(appID, orgID)
	if err != nil {
		return nil, err
	}
	byIdentity := map[string]SharedCredentialView{}
	for _, credential := range credentials {
		byIdentity[credential.EndUserID] = credential
	}
	var chains []models.ReissueCredential
	if err := s.db.Where("app_id = ? AND revoked_at IS NULL AND expires_at > ? AND end_user_id IN (?)", appID, now, orgMembers(s.db, orgID)).
		Order("created_at").Order("chain_id").Find(&chains).Error; err != nil {
		return nil, err
	}
	var granted []string
	if err := s.db.Model(&models.SeatGrant{}).Where("organization_id = ? AND revoked_at IS NULL AND chain_id IS NOT NULL", orgID).
		Pluck("chain_id", &granted).Error; err != nil {
		return nil, err
	}
	listed := map[string]bool{}
	for _, chainID := range granted {
		listed[chainID] = true
	}
	sessions := map[string]termsession.Session{}
	for _, session := range termsession.Default().List(termsession.Match{AppIDs: []string{appID}, OrganizationID: orgID}, now) {
		sessions[session.ChainID] = session
	}
	cutoff := adminSessionOnlineCutoff(now)
	devices := &OrganizationDevices{Summary: *summary, Items: make([]OrganizationDevice, 0, len(chains))}
	for _, chain := range chains {
		credential := byIdentity[chain.EndUserID]
		device := OrganizationDevice{
			ChainID: chain.ChainID, DeviceInfo: chain.DeviceLabel, EndUserID: chain.EndUserID,
			CredentialMode: credential.Mode, CredentialName: credential.Name, RegisteredAt: chain.CreatedAt,
			Listed: listed[chain.ChainID], Status: SessionStatusOffline,
		}
		if session, ok := sessions[chain.ChainID]; ok {
			lastSeen, expires := session.LastSeenAt, session.ExpiresAt
			device.Status = sessionStatus(session, cutoff)
			device.LastHeartbeatAt, device.SessionExpiresAt = &lastSeen, &expires
			if withAddress {
				metadata := ResolveIPDisplayMetadata(session.IP)
				device.IP, device.Location, device.Carrier = session.IP, metadata.Location, metadata.Carrier
			}
		}
		devices.Items = append(devices.Items, device)
	}
	sort.SliceStable(devices.Items, func(i, j int) bool {
		return !devices.Items[i].Listed && devices.Items[j].Listed
	})
	return devices, nil
}

// SeatLogFilter pages through one organization's seat trail.
type SeatLogFilter struct {
	AppID          string
	OrganizationID string
	Outcome        string
	Page           int
	PageSize       int
}

// SeatLogView is one row of the seat trail. The machine is named by its chain; a chain erased with
// its credential leaves the row without one.
type SeatLogView struct {
	SeatLogID      string     `json:"seat_log_id"`
	Outcome        string     `json:"outcome"`
	Repeat         int64      `json:"repeat"`
	OccurredAt     time.Time  `json:"occurred_at"`
	LastAt         *time.Time `json:"last_at"`
	ChainID        *string    `json:"chain_id"`
	DeviceInfo     string     `json:"device_info"`
	EndUserID      string     `json:"end_user_id"`
	CredentialMode string     `json:"credential_mode"`
	CredentialName string     `json:"credential_name"`
}

// SeatLogs returns a page of the organization's seat trail, latest decision first.
func (s *OrganizationService) SeatLogs(filter SeatLogFilter) ([]SeatLogView, int64, error) {
	if _, err := s.Get(filter.AppID, filter.OrganizationID); err != nil {
		return nil, 0, err
	}
	query := s.db.Model(&models.SeatLog{}).Where("organization_id = ?", filter.OrganizationID)
	switch filter.Outcome {
	case "", "all":
	case models.SeatGranted, models.SeatUnassigned, models.SeatPoolFull:
		query = query.Where("outcome = ?", filter.Outcome)
	default:
		return nil, 0, ErrOrganizationFilterInvalid
	}
	var total int64
	if err := query.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	page, size := normalizeServicePagination(filter.Page, filter.PageSize)
	var rows []models.SeatLog
	if err := query.Order("last_at DESC").Order("seat_log_id DESC").Offset((page - 1) * size).Limit(size).Find(&rows).Error; err != nil {
		return nil, 0, err
	}
	chainIDs := make([]string, 0, len(rows))
	for _, row := range rows {
		if row.ChainID != nil {
			chainIDs = append(chainIDs, *row.ChainID)
		}
	}
	chains := map[string]models.ReissueCredential{}
	if len(chainIDs) > 0 {
		var found []models.ReissueCredential
		if err := s.db.Select("chain_id", "end_user_id", "device_label").Where("chain_id IN ?", chainIDs).Find(&found).Error; err != nil {
			return nil, 0, err
		}
		for _, chain := range found {
			chains[chain.ChainID] = chain
		}
	}
	credentials, err := s.sharedCredentials(filter.AppID, filter.OrganizationID)
	if err != nil {
		return nil, 0, err
	}
	byIdentity := map[string]SharedCredentialView{}
	for _, credential := range credentials {
		byIdentity[credential.EndUserID] = credential
	}
	views := make([]SeatLogView, 0, len(rows))
	for _, row := range rows {
		view := SeatLogView{
			SeatLogID: row.SeatLogID, Outcome: row.Outcome, Repeat: row.Repeat, OccurredAt: row.OccurredAt,
			LastAt: row.LastAt, ChainID: row.ChainID,
		}
		if row.ChainID != nil {
			if chain, ok := chains[*row.ChainID]; ok {
				credential := byIdentity[chain.EndUserID]
				view.DeviceInfo, view.EndUserID = chain.DeviceLabel, chain.EndUserID
				view.CredentialMode, view.CredentialName = credential.Mode, credential.Name
			}
		}
		views = append(views, view)
	}
	return views, total, nil
}
