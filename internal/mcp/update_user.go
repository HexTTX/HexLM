/******************************************************************************
 *  File: internal/mcp/update_user.go
 *  Description: MCP tools for user, with helper functions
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
	"strings"

	"hexlm/database/models"
	"hexlm/internal/kit"
	"hexlm/internal/services"

	mcpgo "github.com/modelcontextprotocol/go-sdk/mcp"
	"go.uber.org/zap"
)

var (
	ErrToolUpdateUserInvalidArguments = errors.New("MCP update_user requires a user_id and at least one valid user field")
	ErrToolUpdateUserUnavailable      = errors.New("MCP update_user is temporarily unavailable")
)

func updateUserTool() ToolDefinition {
	return ToolDefinition{
		Name:        "update_user",
		Description: "更新代理商授权用户",
		InputSchema: map[string]any{
			"type":                 "object",
			"additionalProperties": false,
			"required":             []string{"user_id"},
			"properties": map[string]any{
				"user_id":        map[string]any{"type": "string", "minLength": 1, "maxLength": 36},
				"email":          map[string]any{"type": "string", "maxLength": 128},
				"vip_level":      map[string]any{"type": "integer", "minimum": 0},
				"balance_time":   map[string]any{"type": "integer", "minimum": 0},
				"balance_points": map[string]any{"type": "integer", "minimum": 0},
				"unbind_quota":   map[string]any{"type": "integer", "minimum": 0},
				"status":         map[string]any{"type": "string", "enum": []string{models.UserStatusActive, models.UserStatusExpired, models.UserStatusBanned, models.UserStatusFrozen}},
			},
		},
		Handler:      updateUserHandler,
		Role:         ToolRoleAgent,
		Scope:        ToolScopeAgentApp,
		Severity:     ToolSeverityLowRisk,
		RateLimitKey: "agent.user.update",
	}
}

func updateUserHandler(ctx context.Context, invocation ToolInvocation, request *mcpgo.CallToolRequest) (*mcpgo.CallToolResult, error) {
	userID, updates, err := parseUpdateUserArguments(request)
	if err != nil {
		return toolErrorResult(err), nil
	}
	if err := ctx.Err(); err != nil {
		return toolErrorResult(ErrToolUpdateUserUnavailable), nil
	}
	agent, err := agentFromInvocation(invocation)
	if err != nil {
		return toolErrorResult(ErrToolAgentScopeRequired), nil
	}
	portalUsers := mcpAgentPortalUserService().WithContext(ctx)
	updated, err := portalUsers.UpdateUserForAgent(agent.AgentID, agent.UserID, userID, updates)
	if err != nil {
		if errors.Is(err, services.ErrAgentPortalUserNotFound) || errors.Is(err, services.ErrAgentPortalUserForbidden) {
			return toolErrorResult(ErrToolUserNotFound), nil
		}
		kit.Logger.Error("MCP 更新代理授权用户失败", zap.String("agent_id", agent.AgentID), zap.String("user_id", userID), zap.Error(err))
		return toolErrorResult(ErrToolUpdateUserUnavailable), nil
	}
	payload, err := json.Marshal(mcpUserSummaryFor(*updated))
	if err != nil {
		return toolErrorResult(ErrToolUpdateUserUnavailable), nil
	}
	return &mcpgo.CallToolResult{Content: []mcpgo.Content{&mcpgo.TextContent{Text: string(payload)}}}, nil
}

func parseUpdateUserArguments(request *mcpgo.CallToolRequest) (string, map[string]interface{}, error) {
	raw, err := parseMCPRawArguments(request)
	if err != nil || raw == nil || !hasOnlyMCPArguments(raw, "user_id", "email", "vip_level", "balance_time", "balance_points", "unbind_quota", "status") {
		return "", nil, ErrToolUpdateUserInvalidArguments
	}
	userID, err := parseUpdateUserID(raw)
	if err != nil {
		return "", nil, err
	}
	updates := make(map[string]interface{})
	if err := parseUpdateUserEmail(raw, updates); err != nil {
		return "", nil, err
	}
	if err := parseUpdateUserNumericFields(raw, updates); err != nil {
		return "", nil, err
	}
	if err := parseUpdateUserStatus(raw, updates); err != nil {
		return "", nil, err
	}
	if len(updates) == 0 {
		return "", nil, ErrToolUpdateUserInvalidArguments
	}
	return userID, updates, nil
}

func parseUpdateUserID(raw map[string]json.RawMessage) (string, error) {
	var userID string
	if !decodeRequiredMCPString(raw, "user_id", &userID) {
		return "", ErrToolUpdateUserInvalidArguments
	}
	userID = strings.TrimSpace(userID)
	if userID == "" || len(userID) > 36 {
		return "", ErrToolUpdateUserInvalidArguments
	}
	return userID, nil
}

func parseUpdateUserEmail(raw map[string]json.RawMessage, updates map[string]interface{}) error {
	value, ok := raw["email"]
	if !ok {
		return nil
	}
	var email string
	if isJSONNull(value) || json.Unmarshal(value, &email) != nil {
		return ErrToolUpdateUserInvalidArguments
	}
	email = strings.TrimSpace(email)
	if err := services.ValidateLicenseUserEmail(email); err != nil {
		return ErrToolUpdateUserInvalidArguments
	}
	updates["email"] = email
	return nil
}

func parseUpdateUserNumericFields(raw map[string]json.RawMessage, updates map[string]interface{}) error {
	for _, field := range []string{"vip_level", "balance_time", "balance_points", "unbind_quota"} {
		value, ok := raw[field]
		if !ok || isJSONNull(value) {
			continue
		}
		var number int
		if json.Unmarshal(value, &number) != nil || number < 0 {
			return ErrToolUpdateUserInvalidArguments
		}
		updates[field] = number
	}
	return nil
}

func parseUpdateUserStatus(raw map[string]json.RawMessage, updates map[string]interface{}) error {
	value, ok := raw["status"]
	if !ok {
		return nil
	}
	var status string
	if isJSONNull(value) || json.Unmarshal(value, &status) != nil {
		return ErrToolUpdateUserInvalidArguments
	}
	status = strings.TrimSpace(status)
	switch status {
	case models.UserStatusActive, models.UserStatusExpired, models.UserStatusBanned, models.UserStatusFrozen:
		updates["status"] = status
		return nil
	default:
		return ErrToolUpdateUserInvalidArguments
	}
}
