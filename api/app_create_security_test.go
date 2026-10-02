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
	require.NoError(t, db.AutoMigrate(&models.App{}, &models.StoreLink{}, &models.OperationLog{}))
	core.DB = db
	core.Cache = nil
	return db
}

// A new line carries no per-line client keys, so neither the stored row nor the response can leak one.
func TestCreateAppReturnsNoClientKeys(t *testing.T) {
	db := setupCreateAppSecurityTest(t)

	resp := invokeJSONHandler(t, CreateApp, http.MethodPost, "/api/v1/apps", map[string]any{
		"name":            "Plain App",
		"encryption_mode": "dynamic",
	}, func(c *gin.Context, _ *http.Request) {
		c.Set("user_id", "owner-create-plain")
	})

	require.Equal(t, http.StatusOK, resp.Code)
	for _, field := range []string{"encryption_mode", "secret_key", "obfuscation_key", "x25519_public_key"} {
		require.NotContains(t, resp.Body.String(), field)
	}
	var count int64
	require.NoError(t, db.Model(&models.App{}).Where("user_id = ?", "owner-create-plain").Count(&count).Error)
	require.EqualValues(t, 1, count)
}
