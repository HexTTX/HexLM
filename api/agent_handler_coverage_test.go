/******************************************************************************
 *  File: api/agent_handler_coverage_test.go
 *  Description: Supplementary coverage tests for agent_handler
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
	"testing"

	"hexlm/database/models"

	"github.com/stretchr/testify/require"
	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"
)

func prepareAgentHandlerCoverageEnv(t *testing.T) *authTestEnv {
	t.Helper()
	env := setupAuthTestEnv(t)
	require.NoError(t, env.db.AutoMigrate(&models.OperationLog{}, &models.Purchase{}, &models.WebhookConfig{}, &models.WebhookDelivery{}, &models.LevelPolicy{}, &models.LevelCredit{}, &models.LevelTrial{}, &models.LevelLedger{}, &models.ActiveDay{}, &models.InviteReward{}, &models.Appeal{}, &models.StoreLink{}, &models.AgentTerms{}, &models.AgentProgram{}))
	return env
}

func TestAgentHandlersCreateListReadAndUpdate(t *testing.T) {
	env := prepareAgentHandlerCoverageEnv(t)
	createResponse := invokeAdminAgentHandler(t, env, http.MethodPost, "/agents", "/agents", map[string]any{
		"name": "Coverage Agent", "contact": "owner", "phone": "13800000000", "email": "agent@example.test",
		"username": "coverage_agent", "password": "Agent123", "status": models.AgentStatusActive, "kind": models.AgentKindWholesaler,
		"terms": map[string]any{
			"rate_ladder":            []map[string]any{{"threshold_minor": 0, "rate_bps": 500}, {"threshold_minor": 500000, "rate_bps": 800, "keep_minor": 300000}},
			"wholesale_discount_bps": 8000, "wholesale_min_qty": 10,
		},
	}, CreateAgent)
	require.Equal(t, http.StatusCreated, createResponse.Code, createResponse.Body.String())
	created := decodeJSONBody(t, createResponse)
	agentID := created["id"].(string)
	require.Equal(t, "coverage_agent", created["username"])
	require.Equal(t, models.AgentKindWholesaler, created["kind"])
	require.Nil(t, created["parent_agent_id"])
	require.EqualValues(t, 8000, created["wholesale_discount_bps"])
	require.Len(t, created["rate_ladder"], 2)
	for _, removed := range []string{"level", "discount_rate", "commission_rate", "password_hash"} {
		require.NotContains(t, created, removed)
	}

	childResponse := invokeAdminAgentHandler(t, env, http.MethodPost, "/agents", "/agents", map[string]any{
		"name": "Coverage Child", "username": "coverage_child", "password": "Agent123", "parent_agent_id": agentID,
	}, CreateAgent)
	require.Equal(t, http.StatusCreated, childResponse.Code, childResponse.Body.String())
	child := decodeJSONBody(t, childResponse)
	require.Equal(t, models.AgentKindPromoter, child["kind"])
	require.Equal(t, models.AgentStatusPending, child["status"])
	require.Equal(t, "Coverage Agent", child["parent_name"])

	listResponse := invokeAdminAgentHandler(t, env, http.MethodGet, "/agents", "/agents?status=active&kind=Wholesaler&q=Coverage", nil, GetAgents)
	require.Equal(t, http.StatusOK, listResponse.Code)
	list := decodeJSONBody(t, listResponse)
	require.Equal(t, float64(1), list["total"])
	listed := list["items"].([]any)[0].(map[string]any)
	require.Equal(t, agentID, listed["id"])
	require.EqualValues(t, 1, listed["child_count"])

	require.Equal(t, http.StatusBadRequest, invokeAdminAgentHandler(t, env, http.MethodGet, "/agents", "/agents?kind=Gold", nil, GetAgents).Code)

	getResponse := invokeAdminAgentHandler(t, env, http.MethodGet, "/agents/:id", "/agents/"+agentID, nil, GetAgent)
	require.Equal(t, http.StatusOK, getResponse.Code)
	require.Equal(t, agentID, decodeJSONBody(t, getResponse)["id"])

	updateResponse := invokeAdminAgentHandler(t, env, http.MethodPut, "/agents/:id", "/agents/"+agentID, map[string]any{
		"name": "Updated Coverage Agent", "remark": "updated", "authorized_apps": []string{env.app1.AppID}, "kind": models.AgentKindPromoter,
	}, UpdateAgent)
	require.Equal(t, http.StatusOK, updateResponse.Code, updateResponse.Body.String())
	updated := decodeJSONBody(t, updateResponse)
	require.Equal(t, "Updated Coverage Agent", updated["name"])
	require.Nil(t, updated["wholesale_discount_bps"], "a promoter keeps no wholesale terms")

	var logs []models.OperationLog
	require.NoError(t, env.db.Where("module = ? AND target_id = ?", agentAuditModule, agentID).Order("created_at").Find(&logs).Error)
	require.Len(t, logs, 2)
	require.Contains(t, logs[0].Detail, "批发型，直属；费率阶梯 2 档 5%–8%；批发付 80%，起订 10 张")
	require.Contains(t, logs[1].Detail, "改为 推广型，直属；费率阶梯 2 档 5%–8%")

	statusResponse := invokeAdminAgentHandler(t, env, http.MethodPut, "/agents/:id/status", "/agents/"+agentID+"/status", map[string]any{"status": models.AgentStatusInactive}, UpdateAgentStatus)
	require.Equal(t, http.StatusOK, statusResponse.Code)
	require.Equal(t, models.AgentStatusInactive, decodeJSONBody(t, statusResponse)["status"])

	deleteResponse := invokeAdminAgentHandler(t, env, http.MethodDelete, "/agents/:id", "/agents/"+agentID, nil, DeleteAgent)
	require.Equal(t, http.StatusConflict, deleteResponse.Code)
	require.Contains(t, deleteResponse.Body.String(), "他还有下级，先把下级换到别的上级或直属会长")
}

func TestAgentProgramHandlers(t *testing.T) {
	env := prepareAgentHandlerCoverageEnv(t)
	getResponse := invokeAdminAgentHandler(t, env, http.MethodGet, "/agents/program", "/agents/program", nil, GetAgentProgram)
	require.Equal(t, http.StatusOK, getResponse.Code)
	require.Equal(t, map[string]any{"renew_window_days": float64(90), "zero_streak_limit": float64(3)}, decodeJSONBody(t, getResponse))

	bad := invokeAdminAgentHandler(t, env, http.MethodPut, "/agents/program", "/agents/program", map[string]any{"renew_window_days": 400, "zero_streak_limit": 3}, UpdateAgentProgram)
	require.Equal(t, http.StatusBadRequest, bad.Code)
	require.Contains(t, bad.Body.String(), "续费窗口填 1 到 365 天")

	putResponse := invokeAdminAgentHandler(t, env, http.MethodPut, "/agents/program", "/agents/program", map[string]any{"renew_window_days": 60, "zero_streak_limit": 4}, UpdateAgentProgram)
	require.Equal(t, http.StatusOK, putResponse.Code, putResponse.Body.String())
	getResponse = invokeAdminAgentHandler(t, env, http.MethodGet, "/agents/program", "/agents/program", nil, GetAgentProgram)
	require.Equal(t, map[string]any{"renew_window_days": float64(60), "zero_streak_limit": float64(4)}, decodeJSONBody(t, getResponse))

	var log models.OperationLog
	require.NoError(t, env.db.Where("module = ? AND action = ?", agentAuditModule, "program").First(&log).Error)
	require.Equal(t, "分销方案: 续费窗口 60 天，连续 4 期零成交停链", log.Detail)
}

func TestAgentHandlersRejectInvalidOwnershipAndInputs(t *testing.T) {
	env := prepareAgentHandlerCoverageEnv(t)
	agent := models.Agent{AgentID: "coverage-existing-agent", UserID: env.admin.UserID, Name: "Existing", Username: "existing_agent", PasswordHash: "hash", Status: models.AgentStatusPending}
	require.NoError(t, env.db.Create(&agent).Error)
	foreign := models.Agent{AgentID: "coverage-foreign-agent", UserID: "someone-else", Name: "Foreign", Username: "foreign_agent", PasswordHash: "hash", Status: models.AgentStatusActive}
	require.NoError(t, env.db.Create(&foreign).Error)

	missingResponse := invokeAdminAgentHandler(t, env, http.MethodGet, "/agents/:id", "/agents/missing", nil, GetAgent)
	require.Equal(t, http.StatusNotFound, missingResponse.Code)
	require.Equal(t, http.StatusNotFound, invokeAdminAgentHandler(t, env, http.MethodGet, "/agents/:id", "/agents/"+foreign.AgentID, nil, GetAgent).Code)
	require.Equal(t, http.StatusNotFound, invokeAdminAgentHandler(t, env, http.MethodDelete, "/agents/:id", "/agents/"+foreign.AgentID, nil, DeleteAgent).Code)
	weakResponse := invokeAdminAgentHandler(t, env, http.MethodPost, "/agents", "/agents", map[string]any{"name": "Weak", "username": "weak", "password": "short"}, CreateAgent)
	require.Equal(t, http.StatusBadRequest, weakResponse.Code)
	invalidStatus := invokeAdminAgentHandler(t, env, http.MethodPut, "/agents/:id/status", "/agents/"+agent.AgentID+"/status", map[string]any{"status": "deleted"}, UpdateAgentStatus)
	require.Equal(t, http.StatusBadRequest, invalidStatus.Code)
	foreignUpline := invokeAdminAgentHandler(t, env, http.MethodPut, "/agents/:id", "/agents/"+agent.AgentID, map[string]any{"parent_agent_id": foreign.AgentID}, UpdateAgent)
	require.Equal(t, http.StatusBadRequest, foreignUpline.Code, "another owner's agent is no upline")
	require.True(t, isValidAgentStatus(models.AgentStatusPending))
	require.False(t, isValidAgentStatus("deleted"))
	require.True(t, isDuplicatedUsernameError(gorm.ErrDuplicatedKey))
	require.False(t, isDuplicatedUsernameError(nil))
}

func TestDeleteAgentRemovesOwnedAgentAndCascadeRecords(t *testing.T) {
	env := prepareAgentHandlerCoverageEnv(t)
	hash, err := bcrypt.GenerateFromPassword([]byte("Agent123"), bcrypt.DefaultCost)
	require.NoError(t, err)
	agent := models.Agent{AgentID: "coverage-delete-agent", UserID: env.admin.UserID, Name: "Delete", Username: "delete_agent", PasswordHash: string(hash), Status: models.AgentStatusActive}
	require.NoError(t, env.db.Create(&agent).Error)
	credited := seedPurchase(t, env.db, models.Purchase{AppID: env.app1.AppID, SoldByAgentID: &agent.AgentID})

	response := invokeAdminAgentHandler(t, env, http.MethodDelete, "/agents/:id", "/agents/"+agent.AgentID, nil, DeleteAgent)
	require.Equal(t, http.StatusOK, response.Code)
	var deleted models.Agent
	require.NoError(t, env.db.Unscoped().First(&deleted, "agent_id = ?", agent.AgentID).Error)
	require.True(t, deleted.DeletedAt.Valid)
	var purchases int64
	require.NoError(t, env.db.Model(&models.Purchase{}).Where("purchase_id = ?", credited.PurchaseID).Count(&purchases).Error)
	require.EqualValues(t, 1, purchases, "purchases credited to the agent outlive the account")
	var log models.OperationLog
	require.NoError(t, env.db.Where("module = ? AND action = ?", agentAuditModule, "delete").First(&log).Error)
	require.Equal(t, "删除游商: Delete（delete_agent）", log.Detail)
}
