package api

import (
	"net/http"
	"testing"
	"time"

	"hexlm/database/core"
	"hexlm/database/models"

	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func setupSystemAccountAPITestEnv(t *testing.T) *gorm.DB {
	t.Helper()

	gin.SetMode(gin.TestMode)
	oldDB := core.DB
	db, err := gorm.Open(sqlite.Open("file:"+t.Name()+"?mode=memory&cache=shared"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&models.User{}, &models.Session{}))
	core.DB = db

	t.Cleanup(func() {
		if sqlDB, err := db.DB(); err == nil {
			_ = sqlDB.Close()
		}
		core.DB = oldDB
	})

	return db
}

func TestGetSystemAccountsReturnsAvatarMetadata(t *testing.T) {
	db := setupSystemAccountAPITestEnv(t)
	now := time.Date(2026, 7, 5, 1, 48, 0, 0, time.UTC)
	require.NoError(t, db.Create(&models.User{
		UserID:       "admin-api-account",
		Username:     "admin",
		Email:        "admin@example.test",
		PasswordHash: "hash",
		Role:         models.UserRoleAdmin,
		LastLoginAt:  &now,
	}).Error)

	resp := invokeJSONHandler(t, GetSystemAccounts, http.MethodGet, "/api/v1/system/accounts", nil, withSystemWebhookAPIUser("admin-api-account"))
	require.Equal(t, http.StatusOK, resp.Code)

	body := decodeJSONBody(t, resp)
	require.Equal(t, float64(1), body["total"])
	items := body["items"].([]any)
	require.Len(t, items, 1)
	account := items[0].(map[string]any)
	require.Equal(t, "admin-api-account", account["id"])
	require.Equal(t, "系统管理员", account["display_name"])
	require.Equal(t, "super_admin", account["role"])
	avatar := account["avatar"].(map[string]any)
	require.Equal(t, "admin-api-account", avatar["seed"])
	require.Equal(t, "A", avatar["initials"])
	require.NotEmpty(t, avatar["color"])
}
