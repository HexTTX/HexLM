/******************************************************************************
 *  File: internal/mcp/audit_records_test.go
 *  Description: Unit tests for audit_records module
 *  
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-08-20
 *  
 *  Dependencies: none
 *  
 *  Notes:
 *    - (see code for details)
 *  
 *  (c) 2026 Devin Bell. All rights reserved.
 ******************************************************************************/

package mcp

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"hexlm/database/models"
	"hexlm/internal/services"

	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func useMCPAuditTestServices(t *testing.T, db *gorm.DB) {
	t.Helper()

	originalAdmin := mcpAgentAuditService
	mcpAgentAuditService = func() *services.AgentAuditService {
		return services.NewAgentAuditService(db)
	}
	t.Cleanup(func() { mcpAgentAuditService = originalAdmin })

	originalAgent := mcpAgentPortalAuditService
	mcpAgentPortalAuditService = func() *services.AgentPortalAuditService {
		return services.NewAgentPortalAuditService(db)
	}
	t.Cleanup(func() { mcpAgentPortalAuditService = originalAgent })
}

func TestAuditRecordsHandlerScopesAgentRecordsAndOmitsCardCredentials(t *testing.T) {
	db := setupMCPAgentAppsTestDB(t)
	require.NoError(t, db.AutoMigrate(&models.Agent{}, &models.AgentAuditRecord{}))
	useMCPAgentAppsTestService(t, db)
	useMCPAuditTestServices(t, db)
	discardMCPToolCallAudit(t)

	for _, app := range []models.App{
		{AppID: "app-authorized", UserID: "owner-a", Name: "Authorized", Status: "active", AgentEnabled: true},
		{AppID: "app-unassigned", UserID: "owner-a", Name: "Unassigned", Status: "active", AgentEnabled: true},
	} {
		require.NoError(t, db.Session(&gorm.Session{SkipHooks: true}).Create(&app).Error)
	}
	now := time.Date(2026, 8, 20, 9, 0, 0, 0, time.UTC)
	for _, record := range []models.AgentAuditRecord{
		{RecordID: "audit-authorized", UserID: "owner-a", AgentID: "agent-a", AgentName: "Agent A", AppID: "app-authorized", CardID: "card-authorized", CardCode: "MCP-MUST-NOT-LEAK-CARD-CODE", ProductName: "前台套餐", SupplyOrderID: "supply-authorized", SupplyOrder: "SUP-AUTHORIZED", FetchTime: now, Status: models.AuditRecordStatusUnused},
		{RecordID: "audit-unassigned", UserID: "owner-a", AgentID: "agent-a", AppID: "app-unassigned", CardID: "card-unassigned", CardCode: "MCP-MUST-NOT-LEAK-UNASSIGNED", FetchTime: now, Status: models.AuditRecordStatusUnused},
		{RecordID: "audit-other-agent", UserID: "owner-a", AgentID: "agent-b", AppID: "app-authorized", CardID: "card-other-agent", CardCode: "MCP-MUST-NOT-LEAK-OTHER", FetchTime: now, Status: models.AuditRecordStatusUnused},
	} {
		require.NoError(t, db.Create(&record).Error)
	}

	principal := Principal{
		OwnerType:        models.MCPTokenOwnerTypeAgent,
		Role:             models.UserRoleAgent,
		PermissionLevel:  models.MCPTokenPermissionReadOnly,
		AgentID:          "agent-a",
		AgentOwnerUserID: "owner-a",
		AuthorizedAppIDs: []string{"app-authorized"},
	}
	result, err := auditRecordsTool().call(context.Background(), principal, toolCallRequest(`{}`))
	require.NoError(t, err)
	require.False(t, result.IsError)

	payload := toolErrorText(t, result)
	require.NotContains(t, payload, "MCP-MUST-NOT-LEAK")
	var response auditRecordsResult
	require.NoError(t, json.Unmarshal([]byte(payload), &response))
	require.Equal(t, int64(1), response.Total)
	require.Len(t, response.Items, 1)
	require.Equal(t, "audit-authorized", response.Items[0].ID)
	require.Equal(t, "card-authorized", response.Items[0].CardID)

	result, err = auditRecordsTool().call(context.Background(), principal, toolCallRequest(`{"keyword":" 前%台_套餐 "}`))
	require.NoError(t, err)
	require.False(t, result.IsError)
	var filtered auditRecordsResult
	require.NoError(t, json.Unmarshal([]byte(toolErrorText(t, result)), &filtered))
	require.Equal(t, int64(1), filtered.Total)
	require.Equal(t, "audit-authorized", filtered.Items[0].ID)

	var raw map[string]json.RawMessage
	require.NoError(t, json.Unmarshal([]byte(payload), &raw))
	var items []map[string]json.RawMessage
	require.NoError(t, json.Unmarshal(raw["items"], &items))
	for _, key := range []string{"card_code", "user_id"} {
		require.NotContains(t, items[0], key)
	}

	result, err = auditRecordsTool().call(context.Background(), principal, toolCallRequest(`{"app_id":"app-unassigned"}`))
	require.NoError(t, err)
	require.True(t, result.IsError)
	require.Equal(t, ErrToolAppNotAuthorized.Error(), toolErrorText(t, result))
}

func TestAuditRecordsHandlerScopesAdministratorAndAppliesDateFilters(t *testing.T) {
	db := setupMCPAgentAppsTestDB(t)
	require.NoError(t, db.AutoMigrate(&models.AgentAuditRecord{}))
	useMCPSupplyOrderTestServices(t, db)
	useMCPAuditTestServices(t, db)
	discardMCPToolCallAudit(t)

	for _, app := range []models.App{
		{AppID: "app-owned", UserID: "owner-a", Name: "Owned", Status: "active"},
		{AppID: "app-other", UserID: "owner-b", Name: "Other", Status: "active"},
	} {
		require.NoError(t, db.Session(&gorm.Session{SkipHooks: true}).Create(&app).Error)
	}
	for _, record := range []models.AgentAuditRecord{
		{RecordID: "audit-owned", UserID: "owner-a", AgentID: "agent-a", AppID: "app-owned", CardID: "card-owned", CardCode: "MCP-MUST-NOT-LEAK-ADMIN", FetchTime: time.Date(2026, 8, 20, 12, 0, 0, 0, time.UTC), Status: models.AuditRecordStatusUsed},
		{RecordID: "audit-outside-date", UserID: "owner-a", AgentID: "agent-a", AppID: "app-owned", CardID: "card-outside-date", FetchTime: time.Date(2026, 8, 21, 12, 0, 0, 0, time.UTC), Status: models.AuditRecordStatusUsed},
		{RecordID: "audit-other-owner", UserID: "owner-b", AgentID: "agent-b", AppID: "app-other", CardID: "card-other-owner", FetchTime: time.Date(2026, 8, 20, 12, 0, 0, 0, time.UTC), Status: models.AuditRecordStatusUsed},
	} {
		require.NoError(t, db.Create(&record).Error)
	}

	principal := Principal{OwnerType: models.MCPTokenOwnerTypeAdmin, UserID: "owner-a", Role: models.UserRoleAdmin, PermissionLevel: models.MCPTokenPermissionReadOnly}
	result, err := auditRecordsTool().call(context.Background(), principal, toolCallRequest(`{"app_id":"app-owned","agent_id":"agent-a","status":"used","start_date":"2026-08-20","end_date":"2026-08-20"}`))
	require.NoError(t, err)
	require.False(t, result.IsError)

	payload := toolErrorText(t, result)
	require.NotContains(t, payload, "MCP-MUST-NOT-LEAK-ADMIN")
	var response auditRecordsResult
	require.NoError(t, json.Unmarshal([]byte(payload), &response))
	require.Equal(t, int64(1), response.Total)
	require.Equal(t, "audit-owned", response.Items[0].ID)

	result, err = auditRecordsTool().call(context.Background(), principal, toolCallRequest(`{"app_id":"app-other"}`))
	require.NoError(t, err)
	require.True(t, result.IsError)
	require.Equal(t, ErrToolAppNotAuthorized.Error(), toolErrorText(t, result))
}

func TestAuditRecordsHandlerRejectsInvalidAndAgentOnlyFiltersBeforeQuerying(t *testing.T) {
	originalPortal := mcpAgentPortalService
	mcpAgentPortalService = func() *services.AgentPortalService {
		t.Fatal("audit_records must reject invalid or forbidden filters before querying")
		return nil
	}
	t.Cleanup(func() { mcpAgentPortalService = originalPortal })
	discardMCPToolCallAudit(t)

	definition := auditRecordsTool()
	require.Equal(t, false, definition.InputSchema["additionalProperties"])
	principal := Principal{
		OwnerType:        models.MCPTokenOwnerTypeAgent,
		Role:             models.UserRoleAgent,
		PermissionLevel:  models.MCPTokenPermissionReadOnly,
		AgentID:          "agent-a",
		AgentOwnerUserID: "owner-a",
	}
	for _, arguments := range []string{
		`{"unexpected":true}`,
		`{"status":"invalid"}`,
		`{"start_date":"2026-08-40"}`,
		`{"start_date":"2026-08-22","end_date":"2026-08-21"}`,
		`{"page":0}`,
		`{"keyword":42}`,
	} {
		result, err := definition.call(context.Background(), principal, toolCallRequest(arguments))
		require.NoError(t, err)
		require.True(t, result.IsError)
		require.Equal(t, ErrToolAuditRecordsInvalidArguments.Error(), toolErrorText(t, result))
	}

	for _, arguments := range []string{
		`{"agent_id":"agent-b"}`,
		`{"start_date":"2026-08-20"}`,
		`{"end_date":"2026-08-20"}`,
	} {
		result, err := definition.call(context.Background(), principal, toolCallRequest(arguments))
		require.NoError(t, err)
		require.True(t, result.IsError)
		require.Equal(t, ErrToolAgentAuditRecordFilterDenied.Error(), toolErrorText(t, result))
	}
}
