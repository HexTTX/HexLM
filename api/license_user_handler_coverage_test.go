/******************************************************************************
 *  File: api/license_user_handler_coverage_test.go
 *  Description: Supplementary coverage tests for license_user_handler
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
	"testing"
	"time"

	"hexlm/database/models"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"golang.org/x/crypto/bcrypt"
)

func invokeLicenseUserHandler(t *testing.T, env *manualResetTestEnv, handler gin.HandlerFunc, method, path, id string, body any) *httptest.ResponseRecorder {
	t.Helper()
	return invokeJSONHandler(t, handler, method, path, body, func(c *gin.Context, req *http.Request) {
		if id != "" {
			c.Params = gin.Params{{Key: "id", Value: id}}
		}
		c.Set("user_id", env.ownerID)
		req.Header.Set("Authorization", "Bearer "+env.token)
	})
}

func TestLicenseUserHandlersListStatsReadCreateUpdateAndDelete(t *testing.T) {
	env := setupManualResetTestEnv(t)
	require.NoError(t, env.db.AutoMigrate(&models.UserStorage{}))
	now := time.Now()
	require.NoError(t, env.db.Create([]models.LicenseUser{
		{UserID: "license-user-active", AppID: env.app.AppID, Username: "active-user", Email: "active@example.test", Status: models.UserStatusActive, LastLoginAt: &now},
		{UserID: "license-user-banned", AppID: env.app.AppID, Username: "banned-user", Status: models.UserStatusBanned},
		{UserID: "license-user-hidden", AppID: env.app.AppID, Username: "hidden-user", Status: models.UserStatusHidden},
	}).Error)

	listResponse := invokeLicenseUserHandler(t, env, GetLicenseUsers, http.MethodGet, "/license/users?app_id="+env.app.AppID+"&keyword=active&page=0&page_size=200", "", nil)
	require.Equal(t, http.StatusOK, listResponse.Code)
	list := decodeJSONBody(t, listResponse)
	require.Equal(t, float64(1), list["total"])

	statsResponse := invokeLicenseUserHandler(t, env, GetLicenseUserStats, http.MethodGet, "/license/users/stats?app_id="+env.app.AppID, "", nil)
	require.Equal(t, http.StatusOK, statsResponse.Code)
	stats := decodeJSONBody(t, statsResponse)
	require.Equal(t, float64(3), stats["total"])
	require.Equal(t, float64(1), stats["banned"])

	readResponse := invokeLicenseUserHandler(t, env, GetLicenseUser, http.MethodGet, "/license/users/"+env.user.UserID, env.user.UserID, nil)
	require.Equal(t, http.StatusOK, readResponse.Code)
	readBody := decodeJSONBody(t, readResponse)
	require.Equal(t, env.user.UserID, readBody["id"])
	require.NotContains(t, readBody, "password_hash")

	createResponse := invokeLicenseUserHandler(t, env, CreateLicenseUser, http.MethodPost, "/license/users", "", map[string]any{
		"app_id": env.app.AppID, "username": "created-user", "password": "Strong123", "email": "created@example.test", "balance_time": 60,
	})
	require.Equal(t, http.StatusOK, createResponse.Code)
	createdID := decodeJSONBody(t, createResponse)["id"].(string)

	updateResponse := invokeLicenseUserHandler(t, env, UpdateLicenseUser, http.MethodPut, "/license/users/"+createdID, createdID, map[string]any{
		"email": "updated@example.test", "status": models.UserStatusFrozen, "balance_points": 7,
	})
	require.Equal(t, http.StatusOK, updateResponse.Code)
	require.Equal(t, "updated@example.test", decodeJSONBody(t, updateResponse)["email"])

	deleteResponse := invokeLicenseUserHandler(t, env, DeleteLicenseUser, http.MethodDelete, "/license/users/"+createdID, createdID, nil)
	require.Equal(t, http.StatusOK, deleteResponse.Code)
	var deleted models.LicenseUser
	require.NoError(t, env.db.Unscoped().First(&deleted, "user_id = ?", createdID).Error)
	require.True(t, deleted.DeletedAt.Valid)
}

func TestLicenseUserHandlersFreezeUnfreezeQuotaAndResetCode(t *testing.T) {
	env := setupManualResetTestEnv(t)
	passwordHash, err := bcrypt.GenerateFromPassword([]byte("OldPass123"), bcrypt.DefaultCost)
	require.NoError(t, err)
	user := models.LicenseUser{UserID: "license-user-actions", AppID: env.app.AppID, Username: "action-user", PasswordHash: string(passwordHash), Status: models.UserStatusActive, BalanceTime: 30, UnbindQuota: 1}
	require.NoError(t, env.db.Create(&user).Error)

	unboundResponse := invokeLicenseUserHandler(t, env, UnbindDevice, http.MethodPost, "/license/users/"+user.UserID+"/unbind", user.UserID, nil)
	require.Equal(t, http.StatusBadRequest, unboundResponse.Code)
	require.Equal(t, "用户未绑定设备", decodeJSONBody(t, unboundResponse)["error"])
	reloaded := reloadLicenseUser(t, env.db, user.UserID)
	require.Zero(t, reloaded.AdminUnbindCount)
	require.Nil(t, reloaded.LastUnbindAt)

	freezeResponse := invokeLicenseUserHandler(t, env, FreezeUser, http.MethodPost, "/license/users/"+user.UserID+"/freeze", user.UserID, map[string]any{"reason": "test"})
	require.Equal(t, http.StatusOK, freezeResponse.Code)
	unfreezeResponse := invokeLicenseUserHandler(t, env, UnfreezeUser, http.MethodPost, "/license/users/"+user.UserID+"/unfreeze", user.UserID, nil)
	require.Equal(t, http.StatusOK, unfreezeResponse.Code)

	quotaResponse := invokeLicenseUserHandler(t, env, AddUnbindQuota, http.MethodPost, "/license/users/"+user.UserID+"/unbind-quota", user.UserID, map[string]any{"quota": 2})
	require.Equal(t, http.StatusOK, quotaResponse.Code)
	require.Equal(t, float64(3), decodeJSONBody(t, quotaResponse)["unbind_quota"])

	codeResponse := invokeLicenseUserHandler(t, env, GenerateResetCode, http.MethodPost, "/license/users/"+user.UserID+"/reset-code", user.UserID, map[string]any{"expire_hours": 1})
	require.Equal(t, http.StatusOK, codeResponse.Code)
	require.NotEmpty(t, decodeJSONBody(t, codeResponse)["reset_code"])

	resetResponse := invokeLicenseUserHandler(t, env, AdminResetPassword, http.MethodPost, "/license/users/"+user.UserID+"/reset-password", user.UserID, map[string]any{"new_password": "NewPass123"})
	require.Equal(t, http.StatusOK, resetResponse.Code)
	reloaded = reloadLicenseUser(t, env.db, user.UserID)
	require.NoError(t, bcrypt.CompareHashAndPassword([]byte(reloaded.PasswordHash), []byte("NewPass123")))
}

func TestBatchUpdateLicenseUsersReportsEffectiveEntitlementCount(t *testing.T) {
	env := setupManualResetTestEnv(t)
	unlimited := models.LicenseUser{
		UserID: "license-user-unlimited", AppID: env.app.AppID, Username: "unlimited-user",
		Status: models.UserStatusActive, IsUnlimitedPoints: true, BalanceTime: 10,
	}
	timeUser := models.LicenseUser{
		UserID: "license-user-time", AppID: env.app.AppID, Username: "time-user",
		Status: models.UserStatusActive, BalanceTime: 10,
	}
	require.NoError(t, env.db.Create(&unlimited).Error)
	require.NoError(t, env.db.Create(&timeUser).Error)

	noOpResponse := invokeLicenseUserHandler(t, env, BatchUpdateLicenseUsers, http.MethodPost, "/license/users/batch", "", map[string]any{
		"action": "add_time", "user_ids": []string{unlimited.UserID}, "value": 30,
	})
	require.Equal(t, http.StatusBadRequest, noOpResponse.Code)
	require.Equal(t, "没有可增加时长的用户", decodeJSONBody(t, noOpResponse)["error"])

	var unchanged models.LicenseUser
	require.NoError(t, env.db.Where("user_id = ?", unlimited.UserID).First(&unchanged).Error)
	require.Equal(t, 10, unchanged.BalanceTime)

	mixedResponse := invokeLicenseUserHandler(t, env, BatchUpdateLicenseUsers, http.MethodPost, "/license/users/batch", "", map[string]any{
		"action": "add_time", "user_ids": []string{unlimited.UserID, timeUser.UserID}, "value": 30,
	})
	require.Equal(t, http.StatusOK, mixedResponse.Code)
	require.Equal(t, float64(1), decodeJSONBody(t, mixedResponse)["count"])

	var updated models.LicenseUser
	require.NoError(t, env.db.Where("user_id = ?", timeUser.UserID).First(&updated).Error)
	require.Equal(t, 40, updated.BalanceTime)
}

func TestLicenseUserHandlersRejectOwnershipAndInvalidInput(t *testing.T) {
	env := setupManualResetTestEnv(t)
	for _, testCase := range []struct {
		name    string
		handler gin.HandlerFunc
		method  string
		path    string
		body    any
	}{
		{name: "create invalid email", handler: CreateLicenseUser, method: http.MethodPost, path: "/license/users", body: map[string]any{"app_id": env.app.AppID, "username": "bad-email", "email": "invalid"}},
		{name: "create foreign app", handler: CreateLicenseUser, method: http.MethodPost, path: "/license/users", body: map[string]any{"app_id": "foreign-app", "username": "foreign"}},
		{name: "list foreign app", handler: GetLicenseUsers, method: http.MethodGet, path: "/license/users?app_id=foreign-app"},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			response := invokeLicenseUserHandler(t, env, testCase.handler, testCase.method, testCase.path, "", testCase.body)
			require.Contains(t, []int{http.StatusBadRequest, http.StatusForbidden}, response.Code)
		})
	}
}
