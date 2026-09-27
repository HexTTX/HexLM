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
	"errors"
	"time"

	"hexlm/database/models"
	"hexlm/internal/kit"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

var ErrAgentAuditRecordNotFound = errors.New("agent audit record not found")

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

// AgentAuditStats 是管理员代理审计统计。
type AgentAuditStats struct {
	Total   int64
	Unused  int64
	Used    int64
	Expired int64
}

// AgentAuditExportFilters 是管理员代理审计导出过滤条件。
type AgentAuditExportFilters struct {
	AppID   string
	AgentID string
	Status  string
}

const AgentAuditExportLimit = 10000

// AgentAuditExportResult 是受上限约束的审计导出结果。
type AgentAuditExportResult struct {
	Records   []models.AgentAuditRecord
	Truncated bool
}

// AgentAuditExportLogInput 是管理员代理审计导出日志参数。
type AgentAuditExportLogInput struct {
	AppID     string
	UserID    string
	Detail    string
	IP        string
	UserAgent string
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

// GetStats 获取审计记录统计。
func (s *AgentAuditService) GetStats(userID string, filters AgentAuditExportFilters) (AgentAuditStats, error) {
	var stats AgentAuditStats
	if err := s.auditScopeQuery(userID, filters).Count(&stats.Total).Error; err != nil {
		return stats, err
	}
	if err := s.auditScopeQuery(userID, filters).Where(agentAuditStatusFilter, models.AuditRecordStatusUnused).Count(&stats.Unused).Error; err != nil {
		return stats, err
	}
	if err := s.auditScopeQuery(userID, filters).Where(agentAuditStatusFilter, models.AuditRecordStatusUsed).Count(&stats.Used).Error; err != nil {
		return stats, err
	}
	if err := s.auditScopeQuery(userID, filters).Where(agentAuditStatusFilter, models.AuditRecordStatusExpired).Count(&stats.Expired).Error; err != nil {
		return stats, err
	}
	return stats, nil
}

// GetRecord 获取单条审计记录。
func (s *AgentAuditService) GetRecord(userID, recordID string) (*models.AgentAuditRecord, error) {
	var record models.AgentAuditRecord
	if err := s.db.Where("record_id = ? AND user_id = ?", recordID, userID).First(&record).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrAgentAuditRecordNotFound
		}
		return nil, err
	}
	return &record, nil
}

// SyncStatuses 从卡密状态同步审计记录状态。
func (s *AgentAuditService) SyncStatuses(userID string, now time.Time) (int, error) {
	if now.IsZero() {
		now = time.Now()
	}

	updatedTotal := 0
	for {
		records, err := s.loadAgentAuditStatusSyncRecords(userID, now)
		if err != nil {
			return updatedTotal, err
		}
		if len(records) == 0 {
			return updatedTotal, nil
		}

		cardsByID, usernamesByID, err := s.loadAgentAuditStatusSyncLookups(records)
		if err != nil {
			return updatedTotal, err
		}
		updated, err := s.applyAgentAuditStatusUpdates(records, cardsByID, usernamesByID, now)
		updatedTotal += updated
		if err != nil {
			return updatedTotal, err
		}
		// A concurrent deletion or status change can leave an eligible record
		// without an applicable update. Stop when the batch made no progress.
		if updated == 0 {
			return updatedTotal, nil
		}
	}
}

func (s *AgentAuditService) loadAgentAuditStatusSyncRecords(userID string, now time.Time) ([]models.AgentAuditRecord, error) {
	var records []models.AgentAuditRecord
	if err := s.db.Model(&models.AgentAuditRecord{}).
		Joins("JOIN redeem_codes ON redeem_codes.redeem_code_id = agent_audit_records.card_id").
		Where("agent_audit_records.user_id = ? AND agent_audit_records.status = ?", userID, models.AuditRecordStatusUnused).
		Where("redeem_codes.redeemed_at IS NOT NULL OR redeem_codes.expires_at <= ?", now).
		Order("agent_audit_records.record_id ASC").
		Limit(agentAuditStatusSyncBatchSize).
		Find(&records).Error; err != nil {
		return nil, err
	}
	return records, nil
}

// loadAgentAuditStatusSyncLookups loads the cards behind the records and a display name for each
// identity that redeemed one: the account's user name, or the identity ID when it has none.
func (s *AgentAuditService) loadAgentAuditStatusSyncLookups(records []models.AgentAuditRecord) (map[string]models.RedeemCode, map[string]string, error) {
	cardIDs := make([]string, 0, len(records))
	for _, record := range records {
		cardIDs = append(cardIDs, record.CardID)
	}
	var cards []models.RedeemCode
	if err := s.db.Where("redeem_code_id IN ?", cardIDs).Find(&cards).Error; err != nil {
		return nil, nil, err
	}
	cardsByID := make(map[string]models.RedeemCode, len(cards))
	redeemerIDs := make([]string, 0, len(cards))
	for _, card := range cards {
		cardsByID[card.RedeemCodeID] = card
		if card.RedeemedByEndUserID != nil {
			redeemerIDs = append(redeemerIDs, *card.RedeemedByEndUserID)
		}
	}
	namesByID := make(map[string]string, len(redeemerIDs))
	if len(redeemerIDs) > 0 {
		var credentials []models.Credential
		if err := s.db.Select("end_user_id", "user_name").Where("end_user_id IN ?", redeemerIDs).Find(&credentials).Error; err != nil {
			return nil, nil, err
		}
		for _, credential := range credentials {
			if credential.UserName != nil {
				namesByID[credential.EndUserID] = *credential.UserName
			}
		}
		for _, id := range redeemerIDs {
			if _, ok := namesByID[id]; !ok {
				namesByID[id] = id
			}
		}
	}
	return cardsByID, namesByID, nil
}

func (s *AgentAuditService) applyAgentAuditStatusUpdates(records []models.AgentAuditRecord, cardsByID map[string]models.RedeemCode, namesByID map[string]string, now time.Time) (int, error) {
	updatedCount := 0
	for _, record := range records {
		card, found := cardsByID[record.CardID]
		if !found {
			continue
		}
		updates, ok := agentAuditStatusUpdates(card, namesByID, now)
		if !ok {
			continue
		}
		if err := s.db.Model(&record).Updates(updates).Error; err != nil {
			return updatedCount, err
		}
		updatedCount++
	}
	return updatedCount, nil
}

const agentAuditStatusSyncBatchSize = 500

// ExportRecords 获取导出审计记录。
func (s *AgentAuditService) ExportRecords(userID string, filters AgentAuditExportFilters) (*AgentAuditExportResult, error) {
	var records []models.AgentAuditRecord
	if err := s.auditScopeQuery(userID, filters).
		Order("fetch_time DESC").
		Limit(AgentAuditExportLimit + 1).
		Find(&records).Error; err != nil {
		return nil, err
	}

	truncated := len(records) > AgentAuditExportLimit
	if truncated {
		records = records[:AgentAuditExportLimit]
	}

	return &AgentAuditExportResult{
		Records:   records,
		Truncated: truncated,
	}, nil
}

// CreateExportLog 写入导出操作日志。
func (s *AgentAuditService) CreateExportLog(input AgentAuditExportLogInput) error {
	return s.db.Create(&models.OperationLog{
		LogID:     uuid.New().String(),
		AppID:     input.AppID,
		UserID:    input.UserID,
		Module:    "agent_audit",
		Action:    "export",
		Detail:    input.Detail,
		IP:        input.IP,
		UserAgent: input.UserAgent,
		Success:   true,
	}).Error
}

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

func (s *AgentAuditService) auditScopeQuery(userID string, filters AgentAuditExportFilters) *gorm.DB {
	return applyAgentAuditScopeFilters(s.baseQuery(userID), filters)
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

// agentAuditStatusUpdates maps a card onto its audit record: redeemed means used, by whom and
// when; past its deadline unredeemed means expired.
func agentAuditStatusUpdates(card models.RedeemCode, namesByID map[string]string, now time.Time) (map[string]interface{}, bool) {
	if card.RedeemedAt != nil {
		updates := map[string]interface{}{"status": models.AuditRecordStatusUsed, "use_time": card.RedeemedAt}
		if card.RedeemedByEndUserID != nil {
			updates["use_user"] = namesByID[*card.RedeemedByEndUserID]
		}
		return updates, true
	}
	if !card.ExpiresAt.After(now) {
		return map[string]interface{}{"status": models.AuditRecordStatusExpired}, true
	}
	return nil, false
}
