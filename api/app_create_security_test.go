/******************************************************************************
 *  File: api/app_create_security_test.go
 *  Description: Unit tests for app_create_security module
 *
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-07-07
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

func setupCreateAppSecurityTest(t *testing.T) *gorm.DB {
	t.Helper()
	gin.SetMode(gin.TestMode)

	oldDB := core.DB
	oldCache := core.Cache
	oldConfig := config.ConfigData
	oldLogger := kit.Logger
	oldSugaredLogger := kit.SugaredLogger
	t.Cleanup(func() {
		if core.DB != nil {
			if sqlDB, err := core.DB.DB(); err == nil {
				_ = sqlDB.Close()
			}
		}
		core.DB = oldDB
		core.Cache = oldCache
		config.ConfigData = oldConfig
		kit.Logger = oldLogger
		kit.SugaredLogger = oldSugaredLogger
	})

	config.ConfigData = config.DefaultConfig()
	require.NoError(t, kit.InitLogger("", "error", false))

	db, err := gorm.Open(sqlite.Open("file:"+t.Name()+"?mode=memory&cache=shared"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&models.App{}, &models.ShopLink{}, &models.OperationLog{}))
	core.DB = db
	core.Cache = nil
	return db
}

func TestCreateAppGeneratesSignKeyForEncryptedModes(t *testing.T) {
	db := setupCreateAppSecurityTest(t)

	resp := invokeJSONHandler(t, CreateApp, http.MethodPost, "/api/v1/apps", map[string]any{
		"name":            "Signed App",
		"encryption_mode": "dynamic",
	}, func(c *gin.Context, _ *http.Request) {
		c.Set("user_id", "owner-create-sign")
	})

	require.Equal(t, http.StatusOK, resp.Code)

	var app models.App
	require.NoError(t, db.Where("user_id = ?", "owner-create-sign").First(&app).Error)
	require.NotEmpty(t, app.SignKey, "AfterFind 应能解密出请求签名密钥")
	require.NotEmpty(t, app.SignKeyEncrypted, "数据库中应保存加密后的请求签名密钥")
}

func TestCreateAppRejectsUnsupportedEncryptionModes(t *testing.T) {
	db := setupCreateAppSecurityTest(t)

	for _, mode := range []string{"stone", "stoneage", "unsupported"} {
		t.Run(mode, func(t *testing.T) {
			resp := invokeJSONHandler(t, CreateApp, http.MethodPost, "/api/v1/apps", map[string]any{
				"name":            "Rejected App",
				"encryption_mode": mode,
			}, func(c *gin.Context, _ *http.Request) {
				c.Set("user_id", "owner-create-invalid-mode")
			})

			require.Equal(t, http.StatusBadRequest, resp.Code)
			require.Contains(t, resp.Body.String(), "不支持的加密模式")
		})
	}

	var count int64
	require.NoError(t, db.Model(&models.App{}).Count(&count).Error)
	require.Zero(t, count)
}
