/******************************************************************************
 *  File: api/api006_cache_scope_test.go
 *  Description: Unit tests for api006_cache_scope module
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
	"encoding/json"
	"net/http"
	"testing"
	"time"

	"hexlm/database/core"
	"hexlm/database/models"
	"hexlm/internal/kit"

	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func setupAPI006CacheScopeTestEnv(t *testing.T) *gorm.DB {
	t.Helper()

	oldDB := core.DB
	oldCache := core.Cache
	oldGlobalCache := kit.GlobalCache
	oldLogger := kit.Logger
	oldSugaredLogger := kit.SugaredLogger
	oldGinMode := gin.Mode()

	gin.SetMode(gin.TestMode)
	core.Cache = nil
	kit.GlobalCache = nil
	core.InitMemoryCache()
	require.NoError(t, kit.InitLogger("", "error", false))

	db, err := gorm.Open(sqlite.Open("file:"+t.Name()+"?mode=memory&cache=shared"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&models.App{}, &models.Product{}, &models.Order{}, &models.OrderFulfillment{}, &models.OrderAuditLog{}, &models.LicenseUser{}, &models.OperationLog{}))
	core.DB = db

	t.Cleanup(func() {
		if sqlDB, err := db.DB(); err == nil {
			_ = sqlDB.Close()
		}
		core.DB = oldDB
		core.Cache = oldCache
		kit.GlobalCache = oldGlobalCache
		kit.Logger = oldLogger
		kit.SugaredLogger = oldSugaredLogger
		gin.SetMode(oldGinMode)
	})

	return db
}

func withAPI006User(userID string, params ...gin.Param) func(*gin.Context, *http.Request) {
	return func(c *gin.Context, _ *http.Request) {
		c.Set("user_id", userID)
		c.Params = params
	}
}

func api006OrderStats(t *testing.T, responseBody []byte) map[string]float64 {
	t.Helper()
	var stats map[string]float64
	require.NoError(t, json.Unmarshal(responseBody, &stats))
	return stats
}

func TestAPI006OrderStatsScopesUnfilteredCacheByOwnerAndCurrentApps(t *testing.T) {
	db := setupAPI006CacheScopeTestEnv(t)
	require.NoError(t, db.Session(&gorm.Session{SkipHooks: true}).Create(&[]models.App{
		{AppID: "api006-order-owner-a", UserID: "api006-owner-a", Name: "Owner A"},
		{AppID: "api006-order-owner-b", UserID: "api006-owner-b", Name: "Owner B"},
	}).Error)
	require.NoError(t, db.Create(&[]models.Order{
		{OrderID: "api006-order-a-1", OrderNo: "API006-A-1", AppID: "api006-order-owner-a", Status: models.OrderStatusPending},
		{OrderID: "api006-order-b-1", OrderNo: "API006-B-1", AppID: "api006-order-owner-b", Status: models.OrderStatusPending},
		{OrderID: "api006-order-b-2", OrderNo: "API006-B-2", AppID: "api006-order-owner-b", Status: models.OrderStatusPaid},
	}).Error)

	ownerAStats := invokeJSONHandler(t, GetOrderStats, http.MethodGet, "/api/orders/stats", nil, withAPI006User("api006-owner-a"))
	require.Equal(t, http.StatusOK, ownerAStats.Code)
	require.Equal(t, float64(1), api006OrderStats(t, ownerAStats.Body.Bytes())["total"])

	ownerBStats := invokeJSONHandler(t, GetOrderStats, http.MethodGet, "/api/orders/stats", nil, withAPI006User("api006-owner-b"))
	require.Equal(t, http.StatusOK, ownerBStats.Code)
	require.Equal(t, float64(2), api006OrderStats(t, ownerBStats.Body.Bytes())["total"])

	require.NoError(t, db.Session(&gorm.Session{SkipHooks: true}).Create(&models.App{AppID: "api006-order-owner-a-new", UserID: "api006-owner-a", Name: "Owner A New"}).Error)
	require.NoError(t, db.Create(&[]models.Order{
		{OrderID: "api006-order-a-2", OrderNo: "API006-A-2", AppID: "api006-order-owner-a-new", Status: models.OrderStatusPending},
		{OrderID: "api006-order-a-3", OrderNo: "API006-A-3", AppID: "api006-order-owner-a-new", Status: models.OrderStatusCompleted},
	}).Error)

	changedScopeStats := invokeJSONHandler(t, GetOrderStats, http.MethodGet, "/api/orders/stats", nil, withAPI006User("api006-owner-a"))
	require.Equal(t, http.StatusOK, changedScopeStats.Code)
	require.Equal(t, float64(3), api006OrderStats(t, changedScopeStats.Body.Bytes())["total"])

	foreignAppStats := invokeJSONHandler(t, GetOrderStats, http.MethodGet, "/api/orders/stats?app_id=api006-order-owner-b", nil, withAPI006User("api006-owner-a"))
	require.Equal(t, http.StatusForbidden, foreignAppStats.Code)
}

func TestAPI006OrderWritesInvalidateScopedStatsCache(t *testing.T) {
	db := setupAPI006CacheScopeTestEnv(t)
	const ownerID = "api006-order-write-owner"
	const appID = "api006-order-write-app"
	require.NoError(t, db.Session(&gorm.Session{SkipHooks: true}).Create(&models.App{AppID: appID, UserID: ownerID, Name: "Write App"}).Error)
	require.NoError(t, db.Model(&models.App{}).Where("app_id = ?", appID).Update("market_auto_deliver", false).Error)
	require.NoError(t, db.Create(&models.Order{OrderID: "api006-order-write-existing", OrderNo: "API006-WRITE-1", AppID: appID, Status: models.OrderStatusPending}).Error)

	initialStats := invokeJSONHandler(t, GetOrderStats, http.MethodGet, "/api/orders/stats", nil, withAPI006User(ownerID))
	require.Equal(t, http.StatusOK, initialStats.Code)
	require.Equal(t, float64(1), api006OrderStats(t, initialStats.Body.Bytes())["pending"])

	createResponse := invokeJSONHandler(t, CreateOrder, http.MethodPost, "/api/orders", map[string]any{
		"app_id":       appID,
		"product_name": "API006 Manual Product",
		"product_type": models.ProductTypeTime,
		"time_value":   43200,
		"unit_price":   10,
	}, withAPI006User(ownerID))
	require.Equal(t, http.StatusOK, createResponse.Code)

	afterCreateStats := invokeJSONHandler(t, GetOrderStats, http.MethodGet, "/api/orders/stats", nil, withAPI006User(ownerID))
	require.Equal(t, http.StatusOK, afterCreateStats.Code)
	require.Equal(t, float64(2), api006OrderStats(t, afterCreateStats.Body.Bytes())["pending"])

	updateResponse := invokeJSONHandler(t, UpdateOrderStatus, http.MethodPut, "/api/orders/api006-order-write-existing/status", map[string]any{
		"status": models.OrderStatusPaid,
	}, withAPI006User(ownerID, gin.Param{Key: "id", Value: "api006-order-write-existing"}))
	require.Equal(t, http.StatusOK, updateResponse.Code)

	afterUpdateStats := invokeJSONHandler(t, GetOrderStats, http.MethodGet, "/api/orders/stats", nil, withAPI006User(ownerID))
	require.Equal(t, http.StatusOK, afterUpdateStats.Code)
	stats := api006OrderStats(t, afterUpdateStats.Body.Bytes())
	require.Equal(t, float64(1), stats["pending"])
	require.Equal(t, float64(1), stats["paid"])
}

func TestAPI006AutomaticDeliveryRollbackInvalidatesScopedStatsCache(t *testing.T) {
	db := setupAPI006CacheScopeTestEnv(t)
	const ownerID = "api006-rollback-owner"
	const appID = "api006-rollback-app"
	const orderID = "api006-rollback-order"
	require.NoError(t, db.Session(&gorm.Session{SkipHooks: true}).Create(&models.App{
		AppID:             appID,
		UserID:            ownerID,
		Name:              "Rollback App",
		MarketAutoDeliver: true,
	}).Error)
	require.NoError(t, db.Create(&models.Order{
		OrderID: orderID,
		OrderNo: "API006-ROLLBACK",
		AppID:   appID,
		UserID:  "api006-missing-recharge-user",
		Status:  models.OrderStatusPending,
	}).Error)

	initialStats := invokeJSONHandler(t, GetOrderStats, http.MethodGet, "/api/orders/stats", nil, withAPI006User(ownerID))
	require.Equal(t, http.StatusOK, initialStats.Code)
	require.Equal(t, float64(1), api006OrderStats(t, initialStats.Body.Bytes())["pending"])

	response := invokeJSONHandler(t, UpdateOrderStatus, http.MethodPut, "/api/orders/"+orderID+"/status", map[string]any{
		"status": models.OrderStatusPaid,
	}, withAPI006User(ownerID, gin.Param{Key: "id", Value: orderID}))
	require.Equal(t, http.StatusInternalServerError, response.Code)

	scopeKey := orderStatsScopeCacheKey(ownerID, []string{appID})
	scopeCached, err := core.MemoryCacheExists(scopeKey)
	require.NoError(t, err)
	require.False(t, scopeCached)

	var stored models.Order
	require.NoError(t, db.Where("order_id = ?", orderID).First(&stored).Error)
	require.Equal(t, models.OrderStatusPaid, stored.Status)

	refreshedStats := invokeJSONHandler(t, GetOrderStats, http.MethodGet, "/api/orders/stats", nil, withAPI006User(ownerID))
	require.Equal(t, http.StatusOK, refreshedStats.Code)
	stats := api006OrderStats(t, refreshedStats.Body.Bytes())
	require.Zero(t, stats["pending"])
	require.Equal(t, float64(1), stats["paid"])
}

func TestAPI006GetProductsRejectsExplicitForeignApp(t *testing.T) {
	db := setupAPI006CacheScopeTestEnv(t)
	require.NoError(t, db.Session(&gorm.Session{SkipHooks: true}).Create(&[]models.App{
		{AppID: "api006-product-handler-owned", UserID: "api006-product-handler-owner", Name: "Owned App"},
		{AppID: "api006-product-handler-foreign", UserID: "api006-product-handler-other", Name: "Foreign App"},
	}).Error)

	response := invokeJSONHandler(t, GetProducts, http.MethodGet, "/api/products?app_id=api006-product-handler-foreign", nil, withAPI006User("api006-product-handler-owner"))
	require.Equal(t, http.StatusForbidden, response.Code)
}

func TestAPI006DeleteOrderInvalidatesScopedStatsCache(t *testing.T) {
	db := setupAPI006CacheScopeTestEnv(t)
	const ownerID = "api006-order-delete-owner"
	const appID = "api006-order-delete-app"
	const orderID = "api006-order-delete"
	require.NoError(t, db.Session(&gorm.Session{SkipHooks: true}).Create(&models.App{AppID: appID, UserID: ownerID, Name: "Delete App"}).Error)
	require.NoError(t, db.Create(&models.Order{OrderID: orderID, OrderNo: "API006-DELETE", AppID: appID, Status: models.OrderStatusPending}).Error)

	initialStats := invokeJSONHandler(t, GetOrderStats, http.MethodGet, "/api/orders/stats", nil, withAPI006User(ownerID))
	require.Equal(t, http.StatusOK, initialStats.Code)
	require.Equal(t, float64(1), api006OrderStats(t, initialStats.Body.Bytes())["total"])
	require.NoError(t, core.MemoryCacheSet("order_stats:"+appID, map[string]any{"total": 1}, time.Minute))

	deleteResponse := invokeJSONHandler(t, DeleteOrder, http.MethodDelete, "/api/orders/"+orderID, nil, withAPI006User(ownerID, gin.Param{Key: "id", Value: orderID}))
	require.Equal(t, http.StatusOK, deleteResponse.Code)

	refreshedStats := invokeJSONHandler(t, GetOrderStats, http.MethodGet, "/api/orders/stats", nil, withAPI006User(ownerID))
	require.Equal(t, http.StatusOK, refreshedStats.Code)
	require.Zero(t, api006OrderStats(t, refreshedStats.Body.Bytes())["total"])
	legacyExists, err := core.MemoryCacheExists("order_stats:" + appID)
	require.NoError(t, err)
	require.False(t, legacyExists)
}
