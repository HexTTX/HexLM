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
