/******************************************************************************
 *  File: internal/services/system_config_service.go
 *  Description: Business service for system / configuration / service, providing SystemConfigService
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
	"fmt"
	"strings"

	"hexlm/config"
	"hexlm/database/models"
	"hexlm/internal/kit"

	"github.com/google/uuid"
	"go.uber.org/zap"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

var ErrInvalidSystemConfigCategory = errors.New("invalid system config category")
var ErrSystemConfigCredentialUnavailable = errors.New("system config credential unavailable")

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
	configs, err := s.MapByCategoryWithError(category)
	if err != nil {
		return map[string]string{}
	}
	return configs
}

// MapByCategoryWithError preserves storage and credential errors for callers
// whose behavior depends on a complete configuration snapshot.
func (s *SystemConfigService) MapByCategoryWithError(category string) (map[string]string, error) {
	configs, err := s.ListByCategory(category)
	if err != nil {
		return nil, err
	}

	result := make(map[string]string)
	for _, cfg := range configs {
		value, ok := runtimeSystemConfigValue(cfg)
		if !ok {
			continue
		}
		result[cfg.Key] = value
	}
	return result, nil
}

// GetValue 获取单个配置值。不存在或查询失败时返回空字符串。
func (s *SystemConfigService) GetValue(key string) string {
	var config models.SystemConfig
	if err := s.db.Where("key = ?", key).First(&config).Error; err != nil {
		return ""
	}
	value, ok := runtimeSystemConfigValue(config)
	if !ok {
		return ""
	}
	return value
}

// SaveCategoryConfigs 保存指定类别的配置。未知 key 会被忽略。
func (s *SystemConfigService) SaveCategoryConfigs(category string, values map[string]string) error { // NOSONAR: validation and masked credential persistence are intentionally adjacent.
	allowed, ok := systemConfigAllowedKeys[category]
	if !ok {
		return ErrInvalidSystemConfigCategory
	}

	allowedSet := make(map[string]bool, len(allowed))
	for _, key := range allowed {
		allowedSet[key] = true
	}
	acceptedValues := filterSystemConfigValues(values, allowedSet)

	return s.db.Transaction(func(tx *gorm.DB) error {
		mergedValues, err := loadCategoryValuesWithDB(tx, category)
		if err != nil {
			return err
		}
		for key, value := range acceptedValues {
			mergedValues[key] = value
		}
		if err := ValidateSystemDeliveryConfig(category, mergedValues); err != nil {
			return err
		}

		configs := make([]models.SystemConfig, 0, len(acceptedValues))
		for key, value := range acceptedValues {
			storedValue, err := storageSystemConfigValue(key, value)
			if err != nil {
				return fmt.Errorf("encrypt system config %q: %w", key, err)
			}

			configs = append(configs, models.SystemConfig{
				ID:        uuid.New().String(),
				Key:       key,
				Value:     storedValue,
				Category:  category,
				Encrypted: models.IsSensitiveSystemConfigKey(key),
			})
		}
		for index := range configs {
			if err := tx.Clauses(clause.OnConflict{
				Columns:   []clause.Column{{Name: "key"}},
				DoUpdates: clause.AssignmentColumns([]string{"value", "category", "encrypted", "updated_at"}),
			}).Create(&configs[index]).Error; err != nil {
				return err
			}
		}
		return nil
	})
}

func filterSystemConfigValues(values map[string]string, allowed map[string]bool) map[string]string {
	accepted := make(map[string]string, len(values))
	for key, value := range values {
		if !allowed[key] || (models.IsSensitiveSystemConfigKey(key) && isMaskedConfigValue(value)) {
			continue
		}
		accepted[key] = value
	}
	return accepted
}

func loadCategoryValuesWithDB(db *gorm.DB, category string) (map[string]string, error) {
	var configs []models.SystemConfig
	if err := db.Where("category = ?", category).Find(&configs).Error; err != nil {
		return nil, err
	}
	result := make(map[string]string)
	for _, cfg := range configs {
		value, ok := runtimeSystemConfigValue(cfg)
		if !ok {
			if models.IsSensitiveSystemConfigKey(cfg.Key) {
				return nil, fmt.Errorf("%w: %s", ErrSystemConfigCredentialUnavailable, cfg.Key)
			}
			continue
		}
		result[cfg.Key] = value
	}
	return result, nil
}

func storageSystemConfigValue(key, value string) (string, error) {
	if !models.IsSensitiveSystemConfigKey(key) || value == "" {
		return value, nil
	}
	if strings.EqualFold(config.GetAppEnvironment(), "production") {
		if err := kit.ValidateConfiguredMasterSalt(); err != nil {
			return "", err
		}
	}

	ciphertext, err := kit.EncryptKey(value)
	if err != nil {
		return "", err
	}
	return models.SystemConfigEncryptedValuePrefix + ciphertext, nil
}

func runtimeSystemConfigValue(config models.SystemConfig) (string, bool) {
	if !models.IsSensitiveSystemConfigKey(config.Key) || config.Value == "" {
		return config.Value, true
	}
	if !strings.HasPrefix(config.Value, models.SystemConfigEncryptedValuePrefix) {
		logUnavailableSystemConfigCredential(config, errors.New("credential is not versioned ciphertext"))
		return "", false
	}

	plaintext, err := kit.DecryptKey(strings.TrimPrefix(config.Value, models.SystemConfigEncryptedValuePrefix))
	if err != nil {
		logUnavailableSystemConfigCredential(config, err)
		return "", false
	}
	return plaintext, true
}

func logUnavailableSystemConfigCredential(config models.SystemConfig, err error) {
	if kit.Logger == nil {
		return
	}
	kit.Logger.Warn("system config credential unavailable",
		zap.String("key", config.Key),
		zap.String("category", config.Category),
		zap.Error(err),
	)
}

func isMaskedConfigValue(value string) bool {
	return value == "****"
}
