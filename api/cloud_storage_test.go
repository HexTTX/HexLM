/******************************************************************************
 *  File: api/cloud_storage_test.go
 *  Description: Unit tests for cloud_storage module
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

package api

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"hexlm/config"
	"hexlm/database/core"
	"hexlm/database/models"
	"hexlm/internal/kit"

	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
	"gorm.io/gorm"
)

type cloudStorageAPITestEnv struct {
	db          *gorm.DB
	storageRoot string
	ownerID     string
}

func setupCloudStorageAPITestEnv(t *testing.T) *cloudStorageAPITestEnv {
	t.Helper()

	gin.SetMode(gin.TestMode)

	oldDB := core.DB
	oldConfig := config.ConfigData
	oldLogger := kit.Logger
	oldSugaredLogger := kit.SugaredLogger
	oldInstalled := core.IsRuntimeInstalled()

	t.Cleanup(func() {
		if core.DB != nil {
			if sqlDB, err := core.DB.DB(); err == nil {
				_ = sqlDB.Close()
			}
		}
		core.DB = oldDB
		config.ConfigData = oldConfig
		kit.Logger = oldLogger
		kit.SugaredLogger = oldSugaredLogger
		core.SetRuntimeInstalled(oldInstalled)
	})

	config.ConfigData = config.DefaultConfig()
	core.SetRuntimeInstalled(true)
	kit.Logger = zap.NewNop()
	kit.SugaredLogger = kit.Logger.Sugar()

	db, err := gorm.Open(sqlite.Open(fmt.Sprintf("file:%s?mode=memory&cache=shared", t.Name())), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(
		&models.App{},
		&models.CloudStorage{},
		&models.AppFileCleanupTask{},
		&models.OperationLog{},
	))
	require.NoError(t, db.Exec("CREATE UNIQUE INDEX idx_cloud_storage_owner_app_path ON cloud_storage(user_id, app_id, path)").Error)
	core.DB = db

	storageRoot := filepath.Join(t.TempDir(), "storage")
	require.NoError(t, os.MkdirAll(storageRoot, 0755))
	t.Setenv("STORAGE_PATH", storageRoot)

	ownerID := "owner-cloud-storage"
	require.NoError(t, db.Create(&models.App{
		AppID:  "app-cloud-storage",
		UserID: ownerID,
		Name:   "Cloud Storage App",
		Status: "active",
	}).Error)

	return &cloudStorageAPITestEnv{db: db, storageRoot: storageRoot, ownerID: ownerID}
}

// invokeHandler runs a handler on a JSON request; setup prepares the context first.
func invokeHandler(t *testing.T, handler gin.HandlerFunc, method, path string, body any, setup func(*gin.Context)) *httptest.ResponseRecorder {
	t.Helper()

	var reqBody []byte
	var err error
	if body != nil {
		reqBody, err = json.Marshal(body)
		require.NoError(t, err)
	}

	req := httptest.NewRequest(method, path, bytes.NewReader(reqBody))
	req.Header.Set("Content-Type", "application/json")

	recorder := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(recorder)
	c.Request = req
	if setup != nil {
		setup(c)
	}

	handler(c)
	return recorder
}

func TestResolveCloudStoragePathAcceptsSafeRelativePath(t *testing.T) {
	env := setupCloudStorageAPITestEnv(t)

	resolved, err := resolveCloudStoragePath("apps/app-cloud-storage/files/asset.txt")

	require.NoError(t, err)
	require.Equal(t, filepath.Join(env.storageRoot, "apps", "app-cloud-storage", "files", "asset.txt"), resolved)
}

func TestCalculateFileHashUsesSHA256(t *testing.T) {
	path := filepath.Join(t.TempDir(), "content.txt")
	require.NoError(t, os.WriteFile(path, []byte("hello"), 0600))

	hash, err := calculateFileHash(path)
	require.NoError(t, err)
	require.Equal(t, "2cf24dba5fb0a30e26e83b2ac5b9e29e1b161e5c1fa7425e73043362938b9824", hash)
}

func TestCalculateFileHashReturnsOpenErrors(t *testing.T) {
	_, err := calculateFileHash(filepath.Join(t.TempDir(), "missing.txt"))
	require.Error(t, err)
}

func TestResolveCloudStoragePathRejectsUnsafePaths(t *testing.T) {
	setupCloudStorageAPITestEnv(t)

	absolutePath := filepath.Join(t.TempDir(), "outside.txt")
	cases := []string{
		"",
		".",
		"..",
		filepath.Join("..", "outside.txt"),
		"apps/../outside.txt",
		absolutePath,
	}

	for _, path := range cases {
		t.Run(path, func(t *testing.T) {
			_, err := resolveCloudStoragePath(path)
			require.Error(t, err)
		})
	}
}

func TestDeleteCloudStorageFileDoesNotRemovePathOutsideStorageRoot(t *testing.T) {
	env := setupCloudStorageAPITestEnv(t)
	outsidePath := filepath.Join(filepath.Dir(env.storageRoot), "outside.txt")
	require.NoError(t, os.WriteFile(outsidePath, []byte("do not delete"), 0644))

	item := models.CloudStorage{
		ID:     "unsafe-storage-file",
		UserID: env.ownerID,
		AppID:  "app-cloud-storage",
		Name:   "unsafe.txt",
		Path:   filepath.Join("..", "outside.txt"),
	}
	require.NoError(t, env.db.Create(&item).Error)

	recorder := invokeHandler(t, DeleteCloudStorageFile, http.MethodDelete, "/cloud/storage/unsafe-storage-file", nil, func(c *gin.Context) {
		c.Set("user_id", env.ownerID)
		c.Params = gin.Params{{Key: "id", Value: item.ID}}
	})

	require.Equal(t, http.StatusAccepted, recorder.Code)
	require.FileExists(t, outsidePath)

	var count int64
	require.NoError(t, env.db.Model(&models.CloudStorage{}).Where("id = ?", item.ID).Count(&count).Error)
	require.Zero(t, count)
	var task models.AppFileCleanupTask
	require.NoError(t, env.db.Where("resource_key = ?", item.ID).First(&task).Error)
	require.Equal(t, models.AppFileCleanupStatusTerminal, task.Status)
}

func TestDeleteCloudStorageFileDoesNotReportSuccessWhenPhysicalDeleteFails(t *testing.T) {
	env := setupCloudStorageAPITestEnv(t)
	storageDir := filepath.Join(env.storageRoot, "apps", "app-cloud-storage", "assets", "non-empty")
	require.NoError(t, os.MkdirAll(storageDir, 0755))
	require.NoError(t, os.WriteFile(filepath.Join(storageDir, "child.txt"), []byte("keep"), 0600))

	item := models.CloudStorage{
		ID:       "storage-physical-delete-failure",
		UserID:   env.ownerID,
		AppID:    "app-cloud-storage",
		Name:     "non-empty",
		Path:     "apps/app-cloud-storage/assets/non-empty",
		Category: "document",
	}
	require.NoError(t, env.db.Create(&item).Error)

	response := invokeHandler(t, DeleteCloudStorageFile, http.MethodDelete, "/cloud/storage/"+item.ID, nil, func(c *gin.Context) {
		c.Set("user_id", env.ownerID)
		c.Params = gin.Params{{Key: "id", Value: item.ID}}
	})
	require.Equal(t, http.StatusAccepted, response.Code)
	require.DirExists(t, storageDir)
	require.FileExists(t, filepath.Join(storageDir, "child.txt"))

	var remaining, successfulAudits, failedAudits int64
	require.NoError(t, env.db.Unscoped().Model(&models.CloudStorage{}).Where("id = ? AND deleted_at IS NULL", item.ID).Count(&remaining).Error)
	require.NoError(t, env.db.Model(&models.OperationLog{}).Where("module = ? AND action = ? AND target_id = ? AND success = ?", "cloud_storage", "delete", item.ID, true).Count(&successfulAudits).Error)
	require.NoError(t, env.db.Model(&models.OperationLog{}).Where("module = ? AND action = ? AND target_id = ? AND success = ?", "cloud_storage", "delete", item.ID, false).Count(&failedAudits).Error)
	require.Zero(t, remaining)
	require.EqualValues(t, 1, successfulAudits)
	require.Zero(t, failedAudits)
	var cleanupTask models.AppFileCleanupTask
	require.NoError(t, env.db.Where("resource_key = ?", item.ID).First(&cleanupTask).Error)
	require.Equal(t, models.AppFileCleanupStatusFailed, cleanupTask.Status)
}

func TestDeleteCloudStorageFileDoesNotReportSuccessWhenIndexDeleteFails(t *testing.T) {
	env := setupCloudStorageAPITestEnv(t)
	storagePath := filepath.Join(env.storageRoot, "apps", "app-cloud-storage", "assets", "delete-failure.txt")
	require.NoError(t, os.MkdirAll(filepath.Dir(storagePath), 0755))
	require.NoError(t, os.WriteFile(storagePath, []byte("remove"), 0600))

	item := models.CloudStorage{
		ID:       "storage-index-delete-failure",
		UserID:   env.ownerID,
		AppID:    "app-cloud-storage",
		Name:     "delete-failure.txt",
		Path:     "apps/app-cloud-storage/assets/delete-failure.txt",
		Category: "document",
	}
	require.NoError(t, env.db.Create(&item).Error)
	failNextDelete := true
	require.NoError(t, env.db.Callback().Delete().Before("gorm:delete").Register("test:fail-first-cloud-storage-index-delete", func(tx *gorm.DB) {
		if failNextDelete {
			failNextDelete = false
			_ = tx.AddError(errors.New("forced cloud storage index deletion failure"))
		}
	}))

	response := invokeHandler(t, DeleteCloudStorageFile, http.MethodDelete, "/cloud/storage/"+item.ID, nil, func(c *gin.Context) {
		c.Set("user_id", env.ownerID)
		c.Params = gin.Params{{Key: "id", Value: item.ID}}
	})
	require.Equal(t, http.StatusInternalServerError, response.Code)
	require.FileExists(t, storagePath)

	var remaining, successfulAudits, failedAudits int64
	require.NoError(t, env.db.Unscoped().Model(&models.CloudStorage{}).Where("id = ? AND deleted_at IS NULL", item.ID).Count(&remaining).Error)
	require.NoError(t, env.db.Model(&models.OperationLog{}).Where("module = ? AND action = ? AND target_id = ? AND success = ?", "cloud_storage", "delete", item.ID, true).Count(&successfulAudits).Error)
	require.NoError(t, env.db.Model(&models.OperationLog{}).Where("module = ? AND action = ? AND target_id = ? AND success = ?", "cloud_storage", "delete", item.ID, false).Count(&failedAudits).Error)
	require.EqualValues(t, 1, remaining)
	require.Zero(t, successfulAudits)
	require.EqualValues(t, 1, failedAudits)

	retryResponse := invokeHandler(t, DeleteCloudStorageFile, http.MethodDelete, "/cloud/storage/"+item.ID, nil, func(c *gin.Context) {
		c.Set("user_id", env.ownerID)
		c.Params = gin.Params{{Key: "id", Value: item.ID}}
	})
	require.Equal(t, http.StatusOK, retryResponse.Code)

	require.NoError(t, env.db.Model(&models.CloudStorage{}).Where("id = ?", item.ID).Count(&remaining).Error)
	require.NoError(t, env.db.Model(&models.OperationLog{}).Where("module = ? AND action = ? AND target_id = ? AND success = ?", "cloud_storage", "delete", item.ID, true).Count(&successfulAudits).Error)
	require.Zero(t, remaining)
	require.EqualValues(t, 1, successfulAudits)
}

func TestSyncCloudStorageStoresOnlySafeRelativePaths(t *testing.T) {
	env := setupCloudStorageAPITestEnv(t)
	filePath := filepath.Join(env.storageRoot, "apps", "app-cloud-storage", "assets", "logo.txt")
	require.NoError(t, os.MkdirAll(filepath.Dir(filePath), 0755))
	require.NoError(t, os.WriteFile(filePath, []byte("logo"), 0644))

	recorder := invokeHandler(t, SyncCloudStorage, http.MethodPost, "/cloud/storage/sync?app_id=app-cloud-storage", nil, func(c *gin.Context) {
		c.Set("user_id", env.ownerID)
	})

	require.Equal(t, http.StatusOK, recorder.Code)
	var payload map[string]any
	require.NoError(t, json.Unmarshal(recorder.Body.Bytes(), &payload))
	require.Equal(t, float64(1), payload["files_added"])

	var item models.CloudStorage
	require.NoError(t, env.db.Where("name = ?", "logo.txt").First(&item).Error)
	require.Equal(t, "apps/app-cloud-storage/assets/logo.txt", item.Path)
	require.NotContains(t, item.Path, "..")
	require.False(t, filepath.IsAbs(item.Path))
	require.Equal(t, "app-cloud-storage", item.AppID)
	require.Equal(t, env.ownerID, item.UserID)
}

func TestSyncCloudStorageReconcilesMissingIndexesAndAuditsActualCount(t *testing.T) {
	env := setupCloudStorageAPITestEnv(t)
	retainedPath := filepath.Join(env.storageRoot, "apps", "app-cloud-storage", "assets", "retained.txt")
	require.NoError(t, os.MkdirAll(filepath.Dir(retainedPath), 0755))
	require.NoError(t, os.WriteFile(retainedPath, []byte("retained"), 0600))

	previousScan := time.Now().Add(-time.Hour).UTC()
	require.NoError(t, env.db.Create(&[]models.CloudStorage{
		{
			ID:        "storage-retained",
			UserID:    env.ownerID,
			AppID:     "app-cloud-storage",
			Name:      "retained.txt",
			Path:      "apps/app-cloud-storage/assets/retained.txt",
			Category:  "document",
			UpdatedAt: previousScan,
		},
		{
			ID:        "storage-stale",
			UserID:    env.ownerID,
			AppID:     "app-cloud-storage",
			Name:      "stale.txt",
			Path:      "apps/app-cloud-storage/assets/stale.txt",
			Category:  "document",
			UpdatedAt: previousScan,
		},
		{
			ID:        "storage-foreign",
			UserID:    "other-owner",
			AppID:     "app-cloud-storage",
			Name:      "foreign.txt",
			Path:      "apps/app-cloud-storage/assets/foreign.txt",
			Category:  "document",
			UpdatedAt: previousScan,
		},
		{
			ID:        "storage-other-app",
			UserID:    env.ownerID,
			AppID:     "other-app",
			Name:      "other-app.txt",
			Path:      "apps/other-app/assets/other-app.txt",
			Category:  "document",
			UpdatedAt: previousScan,
		},
	}).Error)

	response := invokeHandler(t, SyncCloudStorage, http.MethodPost, "/cloud/storage/sync?app_id=app-cloud-storage", nil, func(c *gin.Context) {
		c.Set("user_id", env.ownerID)
	})
	require.Equal(t, http.StatusOK, response.Code)

	var payload map[string]any
	require.NoError(t, json.Unmarshal(response.Body.Bytes(), &payload))
	require.Equal(t, float64(0), payload["files_added"])
	require.Equal(t, float64(1), payload["files_removed"])

	var retained, stale, foreign, otherApp int64
	require.NoError(t, env.db.Model(&models.CloudStorage{}).Where("id = ?", "storage-retained").Count(&retained).Error)
	require.NoError(t, env.db.Model(&models.CloudStorage{}).Where("id = ?", "storage-stale").Count(&stale).Error)
	require.NoError(t, env.db.Model(&models.CloudStorage{}).Where("id = ?", "storage-foreign").Count(&foreign).Error)
	require.NoError(t, env.db.Model(&models.CloudStorage{}).Where("id = ?", "storage-other-app").Count(&otherApp).Error)
	require.EqualValues(t, 1, retained)
	require.Zero(t, stale)
	require.EqualValues(t, 1, foreign)
	require.EqualValues(t, 1, otherApp)

	var audit models.OperationLog
	require.NoError(t, env.db.Where("user_id = ? AND app_id = ? AND module = ? AND action = ?", env.ownerID, "app-cloud-storage", "cloud_storage", "sync").First(&audit).Error)
	require.True(t, audit.Success)
	require.Contains(t, audit.Detail, "新增 0 个，移除 1 个")
}

func TestCloudStorageRequiresAppScopeBeforeReadOrSync(t *testing.T) {
	tests := []struct {
		name    string
		handler gin.HandlerFunc
		method  string
		path    string
	}{
		{name: "list", handler: GetCloudStorageFiles, method: http.MethodGet, path: "/cloud/storage"},
		{name: "stats", handler: GetCloudStorageStats, method: http.MethodGet, path: "/cloud/storage/stats"},
		{name: "sync", handler: SyncCloudStorage, method: http.MethodPost, path: "/cloud/storage/sync"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			env := setupCloudStorageAPITestEnv(t)
			filePath := filepath.Join(env.storageRoot, "apps", "app-cloud-storage", "assets", "scope.txt")
			require.NoError(t, os.MkdirAll(filepath.Dir(filePath), 0755))
			require.NoError(t, os.WriteFile(filePath, []byte("scope"), 0600))

			response := invokeHandler(t, tc.handler, tc.method, tc.path, nil, func(c *gin.Context) {
				c.Set("user_id", env.ownerID)
			})
			require.Equal(t, http.StatusBadRequest, response.Code)

			var storageCount int64
			require.NoError(t, env.db.Model(&models.CloudStorage{}).Count(&storageCount).Error)
			require.Zero(t, storageCount)

			var operationCount int64
			require.NoError(t, env.db.Model(&models.OperationLog{}).Count(&operationCount).Error)
			require.Zero(t, operationCount)
		})
	}
}

func TestSyncCloudStorageStaysWithinOwnedApplication(t *testing.T) {
	env := setupCloudStorageAPITestEnv(t)
	foreignAppID := "foreign-cloud-storage-app"
	require.NoError(t, env.db.Create(&models.App{
		AppID:  foreignAppID,
		UserID: "foreign-cloud-storage-owner",
		Name:   "Foreign Cloud Storage App",
		Status: "active",
	}).Error)

	ownedPath := filepath.Join(env.storageRoot, "apps", "app-cloud-storage", "assets", "owned.txt")
	foreignPath := filepath.Join(env.storageRoot, "apps", foreignAppID, "assets", "foreign.txt")
	require.NoError(t, os.MkdirAll(filepath.Dir(ownedPath), 0755))
	require.NoError(t, os.MkdirAll(filepath.Dir(foreignPath), 0755))
	require.NoError(t, os.WriteFile(ownedPath, []byte("owned"), 0600))
	require.NoError(t, os.WriteFile(foreignPath, []byte("foreign"), 0600))

	foreignResponse := invokeHandler(t, SyncCloudStorage, http.MethodPost, "/cloud/storage/sync?app_id="+foreignAppID, nil, func(c *gin.Context) {
		c.Set("user_id", env.ownerID)
	})
	require.Equal(t, http.StatusForbidden, foreignResponse.Code)

	ownedResponse := invokeHandler(t, SyncCloudStorage, http.MethodPost, "/cloud/storage/sync?app_id=app-cloud-storage", nil, func(c *gin.Context) {
		c.Set("user_id", env.ownerID)
	})
	require.Equal(t, http.StatusOK, ownedResponse.Code)

	var ownedCount int64
	require.NoError(t, env.db.Model(&models.CloudStorage{}).
		Where("user_id = ? AND app_id = ? AND path = ?", env.ownerID, "app-cloud-storage", "apps/app-cloud-storage/assets/owned.txt").
		Count(&ownedCount).Error)
	require.EqualValues(t, 1, ownedCount)

	var foreignCount int64
	require.NoError(t, env.db.Model(&models.CloudStorage{}).Where("path = ?", "apps/"+foreignAppID+"/assets/foreign.txt").Count(&foreignCount).Error)
	require.Zero(t, foreignCount)
}

func TestCloudStorageRejectsLegacyUnscopedMutations(t *testing.T) {
	tests := []struct {
		name    string
		handler gin.HandlerFunc
		method  string
		body    any
	}{
		{name: "update", handler: UpdateCloudStorage, method: http.MethodPut, body: map[string]string{"name": "changed.txt"}},
		{name: "delete", handler: DeleteCloudStorageFile, method: http.MethodDelete},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			env := setupCloudStorageAPITestEnv(t)
			foreignPath := filepath.Join(env.storageRoot, "apps", "foreign-app", "legacy.txt")
			require.NoError(t, os.MkdirAll(filepath.Dir(foreignPath), 0755))
			require.NoError(t, os.WriteFile(foreignPath, []byte("foreign"), 0600))

			item := models.CloudStorage{
				ID:     "legacy-unscoped-" + tc.name,
				UserID: env.ownerID,
				AppID:  "",
				Name:   "legacy.txt",
				Path:   "apps/foreign-app/legacy.txt",
			}
			require.NoError(t, env.db.Create(&item).Error)

			response := invokeHandler(t, tc.handler, tc.method, "/cloud/storage/"+item.ID, tc.body, func(c *gin.Context) {
				c.Set("user_id", env.ownerID)
				c.Params = gin.Params{{Key: "id", Value: item.ID}}
			})
			require.Equal(t, http.StatusBadRequest, response.Code)
			require.FileExists(t, foreignPath)

			var stored models.CloudStorage
			require.NoError(t, env.db.First(&stored, "id = ?", item.ID).Error)
			require.Equal(t, "legacy.txt", stored.Name)
		})
	}
}
