/******************************************************************************
 *  File: api/cloud_config_key_integrity_test.go
 *  Description: Unit tests for cloud_config_key_integrity module
 *  
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-07-30
 *  
 *  Dependencies: none
 *  
 *  Notes:
 *    - (see code for details)
 *  
 *  (c) 2026 Devin Bell. All rights reserved.
 ******************************************************************************/

package api

import (
	"encoding/json"
	"net/http"
	"testing"

	"hexlm/config"
	"hexlm/database/core"
	"hexlm/database/models"
	"hexlm/internal/kit"

	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func TestCreateCloudConfigRejectsDuplicateActiveKeyWithConflict(t *testing.T) {
	db := setupCloudConfigKeyIntegrityAPITest(t)
	require.NoError(t, db.Session(&gorm.Session{SkipHooks: true}).Create(&models.App{
		AppID: "app-1", UserID: "owner-1", Name: "Cloud Config Test",
	}).Error)

	owner := func(c *gin.Context, _ *http.Request) {
		c.Set("user_id", "owner-1")
	}
	first := invokeJSONHandler(t, CreateCloudConfig, http.MethodPost, "/cloud/configs", map[string]any{
		"app_id": "app-1", "key": "feature_flag", "value": "enabled", "status": "active",
	}, owner)
	require.Equal(t, http.StatusOK, first.Code)

	duplicate := invokeJSONHandler(t, CreateCloudConfig, http.MethodPost, "/cloud/configs", map[string]any{
		"app_id": "app-1", "key": "feature_flag", "value": "disabled", "status": "active",
	}, owner)
	require.Equal(t, http.StatusConflict, duplicate.Code)

	var configs []models.CloudConfig
	require.NoError(t, db.Where("app_id = ? AND key = ?", "app-1", "feature_flag").Find(&configs).Error)
	require.Len(t, configs, 1)
	require.Equal(t, "enabled", configs[0].Value)
}

func TestResolveCloudConfigKeyReconciliationActivatesSelectedCandidateAndAudits(t *testing.T) {
	db := setupCloudConfigKeyIntegrityAPITest(t)
	require.NoError(t, db.Session(&gorm.Session{SkipHooks: true}).Create(&models.App{
		AppID: "app-1", UserID: "owner-1", Name: "Cloud Config Test",
	}).Error)
	first := &models.CloudConfig{ID: "reconciliation-first", AppID: "app-1", UserID: "owner-1", Key: "feature_flag", Value: "first", Status: models.CloudConfigStatusInactive, Version: 1}
	second := &models.CloudConfig{ID: "reconciliation-second", AppID: "app-1", UserID: "owner-1", Key: "feature_flag", Value: "second", Status: models.CloudConfigStatusInactive, Version: 1}
	require.NoError(t, db.Create([]*models.CloudConfig{first, second}).Error)
	require.NoError(t, db.Create(&models.CloudConfigKeyReconciliationCase{
		AppID: "app-1", Key: "feature_flag", ConfigIDs: first.ID + "," + second.ID,
		Status: models.CloudConfigKeyReconciliationStatusPending,
	}).Error)

	response := invokeJSONHandler(t, ResolveCloudConfigKeyReconciliationCase, http.MethodPost, "/cloud/configs/reconciliation-cases/resolve", map[string]any{
		"app_id": "app-1", "key": "feature_flag", "config_id": second.ID,
	}, func(c *gin.Context, _ *http.Request) {
		c.Set("user_id", "owner-1")
	})
	require.Equal(t, http.StatusOK, response.Code)

	var selected models.CloudConfig
	require.NoError(t, db.First(&selected, "id = ?", second.ID).Error)
	require.Equal(t, models.CloudConfigStatusActive, selected.Status)
	require.NotNil(t, selected.ClientVisibleKey)
	require.Equal(t, "feature_flag", *selected.ClientVisibleKey)

	var successfulAudits int64
	require.NoError(t, db.Model(&models.OperationLog{}).
		Where("app_id = ? AND module = ? AND action = ? AND target_id = ? AND success = ?", "app-1", "cloud_config", "reconcile_key", second.ID, true).
		Count(&successfulAudits).Error)
	require.EqualValues(t, 1, successfulAudits)
}

func TestResolveCloudConfigKeyReconciliationRejectsAnotherAppOwner(t *testing.T) {
	db := setupCloudConfigKeyIntegrityAPITest(t)
	require.NoError(t, db.Session(&gorm.Session{SkipHooks: true}).Create(&models.App{
		AppID: "app-1", UserID: "owner-1", Name: "Cloud Config Test",
	}).Error)
	candidate := &models.CloudConfig{ID: "reconciliation-candidate", AppID: "app-1", UserID: "owner-1", Key: "feature_flag", Value: "candidate", Status: models.CloudConfigStatusInactive, Version: 1}
	require.NoError(t, db.Create(candidate).Error)
	require.NoError(t, db.Create(&models.CloudConfigKeyReconciliationCase{
		AppID: "app-1", Key: "feature_flag", ConfigIDs: candidate.ID,
		Status: models.CloudConfigKeyReconciliationStatusPending,
	}).Error)

	response := invokeJSONHandler(t, ResolveCloudConfigKeyReconciliationCase, http.MethodPost, "/cloud/configs/reconciliation-cases/resolve", map[string]any{
		"app_id": "app-1", "key": "feature_flag", "config_id": candidate.ID,
	}, func(c *gin.Context, _ *http.Request) {
		c.Set("user_id", "other-owner")
	})
	require.Equal(t, http.StatusForbidden, response.Code)

	var stored models.CloudConfig
	require.NoError(t, db.First(&stored, "id = ?", candidate.ID).Error)
	require.Equal(t, models.CloudConfigStatusInactive, stored.Status)
	var auditCount int64
	require.NoError(t, db.Model(&models.OperationLog{}).Count(&auditCount).Error)
	require.Zero(t, auditCount)
}

func TestClientCloudConfigReadsUseTheSameVisibleRecord(t *testing.T) {
	db := setupCloudConfigKeyIntegrityAPITest(t)
	visibleKey := "feature_flag"
	legacyDuplicate := &models.CloudConfig{ID: "legacy-duplicate", AppID: "app-1", UserID: "owner-1", Key: visibleKey, Value: "legacy", Status: models.CloudConfigStatusActive, Version: 1}
	visibleConfig := &models.CloudConfig{ID: "visible-config", AppID: "app-1", UserID: "owner-1", Key: visibleKey, ClientVisibleKey: &visibleKey, Value: "current", Status: models.CloudConfigStatusActive, Version: 2}
	require.NoError(t, db.Session(&gorm.Session{SkipHooks: true}).Create([]*models.CloudConfig{legacyDuplicate, visibleConfig}).Error)

	withClientContext := func(c *gin.Context, _ *http.Request) {
		c.Set("app", &models.App{AppID: "app-1"})
		c.Set("user", &models.LicenseUser{UserID: "license-user", AppID: "app-1"})
	}
	listResponse := invokeJSONHandler(t, ClientGetCloudConfigs, http.MethodGet, "/client/cloud/configs", nil, withClientContext)
	require.Equal(t, http.StatusOK, listResponse.Code)
	var listPayload struct {
		Data map[string]string `json:"data"`
	}
	require.NoError(t, json.Unmarshal(listResponse.Body.Bytes(), &listPayload))
	require.Equal(t, "current", listPayload.Data[visibleKey])

	keyResponse := invokeJSONHandler(t, ClientGetCloudConfigByKey, http.MethodGet, "/client/cloud/configs/feature_flag", nil, func(c *gin.Context, request *http.Request) {
		withClientContext(c, request)
		c.Params = gin.Params{{Key: "key", Value: visibleKey}}
	})
	require.Equal(t, http.StatusOK, keyResponse.Code)
	var keyPayload struct {
		Data struct {
			Value string `json:"value"`
		} `json:"data"`
	}
	require.NoError(t, json.Unmarshal(keyResponse.Body.Bytes(), &keyPayload))
	require.Equal(t, listPayload.Data[visibleKey], keyPayload.Data.Value)
}

func setupCloudConfigKeyIntegrityAPITest(t *testing.T) *gorm.DB {
	t.Helper()
	gin.SetMode(gin.TestMode)
	oldDB := core.DB
	oldCache := core.Cache
	oldConfig := config.ConfigData
	config.ConfigData = config.DefaultConfig()
	require.NoError(t, kit.InitLogger("", "error", false))

	db, err := gorm.Open(sqlite.Open("file:"+t.Name()+"?mode=memory&cache=shared"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(
		&models.App{}, &models.CloudConfig{}, &models.CloudConfigKeyReconciliationCase{}, &models.OperationLog{},
	))
	core.DB = db
	core.Cache = nil
	t.Cleanup(func() {
		if sqlDB, err := db.DB(); err == nil {
			_ = sqlDB.Close()
		}
		core.DB = oldDB
		core.Cache = oldCache
		config.ConfigData = oldConfig
	})
	return db
}
