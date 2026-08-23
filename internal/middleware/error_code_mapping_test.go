/******************************************************************************
 *  File: internal/middleware/error_code_mapping_test.go
 *  Description: Unit tests for error_code_mapping module
 *  
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-08-22
 *  
 *  Dependencies: none
 *  
 *  Notes:
 *    - (see code for details)
 *  
 *  (c) 2026 Devin Bell. All rights reserved.
 ******************************************************************************/

package middleware

import (
	"context"
	"testing"

	"hexlm/database/core"
	"hexlm/database/models"
	"hexlm/internal/kit"

	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func setupErrorCodeMappingMiddlewareTestDB(t *testing.T) *gorm.DB {
	t.Helper()

	db, err := gorm.Open(sqlite.Open("file:"+t.Name()+"?mode=memory&cache=shared"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&models.ErrorCodeMapping{}))
	return db
}

func TestGetErrorCodeMappingsCachesEmptyResults(t *testing.T) {
	db := setupErrorCodeMappingMiddlewareTestDB(t)
	oldDB := core.DB
	oldCache := kit.GlobalCache
	core.DB = db
	kit.GlobalCache = kit.NewCacheManager(kit.NewMemoryCache(), nil)
	t.Cleanup(func() {
		core.DB = oldDB
		kit.GlobalCache = oldCache
		if sqlDB, err := db.DB(); err == nil {
			_ = sqlDB.Close()
		}
	})

	mappings, err := getErrorCodeMappings("empty-app")
	require.NoError(t, err)
	require.Empty(t, mappings)

	var isEmpty bool
	require.NoError(t, kit.GlobalCache.Get(context.Background(), errorCodeMappingEmptyKey+"empty-app", &isEmpty))
	require.True(t, isEmpty)
}

func TestGetErrorCodeMappingsPreservesDatabaseErrors(t *testing.T) {
	db := setupErrorCodeMappingMiddlewareTestDB(t)
	oldDB := core.DB
	oldCache := kit.GlobalCache
	core.DB = db
	kit.GlobalCache = nil
	t.Cleanup(func() {
		core.DB = oldDB
		kit.GlobalCache = oldCache
		if sqlDB, err := db.DB(); err == nil {
			_ = sqlDB.Close()
		}
	})

	sqlDB, err := db.DB()
	require.NoError(t, err)
	require.NoError(t, sqlDB.Close())

	_, err = getErrorCodeMappings("broken-app")
	require.Error(t, err)
}

func TestApplyMappingWithContextHonorsCancellation(t *testing.T) {
	db := setupErrorCodeMappingMiddlewareTestDB(t)
	oldDB := core.DB
	oldCache := kit.GlobalCache
	core.DB = db
	kit.GlobalCache = nil
	t.Cleanup(func() {
		core.DB = oldDB
		kit.GlobalCache = oldCache
		if sqlDB, err := db.DB(); err == nil {
			_ = sqlDB.Close()
		}
	})

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	body := []byte(`{"code":100,"message":"ok"}`)
	require.Equal(t, body, ApplyMappingWithContext(ctx, "cancelled-app", body))
}

func TestRefreshMappingCacheUsesNewGeneration(t *testing.T) {
	db := setupErrorCodeMappingMiddlewareTestDB(t)
	oldDB := core.DB
	oldCache := kit.GlobalCache
	core.DB = db
	kit.GlobalCache = kit.NewCacheManager(kit.NewMemoryCache(), nil)
	t.Cleanup(func() {
		core.DB = oldDB
		kit.GlobalCache = oldCache
		if sqlDB, err := db.DB(); err == nil {
			_ = sqlDB.Close()
		}
	})

	require.NoError(t, db.Create(&models.ErrorCodeMapping{AppID: "versioned-app", OriginalCode: 100, MappedCode: 200}).Error)
	body := []byte(`{"code":100}`)
	require.JSONEq(t, `{"code":200}`, string(ApplyMappingWithContext(context.Background(), "versioned-app", body)))

	RefreshMappingCacheWithContext(context.Background(), "versioned-app")
	require.NoError(t, db.Model(&models.ErrorCodeMapping{}).Where("app_id = ? AND original_code = ?", "versioned-app", 100).Update("mapped_code", 300).Error)
	require.JSONEq(t, `{"code":300}`, string(ApplyMappingWithContext(context.Background(), "versioned-app", body)))
}
