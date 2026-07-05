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
	require.NoError(t, db.AutoMigrate(&models.User{}, &models.Session{}, &models.OperationLog{}))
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

func TestSystemAccountAPICreateGetUpdateAndDelete(t *testing.T) {
	db := setupSystemAccountAPITestEnv(t)
	require.NoError(t, db.Create(&models.User{
		UserID:       "admin-root",
		Username:     "root",
		PasswordHash: "hash",
		Role:         models.UserRoleAdmin,
		Status:       models.AdminAccountStatusEnabled,
	}).Error)

	createResp := invokeJSONHandler(t, CreateSystemAccount, http.MethodPost, "/api/v1/system/accounts", map[string]any{
		"username":     "operator",
		"password":     "Secret123",
		"display_name": "Operator",
		"email":        "operator@example.test",
		"role":         models.UserRoleAdmin,
		"status":       models.AdminAccountStatusEnabled,
		"note":         "created",
	}, withSystemWebhookAPIUser("admin-root"))
	require.Equal(t, http.StatusOK, createResp.Code)
	created := decodeJSONBody(t, createResp)
	accountID := created["id"].(string)
	require.NotEmpty(t, accountID)
	require.Equal(t, "operator", created["username"])
	require.Equal(t, "Operator", created["display_name"])

	getResp := invokeJSONHandler(t, GetSystemAccount, http.MethodGet, "/api/v1/system/accounts/"+accountID, nil, withSystemWebhookAPIUser("admin-root", gin.Param{Key: "id", Value: accountID}))
	require.Equal(t, http.StatusOK, getResp.Code)
	detail := decodeJSONBody(t, getResp)
	require.Equal(t, accountID, detail["id"])

	updateResp := invokeJSONHandler(t, UpdateSystemAccount, http.MethodPut, "/api/v1/system/accounts/"+accountID, map[string]any{
		"display_name": "Operator Updated",
		"status":       models.AdminAccountStatusLocked,
		"note":         "updated",
	}, withSystemWebhookAPIUser("admin-root", gin.Param{Key: "id", Value: accountID}))
	require.Equal(t, http.StatusOK, updateResp.Code)
	updated := decodeJSONBody(t, updateResp)
	require.Equal(t, "Operator Updated", updated["display_name"])
	require.Equal(t, models.AdminAccountStatusLocked, updated["status"])

	deleteResp := invokeJSONHandler(t, DeleteSystemAccount, http.MethodDelete, "/api/v1/system/accounts/"+accountID, nil, withSystemWebhookAPIUser("admin-root", gin.Param{Key: "id", Value: accountID}))
	require.Equal(t, http.StatusOK, deleteResp.Code)

	var userCount int64
	require.NoError(t, db.Model(&models.User{}).Where("user_id = ?", accountID).Count(&userCount).Error)
	require.Zero(t, userCount)

	var logCount int64
	require.NoError(t, db.Model(&models.OperationLog{}).Where("module = ? AND target_id = ?", "account", accountID).Count(&logCount).Error)
	require.Equal(t, int64(3), logCount)
}

func TestSystemAccountAPIDeleteSelfReturnsConflict(t *testing.T) {
	db := setupSystemAccountAPITestEnv(t)
	require.NoError(t, db.Create(&models.User{
		UserID:       "admin-root",
		Username:     "root",
		PasswordHash: "hash",
		Role:         models.UserRoleAdmin,
		Status:       models.AdminAccountStatusEnabled,
	}).Error)

	resp := invokeJSONHandler(t, DeleteSystemAccount, http.MethodDelete, "/api/v1/system/accounts/admin-root", nil, withSystemWebhookAPIUser("admin-root", gin.Param{Key: "id", Value: "admin-root"}))
	require.Equal(t, http.StatusConflict, resp.Code)
}
