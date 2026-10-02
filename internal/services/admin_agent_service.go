/******************************************************************************
 *  File: internal/services/admin_agent_service.go
 *  Description: Business service for admin / agent / service, providing AdminAgentListParams and related types
 *
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-05-27
 *
 *  Dependencies: none
 *
 *  Notes:
 *    - (see code for details)
 *
 *  (c) 2026 Devin Bell. All rights reserved.
 ******************************************************************************/

package services

import (
	"context"

	"hexlm/database/core"
	"hexlm/database/models"

	"gorm.io/gorm"
)

const (
	adminAgentIDFilter         = "agent_id = ?"
	adminAgentUserFilter       = "user_id = ?"
	adminAgentUserStatusFilter = "user_id = ? AND status = ?"
)

// AdminAgentListParams 描述管理后台代理商列表查询条件。
type AdminAgentListParams struct {
	UserID   string
	Status   string
	Level    string
	Keyword  string
	Page     int
	PageSize int
}

// AdminAgentStats 描述代理商统计数据。
type AdminAgentStats struct {
	Total    int64
	Active   int64
	Inactive int64
	Pending  int64
}

// AdminAgentService 管理后台代理商 DB 访问。
type AdminAgentService struct {
	db *gorm.DB
}

type adminAgentCascadeDelete struct {
	condition string
	args      []interface{}
	model     interface{}
}

// NewAdminAgentService 创建管理后台代理商服务实例。允许注入 DB，便于测试；无参时使用默认 DB。
func NewAdminAgentService(db ...*gorm.DB) *AdminAgentService {
	selectedDB := selectServiceDB(db...)
	return &AdminAgentService{db: selectedDB}
}

// ListAgents 查询代理商列表和总数。
func (s *AdminAgentService) ListAgents(ctx context.Context, params AdminAgentListParams) ([]models.Agent, int64, error) {
	query := s.db.WithContext(ctx).Model(&models.Agent{}).Where(adminAgentUserFilter, params.UserID)
	if params.Status != "" && params.Status != "all" {
		query = query.Where("status = ?", params.Status)
	}
	if params.Level != "" && params.Level != "all" {
		query = query.Where("level = ?", params.Level)
	}
	if params.Keyword != "" {
		query = query.Where("name LIKE ? OR contact LIKE ? OR phone LIKE ?",
			"%"+params.Keyword+"%", "%"+params.Keyword+"%", "%"+params.Keyword+"%")
	}

	var total int64
	if err := query.Count(&total).Error; err != nil {
		return nil, 0, err
	}

	var agents []models.Agent
	if err := query.Order("created_at DESC").
		Offset((params.Page - 1) * params.PageSize).
		Limit(params.PageSize).
		Find(&agents).Error; err != nil {
		return nil, 0, err
	}

	return agents, total, nil
}

// GetStats 获取代理商统计。
func (s *AdminAgentService) GetStats(ctx context.Context, userID string) (AdminAgentStats, error) {
	var stats AdminAgentStats
	db := s.db.WithContext(ctx)
	if err := db.Model(&models.Agent{}).Where(adminAgentUserFilter, userID).Count(&stats.Total).Error; err != nil {
		return stats, err
	}
	if err := db.Model(&models.Agent{}).Where(adminAgentUserStatusFilter, userID, models.AgentStatusActive).Count(&stats.Active).Error; err != nil {
		return stats, err
	}
	if err := db.Model(&models.Agent{}).Where(adminAgentUserStatusFilter, userID, models.AgentStatusInactive).Count(&stats.Inactive).Error; err != nil {
		return stats, err
	}
	if err := db.Model(&models.Agent{}).Where(adminAgentUserStatusFilter, userID, models.AgentStatusPending).Count(&stats.Pending).Error; err != nil {
		return stats, err
	}
	return stats, nil
}

// GetAgentForUser 获取当前管理员名下的代理商。
func (s *AdminAgentService) GetAgentForUser(agentID, userID string) (*models.Agent, error) {
	var agent models.Agent
	if err := s.db.Where("agent_id = ? AND user_id = ?", agentID, userID).First(&agent).Error; err != nil {
		return nil, err
	}
	return &agent, nil
}

// HasConflictingLoginUsername 检查登录账号是否与管理员或其他代理商冲突。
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

// CreateAgent 创建代理商。
func (s *AdminAgentService) CreateAgent(agent *models.Agent) error {
	return s.db.Create(agent).Error
}

// UpdateAgent 更新代理商字段。An update that takes the agent out of the active state also takes
// back his store links, in the same transaction.
func (s *AdminAgentService) UpdateAgent(agent *models.Agent, updates map[string]interface{}) error {
	if err := s.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Model(agent).Updates(updates).Error; err != nil {
			return err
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

// DeleteAgentCascade deletes the agent and its operation logs. Purchases credited to the agent
// stay: their cards and the conversions they record outlive the account.
func (s *AdminAgentService) DeleteAgentCascade(agent *models.Agent) error {
	if err := s.db.Transaction(func(tx *gorm.DB) error {
		if err := deleteAdminAgentCascadeRecords(tx, agent.AgentID); err != nil {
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

func deleteAdminAgentCascadeRecords(tx *gorm.DB, agentID string) error {
	deletions := []adminAgentCascadeDelete{
		{condition: "module = ? AND target_id = ?", args: []interface{}{"agent", agentID}, model: &models.OperationLog{}},
	}
	for _, deletion := range deletions {
		if err := tx.Where(deletion.condition, deletion.args...).Delete(deletion.model).Error; err != nil {
			return err
		}
	}
	return nil
}

// UpdateAgentStatus 更新代理商状态。Any state but active takes back the agent's store links: a
// retired link moves to the owner's with a 301, and orders through it no longer count for him.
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

// CreateOperationLog 写入操作日志。
func (s *AdminAgentService) CreateOperationLog(log *models.OperationLog) error {
	return s.db.Create(log).Error
}
