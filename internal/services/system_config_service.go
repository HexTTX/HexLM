package services

import (
	"errors"

	"hexmlm/database/models"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

var ErrInvalidSystemConfigCategory = errors.New("invalid system config category")

var systemConfigAllowedKeys = map[string][]string{
	"email": {
		models.ConfigEmailSMTPHost,
		models.ConfigEmailSMTPPort,
		models.ConfigEmailUsername,
		models.ConfigEmailPassword,
		models.ConfigEmailFromName,
		models.ConfigEmailEnabled,
	},
	"sms": {
		models.ConfigSMSProvider,
		models.ConfigSMSAccessKey,
		models.ConfigSMSSecretKey,
		models.ConfigSMSSignName,
		models.ConfigSMSTemplateID,
		models.ConfigSMSAppID,
		models.ConfigSMSRegion,
		models.ConfigSMSEndpoint,
		models.ConfigSMSTemplateVar,
		models.ConfigSMSEnabled,
	},
}

var systemConfigEncryptedKeys = map[string]bool{
	models.ConfigEmailPassword: true,
	models.ConfigSMSAccessKey:  true,
	models.ConfigSMSSecretKey:  true,
}

// SystemConfigService 管理系统配置读写。
type SystemConfigService struct {
	db *gorm.DB
}

// NewSystemConfigService 创建系统配置服务实例。允许注入 DB，便于测试；无参时使用默认 DB。
func NewSystemConfigService(db ...*gorm.DB) *SystemConfigService {
	selectedDB := selectServiceDB(db...)
	return &SystemConfigService{db: selectedDB}
}

// ListByCategory 获取系统配置列表。category 为空时返回全部配置。
func (s *SystemConfigService) ListByCategory(category string) ([]models.SystemConfig, error) {
	var configs []models.SystemConfig
	query := s.db.Model(&models.SystemConfig{})
	if category != "" {
		query = query.Where("category = ?", category)
	}
	if err := query.Find(&configs).Error; err != nil {
		return nil, err
	}
	return configs, nil
}

// MapByCategory 获取指定类别配置的 key-value map。查询失败时返回空 map，保持旧 helper 容错语义。
func (s *SystemConfigService) MapByCategory(category string) map[string]string {
	configs, err := s.ListByCategory(category)
	if err != nil {
		return map[string]string{}
	}

	result := make(map[string]string)
	for _, cfg := range configs {
		result[cfg.Key] = cfg.Value
	}
	return result
}

// GetValue 获取单个配置值。不存在或查询失败时返回空字符串。
func (s *SystemConfigService) GetValue(key string) string {
	var config models.SystemConfig
	if err := s.db.Where("key = ?", key).First(&config).Error; err != nil {
		return ""
	}
	return config.Value
}

// SaveCategoryConfigs 保存指定类别的配置。未知 key 会被忽略。
func (s *SystemConfigService) SaveCategoryConfigs(category string, values map[string]string) error {
	allowed, ok := systemConfigAllowedKeys[category]
	if !ok {
		return ErrInvalidSystemConfigCategory
	}

	allowedSet := make(map[string]bool, len(allowed))
	for _, key := range allowed {
		allowedSet[key] = true
	}

	for key, value := range values {
		if !allowedSet[key] {
			continue
		}
		if systemConfigEncryptedKeys[key] && isMaskedConfigValue(value) {
			continue
		}

		config := models.SystemConfig{
			ID:  uuid.New().String(),
			Key: key,
		}
		updates := models.SystemConfig{
			Value:     value,
			Category:  category,
			Encrypted: systemConfigEncryptedKeys[key],
		}
		if err := s.db.Where("key = ?", key).Assign(updates).FirstOrCreate(&config).Error; err != nil {
			return err
		}
	}

	return nil
}

func isMaskedConfigValue(value string) bool {
	return len(value) > 4 && value[2:len(value)-2] == "****"
}
