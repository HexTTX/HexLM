/******************************************************************************
 *  File: api/product_test.go
 *  Description: Unit tests for product module
 *
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-05-30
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
	"errors"
	"net/http"
	"strings"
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

func setupProductAPITestEnv(t *testing.T) *gorm.DB {
	t.Helper()

	gin.SetMode(gin.TestMode)
	oldDB := core.DB
	oldCache := core.Cache
	oldConfig := config.ConfigData

	config.ConfigData = config.DefaultConfig()
	core.Cache = nil
	require.NoError(t, kit.InitLogger("", "error", false))

	db, err := gorm.Open(sqlite.Open("file:"+strings.NewReplacer("/", "_", " ", "_").Replace(t.Name())+"?mode=memory&cache=shared"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&models.App{}, &models.Product{}, &models.OperationLog{}))
	core.DB = db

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

func TestCreateProductWritesOperationLog(t *testing.T) {
	db := setupProductAPITestEnv(t)
	require.NoError(t, db.Create(&models.App{AppID: "app-product-audit", UserID: "owner-product", Name: "Owned App"}).Error)

	resp := invokeJSONHandler(t, CreateProduct, http.MethodPost, "/api/v1/market/products", map[string]any{
		"app_id":     "app-product-audit",
		"name":       "Audit Product",
		"type":       models.ProductTypeTime,
		"price":      10,
		"time_value": 43200,
	}, withProductAPIUser("owner-product"))
	require.Equal(t, http.StatusOK, resp.Code)

	var log models.OperationLog
	require.NoError(t, db.Where("user_id = ? AND app_id = ? AND module = ? AND action = ?", "owner-product", "app-product-audit", "product", "create").First(&log).Error)
	require.Contains(t, log.Detail, "Audit Product")
	require.True(t, log.Success)
}

func TestCreateProductValidatesCardContractBeforeWrite(t *testing.T) {
	db := setupProductAPITestEnv(t)
	require.NoError(t, db.Create(&models.App{AppID: "app-product-contract", UserID: "owner-product", Name: "Owned App"}).Error)

	invalid := invokeJSONHandler(t, CreateProduct, http.MethodPost, "/api/v1/market/products", map[string]any{
		"app_id":          "app-product-contract",
		"name":            "Broken Unbind",
		"type":            models.ProductTypeUnbind,
		"card_usage_type": models.CardUsageUnbind,
		"unbind_quota":    0,
	}, withProductAPIUser("owner-product"))
	require.Equal(t, http.StatusBadRequest, invalid.Code)

	valid := invokeJSONHandler(t, CreateProduct, http.MethodPost, "/api/v1/market/products", map[string]any{
		"app_id":          "app-product-contract",
		"name":            "Two Rebinds",
		"type":            models.ProductTypeUnbind,
		"card_usage_type": models.CardUsageUnbind,
		"unbind_quota":    2,
	}, withProductAPIUser("owner-product"))
	require.Equal(t, http.StatusOK, valid.Code)

	var products []models.Product
	require.NoError(t, db.Order("created_at ASC").Find(&products).Error)
	require.Len(t, products, 1)
	require.Equal(t, models.CardUsageUnbind, products[0].CardUsageType)
	require.Equal(t, 2, products[0].UnbindQuota)
	require.Zero(t, products[0].TimeValue)
	require.Zero(t, products[0].PointsValue)
}

func TestUpdateProductRejectsAmbiguousCardContract(t *testing.T) {
	db := setupProductAPITestEnv(t)
	require.NoError(t, db.Create(&models.App{AppID: "app-product-update-contract", UserID: "owner-product", Name: "Owned App"}).Error)
	product := models.Product{
		ProductID:     "product-update-contract",
		AppID:         "app-product-update-contract",
		Name:          "Month",
		Type:          models.ProductTypeTime,
		TimeValue:     43200,
		CardUsageType: models.CardUsageLogin,
		Status:        models.ProductStatusActive,
	}
	require.NoError(t, db.Create(&product).Error)

	resp := invokeJSONHandler(t, UpdateProduct, http.MethodPut, "/api/v1/market/products/"+product.ProductID, map[string]any{
		"card_usage_type": models.CardUsageUnbind,
		"unbind_quota":    1,
	}, withProductAPIUser("owner-product", gin.Param{Key: "id", Value: product.ProductID}))
	require.Equal(t, http.StatusBadRequest, resp.Code)

	var stored models.Product
	require.NoError(t, db.Where("product_id = ?", product.ProductID).First(&stored).Error)
	require.Equal(t, models.CardUsageLogin, stored.CardUsageType)
	require.Zero(t, stored.UnbindQuota)
}

func withProductAPIUser(userID string, params ...gin.Param) func(*gin.Context, *http.Request) {
	return func(c *gin.Context, _ *http.Request) {
		c.Set("user_id", userID)
		c.Params = params
	}
}

func TestProductAPIRejectsCrossOwnerAppAndProductMutations(t *testing.T) {
	db := setupProductAPITestEnv(t)
	require.NoError(t, db.Create(&[]models.App{
		{AppID: "app-product-owned", UserID: "owner-product", Name: "Owned App"},
		{AppID: "app-product-other", UserID: "owner-other", Name: "Other App"},
	}).Error)
	require.NoError(t, db.Create(&models.Product{
		ProductID: "product-other-owner",
		AppID:     "app-product-other",
		Name:      "Other Product",
		Type:      models.ProductTypeTime,
		Price:     19.9,
		Status:    models.ProductStatusActive,
	}).Error)

	createResp := invokeJSONHandler(t, CreateProduct, http.MethodPost, "/api/v1/market/products", map[string]any{
		"app_id": "app-product-other",
		"name":   "Forbidden Product",
		"type":   models.ProductTypeTime,
		"price":  10,
	}, withProductAPIUser("owner-product"))
	require.Equal(t, http.StatusForbidden, createResp.Code)
	require.Contains(t, createResp.Body.String(), "无权操作此应用")

	updateResp := invokeJSONHandler(t, UpdateProduct, http.MethodPut, "/api/v1/market/products/product-other-owner", map[string]any{
		"name": "Mutated",
	}, withProductAPIUser("owner-product", gin.Param{Key: "id", Value: "product-other-owner"}))
	require.Equal(t, http.StatusForbidden, updateResp.Code)

	deleteResp := invokeJSONHandler(t, DeleteProduct, http.MethodDelete, "/api/v1/market/products/product-other-owner", nil, withProductAPIUser("owner-product", gin.Param{Key: "id", Value: "product-other-owner"}))
	require.Equal(t, http.StatusForbidden, deleteResp.Code)

	var stored models.Product
	require.NoError(t, db.Where("product_id = ?", "product-other-owner").First(&stored).Error)
	require.Equal(t, "Other Product", stored.Name)
}

func TestGetProductsRejectsInvalidPagination(t *testing.T) {
	setupProductAPITestEnv(t)

	for _, rawQuery := range []string{"?page=0", "?page=invalid", "?page_size=0", "?page_size=101", "?page_size=invalid"} {
		t.Run(rawQuery, func(t *testing.T) {
			resp := invokeJSONHandler(t, GetProducts, http.MethodGet, "/api/v1/market/products"+rawQuery, nil, withProductAPIUser("owner-product"))
			require.Equal(t, http.StatusBadRequest, resp.Code)
		})
	}
}

func TestGetProductReportsStorageFailureInsteadOfNotFound(t *testing.T) {
	db := setupProductAPITestEnv(t)
	storageErr := errors.New("forced product lookup failure")
	const callbackName = "test:product-api-lookup-failure"
	require.NoError(t, db.Callback().Query().Before("gorm:query").Register(callbackName, func(tx *gorm.DB) {
		_ = tx.AddError(storageErr)
	}))
	t.Cleanup(func() { _ = db.Callback().Query().Remove(callbackName) })

	resp := invokeJSONHandler(t, GetProduct, http.MethodGet, "/api/v1/market/products/unavailable", nil, withProductAPIUser("owner-product", gin.Param{Key: "id", Value: "unavailable"}))
	require.Equal(t, http.StatusInternalServerError, resp.Code)
	require.Contains(t, resp.Body.String(), "读取商品失败")
}

func TestProductAPIRejectsInvalidStatusAsClientError(t *testing.T) {
	db := setupProductAPITestEnv(t)
	require.NoError(t, db.Create(&models.App{AppID: "app-product-invalid-status", UserID: "owner-product", Name: "Owned App"}).Error)
	product := models.Product{ProductID: "product-invalid-status", AppID: "app-product-invalid-status", Name: "Monthly", Type: models.ProductTypeTime, TimeValue: 43200, Price: 10, Status: models.ProductStatusActive}
	require.NoError(t, db.Create(&product).Error)

	createResp := invokeJSONHandler(t, CreateProduct, http.MethodPost, "/api/v1/market/products", map[string]any{
		"app_id": "app-product-invalid-status", "name": "Invalid", "type": models.ProductTypeTime, "time_value": 43200, "price": 10, "status": "archived",
	}, withProductAPIUser("owner-product"))
	require.Equal(t, http.StatusBadRequest, createResp.Code)

	updateResp := invokeJSONHandler(t, UpdateProduct, http.MethodPut, "/api/v1/market/products/"+product.ProductID, map[string]any{"status": "archived"}, withProductAPIUser("owner-product", gin.Param{Key: "id", Value: product.ProductID}))
	require.Equal(t, http.StatusBadRequest, updateResp.Code)

	var auditCount int64
	require.NoError(t, db.Model(&models.OperationLog{}).Where("module = ? AND action IN ?", "product", []string{"create", "update"}).Count(&auditCount).Error)
	require.Zero(t, auditCount)
}

func TestUpdateProductDoesNotAuditMutationThatNoLongerApplies(t *testing.T) {
	db := setupProductAPITestEnv(t)
	require.NoError(t, db.Create(&models.App{AppID: "app-product-zero-row", UserID: "owner-product", Name: "Owned App"}).Error)
	product := models.Product{ProductID: "product-zero-row", AppID: "app-product-zero-row", Name: "Monthly", Type: models.ProductTypeTime, TimeValue: 43200, Price: 10, Status: models.ProductStatusActive}
	require.NoError(t, db.Create(&product).Error)

	const callbackName = "test:product-api-zero-row-update"
	require.NoError(t, db.Callback().Update().Before("gorm:update").Register(callbackName, func(tx *gorm.DB) {
		if tx.Statement != nil && tx.Statement.Table == "products" {
			_ = tx.Session(&gorm.Session{NewDB: true}).Where("product_id = ?", product.ProductID).Delete(&models.Product{}).Error
		}
	}))
	t.Cleanup(func() { _ = db.Callback().Update().Remove(callbackName) })

	resp := invokeJSONHandler(t, UpdateProduct, http.MethodPut, "/api/v1/market/products/"+product.ProductID, map[string]any{"name": "Changed"}, withProductAPIUser("owner-product", gin.Param{Key: "id", Value: product.ProductID}))
	require.Equal(t, http.StatusConflict, resp.Code)

	var auditCount int64
	require.NoError(t, db.Model(&models.OperationLog{}).Where("module = ? AND action = ?", "product", "update").Count(&auditCount).Error)
	require.Zero(t, auditCount)
}
