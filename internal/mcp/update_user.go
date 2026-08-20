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

func updateUserHandler(_ context.Context, invocation ToolInvocation, request *mcpgo.CallToolRequest) (*mcpgo.CallToolResult, error) {
	userID, updates, err := parseUpdateUserArguments(request)
	if err != nil {
		return toolErrorResult(err), nil
	}
	agent, err := agentFromInvocation(invocation)
	if err != nil {
		return toolErrorResult(ErrToolAgentScopeRequired), nil
	}
	user, err := mcpAgentPortalUserService().GetUser(agent.AgentID, userID)
	if err != nil {
		if errors.Is(err, services.ErrAgentPortalUserNotFound) {
			return toolErrorResult(ErrToolUserNotFound), nil
		}
		return toolErrorResult(ErrToolUpdateUserUnavailable), nil
	}
	if _, ok := mcpAgentPortalService().GetAuthorizedApp(agent, user.AppID); !ok {
		return toolErrorResult(ErrToolUserNotFound), nil
	}
	updated, err := mcpAgentPortalUserService().UpdateUser(agent.AgentID, userID, updates)
	if err != nil {
		if errors.Is(err, services.ErrAgentPortalUserNotFound) {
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
	if request == nil || request.Params == nil || len(request.Params.Arguments) == 0 {
		return "", nil, ErrToolUpdateUserInvalidArguments
	}
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(request.Params.Arguments, &raw); err != nil || raw == nil {
		return "", nil, ErrToolUpdateUserInvalidArguments
	}
	for key := range raw {
		switch key {
		case "user_id", "email", "vip_level", "balance_time", "balance_points", "unbind_quota", "status":
		default:
			return "", nil, ErrToolUpdateUserInvalidArguments
		}
	}
	var userID string
	if !decodeRequiredMCPString(raw, "user_id", &userID) {
		return "", nil, ErrToolUpdateUserInvalidArguments
	}
	userID = strings.TrimSpace(userID)
	if userID == "" || len(userID) > 36 {
		return "", nil, ErrToolUpdateUserInvalidArguments
	}
	updates := make(map[string]interface{})
	var email string
	if value, ok := raw["email"]; ok {
		if isJSONNull(value) || json.Unmarshal(value, &email) != nil {
			return "", nil, ErrToolUpdateUserInvalidArguments
		}
		email = strings.TrimSpace(email)
		if err := services.ValidateLicenseUserEmail(email); err != nil {
			return "", nil, ErrToolUpdateUserInvalidArguments
		}
		updates["email"] = email
	}
	for _, field := range []string{"vip_level", "balance_time", "balance_points", "unbind_quota"} {
		value, ok := raw[field]
		if !ok || isJSONNull(value) {
			continue
		}
		var number int
		if json.Unmarshal(value, &number) != nil || number < 0 {
			return "", nil, ErrToolUpdateUserInvalidArguments
		}
		updates[field] = number
	}
	if value, ok := raw["status"]; ok {
		var status string
		if isJSONNull(value) || json.Unmarshal(value, &status) != nil {
			return "", nil, ErrToolUpdateUserInvalidArguments
		}
		status = strings.TrimSpace(status)
		switch status {
		case models.UserStatusActive, models.UserStatusExpired, models.UserStatusBanned, models.UserStatusFrozen:
			updates["status"] = status
		default:
			return "", nil, ErrToolUpdateUserInvalidArguments
		}
	}
	if len(updates) == 0 {
		return "", nil, ErrToolUpdateUserInvalidArguments
	}
	return userID, updates, nil
}
