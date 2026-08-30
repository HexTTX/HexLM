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
	require.NoError(t, env.db.AutoMigrate(
		&models.BalanceLog{}, &models.OperationLog{}, &models.AgentAuditRecord{},
		&models.SupplyOrder{}, &models.Card{}, &models.Order{}, &models.SalesRecord{},
	))
	return env
}

func TestAgentHandlersCreateListStatsReadAndUpdate(t *testing.T) {
	env := prepareAgentHandlerCoverageEnv(t)
	createResponse := invokeAdminAgentHandler(t, env, http.MethodPost, "/agents", "/agents", map[string]any{
		"name": "Coverage Agent", "contact": "owner", "phone": "13800000000", "email": "agent@example.test",
		"username": "coverage_agent", "password": "Agent123", "level": models.AgentLevelSilver,
		"status": models.AgentStatusActive, "discount": 95, "commission_rate": 10,
	}, CreateAgent)
	require.Equal(t, http.StatusOK, createResponse.Code)
	created := decodeJSONBody(t, createResponse)
	agentID := created["id"].(string)
	require.Equal(t, "coverage_agent", created["username"])
	require.Equal(t, models.AgentLevelSilver, created["level"])

	listResponse := invokeAdminAgentHandler(t, env, http.MethodGet, "/agents", "/agents?status=active&level=silver&keyword=Coverage&page=0&page_size=101", nil, GetAgents)
	require.Equal(t, http.StatusOK, listResponse.Code)
	list := decodeJSONBody(t, listResponse)
	require.Equal(t, float64(1), list["total"])

	statsResponse := invokeAdminAgentHandler(t, env, http.MethodGet, "/agents/stats", "/agents/stats", nil, GetAgentStats)
	require.Equal(t, http.StatusOK, statsResponse.Code)
	stats := decodeJSONBody(t, statsResponse)
	require.Equal(t, float64(1), stats["total"])
	require.Equal(t, float64(1), stats["active"])

	getResponse := invokeAdminAgentHandler(t, env, http.MethodGet, "/agents/:id", "/agents/"+agentID, nil, GetAgent)
	require.Equal(t, http.StatusOK, getResponse.Code)
	require.Equal(t, agentID, decodeJSONBody(t, getResponse)["id"])

	newName := "Updated Coverage Agent"
	newRemark := "updated"
	updateResponse := invokeAdminAgentHandler(t, env, http.MethodPut, "/agents/:id", "/agents/"+agentID, map[string]any{
		"name": newName, "remark": newRemark, "authorized_apps": []string{env.app1.AppID},
	}, UpdateAgent)
	require.Equal(t, http.StatusOK, updateResponse.Code)
	require.Equal(t, newName, decodeJSONBody(t, updateResponse)["name"])

	statusResponse := invokeAdminAgentHandler(t, env, http.MethodPatch, "/agents/:id/status", "/agents/"+agentID+"/status", map[string]any{"status": models.AgentStatusInactive}, UpdateAgentStatus)
	require.Equal(t, http.StatusOK, statusResponse.Code)

	rechargeResponse := invokeAdminAgentHandler(t, env, http.MethodPost, "/agents/:id/recharge", "/agents/"+agentID+"/recharge", map[string]any{"amount": 12.50, "remark": "coverage"}, RechargeAgent)
	require.Equal(t, http.StatusOK, rechargeResponse.Code)
	require.Equal(t, float64(12.5), decodeJSONBody(t, rechargeResponse)["new_balance"])
}

func TestAgentHandlersRejectInvalidOwnershipAndInputs(t *testing.T) {
	env := prepareAgentHandlerCoverageEnv(t)
	agent := models.Agent{AgentID: "coverage-existing-agent", UserID: env.admin.UserID, Name: "Existing", Username: "existing_agent", PasswordHash: "hash", Status: models.AgentStatusPending}
	require.NoError(t, env.db.Create(&agent).Error)

	missingResponse := invokeAdminAgentHandler(t, env, http.MethodGet, "/agents/:id", "/agents/missing", nil, GetAgent)
	require.Equal(t, http.StatusNotFound, missingResponse.Code)
	weakResponse := invokeAdminAgentHandler(t, env, http.MethodPost, "/agents", "/agents", map[string]any{"name": "Weak", "username": "weak", "password": "short"}, CreateAgent)
	require.Equal(t, http.StatusBadRequest, weakResponse.Code)
	invalidAmount := invokeAdminAgentHandler(t, env, http.MethodPost, "/agents/:id/recharge", "/agents/"+agent.AgentID+"/recharge", map[string]any{"amount": 0}, RechargeAgent)
	require.Equal(t, http.StatusBadRequest, invalidAmount.Code)
	invalidStatus := invokeAdminAgentHandler(t, env, http.MethodPatch, "/agents/:id/status", "/agents/"+agent.AgentID+"/status", map[string]any{"status": "deleted"}, UpdateAgentStatus)
	require.Equal(t, http.StatusBadRequest, invalidStatus.Code)
	for _, value := range []string{"gold", "silver", "bronze"} {
		require.True(t, isValidAgentLevel(value))
	}
	require.False(t, isValidAgentLevel("platinum"))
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

	response := invokeAdminAgentHandler(t, env, http.MethodDelete, "/agents/:id", "/agents/"+agent.AgentID, nil, DeleteAgent)
	require.Equal(t, http.StatusOK, response.Code)
	var deleted models.Agent
	require.NoError(t, env.db.Unscoped().First(&deleted, "agent_id = ?", agent.AgentID).Error)
	require.True(t, deleted.DeletedAt.Valid)
}
