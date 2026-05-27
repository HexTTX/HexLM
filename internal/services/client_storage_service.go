package services

import (
	"errors"
	"time"

	"hexmlm/database/models"

	"gorm.io/gorm"
)

const (
	ClientStorageMaxValueSize = int64(65536)
	ClientStorageMaxTotalSize = int64(1048576)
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

	var totalSize int64
	if err := s.db.Model(&models.UserStorage{}).
		Where("app_id = ? AND license_user_id = ? AND `key` != ?", input.AppID, input.LicenseUserID, input.Key).
		Select("COALESCE(SUM(size), 0)").Scan(&totalSize).Error; err != nil {
		return nil, err
	}
	if totalSize+valueSize > ClientStorageMaxTotalSize {
		return nil, ErrClientStorageQuotaExceeded
	}

	var storage models.UserStorage
	err := s.db.Where("app_id = ? AND license_user_id = ? AND `key` = ?", input.AppID, input.LicenseUserID, input.Key).First(&storage).Error
	switch {
	case errors.Is(err, gorm.ErrRecordNotFound):
		storage = models.UserStorage{
			AppID:         input.AppID,
			LicenseUserID: input.LicenseUserID,
			Key:           input.Key,
			Value:         input.Value,
			Size:          valueSize,
		}
		if err := s.db.Create(&storage).Error; err != nil {
			return nil, err
		}
	case err != nil:
		return nil, err
	default:
		storage.Value = input.Value
		storage.Size = valueSize
		if err := s.db.Save(&storage).Error; err != nil {
			return nil, err
		}
	}

	updatedAt := input.Now
	if updatedAt.IsZero() {
		updatedAt = time.Now()
	}
	return &ClientStorageSetResult{
		Key:       storage.Key,
		Size:      storage.Size,
		UpdatedAt: updatedAt,
	}, nil
}

// Get 读取用户云存储键值。
func (s *ClientStorageService) Get(appID, licenseUserID, key string) (*ClientStorageGetResult, error) {
	var storage models.UserStorage
	if err := s.db.Where("app_id = ? AND license_user_id = ? AND `key` = ?", appID, licenseUserID, key).First(&storage).Error; err != nil {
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
	result := s.db.Where("app_id = ? AND license_user_id = ? AND `key` = ?", appID, licenseUserID, key).Delete(&models.UserStorage{})
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		return ErrClientStorageNotFound
	}
	return nil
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
