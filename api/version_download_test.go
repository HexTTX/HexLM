/******************************************************************************
 *  File: api/version_download_test.go
 *  Description: Unit tests for version_download module
 *  
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-06-30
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
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"hexlm/config"
	"hexlm/database/core"
	"hexlm/database/models"
	"hexlm/internal/kit"
	"hexlm/internal/middleware"

	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
	"gorm.io/gorm"
)

func setupVersionDownloadAPITestEnv(t *testing.T) *gorm.DB {
	t.Helper()

	gin.SetMode(gin.TestMode)
	oldDB := core.DB
	oldConfig := config.ConfigData
	oldConfigPath := config.ConfigPath
	oldLogger := kit.Logger
	oldSugaredLogger := kit.SugaredLogger

	tempDir := t.TempDir()
	config.ConfigPath = filepath.Join(tempDir, "config.yaml")
	config.ConfigData = config.DefaultConfig()
	config.ConfigData.Database.Path = filepath.Join(tempDir, "data", "test.db")

	db, err := gorm.Open(sqlite.Open("file:"+t.Name()+"?mode=memory&cache=shared"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&models.App{}, &models.AppVersion{}, &models.OperationLog{}))
	core.DB = db
	kit.Logger = zap.NewNop()
	kit.SugaredLogger = kit.Logger.Sugar()

	t.Cleanup(func() {
		if sqlDB, err := db.DB(); err == nil {
			_ = sqlDB.Close()
		}
		core.DB = oldDB
		config.ConfigData = oldConfig
		config.ConfigPath = oldConfigPath
		kit.Logger = oldLogger
		kit.SugaredLogger = oldSugaredLogger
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

func TestUploadVersionRejectsUnsafeMetadata(t *testing.T) {
	tests := []struct {
		name          string
		version       string
		platform      string
		expectedError string
	}{
		{name: "empty version", version: "", platform: "all", expectedError: "版本号不能为空"},
		{name: "parent traversal", version: "../escape", platform: "all", expectedError: "版本号格式无效"},
		{name: "backslash traversal", version: `..\escape`, platform: "all", expectedError: "版本号格式无效"},
		{name: "absolute path", version: `C:\escape`, platform: "all", expectedError: "版本号格式无效"},
		{name: "unsupported platform", version: "1.2.3", platform: "../escape", expectedError: "平台参数无效"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			db := setupVersionDownloadAPITestEnv(t)
			appID := "unsafe-metadata-" + strings.ReplaceAll(tc.name, " ", "-")
			ownerID := "unsafe-metadata-owner"
			require.NoError(t, db.Create(&models.App{
				AppID:  appID,
				UserID: ownerID,
				Name:   "Unsafe Metadata Test",
				Status: "active",
			}).Error)

			var body bytes.Buffer
			writer := multipart.NewWriter(&body)
			file, err := writer.CreateFormFile("file", "version.zip")
			require.NoError(t, err)
			_, err = file.Write([]byte("package"))
			require.NoError(t, err)
			require.NoError(t, writer.WriteField("version", tc.version))
			require.NoError(t, writer.WriteField("platform", tc.platform))
			require.NoError(t, writer.Close())

			router := gin.New()
			router.POST("/apps/:id/versions/upload", func(c *gin.Context) {
				c.Set("user_id", ownerID)
				UploadVersion(c)
			})
			request := httptest.NewRequest(http.MethodPost, "/apps/"+appID+"/versions/upload", &body)
			request.Header.Set("Content-Type", writer.FormDataContentType())
			response := httptest.NewRecorder()

			router.ServeHTTP(response, request)

			require.Equal(t, http.StatusBadRequest, response.Code)
			require.Contains(t, response.Body.String(), tc.expectedError)

			var count int64
			require.NoError(t, db.Model(&models.AppVersion{}).Where("app_id = ?", appID).Count(&count).Error)
			require.Zero(t, count)

			entries, err := os.ReadDir(getVersionUploadDir())
			if err != nil && !os.IsNotExist(err) {
				require.NoError(t, err)
			}
			require.Empty(t, entries)
		})
	}

	validUploads := []struct {
		name             string
		platform         string
		expectedPlatform string
	}{
		{name: "valid metadata", platform: "windows", expectedPlatform: "windows"},
		{name: "defaults empty platform", platform: "", expectedPlatform: "all"},
	}

	for _, tc := range validUploads {
		t.Run(tc.name, func(t *testing.T) {
			db := setupVersionDownloadAPITestEnv(t)
			appID := "valid-metadata-" + strings.ReplaceAll(tc.name, " ", "-")
			ownerID := "valid-metadata-owner"
			require.NoError(t, db.Create(&models.App{
				AppID:  appID,
				UserID: ownerID,
				Name:   "Valid Metadata Test",
				Status: "active",
			}).Error)

			var body bytes.Buffer
			writer := multipart.NewWriter(&body)
			file, err := writer.CreateFormFile("file", "version.zip")
			require.NoError(t, err)
			_, err = file.Write([]byte("package"))
			require.NoError(t, err)
			require.NoError(t, writer.WriteField("version", "1.2.3-beta.1"))
			require.NoError(t, writer.WriteField("platform", tc.platform))
			require.NoError(t, writer.Close())

			router := gin.New()
			router.POST("/apps/:id/versions/upload", func(c *gin.Context) {
				c.Set("user_id", ownerID)
				UploadVersion(c)
			})
			request := httptest.NewRequest(http.MethodPost, "/apps/"+appID+"/versions/upload", &body)
			request.Header.Set("Content-Type", writer.FormDataContentType())
			response := httptest.NewRecorder()

			router.ServeHTTP(response, request)

			require.Equal(t, http.StatusOK, response.Code)

			var version models.AppVersion
			require.NoError(t, db.Where("app_id = ?", appID).First(&version).Error)
			require.Equal(t, tc.expectedPlatform, version.Platform)

			entries, err := os.ReadDir(filepath.Join(getVersionUploadDir(), appID))
			require.NoError(t, err)
			require.Len(t, entries, 1)
		})
	}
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
