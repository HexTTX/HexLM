package api

import (
	"net/http"
	"testing"

	"hexlm/database/core"

	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func TestGetSystemMetricsIncludesDatabaseRuntimeSnapshot(t *testing.T) {
	oldDB := core.DB
	db, err := gorm.Open(sqlite.Open("file:system-runtime-stats?mode=memory&cache=shared"), &gorm.Config{})
	require.NoError(t, err)
	sqlDB, err := db.DB()
	require.NoError(t, err)
	core.DB = db
	t.Cleanup(func() {
		core.DB = oldDB
		require.NoError(t, sqlDB.Close())
	})

	response := invokeJSONHandler(t, GetSystemMetrics, http.MethodGet, "/api/v1/admin/system/metrics", nil, nil)
	require.Equal(t, http.StatusOK, response.Code)

	body := decodeJSONBody(t, response)
	database, ok := body["database"].(map[string]interface{})
	require.True(t, ok)
	require.Equal(t, true, database["available"])
	require.Equal(t, "sqlite", database["database_type"])
}
