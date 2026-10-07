package services

import (
	"errors"
	"strings"
	"time"

	"hexlm/database/models"

	"gorm.io/gorm"
)

// AppealListFilter selects a page of appeals across the given lines; with AgentID set, only the
// appeals of that agent's customers.
type AppealListFilter struct {
	AppIDs   []string
	AgentID  string
	Stage    string
	Keyword  string
	Page     int
	PageSize int
	Now      time.Time
}

// AppealView is one row of the console's appeal list (FD 11.10).
type AppealView struct {
	Code        string           `json:"code"`
	AppID       string           `json:"app_id"`
	User        *EndUserListItem `json:"user"`
	Action      string           `json:"action"`
	RecordAt    *time.Time       `json:"record_at"`
	Reason      string           `json:"reason"`
	SubmittedAt time.Time        `json:"submitted_at"`
	Stage       string           `json:"stage"`
	Verdict     string           `json:"verdict"`
}

// AppealDetail is the appeal dialog: the row with what the enforcement was judged on and who took
// each step when.
type AppealDetail struct {
	AppealView
	ScoreThen  int            `json:"score_then"`
	Signals    []AppealSignal `json:"signals"`
	AcceptedAt *time.Time     `json:"accepted_at"`
	AcceptedBy string         `json:"accepted_by"`
	ResolvedAt *time.Time     `json:"resolved_at"`
	ResolvedBy string         `json:"resolved_by"`
	RepliedAt  *time.Time     `json:"replied_at"`
	RepliedBy  string         `json:"replied_by"`
}

// ErrAppealFilterInvalid is an unknown stage.
var ErrAppealFilterInvalid = errors.New("invalid appeal filter")

func (s *AppealService) scope(appIDs []string, agentID string) *gorm.DB {
	query := s.db.Model(&models.Appeal{}).Where("appeals.app_id IN ?", appIDs)
	if agentID != "" {
		query = query.Where("appeals.end_user_id IN (?)", agentCustomersQuery(s.db, appIDs, agentID).Select("redeemed_by_end_user_id"))
	}
	return query
}

// List reads a page of appeals, newest first.
func (s *AppealService) List(filter AppealListFilter) ([]AppealView, int64, error) {
	views := []AppealView{}
	if len(filter.AppIDs) == 0 {
		return views, 0, nil
	}
	query := s.scope(filter.AppIDs, filter.AgentID)
	switch filter.Stage {
	case "", "all":
	case AppealStageAccept:
		query = query.Where("appeals.accepted_at IS NULL")
	case AppealStageResolve:
		query = query.Where("appeals.accepted_at IS NOT NULL AND appeals.resolved_at IS NULL")
	case AppealStageReply:
		query = query.Where("appeals.resolved_at IS NOT NULL AND appeals.replied_at IS NULL")
	case AppealStageDone:
		query = query.Where("appeals.replied_at IS NOT NULL")
	default:
		return nil, 0, ErrAppealFilterInvalid
	}
	if keyword := strings.TrimSpace(filter.Keyword); keyword != "" {
		query = query.Where("appeals.display_code = ? OR appeals.end_user_id IN (?)", keyword,
			s.db.Model(&models.Credential{}).Select("end_user_id").Where("user_name LIKE ?", "%"+keyword+"%"))
	}
	var total int64
	if err := query.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	page, size := max(filter.Page, 1), min(max(filter.PageSize, 1), 100)
	var appeals []models.Appeal
	if err := query.Order("appeals.submitted_at DESC, appeals.appeal_id").Offset((page - 1) * size).Limit(size).Find(&appeals).Error; err != nil {
		return nil, 0, err
	}
	views, err := s.views(appeals, filter.Now)
	return views, total, err
}

func (s *AppealService) views(appeals []models.Appeal, now time.Time) ([]AppealView, error) {
	views := make([]AppealView, 0, len(appeals))
	if len(appeals) == 0 {
		return views, nil
	}
	recordIDs := make([]string, 0, len(appeals))
	users := map[string][]string{}
	for _, appeal := range appeals {
		recordIDs = append(recordIDs, appeal.RecordID)
		if appeal.EndUserID != nil {
			users[appeal.AppID] = append(users[appeal.AppID], *appeal.EndUserID)
		}
	}
	var records []models.EnforcementRecord
	if err := s.db.Select("record_id", "action", "occurred_at").Where("record_id IN ?", recordIDs).Find(&records).Error; err != nil {
		return nil, err
	}
	byRecord := map[string]models.EnforcementRecord{}
	for _, record := range records {
		byRecord[record.RecordID] = record
	}
	items := map[string]EndUserListItem{}
	for appID, ids := range users {
		found, err := NewEndUserAdminService(s.db).ItemsByIDs(appID, ids, now)
		if err != nil {
			return nil, err
		}
		for id, item := range found {
			items[id] = item
		}
	}
	for _, appeal := range appeals {
		view := AppealView{
			Code: appeal.DisplayCode, AppID: appeal.AppID, Reason: appeal.Reason, SubmittedAt: appeal.SubmittedAt,
			Stage: AppealStage(&appeal), Verdict: appeal.Verdict,
		}
		if record, ok := byRecord[appeal.RecordID]; ok {
			occurred := record.OccurredAt
			view.Action, view.RecordAt = record.Action, &occurred
		}
		if appeal.EndUserID != nil {
			if item, ok := items[*appeal.EndUserID]; ok {
				view.User = &item
			}
		}
		views = append(views, view)
	}
	return views, nil
}

// Find looks an appeal up by its display code on the given lines; with agentID set, only among
// that agent's customers. Codes may collide across lines, so the newest wins.
func (s *AppealService) Find(appIDs []string, agentID, code string) (*models.Appeal, error) {
	if len(appIDs) == 0 || strings.TrimSpace(code) == "" {
		return nil, ErrAppealNotFound
	}
	var appeal models.Appeal
	err := s.scope(appIDs, agentID).Where("appeals.display_code = ?", strings.TrimSpace(code)).Order("appeals.submitted_at DESC").Take(&appeal).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrAppealNotFound
	}
	return &appeal, err
}

// Detail reads the appeal dialog.
func (s *AppealService) Detail(appeal *models.Appeal, now time.Time) (*AppealDetail, error) {
	views, err := s.views([]models.Appeal{*appeal}, now)
	if err != nil {
		return nil, err
	}
	signals, err := s.AppealSignals(appeal)
	if err != nil {
		return nil, err
	}
	names, err := s.accountNames(appeal.AcceptedBy, appeal.ResolvedBy, appeal.RepliedBy)
	if err != nil {
		return nil, err
	}
	return &AppealDetail{
		AppealView: views[0], ScoreThen: appeal.ScoreThen, Signals: signals,
		AcceptedAt: appeal.AcceptedAt, AcceptedBy: names[appeal.AcceptedBy],
		ResolvedAt: appeal.ResolvedAt, ResolvedBy: names[appeal.ResolvedBy],
		RepliedAt: appeal.RepliedAt, RepliedBy: names[appeal.RepliedBy],
	}, nil
}

// accountNames names the console accounts that took steps: owners by their display name or user
// name, agents by their name.
func (s *AppealService) accountNames(ids ...string) (map[string]string, error) {
	names := map[string]string{}
	wanted := []string{}
	for _, id := range ids {
		if id != "" {
			wanted = append(wanted, id)
		}
	}
	if len(wanted) == 0 {
		return names, nil
	}
	var users []models.User
	if err := s.db.Unscoped().Select("user_id", "username", "display_name").Where("user_id IN ?", wanted).Find(&users).Error; err != nil {
		return nil, err
	}
	for _, user := range users {
		names[user.UserID] = user.Username
		if user.DisplayName != "" {
			names[user.UserID] = user.DisplayName
		}
	}
	var agents []models.Agent
	if err := s.db.Select("agent_id", "name").Where("agent_id IN ?", wanted).Find(&agents).Error; err != nil {
		return nil, err
	}
	for _, agent := range agents {
		names[agent.AgentID] = agent.Name
	}
	return names, nil
}
