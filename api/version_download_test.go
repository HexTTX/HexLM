package api

import (
	"bytes"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"hexlm/config"
	"hexlm/database/core"
	"hexlm/database/models"
	"hexlm/internal/middleware"

	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func setupVersionDownloadAPITestEnv(t *testing.T) *gorm.DB {
	t.Helper()

	gin.SetMode(gin.TestMode)
	oldDB := core.DB
	oldConfig := config.ConfigData
	oldConfigPath := config.ConfigPath

	tempDir := t.TempDir()
	config.ConfigPath = filepath.Join(tempDir, "config.yaml")
	config.ConfigData = config.DefaultConfig()
	config.ConfigData.Database.Path = filepath.Join(tempDir, "data", "test.db")

	db, err := gorm.Open(sqlite.Open("file:"+t.Name()+"?mode=memory&cache=shared"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&models.App{}, &models.AppVersion{}))
	core.DB = db

	t.Cleanup(func() {
		if sqlDB, err := db.DB(); err == nil {
			_ = sqlDB.Close()
		}
		core.DB = oldDB
		config.ConfigData = oldConfig
		config.ConfigPath = oldConfigPath
	})

	return db
}

func TestUploadVersionReturns413ForMultipartBodyLimit(t *testing.T) {
	db := setupVersionDownloadAPITestEnv(t)
	require.NoError(t, db.Create(&models.App{
		AppID:  "upload-limit-app",
		UserID: "upload-limit-owner",
		Name:   "Upload Limit",
		Status: "active",
	}).Error)

	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	file, err := writer.CreateFormFile("file", "version.zip")
	require.NoError(t, err)
	_, err = file.Write(bytes.Repeat([]byte("x"), 256))
	require.NoError(t, err)
	require.NoError(t, writer.Close())

	router := gin.New()
	router.POST("/apps/:id/versions/upload", middleware.RequestBodyLimit(128), func(c *gin.Context) {
		c.Set("user_id", "upload-limit-owner")
		UploadVersion(c)
	})
	request := httptest.NewRequest(http.MethodPost, "/apps/upload-limit-app/versions/upload", &body)
	request.Header.Set("Content-Type", writer.FormDataContentType())
	response := httptest.NewRecorder()

	router.ServeHTTP(response, request)

	require.Equal(t, http.StatusRequestEntityTooLarge, response.Code)
}

func TestDownloadVersionRejectsOtherOwnerFile(t *testing.T) {
	db := setupVersionDownloadAPITestEnv(t)
	appID := "download-owner-app"
	filename := "owner-package.zip"
	downloadURL := "/api/admin/versions/download/" + appID + "/" + filename

	require.NoError(t, db.Create(&models.App{
		AppID:  appID,
		UserID: "owner-a",
		Name:   "Download Owner App",
		Status: "active",
	}).Error)
	require.NoError(t, db.Create(&models.AppVersion{
		ID:          "version-owner-file",
		AppID:       appID,
		UserID:      "owner-a",
		Version:     "1.0.0",
		VersionCode: 100,
		DownloadURL: downloadURL,
		FileSize:    7,
		FileHash:    "hash",
		Status:      models.AppVersionStatusActive,
	}).Error)

	fileDir := filepath.Join(getVersionUploadDir(), appID)
	require.NoError(t, os.MkdirAll(fileDir, 0755))
	require.NoError(t, os.WriteFile(filepath.Join(fileDir, filename), []byte("package"), 0644))

	resp := invokeJSONHandler(t, DownloadVersion, http.MethodGet, downloadURL, nil, func(c *gin.Context, _ *http.Request) {
		c.Set("user_id", "owner-b")
		c.Params = gin.Params{
			{Key: "app_id", Value: appID},
			{Key: "filename", Value: filename},
		}
	})

	require.Equal(t, http.StatusForbidden, resp.Code)
}

func TestDownloadVersionAllowsOwnerRegisteredFile(t *testing.T) {
	db := setupVersionDownloadAPITestEnv(t)
	appID := "download-allowed-app"
	filename := "allowed-package.zip"
	downloadURL := "/api/admin/versions/download/" + appID + "/" + filename

	require.NoError(t, db.Create(&models.App{
		AppID:  appID,
		UserID: "owner-a",
		Name:   "Download Owner App",
		Status: "active",
	}).Error)
	require.NoError(t, db.Create(&models.AppVersion{
		ID:          "version-allowed-file",
		AppID:       appID,
		UserID:      "owner-a",
		Version:     "1.0.0",
		VersionCode: 100,
		DownloadURL: downloadURL,
		FileSize:    7,
		FileHash:    "hash",
		Status:      models.AppVersionStatusActive,
	}).Error)

	fileDir := filepath.Join(getVersionUploadDir(), appID)
	require.NoError(t, os.MkdirAll(fileDir, 0755))
	require.NoError(t, os.WriteFile(filepath.Join(fileDir, filename), []byte("package"), 0644))

	resp := invokeJSONHandler(t, DownloadVersion, http.MethodGet, downloadURL, nil, func(c *gin.Context, _ *http.Request) {
		c.Set("user_id", "owner-a")
		c.Params = gin.Params{
			{Key: "app_id", Value: appID},
			{Key: "filename", Value: filename},
		}
	})

	require.Equal(t, http.StatusOK, resp.Code)
	require.Equal(t, "package", resp.Body.String())
}

func TestDownloadVersionRejectsUnregisteredLocalFile(t *testing.T) {
	db := setupVersionDownloadAPITestEnv(t)
	appID := "download-unregistered-app"
	filename := "unregistered.zip"

	require.NoError(t, db.Create(&models.App{
		AppID:  appID,
		UserID: "owner-a",
		Name:   "Download Owner App",
		Status: "active",
	}).Error)

	fileDir := filepath.Join(getVersionUploadDir(), appID)
	require.NoError(t, os.MkdirAll(fileDir, 0755))
	require.NoError(t, os.WriteFile(filepath.Join(fileDir, filename), []byte("package"), 0644))

	resp := invokeJSONHandler(t, DownloadVersion, http.MethodGet, "/api/admin/versions/download/"+appID+"/"+filename, nil, func(c *gin.Context, _ *http.Request) {
		c.Set("user_id", "owner-a")
		c.Params = gin.Params{
			{Key: "app_id", Value: appID},
			{Key: "filename", Value: filename},
		}
	})

	require.Equal(t, http.StatusNotFound, resp.Code)
}
