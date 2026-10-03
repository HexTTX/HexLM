package services

import (
	"context"
	"errors"
	"time"

	"hexlm/database/core"
	"hexlm/database/models"

	"gorm.io/gorm"
)

// AdminAgentListParams filters an owner's agents.
type AdminAgentListParams struct {
	UserID  string
	Status  string
	Kind    string
	Keyword string
}

// AgentLinkLine is a line an agent has a current store link on.
type AgentLinkLine struct {
	AppID string `json:"app_id"`
	Name  string `json:"name"`
}

// AgentView is an agent as the console lists and edits him: his account, his place in the chain
// and his terms.
type AgentView struct {
	ID                   string                 `json:"id"`
	Name                 string                 `json:"name"`
	Contact              string                 `json:"contact"`
	Phone                string                 `json:"phone"`
	Email                string                 `json:"email"`
	Username             string                 `json:"username"`
	Status               string                 `json:"status"`
	Kind                 string                 `json:"kind"`
	ParentAgentID        *string                `json:"parent_agent_id"`
	ParentName           string                 `json:"parent_name"`
	ChildCount           int                    `json:"child_count"`
	RateLadder           models.AgentRateLadder `json:"rate_ladder"`
	WholesaleDiscountBps *int64                 `json:"wholesale_discount_bps"`
	WholesaleMinQty      *int64                 `json:"wholesale_min_qty"`
	LinkLines            []AgentLinkLine        `json:"link_lines"`
	AuthorizedApps       models.StringArray     `json:"authorized_apps"`
	GrantedCfg           models.StringArray     `json:"granted_cfg"`
	Remark               string                 `json:"remark"`
	LastActiveAt         *time.Time             `json:"last_active_at"`
	CreatedAt            time.Time              `json:"created_at"`
	UpdatedAt            time.Time              `json:"updated_at"`
}

// AgentChange is what an update moves besides the plain fields: the kind, the upline (empty to
// hang him directly under the owner) and the terms. A nil field stays as it is.
type AgentChange struct {
	Kind     *string
	ParentID *string
	Terms    *AgentTermsInput
}

// AdminAgentService keeps an owner's agents.
type AdminAgentService struct {
	db *gorm.DB
}

// NewAdminAgentService creates the service; tests pass their own database.
func NewAdminAgentService(db ...*gorm.DB) *AdminAgentService {
	return &AdminAgentService{db: selectServiceDB(db...)}
}

// ListAgents lists the owner's agents, newest first, all at once: an owner has tens of them.
func (s *AdminAgentService) ListAgents(ctx context.Context, params AdminAgentListParams) ([]AgentView, error) {
	db := s.db.WithContext(ctx)
	query := db.Where("user_id = ?", params.UserID)
	if params.Status != "" && params.Status != "all" {
		query = query.Where("status = ?", params.Status)
	}
	if params.Kind != "" && params.Kind != "all" {
		query = query.Where("kind = ?", params.Kind)
	}
	if params.Keyword != "" {
		like := "%" + params.Keyword + "%"
		query = query.Where("name LIKE ? OR contact LIKE ? OR username LIKE ?", like, like, like)
	}
	var agents []models.Agent
	if err := query.Order("created_at DESC").Order("agent_id").Find(&agents).Error; err != nil {
		return nil, err
	}
	return s.agentViews(db, params.UserID, agents)
}

// AgentView reads one of the owner's agents.
func (s *AdminAgentService) AgentView(ownerID, agentID string) (*AgentView, error) {
	agent, err := s.GetAgentForUser(agentID, ownerID)
	if err != nil {
		return nil, err
	}
	views, err := s.agentViews(s.db, ownerID, []models.Agent{*agent})
	if err != nil {
		return nil, err
	}
	return &views[0], nil
}

// agentViews adds to each agent his upline's name, how many agents hang under him, his terms and
// the lines he has a current link on.
func (s *AdminAgentService) agentViews(db *gorm.DB, ownerID string, agents []models.Agent) ([]AgentView, error) {
	views := make([]AgentView, 0, len(agents))
	if len(agents) == 0 {
		return views, nil
	}
	ids := make([]string, len(agents))
	for i, agent := range agents {
		ids[i] = agent.AgentID
	}

	// Uplines and downlines are among the owner's agents, whatever the filter left out.
	var family []models.Agent
	if err := db.Select("agent_id", "name", "parent_agent_id").Where("user_id = ?", ownerID).Find(&family).Error; err != nil {
		return nil, err
	}
	names := make(map[string]string, len(family))
	children := make(map[string]int, len(family))
	for _, member := range family {
		names[member.AgentID] = member.Name
		if member.ParentAgentID != nil {
			children[*member.ParentAgentID]++
		}
	}

	var terms []models.AgentTerms
	if err := db.Where("agent_id IN ?", ids).Find(&terms).Error; err != nil {
		return nil, err
	}
	termsByAgent := make(map[string]models.AgentTerms, len(terms))
	for _, row := range terms {
		termsByAgent[row.AgentID] = row
	}

	var links []struct {
		AgentID string
		AppID   string
		Name    string
	}
	if err := db.Table("store_links").Select("store_links.agent_id, store_links.app_id, apps.name").
		Joins("JOIN apps ON apps.app_id = store_links.app_id").
		Where("store_links.agent_id IN ? AND store_links.status = ?", ids, models.StoreLinkActive).
		Order("apps.name").Scan(&links).Error; err != nil {
		return nil, err
	}
	linesByAgent := make(map[string][]AgentLinkLine, len(agents))
	for _, link := range links {
		linesByAgent[link.AgentID] = append(linesByAgent[link.AgentID], AgentLinkLine{AppID: link.AppID, Name: link.Name})
	}

	for _, agent := range agents {
		view := AgentView{
			ID: agent.AgentID, Name: agent.Name, Contact: agent.Contact, Phone: agent.Phone, Email: agent.Email,
			Username: agent.Username, Status: agent.Status, Kind: agent.Kind, ParentAgentID: agent.ParentAgentID,
			ChildCount: children[agent.AgentID], RateLadder: models.AgentRateLadder{}, LinkLines: linesByAgent[agent.AgentID],
			AuthorizedApps: agent.AuthorizedApps, GrantedCfg: agent.GrantedCfg, Remark: agent.Remark,
			LastActiveAt: agent.LastActive, CreatedAt: agent.CreatedAt, UpdatedAt: agent.UpdatedAt,
		}
		if agent.ParentAgentID != nil {
			view.ParentName = names[*agent.ParentAgentID]
		}
		if row, ok := termsByAgent[agent.AgentID]; ok {
			if row.RateLadder != nil {
				view.RateLadder = row.RateLadder
			}
			view.WholesaleDiscountBps = row.WholesaleDiscountBps
			view.WholesaleMinQty = row.WholesaleMinQty
		}
		if view.LinkLines == nil {
			view.LinkLines = []AgentLinkLine{}
		}
		if view.AuthorizedApps == nil {
			view.AuthorizedApps = models.StringArray{}
		}
		if view.GrantedCfg == nil {
			view.GrantedCfg = models.StringArray{}
		}
		views = append(views, view)
	}
	return views, nil
}

// GetAgentForUser reads one of the owner's agents.
func (s *AdminAgentService) GetAgentForUser(agentID, userID string) (*models.Agent, error) {
	var agent models.Agent
	if err := s.db.Where("agent_id = ? AND user_id = ?", agentID, userID).First(&agent).Error; err != nil {
		return nil, err
	}
	return &agent, nil
}

// HasConflictingLoginUsername reports whether a login name is taken by an admin or another agent.
func (s *AdminAgentService) HasConflictingLoginUsername(username string, excludeAgentID string) (bool, error) {
	var userCount int64
	if err := s.db.Model(&models.User{}).Where("username = ?", username).Count(&userCount).Error; err != nil {
		return false, err
	}
	if userCount > 0 {
		return true, nil
	}

	query := s.db.Model(&models.Agent{}).Where("username = ?", username)
	if excludeAgentID != "" {
		query = query.Where("agent_id <> ?", excludeAgentID)
	}
	var agentCount int64
	if err := query.Count(&agentCount).Error; err != nil {
		return false, err
	}
	return agentCount > 0, nil
}

// CreateAgent adds an agent with his kind, upline and terms.
func (s *AdminAgentService) CreateAgent(agent *models.Agent, terms AgentTermsInput, now time.Time) error {
	kind, err := NormalizeAgentKind(agent.Kind)
	if err != nil {
		return err
	}
	agent.Kind = kind
	normalized, err := normalizeAgentTerms(kind, terms)
	if err != nil {
		return err
	}
	if agent.ParentAgentID != nil && *agent.ParentAgentID == "" {
		agent.ParentAgentID = nil
	}
	return s.db.Transaction(func(tx *gorm.DB) error {
		if agent.ParentAgentID != nil {
			if err := checkAgentPlacement(tx, agent.UserID, "", *agent.ParentAgentID); err != nil {
				return err
			}
		}
		if err := tx.Create(agent).Error; err != nil {
			return err
		}
		return saveAgentTermsInTx(tx, agent.AgentID, normalized, agent.UserID, now)
	})
}

// UpdateAgent writes the plain fields and the change. An agent turned promoter loses his
// wholesale terms, and one taken out of the active state loses his store links, all in one
// transaction.
func (s *AdminAgentService) UpdateAgent(agent *models.Agent, updates map[string]any, change AgentChange, now time.Time) error {
	kind := agent.Kind
	if change.Kind != nil {
		normalized, err := NormalizeAgentKind(*change.Kind)
		if err != nil {
			return err
		}
		kind = normalized
		updates["kind"] = kind
	}
	if err := s.db.Transaction(func(tx *gorm.DB) error {
		if change.ParentID != nil {
			if *change.ParentID == "" {
				updates["parent_agent_id"] = nil
			} else {
				if err := checkAgentPlacement(tx, agent.UserID, agent.AgentID, *change.ParentID); err != nil {
					return err
				}
				updates["parent_agent_id"] = *change.ParentID
			}
		}
		if err := s.updateTermsInTx(tx, agent, kind, change.Terms, now); err != nil {
			return err
		}
		if len(updates) > 0 {
			if err := tx.Model(agent).Updates(updates).Error; err != nil {
				return err
			}
		}
		if status, ok := updates["status"].(string); ok && status != models.AgentStatusActive {
			return retireAgentStoreLinks(tx, agent.AgentID)
		}
		return nil
	}); err != nil {
		return err
	}
	core.RefreshAgentCache(agent.AgentID)
	return nil
}

// updateTermsInTx saves new terms, or keeps the old ones checked against the agent's kind so a
// promoter keeps no wholesale terms.
func (s *AdminAgentService) updateTermsInTx(tx *gorm.DB, agent *models.Agent, kind string, terms *AgentTermsInput, now time.Time) error {
	if terms == nil {
		if kind == models.AgentKindWholesaler {
			return nil
		}
		var current models.AgentTerms
		err := tx.Where("agent_id = ?", agent.AgentID).Take(&current).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil
		}
		if err != nil {
			return err
		}
		if current.WholesaleDiscountBps == nil && current.WholesaleMinQty == nil {
			return nil
		}
		terms = &AgentTermsInput{Ladder: current.RateLadder}
	}
	normalized, err := normalizeAgentTerms(kind, *terms)
	if err != nil {
		return err
	}
	return saveAgentTermsInTx(tx, agent.AgentID, normalized, agent.UserID, now)
}

// DeleteAgentCascade deletes the agent, his terms and his operation logs. Purchases credited to
// him stay: their cards and the customers they brought outlive the account. An agent with agents
// under him cannot go until they hang elsewhere.
func (s *AdminAgentService) DeleteAgentCascade(agent *models.Agent) error {
	if err := s.db.Transaction(func(tx *gorm.DB) error {
		var downline int64
		if err := tx.Model(&models.Agent{}).Where("parent_agent_id = ?", agent.AgentID).Count(&downline).Error; err != nil {
			return err
		}
		if downline > 0 {
			return ErrAgentHasDownline
		}
		if err := tx.Where("module = ? AND target_id = ?", "agent", agent.AgentID).Delete(&models.OperationLog{}).Error; err != nil {
			return err
		}
		if err := tx.Where("agent_id = ?", agent.AgentID).Delete(&models.AgentTerms{}).Error; err != nil {
			return err
		}
		if err := retireAgentStoreLinks(tx, agent.AgentID); err != nil {
			return err
		}
		return tx.Delete(agent).Error
	}); err != nil {
		return err
	}
	core.RefreshAgentCache(agent.AgentID)
	return nil
}

// UpdateAgentStatus sets the agent's state. Any state but active takes back his store links: a
// retired link moves to the owner's with a 301, and orders through it no longer count for him.
// His downline keeps selling.
func (s *AdminAgentService) UpdateAgentStatus(agent *models.Agent, status string) error {
	if err := s.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Model(agent).Update("status", status).Error; err != nil {
			return err
		}
		if status != models.AgentStatusActive {
			return retireAgentStoreLinks(tx, agent.AgentID)
		}
		return nil
	}); err != nil {
		return err
	}
	core.RefreshAgentCache(agent.AgentID)
	return nil
}

// CreateOperationLog writes an operation log.
func (s *AdminAgentService) CreateOperationLog(log *models.OperationLog) error {
	return s.db.Create(log).Error
}
