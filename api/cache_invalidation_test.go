/******************************************************************************
 *  File: api/cache_invalidation_test.go
 *  Description: Unit tests for cache_invalidation module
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
	"errors"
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

type apiCacheRecorder struct {
	deleted []string
}

func (c *apiCacheRecorder) Get(string) (string, error) {
	return "", errors.New("cache miss")
}

func (c *apiCacheRecorder) Set(string, string, time.Duration) error {
	return nil
}

func (c *apiCacheRecorder) Delete(key string) error {
	c.deleted = append(c.deleted, key)
	return nil
}

func (c *apiCacheRecorder) requireDeleted(t *testing.T, keys ...string) {
	t.Helper()
	require.Subset(t, c.deleted, keys)
}

func setupCacheInvalidationAPITest(t *testing.T) (*gorm.DB, *apiCacheRecorder) {
	t.Helper()
	gin.SetMode(gin.TestMode)

	oldDB := core.DB
	oldCache := core.Cache
	oldLogger := kit.Logger
	oldSugaredLogger := kit.SugaredLogger
	cache := &apiCacheRecorder{}
	t.Cleanup(func() {
		if core.DB != nil {
			if sqlDB, err := core.DB.DB(); err == nil {
				require.NoError(t, sqlDB.Close())
			}
		}
		core.DB = oldDB
		core.Cache = oldCache
		kit.Logger = oldLogger
		kit.SugaredLogger = oldSugaredLogger
	})
	require.NoError(t, kit.InitLogger("", "error", false))

	db, err := gorm.Open(sqlite.Open("file:"+t.Name()+"?mode=memory&cache=shared"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&models.App{}, &models.ShopLink{}, &models.AppVersion{}, &models.AppFileCleanupTask{}, &models.Announcement{}, &models.OperationLog{}))
	core.DB = db
	core.Cache = cache
	return db, cache
}

func cacheInvalidationRouter() *gin.Engine {
	router := gin.New()
	router.Use(func(c *gin.Context) {
		c.Set("user_id", "cache-owner")
		c.Next()
	})
	router.PUT("/apps/:id/status", UpdateAppStatus)
	router.DELETE("/apps/:id", DeleteApp)
	router.DELETE("/versions/:id", DeleteVersion)
	router.POST("/announcements/:id/publish", PublishAnnouncement)
	return router
}

func seedCacheInvalidationApp(t *testing.T, db *gorm.DB, appID string) {
	t.Helper()
	require.NoError(t, db.Session(&gorm.Session{SkipHooks: true}).Create(&models.App{
		AppID:          appID,
		UserID:         "cache-owner",
		Name:           appID,
		Status:         "active",
		EncryptionMode: "stone",
	}).Error)
}

func TestUpdateAppStatusInvalidatesClientAuthCaches(t *testing.T) {
	db, cache := setupCacheInvalidationAPITest(t)
	seedCacheInvalidationApp(t, db, "app-status-cache")

	resp := performJSONRequest(t, cacheInvalidationRouter(), http.MethodPut, "/apps/app-status-cache/status", map[string]any{"status": "inactive"}, nil)
	require.Equal(t, http.StatusOK, resp.Code)

	cache.requireDeleted(t,
		core.AppCachePrefix+"app-status-cache",
		core.ClientConfigCachePrefix+"app-status-cache",
	)
}

func TestDeleteAppInvalidatesClientAuthCaches(t *testing.T) {
	db, cache := setupCacheInvalidationAPITest(t)
	seedCacheInvalidationApp(t, db, "app-delete-cache")

	resp := performJSONRequest(t, cacheInvalidationRouter(), http.MethodDelete, "/apps/app-delete-cache", nil, nil)
	require.Equal(t, http.StatusOK, resp.Code)

	cache.requireDeleted(t,
		core.AppCachePrefix+"app-delete-cache",
		core.ClientConfigCachePrefix+"app-delete-cache",
	)
}

func TestDeleteVersionInvalidatesLightweightVersionCaches(t *testing.T) {
	db, cache := setupCacheInvalidationAPITest(t)
	seedCacheInvalidationApp(t, db, "app-version-cache")
	require.NoError(t, db.Create(&models.AppVersion{
		ID:         "version-cache-delete",
		AppID:      "app-version-cache",
		UserID:     "cache-owner",
		Version:    "v1.0.0",
		VersionKey: "version-secret",
		Status:     models.AppVersionStatusActive,
	}).Error)

	resp := performJSONRequest(t, cacheInvalidationRouter(), http.MethodDelete, "/versions/version-cache-delete", nil, nil)
	require.Equal(t, http.StatusOK, resp.Code)

	cache.requireDeleted(t,
		core.VersionKeyCachePrefix+"app-version-cache:version-secret",
		"version_id:app-version-cache:v1.0.0",
	)
}

func TestPublishAnnouncementInvalidatesClientConfigCache(t *testing.T) {
	db, cache := setupCacheInvalidationAPITest(t)
	seedCacheInvalidationApp(t, db, "app-ann-cache")
	require.NoError(t, db.Create(&models.Announcement{
		AnnouncementID: "announcement-cache-publish",
		AppID:          "app-ann-cache",
		UserID:         "cache-owner",
		Title:          "Notice",
		Content:        "Updated",
		Type:           models.AnnouncementTypePopup,
		Status:         models.AnnouncementStatusDraft,
		Category:       models.AnnouncementCategorySystem,
	}).Error)

	resp := performJSONRequest(t, cacheInvalidationRouter(), http.MethodPost, "/announcements/announcement-cache-publish/publish", nil, nil)
	require.Equal(t, http.StatusOK, resp.Code)

	cache.requireDeleted(t, core.ClientConfigCachePrefix+"app-ann-cache")
}
