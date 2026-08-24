/******************************************************************************
 *  File: api/license_user_password_policy_test.go
 *  Description: Unit tests for license_user_password_policy module
 *
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-07-06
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
	"strings"
	"testing"

	"hexlm/database/models"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"golang.org/x/crypto/bcrypt"
)

func TestHashLicenseUserPasswordPropagatesBcryptErrors(t *testing.T) {
	_, err := hashLicenseUserPassword(strings.Repeat("a", 73))
	require.ErrorIs(t, err, bcrypt.ErrPasswordTooLong)
}

func TestCreateLicenseUserRejectsWeakPassword(t *testing.T) {
	env := setupManualResetTestEnv(t)

	resp := invokeJSONHandler(t, CreateLicenseUser, http.MethodPost, "/api/v1/license/users", map[string]any{
		"app_id":   env.app.AppID,
		"username": "weak_license_user",
		"password": "secret123",
	}, func(c *gin.Context, req *http.Request) {
		req.Header.Set("Authorization", "Bearer "+env.token)
	})

	require.Equal(t, http.StatusBadRequest, resp.Code)
	require.Contains(t, resp.Body.String(), "8-16 位")

	var count int64
	require.NoError(t, env.db.Model(&models.LicenseUser{}).Where("username = ?", "weak_license_user").Count(&count).Error)
	require.Zero(t, count)
}

func TestCreateLicenseUserWritesOperationLog(t *testing.T) {
	env := setupManualResetTestEnv(t)

	resp := invokeJSONHandler(t, CreateLicenseUser, http.MethodPost, "/api/v1/license/users", map[string]any{
		"app_id":   env.app.AppID,
		"username": "audit_license_user",
		"password": "Strong123",
	}, func(c *gin.Context, req *http.Request) {
		req.Header.Set("Authorization", "Bearer "+env.token)
	})

	require.Equal(t, http.StatusOK, resp.Code)

	var log models.OperationLog
	require.NoError(t, env.db.Where("user_id = ? AND app_id = ? AND module = ? AND action = ?", env.ownerID, env.app.AppID, "license_user", "create").First(&log).Error)
	require.Contains(t, log.Detail, "audit_license_user")
	require.True(t, log.Success)
}

func TestUpdateLicenseUserRejectsWeakPassword(t *testing.T) {
	env := setupManualResetTestEnv(t)

	resp := invokeJSONHandler(t, UpdateLicenseUser, http.MethodPut, "/api/v1/license/users/"+env.user.UserID, map[string]any{
		"password": "secret123",
	}, func(c *gin.Context, req *http.Request) {
		c.Params = gin.Params{{Key: "id", Value: env.user.UserID}}
		req.Header.Set("Authorization", "Bearer "+env.token)
	})

	require.Equal(t, http.StatusBadRequest, resp.Code)
	require.Contains(t, resp.Body.String(), "8-16 位")

	user := reloadLicenseUser(t, env.db, env.user.UserID)
	require.NoError(t, bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte("OldPass123")))
}

func TestUpdateLicenseUserRejectsInvalidEmail(t *testing.T) {
	env := setupManualResetTestEnv(t)

	resp := invokeJSONHandler(t, UpdateLicenseUser, http.MethodPut, "/api/v1/license/users/"+env.user.UserID, map[string]any{
		"email": "not-an-email",
	}, func(c *gin.Context, req *http.Request) {
		c.Params = gin.Params{{Key: "id", Value: env.user.UserID}}
		req.Header.Set("Authorization", "Bearer "+env.token)
	})

	require.Equal(t, http.StatusBadRequest, resp.Code)
	user := reloadLicenseUser(t, env.db, env.user.UserID)
	require.Equal(t, env.user.Email, user.Email)
}

func TestBuildLicenseUserUpdatesPreservesRequestedFields(t *testing.T) {
	username := "updated_license_user"
	email := "updated@example.test"
	password := " Strong123 "
	status := models.UserStatusFrozen
	vipLevel := 3
	balanceTime := 120
	balancePoints := 45
	unbindQuota := 2

	updates, err := buildLicenseUserUpdates(UpdateLicenseUserRequest{
		Username:      &username,
		Email:         &email,
		Password:      &password,
		Status:        &status,
		VipLevel:      &vipLevel,
		BalanceTime:   &balanceTime,
		BalancePoints: &balancePoints,
		UnbindQuota:   &unbindQuota,
	})

	require.NoError(t, err)
	require.Equal(t, username, updates["username"])
	require.Equal(t, email, updates["email"])
	require.Equal(t, status, updates["status"])
	require.Equal(t, vipLevel, updates["vip_level"])
	require.Equal(t, balanceTime, updates["balance_time"])
	require.Equal(t, balancePoints, updates["balance_points"])
	require.Equal(t, unbindQuota, updates["unbind_quota"])
	require.NoError(t, bcrypt.CompareHashAndPassword([]byte(updates["password_hash"].(string)), []byte("Strong123")))
}

func TestAdminResetPasswordRejectsWeakLicenseUserPassword(t *testing.T) {
	env := setupManualResetTestEnv(t)

	resp := invokeJSONHandler(t, AdminResetPassword, http.MethodPost, "/api/v1/license/users/"+env.user.UserID+"/reset-password", map[string]any{
		"new_password": "secret123",
	}, func(c *gin.Context, req *http.Request) {
		c.Params = gin.Params{{Key: "id", Value: env.user.UserID}}
		req.Header.Set("Authorization", "Bearer "+env.token)
	})

	require.Equal(t, http.StatusBadRequest, resp.Code)
	require.Contains(t, resp.Body.String(), "8-16 位")

	user := reloadLicenseUser(t, env.db, env.user.UserID)
	require.NoError(t, bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte("OldPass123")))
}

func TestCreateAgentLicenseUserRejectsWeakPassword(t *testing.T) {
	env := setupAgentPortalCardsTestEnv(t)

	resp := invokeJSONHandler(t, CreateAgentLicenseUser, http.MethodPost, "/api/v1/agent/license/users", map[string]any{
		"app_id":   env.app.AppID,
		"username": "weak_agent_license_user",
		"password": "secret123",
	}, func(c *gin.Context, _ *http.Request) {
		c.Set("agent", &env.agent)
	})

	require.Equal(t, http.StatusBadRequest, resp.Code)
	require.Contains(t, resp.Body.String(), "8-16 位")

	var count int64
	require.NoError(t, env.db.Model(&models.LicenseUser{}).Where("username = ?", "weak_agent_license_user").Count(&count).Error)
	require.Zero(t, count)
}

func TestResetAgentLicenseUserPasswordRejectsWeakPassword(t *testing.T) {
	env := setupAgentPortalCardsTestEnv(t)
	passwordHash, err := bcrypt.GenerateFromPassword([]byte("OldPass123"), bcrypt.DefaultCost)
	require.NoError(t, err)
	require.NoError(t, env.db.Create(&models.LicenseUser{
		UserID:       "agent-license-user-reset",
		AppID:        env.app.AppID,
		AgentID:      env.agent.AgentID,
		Username:     "agent_license_reset",
		PasswordHash: string(passwordHash),
		Status:       models.UserStatusActive,
	}).Error)

	resp := invokeJSONHandler(t, ResetAgentLicenseUserPassword, http.MethodPost, "/api/v1/agent/license/users/agent-license-user-reset/reset-password", map[string]any{
		"new_password": "secret123",
	}, func(c *gin.Context, _ *http.Request) {
		c.Set("agent", &env.agent)
		c.Params = gin.Params{{Key: "id", Value: "agent-license-user-reset"}}
	})

	require.Equal(t, http.StatusBadRequest, resp.Code)
	require.Contains(t, resp.Body.String(), "8-16 位")

	var user models.LicenseUser
	require.NoError(t, env.db.Where("user_id = ?", "agent-license-user-reset").First(&user).Error)
	require.NoError(t, bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte("OldPass123")))
}
