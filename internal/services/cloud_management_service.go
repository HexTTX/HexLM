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
	"fmt"
	"time"

	"hexlm/database/models"
	"hexlm/internal/kit"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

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
