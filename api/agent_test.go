/******************************************************************************
 *  File: api/agent_test.go
 *  Description: Unit tests for agent module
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
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"hexlm/database/models"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"golang.org/x/crypto/bcrypt"
)

func invokeAdminAgentHandler(t *testing.T, env *authTestEnv, method, routePath, requestPath string, body map[string]any, handler gin.HandlerFunc) *httptest.ResponseRecorder {
	t.Helper()

	r := gin.New()
	r.Handle(method, routePath, func(c *gin.Context) {
		c.Set("user_id", env.admin.UserID)
		handler(c)
	})

	jsonBody, err := json.Marshal(body)
	require.NoError(t, err)

	req := httptest.NewRequest(method, requestPath, bytes.NewReader(jsonBody))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	return w
}

func TestCreateAgentRejectsWeakPassword(t *testing.T) {
	env := setupAuthTestEnv(t)

	w := invokeAdminAgentHandler(t, env, http.MethodPost, "/agents", "/agents", map[string]any{
		"name":     "Weak Agent",
		"username": "weak_agent",
		"password": "secret123",
	}, CreateAgent)

	require.Equal(t, http.StatusBadRequest, w.Code)
	require.Contains(t, w.Body.String(), "8-16 位")

	var count int64
	require.NoError(t, env.db.Model(&models.Agent{}).Where("username = ?", "weak_agent").Count(&count).Error)
	require.Zero(t, count)
}

func TestUpdateAgentRejectsWeakPassword(t *testing.T) {
	env := setupAuthTestEnv(t)
	passwordHash, err := bcrypt.GenerateFromPassword([]byte("Agent123"), bcrypt.DefaultCost)
	require.NoError(t, err)
	require.NoError(t, env.db.Create(&models.Agent{
		AgentID:      "agent-weak-update",
		UserID:       env.admin.UserID,
		Name:         "Weak Update",
		Username:     "agent_weak_update",
		PasswordHash: string(passwordHash),
		Status:       models.AgentStatusActive,
		AuthorizedApps: models.StringArray{
			env.app1.AppID,
		},
	}).Error)

	w := invokeAdminAgentHandler(t, env, http.MethodPut, "/agents/:id", "/agents/agent-weak-update", map[string]any{
		"authorized_apps": []string{env.app2.AppID},
		"password":        "Secret12345678901",
	}, UpdateAgent)

	require.Equal(t, http.StatusBadRequest, w.Code)
	require.Contains(t, w.Body.String(), "8-16 位")

	var agent models.Agent
	require.NoError(t, env.db.Where("agent_id = ?", "agent-weak-update").First(&agent).Error)
	require.NoError(t, bcrypt.CompareHashAndPassword([]byte(agent.PasswordHash), []byte("Agent123")))
	require.Equal(t, models.StringArray{env.app1.AppID}, agent.AuthorizedApps)
}
