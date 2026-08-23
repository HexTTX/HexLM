/******************************************************************************
 *  File: internal/services/agent_portal_audit_service.go
 *  Description: Business service for agent / audit / service, providing AgentPortalAuditFilters and related types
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
	"hexlm/database/models"
	"hexlm/internal/kit"

	"gorm.io/gorm"
)

// AgentPortalAuditFilters 是代理门户审计列表过滤条件。
type AgentPortalAuditFilters struct {
	Status  string
	Keyword string
}

// AgentPortalAuditListResult 是代理门户审计列表查询结果。
type AgentPortalAuditListResult struct {
	Total int64
	Items []models.AgentAuditRecord
}

// AgentPortalAuditStats 是代理门户审计统计结果。
type AgentPortalAuditStats struct {
	Total   int64
	Unused  int64
	Used    int64
	Expired int64
	UseRate float64
}

const (
	agentPortalAuditStatusFilter = "status = ?"
	maxAgentPortalAuditOffset    = 10_000
)

// AgentPortalAuditService 管理代理门户审计记录查询。
type AgentPortalAuditService struct {
	db *gorm.DB
}

// NewAgentPortalAuditService 创建代理门户审计服务实例。允许注入 DB，便于测试；无参时使用默认 DB。
func NewAgentPortalAuditService(db ...*gorm.DB) *AgentPortalAuditService {
	selectedDB := selectServiceDB(db...)
	return &AgentPortalAuditService{db: selectedDB}
}

// ListRecords 查询代理门户可见审计记录。
func (s *AgentPortalAuditService) ListRecords(userID, agentID string, appIDs []string, filters AgentPortalAuditFilters, page, pageSize int) (*AgentPortalAuditListResult, error) {
	if userID == "" || agentID == "" || len(appIDs) == 0 {
		return &AgentPortalAuditListResult{Items: []models.AgentAuditRecord{}}, nil
	}
	page, pageSize = normalizeAgentPortalAuditPage(page, pageSize)

	query := s.baseQuery(userID, agentID, appIDs)
	query = applyAgentPortalAuditFilters(query, filters)

	var total int64
	if err := query.Count(&total).Error; err != nil {
		return nil, err
	}

	var records []models.AgentAuditRecord
	if err := query.Order("fetch_time DESC").
		Offset((page - 1) * pageSize).
		Limit(pageSize).
		Find(&records).Error; err != nil {
		return nil, err
	}

	return &AgentPortalAuditListResult{Total: total, Items: records}, nil
}

// GetStats 统计代理门户可见审计记录。
func (s *AgentPortalAuditService) GetStats(userID, agentID string, appIDs []string) (AgentPortalAuditStats, error) {
	if userID == "" || agentID == "" || len(appIDs) == 0 {
		return AgentPortalAuditStats{}, nil
	}

	var aggregates struct {
		Total   int64 `gorm:"column:total"`
		Unused  int64 `gorm:"column:unused"`
		Used    int64 `gorm:"column:used"`
		Expired int64 `gorm:"column:expired"`
	}
	if err := s.baseQuery(userID, agentID, appIDs).
		Select(`COUNT(*) AS total,
			COALESCE(SUM(CASE WHEN status = ? THEN 1 ELSE 0 END), 0) AS unused,
			COALESCE(SUM(CASE WHEN status = ? THEN 1 ELSE 0 END), 0) AS used,
			COALESCE(SUM(CASE WHEN status = ? THEN 1 ELSE 0 END), 0) AS expired`,
			models.AuditRecordStatusUnused, models.AuditRecordStatusUsed, models.AuditRecordStatusExpired).
		Scan(&aggregates).Error; err != nil {
		return AgentPortalAuditStats{}, err
	}

	useRate := 0.0
	if aggregates.Total > 0 {
		useRate = float64(aggregates.Used) * 100 / float64(aggregates.Total)
	}

	return AgentPortalAuditStats{
		Total:   aggregates.Total,
		Unused:  aggregates.Unused,
		Used:    aggregates.Used,
		Expired: aggregates.Expired,
		UseRate: useRate,
	}, nil
}

func (s *AgentPortalAuditService) baseQuery(userID, agentID string, appIDs []string) *gorm.DB {
	return s.db.Model(&models.AgentAuditRecord{}).
		Where("user_id = ? AND agent_id = ? AND app_id IN ?", userID, agentID, appIDs)
}

func applyAgentPortalAuditFilters(query *gorm.DB, filters AgentPortalAuditFilters) *gorm.DB {
	if filters.Status != "" && filters.Status != "all" {
		query = query.Where(agentPortalAuditStatusFilter, filters.Status)
	}
	if keyword := kit.SanitizeSearchKeyword(filters.Keyword); keyword != "" {
		query = query.Where("card_code LIKE ? OR supply_order LIKE ? OR product_name LIKE ?",
			"%"+keyword+"%", "%"+keyword+"%", "%"+keyword+"%")
	}
	return query
}

func normalizeAgentPortalAuditPage(page, pageSize int) (int, int) {
	if page < 1 {
		page = 1
	}
	if pageSize < 1 || pageSize > maxServicePageSize {
		pageSize = defaultServicePageSize
	}
	maxPage := maxAgentPortalAuditOffset/pageSize + 1
	if page > maxPage {
		page = maxPage
	}
	return page, pageSize
}
