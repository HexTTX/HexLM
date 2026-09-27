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
	"time"

	"hexlm/database/models"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestCardManagementHandlersListStatsExportAndBatchDelete(t *testing.T) {
	db := setupCardAPITestEnv(t)
	ownerID := "card-management-owner"
	appID := "card-management-app"
	require.NoError(t, db.AutoMigrate(&models.LicenseUser{}, &models.Agent{}))
	require.NoError(t, db.Create(&models.App{AppID: appID, UserID: ownerID, Name: "Card App"}).Error)
	usedBy := "card-management-user"
	require.NoError(t, db.Create(&models.LicenseUser{UserID: usedBy, AppID: appID, Username: "Card User"}).Error)
	expires := time.Now().Add(-time.Hour)
	require.NoError(t, db.Create([]models.Card{
		{CardID: "card-management-unused", AppID: appID, Code: "UNUSED-CODE", Type: "month", Status: models.CardStatusUnused, BatchNo: "batch-a"},
		{CardID: "card-management-used", AppID: appID, Code: "USED-CODE", Type: "month", Status: models.CardStatusBound, UsedBy: &usedBy, BatchNo: "batch-a"},
		{CardID: "card-management-expired", AppID: appID, Code: "EXPIRED-CODE", Type: "month", Status: models.CardStatusExpired, ExpiresAt: &expires, BatchNo: "batch-b"},
	}).Error)
	withOwner := func(c *gin.Context, _ *http.Request) { c.Set("user_id", ownerID) }

	response := invokeJSONHandler(t, GetCards, http.MethodGet, "/api/v1/license/cards?app_id="+appID+"&status=all&page=0&page_size=200", nil, withOwner)
	require.Equal(t, http.StatusOK, response.Code)
	list := decodeJSONBody(t, response)
	require.Equal(t, float64(3), list["total"])
	require.Len(t, list["items"], 3)
	items := list["items"].([]any)
	for _, item := range items {
		if item.(map[string]any)["id"] == "card-management-used" {
			require.Equal(t, "Card User", item.(map[string]any)["used_by_name"])
		}
	}

	response = invokeJSONHandler(t, GetCardStats, http.MethodGet, "/api/v1/license/cards/stats?app_id="+appID, nil, withOwner)
	require.Equal(t, http.StatusOK, response.Code)
	stats := decodeJSONBody(t, response)
	require.Equal(t, float64(3), stats["total"])
	require.Equal(t, float64(1), stats["unused"])
	require.Equal(t, float64(1), stats["used"])
	require.Equal(t, float64(1), stats["expired"])

	response = invokeJSONHandler(t, ExportCards, http.MethodGet, "/api/v1/license/cards/export?app_id="+appID+"&batch_no=batch-a", nil, withOwner)
	require.Equal(t, http.StatusOK, response.Code)
	exported := decodeJSONBody(t, response)
	require.Equal(t, float64(2), exported["count"])
	require.Len(t, exported["codes"], 2)

	response = invokeJSONHandler(t, BatchDeleteByBatch, http.MethodPost, "/api/v1/license/cards/batch-delete", map[string]any{"app_id": appID, "batch_no": "batch-b"}, withOwner)
	require.Equal(t, http.StatusOK, response.Code)
	require.Equal(t, float64(1), decodeJSONBody(t, response)["count"])
	var deleted models.Card
	require.NoError(t, db.Unscoped().First(&deleted, "card_id = ?", "card-management-expired").Error)
	require.True(t, deleted.DeletedAt.Valid)

	response = invokeJSONHandler(t, BatchDeleteCards, http.MethodPost, "/api/v1/license/cards/batch-delete", map[string]any{"ids": []string{"card-management-unused"}}, withOwner)
	require.Equal(t, http.StatusOK, response.Code)
	response = invokeJSONHandler(t, DeleteCard, http.MethodDelete, "/api/v1/license/cards/card-management-used", nil, func(c *gin.Context, req *http.Request) {
		withOwner(c, req)
		c.Params = gin.Params{{Key: "id", Value: "card-management-used"}}
	})
	require.Equal(t, http.StatusOK, response.Code)
}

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
