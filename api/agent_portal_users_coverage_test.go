/******************************************************************************
 *  File: api/agent_portal_users_coverage_test.go
 *  Description: Supplementary coverage tests for agent_portal_users
 *
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-08-24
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
	"encoding/json"
	"net/http"
	"testing"

	"hexlm/database/models"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func createAgentPortalCoverageUser(t *testing.T, env *agentPortalCardsTestEnv, userID, username string) models.LicenseUser {
	t.Helper()
	user := models.LicenseUser{
		UserID:        userID,
		AppID:         env.app.AppID,
		AgentID:       env.agent.AgentID,
		Username:      username,
		Email:         username + "@example.com",
		Status:        models.UserStatusActive,
		BalanceTime:   3600,
		BalancePoints: 20,
		UnbindQuota:   3,
	}
	require.NoError(t, env.db.Create(&user).Error)
	return user
}

func TestAgentPortalUserReadAndCreateHandlers(t *testing.T) {
	env := setupAgentPortalCardsTestEnv(t)
	created := createAgentPortalCoverageUser(t, env, "portal-read-user", "portal-read")

	response := invokeJSONHandler(t, GetAgentLicenseUsers, http.MethodGet, "/api/v1/agent/users?page=0&page_size=101&keyword=portal", nil, func(c *gin.Context, _ *http.Request) {
		c.Set("agent", &env.agent)
	})
	require.Equal(t, http.StatusOK, response.Code)
	var list LicenseUserListResponse
	require.NoError(t, json.Unmarshal(response.Body.Bytes(), &list))
	require.Equal(t, int64(1), list.Total)
	require.Equal(t, created.UserID, list.Items[0].UserID)

	response = invokeJSONHandler(t, GetAgentLicenseUser, http.MethodGet, "/api/v1/agent/users/"+created.UserID, nil, func(c *gin.Context, _ *http.Request) {
		c.Set("agent", &env.agent)
		c.Params = gin.Params{{Key: "id", Value: created.UserID}}
	})
	require.Equal(t, http.StatusOK, response.Code)
	assert.Equal(t, created.Username, decodeJSONBody(t, response)["username"])

	response = invokeJSONHandler(t, CreateAgentLicenseUser, http.MethodPost, "/api/v1/agent/users", map[string]any{
		"app_id": env.app.AppID, "username": "portal-created", "password": "Secret123", "email": "created@example.com",
		"vip_level": 2, "balance_time": 7200, "balance_points": 8,
	}, func(c *gin.Context, _ *http.Request) { c.Set("agent", &env.agent) })
	require.Equal(t, http.StatusOK, response.Code)
	body := decodeJSONBody(t, response)
	require.Equal(t, "portal-created", body["username"])
	var stored models.LicenseUser
	require.NoError(t, env.db.Where("username = ?", "portal-created").First(&stored).Error)
	require.NotEmpty(t, stored.PasswordHash)

	response = invokeJSONHandler(t, CreateAgentLicenseUser, http.MethodPost, "/api/v1/agent/users", map[string]any{
		"app_id": env.app.AppID, "username": "portal-created", "email": "created@example.com",
	}, func(c *gin.Context, _ *http.Request) { c.Set("agent", &env.agent) })
	require.Equal(t, http.StatusConflict, response.Code)
}

func TestAgentPortalUserCreateAndUpdateValidation(t *testing.T) {
	env := setupAgentPortalCardsTestEnv(t)
	user := createAgentPortalCoverageUser(t, env, "portal-validation-user", "portal-validation")

	tests := []struct {
		name string
		body any
		want int
	}{
		{name: "invalid json", body: "not-an-object", want: http.StatusBadRequest},
		{name: "invalid email", body: map[string]any{"app_id": env.app.AppID, "username": "bad-email", "email": "invalid"}, want: http.StatusBadRequest},
		{name: "invalid password", body: map[string]any{"app_id": env.app.AppID, "username": "bad-password", "password": "short"}, want: http.StatusBadRequest},
		{name: "unauthorized app", body: map[string]any{"app_id": "other-app", "username": "unauthorized"}, want: http.StatusForbidden},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			response := invokeJSONHandler(t, CreateAgentLicenseUser, http.MethodPost, "/api/v1/agent/users", testCase.body, func(c *gin.Context, _ *http.Request) {
				c.Set("agent", &env.agent)
			})
			require.Equal(t, testCase.want, response.Code)
		})
	}

	response := invokeJSONHandler(t, UpdateAgentLicenseUser, http.MethodPut, "/api/v1/agent/users/"+user.UserID, map[string]any{"email": "updated@example.com", "vip_level": 3, "balance_time": 4800, "balance_points": 30, "unbind_quota": 5, "status": models.UserStatusActive}, func(c *gin.Context, _ *http.Request) {
		c.Set("agent", &env.agent)
		c.Params = gin.Params{{Key: "id", Value: user.UserID}}
	})
	require.Equal(t, http.StatusOK, response.Code)
	updated := decodeJSONBody(t, response)
	require.Equal(t, "updated@example.com", updated["email"])

	updateTests := []struct {
		name string
		body any
		want int
	}{
		{name: "invalid json", body: "bad", want: http.StatusBadRequest},
		{name: "invalid email", body: map[string]any{"email": "bad"}, want: http.StatusBadRequest},
		{name: "invalid invariant", body: map[string]any{"balance_time": -1}, want: http.StatusBadRequest},
		{name: "not found", body: map[string]any{"vip_level": 1}, want: http.StatusNotFound},
	}
	for _, testCase := range updateTests {
		t.Run(testCase.name, func(t *testing.T) {
			id := user.UserID
			if testCase.name == "not found" {
				id = "missing-user"
			}
			response := invokeJSONHandler(t, UpdateAgentLicenseUser, http.MethodPut, "/api/v1/agent/users/"+id, testCase.body, func(c *gin.Context, _ *http.Request) {
				c.Set("agent", &env.agent)
				c.Params = gin.Params{{Key: "id", Value: id}}
			})
			require.Equal(t, testCase.want, response.Code)
		})
	}
}

func TestAgentPortalUserDeleteBatchAndPasswordHandlers(t *testing.T) {
	env := setupAgentPortalCardsTestEnv(t)
	require.NoError(t, env.db.AutoMigrate(&models.Session{}, &models.UserStorage{}))
	user := createAgentPortalCoverageUser(t, env, "portal-batch-user", "portal-batch")

	for _, testCase := range []struct {
		name string
		body any
		want int
	}{
		{name: "invalid json", body: "bad", want: http.StatusBadRequest},
		{name: "empty users", body: map[string]any{"action": "ban", "user_ids": []string{}}, want: http.StatusBadRequest},
		{name: "invalid value", body: map[string]any{"action": "add_time", "user_ids": []string{user.UserID}, "value": 0}, want: http.StatusBadRequest},
		{name: "unknown action", body: map[string]any{"action": "unknown", "user_ids": []string{user.UserID}}, want: http.StatusBadRequest},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			response := invokeJSONHandler(t, BatchUpdateAgentLicenseUsers, http.MethodPost, "/api/v1/agent/users/batch", testCase.body, func(c *gin.Context, _ *http.Request) { c.Set("agent", &env.agent) })
			require.Equal(t, testCase.want, response.Code)
		})
	}

	for _, action := range []string{"ban", "unban", "freeze", "unfreeze", "deduct_time", "add_time", "deduct_points", "add_points"} {
		value := 1
		response := invokeJSONHandler(t, BatchUpdateAgentLicenseUsers, http.MethodPost, "/api/v1/agent/users/batch", map[string]any{"action": action, "user_ids": []string{user.UserID, user.UserID}, "value": value}, func(c *gin.Context, _ *http.Request) { c.Set("agent", &env.agent) })
		require.Equal(t, http.StatusOK, response.Code, action)
	}

	response := invokeJSONHandler(t, ResetAgentLicenseUserPassword, http.MethodPost, "/api/v1/agent/users/"+user.UserID+"/reset-password", map[string]any{"new_password": "Secret456"}, func(c *gin.Context, _ *http.Request) {
		c.Set("agent", &env.agent)
		c.Params = gin.Params{{Key: "id", Value: user.UserID}}
	})
	require.Equal(t, http.StatusOK, response.Code)

	response = invokeJSONHandler(t, GenerateAgentLicenseUserResetCode, http.MethodPost, "/api/v1/agent/users/"+user.UserID+"/generate-reset-code", nil, func(c *gin.Context, _ *http.Request) {
		c.Set("agent", &env.agent)
		c.Params = gin.Params{{Key: "id", Value: user.UserID}}
	})
	require.Equal(t, http.StatusOK, response.Code)
	body := decodeJSONBody(t, response)
	require.NotEmpty(t, body["reset_code"])

	response = invokeJSONHandler(t, DeleteAgentLicenseUser, http.MethodDelete, "/api/v1/agent/users/"+user.UserID, nil, func(c *gin.Context, _ *http.Request) {
		c.Set("agent", &env.agent)
		c.Params = gin.Params{{Key: "id", Value: user.UserID}}
	})
	require.Equal(t, http.StatusOK, response.Code)

	response = invokeJSONHandler(t, GetAgentLicenseUser, http.MethodGet, "/api/v1/agent/users/missing-user", nil, func(c *gin.Context, _ *http.Request) {
		c.Set("agent", &env.agent)
		c.Params = gin.Params{{Key: "id", Value: "missing-user"}}
	})
	require.Equal(t, http.StatusNotFound, response.Code)
}

func TestAgentPortalUserHandlersRejectMissingAgent(t *testing.T) {
	for _, testCase := range []struct {
		name    string
		handler gin.HandlerFunc
		method  string
		path    string
		body    any
	}{
		{name: "list", handler: GetAgentLicenseUsers, method: http.MethodGet, path: "/agent/users"},
		{name: "create", handler: CreateAgentLicenseUser, method: http.MethodPost, path: "/agent/users", body: map[string]any{}},
		{name: "get", handler: GetAgentLicenseUser, method: http.MethodGet, path: "/agent/users/u"},
		{name: "update", handler: UpdateAgentLicenseUser, method: http.MethodPut, path: "/agent/users/u", body: map[string]any{}},
		{name: "delete", handler: DeleteAgentLicenseUser, method: http.MethodDelete, path: "/agent/users/u"},
		{name: "batch", handler: BatchUpdateAgentLicenseUsers, method: http.MethodPost, path: "/agent/users/batch", body: map[string]any{}},
		{name: "reset password", handler: ResetAgentLicenseUserPassword, method: http.MethodPost, path: "/agent/users/u/reset-password", body: map[string]any{}},
		{name: "reset code", handler: GenerateAgentLicenseUserResetCode, method: http.MethodPost, path: "/agent/users/u/generate-reset-code"},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			response := invokeJSONHandler(t, testCase.handler, testCase.method, testCase.path, testCase.body, nil)
			require.Equal(t, http.StatusUnauthorized, response.Code)
		})
	}
}

func TestAgentPortalUserUpdateEmptyPayloadIsNoop(t *testing.T) {
	env := setupAgentPortalCardsTestEnv(t)
	user := createAgentPortalCoverageUser(t, env, "portal-noop-user", "portal-noop")
	response := invokeJSONHandler(t, UpdateAgentLicenseUser, http.MethodPut, "/agent/users/"+user.UserID, map[string]any{}, func(c *gin.Context, _ *http.Request) {
		c.Set("agent", &env.agent)
		c.Params = gin.Params{{Key: "id", Value: user.UserID}}
	})
	require.Equal(t, http.StatusOK, response.Code)
	require.Equal(t, user.Username, decodeJSONBody(t, response)["username"])
}
