package services

import (
	"errors"
	"time"

	"hexlm/database/models"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

const (
	ClientStorageMaxValueSize      = int64(65536)
	ClientStorageMaxTotalSize      = int64(1048576)
	clientStorageKeyScopeCondition = "app_id = ? AND license_user_id = ? AND `key` = ?"
)

var (
	ErrClientStorageNotFound      = errors.New("client storage not found")
	ErrClientStorageValueTooLarge = errors.New("client storage value too large")
	ErrClientStorageQuotaExceeded = errors.New("client storage quota exceeded")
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
}

// Set 创建或覆盖用户云存储键值。
func (s *ClientStorageService) Set(input ClientStorageSetInput) (*ClientStorageSetResult, error) {
	valueSize := int64(len(input.Value))
	if valueSize > ClientStorageMaxValueSize {
		return nil, ErrClientStorageValueTooLarge
	}

	updatedAt := input.Now
	if updatedAt.IsZero() {
		updatedAt = time.Now()
	}

	var result *ClientStorageSetResult
	if err := s.withWriteTransaction(input.AppID, input.LicenseUserID, func(tx *gorm.DB) error {
		var totalSize int64
		if err := tx.Model(&models.UserStorage{}).
			Where("app_id = ? AND license_user_id = ? AND `key` != ?", input.AppID, input.LicenseUserID, input.Key).
			Select("COALESCE(SUM(size), 0)").Scan(&totalSize).Error; err != nil {
			return err
		}
		if totalSize+valueSize > ClientStorageMaxTotalSize {
			return ErrClientStorageQuotaExceeded
		}

		var storage models.UserStorage
		err := tx.Where(clientStorageKeyScopeCondition, input.AppID, input.LicenseUserID, input.Key).First(&storage).Error
		switch {
		case errors.Is(err, gorm.ErrRecordNotFound):
			storage = models.UserStorage{
				AppID:         input.AppID,
				LicenseUserID: input.LicenseUserID,
				Key:           input.Key,
				Value:         input.Value,
				Size:          valueSize,
			}
			if err := tx.Create(&storage).Error; err != nil {
				return err
			}
		case err != nil:
			return err
		default:
			storage.Value = input.Value
			storage.Size = valueSize
			if err := tx.Save(&storage).Error; err != nil {
				return err
			}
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
	if err := s.db.Where(clientStorageKeyScopeCondition, appID, licenseUserID, key).First(&storage).Error; err != nil {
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
		result := tx.Where(clientStorageKeyScopeCondition, appID, licenseUserID, key).Delete(&models.UserStorage{})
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
	var items []ClientStorageListItem
	if err := s.db.Model(&models.UserStorage{}).
		Where("app_id = ? AND license_user_id = ?", appID, licenseUserID).
		Select("`key`, size, updated_at").
		Order("updated_at DESC").
		Find(&items).Error; err != nil {
		return nil, err
	}

	var totalSize int64
	for _, item := range items {
		totalSize += item.Size
	}

	return &ClientStorageListResult{
		Items:     items,
		TotalSize: totalSize,
		MaxSize:   ClientStorageMaxTotalSize,
	}, nil
}
