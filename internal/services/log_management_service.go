/******************************************************************************
 *  File: internal/services/log_management_service.go
 *  Description: Business service for logging / service, providing LogDateFilters and related types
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
	"errors"
	"fmt"
	"time"

	"hexlm/database/models"
	"hexlm/internal/biztime"
	"hexlm/internal/kit"

	"gorm.io/gorm"
)

var (
	ErrLogManagementLicenseUserNotFound = errors.New("license user not found")
	ErrLogManagementUnbindStateConflict = errors.New("unbind log state conflict")
)

type LogDateFilters struct {
	StartDate string
	EndDate   string
}

type OperationLogFilters struct {
	AppID       string
	Scope       string
	Module      string
	Action      string
	ActionGroup string
	Level       string
	Keyword     string
	StartDate   string
	EndDate     string
	// OrganizationID narrows the list to what was done to one organization.
	OrganizationID string
}

type OperationLogListResult struct {
	Total int64
	Items []OperationLogDTO
}

type OperationLogDTO struct {
	models.OperationLog
	OperatorUsername    string `json:"operator_username"`
	OperatorDisplayName string `json:"operator_display_name"`
	OperatorRole        string `json:"operator_role"`
	Location            string `json:"location"`
	Carrier             string `json:"carrier"`
}

type LogManagementService struct {
	db *gorm.DB
}

func NewLogManagementService(db ...*gorm.DB) *LogManagementService {
	selectedDB := selectServiceDB(db...)
	return &LogManagementService{db: selectedDB}
}

// WithContext returns an immutable request-scoped service instance.
func (s *LogManagementService) WithContext(ctx context.Context) *LogManagementService {
	if ctx == nil {
		return s
	}
	scoped := *s
	scoped.db = s.db.WithContext(ctx)
	return &scoped
}

func (s *LogManagementService) CreateOperationLog(log *models.OperationLog) error {
	if log.CreatedAt.IsZero() {
		log.CreatedAt = time.Now()
	}
	return s.db.Model(&models.OperationLog{}).Create(map[string]interface{}{
		"log_id":     log.LogID,
		"created_at": log.CreatedAt,
		"app_id":     log.AppID,
		"user_id":    log.UserID,
		"module":     log.Module,
		"action":     log.Action,
		"target_id":  log.TargetID,
		"detail":     log.Detail,
		"ip":         log.IP,
		"user_agent": log.UserAgent,
		"success":    log.Success,
		"error":      log.Error,
	}).Error
}

func (s *LogManagementService) ListOperationLogs(userID string, filters OperationLogFilters, page, pageSize int) (*OperationLogListResult, error) {
	page, pageSize = normalizeLogPage(page, pageSize)
	// An owner also sees what his agents did (agent portal writes and MCP calls, whose operator
	// is the agent), deleted agents included; other owners' agents never match.
	ownAgents := s.db.Unscoped().Model(&models.Agent{}).Select("agent_id").Where(serviceUserIDScope, userID)
	// Enterprise admins act only on organizations of the lines they belong to, so the line of the
	// entry ties it to its owner, even after the organization or the account is gone.
	orgAdmins := s.db.Unscoped().Model(&models.User{}).Select("user_id").Where("role = ?", models.UserRoleOrgAdmin)
	ownLines := s.db.Model(&models.App{}).Select("app_id").Where(serviceUserIDScope, userID)
	query := s.db.Model(&models.OperationLog{}).Where("user_id = ? OR user_id IN (?) OR (user_id IN (?) AND app_id IN (?))", userID, ownAgents, orgAdmins, ownLines)
	query = applyOperationLogFilters(query, filters)
	query = applyLogDateRange(query, filters.StartDate, filters.EndDate)

	var total int64
	if err := query.Count(&total).Error; err != nil {
		return nil, err
	}

	var items []models.OperationLog
	if err := query.Order(serviceCreatedAtDescOrder).Offset((page - 1) * pageSize).Limit(pageSize).Find(&items).Error; err != nil {
		return nil, err
	}
	dtos, err := newOperationLogDTOs(s.db, items)
	if err != nil {
		return nil, fmt.Errorf("load operation log operators: %w", err)
	}
	return &OperationLogListResult{Total: total, Items: dtos}, nil
}

func applyOperationLogFilters(query *gorm.DB, filters OperationLogFilters) *gorm.DB {
	query = applyOperationLogScope(query, filters)
	if filters.Module != "" {
		query = query.Where("module = ?", filters.Module)
	}
	if filters.Action != "" {
		query = query.Where("action = ?", filters.Action)
	}
	if filters.OrganizationID != "" {
		query = query.Where("module = ? AND target_id = ?", EnterpriseAuditModule, filters.OrganizationID)
	}
	if actions := operationActionGroupActions(filters.ActionGroup); len(actions) > 0 {
		query = query.Where("action IN ?", actions)
	}
	query = applyOperationLogLevel(query, filters.Level)
	return applyOperationLogKeyword(query, filters.Keyword)
}

func applyOperationLogScope(query *gorm.DB, filters OperationLogFilters) *gorm.DB {
	switch filters.Scope {
	case "global":
		query = query.Where(serviceAppIDScope, "")
	case "app":
		if filters.AppID != "" {
			query = query.Where(serviceAppIDScope, filters.AppID)
		} else {
			query = query.Where("app_id <> ?", "")
		}
	case "all":
		// Explicit all-scope keeps only the owner constraint above.
	default:
		if filters.AppID != "" {
			query = query.Where(serviceAppIDScope, filters.AppID)
		}
	}
	return query
}

func applyOperationLogLevel(query *gorm.DB, level string) *gorm.DB {
	switch level {
	case "error":
		query = query.Where("success = ?", false)
	case "warning":
		query = query.Where("action IN ?", []string{"delete", "config"})
	case "info":
		query = query.Where("success = ? AND action NOT IN ?", true, []string{"delete", "config"})
	}
	return query
}

func applyOperationLogKeyword(query *gorm.DB, keyword string) *gorm.DB {
	if keyword != "" {
		keyword = kit.SanitizeSearchKeyword(keyword)
		if keyword != "" {
			likeKeyword := "%" + keyword + "%"
			query = query.Where(
				"detail LIKE ? OR target_id LIKE ? OR ip LIKE ? OR module LIKE ? OR action LIKE ?",
				likeKeyword, likeKeyword, likeKeyword, likeKeyword, likeKeyword,
			)
		}
	}
	return query
}

func newOperationLogDTOs(db *gorm.DB, logs []models.OperationLog) ([]OperationLogDTO, error) {
	items := make([]OperationLogDTO, 0, len(logs))
	operatorIDs := make([]string, 0, len(logs))
	seenOperatorIDs := make(map[string]struct{}, len(logs))
	for _, log := range logs {
		if log.UserID != "" {
			if _, ok := seenOperatorIDs[log.UserID]; !ok {
				seenOperatorIDs[log.UserID] = struct{}{}
				operatorIDs = append(operatorIDs, log.UserID)
			}
		}
	}

	operatorByID := make(map[string]models.User, len(operatorIDs))
	if len(operatorIDs) > 0 {
		var operators []models.User
		if err := db.Unscoped().Where(serviceUserIDsScope, operatorIDs).Find(&operators).Error; err != nil {
			return nil, err
		}
		for _, operator := range operators {
			operatorByID[operator.UserID] = operator
		}
	}

	// An operator missing from the console accounts is an agent: show the agent's name as agent.
	agentByID := make(map[string]models.Agent)
	if missing := missingOperatorIDs(operatorIDs, operatorByID); len(missing) > 0 {
		var agents []models.Agent
		if err := db.Unscoped().Select("agent_id", "name", "username").Where("agent_id IN ?", missing).Find(&agents).Error; err != nil {
			return nil, err
		}
		for _, agent := range agents {
			agentByID[agent.AgentID] = agent
		}
	}

	for _, log := range logs {
		metadata := ResolveIPDisplayMetadata(log.IP)
		item := OperationLogDTO{
			OperationLog: log,
			Location:     metadata.Location,
			Carrier:      metadata.Carrier,
		}
		if operator, ok := operatorByID[log.UserID]; ok {
			item.OperatorUsername = operator.Username
			item.OperatorDisplayName = operator.DisplayName
			item.OperatorRole = operator.Role
		} else if agent, ok := agentByID[log.UserID]; ok {
			item.OperatorUsername = agent.Username
			item.OperatorDisplayName = agent.Name
			item.OperatorRole = models.UserRoleAgent
		}
		items = append(items, item)
	}
	return items, nil
}

func missingOperatorIDs(operatorIDs []string, found map[string]models.User) []string {
	missing := make([]string, 0, len(operatorIDs))
	for _, id := range operatorIDs {
		if _, ok := found[id]; !ok {
			missing = append(missing, id)
		}
	}
	return missing
}

const maxLogPaginationOffset = 10_000

func normalizeLogPage(page, pageSize int) (int, int) {
	if page < 1 {
		page = 1
	}
	if pageSize < 1 || pageSize > 100 {
		pageSize = 20
	}
	maxPage := maxLogPaginationOffset/pageSize + 1
	if page > maxPage {
		page = maxPage
	}
	return page, pageSize
}

func applyLogDateRange(query *gorm.DB, startDate, endDate string) *gorm.DB {
	useSQLiteDateFunctions := query.Name() == "sqlite"
	if startDate != "" {
		if t, err := time.ParseInLocation("2006-01-02", startDate, biztime.GetBizLocation()); err == nil {
			if useSQLiteDateFunctions {
				query = query.Where("julianday(created_at) >= julianday(?)", t.UTC().Format(time.RFC3339Nano))
			} else {
				query = query.Where("created_at >= ?", t.UTC())
			}
		}
	}
	if endDate != "" {
		if t, err := time.ParseInLocation("2006-01-02", endDate, biztime.GetBizLocation()); err == nil {
			exclusive := t.AddDate(0, 0, 1).UTC()
			if useSQLiteDateFunctions {
				query = query.Where("julianday(created_at) < julianday(?)", exclusive.Format(time.RFC3339Nano))
			} else {
				query = query.Where("created_at < ?", exclusive)
			}
		}
	}
	return query
}

func operationActionGroupActions(group string) []string {
	switch group {
	case "data_change":
		return []string{"create", "update", "delete", "batch", "batch_update", "batch_delete", "generate", "status_change", "sort", "upload", "batch_ban", "batch_unban", "batch_set_expired", "batch_hide", "batch_unhide", "batch_add_time", "batch_add_points", "batch_deduct_time", "batch_deduct_points", "batch_freeze", "batch_unfreeze", "batch_disable", "batch_enable", "disable", "enable", "create_account", "create_card", "enroll_dog", "erase_credential", "grant", "ungrant", "drop_device", "open_link", "rotate_link", "retire_link"}
	case "account_permission":
		return []string{"login", "logout", "reset_password", "force_password_change", "revoke_session", "revoke_sessions", "unlock", "freeze", "unfreeze", "unbind_device", "generate_reset_code", "add_unbind_quota", "kick", "kick_user", "approve", "reject", "create_admin", "reset_admin_password", "disable_admin", "enable_admin", "delete_admin"}
	case "secrets_tokens":
		return []string{"regenerate_secrets", "get_secrets", "app_key_reencrypt", "reveal", "copy", "mcp_token_create", "mcp_token_reveal", "mcp_token_view", "mcp_token_revoke", "code_sign_key"}
	case "payment_fulfillment":
		return []string{"recharge", "deliver", "process", "cancel", "retry", "reconcile_receipt", "resend_notification", "mark_paid", "void", "start", "record", "mark_refunded", "decline"}
	case "system_config":
		return []string{"config", "export", "data_export", "update_config", "test", "test_email", "test_sms", "update_remark", "publish", "manifest", "pause", "resume", "send", "clean", "run", "health_check", "health_check_all", "refresh_cert", "delete_deliveries", "replay_delivery", "reconcile_key"}
	default:
		return nil
	}
}
