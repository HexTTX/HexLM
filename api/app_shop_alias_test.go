/******************************************************************************
 *  File: api/app_shop_alias_test.go
 *  Description: Unit tests for app_shop_alias module
 *  
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-06-29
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
	"net/http/httptest"
	"testing"

	"hexlm/database/core"
	"hexlm/database/models"

	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func setupAppShopAliasAPITest(t *testing.T) *gorm.DB {
	t.Helper()
	gin.SetMode(gin.TestMode)

	oldDB := core.DB
	t.Cleanup(func() {
		if core.DB != nil {
			if sqlDB, err := core.DB.DB(); err == nil {
				require.NoError(t, sqlDB.Close())
			}
		}
		core.DB = oldDB
	})

	db, err := gorm.Open(sqlite.Open("file:"+t.Name()+"?mode=memory&cache=shared"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&models.App{}, &models.ShopLink{}, &models.OperationLog{}))
	core.DB = db
	return db
}

func invokeAppShopAliasHandler(t *testing.T, appID string, body any) *httptest.ResponseRecorder {
	t.Helper()
	w := performJSONRequest(t, appShopAliasTestRouter(UpdateAppShopAlias), http.MethodPut, "/api/v1/apps/"+appID+"/shop-alias", body, nil)
	return w
}

func invokeRegenerateShopKeyHandler(t *testing.T, appID string) *httptest.ResponseRecorder {
	t.Helper()
	return performJSONRequest(t, appShopAliasTestRouter(RegenerateShopKey), http.MethodPost, "/api/v1/apps/"+appID+"/shop-key/regenerate", nil, nil)
}

func appShopAliasTestRouter(handler gin.HandlerFunc) *gin.Engine {
	router := gin.New()
	router.Use(func(c *gin.Context) {
		c.Set("user_id", "alias-owner")
		c.Next()
	})
	router.PUT("/api/v1/apps/:id/shop-alias", handler)
	router.POST("/api/v1/apps/:id/shop-key/regenerate", handler)
	return router
}

func TestUpdateAppShopAliasAPIUpdatesReadablePublicCode(t *testing.T) {
	db := setupAppShopAliasAPITest(t)
	require.NoError(t, db.Create(&models.App{AppID: "alias-app", UserID: "alias-owner", Name: "Alias", Status: "active"}).Error)

	resp := invokeAppShopAliasHandler(t, "alias-app", map[string]any{"alias": " Mora-8567 "})
	require.Equal(t, http.StatusOK, resp.Code)

	var body struct {
		App models.App `json:"app"`
	}
	require.NoError(t, json.Unmarshal(resp.Body.Bytes(), &body))
	require.NotNil(t, body.App.ShopKey)
	require.Equal(t, "mora-8567", *body.App.ShopKey)

	var link models.ShopLink
	require.NoError(t, db.Where("app_id = ?", "alias-app").First(&link).Error)
	require.Equal(t, "mora-8567", link.PublicCode)
}

func TestUpdateAppShopAliasAPIRejectsUnsafePublicCode(t *testing.T) {
	db := setupAppShopAliasAPITest(t)
	require.NoError(t, db.Create(&models.App{AppID: "alias-app", UserID: "alias-owner", Name: "Alias", Status: "active"}).Error)

	resp := invokeAppShopAliasHandler(t, "alias-app", map[string]any{"alias": "demo-shop"})
	require.Equal(t, http.StatusBadRequest, resp.Code)
}

func TestRegenerateShopKeyAPI(t *testing.T) {
	db := setupAppShopAliasAPITest(t)
	customAlias := "demo"
	require.NoError(t, db.Create(&models.App{AppID: "alias-app", UserID: "alias-owner", Name: "Alias", Status: "active", ShopKey: &customAlias}).Error)

	resp := invokeRegenerateShopKeyHandler(t, "alias-app")
	require.Equal(t, http.StatusOK, resp.Code)

	var body struct {
		App models.App `json:"app"`
	}
	require.NoError(t, json.Unmarshal(resp.Body.Bytes(), &body))
	require.NotNil(t, body.App.ShopKey)
	require.Regexp(t, `^[bcdfghjkmnpqrstvwxyz][aeiou][bcdfghjkmnpqrstvwxyz][aeiou]-[0-9]{4}$`, *body.App.ShopKey)
	require.NotEqual(t, customAlias, *body.App.ShopKey)
}
