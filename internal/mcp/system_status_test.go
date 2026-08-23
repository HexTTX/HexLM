/******************************************************************************
 *  File: internal/mcp/system_status_test.go
 *  Description: Unit tests for system_status module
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
	"errors"
	"testing"

	"hexlm/database/models"
	"hexlm/internal/services"

	"github.com/stretchr/testify/require"
)

type systemStatusTestService struct {
	admin      services.AdminSystemHealthStatus
	adminErr   error
	agent      services.AgentPortalSystemHealthStatus
	adminCalls int
	agentCalls int
}

func (s *systemStatusTestService) GetAdminSystemHealth(context.Context) (services.AdminSystemHealthStatus, error) {
	s.adminCalls++
	return s.admin, s.adminErr
}

func (s *systemStatusTestService) GetAgentPortalSystemHealth() services.AgentPortalSystemHealthStatus {
	s.agentCalls++
	return s.agent
}

func useMCPSystemStatusTestService(t *testing.T, service mcpSystemStatusReader) {
	t.Helper()

	original := mcpSystemStatusService
	mcpSystemStatusService = func() mcpSystemStatusReader { return service }
	t.Cleanup(func() { mcpSystemStatusService = original })
}

func TestSystemStatusHandlerReturnsRoleScopedStatus(t *testing.T) {
	service := &systemStatusTestService{
		admin: services.AdminSystemHealthStatus{Services: []services.SystemHealthServiceStatus{
			{ID: "api", Name: "API 服务", Status: services.SystemHealthStatusOperational, Latency: 1},
			{ID: "db", Name: "数据库", Status: services.SystemHealthStatusDegraded, Latency: 999},
		}},
		agent: services.AgentPortalSystemHealthStatus{Services: []services.AgentPortalServiceStatus{{
			ID: "agent_portal", Name: "代理门户", Status: services.SystemHealthStatusOperational,
		}}},
	}
	useMCPSystemStatusTestService(t, service)
	discardMCPToolCallAudit(t)

	definition := systemStatusTool()
	adminResult, err := definition.call(context.Background(), Principal{
		OwnerType:       models.MCPTokenOwnerTypeAdmin,
		UserID:          "admin-a",
		Role:            models.UserRoleAdmin,
		PermissionLevel: models.MCPTokenPermissionReadOnly,
	}, toolCallRequest(`{}`))
	require.NoError(t, err)
	require.False(t, adminResult.IsError)

	var adminResponse services.AdminSystemHealthStatus
	require.NoError(t, json.Unmarshal([]byte(toolErrorText(t, adminResult)), &adminResponse))
	require.Equal(t, service.admin, adminResponse)
	require.Equal(t, 1, service.adminCalls)
	require.Zero(t, service.agentCalls)

	agentResult, err := definition.call(context.Background(), Principal{
		OwnerType:        models.MCPTokenOwnerTypeAgent,
		Role:             models.UserRoleAgent,
		PermissionLevel:  models.MCPTokenPermissionReadOnly,
		AgentID:          "agent-a",
		AgentOwnerUserID: "admin-a",
	}, toolCallRequest(`{}`))
	require.NoError(t, err)
	require.False(t, agentResult.IsError)

	var agentResponse map[string]any
	require.NoError(t, json.Unmarshal([]byte(toolErrorText(t, agentResult)), &agentResponse))
	require.Equal(t, map[string]any{
		"services": []any{map[string]any{
			"id": "agent_portal", "name": "代理门户", "status": services.SystemHealthStatusOperational,
		}},
	}, agentResponse)
	require.Equal(t, 1, service.agentCalls)
}

func TestSystemStatusHandlerRejectsInvalidCallsAndServiceFailures(t *testing.T) {
	discardMCPToolCallAudit(t)

	definition := systemStatusTool()
	validAgent := Principal{
		OwnerType:        models.MCPTokenOwnerTypeAgent,
		Role:             models.UserRoleAgent,
		PermissionLevel:  models.MCPTokenPermissionReadOnly,
		AgentID:          "agent-a",
		AgentOwnerUserID: "admin-a",
	}
	invalidService := &systemStatusTestService{}
	useMCPSystemStatusTestService(t, invalidService)

	result, err := definition.call(context.Background(), validAgent, toolCallRequest(`{"unexpected":true}`))
	require.NoError(t, err)
	require.True(t, result.IsError)
	require.Equal(t, ErrToolUnexpectedArguments.Error(), toolErrorText(t, result))
	require.Zero(t, invalidService.adminCalls)
	require.Zero(t, invalidService.agentCalls)

	result, err = definition.call(context.Background(), Principal{
		OwnerType:       models.MCPTokenOwnerTypeAdmin,
		Role:            "viewer",
		PermissionLevel: models.MCPTokenPermissionReadOnly,
	}, toolCallRequest(`{}`))
	require.NoError(t, err)
	require.True(t, result.IsError)
	require.Equal(t, ErrToolNotAuthorized.Error(), toolErrorText(t, result))
	require.Zero(t, invalidService.adminCalls)

	failingService := &systemStatusTestService{adminErr: errors.New("service unavailable")}
	mcpSystemStatusService = func() mcpSystemStatusReader { return failingService }
	result, err = definition.call(context.Background(), Principal{
		OwnerType:       models.MCPTokenOwnerTypeAdmin,
		UserID:          "admin-a",
		Role:            models.UserRoleAdmin,
		PermissionLevel: models.MCPTokenPermissionReadOnly,
	}, toolCallRequest(`{}`))
	require.NoError(t, err)
	require.True(t, result.IsError)
	require.Equal(t, ErrToolSystemStatusUnavailable.Error(), toolErrorText(t, result))
	require.Equal(t, 1, failingService.adminCalls)
}
