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
