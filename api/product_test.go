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
		"app_id": "app-product-audit",
		"name":   "Audit Product",
		"type":   models.ProductTypeTime,
		"price":  10,
	}, withProductAPIUser("owner-product"))
	require.Equal(t, http.StatusOK, resp.Code)

	var log models.OperationLog
	require.NoError(t, db.Where("user_id = ? AND app_id = ? AND module = ? AND action = ?", "owner-product", "app-product-audit", "product", "create").First(&log).Error)
	require.Contains(t, log.Detail, "Audit Product")
	require.True(t, log.Success)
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
