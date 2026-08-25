/******************************************************************************
 *  File: internal/services/cloud_management_service_test.go
 *  Description: Unit tests for cloud_management_service module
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
	"sync"
	"testing"
	"time"

	"hexlm/database/core"
	"hexlm/database/models"

	"github.com/glebarez/sqlite"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func setupCloudManagementServiceTestDB(t *testing.T) *gorm.DB {
	t.Helper()

	db, err := gorm.Open(sqlite.Open("file:"+t.Name()+"-"+uuid.NewString()+"?mode=memory&cache=shared"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(
		&models.CloudConfig{},
		&models.CloudConfigKeyReconciliationCase{},
		&models.CloudFunction{},
		&models.CloudFunctionTriggerReconciliationCase{},
		&models.CloudPush{},
		&models.CloudStorage{},
	))
	return db
}

func TestCloudManagementServiceCloudConfigListStatsCRUDAndClientReads(t *testing.T) {
	db := setupCloudManagementServiceTestDB(t)
	service := NewCloudManagementService(db)

	configs := []models.CloudConfig{
		{ID: "cfg-a", UserID: "owner-1", AppID: "app-1", Key: "alpha", Value: "1", Type: "number", Description: "first keyword", Status: "active", Version: 1},
		{ID: "cfg-b", UserID: "owner-1", AppID: "app-1", Key: "beta", Value: "true", Type: "boolean", Description: "second", Status: "inactive", Version: 1},
		{ID: "cfg-c", UserID: "owner-1", AppID: "app-2", Key: "gamma", Value: "text", Type: "string", Description: "keyword", Status: "active", Version: 1},
		{ID: "cfg-other", UserID: "owner-2", AppID: "app-1", Key: "delta", Value: "x", Type: "string", Status: "active", Version: 1},
	}
	require.NoError(t, db.Create(&configs).Error)

	result, err := service.ListCloudConfigs("owner-1", CloudConfigFilters{AppID: "app-1", Status: "all", Keyword: "key"}, 1, 10)
	require.NoError(t, err)
	require.Equal(t, int64(1), result.Total)
	require.Len(t, result.Items, 1)
	require.Equal(t, "cfg-a", result.Items[0].ID)

	all, err := service.ListCloudConfigs("owner-1", CloudConfigFilters{}, 1, 10)
	require.NoError(t, err)
	require.Equal(t, []string{"alpha", "beta", "gamma"}, []string{all.Items[0].Key, all.Items[1].Key, all.Items[2].Key})

	stats, err := service.GetCloudConfigStats("owner-1", "app-1")
	require.NoError(t, err)
	require.Equal(t, int64(2), stats.Total)
	require.Equal(t, int64(1), stats.Active)
	require.Equal(t, int64(1), stats.Inactive)

	created := &models.CloudConfig{ID: "cfg-created", UserID: "owner-1", AppID: "app-1", Key: "created", Status: "active", Version: 1}
	require.NoError(t, service.CreateCloudConfig(created))
	stored, err := service.GetCloudConfigForUser("cfg-created", "owner-1")
	require.NoError(t, err)
	updated, err := service.UpdateCloudConfig(stored, map[string]interface{}{"value": "updated"})
	require.NoError(t, err)
	require.Equal(t, "updated", updated.Value)
	require.Equal(t, 2, updated.Version)

	clientConfigs, err := service.ListActiveClientCloudConfigs("app-1", "")
	require.NoError(t, err)
	require.Len(t, clientConfigs, 3)
	keyConfig, err := service.GetActiveClientCloudConfigByKey("app-1", "created")
	require.NoError(t, err)
	require.Equal(t, "updated", keyConfig.Value)

	require.NoError(t, service.DeleteCloudConfig(updated))
	_, err = service.GetCloudConfigForUser("cfg-created", "owner-1")
	require.Error(t, err)
}

func TestCloudManagementServiceCloudConfigUpdatesKeepClientVisibilitySynchronized(t *testing.T) {
	db := setupCloudManagementServiceTestDB(t)
	service := NewCloudManagementService(db)

	configItem := &models.CloudConfig{
		ID: "config-visibility-sync", UserID: "owner-1", AppID: "app-1",
		Key: "initial_key", Value: "initial", Status: models.CloudConfigStatusActive, Version: 1,
	}
	require.NoError(t, service.CreateCloudConfig(configItem))
	require.NotNil(t, configItem.ClientVisibleKey)
	require.Equal(t, "initial_key", *configItem.ClientVisibleKey)

	updated, err := service.UpdateCloudConfig(configItem, map[string]interface{}{"status": models.CloudConfigStatusInactive})
	require.NoError(t, err)
	require.Nil(t, updated.ClientVisibleKey)
	_, err = service.GetActiveClientCloudConfigByKey("app-1", "initial_key")
	require.ErrorIs(t, err, gorm.ErrRecordNotFound)

	updated, err = service.UpdateCloudConfig(updated, map[string]interface{}{"status": models.CloudConfigStatusActive})
	require.NoError(t, err)
	require.NotNil(t, updated.ClientVisibleKey)
	require.Equal(t, "initial_key", *updated.ClientVisibleKey)

	updated, err = service.UpdateCloudConfig(updated, map[string]interface{}{"key": "rotated_key"})
	require.NoError(t, err)
	require.NotNil(t, updated.ClientVisibleKey)
	require.Equal(t, "rotated_key", *updated.ClientVisibleKey)
	_, err = service.GetActiveClientCloudConfigByKey("app-1", "initial_key")
	require.ErrorIs(t, err, gorm.ErrRecordNotFound)
	visible, err := service.GetActiveClientCloudConfigByKey("app-1", "rotated_key")
	require.NoError(t, err)
	require.Equal(t, updated.ID, visible.ID)

	conflicting := &models.CloudConfig{
		ID: "config-visibility-conflict", UserID: "owner-1", AppID: "app-1",
		Key: "occupied_key", Value: "occupied", Status: models.CloudConfigStatusActive, Version: 1,
	}
	require.NoError(t, service.CreateCloudConfig(conflicting))
	_, err = service.UpdateCloudConfig(updated, map[string]interface{}{"key": "occupied_key"})
	require.ErrorIs(t, err, ErrCloudConfigKeyConflict)

	var stored models.CloudConfig
	require.NoError(t, db.First(&stored, "id = ?", updated.ID).Error)
	require.Equal(t, "rotated_key", stored.Key)
	require.NotNil(t, stored.ClientVisibleKey)
	require.Equal(t, "rotated_key", *stored.ClientVisibleKey)
}

func TestReviewCLD019ClientCloudConfigReadsReturnEntriesBeyondLegacyLimit(t *testing.T) {
	db := setupCloudManagementServiceTestDB(t)
	service := NewCloudManagementService(db)

	items := make([]models.CloudConfig, 0, 1001)
	for i := 0; i < 1001; i++ {
		items = append(items, models.CloudConfig{
			ID:      fmt.Sprintf("cfg-large-%04d", i),
			UserID:  "owner-1",
			AppID:   "app-large",
			Key:     fmt.Sprintf("key-%04d", i),
			Value:   fmt.Sprintf("value-%04d", i),
			Type:    "string",
			Status:  models.CloudConfigStatusActive,
			Version: 1,
		})
	}
	require.NoError(t, db.CreateInBatches(&items, 250).Error)

	configs, err := service.ListActiveClientCloudConfigs("app-large", "")
	require.NoError(t, err)
	require.Len(t, configs, 1001)
	require.Equal(t, "key-0000", configs[0].Key)
	require.Equal(t, "key-1000", configs[len(configs)-1].Key)
}

func TestCloudManagementServiceCloudConfigRejectsDuplicateVisibleKey(t *testing.T) {
	db := setupCloudManagementServiceTestDB(t)
	service := NewCloudManagementService(db)

	first := &models.CloudConfig{ID: "config-visible-first", UserID: "owner-1", AppID: "app-1", Key: "feature_flag", Value: "enabled", Status: models.CloudConfigStatusActive, Version: 1}
	require.NoError(t, service.CreateCloudConfig(first))

	duplicate := &models.CloudConfig{ID: "config-visible-duplicate", UserID: "owner-1", AppID: "app-1", Key: "feature_flag", Value: "disabled", Status: models.CloudConfigStatusActive, Version: 1}
	err := service.CreateCloudConfig(duplicate)
	require.ErrorIs(t, err, ErrCloudConfigKeyConflict)

	var stored []models.CloudConfig
	require.NoError(t, db.Where("app_id = ? AND key = ?", first.AppID, first.Key).Find(&stored).Error)
	require.Len(t, stored, 1)
	require.Equal(t, first.Value, stored[0].Value)
}

func TestReviewCLD020CloudConfigWritesRejectUnsupportedTypesStatusesAndValues(t *testing.T) {
	db := setupCloudManagementServiceTestDB(t)
	service := NewCloudManagementService(db)

	invalid := []models.CloudConfig{
		{ID: "cfg-invalid-type", UserID: "owner-1", AppID: "app-1", Key: "invalid-type", Type: "lua", Status: models.CloudConfigStatusActive, Value: "value"},
		{ID: "cfg-invalid-status", UserID: "owner-1", AppID: "app-1", Key: "invalid-status", Type: "string", Status: "enabled", Value: "value"},
		{ID: "cfg-invalid-number", UserID: "owner-1", AppID: "app-1", Key: "invalid-number", Type: "number", Status: models.CloudConfigStatusActive, Value: "abc"},
		{ID: "cfg-invalid-boolean", UserID: "owner-1", AppID: "app-1", Key: "invalid-boolean", Type: "boolean", Status: models.CloudConfigStatusActive, Value: "maybe"},
		{ID: "cfg-invalid-json", UserID: "owner-1", AppID: "app-1", Key: "invalid-json", Type: "json", Status: models.CloudConfigStatusActive, Value: `{"missing":`},
	}
	for _, item := range invalid {
		require.Error(t, service.CreateCloudConfig(&item), item.ID)
	}

	validBoolean := &models.CloudConfig{ID: "cfg-valid-boolean", UserID: "owner-1", AppID: "app-1", Key: "valid-boolean", Type: "boolean", Status: models.CloudConfigStatusActive, Value: "YES"}
	require.NoError(t, service.CreateCloudConfig(validBoolean))
	var stored models.CloudConfig
	require.NoError(t, db.First(&stored, "id = ?", validBoolean.ID).Error)
	require.Equal(t, "true", stored.Value)

	_, err := service.UpdateCloudConfig(&stored, map[string]interface{}{"value": "not-a-boolean"})
	require.Error(t, err)
	require.NoError(t, db.First(&stored, "id = ?", validBoolean.ID).Error)
	require.Equal(t, "true", stored.Value)
}

func TestReviewCLD020ClientCloudConfigReadsRejectLegacyMalformedValues(t *testing.T) {
	db := setupCloudManagementServiceTestDB(t)
	service := NewCloudManagementService(db)
	visibleKey := "legacy-invalid"
	legacy := &models.CloudConfig{ID: "cfg-legacy-invalid", UserID: "owner-1", AppID: "app-1", Key: visibleKey, ClientVisibleKey: &visibleKey, Type: "number", Status: models.CloudConfigStatusActive, Value: "abc"}
	require.NoError(t, db.Session(&gorm.Session{SkipHooks: true}).Create(legacy).Error)

	_, err := service.ListActiveClientCloudConfigs("app-1", "")
	require.Error(t, err)
	_, err = service.GetActiveClientCloudConfigByKey("app-1", "legacy-invalid")
	require.Error(t, err)
}

func TestReviewCLD021CloudConfigUpdatesRejectStaleVersion(t *testing.T) {
	db := setupCloudManagementServiceTestDB(t)
	service := NewCloudManagementService(db)
	original := &models.CloudConfig{ID: "cfg-concurrent", UserID: "owner-1", AppID: "app-1", Key: "concurrent", Value: "initial", Type: "string", Status: models.CloudConfigStatusActive, Version: 1}
	require.NoError(t, service.CreateCloudConfig(original))

	var first, second models.CloudConfig
	require.NoError(t, db.First(&first, "id = ?", original.ID).Error)
	require.NoError(t, db.First(&second, "id = ?", original.ID).Error)
	_, err := service.UpdateCloudConfig(&first, map[string]interface{}{"value": "first"})
	require.NoError(t, err)

	_, err = service.UpdateCloudConfig(&second, map[string]interface{}{"value": "second"})
	require.Error(t, err)
	require.EqualError(t, err, "cloud config version conflict")

	var stored models.CloudConfig
	require.NoError(t, db.First(&stored, "id = ?", original.ID).Error)
	require.Equal(t, "first", stored.Value)
	require.Equal(t, 2, stored.Version)
}

func TestCloudManagementServiceCloudConfigRejectsDuplicateRenameAndActivation(t *testing.T) {
	db := setupCloudManagementServiceTestDB(t)
	service := NewCloudManagementService(db)

	active := &models.CloudConfig{ID: "config-active", UserID: "owner-1", AppID: "app-1", Key: "feature_flag", Status: models.CloudConfigStatusActive, Version: 1}
	otherActive := &models.CloudConfig{ID: "config-other-active", UserID: "owner-1", AppID: "app-1", Key: "other_flag", Status: models.CloudConfigStatusActive, Version: 1}
	inactive := &models.CloudConfig{ID: "config-inactive", UserID: "owner-1", AppID: "app-1", Key: "feature_flag", Status: models.CloudConfigStatusInactive, Version: 1}
	require.NoError(t, service.CreateCloudConfig(active))
	require.NoError(t, service.CreateCloudConfig(otherActive))
	require.NoError(t, service.CreateCloudConfig(inactive))

	_, err := service.UpdateCloudConfig(otherActive, map[string]interface{}{"key": "feature_flag"})
	require.ErrorIs(t, err, ErrCloudConfigKeyConflict)
	_, err = service.UpdateCloudConfig(inactive, map[string]interface{}{"status": models.CloudConfigStatusActive})
	require.ErrorIs(t, err, ErrCloudConfigKeyConflict)

	var stored models.CloudConfig
	require.NoError(t, db.First(&stored, "id = ?", otherActive.ID).Error)
	require.Equal(t, "other_flag", stored.Key)
	stored = models.CloudConfig{}
	require.NoError(t, db.First(&stored, "id = ?", inactive.ID).Error)
	require.Equal(t, models.CloudConfigStatusInactive, stored.Status)
}

func TestCloudManagementServiceCloudConfigInvalidatesCacheOnlyAfterSuccess(t *testing.T) {
	db := setupCloudManagementServiceTestDB(t)
	service := NewCloudManagementService(db)
	oldCache := core.Cache
	cache := &cloudConfigCacheRecorder{}
	core.Cache = cache
	t.Cleanup(func() { core.Cache = oldCache })

	first := &models.CloudConfig{ID: "config-cache-first", UserID: "owner-1", AppID: "app-1", Key: "feature_flag", Status: models.CloudConfigStatusActive, Version: 1}
	require.NoError(t, service.CreateCloudConfig(first))
	require.Equal(t, []string{core.CloudConfigCachePrefix + "app-1"}, cache.deleted)

	cache.deleted = nil
	duplicate := &models.CloudConfig{ID: "config-cache-duplicate", UserID: "owner-1", AppID: "app-1", Key: "feature_flag", Status: models.CloudConfigStatusActive, Version: 1}
	require.ErrorIs(t, service.CreateCloudConfig(duplicate), ErrCloudConfigKeyConflict)
	require.Empty(t, cache.deleted)
}

func TestCloudManagementServiceCloudConfigReusesKeyAfterDeactivateAndDelete(t *testing.T) {
	db := setupCloudManagementServiceTestDB(t)
	service := NewCloudManagementService(db)

	first := &models.CloudConfig{ID: "config-reuse-first", UserID: "owner-1", AppID: "app-1", Key: "feature_flag", Status: models.CloudConfigStatusActive, Version: 1}
	second := &models.CloudConfig{ID: "config-reuse-second", UserID: "owner-1", AppID: "app-1", Key: "feature_flag", Status: models.CloudConfigStatusInactive, Version: 1}
	require.NoError(t, service.CreateCloudConfig(first))
	require.NoError(t, service.CreateCloudConfig(second))

	_, err := service.UpdateCloudConfig(first, map[string]interface{}{"status": models.CloudConfigStatusInactive})
	require.NoError(t, err)
	updatedSecond, err := service.UpdateCloudConfig(second, map[string]interface{}{"status": models.CloudConfigStatusActive})
	require.NoError(t, err)

	visible, err := service.GetActiveClientCloudConfigByKey("app-1", "feature_flag")
	require.NoError(t, err)
	require.Equal(t, updatedSecond.ID, visible.ID)

	require.NoError(t, service.DeleteCloudConfig(updatedSecond))
	third := &models.CloudConfig{ID: "config-reuse-third", UserID: "owner-1", AppID: "app-1", Key: "feature_flag", Status: models.CloudConfigStatusActive, Version: 1}
	require.NoError(t, service.CreateCloudConfig(third))
}

func TestCloudManagementServiceCloudConfigReconciliationSelectsOnlyExplicitCandidate(t *testing.T) {
	db := setupCloudManagementServiceTestDB(t)
	service := NewCloudManagementService(db)

	first := &models.CloudConfig{ID: "config-reconciliation-first", UserID: "owner-1", AppID: "app-1", Key: "feature_flag", Value: "first", Status: models.CloudConfigStatusInactive, Version: 1}
	second := &models.CloudConfig{ID: "config-reconciliation-second", UserID: "owner-1", AppID: "app-1", Key: "feature_flag", Value: "second", Status: models.CloudConfigStatusInactive, Version: 1}
	require.NoError(t, db.Create([]*models.CloudConfig{first, second}).Error)
	require.NoError(t, db.Create(&models.CloudConfigKeyReconciliationCase{
		AppID: "app-1", Key: "feature_flag", ConfigIDs: first.ID + "," + second.ID,
		Status: models.CloudConfigKeyReconciliationStatusPending,
	}).Error)

	cases, err := service.ListCloudConfigKeyReconciliationCases("app-1")
	require.NoError(t, err)
	require.Len(t, cases, 1)
	require.Equal(t, "feature_flag", cases[0].Key)

	_, err = service.UpdateCloudConfig(first, map[string]interface{}{"status": models.CloudConfigStatusActive})
	require.ErrorIs(t, err, ErrCloudConfigKeyReconciliationRequired)

	resolved, err := service.ResolveCloudConfigKeyReconciliation("app-1", "feature_flag", second.ID, "owner-1")
	require.NoError(t, err)
	require.Equal(t, second.ID, resolved.ID)
	require.Equal(t, models.CloudConfigStatusActive, resolved.Status)
	require.NotNil(t, resolved.ClientVisibleKey)
	require.Equal(t, "feature_flag", *resolved.ClientVisibleKey)

	var reconciliationCase models.CloudConfigKeyReconciliationCase
	require.NoError(t, db.Where("app_id = ? AND config_key = ?", "app-1", "feature_flag").First(&reconciliationCase).Error)
	require.Equal(t, models.CloudConfigKeyReconciliationStatusResolved, reconciliationCase.Status)
	require.Equal(t, second.ID, *reconciliationCase.ResolvedConfigID)
	require.Equal(t, "owner-1", *reconciliationCase.ResolvedByUserID)
	require.NotNil(t, reconciliationCase.ResolvedAt)

	visible, err := service.GetActiveClientCloudConfigByKey("app-1", "feature_flag")
	require.NoError(t, err)
	require.Equal(t, second.ID, visible.ID)
}

type cloudConfigCacheRecorder struct {
	deleted []string
}

func (c *cloudConfigCacheRecorder) Get(string) (string, error) {
	return "", errors.New("cache miss")
}

func (c *cloudConfigCacheRecorder) Set(string, string, time.Duration) error {
	return nil
}

func (c *cloudConfigCacheRecorder) Delete(key string) error {
	c.deleted = append(c.deleted, key)
	return nil
}

func TestCloudManagementServiceCloudFunctionListStatsCRUDRunAndStatus(t *testing.T) {
	db := setupCloudManagementServiceTestDB(t)
	service := NewCloudManagementService(db)
	now := time.Date(2026, 5, 15, 10, 0, 0, 0, time.UTC)

	functions := []models.CloudFunction{
		{ID: "fn-b", UserID: "owner-1", AppID: "app-1", Name: "beta", Status: "active", InvokeCount: 2, AvgDuration: 10},
		{ID: "fn-a", UserID: "owner-1", AppID: "app-1", Name: "alpha", Status: "inactive"},
		{ID: "fn-c", UserID: "owner-1", AppID: "app-2", Name: "gamma", Status: "active"},
		{ID: "fn-other", UserID: "owner-2", AppID: "app-1", Name: "delta", Status: "active"},
	}
	require.NoError(t, db.Create(&functions).Error)

	result, err := service.ListCloudFunctions("owner-1", CloudFunctionFilters{AppID: "app-1"}, 1, 10)
	require.NoError(t, err)
	require.Equal(t, int64(2), result.Total)
	require.Equal(t, []string{"alpha", "beta"}, []string{result.Items[0].Name, result.Items[1].Name})

	stats, err := service.GetCloudFunctionStats("owner-1", "app-1")
	require.NoError(t, err)
	require.Equal(t, int64(2), stats.Total)
	require.Equal(t, int64(1), stats.Active)
	require.Equal(t, int64(1), stats.Inactive)

	created := &models.CloudFunction{ID: "fn-created", UserID: "owner-1", AppID: "app-1", Name: "created", Status: "active", Runtime: "javascript"}
	require.NoError(t, service.CreateCloudFunction(created))
	stored, err := service.GetCloudFunctionForUser("fn-created", "owner-1")
	require.NoError(t, err)
	updated, err := service.UpdateCloudFunction(stored, map[string]interface{}{"description": "updated"})
	require.NoError(t, err)
	require.Equal(t, "updated", updated.Description)

	runTarget, err := service.GetCloudFunctionForUser("fn-b", "owner-1")
	require.NoError(t, err)
	require.NoError(t, service.RecordCloudFunctionRun(runTarget, 40, now))
	runTarget, err = service.GetCloudFunctionForUser("fn-b", "owner-1")
	require.NoError(t, err)
	require.Equal(t, 3, runTarget.InvokeCount)
	require.NotNil(t, runTarget.LastInvokedAt)
	require.True(t, runTarget.LastInvokedAt.Equal(now))
	require.InDelta(t, 20, runTarget.AvgDuration, 0.001)

	require.NoError(t, service.UpdateCloudFunctionStatus(runTarget, "inactive"))
	runTarget, err = service.GetCloudFunctionForUser("fn-b", "owner-1")
	require.NoError(t, err)
	require.Equal(t, "inactive", runTarget.Status)

	require.NoError(t, service.DeleteCloudFunction(updated))
	_, err = service.GetCloudFunctionForUser("fn-created", "owner-1")
	require.Error(t, err)
}

func TestCloudManagementServiceRejectsUnimplementedCloudFunctionTriggers(t *testing.T) {
	db := setupCloudManagementServiceTestDB(t)
	service := NewCloudManagementService(db)

	unsupported := &models.CloudFunction{
		ID:          "fn-unsupported-trigger",
		UserID:      "owner-1",
		AppID:       "app-1",
		Name:        "unsupported-trigger",
		Runtime:     "javascript",
		TriggerType: "schedule",
		Status:      models.CloudFunctionStatusActive,
	}
	require.Error(t, service.CreateCloudFunction(unsupported))

	manual := &models.CloudFunction{
		ID:          "fn-manual-trigger",
		UserID:      "owner-1",
		AppID:       "app-1",
		Name:        "manual-trigger",
		Runtime:     "javascript",
		TriggerType: "manual",
		Status:      models.CloudFunctionStatusActive,
	}
	require.NoError(t, service.CreateCloudFunction(manual))
	_, err := service.UpdateCloudFunction(manual, map[string]interface{}{"trigger_config": `{"topic":"user.created"}`})
	require.Error(t, err)
	var stored models.CloudFunction
	require.NoError(t, db.First(&stored, "id = ?", manual.ID).Error)
	require.Empty(t, stored.TriggerConfig)
}

func TestCloudManagementServiceListsPendingCloudFunctionTriggerReconciliationCasesByOwnerAndApp(t *testing.T) {
	db := setupCloudManagementServiceTestDB(t)
	service := NewCloudManagementService(db)

	now := time.Date(2026, 7, 30, 10, 0, 0, 0, time.UTC)
	cases := []models.CloudFunctionTriggerReconciliationCase{
		{CloudFunctionID: "fn-later", AppID: "app-1", UserID: "owner-1", OriginalTriggerType: "event", OriginalTriggerConfig: `{"topic":"user.created"}`, Reason: "unsupported_trigger_type", Status: models.CloudFunctionTriggerReconciliationStatusPending, CreatedAt: now.Add(time.Minute), UpdatedAt: now.Add(time.Minute)},
		{CloudFunctionID: "fn-first", AppID: "app-1", UserID: "owner-1", OriginalTriggerType: "schedule", OriginalTriggerConfig: `{"cron":"0 * * * *"}`, Reason: "unsupported_trigger_type", Status: models.CloudFunctionTriggerReconciliationStatusPending, CreatedAt: now, UpdatedAt: now},
		{CloudFunctionID: "fn-resolved", AppID: "app-1", UserID: "owner-1", OriginalTriggerType: "http", OriginalTriggerConfig: `{"path":"/run"}`, Reason: "unsupported_trigger_type", Status: models.CloudFunctionTriggerReconciliationStatusResolved, CreatedAt: now.Add(-time.Minute), UpdatedAt: now.Add(-time.Minute)},
		{CloudFunctionID: "fn-other-app", AppID: "app-2", UserID: "owner-1", OriginalTriggerType: "event", OriginalTriggerConfig: `{}`, Reason: "unsupported_trigger_type", Status: models.CloudFunctionTriggerReconciliationStatusPending, CreatedAt: now, UpdatedAt: now},
		{CloudFunctionID: "fn-other-owner", AppID: "app-1", UserID: "owner-2", OriginalTriggerType: "event", OriginalTriggerConfig: `{}`, Reason: "unsupported_trigger_type", Status: models.CloudFunctionTriggerReconciliationStatusPending, CreatedAt: now, UpdatedAt: now},
	}
	require.NoError(t, db.Create(&cases).Error)

	listed, err := service.ListCloudFunctionTriggerReconciliationCases("owner-1", "app-1")
	require.NoError(t, err)
	require.Len(t, listed, 2)
	require.Equal(t, []string{"fn-first", "fn-later"}, []string{listed[0].CloudFunctionID, listed[1].CloudFunctionID})
	require.Equal(t, `{"cron":"0 * * * *"}`, listed[0].OriginalTriggerConfig)
}

func TestCloudManagementServiceResolvesCloudFunctionTriggerReconciliationWhenReenabled(t *testing.T) {
	db := setupCloudManagementServiceTestDB(t)
	service := NewCloudManagementService(db)
	function := &models.CloudFunction{ID: "fn-reenable", UserID: "owner-1", AppID: "app-1", Name: "reenable", Runtime: "javascript", TriggerType: models.CloudFunctionTriggerManual, Status: models.CloudFunctionStatusInactive}
	reconciliationCase := &models.CloudFunctionTriggerReconciliationCase{CloudFunctionID: function.ID, AppID: function.AppID, UserID: function.UserID, OriginalTriggerType: "schedule", OriginalTriggerConfig: `{"cron":"0 * * * *"}`, Reason: "unsupported_trigger_type", Status: models.CloudFunctionTriggerReconciliationStatusPending}
	require.NoError(t, db.Create(function).Error)
	require.NoError(t, db.Create(reconciliationCase).Error)

	require.NoError(t, service.UpdateCloudFunctionStatus(function, models.CloudFunctionStatusActive))
	var stored models.CloudFunctionTriggerReconciliationCase
	require.NoError(t, db.First(&stored, "cloud_function_id = ?", function.ID).Error)
	require.Equal(t, models.CloudFunctionTriggerReconciliationStatusResolved, stored.Status)
}

func TestCloudManagementServiceCreateCloudPushRejectsUnsupportedTarget(t *testing.T) {
	db := setupCloudManagementServiceTestDB(t)
	service := NewCloudManagementService(db)
	push := &models.CloudPush{
		ID:         "push-unsupported-target",
		AppID:      "app-1",
		UserID:     "owner-1",
		Title:      "unsupported target",
		TargetType: "tag",
		Status:     models.CloudPushStatusPending,
	}

	err := service.CreateCloudPush(push)

	require.Error(t, err)
	var count int64
	require.NoError(t, db.Model(&models.CloudPush{}).Count(&count).Error)
	require.Zero(t, count)
}

func TestCloudManagementServiceRetryCloudPushRejectsUnsupportedTarget(t *testing.T) {
	db := setupCloudManagementServiceTestDB(t)
	service := NewCloudManagementService(db)
	push := &models.CloudPush{
		ID:            "push-retry-unsupported-target",
		AppID:         "app-1",
		UserID:        "owner-1",
		Title:         "unsupported target",
		TargetType:    "tag",
		TargetValue:   "vip",
		Status:        models.CloudPushStatusFailed,
		FailureReason: CloudPushFailureReasonUnsupportedTargetType,
	}
	require.NoError(t, db.Create(push).Error)

	err := service.RetryCloudPush(push)

	require.ErrorIs(t, err, ErrCloudPushTargetUnsupported)
	var stored models.CloudPush
	require.NoError(t, db.First(&stored, "id = ?", push.ID).Error)
	require.Equal(t, models.CloudPushStatusFailed, stored.Status)
	require.Equal(t, CloudPushFailureReasonUnsupportedTargetType, stored.FailureReason)
}

func TestCloudManagementServiceRecordCloudFunctionRunUpdatesWeightedAverage(t *testing.T) {
	db := setupCloudManagementServiceTestDB(t)
	service := NewCloudManagementService(db)
	function := &models.CloudFunction{
		ID:          "fn-average-duration",
		UserID:      "owner-1",
		AppID:       "app-1",
		Name:        "average-duration",
		Status:      "active",
		InvokeCount: 2,
		AvgDuration: 10,
	}
	require.NoError(t, db.Create(function).Error)

	require.NoError(t, service.RecordCloudFunctionRun(function, 40, time.Date(2026, 7, 30, 10, 0, 0, 0, time.UTC)))

	var stored models.CloudFunction
	require.NoError(t, db.First(&stored, "id = ?", function.ID).Error)
	require.Equal(t, 3, stored.InvokeCount)
	require.InDelta(t, 20, stored.AvgDuration, 0.001)
}

func TestCloudManagementServiceRecordCloudFunctionRunDoesNotLoseStaleSnapshots(t *testing.T) {
	db := setupCloudManagementServiceTestDB(t)
	service := NewCloudManagementService(db)
	function := &models.CloudFunction{
		ID:          "fn-concurrent-runs",
		UserID:      "owner-1",
		AppID:       "app-1",
		Name:        "concurrent-runs",
		Status:      "active",
		InvokeCount: 2,
		AvgDuration: 10,
	}
	require.NoError(t, db.Create(function).Error)

	firstSnapshot, err := service.GetCloudFunctionForUser(function.ID, function.UserID)
	require.NoError(t, err)
	secondSnapshot, err := service.GetCloudFunctionForUser(function.ID, function.UserID)
	require.NoError(t, err)
	firstRunAt := time.Date(2026, 7, 30, 10, 0, 0, 0, time.UTC)
	secondRunAt := firstRunAt.Add(time.Second)

	require.NoError(t, service.RecordCloudFunctionRun(firstSnapshot, 40, firstRunAt))
	require.NoError(t, service.RecordCloudFunctionRun(secondSnapshot, 80, secondRunAt))

	var stored models.CloudFunction
	require.NoError(t, db.First(&stored, "id = ?", function.ID).Error)
	require.Equal(t, 4, stored.InvokeCount)
	require.InDelta(t, 35, stored.AvgDuration, 0.001)
	require.NotNil(t, stored.LastInvokedAt)
	require.True(t, stored.LastInvokedAt.Equal(secondRunAt))
}

func TestCloudManagementServiceRecordCloudFunctionRunRejectsDeletedFunction(t *testing.T) {
	db := setupCloudManagementServiceTestDB(t)
	service := NewCloudManagementService(db)
	function := &models.CloudFunction{
		ID:      "fn-deleted-before-metrics",
		UserID:  "owner-1",
		AppID:   "app-1",
		Name:    "deleted-before-metrics",
		Status:  "active",
		Runtime: "javascript",
	}
	require.NoError(t, db.Create(function).Error)

	require.NoError(t, db.Delete(&models.CloudFunction{}, "id = ?", function.ID).Error)
	err := service.RecordCloudFunctionRun(function, 40, time.Date(2026, 7, 30, 10, 0, 0, 0, time.UTC))

	require.ErrorIs(t, err, gorm.ErrRecordNotFound)
}

func TestCloudManagementServiceCloudPushListStatsCreateCancelDeleteAndRetry(t *testing.T) {
	db := setupCloudManagementServiceTestDB(t)
	service := NewCloudManagementService(db)
	now := time.Date(2026, 5, 15, 10, 0, 0, 0, time.UTC)

	pushes := []models.CloudPush{
		{ID: "push-old", UserID: "owner-1", AppID: "app-1", Title: "old", TargetType: "all", Status: models.CloudPushStatusPending, CreatedAt: now.Add(-time.Hour)},
		{ID: "push-new", UserID: "owner-1", AppID: "app-1", Title: "new", TargetType: "all", Status: models.CloudPushStatusSent, CreatedAt: now},
		{ID: "push-cancelled", UserID: "owner-1", AppID: "app-1", Title: "cancelled", TargetType: "all", Status: models.CloudPushStatusCancelled, CreatedAt: now.Add(-2 * time.Hour)},
		{ID: "push-failed", UserID: "owner-1", AppID: "app-2", Title: "failed", TargetType: "all", Status: models.CloudPushStatusFailed, CreatedAt: now},
		{ID: "push-other", UserID: "owner-2", AppID: "app-1", Title: "other", TargetType: "all", Status: models.CloudPushStatusPending, CreatedAt: now},
	}
	require.NoError(t, db.Create(&pushes).Error)

	result, err := service.ListCloudPushes("owner-1", CloudPushFilters{AppID: "app-1", Status: "all"}, 1, 10)
	require.NoError(t, err)
	require.Equal(t, int64(3), result.Total)
	require.Equal(t, "push-new", result.Items[0].ID)

	stats, err := service.GetCloudPushStats("owner-1", "app-1")
	require.NoError(t, err)
	require.Equal(t, int64(3), stats.Total)
	require.Equal(t, int64(1), stats.Pending)
	require.Equal(t, int64(1), stats.Sent)
	require.Equal(t, int64(1), stats.Cancelled)

	created := &models.CloudPush{ID: "push-created", UserID: "owner-1", AppID: "app-1", Title: "created", TargetType: "all", Status: models.CloudPushStatusPending}
	require.NoError(t, service.CreateCloudPush(created))
	stored, err := service.GetCloudPushForUser("push-created", "owner-1")
	require.NoError(t, err)
	require.NoError(t, service.CancelCloudPush(stored))
	stored, err = service.GetCloudPushForUser("push-created", "owner-1")
	require.NoError(t, err)
	require.Equal(t, models.CloudPushStatusCancelled, stored.Status)
	require.NoError(t, service.RetryCloudPush(stored))
	stored, err = service.GetCloudPushForUser("push-created", "owner-1")
	require.NoError(t, err)
	require.Equal(t, models.CloudPushStatusPending, stored.Status)
	require.NoError(t, service.DeleteCloudPush(stored))
	_, err = service.GetCloudPushForUser("push-created", "owner-1")
	require.Error(t, err)
}

func TestCloudManagementServiceRetryCloudPushRequiresRetryableState(t *testing.T) {
	db := setupCloudManagementServiceTestDB(t)
	service := NewCloudManagementService(db)
	push := &models.CloudPush{ID: "push-retry-sent", UserID: "owner", AppID: "app", Title: "sent", TargetType: "all", Status: models.CloudPushStatusSent}
	require.NoError(t, db.Create(push).Error)
	require.ErrorIs(t, service.RetryCloudPush(push), ErrCloudPushStatusInvalid)
	require.ErrorIs(t, service.DeleteCloudConfig(nil), ErrCloudConfigValueInvalid)
}

func TestCloudManagementServiceCancelCloudPushDoesNotOverwriteCompletedPush(t *testing.T) {
	db := setupCloudManagementServiceTestDB(t)
	service := NewCloudManagementService(db)

	stalePush := &models.CloudPush{
		ID:         "push-cancel-conflict",
		UserID:     "owner-1",
		AppID:      "app-1",
		Title:      "pending push",
		TargetType: "all",
		Status:     models.CloudPushStatusPending,
	}
	require.NoError(t, db.Create(stalePush).Error)
	require.NoError(t, db.Model(&models.CloudPush{}).
		Where("id = ?", stalePush.ID).
		Update("status", models.CloudPushStatusSent).Error)

	err := service.CancelCloudPush(stalePush)
	require.True(t, errors.Is(err, ErrCloudPushStatusInvalid))

	var stored models.CloudPush
	require.NoError(t, db.First(&stored, "id = ?", stalePush.ID).Error)
	require.Equal(t, models.CloudPushStatusSent, stored.Status)
}

func TestCloudManagementServiceCloudStorageListStatsDeleteUpdatePathCreateAndListByApp(t *testing.T) {
	db := setupCloudManagementServiceTestDB(t)
	service := NewCloudManagementService(db)
	now := time.Date(2026, 5, 15, 10, 0, 0, 0, time.UTC)

	files := []models.CloudStorage{
		{ID: "file-old", UserID: "owner-1", AppID: "app-1", Name: "old.png", Path: "apps/app-1/old.png", Category: "image", Size: 10, CreatedAt: now.Add(-time.Hour)},
		{ID: "file-new", UserID: "owner-1", AppID: "app-1", Name: "new.pdf", Path: "apps/app-1/new.pdf", Category: "document", Size: 30, CreatedAt: now},
		{ID: "file-other-app", UserID: "owner-1", AppID: "app-2", Name: "other.png", Path: "apps/app-2/other.png", Category: "image", Size: 50, CreatedAt: now},
		{ID: "file-other-owner", UserID: "owner-2", AppID: "app-1", Name: "other-owner.png", Path: "apps/app-1/other-owner.png", Category: "image", Size: 70, CreatedAt: now},
	}
	require.NoError(t, db.Create(&files).Error)
	require.NoError(t, db.Create(&models.CloudStorage{
		ID:       "file-a-foreign-path",
		UserID:   "owner-2",
		AppID:    "app-2",
		Name:     "foreign-duplicate.pdf",
		Path:     "apps/app-1/new.pdf",
		Category: "document",
		Size:     1,
	}).Error)

	result, err := service.ListCloudStorageFiles("owner-1", CloudStorageFilters{AppID: "app-1", Category: "all", Keyword: "pdf"}, 1, 10)
	require.NoError(t, err)
	require.Equal(t, int64(1), result.Total)
	require.Equal(t, "file-new", result.Items[0].ID)

	imageResult, err := service.ListCloudStorageFiles("owner-1", CloudStorageFilters{Category: "image"}, 1, 10)
	require.NoError(t, err)
	require.Equal(t, int64(2), imageResult.Total)
	require.Equal(t, "file-other-app", imageResult.Items[0].ID)

	stats, err := service.GetCloudStorageStats("owner-1", "app-1")
	require.NoError(t, err)
	require.Equal(t, int64(2), stats.TotalCount)
	require.Equal(t, int64(40), stats.TotalSize)

	pathItem, err := service.GetCloudStorageByPath("owner-1", "app-1", "apps/app-1/new.pdf")
	require.NoError(t, err)
	require.Equal(t, "file-new", pathItem.ID)
	require.Equal(t, "owner-1", pathItem.UserID)
	require.Equal(t, "app-1", pathItem.AppID)

	created := &models.CloudStorage{ID: "file-created", UserID: "owner-1", AppID: "app-1", Name: "created.txt", Path: "apps/app-1/created.txt", Category: "document", Size: 5}
	require.NoError(t, service.CreateCloudStorageFile(created))
	appFiles, err := service.ListCloudStorageByApp("owner-1", "app-1")
	require.NoError(t, err)
	require.Len(t, appFiles, 3)

	stored, err := service.GetCloudStorageFileForUser("file-created", "owner-1")
	require.NoError(t, err)
	updated, err := service.UpdateCloudStorageFile(stored, map[string]interface{}{"name": "renamed.txt", "category": "other"})
	require.NoError(t, err)
	require.Equal(t, "renamed.txt", updated.Name)
	require.Equal(t, "other", updated.Category)

	require.NoError(t, service.DeleteCloudStorageFile(updated))
	_, err = service.GetCloudStorageFileForUser("file-created", "owner-1")
	require.Error(t, err)
}

func TestCloudManagementServiceDeleteMutationsScopeOwnership(t *testing.T) {
	db := setupCloudManagementServiceTestDB(t)
	service := NewCloudManagementService(db)

	config := &models.CloudConfig{ID: "cfg-owner-boundary", UserID: "owner-1", AppID: "app-1", Key: "owner-boundary", Value: "value", Status: models.CloudConfigStatusActive, Version: 1}
	function := &models.CloudFunction{ID: "fn-owner-boundary", UserID: "owner-1", AppID: "app-1", Name: "owner-boundary", Status: models.CloudFunctionStatusActive}
	push := &models.CloudPush{ID: "push-owner-boundary", UserID: "owner-1", AppID: "app-1", Title: "owner-boundary", TargetType: "all", Status: models.CloudPushStatusPending}
	storage := &models.CloudStorage{ID: "storage-owner-boundary", UserID: "owner-1", AppID: "app-1", Name: "owner-boundary", Path: "apps/app-1/owner-boundary.txt"}
	require.NoError(t, db.Create(config).Error)
	require.NoError(t, db.Create(function).Error)
	require.NoError(t, db.Create(push).Error)
	require.NoError(t, db.Create(storage).Error)

	require.ErrorIs(t, service.DeleteCloudConfig(&models.CloudConfig{ID: config.ID, UserID: "owner-2", AppID: config.AppID, Key: config.Key}), gorm.ErrRecordNotFound)
	require.ErrorIs(t, service.DeleteCloudFunction(&models.CloudFunction{ID: function.ID, UserID: "owner-2", AppID: function.AppID}), gorm.ErrRecordNotFound)
	require.ErrorIs(t, service.DeleteCloudPush(&models.CloudPush{ID: push.ID, UserID: "owner-2", AppID: push.AppID}), gorm.ErrRecordNotFound)
	require.ErrorIs(t, service.DeleteCloudStorageFile(&models.CloudStorage{ID: storage.ID, UserID: "owner-2", AppID: storage.AppID}), gorm.ErrRecordNotFound)

	var count int64
	require.NoError(t, db.Model(&models.CloudConfig{}).Where("id = ?", config.ID).Count(&count).Error)
	require.EqualValues(t, 1, count)
	require.NoError(t, db.Model(&models.CloudFunction{}).Where("id = ?", function.ID).Count(&count).Error)
	require.EqualValues(t, 1, count)
	require.NoError(t, db.Model(&models.CloudPush{}).Where("id = ?", push.ID).Count(&count).Error)
	require.EqualValues(t, 1, count)
	require.NoError(t, db.Model(&models.CloudStorage{}).Where("id = ?", storage.ID).Count(&count).Error)
	require.EqualValues(t, 1, count)
}

func TestCloudManagementServiceUpdateMutationsScopeOwnershipAndStatus(t *testing.T) {
	db := setupCloudManagementServiceTestDB(t)
	service := NewCloudManagementService(db)

	config := &models.CloudConfig{ID: "cfg-update-owner-boundary", UserID: "owner-1", AppID: "app-1", Key: "update-owner-boundary", Value: "original", Type: "string", Status: models.CloudConfigStatusActive, Version: 1}
	function := &models.CloudFunction{ID: "fn-update-owner-boundary", UserID: "owner-1", AppID: "app-1", Name: "original", Runtime: "javascript", Status: models.CloudFunctionStatusActive}
	storage := &models.CloudStorage{ID: "storage-update-owner-boundary", UserID: "owner-1", AppID: "app-1", Name: "original.txt", Path: "apps/app-1/update-owner-boundary.txt"}
	require.NoError(t, db.Create(config).Error)
	require.NoError(t, db.Create(function).Error)
	require.NoError(t, db.Create(storage).Error)

	_, err := service.UpdateCloudConfig(&models.CloudConfig{ID: config.ID, UserID: "owner-2", AppID: config.AppID, Key: config.Key, Value: config.Value, Type: config.Type, Status: config.Status, Version: config.Version}, map[string]interface{}{"value": "forged"})
	require.Error(t, err)
	_, err = service.UpdateCloudFunction(&models.CloudFunction{ID: function.ID, UserID: "owner-2", AppID: function.AppID, TriggerType: models.CloudFunctionTriggerManual, Status: function.Status}, map[string]interface{}{"name": "forged"})
	require.ErrorIs(t, err, gorm.ErrRecordNotFound)
	_, err = service.UpdateCloudStorageFile(&models.CloudStorage{ID: storage.ID, UserID: "owner-2", AppID: storage.AppID}, map[string]interface{}{"name": "forged.txt"})
	require.ErrorIs(t, err, gorm.ErrRecordNotFound)
	require.ErrorIs(t, service.UpdateCloudFunctionStatus(&models.CloudFunction{ID: function.ID, UserID: "owner-2", AppID: function.AppID, TriggerType: models.CloudFunctionTriggerManual}, models.CloudFunctionStatusInactive), gorm.ErrRecordNotFound)
	require.ErrorIs(t, service.UpdateCloudFunctionStatus(function, "unknown"), ErrCloudFunctionStatusUnsupported)

	var storedConfig models.CloudConfig
	require.NoError(t, db.First(&storedConfig, "id = ?", config.ID).Error)
	require.Equal(t, "original", storedConfig.Value)
	var storedFunction models.CloudFunction
	require.NoError(t, db.First(&storedFunction, "id = ?", function.ID).Error)
	require.Equal(t, "original", storedFunction.Name)
	require.Equal(t, models.CloudFunctionStatusActive, storedFunction.Status)
	var storedStorage models.CloudStorage
	require.NoError(t, db.First(&storedStorage, "id = ?", storage.ID).Error)
	require.Equal(t, "original.txt", storedStorage.Name)
}

func TestCloudManagementServiceEnsureCloudStorageFileConvergesConcurrentIndexes(t *testing.T) {
	db := setupCloudManagementServiceTestDB(t)
	require.NoError(t, db.Exec("CREATE UNIQUE INDEX idx_cloud_storage_owner_app_path ON cloud_storage(user_id, app_id, path)").Error)
	service := NewCloudManagementService(db)

	start := make(chan struct{})
	errs := make(chan error, 2)
	created := make(chan bool, 2)
	var workers sync.WaitGroup
	for _, id := range []string{"storage-concurrent-a", "storage-concurrent-b"} {
		workers.Add(1)
		go func(id string) {
			defer workers.Done()
			<-start
			added, err := service.EnsureCloudStorageFile(&models.CloudStorage{
				ID:       id,
				UserID:   "owner-1",
				AppID:    "app-1",
				Name:     "report.txt",
				Path:     "apps/app-1/report.txt",
				Category: "document",
				Size:     12,
			})
			created <- added
			errs <- err
		}(id)
	}
	close(start)
	workers.Wait()
	close(errs)
	close(created)

	for err := range errs {
		require.NoError(t, err)
	}
	var createCount int
	for added := range created {
		if added {
			createCount++
		}
	}
	require.Equal(t, 1, createCount)

	var count int64
	require.NoError(t, db.Model(&models.CloudStorage{}).
		Where("user_id = ? AND app_id = ? AND path = ?", "owner-1", "app-1", "apps/app-1/report.txt").
		Count(&count).Error)
	require.EqualValues(t, 1, count)
}

func TestCloudManagementServiceEnsureCloudStorageFileRestoresDeletedIndex(t *testing.T) {
	db := setupCloudManagementServiceTestDB(t)
	require.NoError(t, db.Exec("CREATE UNIQUE INDEX idx_cloud_storage_owner_app_path ON cloud_storage(user_id, app_id, path)").Error)
	service := NewCloudManagementService(db)

	deleted := &models.CloudStorage{
		ID:       "storage-deleted",
		UserID:   "owner-1",
		AppID:    "app-1",
		Name:     "old-name.txt",
		Path:     "apps/app-1/report.txt",
		Category: "document",
		Size:     1,
	}
	require.NoError(t, db.Create(deleted).Error)
	require.NoError(t, db.Delete(deleted).Error)

	created, err := service.EnsureCloudStorageFile(&models.CloudStorage{
		ID:       "storage-recreated",
		UserID:   "owner-1",
		AppID:    "app-1",
		Name:     "report.txt",
		Path:     "apps/app-1/report.txt",
		Category: "document",
		Size:     12,
	})
	require.NoError(t, err)
	require.True(t, created)

	var restored models.CloudStorage
	require.NoError(t, db.Where("user_id = ? AND app_id = ? AND path = ?", "owner-1", "app-1", "apps/app-1/report.txt").First(&restored).Error)
	require.Equal(t, "storage-deleted", restored.ID)
	require.Equal(t, "report.txt", restored.Name)
	require.EqualValues(t, 12, restored.Size)

	var allRows int64
	require.NoError(t, db.Unscoped().Model(&models.CloudStorage{}).
		Where("user_id = ? AND app_id = ? AND path = ?", "owner-1", "app-1", "apps/app-1/report.txt").
		Count(&allRows).Error)
	require.EqualValues(t, 1, allRows)
}

func TestCloudManagementServiceEnsureCloudStorageFileCountsConcurrentRestoreOnce(t *testing.T) {
	db := setupCloudManagementServiceTestDB(t)
	require.NoError(t, db.Exec("CREATE UNIQUE INDEX idx_cloud_storage_owner_app_path ON cloud_storage(user_id, app_id, path)").Error)
	service := NewCloudManagementService(db)

	deleted := &models.CloudStorage{ID: "storage-concurrent-deleted", UserID: "owner-1", AppID: "app-1", Name: "old-report.txt", Path: "apps/app-1/report.txt", Category: "document"}
	require.NoError(t, db.Create(deleted).Error)
	require.NoError(t, db.Delete(deleted).Error)

	updatesStarted := make(chan struct{}, 2)
	releaseUpdates := make(chan struct{})
	releaseUpdatesOnce := sync.Once{}
	release := func() { releaseUpdatesOnce.Do(func() { close(releaseUpdates) }) }
	t.Cleanup(release)
	require.NoError(t, db.Callback().Update().Before("gorm:update").Register("test:pause-cloud-storage-restore-update", func(tx *gorm.DB) {
		if tx.Statement.Table != "cloud_storage" {
			return
		}
		updatesStarted <- struct{}{}
		<-releaseUpdates
	}))

	start := make(chan struct{})
	results := make(chan bool, 2)
	errs := make(chan error, 2)
	var workers sync.WaitGroup
	for _, id := range []string{"storage-restore-a", "storage-restore-b"} {
		workers.Add(1)
		go func(id string) {
			defer workers.Done()
			<-start
			added, err := service.EnsureCloudStorageFile(&models.CloudStorage{ID: id, UserID: "owner-1", AppID: "app-1", Name: "report.txt", Path: "apps/app-1/report.txt", Category: "document", Size: 12})
			results <- added
			errs <- err
		}(id)
	}
	close(start)
	for range 2 {
		select {
		case <-updatesStarted:
		case <-time.After(5 * time.Second):
			t.Fatal("concurrent restore updates did not both reach the synchronization point")
		}
	}
	release()
	workers.Wait()
	close(results)
	close(errs)

	for err := range errs {
		require.NoError(t, err)
	}
	var addedCount int
	for added := range results {
		if added {
			addedCount++
		}
	}
	require.Equal(t, 1, addedCount)
}

func TestCloudManagementServiceReconcileMissingCloudStorageFilesProcessesAllBatches(t *testing.T) {
	db := setupCloudManagementServiceTestDB(t)
	service := NewCloudManagementService(db)

	const staleCount = 50001
	staleUpdatedAt := time.Now().Add(-time.Hour).UTC()
	items := make([]models.CloudStorage, 0, staleCount)
	for i := 0; i < staleCount; i++ {
		items = append(items, models.CloudStorage{
			ID:        fmt.Sprintf("storage-stale-%05d", i),
			UserID:    "owner-1",
			AppID:     "app-1",
			Name:      fmt.Sprintf("stale-%05d.txt", i),
			Path:      fmt.Sprintf("apps/app-1/stale-%05d.txt", i),
			Category:  "document",
			UpdatedAt: staleUpdatedAt,
		})
	}
	require.NoError(t, db.CreateInBatches(items, 1000).Error)

	removed, err := service.ReconcileMissingCloudStorageFiles("owner-1", "app-1", map[string]struct{}{}, time.Now().UTC())
	require.NoError(t, err)
	require.EqualValues(t, staleCount, removed)

	var remaining int64
	require.NoError(t, db.Model(&models.CloudStorage{}).
		Where("user_id = ? AND app_id = ?", "owner-1", "app-1").
		Count(&remaining).Error)
	require.Zero(t, remaining)
}

func TestCloudManagementServiceReconcileMissingCloudStorageFilesPreservesIndexConfirmedAfterScanStarted(t *testing.T) {
	db := setupCloudManagementServiceTestDB(t)
	require.NoError(t, db.Exec("CREATE UNIQUE INDEX idx_cloud_storage_owner_app_path ON cloud_storage(user_id, app_id, path)").Error)
	service := NewCloudManagementService(db)
	scanStartedAt := time.Now().UTC()

	record := models.CloudStorage{
		ID:        "storage-confirmed-after-scan",
		UserID:    "owner-1",
		AppID:     "app-1",
		Name:      "report.txt",
		Path:      "apps/app-1/report.txt",
		Category:  "document",
		UpdatedAt: scanStartedAt.Add(-time.Hour),
	}
	require.NoError(t, db.Create(&record).Error)

	added, err := service.EnsureCloudStorageFile(&models.CloudStorage{
		ID:       "storage-confirmation-request",
		UserID:   record.UserID,
		AppID:    record.AppID,
		Name:     record.Name,
		Path:     record.Path,
		Category: record.Category,
	})
	require.NoError(t, err)
	require.False(t, added)

	removed, err := service.ReconcileMissingCloudStorageFiles(record.UserID, record.AppID, map[string]struct{}{}, scanStartedAt)
	require.NoError(t, err)
	require.Zero(t, removed)

	var remaining int64
	require.NoError(t, db.Model(&models.CloudStorage{}).Where("id = ?", record.ID).Count(&remaining).Error)
	require.Equal(t, int64(1), remaining)
}

func TestCloudManagementServiceEnsureCloudStorageFileRestoresIndexDeletedDuringReconciliation(t *testing.T) {
	db := setupCloudManagementServiceTestDB(t)
	require.NoError(t, db.Exec("CREATE UNIQUE INDEX idx_cloud_storage_owner_app_path ON cloud_storage(user_id, app_id, path)").Error)
	service := NewCloudManagementService(db)

	item := &models.CloudStorage{
		ID:        "storage-deleted-during-reconciliation",
		UserID:    "owner-1",
		AppID:     "app-1",
		Name:      "report.txt",
		Path:      "apps/app-1/report.txt",
		Category:  "document",
		UpdatedAt: time.Now().Add(-time.Hour).UTC(),
	}
	require.NoError(t, db.Create(item).Error)

	scanStartedAt := time.Now().UTC()
	require.NoError(t, db.Where("id = ? AND updated_at <= ?", item.ID, scanStartedAt).Delete(&models.CloudStorage{}).Error)

	added, err := service.EnsureCloudStorageFile(item)
	require.NoError(t, err)
	require.True(t, added)

	var restored models.CloudStorage
	require.NoError(t, db.Where("id = ?", item.ID).First(&restored).Error)
	require.False(t, restored.DeletedAt.Valid)
}
