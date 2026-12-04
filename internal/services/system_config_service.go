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
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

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

const (
	systemConfigCacheTTL            = 30 * time.Second
	systemConfigCacheJitterFraction = 0.10
)

type cachedSystemConfigEntry struct {
	value     string
	expiresAt time.Time
}

type systemConfigCacheKey struct {
	db  *sql.DB
	key string
}

var (
	systemConfigCacheMu     sync.RWMutex
	systemConfigCacheStore  = map[systemConfigCacheKey]cachedSystemConfigEntry{}
	systemConfigValueFlight kit.Singleflight[string]
)

func systemConfigSQLDB(db *gorm.DB) *sql.DB {
	if db == nil {
		return nil
	}
	sqlDB, err := db.DB()
	if err != nil {
		return nil
	}
	return sqlDB
}

func getCachedSystemConfigValue(sqlDB *sql.DB, key string, now time.Time) (string, bool) {
	if sqlDB == nil {
		return "", false
	}
	systemConfigCacheMu.RLock()
	entry, ok := systemConfigCacheStore[systemConfigCacheKey{db: sqlDB, key: key}]
	systemConfigCacheMu.RUnlock()
	if !ok || !now.Before(entry.expiresAt) {
		return "", false
	}
	return entry.value, true
}

func setCachedSystemConfigValue(sqlDB *sql.DB, key, value string, now time.Time) {
	if sqlDB == nil {
		return
	}
	ttl := kit.JitterDuration(systemConfigCacheTTL, systemConfigCacheJitterFraction)
	systemConfigCacheMu.Lock()
	systemConfigCacheStore[systemConfigCacheKey{db: sqlDB, key: key}] = cachedSystemConfigEntry{
		value:     value,
		expiresAt: now.Add(ttl),
	}
	systemConfigCacheMu.Unlock()
}

// InvalidateSystemConfigCache drops cached system_configs entries for db after writes.
// When keys is empty, every cached key for db is removed.
func InvalidateSystemConfigCache(db *gorm.DB, keys ...string) {
	sqlDB := systemConfigSQLDB(db)
	if sqlDB == nil {
		return
	}
	systemConfigCacheMu.Lock()
	defer systemConfigCacheMu.Unlock()
	if len(keys) == 0 {
		for k := range systemConfigCacheStore {
			if k.db == sqlDB {
				delete(systemConfigCacheStore, k)
			}
		}
		return
	}
	for _, key := range keys {
		delete(systemConfigCacheStore, systemConfigCacheKey{db: sqlDB, key: key})
	}
}

// GetValue 获取单个配置值（带短 TTL 缓存、负缓存与 singleflight）。不存在或查询失败时返回空字符串。
func (s *SystemConfigService) GetValue(key string) string {
	sqlDB := systemConfigSQLDB(s.db)
	now := time.Now()
	if cached, ok := getCachedSystemConfigValue(sqlDB, key, now); ok {
		return cached
	}

	flightKey := fmt.Sprintf("%p:%s", sqlDB, key)
	val, _ := systemConfigValueFlight.Do(flightKey, func() (string, error) {
		if cached, ok := getCachedSystemConfigValue(sqlDB, key, time.Now()); ok {
			return cached, nil
		}
		var cfg models.SystemConfig
		if err := s.db.Where("key = ?", key).First(&cfg).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				setCachedSystemConfigValue(sqlDB, key, "", time.Now())
			}
			return "", nil
		}
		value, ok := runtimeSystemConfigValue(cfg)
		if !ok {
			setCachedSystemConfigValue(sqlDB, key, "", time.Now())
			return "", nil
		}
		setCachedSystemConfigValue(sqlDB, key, value, time.Now())
		return value, nil
	})
	return val
}

// GetValues 批量获取多个配置值，命中缓存的 key 直接返回，未命中的 key 合并为单次 IN 查询并回填缓存。
func (s *SystemConfigService) GetValues(keys ...string) map[string]string {
	result := make(map[string]string, len(keys))
	if len(keys) == 0 {
		return result
	}
	sqlDB := systemConfigSQLDB(s.db)
	now := time.Now()
	missing := make([]string, 0, len(keys))
	seenMissing := make(map[string]struct{}, len(keys))
	for _, key := range keys {
		if cached, ok := getCachedSystemConfigValue(sqlDB, key, now); ok {
			result[key] = cached
			continue
		}
		if _, dup := seenMissing[key]; !dup {
			seenMissing[key] = struct{}{}
			missing = append(missing, key)
		}
	}
	if len(missing) == 0 {
		return result
	}

	var rows []models.SystemConfig
	if err := s.db.Where("key IN ?", missing).Find(&rows).Error; err != nil {
		return result
	}
	found := make(map[string]string, len(rows))
	for _, cfg := range rows {
		if value, ok := runtimeSystemConfigValue(cfg); ok {
			found[cfg.Key] = value
		}
	}
	fetchedAt := time.Now()
	for _, key := range missing {
		val := found[key]
		result[key] = val
		setCachedSystemConfigValue(sqlDB, key, val, fetchedAt)
	}
	return result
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

	err := s.db.Transaction(func(tx *gorm.DB) error {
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
	if err == nil {
		keys := make([]string, 0, len(acceptedValues))
		for key := range acceptedValues {
			keys = append(keys, key)
		}
		InvalidateSystemConfigCache(s.db, keys...)
	}
	return err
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
