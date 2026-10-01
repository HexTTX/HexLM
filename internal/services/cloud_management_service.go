/******************************************************************************
 *  File: internal/services/cloud_management_service.go
 *  Description: Business service for cloud / service, providing CloudFunctionFilters and related types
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
	"strings"
	"time"

	"hexlm/database/models"
	"hexlm/internal/kit"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// CloudStatusStats active / inactive 状态统计。
type CloudStatusStats struct {
	Total    int64
	Active   int64
	Inactive int64
}

// CloudFunctionFilters 云函数筛选条件。
type CloudFunctionFilters struct {
	AppID  string
	Status string
}

// CloudFunctionListResult 云函数列表结果。
type CloudFunctionListResult struct {
	Total int64
	Items []models.CloudFunction
}

// CloudStorageFilters 云存储筛选条件。
type CloudStorageFilters struct {
	AppID    string
	Category string
	Keyword  string
}

// CloudStorageListResult 云存储列表结果。
type CloudStorageListResult struct {
	Total int64
	Items []models.CloudStorage
}

// CloudStorageStats 云存储统计。
type CloudStorageStats struct {
	TotalCount int64
	TotalSize  int64
}

// CloudManagementService 云管理 DB 访问。
type CloudManagementService struct {
	db *gorm.DB
}

// cloudItemOwnershipPredicate 是云配置项归属校验的公共 SQL 谓词。
const cloudItemOwnershipPredicate = "id = ? AND app_id = ? AND user_id = ?"
const cloudIDPredicate = "id = ?"
const cloudAppIDPredicate = serviceAppIDScope
const cloudIDSortOrder = "id ASC"

var (
	ErrCloudFunctionTriggerUnsupported = errors.New("cloud function trigger unsupported")
	ErrCloudFunctionStatusUnsupported  = errors.New("cloud function status unsupported")
)

func validateCloudFunctionTrigger(triggerType, triggerConfig string) error {
	if triggerType != models.CloudFunctionTriggerManual || strings.TrimSpace(triggerConfig) != "" {
		return ErrCloudFunctionTriggerUnsupported
	}
	return nil
}

// NewCloudManagementService 创建云管理服务实例。允许注入 DB，便于测试；无参时使用默认 DB。
func NewCloudManagementService(db ...*gorm.DB) *CloudManagementService {
	selectedDB := selectServiceDB(db...)
	return &CloudManagementService{db: selectedDB}
}

// WithContext returns a service whose database work honors the supplied request context.
func (s *CloudManagementService) WithContext(ctx context.Context) *CloudManagementService {
	if ctx == nil {
		return s
	}
	return &CloudManagementService{db: s.db.WithContext(ctx)}
}

// ListCloudFunctions 查询云函数列表。
func (s *CloudManagementService) ListCloudFunctions(userID string, filters CloudFunctionFilters, page, pageSize int) (*CloudFunctionListResult, error) {
	page, pageSize = normalizeCloudPage(page, pageSize)
	query := s.applyCloudFunctionFilters(newCloudUserQuery(s.db, &models.CloudFunction{}, userID), filters)
	total, items, err := listCloudRecords[models.CloudFunction](query, page, pageSize, "name ASC")
	if err != nil {
		return nil, err
	}
	return &CloudFunctionListResult{Total: total, Items: items}, nil
}

// ListCloudFunctionTriggerReconciliationCases returns pending legacy trigger snapshots for an owned app.
func (s *CloudManagementService) ListCloudFunctionTriggerReconciliationCases(userID, appID string) ([]models.CloudFunctionTriggerReconciliationCase, error) {
	if !s.db.Migrator().HasTable(&models.CloudFunctionTriggerReconciliationCase{}) {
		return []models.CloudFunctionTriggerReconciliationCase{}, nil
	}

	query := s.db.Where("user_id = ? AND status = ?", userID, models.CloudFunctionTriggerReconciliationStatusPending)
	if appID != "" {
		query = query.Where(cloudAppIDPredicate, appID)
	}

	var cases []models.CloudFunctionTriggerReconciliationCase
	if err := query.Order("created_at ASC, cloud_function_id ASC").Find(&cases).Error; err != nil {
		return nil, err
	}
	return cases, nil
}

// GetCloudFunctionStats 获取云函数统计。
func (s *CloudManagementService) GetCloudFunctionStats(userID, appID string) (*CloudStatusStats, error) {
	return s.countCloudStatusStats(s.db.Model(&models.CloudFunction{}), userID, appID)
}

// GetCloudFunctionForUser 读取管理员名下云函数。
func (s *CloudManagementService) GetCloudFunctionForUser(id, userID string) (*models.CloudFunction, error) {
	var item models.CloudFunction
	if err := s.db.Where(serviceIDUserScope, id, userID).First(&item).Error; err != nil {
		return nil, err
	}
	return &item, nil
}

// CreateCloudFunction 创建云函数。
func (s *CloudManagementService) CreateCloudFunction(item *models.CloudFunction) error {
	if item.TriggerType == "" {
		item.TriggerType = models.CloudFunctionTriggerManual
	}
	if err := validateCloudFunctionTrigger(item.TriggerType, item.TriggerConfig); err != nil {
		return err
	}
	return s.db.Create(item).Error
}

// UpdateCloudFunction 更新云函数并重新读取。
func (s *CloudManagementService) UpdateCloudFunction(item *models.CloudFunction, updates map[string]interface{}) (*models.CloudFunction, error) {
	updates, err := allowUpdateFields(updates, "name", "description", "code", "runtime", "timeout", "trigger_type", "trigger_config", "status")
	if err != nil {
		return nil, err
	}
	triggerType, triggerConfig := item.TriggerType, item.TriggerConfig
	triggerChanged, configChanged := false, false
	if value, ok := updates["trigger_type"]; ok {
		var isString bool
		triggerType, isString = value.(string)
		if !isString {
			return nil, ErrCloudFunctionTriggerUnsupported
		}
		triggerChanged = true
	}
	if value, ok := updates["trigger_config"]; ok {
		var isString bool
		triggerConfig, isString = value.(string)
		if !isString {
			return nil, ErrCloudFunctionTriggerUnsupported
		}
		configChanged = true
	}
	if triggerChanged || configChanged {
		if err := validateCloudFunctionTrigger(triggerType, triggerConfig); err != nil {
			return nil, err
		}
	}
	result := s.db.Model(&models.CloudFunction{}).
		Where(cloudItemOwnershipPredicate, item.ID, item.AppID, item.UserID).
		Updates(updates)
	if result.Error != nil {
		return nil, result.Error
	}
	if result.RowsAffected != 1 {
		return nil, gorm.ErrRecordNotFound
	}
	if err := s.db.First(item, cloudItemOwnershipPredicate, item.ID, item.AppID, item.UserID).Error; err != nil {
		return nil, err
	}
	return item, nil
}

// DeleteCloudFunction 删除云函数。
func (s *CloudManagementService) DeleteCloudFunction(item *models.CloudFunction) error {
	result := s.db.Where(cloudItemOwnershipPredicate, item.ID, item.AppID, item.UserID).Delete(&models.CloudFunction{})
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected != 1 {
		return gorm.ErrRecordNotFound
	}
	return nil
}

// RecordCloudFunctionRun 更新云函数运行统计。
func (s *CloudManagementService) RecordCloudFunctionRun(item *models.CloudFunction, durationMs float64, now time.Time) error {
	result := s.db.Model(&models.CloudFunction{}).Where(cloudIDPredicate, item.ID).Updates(map[string]interface{}{
		"invoke_count": gorm.Expr("invoke_count + ?", 1),
		"avg_duration": gorm.Expr("(avg_duration * invoke_count + ?) / (invoke_count + 1)", durationMs),
		"last_invoked_at": gorm.Expr(
			"CASE WHEN last_invoked_at IS NULL OR last_invoked_at < ? THEN ? ELSE last_invoked_at END",
			now,
			now,
		),
	})
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected != 1 {
		return gorm.ErrRecordNotFound
	}
	return nil
}

// UpdateCloudFunctionStatus 更新云函数状态。
func (s *CloudManagementService) UpdateCloudFunctionStatus(item *models.CloudFunction, status string) error {
	if status != models.CloudFunctionStatusActive && status != models.CloudFunctionStatusInactive {
		return fmt.Errorf("%w: %s", ErrCloudFunctionStatusUnsupported, status)
	}
	if status == models.CloudFunctionStatusActive {
		if err := validateCloudFunctionTrigger(item.TriggerType, item.TriggerConfig); err != nil {
			return err
		}
	}
	return s.db.Transaction(func(tx *gorm.DB) error {
		result := tx.Model(&models.CloudFunction{}).
			Where(cloudItemOwnershipPredicate, item.ID, item.AppID, item.UserID).
			Update("status", status)
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected != 1 {
			return gorm.ErrRecordNotFound
		}
		if status != models.CloudFunctionStatusActive || !tx.Migrator().HasTable(&models.CloudFunctionTriggerReconciliationCase{}) {
			return nil
		}
		return tx.Model(&models.CloudFunctionTriggerReconciliationCase{}).
			Where("cloud_function_id = ? AND app_id = ? AND user_id = ? AND status = ?", item.ID, item.AppID, item.UserID, models.CloudFunctionTriggerReconciliationStatusPending).
			Update("status", models.CloudFunctionTriggerReconciliationStatusResolved).Error
	})
}

// ListCloudStorageFiles 查询云存储文件列表。
func (s *CloudManagementService) ListCloudStorageFiles(userID string, filters CloudStorageFilters, page, pageSize int) (*CloudStorageListResult, error) {
	page, pageSize = normalizeCloudPage(page, pageSize)
	query := s.applyCloudStorageFilters(newCloudUserQuery(s.db, &models.CloudStorage{}, userID), filters)
	total, items, err := listCloudRecords[models.CloudStorage](query, page, pageSize, serviceCreatedAtDescOrder)
	if err != nil {
		return nil, err
	}
	return &CloudStorageListResult{Total: total, Items: items}, nil
}

// GetCloudStorageStats 获取云存储统计。
func (s *CloudManagementService) GetCloudStorageStats(userID, appID string) (*CloudStorageStats, error) {
	query := newCloudUserQuery(s.db, &models.CloudStorage{}, userID)
	if appID != "" {
		query = query.Where(cloudAppIDPredicate, appID)
	}

	stats := &CloudStorageStats{}
	if err := query.Select(`COUNT(*) AS total_count, COALESCE(SUM(size), 0) AS total_size`).Scan(stats).Error; err != nil {
		return nil, err
	}
	return stats, nil
}

// GetCloudStorageFileForUser 读取管理员名下云存储文件。
func (s *CloudManagementService) GetCloudStorageFileForUser(id, userID string) (*models.CloudStorage, error) {
	var item models.CloudStorage
	if err := s.db.Where(serviceIDUserScope, id, userID).First(&item).Error; err != nil {
		return nil, err
	}
	return &item, nil
}

// DeleteCloudStorageFile 删除云存储文件记录。
func (s *CloudManagementService) DeleteCloudStorageFile(item *models.CloudStorage) error {
	result := s.db.Where(cloudItemOwnershipPredicate, item.ID, item.AppID, item.UserID).Delete(&models.CloudStorage{})
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected != 1 {
		return gorm.ErrRecordNotFound
	}
	return nil
}

// DeleteCloudStorageFileAndQueueCleanup persists the tombstone and physical
// cleanup intent together. A failed transaction leaves the file and index
// untouched, while the durable task can be retried after a worker restart.
func (s *CloudManagementService) DeleteCloudStorageFileAndQueueCleanup(item *models.CloudStorage) (*models.AppFileCleanupTask, error) {
	if item == nil {
		return nil, gorm.ErrRecordNotFound
	}
	var task *models.AppFileCleanupTask
	err := s.db.Transaction(func(tx *gorm.DB) error {
		result := tx.Model(&models.CloudStorage{}).
			Where(cloudItemOwnershipPredicate+" AND delete_pending = ?", item.ID, item.AppID, item.UserID, false).
			UpdateColumn("delete_pending", true)
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected != 1 {
			return gorm.ErrRecordNotFound
		}
		result = tx.Where(cloudItemOwnershipPredicate, item.ID, item.AppID, item.UserID).Delete(&models.CloudStorage{})
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected != 1 {
			return gorm.ErrRecordNotFound
		}
		created, err := NewAppFileCleanupService(tx).CreateCloudStorageFileTask(tx, item)
		if err != nil {
			return err
		}
		task = created
		return nil
	})
	return task, err
}

// GetCloudStorageFileForUserIncludingDeleted reads an index retained for a
// pending or failed physical cleanup retry.
func (s *CloudManagementService) GetCloudStorageFileForUserIncludingDeleted(id, userID string) (*models.CloudStorage, error) {
	var item models.CloudStorage
	if err := s.db.Unscoped().Where(serviceIDUserScope, id, userID).First(&item).Error; err != nil {
		return nil, err
	}
	return &item, nil
}

// UpdateCloudStorageFile 更新云存储文件并重新读取。
func (s *CloudManagementService) UpdateCloudStorageFile(item *models.CloudStorage, updates map[string]interface{}) (*models.CloudStorage, error) {
	if len(updates) > 0 {
		result := s.db.Model(&models.CloudStorage{}).
			Where(cloudItemOwnershipPredicate, item.ID, item.AppID, item.UserID).
			Updates(updates)
		if result.Error != nil {
			return nil, result.Error
		}
		if result.RowsAffected != 1 {
			return nil, gorm.ErrRecordNotFound
		}
	}
	if err := s.db.First(item, cloudItemOwnershipPredicate, item.ID, item.AppID, item.UserID).Error; err != nil {
		return nil, err
	}
	return item, nil
}

// GetCloudStorageByPath 按所有者、应用和路径读取云存储文件。
func (s *CloudManagementService) GetCloudStorageByPath(userID, appID, path string) (*models.CloudStorage, error) {
	var item models.CloudStorage
	if err := s.db.Where("user_id = ? AND app_id = ? AND path = ?", userID, appID, path).First(&item).Error; err != nil {
		return nil, err
	}
	return &item, nil
}

// CreateCloudStorageFile 创建云存储文件记录。
func (s *CloudManagementService) CreateCloudStorageFile(item *models.CloudStorage) error {
	return s.db.Create(item).Error
}

// EnsureCloudStorageFile creates a file index once or restores its soft-deleted record.
func (s *CloudManagementService) EnsureCloudStorageFile(item *models.CloudStorage) (bool, error) {
	result := s.db.Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "user_id"}, {Name: "app_id"}, {Name: "path"}},
		DoNothing: true,
	}).Create(item)
	if result.Error != nil {
		return false, result.Error
	}
	if result.RowsAffected == 1 {
		return true, nil
	}

	updates := map[string]interface{}{
		"name":       item.Name,
		"type":       item.Type,
		"size":       item.Size,
		"hash":       item.Hash,
		"category":   item.Category,
		"deleted_at": nil,
		"updated_at": time.Now(),
	}
	result = s.db.Unscoped().Model(&models.CloudStorage{}).
		Where("user_id = ? AND app_id = ? AND path = ? AND deleted_at IS NOT NULL AND delete_pending = ?", item.UserID, item.AppID, item.Path, false).
		Updates(updates)
	if result.Error != nil {
		return false, result.Error
	}
	if result.RowsAffected == 1 {
		return true, nil
	}

	result = s.db.Model(&models.CloudStorage{}).
		Where("user_id = ? AND app_id = ? AND path = ?", item.UserID, item.AppID, item.Path).
		UpdateColumn("updated_at", time.Now())
	if result.Error != nil {
		return false, result.Error
	}
	if result.RowsAffected == 1 {
		return false, nil
	}

	// A reconciliation may soft-delete the index between the two conditional updates.
	result = s.db.Unscoped().Model(&models.CloudStorage{}).
		Where("user_id = ? AND app_id = ? AND path = ? AND deleted_at IS NOT NULL AND delete_pending = ?", item.UserID, item.AppID, item.Path, false).
		Updates(updates)
	if result.Error != nil {
		return false, result.Error
	}
	if result.RowsAffected == 1 {
		return true, nil
	}

	return false, fmt.Errorf("cloud storage index became unavailable during synchronization")
}

// ListCloudStorageByApp 查询指定所有者和应用的云存储记录，用于本地文件同步。
func (s *CloudManagementService) ListCloudStorageByApp(userID, appID string) ([]models.CloudStorage, error) {
	var items []models.CloudStorage
	if err := s.db.Where("user_id = ? AND app_id = ?", userID, appID).Order(cloudIDSortOrder).Find(&items).Error; err != nil {
		return nil, err
	}
	return items, nil
}

const cloudStorageReconciliationBatchSize = 1000

// ReconcileMissingCloudStorageFiles removes indexes absent from a completed storage scan.
// Indexes confirmed after the scan began are preserved for concurrent synchronizations.
func (s *CloudManagementService) ReconcileMissingCloudStorageFiles(userID, appID string, foundPaths map[string]struct{}, scanStartedAt time.Time) (int64, error) {
	var removed int64
	cursor := ""

	for {
		items, err := s.loadCloudStorageReconciliationBatch(userID, appID, scanStartedAt, cursor)
		if err != nil {
			return removed, err
		}
		if len(items) == 0 {
			return removed, nil
		}

		missingIDs := collectMissingCloudStorageIDs(items, foundPaths)
		deleted, err := s.deleteMissingCloudStorageFiles(userID, appID, scanStartedAt, missingIDs)
		if err != nil {
			return removed, err
		}
		removed += deleted

		cursor = items[len(items)-1].ID
		if len(items) < cloudStorageReconciliationBatchSize {
			return removed, nil
		}
	}
}

func (s *CloudManagementService) loadCloudStorageReconciliationBatch(userID, appID string, scanStartedAt time.Time, cursor string) ([]models.CloudStorage, error) {
	query := s.db.
		Where("user_id = ? AND app_id = ? AND updated_at <= ?", userID, appID, scanStartedAt).
		Order(cloudIDSortOrder).
		Limit(cloudStorageReconciliationBatchSize)
	if cursor != "" {
		query = query.Where("id > ?", cursor)
	}

	var items []models.CloudStorage
	if err := query.Find(&items).Error; err != nil {
		return nil, err
	}
	return items, nil
}

func collectMissingCloudStorageIDs(items []models.CloudStorage, foundPaths map[string]struct{}) []string {
	missingIDs := make([]string, 0, len(items))
	for _, item := range items {
		if _, found := foundPaths[item.Path]; !found {
			missingIDs = append(missingIDs, item.ID)
		}
	}
	return missingIDs
}

func (s *CloudManagementService) deleteMissingCloudStorageFiles(userID, appID string, scanStartedAt time.Time, missingIDs []string) (int64, error) {
	if len(missingIDs) == 0 {
		return 0, nil
	}

	result := s.db.
		Where("user_id = ? AND app_id = ? AND updated_at <= ? AND id IN ?", userID, appID, scanStartedAt, missingIDs).
		Delete(&models.CloudStorage{})
	if result.Error != nil {
		return 0, result.Error
	}
	return result.RowsAffected, nil
}

func normalizeCloudPage(page, pageSize int) (int, int) {
	if page < 1 {
		page = 1
	}
	if pageSize < 1 || pageSize > 100 {
		pageSize = 20
	}
	return page, pageSize
}

func newCloudUserQuery(db *gorm.DB, model interface{}, userID string) *gorm.DB {
	return db.Model(model).Where(serviceUserIDScope, userID)
}

func listCloudRecords[T any](query *gorm.DB, page, pageSize int, order string) (int64, []T, error) {
	var total int64
	if err := query.Count(&total).Error; err != nil {
		return 0, nil, err
	}
	var items []T
	if err := query.Order(order).
		Offset((page - 1) * pageSize).
		Limit(pageSize).
		Find(&items).Error; err != nil {
		return 0, nil, err
	}
	return total, items, nil
}

func (s *CloudManagementService) countCloudStatusStats(query *gorm.DB, userID, appID string) (*CloudStatusStats, error) {
	query = query.Where(serviceUserIDScope, userID)
	if appID != "" {
		query = query.Where(cloudAppIDPredicate, appID)
	}

	stats := &CloudStatusStats{}
	if err := query.Select(`
		COUNT(*) AS total,
		COALESCE(SUM(CASE WHEN status = ? THEN 1 ELSE 0 END), 0) AS active,
		COALESCE(SUM(CASE WHEN status = ? THEN 1 ELSE 0 END), 0) AS inactive`,
		models.CloudFunctionStatusActive, models.CloudFunctionStatusInactive).Scan(stats).Error; err != nil {
		return nil, err
	}
	return stats, nil
}

func (s *CloudManagementService) applyCloudFunctionFilters(query *gorm.DB, filters CloudFunctionFilters) *gorm.DB {
	if filters.AppID != "" {
		query = query.Where(cloudAppIDPredicate, filters.AppID)
	}
	if filters.Status != "" && filters.Status != "all" {
		query = query.Where(serviceStatusScope, filters.Status)
	}
	return query
}

func (s *CloudManagementService) applyCloudStorageFilters(query *gorm.DB, filters CloudStorageFilters) *gorm.DB {
	if filters.AppID != "" {
		query = query.Where(cloudAppIDPredicate, filters.AppID)
	}
	if filters.Category != "" && filters.Category != "all" {
		query = query.Where("category = ?", filters.Category)
	}
	if filters.Keyword != "" {
		keyword := kit.SanitizeSearchKeyword(filters.Keyword)
		if keyword != "" {
			query = query.Where("name LIKE ?", "%"+keyword+"%")
		}
	}
	return query
}
