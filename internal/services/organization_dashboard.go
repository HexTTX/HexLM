package services

import (
	"time"

	"hexlm/database/models"
	"hexlm/internal/biztime"
	"hexlm/internal/kit"
	"hexlm/internal/termsession"

	"gorm.io/gorm"
)

// EnterpriseAuditModule is the operation log module of everything done to an organization; its
// rows target the organization's ID, which is how the admin trail finds them.
const EnterpriseAuditModule = "enterprise"

// Dashboard limits.
const (
	seatUsageDays      = 30
	maxAdminTrailItems = 50
)

// SeatUsageDay counts one business day of seat gate decisions. Merged refusals count every time,
// on the day of the first one.
type SeatUsageDay struct {
	Date       string `json:"date"`
	Granted    int64  `json:"granted"`
	Unassigned int64  `json:"unassigned"`
	PoolFull   int64  `json:"pool_full"`
}

// SeatUsage is the seat panel: the last thirty days, oldest first, and where seats stand today.
type SeatUsage struct {
	Days         []SeatUsageDay `json:"days"`
	InUse        int            `json:"in_use"`
	SeatCap      int            `json:"seat_cap"`
	RefusedToday int64          `json:"refused_today"`
}

// SeatUsage sums the seat log by business day over the last thirty days.
func (s *OrganizationService) SeatUsage(appID, orgID string, now time.Time) (*SeatUsage, error) {
	org, err := s.Get(appID, orgID)
	if err != nil {
		return nil, err
	}
	start := biztime.GetBizDayStart(now).AddDate(0, 0, -(seatUsageDays - 1))
	var rows []models.SeatLog
	if err := s.db.Select("outcome", "repeat_count", "occurred_at").
		Where("organization_id = ? AND occurred_at >= ?", orgID, start).Find(&rows).Error; err != nil {
		return nil, err
	}
	usage := &SeatUsage{Days: make([]SeatUsageDay, seatUsageDays), SeatCap: org.SeatCap}
	index := map[string]int{}
	for i := range usage.Days {
		date := biztime.ToBizDateStr(start.AddDate(0, 0, i))
		usage.Days[i].Date = date
		index[date] = i
	}
	for _, row := range rows {
		i, ok := index[biztime.ToBizDateStr(row.OccurredAt)]
		if !ok {
			continue
		}
		switch row.Outcome {
		case models.SeatGranted:
			usage.Days[i].Granted += row.Repeat
		case models.SeatUnassigned:
			usage.Days[i].Unassigned += row.Repeat
		case models.SeatPoolFull:
			usage.Days[i].PoolFull += row.Repeat
		}
	}
	today := usage.Days[seatUsageDays-1]
	usage.RefusedToday = today.Unassigned + today.PoolFull
	usage.InUse = len(termsession.Default().List(termsession.Match{AppIDs: []string{appID}, OrganizationID: orgID}, now))
	return usage, nil
}

// SeatTrailRow is one place given on the list: who gave it, to which machine, and when it ended.
type SeatTrailRow struct {
	GrantID        string     `json:"grant_id"`
	GrantedAt      time.Time  `json:"granted_at"`
	RevokedAt      *time.Time `json:"revoked_at"`
	GrantedBy      string     `json:"granted_by"`
	ChainID        *string    `json:"chain_id"`
	DeviceInfo     string     `json:"device_info"`
	EndUserID      string     `json:"end_user_id"`
	CredentialMode string     `json:"credential_mode"`
	CredentialName string     `json:"credential_name"`
}

// SeatTrail pages through the organization's list changes, latest first.
func (s *OrganizationService) SeatTrail(appID, orgID string, page, pageSize int) ([]SeatTrailRow, int64, error) {
	if _, err := s.Get(appID, orgID); err != nil {
		return nil, 0, err
	}
	query := s.db.Model(&models.SeatGrant{}).Where("organization_id = ?", orgID)
	var total int64
	if err := query.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	page, pageSize = normalizeServicePagination(page, pageSize)
	var grants []models.SeatGrant
	if err := query.Order("granted_at DESC").Order("grant_id DESC").Offset((page - 1) * pageSize).Limit(pageSize).Find(&grants).Error; err != nil {
		return nil, 0, err
	}
	chainIDs, granters := []string{}, []string{}
	for _, grant := range grants {
		if grant.ChainID != nil {
			chainIDs = append(chainIDs, *grant.ChainID)
		}
		granters = append(granters, grant.GrantedBy)
	}
	machines, err := s.machinesOf(appID, orgID, chainIDs)
	if err != nil {
		return nil, 0, err
	}
	names, err := consoleUserNames(s.db, granters)
	if err != nil {
		return nil, 0, err
	}
	rows := make([]SeatTrailRow, 0, len(grants))
	for _, grant := range grants {
		row := SeatTrailRow{GrantID: grant.GrantID, GrantedAt: grant.GrantedAt, RevokedAt: grant.RevokedAt, GrantedBy: names[grant.GrantedBy], ChainID: grant.ChainID}
		if grant.ChainID != nil {
			if machine, ok := machines[*grant.ChainID]; ok {
				row.DeviceInfo, row.EndUserID, row.CredentialMode, row.CredentialName = machine.DeviceInfo, machine.EndUserID, machine.CredentialMode, machine.CredentialName
			}
		}
		rows = append(rows, row)
	}
	return rows, total, nil
}

// DeviceTrailRow is one device chain the organization's credentials have held, live or not.
type DeviceTrailRow struct {
	ChainID        string     `json:"chain_id"`
	DeviceInfo     string     `json:"device_info"`
	EndUserID      string     `json:"end_user_id"`
	CredentialMode string     `json:"credential_mode"`
	CredentialName string     `json:"credential_name"`
	RegisteredAt   time.Time  `json:"registered_at"`
	RevokedAt      *time.Time `json:"revoked_at"`
	ExpiresAt      time.Time  `json:"expires_at"`
}

// DeviceTrail pages through the device chains of the organization's credentials, latest first.
// Chains of an erased credential are gone with it.
func (s *OrganizationService) DeviceTrail(appID, orgID string, page, pageSize int) ([]DeviceTrailRow, int64, error) {
	if _, err := s.Get(appID, orgID); err != nil {
		return nil, 0, err
	}
	query := s.db.Model(&models.ReissueCredential{}).Where("app_id = ? AND end_user_id IN (?)", appID, orgMembers(s.db, orgID))
	var total int64
	if err := query.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	page, pageSize = normalizeServicePagination(page, pageSize)
	var chains []models.ReissueCredential
	if err := query.Order("created_at DESC").Order("chain_id DESC").Offset((page - 1) * pageSize).Limit(pageSize).Find(&chains).Error; err != nil {
		return nil, 0, err
	}
	credentials, err := s.credentialsByIdentity(appID, orgID)
	if err != nil {
		return nil, 0, err
	}
	rows := make([]DeviceTrailRow, 0, len(chains))
	for _, chain := range chains {
		credential := credentials[chain.EndUserID]
		rows = append(rows, DeviceTrailRow{
			ChainID: chain.ChainID, DeviceInfo: chain.DeviceLabel, EndUserID: chain.EndUserID, CredentialMode: credential.Mode,
			CredentialName: credential.Name, RegisteredAt: chain.CreatedAt, RevokedAt: chain.RevokedAt, ExpiresAt: chain.ExpiresAt,
		})
	}
	return rows, total, nil
}

// AdminTrailRow is one console operation on the organization, without the operator's address.
type AdminTrailRow struct {
	LogID        string    `json:"log_id"`
	CreatedAt    time.Time `json:"created_at"`
	OperatorName string    `json:"operator_name"`
	OperatorRole string    `json:"operator_role"`
	Action       string    `json:"action"`
	Detail       string    `json:"detail"`
}

// AdminTrail returns the latest console operations on the organization, by the owner and by its
// own admins alike.
func (s *OrganizationService) AdminTrail(appID, orgID string, limit int) ([]AdminTrailRow, error) {
	if _, err := s.Get(appID, orgID); err != nil {
		return nil, err
	}
	if limit < 1 || limit > maxAdminTrailItems {
		limit = 10
	}
	var logs []models.OperationLog
	if err := s.db.Where("module = ? AND target_id = ?", EnterpriseAuditModule, orgID).
		Order("created_at DESC").Limit(limit).Find(&logs).Error; err != nil {
		return nil, err
	}
	dtos, err := newOperationLogDTOs(s.db, logs)
	if err != nil {
		return nil, err
	}
	rows := make([]AdminTrailRow, 0, len(dtos))
	for _, dto := range dtos {
		rows = append(rows, AdminTrailRow{
			LogID: dto.LogID, CreatedAt: dto.CreatedAt, OperatorName: dto.OperatorUsername, OperatorRole: dto.OperatorRole,
			Action: dto.Action, Detail: dto.Detail,
		})
	}
	return rows, nil
}

// AdminTrailFilter pages through an organization's operation log.
type AdminTrailFilter struct {
	AppID          string
	OrganizationID string
	Keyword        string
	StartDate      string
	EndDate        string
	Page           int
	PageSize       int
}

// AdminTrailPage pages through the operations on the organization, latest first; the search looks
// at the descriptions only, never at addresses.
func (s *OrganizationService) AdminTrailPage(filter AdminTrailFilter) ([]AdminTrailRow, int64, error) {
	if _, err := s.Get(filter.AppID, filter.OrganizationID); err != nil {
		return nil, 0, err
	}
	query := s.db.Model(&models.OperationLog{}).Where("module = ? AND target_id = ?", EnterpriseAuditModule, filter.OrganizationID)
	if keyword := kit.SanitizeSearchKeyword(filter.Keyword); keyword != "" {
		query = query.Where("detail LIKE ?", "%"+keyword+"%")
	}
	query = applyLogDateRange(query, filter.StartDate, filter.EndDate)
	var total int64
	if err := query.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	page, pageSize := normalizeServicePagination(filter.Page, filter.PageSize)
	var logs []models.OperationLog
	if err := query.Order("created_at DESC").Offset((page - 1) * pageSize).Limit(pageSize).Find(&logs).Error; err != nil {
		return nil, 0, err
	}
	dtos, err := newOperationLogDTOs(s.db, logs)
	if err != nil {
		return nil, 0, err
	}
	rows := make([]AdminTrailRow, 0, len(dtos))
	for _, dto := range dtos {
		rows = append(rows, AdminTrailRow{
			LogID: dto.LogID, CreatedAt: dto.CreatedAt, OperatorName: dto.OperatorUsername, OperatorRole: dto.OperatorRole,
			Action: dto.Action, Detail: dto.Detail,
		})
	}
	return rows, total, nil
}

// machine names a device chain the way the panels show it.
type machine struct {
	DeviceInfo     string
	EndUserID      string
	CredentialMode string
	CredentialName string
}

// machinesOf names the chains, revoked ones included; chains erased with their credential are absent.
func (s *OrganizationService) machinesOf(appID, orgID string, chainIDs []string) (map[string]machine, error) {
	machines := map[string]machine{}
	if len(chainIDs) == 0 {
		return machines, nil
	}
	var chains []models.ReissueCredential
	if err := s.db.Select("chain_id", "end_user_id", "device_label").Where("chain_id IN ?", chainIDs).Find(&chains).Error; err != nil {
		return nil, err
	}
	credentials, err := s.credentialsByIdentity(appID, orgID)
	if err != nil {
		return nil, err
	}
	for _, chain := range chains {
		credential := credentials[chain.EndUserID]
		machines[chain.ChainID] = machine{DeviceInfo: chain.DeviceLabel, EndUserID: chain.EndUserID, CredentialMode: credential.Mode, CredentialName: credential.Name}
	}
	return machines, nil
}

func (s *OrganizationService) credentialsByIdentity(appID, orgID string) (map[string]SharedCredentialView, error) {
	credentials, err := s.sharedCredentials(appID, orgID)
	if err != nil {
		return nil, err
	}
	byIdentity := make(map[string]SharedCredentialView, len(credentials))
	for _, credential := range credentials {
		byIdentity[credential.EndUserID] = credential
	}
	return byIdentity, nil
}

// consoleUserNames maps console account IDs to user names, deleted accounts included.
func consoleUserNames(db *gorm.DB, ids []string) (map[string]string, error) {
	names := map[string]string{}
	if len(ids) == 0 {
		return names, nil
	}
	var users []models.User
	if err := db.Unscoped().Select("user_id", "username").Where("user_id IN ?", ids).Find(&users).Error; err != nil {
		return nil, err
	}
	for _, user := range users {
		names[user.UserID] = user.Username
	}
	return names, nil
}

// SharedCredentialExport is everything the organization holds about one shared credential, for
// answering whoever it belongs to; it carries no addresses or device numbers.
type SharedCredentialExport struct {
	ExportedAt   time.Time `json:"exported_at"`
	Organization struct {
		ID   string `json:"id"`
		Name string `json:"name"`
	} `json:"organization"`
	Credential struct {
		EndUserID     string    `json:"end_user_id"`
		Mode          string    `json:"mode"`
		UserName      string    `json:"user_name,omitempty"`
		DogSerial     string    `json:"dog_serial,omitempty"`
		HasCardNumber bool      `json:"has_card_number"`
		CreatedAt     time.Time `json:"created_at"`
	} `json:"credential"`
	Devices    []DeviceTrailRow `json:"devices"`
	SeatGrants []SeatTrailRow   `json:"seat_grants"`
	SeatLogs   []SeatLogView    `json:"seat_logs"`
}

// ExportShared gathers one shared credential's machines, list places and seat trail.
func (s *OrganizationService) ExportShared(appID, orgID, endUserID string, now time.Time) (*SharedCredentialExport, error) {
	org, err := s.Get(appID, orgID)
	if err != nil {
		return nil, err
	}
	view, err := s.SharedCredential(appID, orgID, endUserID)
	if err != nil {
		return nil, err
	}
	var credential models.Credential
	if err := s.db.Where("app_id = ? AND end_user_id = ?", appID, endUserID).Take(&credential).Error; err != nil {
		return nil, err
	}
	export := &SharedCredentialExport{ExportedAt: now}
	export.Organization.ID, export.Organization.Name = org.OrganizationID, org.Name
	export.Credential.EndUserID, export.Credential.Mode, export.Credential.CreatedAt = view.EndUserID, view.Mode, view.CreatedAt
	if credential.UserName != nil {
		export.Credential.UserName = *credential.UserName
	}
	if credential.DogSerial != nil {
		export.Credential.DogSerial = *credential.DogSerial
	}
	export.Credential.HasCardNumber = credential.CardNumber != nil

	var chains []models.ReissueCredential
	if err := s.db.Where("app_id = ? AND end_user_id = ?", appID, endUserID).Order("created_at").Find(&chains).Error; err != nil {
		return nil, err
	}
	chainIDs := make([]string, 0, len(chains))
	export.Devices = make([]DeviceTrailRow, 0, len(chains))
	for _, chain := range chains {
		chainIDs = append(chainIDs, chain.ChainID)
		export.Devices = append(export.Devices, DeviceTrailRow{
			ChainID: chain.ChainID, DeviceInfo: chain.DeviceLabel, EndUserID: endUserID, CredentialMode: view.Mode,
			CredentialName: view.Name, RegisteredAt: chain.CreatedAt, RevokedAt: chain.RevokedAt, ExpiresAt: chain.ExpiresAt,
		})
	}
	export.SeatGrants, export.SeatLogs = []SeatTrailRow{}, []SeatLogView{}
	if len(chainIDs) == 0 {
		return export, nil
	}
	var grants []models.SeatGrant
	if err := s.db.Where("organization_id = ? AND chain_id IN ?", orgID, chainIDs).Order("granted_at").Find(&grants).Error; err != nil {
		return nil, err
	}
	granters := make([]string, 0, len(grants))
	for _, grant := range grants {
		granters = append(granters, grant.GrantedBy)
	}
	names, err := consoleUserNames(s.db, granters)
	if err != nil {
		return nil, err
	}
	labels := map[string]string{}
	for _, chain := range chains {
		labels[chain.ChainID] = chain.DeviceLabel
	}
	for _, grant := range grants {
		export.SeatGrants = append(export.SeatGrants, SeatTrailRow{
			GrantID: grant.GrantID, GrantedAt: grant.GrantedAt, RevokedAt: grant.RevokedAt, GrantedBy: names[grant.GrantedBy],
			ChainID: grant.ChainID, DeviceInfo: labels[*grant.ChainID], EndUserID: endUserID, CredentialMode: view.Mode, CredentialName: view.Name,
		})
	}
	var logs []models.SeatLog
	if err := s.db.Where("organization_id = ? AND chain_id IN ?", orgID, chainIDs).Order("occurred_at").Find(&logs).Error; err != nil {
		return nil, err
	}
	for _, log := range logs {
		export.SeatLogs = append(export.SeatLogs, SeatLogView{
			SeatLogID: log.SeatLogID, Outcome: log.Outcome, Repeat: log.Repeat, OccurredAt: log.OccurredAt, LastAt: log.LastAt,
			ChainID: log.ChainID, DeviceInfo: labels[*log.ChainID], EndUserID: endUserID, CredentialMode: view.Mode, CredentialName: view.Name,
		})
	}
	return export, nil
}
