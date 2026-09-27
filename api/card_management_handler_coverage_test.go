/******************************************************************************
 *  File: api/card_management_handler_coverage_test.go
 *  Description: Supplementary coverage tests for card_management_handler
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

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestAgentCardHandlersListStatsAndAuthorization(t *testing.T) {
	db := setupCardAPITestEnv(t)
	appID := "agent-card-management-app"
	agentID := "agent-card-management"
	require.NoError(t, db.AutoMigrate(&models.Agent{}, &models.LicenseUser{}, &models.AgentAuditRecord{}))
	require.NoError(t, db.Create(&models.App{AppID: appID, UserID: "agent-owner", Name: "Agent App"}).Error)
	agent := models.Agent{AgentID: agentID, UserID: "agent-owner", Name: "Agent", Status: models.AgentStatusActive, AuthorizedApps: models.StringArray{appID}}
	require.NoError(t, db.Create(&agent).Error)
	require.NoError(t, db.Create(&models.Card{CardID: "agent-card-management", AppID: appID, AgentID: agentID, Code: "AGENT-CODE", Type: "month", Status: models.CardStatusUnused, BatchNo: "agent-batch"}).Error)
	require.NoError(t, db.Create(&models.AgentAuditRecord{RecordID: "agent-card-audit", CardID: "agent-card-management", AppID: appID, AgentID: agentID, UserID: "agent-owner", CardCode: "AGENT-CODE", Status: models.AuditRecordStatusUnused}).Error)
	withAgent := func(c *gin.Context, _ *http.Request) { c.Set("agent", &agent) }
	response := invokeJSONHandler(t, GetAgentCards, http.MethodGet, "/api/v1/agent/cards?app_id="+appID, nil, withAgent)
	require.Equal(t, http.StatusOK, response.Code)
	list := decodeJSONBody(t, response)
	require.Equal(t, float64(1), list["total"])
	require.Len(t, list["items"], 1)
	require.NotEqual(t, "AGENT-CODE", list["items"].([]any)[0].(map[string]any)["code"])
	response = invokeJSONHandler(t, GetAgentCardStats, http.MethodGet, "/api/v1/agent/cards/stats?app_id="+appID, nil, withAgent)
	require.Equal(t, http.StatusOK, response.Code)
	require.Equal(t, float64(1), decodeJSONBody(t, response)["total"])
	response = invokeJSONHandler(t, GetAgentCards, http.MethodGet, "/api/v1/agent/cards?app_id=foreign", nil, withAgent)
	require.Equal(t, http.StatusForbidden, response.Code)
	response = invokeJSONHandler(t, GetAgentCards, http.MethodGet, "/api/v1/agent/cards", nil, nil)
	require.Equal(t, http.StatusUnauthorized, response.Code)
}
