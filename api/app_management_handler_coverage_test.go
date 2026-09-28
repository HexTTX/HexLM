/******************************************************************************
 *  File: api/app_management_handler_coverage_test.go
 *  Description: Supplementary coverage tests for app_management_handler
 *
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-08-26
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

	"hexlm/database/models"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func TestAppManagementHandlersListSortInfoUpdateAndSecrets(t *testing.T) {
	db := setupCreateAppSecurityTest(t)
	appID := "app-management-handler"
	ownerID := "app-management-owner"
	shopCode := "baba-1234"
	require.NoError(t, db.AutoMigrate(&models.AppVersion{}, &models.EndUser{}, &models.Session{}))
	require.NoError(t, db.Session(&gorm.Session{SkipHooks: true}).Create(&models.App{
		AppID: appID, UserID: ownerID, Name: "Managed App", ShopKey: &shopCode, SortOrder: 1,
	}).Error)
	require.NoError(t, db.Create(&models.ShopLink{AppID: appID, OwnerType: models.ShopLinkOwnerAdmin, OwnerID: ownerID, Sequence: 1, RawKey: "management-raw", PublicCode: shopCode, Status: models.ShopLinkStatusActive}).Error)
	require.NoError(t, db.Create(&models.AppVersion{ID: "management-version", AppID: appID, Version: "2.0.0", VersionCode: 2, Status: models.AppVersionStatusActive, UserID: ownerID}).Error)

	withOwner := func(c *gin.Context, _ *http.Request) { c.Set("user_id", ownerID) }
	response := invokeJSONHandler(t, GetApps, http.MethodGet, "/api/v1/apps", nil, withOwner)
	require.Equal(t, http.StatusOK, response.Code)
	var items []map[string]any
	require.NoError(t, json.Unmarshal(response.Body.Bytes(), &items))
	require.Len(t, items, 1)
	require.Equal(t, "2.0.0", items[0]["version"])

	response = invokeJSONHandler(t, SortApps, http.MethodPut, "/api/v1/apps/sort", map[string]any{
		"orders": []map[string]any{{"id": appID, "sort_order": 3}},
	}, withOwner)
	require.Equal(t, http.StatusOK, response.Code)
	response = invokeJSONHandler(t, SortApps, http.MethodPut, "/api/v1/apps/sort", map[string]any{"orders": []map[string]any{{"id": appID}, {"id": appID}}}, withOwner)
	require.Equal(t, http.StatusBadRequest, response.Code)

	response = invokeJSONHandler(t, GetAppInfo, http.MethodGet, "/api/v1/apps/"+appID, nil, func(c *gin.Context, req *http.Request) {
		withOwner(c, req)
		c.Params = gin.Params{{Key: "id", Value: appID}}
	})
	require.Equal(t, http.StatusOK, response.Code)
	require.Equal(t, "Managed App", decodeJSONBody(t, response)["name"])

	newName := "Updated App"
	response = invokeJSONHandler(t, UpdateAppInfo, http.MethodPatch, "/api/v1/apps/"+appID, map[string]any{
		"name": newName, "cloud_enabled": false,
	}, func(c *gin.Context, req *http.Request) {
		withOwner(c, req)
		c.Params = gin.Params{{Key: "id", Value: appID}}
	})
	require.Equal(t, http.StatusOK, response.Code)
	require.Contains(t, response.Body.String(), newName)

	response = invokeJSONHandler(t, UpdateAppInfo, http.MethodPatch, "/api/v1/apps/"+appID, map[string]any{"name": ""}, func(c *gin.Context, req *http.Request) {
		withOwner(c, req)
		c.Params = gin.Params{{Key: "id", Value: appID}}
	})
	require.Equal(t, http.StatusBadRequest, response.Code)
	// The heartbeat interval is a platform setting now, so the line update ignores it.
	response = invokeJSONHandler(t, UpdateAppInfo, http.MethodPatch, "/api/v1/apps/"+appID, map[string]any{"heartbeat_interval": 0}, func(c *gin.Context, req *http.Request) {
		withOwner(c, req)
		c.Params = gin.Params{{Key: "id", Value: appID}}
	})
	require.Equal(t, http.StatusOK, response.Code)
	require.Contains(t, response.Body.String(), "未检测到配置变更")
	response = invokeJSONHandler(t, UpdateAppInfo, http.MethodPatch, "/api/v1/apps/"+appID, map[string]any{"encryption_mode": "stone"}, func(c *gin.Context, req *http.Request) {
		withOwner(c, req)
		c.Params = gin.Params{{Key: "id", Value: appID}}
	})
	require.Equal(t, http.StatusBadRequest, response.Code)
	require.Contains(t, response.Body.String(), "不支持的加密模式")

	response = invokeJSONHandler(t, GetAppSecrets, http.MethodGet, "/api/v1/apps/"+appID+"/secrets", nil, func(c *gin.Context, req *http.Request) {
		withOwner(c, req)
		c.Params = gin.Params{{Key: "id", Value: appID}}
	})
	require.Equal(t, http.StatusOK, response.Code)
	require.Empty(t, decodeJSONBody(t, response)["secret_key"])
	var log models.OperationLog
	require.NoError(t, db.Where("module = ? AND action = ?", "app", "get_secrets").First(&log).Error)
}

func TestAppManagementHandlersRejectMissingOwnershipAndInvalidSort(t *testing.T) {
	db := setupCreateAppSecurityTest(t)
	require.NoError(t, db.AutoMigrate(&models.ShopLink{}, &models.AppVersion{}, &models.EndUser{}, &models.Session{}))
	response := invokeJSONHandler(t, SortApps, http.MethodPut, "/api/v1/apps/sort", map[string]any{"orders": []map[string]any{{"id": "missing", "sort_order": 1}}}, nil)
	require.Equal(t, http.StatusUnauthorized, response.Code)
	response = invokeJSONHandler(t, GetAppInfo, http.MethodGet, "/api/v1/apps/missing", nil, func(c *gin.Context, _ *http.Request) {
		c.Params = gin.Params{{Key: "id", Value: "missing"}}
	})
	require.Equal(t, http.StatusUnauthorized, response.Code)
	response = invokeJSONHandler(t, GetAppSecrets, http.MethodGet, "/api/v1/apps/missing/secrets", nil, func(c *gin.Context, _ *http.Request) {
		c.Set("user_id", "missing-owner")
		c.Params = gin.Params{{Key: "id", Value: "missing"}}
	})
	require.Equal(t, http.StatusNotFound, response.Code)
}
