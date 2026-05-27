package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"hexlm/config"
	"hexlm/database/core"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestGetInstallStatusReturnsConfiguredDatabasePath(t *testing.T) {
	gin.SetMode(gin.TestMode)

	oldConfig := config.ConfigData
	oldInstalled := core.IsRuntimeInstalled()
	t.Cleanup(func() {
		config.ConfigData = oldConfig
		core.SetRuntimeInstalled(oldInstalled)
	})

	config.ConfigData = config.DefaultConfig()
	config.ConfigData.Database.Type = "sqlite"
	config.ConfigData.Database.Path = "data/hexlm-dev.db"
	core.SetRuntimeInstalled(false)

	router := gin.New()
	router.GET("/api/install/status", GetInstallStatus)

	req := httptest.NewRequest(http.MethodGet, "/api/install/status", nil)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	require.Equal(t, http.StatusOK, rec.Code)

	var response InstallStatusResponse
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &response))
	require.Equal(t, "sqlite", response.DatabaseType)
	require.Equal(t, "data/hexlm-dev.db", response.SQLitePath)
}
