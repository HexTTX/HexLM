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
