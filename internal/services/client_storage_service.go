/******************************************************************************
 *  File: internal/services/client_storage_service.go
 *  Description: Business service for client / service, providing ClientStorageService and related types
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
	"time"

	"hexlm/database/models"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

const (
	ClientStorageMaxValueSize   = int64(65536)
	ClientStorageMaxTotalSize   = int64(1048576)
	ClientStorageMaxKeys        = 1024
	clientStorageScopeCondition = "app_id = ? AND license_user_id = ?"
)

func clientStorageKeyScopeQuery(db *gorm.DB, appID, licenseUserID, key string) *gorm.DB {
	return db.Where(clientStorageScopeCondition, appID, licenseUserID).
		Where(clause.Eq{Column: clause.Column{Name: "key"}, Value: key})
}

var (
	ErrClientStorageNotFound         = errors.New("client storage not found")
	ErrClientStorageValueTooLarge    = errors.New("client storage value too large")
	ErrClientStorageQuotaExceeded    = errors.New("client storage quota exceeded")
	ErrClientStorageKeyLimitExceeded = errors.New("client storage key limit exceeded")
)

// ClientStorageService 管理客户端用户云存储。
type ClientStorageService struct {
	db *gorm.DB
}

// NewClientStorageService 创建客户端用户云存储服务实例。允许注入 DB，便于测试；无参时使用默认 DB。
func NewClientStorageService(db ...*gorm.DB) *ClientStorageService {
	selectedDB := selectServiceDB(db...)
	return &ClientStorageService{db: selectedDB}
}

// WithContext returns a service whose database work honors the supplied request context.
func (s *ClientStorageService) WithContext(ctx context.Context) *ClientStorageService {
	if ctx == nil {
		return s
	}
	return &ClientStorageService{db: s.db.WithContext(ctx)}
}

type ClientStorageSetInput struct {
	AppID         string
	LicenseUserID string
	Key           string
	Value         string
	Now           time.Time
}

type ClientStorageSetResult struct {
	Key       string
	Size      int64
	UpdatedAt time.Time
}

type ClientStorageGetResult struct {
	Key       string
	Value     string
	Size      int64
	UpdatedAt time.Time
}

type ClientStorageListItem struct {
	Key       string    `json:"key"`
	Size      int64     `json:"size"`
	UpdatedAt time.Time `json:"updated_at"`
}

type ClientStorageListResult struct {
	Items     []ClientStorageListItem
	TotalSize int64
	MaxSize   int64
	MaxKeys   int
}

func prepareClientStorageSet(input ClientStorageSetInput) (int64, time.Time, error) {
	valueSize := int64(len(input.Value))
	if valueSize > ClientStorageMaxValueSize {
		return 0, time.Time{}, ErrClientStorageValueTooLarge
	}

	updatedAt := input.Now
	if updatedAt.IsZero() {
		updatedAt = time.Now()
	}
	return valueSize, updatedAt, nil
}

func ensureClientStorageQuota(tx *gorm.DB, input ClientStorageSetInput, valueSize int64) error {
	var currentKeyCount int64
	if err := clientStorageKeyScopeQuery(tx.Model(&models.UserStorage{}), input.AppID, input.LicenseUserID, input.Key).Count(&currentKeyCount).Error; err != nil {
		return err
	}
	if currentKeyCount == 0 {
		var keyCount int64
		if err := tx.Model(&models.UserStorage{}).
			Where(clientStorageScopeCondition, input.AppID, input.LicenseUserID).
			Count(&keyCount).Error; err != nil {
			return err
		}
		if keyCount >= ClientStorageMaxKeys {
			return ErrClientStorageKeyLimitExceeded
		}
	}

	var totalSize int64
	if err := tx.Model(&models.UserStorage{}).
		Where(clientStorageScopeCondition, input.AppID, input.LicenseUserID).
		Where(clause.Neq{Column: clause.Column{Name: "key"}, Value: input.Key}).
		Select("COALESCE(SUM(size), 0)").Scan(&totalSize).Error; err != nil {
		return err
	}
	if totalSize+valueSize > ClientStorageMaxTotalSize {
		return ErrClientStorageQuotaExceeded
	}
	return nil
}

func upsertClientStorage(tx *gorm.DB, input ClientStorageSetInput, valueSize int64, updatedAt time.Time) (models.UserStorage, error) {
	var storage models.UserStorage
	err := clientStorageKeyScopeQuery(tx, input.AppID, input.LicenseUserID, input.Key).First(&storage).Error
	switch {
	case errors.Is(err, gorm.ErrRecordNotFound):
		storage = models.UserStorage{
			AppID:         input.AppID,
			LicenseUserID: input.LicenseUserID,
			Key:           input.Key,
			Value:         input.Value,
			Size:          valueSize,
			UpdatedAt:     updatedAt,
		}
		if err := tx.Create(&storage).Error; err != nil {
			return models.UserStorage{}, err
		}
	case err != nil:
		return models.UserStorage{}, err
	default:
		if err := tx.Model(&storage).UpdateColumns(map[string]interface{}{
			"value":      input.Value,
			"size":       valueSize,
			"updated_at": updatedAt,
		}).Error; err != nil {
			return models.UserStorage{}, err
		}
		storage.Value = input.Value
		storage.Size = valueSize
		storage.UpdatedAt = updatedAt
	}
	return storage, nil
}

// Set 创建或覆盖用户云存储键值。
func (s *ClientStorageService) Set(input ClientStorageSetInput) (*ClientStorageSetResult, error) {
	valueSize, updatedAt, err := prepareClientStorageSet(input)
	if err != nil {
		return nil, err
	}

	var result *ClientStorageSetResult
	if err := s.withWriteTransaction(input.AppID, input.LicenseUserID, func(tx *gorm.DB) error {
		if err := ensureClientStorageQuota(tx, input, valueSize); err != nil {
			return err
		}
		storage, err := upsertClientStorage(tx, input, valueSize, updatedAt)
		if err != nil {
			return err
		}

		result = &ClientStorageSetResult{
			Key:       storage.Key,
			Size:      storage.Size,
			UpdatedAt: updatedAt,
		}
		return nil
	}); err != nil {
		return nil, err
	}
	return result, nil
}

// Get 读取用户云存储键值。
func (s *ClientStorageService) Get(appID, licenseUserID, key string) (*ClientStorageGetResult, error) {
	var storage models.UserStorage
	if err := clientStorageKeyScopeQuery(s.db, appID, licenseUserID, key).First(&storage).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrClientStorageNotFound
		}
		return nil, err
	}

	return &ClientStorageGetResult{
		Key:       storage.Key,
		Value:     storage.Value,
		Size:      storage.Size,
		UpdatedAt: storage.UpdatedAt,
	}, nil
}

// Delete 删除用户云存储键值。
func (s *ClientStorageService) Delete(appID, licenseUserID, key string) error {
	return s.withWriteTransaction(appID, licenseUserID, func(tx *gorm.DB) error {
		// Storage keys have no retention contract; hard-delete them so the live-row
		// uniqueness index remains reusable after a delete.
		result := clientStorageKeyScopeQuery(tx.Unscoped(), appID, licenseUserID, key).Delete(&models.UserStorage{})
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected == 0 {
			return ErrClientStorageNotFound
		}
		return nil
	})
}

func (s *ClientStorageService) withWriteTransaction(appID, licenseUserID string, operation func(*gorm.DB) error) error {
	if s.db.Name() == "sqlite" {
		return s.withSQLiteImmediateTransaction(operation)
	}

	return s.db.Transaction(func(tx *gorm.DB) error {
		var user models.LicenseUser
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
			Where("app_id = ? AND user_id = ?", appID, licenseUserID).
			First(&user).Error; err != nil {
			return err
		}
		return operation(tx)
	})
}

func (s *ClientStorageService) withSQLiteImmediateTransaction(operation func(*gorm.DB) error) error {
	return s.db.Connection(func(connection *gorm.DB) error {
		tx := connection.Session(&gorm.Session{SkipDefaultTransaction: true})
		// SQLite has no row-level FOR UPDATE; its write transaction serializes quota checks and mutations.
		if err := tx.Exec("BEGIN IMMEDIATE").Error; err != nil {
			return err
		}

		committed := false
		defer func() {
			if !committed {
				_ = tx.Exec("ROLLBACK").Error
			}
		}()

		if err := operation(tx); err != nil {
			return err
		}
		if err := tx.Exec("COMMIT").Error; err != nil {
			return err
		}
		committed = true
		return nil
	})
}

// List 列出用户云存储键并汇总已用容量。
func (s *ClientStorageService) List(appID, licenseUserID string) (*ClientStorageListResult, error) {
	var keyCount int64
	if err := s.db.Model(&models.UserStorage{}).
		Where(clientStorageScopeCondition, appID, licenseUserID).
		Count(&keyCount).Error; err != nil {
		return nil, err
	}
	if keyCount > ClientStorageMaxKeys {
		return nil, ErrClientStorageKeyLimitExceeded
	}

	var items []ClientStorageListItem
	if err := s.db.Model(&models.UserStorage{}).
		Where(clientStorageScopeCondition, appID, licenseUserID).
		Select([]string{"key", "size", "updated_at"}).
		Order("updated_at DESC").
		Limit(ClientStorageMaxKeys + 1).
		Find(&items).Error; err != nil {
		return nil, err
	}
	if len(items) > ClientStorageMaxKeys {
		return nil, ErrClientStorageKeyLimitExceeded
	}

	var totalSize int64
	for _, item := range items {
		totalSize += item.Size
	}

	return &ClientStorageListResult{
		Items:     items,
		TotalSize: totalSize,
		MaxSize:   ClientStorageMaxTotalSize,
		MaxKeys:   ClientStorageMaxKeys,
	}, nil
}
