/******************************************************************************
 *  File: internal/services/app_version_service.go
 *  Description: Business service for application / version / service, providing AppVersionListParams and related types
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
	"strings"
	"time"

	"hexlm/database/models"

	"gorm.io/gorm"
)

// appVersionOwnershipPredicate 是版本归属校验的公共 SQL 谓词。
const appVersionOwnershipPredicate = "id = ? AND user_id = ?"

var ErrAppVersionSortMixedApps = errors.New("app version sort contains mixed apps")
var ErrAppVersionAlreadyExists = errors.New("app version already exists")

// AppVersionListParams 描述管理后台版本列表查询条件。
type AppVersionListParams struct {
	AppID    string
	UserID   string
	Platform string
	Status   string
	Page     int
	PageSize int
}

// AppVersionSortOrder 描述单条版本排序更新。
type AppVersionSortOrder struct {
	ID        string
	SortOrder int
}

// AppVersionService 管理应用版本 DB 访问。
type AppVersionService struct {
	db *gorm.DB
}

// NewAppVersionService 创建应用版本服务实例。允许注入 DB，便于测试；无参时使用默认 DB。
func NewAppVersionService(db ...*gorm.DB) *AppVersionService {
	selectedDB := selectServiceDB(db...)
	return &AppVersionService{db: selectedDB}
}

// ListVersions 查询应用版本列表和总数。
func (s *AppVersionService) ListVersions(params AppVersionListParams) ([]models.AppVersion, int64, error) {
	params.Page, params.PageSize = normalizeAppVersionPagination(params.Page, params.PageSize)
	query := s.db.Model(&models.AppVersion{}).Where("app_id = ? AND user_id = ?", params.AppID, params.UserID)
	if params.Platform != "" && params.Platform != "all" {
		query = query.Where("(platform = ? OR platform = 'all')", params.Platform)
	}
	if params.Status != "" {
		query = query.Where("status = ?", params.Status)
	}

	var total int64
	if err := query.Count(&total).Error; err != nil {
		return nil, 0, err
	}

	offset := (params.Page - 1) * params.PageSize
	var versions []models.AppVersion
	if err := query.Order("sort_order ASC, created_at DESC").
		Limit(params.PageSize).
		Offset(offset).
		Find(&versions).Error; err != nil {
		return nil, 0, err
	}

	return versions, total, nil
}

// GetVersionForUser 获取当前管理员名下的版本。
func (s *AppVersionService) GetVersionForUser(versionID, userID string) (*models.AppVersion, error) {
	var version models.AppVersion
	if err := s.db.Where(appVersionOwnershipPredicate, versionID, userID).First(&version).Error; err != nil {
		return nil, err
	}
	return &version, nil
}

// FindLocalDownloadForUser 获取当前管理员名下指定本地下载地址对应的版本记录。
func (s *AppVersionService) FindLocalDownloadForUser(userID, appID, downloadURL string) (*models.AppVersion, error) {
	var version models.AppVersion
	if err := s.db.Where("user_id = ? AND app_id = ? AND download_url = ?", userID, appID, downloadURL).First(&version).Error; err != nil {
		return nil, err
	}
	return &version, nil
}

// VersionExists 检查应用下版本号是否已存在。
func (s *AppVersionService) VersionExists(appID, version string) (bool, error) {
	var count int64
	if err := s.db.Model(&models.AppVersion{}).
		Where("app_id = ? AND version = ?", appID, version).
		Count(&count).Error; err != nil {
		return false, err
	}
	return count > 0, nil
}

// CreateVersion 创建版本记录。
func (s *AppVersionService) CreateVersion(version *models.AppVersion) error {
	return s.db.Transaction(func(tx *gorm.DB) error {
		var existing int64
		if err := tx.Model(&models.AppVersion{}).
			Where("app_id = ? AND version = ?", version.AppID, version.Version).
			Count(&existing).Error; err != nil {
			return err
		}
		if existing > 0 {
			return ErrAppVersionAlreadyExists
		}
		if err := tx.Create(version).Error; err != nil {
			if isAppVersionDuplicateError(err) {
				return ErrAppVersionAlreadyExists
			}
			return err
		}
		return nil
	})
}

func isAppVersionDuplicateError(err error) bool {
	if errors.Is(err, gorm.ErrDuplicatedKey) {
		return true
	}
	message := strings.ToLower(err.Error())
	return (strings.Contains(message, "unique constraint") || strings.Contains(message, "duplicate key")) &&
		(strings.Contains(message, "app_versions") || strings.Contains(message, "idx_app_versions_app_version"))
}

// UpdateVersion 更新版本记录。
func (s *AppVersionService) UpdateVersion(version *models.AppVersion, updates map[string]interface{}) error {
	return s.db.Model(version).Updates(updates).Error
}

// ReloadVersion 重新读取版本记录。
func (s *AppVersionService) ReloadVersion(versionID string) (*models.AppVersion, error) {
	var version models.AppVersion
	if err := s.db.Where("id = ?", versionID).First(&version).Error; err != nil {
		return nil, err
	}
	return &version, nil
}

// DeleteVersion 删除版本记录。
func (s *AppVersionService) DeleteVersion(version *models.AppVersion) error {
	return s.db.Delete(version).Error
}

// ValidateSameAppVersionOrders 校验排序项都属于当前管理员且来自同一应用。
func (s *AppVersionService) ValidateSameAppVersionOrders(userID string, orders []AppVersionSortOrder) error {
	appIDs := make(map[string]struct{})
	for _, order := range orders {
		version, err := s.GetVersionForUser(order.ID, userID)
		if err != nil {
			return err
		}
		appIDs[version.AppID] = struct{}{}
	}

	if len(appIDs) != 1 {
		return ErrAppVersionSortMixedApps
	}
	return nil
}

func (s *AppVersionService) UpdateVersionSortBatch(userID string, orders []AppVersionSortOrder, now time.Time) error {
	if len(orders) == 0 {
		return ErrAppVersionSortMixedApps
	}
	return s.db.Transaction(func(tx *gorm.DB) error {
		appID, err := validateVersionSortBatchOwnership(tx, userID, orders)
		if err != nil {
			return err
		}
		if err := applyVersionSortBatchUpdates(tx, userID, orders, now); err != nil {
			return err
		}
		_ = appID
		return nil
	})
}

// validateVersionSortBatchOwnership 校验批量版本均归属同一应用。
func validateVersionSortBatchOwnership(tx *gorm.DB, userID string, orders []AppVersionSortOrder) (string, error) {
	var appID string
	for _, order := range orders {
		var version models.AppVersion
		if err := tx.Select("id, app_id").Where(appVersionOwnershipPredicate, order.ID, userID).First(&version).Error; err != nil {
			return "", err
		}
		if appID == "" {
			appID = version.AppID
		} else if appID != version.AppID {
			return "", ErrAppVersionSortMixedApps
		}
	}
	return appID, nil
}

// applyVersionSortBatchUpdates 批量写入排序值，逐条校验受影响行数。
func applyVersionSortBatchUpdates(tx *gorm.DB, userID string, orders []AppVersionSortOrder, now time.Time) error {
	for _, order := range orders {
		result := tx.Model(&models.AppVersion{}).
			Where(appVersionOwnershipPredicate, order.ID, userID).
			Updates(map[string]interface{}{"sort_order": order.SortOrder, "updated_at": now})
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected != 1 {
			return gorm.ErrRecordNotFound
		}
	}
	return nil
}

// UpdateVersionSort 更新单个版本排序。
func (s *AppVersionService) UpdateVersionSort(userID string, order AppVersionSortOrder, now time.Time) error {
	return s.db.Model(&models.AppVersion{}).
		Where(appVersionOwnershipPredicate, order.ID, userID).
		Updates(map[string]interface{}{"sort_order": order.SortOrder, "updated_at": now}).Error
}

func normalizeAppVersionPagination(page, pageSize int) (int, int) {
	if page < 1 {
		page = 1
	}
	if pageSize < 1 || pageSize > 100 {
		pageSize = 20
	}
	return page, pageSize
}
