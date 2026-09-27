/******************************************************************************
 *  File: api/system_changelog_handler_coverage_test.go
 *  Description: Supplementary coverage tests for system_changelog_handler
 *
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-08-26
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
	"net/http/httptest"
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
	"gorm.io/gorm"
)

func setupChangelogHandlerCoverageEnv(t *testing.T) *gorm.DB {
	t.Helper()
	setupChangelogFileTestEnv(t)
	gin.SetMode(gin.TestMode)
	require.NoError(t, kit.InitLogger("", "error", false))

	oldDB := core.DB
	t.Cleanup(func() {
		if core.DB != nil {
			if sqlDB, err := core.DB.DB(); err == nil {
				_ = sqlDB.Close()
			}
		}
		core.DB = oldDB
	})

	db, err := gorm.Open(sqlite.Open("file:"+t.Name()+"?mode=memory&cache=shared"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&models.OperationLog{}))
	core.DB = db
	return db
}

func TestGetSystemChangelogReturnsPaginatedFileAndStatistics(t *testing.T) {
	setupChangelogHandlerCoverageEnv(t)
	require.NoError(t, writeChangelogFileItems([]changelogFileItem{
		{ID: "change-2", Version: "2.0.0", Date: "2026-08-26", Tag: "stable", Changes: []models.ChangeItem{{Type: "fix"}}},
		{ID: "change-1", Version: "1.0.0", Date: "2026-08-25", Tag: "latest", Changes: []models.ChangeItem{{Type: "feature"}, {Type: "improve"}}},
	}))

	response := invokeDashboardHandler(GetSystemChangelog, http.MethodGet, "/system/changelog?page=2&page_size=1", "")
	require.Equal(t, http.StatusOK, response.Code)
	body := decodeJSONBody(t, response)
	require.Equal(t, float64(2), body["total"])
	require.Equal(t, float64(2), body["page"])
	require.Equal(t, float64(1), body["page_size"])
	stats := body["stats"].(map[string]any)
	require.Equal(t, float64(1), stats["feature"])
	require.Equal(t, float64(1), stats["fix"])
	require.Equal(t, float64(1), stats["improve"])
	items := body["items"].([]any)
	require.Len(t, items, 1)
	require.Equal(t, "1.0.0", items[0].(map[string]any)["version"])
}

func TestGetSystemChangelogRejectsMalformedFile(t *testing.T) {
	setupChangelogHandlerCoverageEnv(t)
	require.NoError(t, os.MkdirAll(config.GetDataDir(), 0750))
	require.NoError(t, os.WriteFile(GetChangelogFilePath(), []byte("{"), 0600))

	response := invokeDashboardHandler(GetSystemChangelog, http.MethodGet, "/system/changelog", "")
	require.Equal(t, http.StatusInternalServerError, response.Code)
}

func TestChangelogDebugModeReflectsManagementMarker(t *testing.T) {
	setupChangelogHandlerCoverageEnv(t)
	require.False(t, IsChangelogManageEnabled())
	response := invokeDashboardHandler(GetDebugMode, http.MethodGet, "/system/changelog/debug", "")
	require.Equal(t, http.StatusOK, response.Code)
	require.False(t, decodeJSONBody(t, response)["enabled"].(bool))

	require.NoError(t, os.MkdirAll(filepath.Dir(GetChangelogManageFilePath()), 0750))
	require.NoError(t, os.WriteFile(GetChangelogManageFilePath(), []byte("enabled"), 0600))
	response = invokeDashboardHandler(GetDebugMode, http.MethodGet, "/system/changelog/debug", "")
	require.Equal(t, http.StatusOK, response.Code)
	require.True(t, decodeJSONBody(t, response)["debug"].(bool))
}

func TestCreateAndDeleteChangelogValidateAndPersist(t *testing.T) {
	setupChangelogHandlerCoverageEnv(t)
	require.NoError(t, os.MkdirAll(filepath.Dir(GetChangelogManageFilePath()), 0750))
	require.NoError(t, os.WriteFile(GetChangelogManageFilePath(), []byte("enabled"), 0600))
	require.NoError(t, writeChangelogFileItems([]changelogFileItem{{ID: "existing", Version: "1.0.0"}}))

	createBody := map[string]any{
		"version": "2.0.0",
		"date":    "2026-08-26",
		"tag":     "latest",
		"changes": []models.ChangeItem{{Type: "fix", Desc: "correct behavior"}},
	}
	response := invokeJSONHandler(t, CreateChangelog, http.MethodPost, "/system/changelog", createBody, func(c *gin.Context, _ *http.Request) {
		c.Set("user_id", "changelog-admin")
	})
	require.Equal(t, http.StatusOK, response.Code)
	createdID := decodeJSONBody(t, response)["id"].(string)

	items, err := loadChangelogFileItems()
	require.NoError(t, err)
	require.Len(t, items, 2)
	require.Equal(t, createdID, items[0].ID)

	response = invokeJSONHandler(t, CreateChangelog, http.MethodPost, "/system/changelog", createBody, nil)
	require.Equal(t, http.StatusBadRequest, response.Code)
	response = invokeJSONHandler(t, CreateChangelog, http.MethodPost, "/system/changelog", map[string]any{"version": "3.0.0"}, nil)
	require.Equal(t, http.StatusBadRequest, response.Code)

	deleteResponse := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(deleteResponse)
	c.Request = httptest.NewRequest(http.MethodDelete, "/system/changelog/"+createdID, nil)
	c.Params = gin.Params{{Key: "id", Value: createdID}}
	c.Set("user_id", "changelog-admin")
	DeleteChangelog(c)
	require.Equal(t, http.StatusOK, deleteResponse.Code)

	deleteResponse = httptest.NewRecorder()
	c, _ = gin.CreateTestContext(deleteResponse)
	c.Request = httptest.NewRequest(http.MethodDelete, "/system/changelog/missing", nil)
	c.Params = gin.Params{{Key: "id", Value: "missing"}}
	DeleteChangelog(c)
	require.Equal(t, http.StatusNotFound, deleteResponse.Code)
}
