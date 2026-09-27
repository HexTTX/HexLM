/******************************************************************************
 *  File: api/agent_portal_users_edge_coverage_test.go
 *  Description: Supplementary coverage tests for agent_portal_users_edge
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
	"net/http"
	"testing"

	"hexlm/database/models"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestAgentPortalUserUnbindAndResetErrorPaths(t *testing.T) {
	env := setupAgentPortalCardsTestEnv(t)
	require.NoError(t, env.db.AutoMigrate(&models.Session{}, &models.UserStorage{}))
	user := createAgentPortalCoverageUser(t, env, "portal-edge-user", "portal-edge")
	require.NoError(t, env.db.Model(&models.LicenseUser{}).Where("user_id = ?", user.UserID).Updates(map[string]any{"device_id": "old-device", "unbind_quota": 1}).Error)
	require.NoError(t, env.db.Create(&models.Session{SessionID: "portal-edge-session", AppID: env.app.AppID, UserID: user.UserID, SessionToken: "portal-edge-token", Status: models.SessionStatusOnline}).Error)

	response := invokeJSONHandler(t, UnbindAgentLicenseUser, http.MethodPost, "/agent/users/"+user.UserID+"/unbind", nil, func(c *gin.Context, _ *http.Request) {
		c.Set("agent", &env.agent)
		c.Params = gin.Params{{Key: "id", Value: user.UserID}}
	})
	require.Equal(t, http.StatusOK, response.Code)
	var storedUser models.LicenseUser
	require.NoError(t, env.db.Where("user_id = ?", user.UserID).First(&storedUser).Error)
	require.Zero(t, storedUser.UnbindCountToday)
	require.Equal(t, 1, storedUser.UnbindQuota)
	require.Equal(t, 1, storedUser.AdminUnbindCount)
	var session models.Session
	require.NoError(t, env.db.Where("session_id = ?", "portal-edge-session").First(&session).Error)
	require.Equal(t, models.SessionStatusOffline, session.Status)

	emptyUser := createAgentPortalCoverageUser(t, env, "portal-edge-empty-device", "portal-edge-empty")
	response = invokeJSONHandler(t, UnbindAgentLicenseUser, http.MethodPost, "/agent/users/"+emptyUser.UserID+"/unbind", nil, func(c *gin.Context, _ *http.Request) {
		c.Set("agent", &env.agent)
		c.Params = gin.Params{{Key: "id", Value: emptyUser.UserID}}
	})
	require.Equal(t, http.StatusBadRequest, response.Code)

	response = invokeJSONHandler(t, UnbindAgentLicenseUser, http.MethodPost, "/agent/users/missing/unbind", nil, func(c *gin.Context, _ *http.Request) {
		c.Set("agent", &env.agent)
		c.Params = gin.Params{{Key: "id", Value: "missing"}}
	})
	require.Equal(t, http.StatusNotFound, response.Code)

	for _, testCase := range []struct {
		name string
		body any
		id   string
		want int
	}{
		{name: "invalid json", body: "bad", id: user.UserID, want: http.StatusBadRequest},
		{name: "invalid password", body: map[string]any{"new_password": "short"}, id: user.UserID, want: http.StatusBadRequest},
		{name: "not found", body: map[string]any{"new_password": "Secret789"}, id: "missing", want: http.StatusNotFound},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			response := invokeJSONHandler(t, ResetAgentLicenseUserPassword, http.MethodPost, "/agent/users/"+testCase.id+"/reset-password", testCase.body, func(c *gin.Context, _ *http.Request) {
				c.Set("agent", &env.agent)
				c.Params = gin.Params{{Key: "id", Value: testCase.id}}
			})
			require.Equal(t, testCase.want, response.Code)
		})
	}

	response = invokeJSONHandler(t, GenerateAgentLicenseUserResetCode, http.MethodPost, "/agent/users/missing/generate-reset-code", nil, func(c *gin.Context, _ *http.Request) {
		c.Set("agent", &env.agent)
		c.Params = gin.Params{{Key: "id", Value: "missing"}}
	})
	require.Equal(t, http.StatusNotFound, response.Code)
}

func TestAgentPortalUserBatchAndListScopeEdges(t *testing.T) {
	env := setupAgentPortalCardsTestEnv(t)
	user := createAgentPortalCoverageUser(t, env, "portal-scope-user", "portal-scope")

	tooManyIDs := make([]string, 101)
	for i := range tooManyIDs {
		tooManyIDs[i] = user.UserID
	}
	response := invokeJSONHandler(t, BatchUpdateAgentLicenseUsers, http.MethodPost, "/agent/users/batch", map[string]any{"action": "ban", "user_ids": tooManyIDs}, func(c *gin.Context, _ *http.Request) { c.Set("agent", &env.agent) })
	require.Equal(t, http.StatusBadRequest, response.Code)

	response = invokeJSONHandler(t, BatchUpdateAgentLicenseUsers, http.MethodPost, "/agent/users/batch", map[string]any{"action": "ban", "user_ids": []string{"outside-scope"}}, func(c *gin.Context, _ *http.Request) { c.Set("agent", &env.agent) })
	require.Equal(t, http.StatusForbidden, response.Code)

	env.agent.AuthorizedApps = nil
	require.NoError(t, env.db.Model(&models.Agent{}).Where("agent_id = ?", env.agent.AgentID).Update("authorized_apps", models.StringArray{}).Error)
	response = invokeJSONHandler(t, GetAgentLicenseUsers, http.MethodGet, "/agent/users", nil, func(c *gin.Context, _ *http.Request) { c.Set("agent", &env.agent) })
	require.Equal(t, http.StatusOK, response.Code)
	require.Equal(t, float64(0), decodeJSONBody(t, response)["total"])
}
