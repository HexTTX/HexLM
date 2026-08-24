/******************************************************************************
 *  File: api/system_error_codes_test.go
 *  Description: Unit tests for system_error_codes module
 *
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-07-22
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

func TestDeleteErrorCodeMappingRejectsMalformedOriginalCode(t *testing.T) {
	response := invokeJSONHandler(t, DeleteErrorCodeMapping, http.MethodDelete, "/api/v1/error-code-mappings?app_id=app&original_code=abc", nil, func(c *gin.Context, _ *http.Request) {
		c.Set("user_id", "owner")
	})
	require.Equal(t, http.StatusBadRequest, response.Code)
	payload := decodeJSONBody(t, response)
	require.Equal(t, "original_code 参数错误", payload["error"])
}

func setupSystemErrorCodesTestDB(t *testing.T) *gorm.DB {
	t.Helper()

	gin.SetMode(gin.TestMode)
	oldDB := core.DB
	oldConfig := config.ConfigData
	config.ConfigData = config.DefaultConfig()
	require.NoError(t, kit.InitLogger("", "error", false))

	db, err := gorm.Open(sqlite.Open("file:"+t.Name()+"?mode=memory&cache=shared"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&models.App{}, &models.ErrorCodeMapping{}))
	core.DB = db
	t.Cleanup(func() {
		if sqlDB, err := db.DB(); err == nil {
			_ = sqlDB.Close()
		}
		core.DB = oldDB
		config.ConfigData = oldConfig
	})
	return db
}

func TestBatchSaveErrorCodeMappingsRejectsInvalidOriginalCode(t *testing.T) {
	db := setupSystemErrorCodesTestDB(t)
	require.NoError(t, db.Create(&models.App{AppID: "app-1", UserID: "owner-1", Name: "App 1", Status: "active"}).Error)

	response := invokeJSONHandler(t, BatchSaveErrorCodeMappings, http.MethodPost, "/", map[string]any{
		"app_id": "app-1",
		"mappings": map[string]int{
			"not-an-error-code": 9100,
		},
	}, func(c *gin.Context, _ *http.Request) {
		c.Set("user_id", "owner-1")
	})

	require.Equal(t, http.StatusBadRequest, response.Code)

	var count int64
	require.NoError(t, db.Model(&models.ErrorCodeMapping{}).Where("app_id = ?", "app-1").Count(&count).Error)
	require.Zero(t, count)
}

func TestErrorCodeMappingHandlersPersistScopedChangesAndAudit(t *testing.T) {
	db := setupSystemErrorCodesTestDB(t)
	const (
		appID   = "error-code-handler-app"
		ownerID = "error-code-handler-owner"
	)
	require.NoError(t, db.AutoMigrate(&models.OperationLog{}))
	require.NoError(t, db.Create(&models.App{AppID: appID, UserID: ownerID, Name: "Error code handler app", Status: "active"}).Error)

	setOwner := func(c *gin.Context, _ *http.Request) {
		c.Set("user_id", ownerID)
	}

	response := invokeJSONHandler(t, SaveErrorCodeMapping, http.MethodPost, "/api/v1/error-code-mappings", map[string]any{
		"app_id":        appID,
		"original_code": 401,
		"mapped_code":   9001,
	}, setOwner)
	require.Equal(t, http.StatusOK, response.Code)

	response = invokeJSONHandler(t, GetErrorCodeMappings, http.MethodGet, "/api/v1/error-code-mappings?app_id="+appID, nil, setOwner)
	require.Equal(t, http.StatusOK, response.Code)
	payload := decodeJSONBody(t, response)
	require.Equal(t, appID, payload["app_id"])
	mappings, ok := payload["mappings"].(map[string]any)
	require.True(t, ok)
	require.Equal(t, float64(9001), mappings["401"])

	response = invokeJSONHandler(t, GetErrorCodeMappings, http.MethodGet, "/api/v1/error-code-mappings?app_id="+appID, nil, func(c *gin.Context, _ *http.Request) {
		c.Set("user_id", "another-owner")
	})
	require.Equal(t, http.StatusNotFound, response.Code)

	response = invokeJSONHandler(t, BatchSaveErrorCodeMappings, http.MethodPost, "/api/v1/error-code-mappings/batch", map[string]any{
		"app_id": appID,
		"mappings": map[string]int{
			"500": 9002,
			"501": 9003,
		},
	}, setOwner)
	require.Equal(t, http.StatusOK, response.Code)

	response = invokeJSONHandler(t, BatchSaveErrorCodeMappings, http.MethodPost, "/api/v1/error-code-mappings/batch", map[string]any{
		"app_id": appID,
		"mappings": map[string]int{
			"502": 9003,
		},
	}, setOwner)
	require.Equal(t, http.StatusBadRequest, response.Code)
	require.Equal(t, "映射状态码 9003 已被其他状态码使用", decodeJSONBody(t, response)["error"])

	response = invokeJSONHandler(t, GenerateRandomMappings, http.MethodPost, "/api/v1/error-code-mappings/generate?app_id="+appID, nil, setOwner)
	require.Equal(t, http.StatusOK, response.Code)
	generated, ok := decodeJSONBody(t, response)["mappings"].(map[string]any)
	require.True(t, ok)
	require.Len(t, generated, len(models.GetDefaultMappings()))

	response = invokeJSONHandler(t, DeleteErrorCodeMapping, http.MethodDelete, "/api/v1/error-code-mappings?app_id="+appID+"&original_code=500", nil, setOwner)
	require.Equal(t, http.StatusOK, response.Code)

	response = invokeJSONHandler(t, ClientGetErrorCodeMappings, http.MethodGet, "/api/v1/client/error-code-mappings", nil, func(_ *gin.Context, req *http.Request) {
		req.Header.Set("X-App-ID", appID)
	})
	require.Equal(t, http.StatusOK, response.Code)
	clientMappings, ok := decodeJSONBody(t, response)["mappings"].(map[string]any)
	require.True(t, ok)
	require.Equal(t, float64(9003), clientMappings["501"])
	_, deleted := clientMappings["500"]
	require.False(t, deleted)

	var logs []models.OperationLog
	require.NoError(t, db.Where("app_id = ? AND user_id = ? AND module = ? AND success = ?", appID, ownerID, "error_code_mapping", true).Find(&logs).Error)
	require.Len(t, logs, 4)
	require.ElementsMatch(t, []string{"update", "batch_update", "generate", "delete"}, []string{logs[0].Action, logs[1].Action, logs[2].Action, logs[3].Action})
}

func TestErrorCodeMappingHandlersRejectInvalidAndUnauthorizedRequests(t *testing.T) {
	db := setupSystemErrorCodesTestDB(t)
	const (
		appID   = "error-code-rejection-app"
		ownerID = "error-code-rejection-owner"
	)
	require.NoError(t, db.Create(&models.App{AppID: appID, UserID: ownerID, Name: "Error code rejection app", Status: "active"}).Error)
	require.NoError(t, db.Create(&models.App{AppID: "disabled-error-code-app", UserID: ownerID, Name: "Disabled error code app", Status: "disabled"}).Error)

	setOwner := func(c *gin.Context, _ *http.Request) {
		c.Set("user_id", ownerID)
	}

	response := invokeJSONHandler(t, GetErrorCodeMappings, http.MethodGet, "/api/v1/error-code-mappings", nil, setOwner)
	require.Equal(t, http.StatusBadRequest, response.Code)

	response = invokeJSONHandler(t, SaveErrorCodeMapping, http.MethodPost, "/api/v1/error-code-mappings", map[string]any{}, setOwner)
	require.Equal(t, http.StatusBadRequest, response.Code)

	response = invokeJSONHandler(t, SaveErrorCodeMapping, http.MethodPost, "/api/v1/error-code-mappings", map[string]any{
		"app_id":        "unknown-error-code-app",
		"original_code": 401,
		"mapped_code":   9001,
	}, setOwner)
	require.Equal(t, http.StatusNotFound, response.Code)

	response = invokeJSONHandler(t, BatchSaveErrorCodeMappings, http.MethodPost, "/api/v1/error-code-mappings/batch", map[string]any{
		"app_id": appID,
		"mappings": map[string]int{
			"400": 9004,
			"401": 9004,
		},
	}, setOwner)
	require.Equal(t, http.StatusBadRequest, response.Code)
	require.Equal(t, "映射状态码存在重复", decodeJSONBody(t, response)["error"])

	response = invokeJSONHandler(t, GenerateRandomMappings, http.MethodPost, "/api/v1/error-code-mappings/generate", nil, setOwner)
	require.Equal(t, http.StatusBadRequest, response.Code)

	response = invokeJSONHandler(t, GenerateRandomMappings, http.MethodPost, "/api/v1/error-code-mappings/generate?app_id=unknown-error-code-app", nil, setOwner)
	require.Equal(t, http.StatusNotFound, response.Code)

	response = invokeJSONHandler(t, DeleteErrorCodeMapping, http.MethodDelete, "/api/v1/error-code-mappings?app_id="+appID, nil, setOwner)
	require.Equal(t, http.StatusBadRequest, response.Code)

	response = invokeJSONHandler(t, ClientGetErrorCodeMappings, http.MethodGet, "/api/v1/client/error-code-mappings", nil, nil)
	require.Equal(t, http.StatusBadRequest, response.Code)

	response = invokeJSONHandler(t, ClientGetErrorCodeMappings, http.MethodGet, "/api/v1/client/error-code-mappings", nil, func(_ *gin.Context, req *http.Request) {
		req.Header.Set("X-App-ID", "disabled-error-code-app")
	})
	require.Equal(t, http.StatusNotFound, response.Code)
}
