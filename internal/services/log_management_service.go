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
	"gorm.io/gorm/clause"
)

var (
	ErrLogManagementLicenseUserNotFound = errors.New("license user not found")
	ErrLogManagementUnbindStateConflict = errors.New("unbind log state conflict")
	ErrLogManagementCompensationInvalid = errors.New("invalid compensation type or value")
)

const logUserAppPredicate = "user_id = ? AND app_id = ?"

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

type ActivationLogFilters struct {
	AppID     string
	CardType  string
	Source    string
	Keyword   string
	StartDate string
	EndDate   string
}

type ActivationLogListResult struct {
	Total int64
	Items []ActivationLogDTO
}

type ActivationLogDTO struct {
	models.ActivationLog
	Location string `json:"location"`
	Carrier  string `json:"carrier"`
}

type ActivationLogStats struct {
	Total       int64
	TotalTime   int64
	TotalPoints int64
	TodayCount  int64
}

type BalanceLogFilters struct {
	AppID         string
	LicenseUserID string
	Type          string
	Keyword       string
	StartDate     string
	EndDate       string
}

type BalanceLogListResult struct {
	Total int64
	Items []models.BalanceLog
}

type AgentLedgerFilters struct {
	AppID     string
	AgentID   string
	Type      string
	Keyword   string
	StartDate string
	EndDate   string
}

type AgentLedgerListResult struct {
	Total int64
	Items []models.BalanceLog
}

type BalanceLogStats struct {
	Total          int64
	TotalTimeIn    int64
	TotalTimeOut   int64
	TotalPointsIn  int64
	TotalPointsOut int64
	TodayCount     int64
}

type UnbindLogFilters struct {
	AppID     string
	Keyword   string
	Method    string
	StartDate string
	EndDate   string
}

type UnbindLogListResult struct {
	Total int64
	Items []models.UnbindLog
}

type UnbindLogStats struct {
	Total       int64
	AdminCount  int64
	UserCount   int64
	SystemCount int64
	TodayCount  int64
}

type CompensationFilters struct {
	AppID     string
	Keyword   string
	Status    string
	StartDate string
	EndDate   string
}

type CompensationListResult struct {
	Total int64
	Items []models.CompensationRecord
}

type CompensationStats struct {
	Total       int64
	Pending     int64
	Approved    int64
	Rejected    int64
	TotalTime   int64
	TotalPoints int64
	TodayCount  int64
	UserCount   int64
}

type SalesRecordFilters struct {
	AppID         string
	OrderType     string
	PaymentMethod string
	Keyword       string
	StartDate     string
	EndDate       string
}

type SalesRecordListResult struct {
	Total int64
	Items []models.SalesRecord
}

type SalesStats struct {
	TotalCount      int64
	TotalAmount     float64
	TotalProfit     float64
	TotalCommission float64
	TodayCount      int64
	TodayAmount     float64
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
	query := s.db.Model(&models.OperationLog{}).Where(serviceUserIDScope, userID)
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

func (s *LogManagementService) ListActivationLogs(userID string, filters ActivationLogFilters, page, pageSize int) (*ActivationLogListResult, error) {
	page, pageSize = normalizeLogPage(page, pageSize)
	query := newUserScopedLogQuery(s.db, &models.ActivationLog{}, userID, filters.AppID)
	if filters.CardType != "" {
		query = query.Where("card_type = ?", filters.CardType)
	}
	if filters.Source != "" {
		query = query.Where("source = ?", filters.Source)
	}
	if filters.Keyword != "" {
		keyword := kit.SanitizeSearchKeyword(filters.Keyword)
		if keyword != "" {
			query = query.Where("card_code LIKE ? OR username LIKE ?", "%"+keyword+"%", "%"+keyword+"%")
		}
	}
	query = applyLogDateRange(query, filters.StartDate, filters.EndDate)

	var total int64
	if err := query.Count(&total).Error; err != nil {
		return nil, err
	}

	var items []models.ActivationLog
	if err := query.Order(serviceCreatedAtDescOrder).Offset((page - 1) * pageSize).Limit(pageSize).Find(&items).Error; err != nil {
		return nil, err
	}
	return &ActivationLogListResult{Total: total, Items: newActivationLogDTOs(items)}, nil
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
		}
		items = append(items, item)
	}
	return items, nil
}

func newActivationLogDTOs(logs []models.ActivationLog) []ActivationLogDTO {
	items := make([]ActivationLogDTO, 0, len(logs))
	for _, log := range logs {
		metadata := ResolveIPDisplayMetadata(log.IP)
		items = append(items, ActivationLogDTO{
			ActivationLog: log,
			Location:      metadata.Location,
			Carrier:       metadata.Carrier,
		})
	}
	return items
}

func (s *LogManagementService) GetActivationLogStats(userID, appID string, now time.Time) (*ActivationLogStats, error) {
	query := newUserScopedLogQuery(s.db, &models.ActivationLog{}, userID, appID)

	stats := &ActivationLogStats{}
	today := now.Truncate(24 * time.Hour)
	if err := query.Select(`
		COUNT(*) AS total,
		COALESCE(SUM(time_value), 0) AS total_time,
		COALESCE(SUM(points_value), 0) AS total_points,
		COALESCE(SUM(CASE WHEN created_at >= ? THEN 1 ELSE 0 END), 0) AS today_count`, today).Scan(stats).Error; err != nil {
		return nil, err
	}
	return stats, nil
}

func (s *LogManagementService) ListBalanceLogs(userID string, filters BalanceLogFilters, page, pageSize int) (*BalanceLogListResult, error) {
	page, pageSize = normalizeLogPage(page, pageSize)
	query := newUserScopedLogQuery(s.db, &models.BalanceLog{}, userID, filters.AppID)
	if filters.LicenseUserID != "" {
		query = query.Where("license_user_id = ?", filters.LicenseUserID)
	}
	if filters.Type != "" && filters.Type != "all" {
		query = query.Where("type = ?", filters.Type)
	}
	if filters.Keyword != "" {
		keyword := kit.SanitizeSearchKeyword(filters.Keyword)
		if keyword != "" {
			likeKeyword := "%" + keyword + "%"
			query = query.Where("username LIKE ? OR license_user_id LIKE ? OR related_id LIKE ? OR remark LIKE ?", likeKeyword, likeKeyword, likeKeyword, likeKeyword)
		}
	}
	query = applyLogDateRange(query, filters.StartDate, filters.EndDate)

	var total int64
	if err := query.Count(&total).Error; err != nil {
		return nil, err
	}

	var items []models.BalanceLog
	if err := query.Order(serviceCreatedAtDescOrder).Offset((page - 1) * pageSize).Limit(pageSize).Find(&items).Error; err != nil {
		return nil, err
	}
	return &BalanceLogListResult{Total: total, Items: items}, nil
}

func (s *LogManagementService) ListAgentLedger(userID string, filters AgentLedgerFilters, page, pageSize int) (*AgentLedgerListResult, error) {
	page, pageSize = normalizeLogPage(page, pageSize)
	query := s.db.Model(&models.BalanceLog{}).
		Joins("INNER JOIN agents ON agents.agent_id = balance_logs.license_user_id AND agents.user_id = balance_logs.user_id AND agents.deleted_at IS NULL").
		Where("balance_logs.user_id = ? AND balance_logs.money_change != 0", userID)
	if filters.AppID != "" {
		query = query.Where("balance_logs.app_id = ?", filters.AppID)
	}
	if filters.AgentID != "" {
		query = query.Where("balance_logs.license_user_id = ?", filters.AgentID)
	}
	if filters.Type != "" && filters.Type != "all" {
		query = query.Where("balance_logs.type = ?", filters.Type)
	}
	if filters.Keyword != "" {
		keyword := kit.SanitizeSearchKeyword(filters.Keyword)
		if keyword != "" {
			likeKeyword := "%" + keyword + "%"
			query = query.Where("balance_logs.username LIKE ? OR balance_logs.license_user_id LIKE ? OR balance_logs.related_id LIKE ? OR balance_logs.remark LIKE ? OR agents.username LIKE ? OR agents.name LIKE ?", likeKeyword, likeKeyword, likeKeyword, likeKeyword, likeKeyword, likeKeyword)
		}
	}
	query = applyLogDateRange(query, filters.StartDate, filters.EndDate)

	var total int64
	if err := query.Count(&total).Error; err != nil {
		return nil, err
	}

	var items []models.BalanceLog
	if err := query.Order("balance_logs.created_at DESC").Offset((page - 1) * pageSize).Limit(pageSize).Find(&items).Error; err != nil {
		return nil, err
	}
	return &AgentLedgerListResult{Total: total, Items: items}, nil
}

func (s *LogManagementService) GetBalanceLogStats(userID, appID string, now time.Time) (*BalanceLogStats, error) {
	query := newUserScopedLogQuery(s.db, &models.BalanceLog{}, userID, appID)

	stats := &BalanceLogStats{}
	today := now.Truncate(24 * time.Hour)
	if err := query.Select(`
		COUNT(*) AS total,
		COALESCE(SUM(CASE WHEN time_change > 0 THEN time_change ELSE 0 END), 0) AS total_time_in,
		COALESCE(SUM(CASE WHEN time_change < 0 THEN ABS(time_change) ELSE 0 END), 0) AS total_time_out,
		COALESCE(SUM(CASE WHEN points_change > 0 THEN points_change ELSE 0 END), 0) AS total_points_in,
		COALESCE(SUM(CASE WHEN points_change < 0 THEN ABS(points_change) ELSE 0 END), 0) AS total_points_out,
		COALESCE(SUM(CASE WHEN created_at >= ? THEN 1 ELSE 0 END), 0) AS today_count`, today).Scan(stats).Error; err != nil {
		return nil, err
	}
	return stats, nil
}

func (s *LogManagementService) ListUnbindLogs(userID string, filters UnbindLogFilters, page, pageSize int) (*UnbindLogListResult, error) {
	page, pageSize = normalizeLogPage(page, pageSize)
	query := newUserScopedLogQuery(s.db, &models.UnbindLog{}, userID, filters.AppID)
	if filters.Keyword != "" {
		keyword := kit.SanitizeSearchKeyword(filters.Keyword)
		if keyword != "" {
			query = query.Where("username LIKE ? OR old_device_id LIKE ?", "%"+keyword+"%", "%"+keyword+"%")
		}
	}
	if filters.Method != "" {
		query = query.Where("method = ?", filters.Method)
	}
	query = applyLogDateRange(query, filters.StartDate, filters.EndDate)

	var total int64
	if err := query.Count(&total).Error; err != nil {
		return nil, err
	}

	var items []models.UnbindLog
	if err := query.Order(serviceCreatedAtDescOrder).Offset((page - 1) * pageSize).Limit(pageSize).Find(&items).Error; err != nil {
		return nil, err
	}
	return &UnbindLogListResult{Total: total, Items: items}, nil
}

func (s *LogManagementService) GetUnbindLogStats(userID, appID string, now time.Time) (*UnbindLogStats, error) {
	query := newUserScopedLogQuery(s.db, &models.UnbindLog{}, userID, appID)

	stats := &UnbindLogStats{}
	today := now.Truncate(24 * time.Hour)
	if err := query.Select(`
		COUNT(*) AS total,
		COALESCE(SUM(CASE WHEN method = ? THEN 1 ELSE 0 END), 0) AS admin_count,
		COALESCE(SUM(CASE WHEN method = ? THEN 1 ELSE 0 END), 0) AS user_count,
		COALESCE(SUM(CASE WHEN method = ? THEN 1 ELSE 0 END), 0) AS system_count,
		COALESCE(SUM(CASE WHEN created_at >= ? THEN 1 ELSE 0 END), 0) AS today_count`,
		"admin", "user", "system", today).Scan(stats).Error; err != nil {
		return nil, err
	}
	return stats, nil
}

func (s *LogManagementService) GetUnbindLogForUser(id, userID string) (*models.UnbindLog, error) {
	var item models.UnbindLog
	if err := s.db.Where("unbind_log_id = ? AND user_id = ?", id, userID).First(&item).Error; err != nil {
		return nil, err
	}
	return &item, nil
}

func (s *LogManagementService) ApproveUnbindLog(item *models.UnbindLog, adminName string, now time.Time) error {
	return s.db.Transaction(func(tx *gorm.DB) error {
		result := tx.Model(&models.UnbindLog{}).
			Where("unbind_log_id = ? AND status = ?", item.UnbindLogID, models.UnbindLogStatusPending).
			Updates(map[string]interface{}{
				"status":       models.UnbindLogStatusApproved,
				"processed_at": now,
				"processed_by": adminName,
			})
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected != 1 {
			return ErrLogManagementUnbindStateConflict
		}
		licenseUpdate := tx.Model(&models.LicenseUser{}).
			Where(logUserAppPredicate, item.LicenseUserID, item.AppID).
			Update("device_id", "")
		if licenseUpdate.Error != nil {
			return licenseUpdate.Error
		}
		if licenseUpdate.RowsAffected != 1 {
			return ErrLogManagementLicenseUserNotFound
		}
		return nil
	})
}

func (s *LogManagementService) RejectUnbindLog(item *models.UnbindLog, adminName string, now time.Time) error {
	result := s.db.Model(&models.UnbindLog{}).
		Where("unbind_log_id = ? AND status = ?", item.UnbindLogID, models.UnbindLogStatusPending).
		Updates(map[string]interface{}{
			"status":       models.UnbindLogStatusRejected,
			"processed_at": now,
			"processed_by": adminName,
		})
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected != 1 {
		return ErrLogManagementUnbindStateConflict
	}
	return nil
}

func (s *LogManagementService) ListCompensationRecords(userID string, filters CompensationFilters, page, pageSize int) (*CompensationListResult, error) {
	page, pageSize = normalizeLogPage(page, pageSize)
	query := newUserScopedLogQuery(s.db, &models.CompensationRecord{}, userID, filters.AppID)
	switch filters.Status {
	case models.CompensationStatusPending, models.CompensationStatusApproved, models.CompensationStatusRejected:
		query = query.Where(serviceStatusScope, filters.Status)
	}
	if filters.Keyword != "" {
		keyword := kit.SanitizeSearchKeyword(filters.Keyword)
		if keyword != "" {
			query = query.Where("username LIKE ? OR reason LIKE ?", "%"+keyword+"%", "%"+keyword+"%")
		}
	}
	query = applyLogDateRange(query, filters.StartDate, filters.EndDate)

	var total int64
	if err := query.Count(&total).Error; err != nil {
		return nil, err
	}

	var items []models.CompensationRecord
	if err := query.Order(serviceCreatedAtDescOrder).Offset((page - 1) * pageSize).Limit(pageSize).Find(&items).Error; err != nil {
		return nil, err
	}
	return &CompensationListResult{Total: total, Items: items}, nil
}

func (s *LogManagementService) GetCompensationStats(userID, appID string, now time.Time) (*CompensationStats, error) {
	query := newUserScopedLogQuery(s.db, &models.CompensationRecord{}, userID, appID)

	stats := &CompensationStats{}
	today := now.Truncate(24 * time.Hour)
	if err := query.Select(`
		COUNT(*) AS total,
		COALESCE(SUM(CASE WHEN status = ? THEN 1 ELSE 0 END), 0) AS pending,
		COALESCE(SUM(CASE WHEN status = ? THEN 1 ELSE 0 END), 0) AS approved,
		COALESCE(SUM(CASE WHEN status = ? THEN 1 ELSE 0 END), 0) AS rejected,
		COALESCE(SUM(CASE WHEN status = ? THEN time_value ELSE 0 END), 0) AS total_time,
		COALESCE(SUM(CASE WHEN status = ? THEN points_value ELSE 0 END), 0) AS total_points,
		COALESCE(SUM(CASE WHEN created_at >= ? THEN 1 ELSE 0 END), 0) AS today_count,
		COUNT(DISTINCT CASE WHEN status = ? THEN license_user_id END) AS user_count`,
		models.CompensationStatusPending,
		models.CompensationStatusApproved,
		models.CompensationStatusRejected,
		models.CompensationStatusApproved,
		models.CompensationStatusApproved,
		today,
		models.CompensationStatusApproved,
	).Scan(stats).Error; err != nil {
		return nil, err
	}
	return stats, nil
}

func (s *LogManagementService) GetCompensationForUser(id, userID string) (*models.CompensationRecord, error) {
	var record models.CompensationRecord
	if err := s.db.Where("record_id = ? AND user_id = ?", id, userID).First(&record).Error; err != nil {
		return nil, err
	}
	return &record, nil
}

func (s *LogManagementService) FindAdminName(userID string) (string, error) {
	var admin models.User
	err := s.db.Select("user_id", "username").Where(serviceUserIDScope, userID).First(&admin).Error
	if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
		return "", err
	}
	return admin.Username, nil
}

func (s *LogManagementService) FindLicenseUserForApp(userID, appID string) (*models.LicenseUser, error) {
	var licenseUser models.LicenseUser
	if err := s.db.Where(logUserAppPredicate, userID, appID).First(&licenseUser).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrLogManagementLicenseUserNotFound
		}
		return nil, err
	}
	return &licenseUser, nil
}

func (s *LogManagementService) CreateCompensationRecord(record *models.CompensationRecord) error {
	if err := validateCompensationValues(record); err != nil {
		return err
	}
	return s.db.Create(record).Error
}

func (s *LogManagementService) ApproveCompensation(record *models.CompensationRecord, operatorID, operatorName string, now time.Time) error {
	if err := validateCompensationValues(record); err != nil {
		return err
	}

	return s.db.Transaction(func(tx *gorm.DB) error {
		var licenseUser models.LicenseUser
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
			Where(logUserAppPredicate, record.LicenseUserID, record.AppID).First(&licenseUser).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return ErrLogManagementLicenseUserNotFound
			}
			return err
		}

		beforeTime := licenseUser.BalanceTime
		beforePoints := licenseUser.BalancePoints
		if err := validateCompensationBalanceUpdate(beforeTime, beforePoints, record); err != nil {
			return err
		}
		afterTime := beforeTime + record.TimeValue
		afterPoints := beforePoints + record.PointsValue

		update := tx.Model(&models.CompensationRecord{}).
			Where("record_id = ? AND status = ?", record.RecordID, models.CompensationStatusPending).
			Updates(map[string]interface{}{
				"status":        models.CompensationStatusApproved,
				"processed_at":  now,
				"operator_id":   operatorID,
				"operator_name": operatorName,
			})
		if update.Error != nil {
			return update.Error
		}
		if update.RowsAffected != 1 {
			return fmt.Errorf("compensation record is no longer pending")
		}

		if err := tx.Model(&licenseUser).Updates(map[string]interface{}{
			"balance_time":   afterTime,
			"balance_points": afterPoints,
		}).Error; err != nil {
			return err
		}

		balanceLog := models.BalanceLog{
			UserID:        operatorID,
			AppID:         record.AppID,
			LicenseUserID: record.LicenseUserID,
			Username:      licenseUser.Username,
			Type:          models.BalanceLogTypeCompensate,
			TimeChange:    record.TimeValue,
			PointsChange:  record.PointsValue,
			BeforeTime:    beforeTime,
			BeforePoints:  beforePoints,
			AfterTime:     afterTime,
			AfterPoints:   afterPoints,
			RelatedType:   "compensation",
			RelatedID:     record.RecordID,
			Remark:        record.Reason,
		}

		return tx.Create(&balanceLog).Error
	})
}

func validateCompensationValues(record *models.CompensationRecord) error {
	if record == nil {
		return ErrLogManagementCompensationInvalid
	}

	switch record.Type {
	case "time":
		if record.TimeValue <= 0 || record.PointsValue != 0 {
			return ErrLogManagementCompensationInvalid
		}
	case "points":
		if record.PointsValue <= 0 || record.TimeValue != 0 {
			return ErrLogManagementCompensationInvalid
		}
	default:
		return ErrLogManagementCompensationInvalid
	}
	return nil
}

func validateCompensationBalanceUpdate(beforeTime, beforePoints int, record *models.CompensationRecord) error {
	maxInt := int(^uint(0) >> 1)
	if record.TimeValue > 0 && beforeTime > maxInt-record.TimeValue {
		return ErrLogManagementCompensationInvalid
	}
	if record.PointsValue > 0 && beforePoints > maxInt-record.PointsValue {
		return ErrLogManagementCompensationInvalid
	}
	return nil
}

func (s *LogManagementService) RejectCompensation(record *models.CompensationRecord, operatorID, operatorName string, now time.Time) error {
	if record == nil {
		return ErrLogManagementCompensationInvalid
	}
	result := s.db.Model(&models.CompensationRecord{}).
		Where("record_id = ? AND status = ?", record.RecordID, models.CompensationStatusPending).
		Updates(map[string]interface{}{
			"status":        models.CompensationStatusRejected,
			"processed_at":  now,
			"operator_id":   operatorID,
			"operator_name": operatorName,
		})
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected != 1 {
		return fmt.Errorf("compensation record is no longer pending")
	}
	return nil
}

func (s *LogManagementService) ListSalesRecords(userID string, filters SalesRecordFilters, page, pageSize int) (*SalesRecordListResult, error) {
	page, pageSize = normalizeLogPage(page, pageSize)
	query := newUserScopedLogQuery(s.db, &models.SalesRecord{}, userID, filters.AppID)
	if filters.OrderType != "" {
		query = query.Where("order_type = ?", filters.OrderType)
	}
	if filters.PaymentMethod != "" {
		query = query.Where("payment_method = ?", filters.PaymentMethod)
	}
	if filters.Keyword != "" {
		keyword := kit.SanitizeSearchKeyword(filters.Keyword)
		if keyword != "" {
			likeKeyword := "%" + keyword + "%"
			clauses := "order_no LIKE ? OR buyer_name LIKE ? OR buyer_id LIKE ?"
			args := []interface{}{likeKeyword, likeKeyword, likeKeyword}
			if s.db.Migrator().HasColumn(&models.SalesRecord{}, "product_name") {
				clauses += " OR product_name LIKE ?"
				args = append(args, likeKeyword)
			}
			query = query.Where(clauses, args...)
		}
	}
	query = applyLogDateRange(query, filters.StartDate, filters.EndDate)

	var total int64
	if err := query.Count(&total).Error; err != nil {
		return nil, err
	}

	var items []models.SalesRecord
	if err := query.Order(serviceCreatedAtDescOrder).Offset((page - 1) * pageSize).Limit(pageSize).Find(&items).Error; err != nil {
		return nil, err
	}
	return &SalesRecordListResult{Total: total, Items: items}, nil
}

func (s *LogManagementService) GetSalesStats(userID, appID string, now time.Time) (*SalesStats, error) {
	query := newUserScopedLogQuery(s.db, &models.SalesRecord{}, userID, appID)

	stats := &SalesStats{}
	today := now.Truncate(24 * time.Hour)
	if err := query.Select(`
		COUNT(*) AS total_count,
		COALESCE(SUM(amount), 0) AS total_amount,
		COALESCE(SUM(profit), 0) AS total_profit,
		COALESCE(SUM(commission), 0) AS total_commission,
		COALESCE(SUM(CASE WHEN created_at >= ? THEN 1 ELSE 0 END), 0) AS today_count,
		COALESCE(SUM(CASE WHEN created_at >= ? THEN amount ELSE 0 END), 0) AS today_amount`, today, today).Scan(stats).Error; err != nil {
		return nil, err
	}
	return stats, nil
}

const maxLogPaginationOffset = 10_000

func newUserScopedLogQuery(db *gorm.DB, model interface{}, userID, appID string) *gorm.DB {
	query := db.Model(model).Where(serviceUserIDScope, userID)
	if appID != "" {
		query = query.Where(serviceAppIDScope, appID)
	}
	return query
}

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
		return []string{"create", "update", "delete", "batch", "batch_update", "batch_delete", "generate", "status_change", "sort", "upload", "batch_ban", "batch_unban", "batch_set_expired", "batch_hide", "batch_unhide", "batch_add_time", "batch_add_points", "batch_deduct_time", "batch_deduct_points", "batch_freeze", "batch_unfreeze", "batch_disable", "batch_enable"}
	case "account_permission":
		return []string{"login", "logout", "reset_password", "force_password_change", "revoke_session", "revoke_sessions", "unlock", "freeze", "unfreeze", "unbind_device", "generate_reset_code", "add_unbind_quota", "kick", "kick_user", "approve", "reject"}
	case "secrets_tokens":
		return []string{"regenerate_secrets", "regenerate_shop_key", "get_secrets", "app_key_reencrypt", "reveal", "copy", "mcp_token_create", "mcp_token_reveal", "mcp_token_view", "mcp_token_revoke"}
	case "payment_fulfillment":
		return []string{"recharge", "deliver", "process", "cancel", "retry", "reconcile_receipt", "resend_notification"}
	case "system_config":
		return []string{"config", "export", "update_config", "test", "test_email", "test_sms", "update_shop_alias", "update_remark", "publish", "pause", "resume", "send", "clean", "run", "health_check", "health_check_all", "refresh_cert", "delete_deliveries", "replay_delivery", "reconcile_key"}
	default:
		return nil
	}
}
