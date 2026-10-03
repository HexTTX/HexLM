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

	var reader *bytes.Reader
	if body == nil {
		reader = bytes.NewReader(nil)
	} else {
		jsonBody, err := json.Marshal(body)
		require.NoError(t, err)
		reader = bytes.NewReader(jsonBody)
	}

	req := httptest.NewRequest(method, requestPath, reader)
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	return w
}

func TestCreateAgentRejectsWeakPassword(t *testing.T) {
	env := prepareAgentHandlerCoverageEnv(t)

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
	env := prepareAgentHandlerCoverageEnv(t)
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

func TestCreateAgentRejectsInvalidInput(t *testing.T) {
	env := prepareAgentHandlerCoverageEnv(t)
	base := func(extra map[string]any) map[string]any {
		body := map[string]any{"name": "Invalid Agent", "username": "invalid_agent", "password": "Agent123"}
		for key, value := range extra {
			body[key] = value
		}
		return body
	}

	tests := []struct {
		name  string
		body  map[string]any
		words string
	}{
		{"kind", base(map[string]any{"kind": "Reseller"}), "型号只有推广型与批发型"},
		{"status", base(map[string]any{"status": "deleted"}), "状态只有正常、停用与待审核"},
		{"retired level", base(map[string]any{"level": "gold"}), agentBadRequestMessage},
		{"empty name", base(map[string]any{"name": "  "}), "请填游商名称"},
		{"long phone", base(map[string]any{"phone": "123456789012345678901"}), "电话最多 20 字"},
		{"missing upline", base(map[string]any{"parent_agent_id": "nobody"}), "上级要选会长名下别的游商"},
		{"ladder", base(map[string]any{"terms": map[string]any{"rate_ladder": []map[string]any{{"threshold_minor": 100, "rate_bps": 500}}}}), "费率阶梯：第一档门槛为零，没有保级线"},
		{"wholesale", base(map[string]any{"kind": "Wholesaler", "terms": map[string]any{"wholesale_min_qty": 0}}), "起订量至少 1 张"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := invokeAdminAgentHandler(t, env, http.MethodPost, "/agents", "/agents", tt.body, CreateAgent)

			require.Equal(t, http.StatusBadRequest, w.Code, w.Body.String())
			require.Contains(t, w.Body.String(), tt.words)
		})
	}
	var count int64
	require.NoError(t, env.db.Model(&models.Agent{}).Count(&count).Error)
	require.Zero(t, count, "a rejected agent is not created")
}

func TestUpdateAgentRejectsInvalidInput(t *testing.T) {
	env := prepareAgentHandlerCoverageEnv(t)
	require.NoError(t, env.db.Create(&models.Agent{
		AgentID: "agent-invalid-enum-update", UserID: env.admin.UserID, Name: "Enum Update",
		Username: "enum_update_agent", PasswordHash: "hash", Kind: models.AgentKindWholesaler,
		Status: models.AgentStatusActive, AuthorizedApps: models.StringArray{env.app1.AppID},
	}).Error)

	tests := []struct {
		name  string
		body  map[string]any
		code  int
		words string
	}{
		{"kind", map[string]any{"kind": "Reseller"}, http.StatusBadRequest, "型号只有推广型与批发型"},
		{"status", map[string]any{"status": "deleted"}, http.StatusBadRequest, "状态只有正常、停用与待审核"},
		{"self upline", map[string]any{"parent_agent_id": "agent-invalid-enum-update"}, http.StatusBadRequest, "不能是他自己或他的下级"},
		{"retired discount", map[string]any{"discount": 80}, http.StatusBadRequest, agentBadRequestMessage},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := invokeAdminAgentHandler(t, env, http.MethodPut, "/agents/:id", "/agents/agent-invalid-enum-update", tt.body, UpdateAgent)

			require.Equal(t, tt.code, w.Code, w.Body.String())
			require.Contains(t, w.Body.String(), tt.words)
		})
	}

	var agent models.Agent
	require.NoError(t, env.db.Where("agent_id = ?", "agent-invalid-enum-update").First(&agent).Error)
	require.Equal(t, models.AgentKindWholesaler, agent.Kind)
	require.Equal(t, models.AgentStatusActive, agent.Status)
	require.Nil(t, agent.ParentAgentID)
}
