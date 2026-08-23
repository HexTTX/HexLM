/******************************************************************************
 *  File: internal/services/cloud_management_service.go
 *  Description: Business service for cloud / service, providing CloudConfigFilters and related types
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
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"

	"hexlm/database/core"
	"hexlm/database/models"
	"hexlm/internal/kit"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// CloudConfigFilters 云配置筛选条件。
type CloudConfigFilters struct {
	AppID   string
	Status  string
	Keyword string
}

// CloudConfigListResult 云配置列表结果。
type CloudConfigListResult struct {
	Total int64
	Items []models.CloudConfig
}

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

// CloudPushFilters 云推送筛选条件。
type CloudPushFilters struct {
	AppID  string
	Status string
}

// CloudPushListResult 云推送列表结果。
type CloudPushListResult struct {
	Total int64
	Items []models.CloudPush
}

// CloudPushStats 云推送统计。
type CloudPushStats struct {
	Total     int64
	Pending   int64
	Sent      int64
	Cancelled int64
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
const cloudConfigReconciliationPredicate = "app_id = ? AND config_key = ? AND status = ?"
const cloudAppIDPredicate = "app_id = ?"
const cloudIDSortOrder = "id ASC"

var (
	ErrCloudConfigKeyConflict               = errors.New("cloud config key conflict")
	ErrCloudConfigKeyReconciliationRequired = errors.New("cloud config key reconciliation required")
	ErrCloudConfigTypeUnsupported           = errors.New("cloud config type unsupported")
	ErrCloudConfigStatusUnsupported         = errors.New("cloud config status unsupported")
	ErrCloudConfigValueInvalid              = errors.New("cloud config value invalid")
	ErrCloudConfigVersionConflict           = errors.New("cloud config version conflict")
	ErrCloudFunctionTriggerUnsupported      = errors.New("cloud function trigger unsupported")
	ErrCloudFunctionStatusUnsupported       = errors.New("cloud function status unsupported")
)

// normalizeCloudConfigValue validates a typed value before it reaches storage
// and returns the representation consumed by clients.
func normalizeCloudConfigValue(configType, value string) (string, error) {
	switch configType {
	case "string":
		return value, nil
	case "number":
		number := strings.TrimSpace(value)
		parsed, err := strconv.ParseFloat(number, 64)
		if err != nil || math.IsNaN(parsed) || math.IsInf(parsed, 0) {
			return "", fmt.Errorf("%w: number", ErrCloudConfigValueInvalid)
		}
		return number, nil
	case "boolean":
		switch strings.ToLower(strings.TrimSpace(value)) {
		case "true", "1", "yes", "on":
			return "true", nil
		case "false", "0", "no", "off":
			return "false", nil
		default:
			return "", fmt.Errorf("%w: boolean", ErrCloudConfigValueInvalid)
		}
	case "json":
		if !json.Valid([]byte(value)) {
			return "", fmt.Errorf("%w: json", ErrCloudConfigValueInvalid)
		}
		return value, nil
	default:
		return "", fmt.Errorf("%w: %s", ErrCloudConfigTypeUnsupported, configType)
	}
}

func validateCloudConfigContract(configType, status, value string) (string, error) {
	if configType != "string" && configType != "number" && configType != "boolean" && configType != "json" {
		return "", fmt.Errorf("%w: %s", ErrCloudConfigTypeUnsupported, configType)
	}
	if status != models.CloudConfigStatusActive && status != models.CloudConfigStatusInactive {
		return "", fmt.Errorf("%w: %s", ErrCloudConfigStatusUnsupported, status)
	}
	return normalizeCloudConfigValue(configType, value)
}

func validateStoredCloudConfig(item *models.CloudConfig) error {
	_, err := validateCloudConfigContract(item.Type, item.Status, item.Value)
	return err
}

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

// ListCloudConfigs 查询云配置列表。
func (s *CloudManagementService) ListCloudConfigs(userID string, filters CloudConfigFilters, page, pageSize int) (*CloudConfigListResult, error) {
	page, pageSize = normalizeCloudPage(page, pageSize)
	query := s.applyCloudConfigFilters(s.db.Model(&models.CloudConfig{}).Where("user_id = ?", userID), filters)

	var total int64
	if err := query.Count(&total).Error; err != nil {
		return nil, err
	}

	var items []models.CloudConfig
	if err := query.Order("key ASC").
		Offset((page - 1) * pageSize).
		Limit(pageSize).
		Find(&items).Error; err != nil {
		return nil, err
	}

	return &CloudConfigListResult{Total: total, Items: items}, nil
}

// GetCloudConfigStats 获取云配置统计。
func (s *CloudManagementService) GetCloudConfigStats(userID, appID string) (*CloudStatusStats, error) {
	return s.countCloudStatusStats(s.db.Model(&models.CloudConfig{}), userID, appID)
}

// GetCloudConfigForUser 读取管理员名下云配置。
func (s *CloudManagementService) GetCloudConfigForUser(id, userID string) (*models.CloudConfig, error) {
	var item models.CloudConfig
	if err := s.db.Where(cloudIDPredicate+" AND user_id = ?", id, userID).First(&item).Error; err != nil {
		return nil, err
	}
	return &item, nil
}

// CreateCloudConfig 创建云配置。
func (s *CloudManagementService) CreateCloudConfig(item *models.CloudConfig) error {
	if item == nil {
		return fmt.Errorf("%w: nil config", ErrCloudConfigValueInvalid)
	}
	if item.Type == "" {
		item.Type = "string"
	}
	if item.Status == "" {
		item.Status = models.CloudConfigStatusActive
	}
	if item.Version < 1 {
		item.Version = 1
	}
	normalizedValue, err := validateCloudConfigContract(item.Type, item.Status, item.Value)
	if err != nil {
		return err
	}
	item.Value = normalizedValue
	item.SetClientVisibleKey()
	if err := s.db.Transaction(func(tx *gorm.DB) error {
		if err := ensureCloudConfigVisibleKeyAvailable(tx, item.AppID, item.ClientVisibleKey, ""); err != nil {
			return err
		}
		if err := tx.Create(item).Error; err != nil {
			return normalizeCloudConfigKeyConflict(err)
		}
		return nil
	}); err != nil {
		return err
	}
	core.InvalidateCloudConfigs(item.AppID)
	return nil
}

type cloudConfigUpdatePreparation struct {
	key        string
	visibleKey *string
	updates    map[string]interface{}
}

func prepareCloudConfigUpdate(item *models.CloudConfig, rawUpdates map[string]interface{}) (*cloudConfigUpdatePreparation, error) {
	updates, err := allowUpdateFields(rawUpdates, "key", "value", "type", "description", "status")
	if err != nil {
		return nil, err
	}

	key := item.Key
	if updatedKey, ok := updates["key"].(string); ok {
		key = updatedKey
	}
	status := item.Status
	if rawStatus, ok := updates["status"]; ok {
		updatedStatus, valid := rawStatus.(string)
		if !valid {
			return nil, fmt.Errorf("%w: status", ErrCloudConfigStatusUnsupported)
		}
		status = updatedStatus
	}
	configType := item.Type
	if rawType, ok := updates["type"]; ok {
		updatedType, valid := rawType.(string)
		if !valid {
			return nil, fmt.Errorf("%w: type", ErrCloudConfigTypeUnsupported)
		}
		configType = updatedType
	}
	value := item.Value
	if rawValue, ok := updates["value"]; ok {
		updatedValue, valid := rawValue.(string)
		if !valid {
			return nil, fmt.Errorf("%w: value", ErrCloudConfigValueInvalid)
		}
		value = updatedValue
	}
	normalizedValue, err := validateCloudConfigContract(configType, status, value)
	if err != nil {
		return nil, err
	}
	if _, hasValue := updates["value"]; hasValue {
		updates["value"] = normalizedValue
	} else if _, hasType := updates["type"]; hasType {
		updates["value"] = normalizedValue
	}

	visibleKey := cloudConfigVisibleKey(key, status)
	updates["client_visible_key"] = visibleKey
	updates["version"] = item.Version + 1
	return &cloudConfigUpdatePreparation{key: key, visibleKey: visibleKey, updates: updates}, nil
}

func updateCloudConfigInTransaction(tx *gorm.DB, item *models.CloudConfig, prepared *cloudConfigUpdatePreparation) error {
	if prepared.key != item.Key {
		if err := ensureCloudConfigIsNotPendingReconciliationCandidate(tx, item.AppID, item.Key, item.ID); err != nil {
			return err
		}
	}
	if err := ensureCloudConfigVisibleKeyAvailable(tx, item.AppID, prepared.visibleKey, item.ID); err != nil {
		return err
	}
	result := tx.Model(&models.CloudConfig{}).
		Where("id = ? AND app_id = ? AND user_id = ? AND version = ?", item.ID, item.AppID, item.UserID, item.Version).
		Updates(prepared.updates)
	if result.Error != nil {
		return normalizeCloudConfigKeyConflict(result.Error)
	}
	if result.RowsAffected != 1 {
		return ErrCloudConfigVersionConflict
	}
	return tx.First(item, cloudItemOwnershipPredicate, item.ID, item.AppID, item.UserID).Error
}

// UpdateCloudConfig 更新云配置并重新读取。
func (s *CloudManagementService) UpdateCloudConfig(item *models.CloudConfig, updates map[string]interface{}) (*models.CloudConfig, error) {
	if item == nil {
		return nil, fmt.Errorf("%w: nil config", ErrCloudConfigValueInvalid)
	}
	prepared, err := prepareCloudConfigUpdate(item, updates)
	if err != nil {
		return nil, err
	}
	if err := s.db.Transaction(func(tx *gorm.DB) error {
		return updateCloudConfigInTransaction(tx, item, prepared)
	}); err != nil {
		return nil, err
	}
	core.InvalidateCloudConfigs(item.AppID)
	return item, nil
}

// DeleteCloudConfig 删除云配置。
func (s *CloudManagementService) DeleteCloudConfig(item *models.CloudConfig) error {
	if item == nil {
		return fmt.Errorf("%w: nil config", ErrCloudConfigValueInvalid)
	}
	if err := s.db.Transaction(func(tx *gorm.DB) error {
		return deleteCloudConfigTx(tx, item)
	}); err != nil {
		return err
	}
	core.InvalidateCloudConfigs(item.AppID)
	return nil
}

// deleteCloudConfigTx 校验归属与待对账状态后清空可见键并删除配置记录。
func deleteCloudConfigTx(tx *gorm.DB, item *models.CloudConfig) error {
	if err := ensureCloudConfigIsNotPendingReconciliationCandidate(tx, item.AppID, item.Key, item.ID); err != nil {
		return err
	}
	owner := cloudItemOwnershipPredicate
	result := tx.Model(&models.CloudConfig{}).Where(owner, item.ID, item.AppID, item.UserID).Update("client_visible_key", nil)
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected != 1 {
		return gorm.ErrRecordNotFound
	}
	result = tx.Where(owner, item.ID, item.AppID, item.UserID).Delete(&models.CloudConfig{})
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected != 1 {
		return gorm.ErrRecordNotFound
	}
	return nil
}

// ListCloudConfigKeyReconciliationCases returns unresolved legacy key conflicts for an app.
func (s *CloudManagementService) ListCloudConfigKeyReconciliationCases(appID string) ([]models.CloudConfigKeyReconciliationCase, error) {
	if !s.db.Migrator().HasTable(&models.CloudConfigKeyReconciliationCase{}) {
		return []models.CloudConfigKeyReconciliationCase{}, nil
	}
	var cases []models.CloudConfigKeyReconciliationCase
	if err := s.db.Where("app_id = ? AND status = ?", appID, models.CloudConfigKeyReconciliationStatusPending).
		Order("config_key ASC").Find(&cases).Error; err != nil {
		return nil, err
	}
	return cases, nil
}

func findPendingCloudConfigReconciliationCase(tx *gorm.DB, appID, key string) (*models.CloudConfigKeyReconciliationCase, error) {
	var reconciliationCase models.CloudConfigKeyReconciliationCase
	if err := tx.Where(cloudConfigReconciliationPredicate, appID, key, models.CloudConfigKeyReconciliationStatusPending).
		First(&reconciliationCase).Error; err != nil {
		return nil, err
	}
	return &reconciliationCase, nil
}

func findCloudConfigReconciliationCandidate(tx *gorm.DB, appID, key, configID, userID string) (*models.CloudConfig, error) {
	var resolved models.CloudConfig
	if err := tx.Where(cloudIDPredicate+" AND app_id = ? AND user_id = ? AND key = ? AND status = ?", configID, appID, userID, key, models.CloudConfigStatusInactive).
		First(&resolved).Error; err != nil {
		return nil, err
	}
	return &resolved, nil
}

func activateCloudConfigReconciliationCandidate(tx *gorm.DB, appID string, resolved *models.CloudConfig, key string) error {
	visibleKey := cloudConfigVisibleKey(key, models.CloudConfigStatusActive)
	if err := ensureCloudConfigVisibleKeyAvailableWithoutReconciliationCheck(tx, appID, visibleKey, resolved.ID); err != nil {
		return err
	}
	if err := tx.Model(resolved).Updates(map[string]interface{}{
		"status":             models.CloudConfigStatusActive,
		"client_visible_key": visibleKey,
		"version":            resolved.Version + 1,
	}).Error; err != nil {
		return normalizeCloudConfigKeyConflict(err)
	}
	return nil
}

func markCloudConfigReconciliationResolved(tx *gorm.DB, appID, key, resolvedID, userID string) error {
	result := tx.Model(&models.CloudConfigKeyReconciliationCase{}).
		Where(cloudConfigReconciliationPredicate, appID, key, models.CloudConfigKeyReconciliationStatusPending).
		Updates(map[string]interface{}{
			"status":              models.CloudConfigKeyReconciliationStatusResolved,
			"resolved_config_id":  resolvedID,
			"resolved_by_user_id": userID,
			"resolved_at":         time.Now(),
		})
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected != 1 {
		return ErrCloudConfigKeyReconciliationRequired
	}
	return nil
}

func resolveCloudConfigKeyReconciliation(tx *gorm.DB, appID, key, configID, userID string) (models.CloudConfig, error) {
	reconciliationCase, err := findPendingCloudConfigReconciliationCase(tx, appID, key)
	if err != nil {
		return models.CloudConfig{}, err
	}
	if !cloudConfigReconciliationCaseContains(reconciliationCase.ConfigIDs, configID) {
		return models.CloudConfig{}, ErrCloudConfigKeyReconciliationRequired
	}

	candidate, err := findCloudConfigReconciliationCandidate(tx, appID, key, configID, userID)
	if err != nil {
		return models.CloudConfig{}, err
	}
	resolved := *candidate
	if err := activateCloudConfigReconciliationCandidate(tx, appID, &resolved, key); err != nil {
		return models.CloudConfig{}, err
	}
	if err := markCloudConfigReconciliationResolved(tx, appID, key, resolved.ID, userID); err != nil {
		return models.CloudConfig{}, err
	}
	if err := tx.First(&resolved, cloudIDPredicate, resolved.ID).Error; err != nil {
		return models.CloudConfig{}, err
	}
	return resolved, nil
}

// ResolveCloudConfigKeyReconciliation explicitly enables one quarantined legacy candidate.
func (s *CloudManagementService) ResolveCloudConfigKeyReconciliation(appID, key, configID, userID string) (*models.CloudConfig, error) {
	var resolved models.CloudConfig
	if err := s.db.Transaction(func(tx *gorm.DB) error {
		candidate, err := resolveCloudConfigKeyReconciliation(tx, appID, key, configID, userID)
		if err != nil {
			return err
		}
		resolved = candidate
		return nil
	}); err != nil {
		return nil, err
	}
	core.InvalidateCloudConfigs(appID)
	return &resolved, nil
}

// ListActiveClientCloudConfigs 查询客户端可用云配置。
func (s *CloudManagementService) ListActiveClientCloudConfigs(appID, key string) ([]models.CloudConfig, error) {
	query := s.db.Where("app_id = ? AND client_visible_key IS NOT NULL", appID)
	if key != "" {
		query = query.Where(clause.Eq{Column: clause.Column{Name: "client_visible_key"}, Value: key})
	}

	var configs []models.CloudConfig
	if err := query.Order("client_visible_key ASC, id ASC").Find(&configs).Error; err != nil {
		return nil, err
	}
	for index := range configs {
		if err := validateStoredCloudConfig(&configs[index]); err != nil {
			return nil, err
		}
	}
	return configs, nil
}

// GetActiveClientCloudConfigByKey 查询客户端可用单个云配置。
func (s *CloudManagementService) GetActiveClientCloudConfigByKey(appID, key string) (*models.CloudConfig, error) {
	var cfg models.CloudConfig
	if err := s.db.Where(cloudAppIDPredicate, appID).
		Where(clause.Eq{Column: clause.Column{Name: "client_visible_key"}, Value: key}).
		Order(cloudIDSortOrder).
		First(&cfg).Error; err != nil {
		return nil, err
	}
	if err := validateStoredCloudConfig(&cfg); err != nil {
		return nil, err
	}
	return &cfg, nil
}

func cloudConfigVisibleKey(key, status string) *string {
	if status != models.CloudConfigStatusActive {
		return nil
	}
	visibleKey := key
	return &visibleKey
}

func ensureCloudConfigVisibleKeyAvailable(db *gorm.DB, appID string, visibleKey *string, excludedID string) error {
	if visibleKey == nil {
		return nil
	}
	if err := ensureCloudConfigKeyHasNoPendingReconciliation(db, appID, *visibleKey); err != nil {
		return err
	}
	return ensureCloudConfigVisibleKeyAvailableWithoutReconciliationCheck(db, appID, visibleKey, excludedID)
}

func ensureCloudConfigVisibleKeyAvailableWithoutReconciliationCheck(db *gorm.DB, appID string, visibleKey *string, excludedID string) error {
	if visibleKey == nil {
		return nil
	}
	query := db.Where("app_id = ? AND client_visible_key = ?", appID, *visibleKey)
	if excludedID != "" {
		query = query.Where("id <> ?", excludedID)
	}
	var existing models.CloudConfig
	err := query.First(&existing).Error
	if err == nil {
		return ErrCloudConfigKeyConflict
	}
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil
	}
	return err
}

func ensureCloudConfigKeyHasNoPendingReconciliation(db *gorm.DB, appID, key string) error {
	if !db.Migrator().HasTable(&models.CloudConfigKeyReconciliationCase{}) {
		return nil
	}
	var reconciliationCase models.CloudConfigKeyReconciliationCase
	err := db.Where(cloudConfigReconciliationPredicate, appID, key, models.CloudConfigKeyReconciliationStatusPending).
		First(&reconciliationCase).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	return ErrCloudConfigKeyReconciliationRequired
}

func ensureCloudConfigIsNotPendingReconciliationCandidate(db *gorm.DB, appID, key, configID string) error {
	if !db.Migrator().HasTable(&models.CloudConfigKeyReconciliationCase{}) {
		return nil
	}
	var reconciliationCase models.CloudConfigKeyReconciliationCase
	err := db.Where(cloudConfigReconciliationPredicate, appID, key, models.CloudConfigKeyReconciliationStatusPending).
		First(&reconciliationCase).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	if cloudConfigReconciliationCaseContains(reconciliationCase.ConfigIDs, configID) {
		return ErrCloudConfigKeyReconciliationRequired
	}
	return nil
}

func cloudConfigReconciliationCaseContains(configIDs, configID string) bool {
	for _, candidateID := range strings.Split(configIDs, ",") {
		if strings.TrimSpace(candidateID) == configID {
			return true
		}
	}
	return false
}

func normalizeCloudConfigKeyConflict(err error) error {
	if err == nil || errors.Is(err, gorm.ErrDuplicatedKey) {
		return ErrCloudConfigKeyConflict
	}
	message := strings.ToLower(err.Error())
	if strings.Contains(message, "idx_cloud_configs_app_visible_key") ||
		strings.Contains(message, "cloud_configs.app_id, cloud_configs.client_visible_key") ||
		strings.Contains(message, "unique constraint failed: cloud_configs.app_id, cloud_configs.client_visible_key") {
		return ErrCloudConfigKeyConflict
	}
	return err
}

// ListCloudFunctions 查询云函数列表。
func (s *CloudManagementService) ListCloudFunctions(userID string, filters CloudFunctionFilters, page, pageSize int) (*CloudFunctionListResult, error) {
	page, pageSize = normalizeCloudPage(page, pageSize)
	query := s.applyCloudFunctionFilters(s.db.Model(&models.CloudFunction{}).Where("user_id = ?", userID), filters)

	var total int64
	if err := query.Count(&total).Error; err != nil {
		return nil, err
	}

	var items []models.CloudFunction
	if err := query.Order("name ASC").
		Offset((page - 1) * pageSize).
		Limit(pageSize).
		Find(&items).Error; err != nil {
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
	if err := s.db.Where("id = ? AND user_id = ?", id, userID).First(&item).Error; err != nil {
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

// ListCloudPushes 查询云推送列表。
func (s *CloudManagementService) ListCloudPushes(userID string, filters CloudPushFilters, page, pageSize int) (*CloudPushListResult, error) {
	page, pageSize = normalizeCloudPage(page, pageSize)
	query := s.applyCloudPushFilters(s.db.Model(&models.CloudPush{}).Where("user_id = ?", userID), filters)

	var total int64
	if err := query.Count(&total).Error; err != nil {
		return nil, err
	}

	var items []models.CloudPush
	if err := query.Order("created_at DESC").
		Offset((page - 1) * pageSize).
		Limit(pageSize).
		Find(&items).Error; err != nil {
		return nil, err
	}

	return &CloudPushListResult{Total: total, Items: items}, nil
}

// GetCloudPushStats 获取云推送统计。
func (s *CloudManagementService) GetCloudPushStats(userID, appID string) (*CloudPushStats, error) {
	query := s.db.Model(&models.CloudPush{}).Where("user_id = ?", userID)
	if appID != "" {
		query = query.Where(cloudAppIDPredicate, appID)
	}

	stats := &CloudPushStats{}
	if err := query.Count(&stats.Total).Error; err != nil {
		return nil, err
	}
	if err := query.Session(&gorm.Session{}).Where("status = ?", models.CloudPushStatusPending).Count(&stats.Pending).Error; err != nil {
		return nil, err
	}
	if err := query.Session(&gorm.Session{}).Where("status = ?", models.CloudPushStatusSent).Count(&stats.Sent).Error; err != nil {
		return nil, err
	}
	if err := query.Session(&gorm.Session{}).Where("status = ?", models.CloudPushStatusCancelled).Count(&stats.Cancelled).Error; err != nil {
		return nil, err
	}
	return stats, nil
}

// GetCloudPushForUser 读取管理员名下云推送。
func (s *CloudManagementService) GetCloudPushForUser(id, userID string) (*models.CloudPush, error) {
	var item models.CloudPush
	if err := s.db.Where("id = ? AND user_id = ?", id, userID).First(&item).Error; err != nil {
		return nil, err
	}
	return &item, nil
}

// CreateCloudPush 创建云推送。
func (s *CloudManagementService) CreateCloudPush(item *models.CloudPush) error {
	if err := ValidateCloudPushTarget(item); err != nil {
		return err
	}
	return s.db.Create(item).Error
}

// CancelCloudPush 取消云推送。
func (s *CloudManagementService) CancelCloudPush(item *models.CloudPush) error {
	result := s.db.Model(&models.CloudPush{}).
		Where("id = ? AND user_id = ? AND status = ?", item.ID, item.UserID, models.CloudPushStatusPending).
		Update("status", models.CloudPushStatusCancelled)
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		return ErrCloudPushStatusInvalid
	}
	item.Status = models.CloudPushStatusCancelled
	return nil
}

// DeleteCloudPush 删除云推送。
func (s *CloudManagementService) DeleteCloudPush(item *models.CloudPush) error {
	result := s.db.Where(cloudItemOwnershipPredicate, item.ID, item.AppID, item.UserID).Delete(&models.CloudPush{})
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected != 1 {
		return gorm.ErrRecordNotFound
	}
	return nil
}

// RetryCloudPush 将失败或取消的云推送重置为待发送。
func (s *CloudManagementService) RetryCloudPush(item *models.CloudPush) error {
	if item == nil {
		return ErrCloudPushStatusInvalid
	}
	if err := ValidateCloudPushTarget(item); err != nil {
		return err
	}
	result := s.db.Model(&models.CloudPush{}).
		Where("id = ? AND user_id = ? AND status IN ?", item.ID, item.UserID, []string{models.CloudPushStatusFailed, models.CloudPushStatusCancelled}).
		Updates(map[string]interface{}{
			"status":         models.CloudPushStatusPending,
			"failure_reason": "",
		})
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected != 1 {
		return ErrCloudPushStatusInvalid
	}
	item.Status = models.CloudPushStatusPending
	item.FailureReason = ""
	return nil
}

// ListCloudStorageFiles 查询云存储文件列表。
func (s *CloudManagementService) ListCloudStorageFiles(userID string, filters CloudStorageFilters, page, pageSize int) (*CloudStorageListResult, error) {
	page, pageSize = normalizeCloudPage(page, pageSize)
	query := s.applyCloudStorageFilters(s.db.Model(&models.CloudStorage{}).Where("user_id = ?", userID), filters)

	var total int64
	if err := query.Count(&total).Error; err != nil {
		return nil, err
	}

	var items []models.CloudStorage
	if err := query.Order("created_at DESC").
		Offset((page - 1) * pageSize).
		Limit(pageSize).
		Find(&items).Error; err != nil {
		return nil, err
	}

	return &CloudStorageListResult{Total: total, Items: items}, nil
}

// GetCloudStorageStats 获取云存储统计。
func (s *CloudManagementService) GetCloudStorageStats(userID, appID string) (*CloudStorageStats, error) {
	query := s.db.Model(&models.CloudStorage{}).Where("user_id = ?", userID)
	if appID != "" {
		query = query.Where(cloudAppIDPredicate, appID)
	}

	stats := &CloudStorageStats{}
	if err := query.Count(&stats.TotalCount).Error; err != nil {
		return nil, err
	}
	if err := query.Select("COALESCE(SUM(size), 0)").Scan(&stats.TotalSize).Error; err != nil {
		return nil, err
	}
	return stats, nil
}

// GetCloudStorageFileForUser 读取管理员名下云存储文件。
func (s *CloudManagementService) GetCloudStorageFileForUser(id, userID string) (*models.CloudStorage, error) {
	var item models.CloudStorage
	if err := s.db.Where("id = ? AND user_id = ?", id, userID).First(&item).Error; err != nil {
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
	if err := s.db.Unscoped().Where("id = ? AND user_id = ?", id, userID).First(&item).Error; err != nil {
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

func (s *CloudManagementService) countCloudStatusStats(query *gorm.DB, userID, appID string) (*CloudStatusStats, error) {
	query = query.Where("user_id = ?", userID)
	if appID != "" {
		query = query.Where(cloudAppIDPredicate, appID)
	}

	stats := &CloudStatusStats{}
	if err := query.Count(&stats.Total).Error; err != nil {
		return nil, err
	}
	if err := query.Session(&gorm.Session{}).Where("status = ?", "active").Count(&stats.Active).Error; err != nil {
		return nil, err
	}
	if err := query.Session(&gorm.Session{}).Where("status = ?", "inactive").Count(&stats.Inactive).Error; err != nil {
		return nil, err
	}
	return stats, nil
}

func (s *CloudManagementService) applyCloudConfigFilters(query *gorm.DB, filters CloudConfigFilters) *gorm.DB {
	if filters.AppID != "" {
		query = query.Where(cloudAppIDPredicate, filters.AppID)
	}
	if filters.Status != "" && filters.Status != "all" {
		query = query.Where("status = ?", filters.Status)
	}
	if filters.Keyword != "" {
		keyword := kit.SanitizeSearchKeyword(filters.Keyword)
		if keyword != "" {
			query = query.Where("key LIKE ? OR description LIKE ?", "%"+keyword+"%", "%"+keyword+"%")
		}
	}
	return query
}

func (s *CloudManagementService) applyCloudFunctionFilters(query *gorm.DB, filters CloudFunctionFilters) *gorm.DB {
	if filters.AppID != "" {
		query = query.Where(cloudAppIDPredicate, filters.AppID)
	}
	if filters.Status != "" && filters.Status != "all" {
		query = query.Where("status = ?", filters.Status)
	}
	return query
}

func (s *CloudManagementService) applyCloudPushFilters(query *gorm.DB, filters CloudPushFilters) *gorm.DB {
	if filters.AppID != "" {
		query = query.Where(cloudAppIDPredicate, filters.AppID)
	}
	if filters.Status != "" && filters.Status != "all" {
		query = query.Where("status = ?", filters.Status)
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
