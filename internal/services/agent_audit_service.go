/******************************************************************************
 *  File: internal/services/agent_audit_service.go
 *  Description: Business service for agent / audit / service, providing AgentAuditFilters and related types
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
	"time"

	"hexlm/database/models"
	"hexlm/internal/kit"

	"gorm.io/gorm"
)

const agentAuditStatusFilter = "status = ?"

// AgentAuditFilters 是管理员代理审计列表过滤条件。
type AgentAuditFilters struct {
	AppID     string
	AgentID   string
	Status    string
	Keyword   string
	StartDate *time.Time
	EndDate   *time.Time
}

// AgentAuditListResult 是管理员代理审计列表结果。
type AgentAuditListResult struct {
	Total int64
	Items []models.AgentAuditRecord
}

// AgentAuditExportFilters 是管理员代理审计导出过滤条件。
type AgentAuditExportFilters struct {
	AppID   string
	AgentID string
	Status  string
}

// AgentAuditService 管理管理员侧代理审计 DB 访问。
type AgentAuditService struct {
	db *gorm.DB
}

// NewAgentAuditService 创建管理员代理审计服务实例。允许注入 DB，便于测试；无参时使用默认 DB。
func NewAgentAuditService(db ...*gorm.DB) *AgentAuditService {
	selectedDB := selectServiceDB(db...)
	return &AgentAuditService{db: selectedDB}
}

// ListRecords 获取审计记录列表。
func (s *AgentAuditService) ListRecords(userID string, filters AgentAuditFilters, page, pageSize int) (*AgentAuditListResult, error) {
	query := s.applyFilters(s.baseQuery(userID), filters)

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

	return &AgentAuditListResult{Total: total, Items: records}, nil
}

const agentAuditStatusSyncBatchSize = 500

func (s *AgentAuditService) baseQuery(userID string) *gorm.DB {
	return s.db.Model(&models.AgentAuditRecord{}).Where("user_id = ?", userID)
}

func (s *AgentAuditService) applyFilters(query *gorm.DB, filters AgentAuditFilters) *gorm.DB {
	query = applyAgentAuditScopeFilters(query, AgentAuditExportFilters{
		AppID:   filters.AppID,
		AgentID: filters.AgentID,
		Status:  filters.Status,
	})

	if filters.Keyword != "" {
		keyword := kit.SanitizeSearchKeyword(filters.Keyword)
		if keyword != "" {
			query = query.Where("card_code LIKE ? OR agent_name LIKE ? OR supply_order LIKE ?",
				"%"+keyword+"%", "%"+keyword+"%", "%"+keyword+"%")
		}
	}
	if filters.StartDate != nil {
		query = query.Where("fetch_time >= ?", *filters.StartDate)
	}
	if filters.EndDate != nil {
		query = query.Where("fetch_time < ?", *filters.EndDate)
	}
	return query
}

func applyAgentAuditScopeFilters(query *gorm.DB, filters AgentAuditExportFilters) *gorm.DB {
	if filters.AppID != "" {
		query = query.Where("app_id = ?", filters.AppID)
	}
	if filters.AgentID != "" {
		query = query.Where("agent_id = ?", filters.AgentID)
	}
	if filters.Status != "" && filters.Status != "all" {
		query = query.Where(agentAuditStatusFilter, filters.Status)
	}
	return query
}
