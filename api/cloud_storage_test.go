package api

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"testing"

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
	))
	core.DB = db

	storageRoot := filepath.Join(t.TempDir(), "storage")
	require.NoError(t, os.MkdirAll(storageRoot, 0755))
	t.Setenv("STORAGE_PATH", storageRoot)

	ownerID := "owner-cloud-storage"
	require.NoError(t, db.Create(&models.App{
		AppID:          "app-cloud-storage",
		UserID:         ownerID,
		Name:           "Cloud Storage App",
		Status:         "active",
		EncryptionMode: "lightweight",
	}).Error)

	return &cloudStorageAPITestEnv{db: db, storageRoot: storageRoot, ownerID: ownerID}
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

	require.Equal(t, "2cf24dba5fb0a30e26e83b2ac5b9e29e1b161e5c1fa7425e73043362938b9824", calculateFileHash(path))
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

	require.Equal(t, http.StatusOK, recorder.Code)
	require.FileExists(t, outsidePath)

	var count int64
	require.NoError(t, env.db.Model(&models.CloudStorage{}).Where("id = ?", item.ID).Count(&count).Error)
	require.Zero(t, count)
}

func TestSyncCloudStorageStoresOnlySafeRelativePaths(t *testing.T) {
	env := setupCloudStorageAPITestEnv(t)
	filePath := filepath.Join(env.storageRoot, "apps", "app-cloud-storage", "assets", "logo.txt")
	require.NoError(t, os.MkdirAll(filepath.Dir(filePath), 0755))
	require.NoError(t, os.WriteFile(filePath, []byte("logo"), 0644))

	recorder := invokeHandler(t, SyncCloudStorage, http.MethodPost, "/cloud/storage/sync", nil, func(c *gin.Context) {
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
}
