/******************************************************************************
 *  File: internal/services/admin_product_service_test.go
 *  Description: Unit tests for admin_product_service module
 *  
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-05-27
 *  
 *  Dependencies: none
 *  
 *  Notes:
 *    - (see code for details)
 *  
 *  (c) 2026 Devin Bell. All rights reserved.
 ******************************************************************************/

package services

import (
	"testing"
	"time"

	"hexlm/database/core"
	"hexlm/database/models"
	"hexlm/internal/kit"

	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func setupAdminProductServiceTestDB(t *testing.T) *gorm.DB {
	t.Helper()

	db, err := gorm.Open(sqlite.Open("file:"+t.Name()+"?mode=memory&cache=shared"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&models.App{}, &models.Product{}))
	return db
}

func TestAdminProductServiceListProductsFiltersAndPaginates(t *testing.T) {
	db := setupAdminProductServiceTestDB(t)
	service := NewAdminProductService(db)
	now := time.Date(2026, 5, 15, 10, 0, 0, 0, time.UTC)

	apps := []models.App{
		{AppID: "app-product-a", UserID: "owner-product", Name: "App A"},
		{AppID: "app-product-b", UserID: "owner-product", Name: "App B"},
		{AppID: "app-product-other", UserID: "other-owner", Name: "Other App"},
	}
	require.NoError(t, db.Session(&gorm.Session{SkipHooks: true}).Create(&apps).Error)

	products := []models.Product{
		{ProductID: "product-later", AppID: "app-product-a", Name: "Alpha Later", Type: models.ProductTypeTime, Price: 10, Status: models.ProductStatusActive, SortOrder: 2, CreatedAt: now.Add(time.Hour)},
		{ProductID: "product-first-new", AppID: "app-product-a", Name: "Alpha New", Type: models.ProductTypeTime, Price: 10, Status: models.ProductStatusActive, SortOrder: 1, CreatedAt: now.Add(2 * time.Hour)},
		{ProductID: "product-first-old", AppID: "app-product-b", Name: "Alpha Old", Type: models.ProductTypeTime, Price: 10, Status: models.ProductStatusActive, SortOrder: 1, CreatedAt: now},
		{ProductID: "product-inactive", AppID: "app-product-a", Name: "Alpha Hidden", Type: models.ProductTypeTime, Price: 10, Status: models.ProductStatusInactive, SortOrder: 0},
		{ProductID: "product-points", AppID: "app-product-a", Name: "Point Pack", Type: models.ProductTypePoints, Price: 10, Status: models.ProductStatusActive, SortOrder: 0},
		{ProductID: "product-other-app", AppID: "app-product-other", Name: "Alpha Other", Type: models.ProductTypeTime, Price: 10, Status: models.ProductStatusActive, SortOrder: 0},
		{ProductID: "product-other-name", AppID: "app-product-a", Name: "Beta", Type: models.ProductTypeTime, Price: 10, Status: models.ProductStatusActive, SortOrder: 0},
	}
	require.NoError(t, db.Create(&products).Error)

	result, err := service.ListProducts("owner-product", AdminProductFilters{
		Status:  models.ProductStatusActive,
		Type:    models.ProductTypeTime,
		Keyword: "Alpha",
	}, 1, 2)
	require.NoError(t, err)
	require.Equal(t, int64(3), result.Total)
	require.Len(t, result.Items, 2)
	require.Equal(t, "product-first-new", result.Items[0].ProductID)
	require.Equal(t, "product-first-old", result.Items[1].ProductID)

	result, err = service.ListProducts("owner-product", AdminProductFilters{
		Status:  models.ProductStatusActive,
		Type:    models.ProductTypeTime,
		Keyword: "Alpha",
	}, 2, 2)
	require.NoError(t, err)
	require.Equal(t, int64(3), result.Total)
	require.Len(t, result.Items, 1)
	require.Equal(t, "product-later", result.Items[0].ProductID)

	result, err = service.ListProducts("owner-product", AdminProductFilters{AppID: "app-product-a"}, 1, 20)
	require.NoError(t, err)
	require.Equal(t, int64(5), result.Total)

	result, err = service.ListProducts("owner-without-app", AdminProductFilters{}, 1, 20)
	require.NoError(t, err)
	require.Equal(t, int64(0), result.Total)
	require.Empty(t, result.Items)
}

func TestAdminProductServiceGetProductStats(t *testing.T) {
	db := setupAdminProductServiceTestDB(t)
	service := NewAdminProductService(db)
	apps := []models.App{
		{AppID: "app-product-stats-a", UserID: "owner-product-stats", Name: "App A"},
		{AppID: "app-product-stats-other", UserID: "other-owner", Name: "Other App"},
	}
	require.NoError(t, db.Session(&gorm.Session{SkipHooks: true}).Create(&apps).Error)
	products := []models.Product{
		{ProductID: "product-active", AppID: "app-product-stats-a", Name: "Active", Type: models.ProductTypeTime, Price: 10, Status: models.ProductStatusActive},
		{ProductID: "product-inactive", AppID: "app-product-stats-a", Name: "Inactive", Type: models.ProductTypeTime, Price: 10, Status: models.ProductStatusInactive},
		{ProductID: "product-soldout", AppID: "app-product-stats-a", Name: "Soldout", Type: models.ProductTypeTime, Price: 10, Status: models.ProductStatusSoldout},
		{ProductID: "product-other", AppID: "app-product-stats-other", Name: "Other", Type: models.ProductTypeTime, Price: 10, Status: models.ProductStatusActive},
	}
	require.NoError(t, db.Create(&products).Error)

	stats, err := service.GetProductStats("owner-product-stats", "")
	require.NoError(t, err)
	require.Equal(t, int64(3), stats.Total)
	require.Equal(t, int64(1), stats.Active)
	require.Equal(t, int64(1), stats.Inactive)
	require.Equal(t, int64(1), stats.Soldout)
}

func TestAdminProductServiceCreateProductDefaults(t *testing.T) {
	db := setupAdminProductServiceTestDB(t)
	service := NewAdminProductService(db)

	product, err := service.CreateProduct(AdminProductCreateInput{
		AppID:     "app-product-create",
		Name:      "Month",
		Type:      models.ProductTypeTime,
		Price:     19.9,
		TimeValue: 43200,
	})
	require.NoError(t, err)
	require.Equal(t, models.ProductStatusActive, product.Status)
	require.Equal(t, -1, product.Stock)

	var stored models.Product
	require.NoError(t, db.Where("product_id = ?", product.ProductID).First(&stored).Error)
	require.Equal(t, product.Name, stored.Name)
	require.Equal(t, models.ProductStatusActive, stored.Status)
	require.Equal(t, -1, stored.Stock)
}

func TestAdminProductServiceRejectsInvalidStatuses(t *testing.T) {
	db := setupAdminProductServiceTestDB(t)
	service := NewAdminProductService(db)

	_, err := service.CreateProduct(AdminProductCreateInput{
		AppID:     "app-product-invalid-status",
		Name:      "Invalid",
		Type:      models.ProductTypeTime,
		TimeValue: 43200,
		Status:    "archived",
	})
	require.ErrorIs(t, err, ErrInvalidProductStatus)

	product, err := service.CreateProduct(AdminProductCreateInput{
		AppID:     "app-product-invalid-status",
		Name:      "Valid",
		Type:      models.ProductTypeTime,
		TimeValue: 43200,
	})
	require.NoError(t, err)

	invalidStatus := "archived"
	_, err = service.UpdateProduct(product, AdminProductUpdateInput{Status: &invalidStatus})
	require.ErrorIs(t, err, ErrInvalidProductStatus)

	require.ErrorIs(t, service.UpdateProductStatus(product, invalidStatus), ErrInvalidProductStatus)
	var stored models.Product
	require.NoError(t, db.Where("product_id = ?", product.ProductID).First(&stored).Error)
	require.Equal(t, models.ProductStatusActive, stored.Status)
}

func TestAdminProductServicePersistsPermanentTimeEntitlement(t *testing.T) {
	db := setupAdminProductServiceTestDB(t)
	service := NewAdminProductService(db)

	product, err := service.CreateProduct(AdminProductCreateInput{
		AppID:       "app-product-permanent",
		Name:        "Lifetime",
		Type:        models.ProductTypeTime,
		Price:       99,
		TimeValue:   43200,
		IsPermanent: true,
	})
	require.NoError(t, err)
	require.True(t, product.IsPermanent)
	require.Zero(t, product.TimeValue)

	_, err = service.CreateProduct(AdminProductCreateInput{
		AppID:       "app-product-permanent",
		Name:        "Invalid Points Lifetime",
		Type:        models.ProductTypePoints,
		Price:       99,
		IsPermanent: true,
	})
	require.ErrorIs(t, err, ErrPermanentEntitlementRequiresTimeProduct)

	pointsType := models.ProductTypePoints
	_, err = service.UpdateProduct(product, AdminProductUpdateInput{Type: &pointsType})
	require.ErrorIs(t, err, ErrPermanentEntitlementRequiresTimeProduct)
}

func TestAdminProductServicePersistsUnlimitedPointsEntitlement(t *testing.T) {
	db := setupAdminProductServiceTestDB(t)
	service := NewAdminProductService(db)

	product, err := service.CreateProduct(AdminProductCreateInput{
		AppID:             "app-product-unlimited-points",
		Name:              "Supreme",
		Type:              models.ProductTypePoints,
		Price:             99,
		PointsValue:       1024,
		IsUnlimitedPoints: true,
	})
	require.NoError(t, err)
	require.True(t, product.IsUnlimitedPoints)
	require.Zero(t, product.PointsValue)

	_, err = service.CreateProduct(AdminProductCreateInput{
		AppID:             "app-product-unlimited-points",
		Name:              "Invalid Time Unlimited",
		Type:              models.ProductTypeTime,
		Price:             99,
		IsUnlimitedPoints: true,
	})
	require.ErrorIs(t, err, ErrUnlimitedPointsEntitlementRequiresPointsProduct)

	_, err = service.CreateProduct(AdminProductCreateInput{
		AppID:             "app-product-unlimited-points",
		Name:              "Conflicting Entitlements",
		Type:              models.ProductTypeTime,
		Price:             99,
		IsPermanent:       true,
		IsUnlimitedPoints: true,
	})
	require.ErrorIs(t, err, ErrEntitlementKindsConflict)

	timeType := models.ProductTypeTime
	_, err = service.UpdateProduct(product, AdminProductUpdateInput{Type: &timeType})
	require.ErrorIs(t, err, ErrUnlimitedPointsEntitlementRequiresPointsProduct)
}

func TestAdminProductServiceUpdateDeleteAndStatus(t *testing.T) {
	db := setupAdminProductServiceTestDB(t)
	service := NewAdminProductService(db)
	product := &models.Product{
		ProductID: "product-update",
		AppID:     "app-product-update",
		Name:      "Old Name",
		Type:      models.ProductTypeTime,
		TimeValue: 43200,
		Price:     10,
		Status:    models.ProductStatusActive,
	}
	require.NoError(t, db.Create(product).Error)

	newName := "New Name"
	newPrice := 20.0
	updated, err := service.UpdateProduct(product, AdminProductUpdateInput{
		Name:  &newName,
		Price: &newPrice,
	})
	require.NoError(t, err)
	require.Equal(t, newName, updated.Name)
	require.Equal(t, newPrice, updated.Price)

	require.NoError(t, service.UpdateProductStatus(updated, models.ProductStatusInactive))
	var stored models.Product
	require.NoError(t, db.Where("product_id = ?", product.ProductID).First(&stored).Error)
	require.Equal(t, models.ProductStatusInactive, stored.Status)

	require.NoError(t, service.DeleteProduct(&stored))
	err = db.Where("product_id = ?", product.ProductID).First(&models.Product{}).Error
	require.ErrorIs(t, err, gorm.ErrRecordNotFound)

	var softDeleted models.Product
	require.NoError(t, db.Unscoped().Where("product_id = ?", product.ProductID).First(&softDeleted).Error)
	require.True(t, softDeleted.DeletedAt.Valid)

	listResult, err := service.ListProducts("owner-product-update", AdminProductFilters{AppID: "app-product-update"}, 1, 20)
	require.NoError(t, err)
	require.Empty(t, listResult.Items)
	require.Equal(t, int64(0), listResult.Total)
}

func TestAdminProductServiceClearsProductListCacheAfterWrites(t *testing.T) {
	db := setupAdminProductServiceTestDB(t)
	service := NewAdminProductService(db)

	core.InitMemoryCache()

	const appID = "app-product-cache"
	require.NoError(t, core.MemoryCacheSet("products:app-product-cache::all:keyword:1:20", map[string]any{"total": 1}, time.Minute))
	require.NoError(t, core.MemoryCacheSet("products:app-product-cache:active::1:20", map[string]any{"total": 2}, time.Minute))

	product, err := service.CreateProduct(AdminProductCreateInput{
		AppID:     appID,
		Name:      "Month",
		Type:      models.ProductTypeTime,
		Price:     19.9,
		TimeValue: 43200,
	})
	require.NoError(t, err)

	exists, err := core.MemoryCacheExists("products:app-product-cache::all:keyword:1:20")
	require.NoError(t, err)
	require.False(t, exists)

	require.NoError(t, core.MemoryCacheSet("products:app-product-cache::all:keyword:1:20", map[string]any{"total": 1}, time.Minute))
	newName := "Month Pro"
	_, err = service.UpdateProduct(product, AdminProductUpdateInput{Name: &newName})
	require.NoError(t, err)
	exists, err = core.MemoryCacheExists("products:app-product-cache::all:keyword:1:20")
	require.NoError(t, err)
	require.False(t, exists)

	require.NoError(t, core.MemoryCacheSet("products:app-product-cache::all:keyword:1:20", map[string]any{"total": 1}, time.Minute))
	require.NoError(t, service.UpdateProductStatus(product, models.ProductStatusInactive))
	exists, err = core.MemoryCacheExists("products:app-product-cache::all:keyword:1:20")
	require.NoError(t, err)
	require.False(t, exists)

	require.NoError(t, core.MemoryCacheSet("products:app-product-cache::all:keyword:1:20", map[string]any{"total": 1}, time.Minute))
	require.NoError(t, service.DeleteProduct(product))
	exists, err = core.MemoryCacheExists("products:app-product-cache::all:keyword:1:20")
	require.NoError(t, err)
	require.False(t, exists)
}

func TestAPI006ListProductsWithCacheScopesByOwnerAndCurrentApps(t *testing.T) {
	db := setupAdminProductServiceTestDB(t)
	service := NewAdminProductService(db)
	oldGlobalCache := kit.GlobalCache
	kit.GlobalCache = nil
	t.Cleanup(func() { kit.GlobalCache = oldGlobalCache })
	core.InitMemoryCache()

	require.NoError(t, db.Session(&gorm.Session{SkipHooks: true}).Create(&[]models.App{
		{AppID: "api006-product-owner-a", UserID: "api006-product-owner-a", Name: "Owner A"},
		{AppID: "api006-product-owner-b", UserID: "api006-product-owner-b", Name: "Owner B"},
	}).Error)
	require.NoError(t, db.Create(&[]models.Product{
		{ProductID: "api006-product-a-1", AppID: "api006-product-owner-a", Name: "Owner A Product", Type: models.ProductTypeTime, Price: 10, Status: models.ProductStatusActive},
		{ProductID: "api006-product-b-1", AppID: "api006-product-owner-b", Name: "Owner B Product 1", Type: models.ProductTypeTime, Price: 10, Status: models.ProductStatusActive},
		{ProductID: "api006-product-b-2", AppID: "api006-product-owner-b", Name: "Owner B Product 2", Type: models.ProductTypeTime, Price: 10, Status: models.ProductStatusActive},
	}).Error)

	ownerAResult, err := service.ListProductsWithCache("api006-product-owner-a", AdminProductFilters{}, 1, 20)
	require.NoError(t, err)
	require.Equal(t, int64(1), ownerAResult.Total)

	ownerBResult, err := service.ListProductsWithCache("api006-product-owner-b", AdminProductFilters{}, 1, 20)
	require.NoError(t, err)
	require.Equal(t, int64(2), ownerBResult.Total)

	require.NoError(t, db.Session(&gorm.Session{SkipHooks: true}).Create(&models.App{AppID: "api006-product-owner-a-new", UserID: "api006-product-owner-a", Name: "Owner A New"}).Error)
	require.NoError(t, db.Create(&models.Product{ProductID: "api006-product-a-2", AppID: "api006-product-owner-a-new", Name: "Owner A Product 2", Type: models.ProductTypeTime, Price: 10, Status: models.ProductStatusActive}).Error)

	changedScopeResult, err := service.ListProductsWithCache("api006-product-owner-a", AdminProductFilters{}, 1, 20)
	require.NoError(t, err)
	require.Equal(t, int64(2), changedScopeResult.Total)
}

func TestAPI006ListProductsWithCacheRejectsForeignAppAndDoesNotCacheEmptyScope(t *testing.T) {
	db := setupAdminProductServiceTestDB(t)
	service := NewAdminProductService(db)
	oldGlobalCache := kit.GlobalCache
	kit.GlobalCache = nil
	t.Cleanup(func() { kit.GlobalCache = oldGlobalCache })
	core.InitMemoryCache()

	require.NoError(t, db.Session(&gorm.Session{SkipHooks: true}).Create(&models.App{AppID: "api006-product-foreign", UserID: "api006-product-other-owner", Name: "Other Owner"}).Error)
	require.NoError(t, db.Create(&models.Product{ProductID: "api006-product-foreign-product", AppID: "api006-product-foreign", Name: "Foreign Product", Type: models.ProductTypeTime, Price: 10, Status: models.ProductStatusActive}).Error)

	foreignUncachedResult, err := service.ListProducts("api006-product-requester", AdminProductFilters{AppID: "api006-product-foreign"}, 1, 20)
	require.NoError(t, err)
	require.Zero(t, foreignUncachedResult.Total)
	require.Empty(t, foreignUncachedResult.Items)

	foreignResult, err := service.ListProductsWithCache("api006-product-requester", AdminProductFilters{AppID: "api006-product-foreign"}, 1, 20)
	require.NoError(t, err)
	require.Zero(t, foreignResult.Total)
	require.Empty(t, foreignResult.Items)

	emptyScopeResult, err := service.ListProductsWithCache("api006-product-new-owner", AdminProductFilters{}, 1, 20)
	require.NoError(t, err)
	require.Zero(t, emptyScopeResult.Total)
	require.Empty(t, emptyScopeResult.Items)
	cachePressure := core.GetMemoryCachePressureStats("products:scope:")
	require.Zero(t, cachePressure.PrefixCounts["products:scope:"])

	require.NoError(t, db.Session(&gorm.Session{SkipHooks: true}).Create(&models.App{AppID: "api006-product-new-owner-app", UserID: "api006-product-new-owner", Name: "New Owner App"}).Error)
	require.NoError(t, db.Create(&models.Product{ProductID: "api006-product-new-owner-product", AppID: "api006-product-new-owner-app", Name: "New Owner Product", Type: models.ProductTypeTime, Price: 10, Status: models.ProductStatusActive}).Error)

	populatedScopeResult, err := service.ListProductsWithCache("api006-product-new-owner", AdminProductFilters{}, 1, 20)
	require.NoError(t, err)
	require.Equal(t, int64(1), populatedScopeResult.Total)
}

func TestAPI006ProductWritesInvalidateScopedListCache(t *testing.T) {
	db := setupAdminProductServiceTestDB(t)
	service := NewAdminProductService(db)
	oldGlobalCache := kit.GlobalCache
	kit.GlobalCache = nil
	t.Cleanup(func() { kit.GlobalCache = oldGlobalCache })
	core.InitMemoryCache()

	const ownerID = "api006-product-write-owner"
	const appID = "api006-product-write-app"
	require.NoError(t, db.Session(&gorm.Session{SkipHooks: true}).Create(&models.App{AppID: appID, UserID: ownerID, Name: "Write App"}).Error)
	product := &models.Product{ProductID: "api006-product-write-existing", AppID: appID, Name: "API006 Old Product", Type: models.ProductTypeTime, TimeValue: 43200, Price: 10, Status: models.ProductStatusActive}
	require.NoError(t, db.Create(product).Error)

	createdFilter := AdminProductFilters{Keyword: "Created"}
	beforeCreate, err := service.ListProductsWithCache(ownerID, createdFilter, 1, 20)
	require.NoError(t, err)
	require.Zero(t, beforeCreate.Total)
	_, err = service.CreateProduct(AdminProductCreateInput{AppID: appID, Name: "API006 Created Product", Type: models.ProductTypeTime, TimeValue: 43200, Price: 10})
	require.NoError(t, err)
	afterCreate, err := service.ListProductsWithCache(ownerID, createdFilter, 1, 20)
	require.NoError(t, err)
	require.Equal(t, int64(1), afterCreate.Total)

	oldNameFilter := AdminProductFilters{Keyword: "Old"}
	beforeUpdate, err := service.ListProductsWithCache(ownerID, oldNameFilter, 1, 20)
	require.NoError(t, err)
	require.Equal(t, int64(1), beforeUpdate.Total)
	newName := "API006 Updated Product"
	updatedProduct, err := service.UpdateProduct(product, AdminProductUpdateInput{Name: &newName})
	require.NoError(t, err)
	afterUpdate, err := service.ListProductsWithCache(ownerID, oldNameFilter, 1, 20)
	require.NoError(t, err)
	require.Zero(t, afterUpdate.Total)

	activeFilter := AdminProductFilters{Status: models.ProductStatusActive}
	beforeStatusChange, err := service.ListProductsWithCache(ownerID, activeFilter, 1, 20)
	require.NoError(t, err)
	require.Equal(t, int64(2), beforeStatusChange.Total)
	require.NoError(t, service.UpdateProductStatus(updatedProduct, models.ProductStatusInactive))
	afterStatusChange, err := service.ListProductsWithCache(ownerID, activeFilter, 1, 20)
	require.NoError(t, err)
	require.Equal(t, int64(1), afterStatusChange.Total)

	allProducts := AdminProductFilters{}
	beforeDelete, err := service.ListProductsWithCache(ownerID, allProducts, 1, 20)
	require.NoError(t, err)
	require.Equal(t, int64(2), beforeDelete.Total)
	require.NoError(t, service.DeleteProduct(updatedProduct))
	afterDelete, err := service.ListProductsWithCache(ownerID, allProducts, 1, 20)
	require.NoError(t, err)
	require.Equal(t, int64(1), afterDelete.Total)
}

func TestAdminProductServiceRejectsScopedCacheFromPreviousGeneration(t *testing.T) {
	db := setupAdminProductServiceTestDB(t)
	service := NewAdminProductService(db)
	oldGlobalCache := kit.GlobalCache
	kit.GlobalCache = nil
	t.Cleanup(func() { kit.GlobalCache = oldGlobalCache })
	core.InitMemoryCache()

	const ownerID = "web062-cache-owner"
	const appID = "web062-cache-app"
	require.NoError(t, db.Session(&gorm.Session{SkipHooks: true}).Create(&models.App{AppID: appID, UserID: ownerID, Name: "Web 062"}).Error)
	require.NoError(t, db.Create(&models.Product{ProductID: "web062-cache-product", AppID: appID, Name: "Fresh", Type: models.ProductTypeTime, Price: 1, Status: models.ProductStatusActive}).Error)

	filters := AdminProductFilters{AppID: appID}
	cacheKey := productScopeCacheKey(ownerID, []string{appID}, filters, 1, 20)
	require.NoError(t, core.CacheSet(productListCacheGenerationKey(appID), "generation-new", time.Hour))
	require.NoError(t, core.CacheSet(cacheKey, adminProductListCacheEntry{
		Generation: "generation-old",
		Result:     &AdminProductListResult{Total: 1, Items: []models.Product{{Name: "Stale"}}},
	}, time.Hour))

	result, err := service.ListProductsWithCache(ownerID, filters, 1, 20)
	require.NoError(t, err)
	require.Equal(t, "Fresh", result.Items[0].Name)
}
