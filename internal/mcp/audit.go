/******************************************************************************
 *  File: internal/mcp/audit.go
 *  Description: MCP tools for audit, providing toolCallAuditDetail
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

	"hexlm/database/core"
	"hexlm/database/models"
	"hexlm/internal/kit"
	"hexlm/internal/services"

	"github.com/google/uuid"
	mcpgo "github.com/modelcontextprotocol/go-sdk/mcp"
	"go.uber.org/zap"
)

const (
	mcpAuditModule = "mcp"
	mcpAuditAction = "tools_call"
)

type toolCallAuditDetail struct {
	OperatorType   string `json:"operator_type"`
	OperatorRole   string `json:"operator_role"`
	OperatorScope  string `json:"operator_scope"`
	MCPTokenID     string `json:"mcp_token_id"`
	MCPTokenPrefix string `json:"mcp_token_prefix,omitempty"`
	MCPTool        string `json:"mcp_tool"`
	MCPConfirm     bool   `json:"mcp_confirm"`
	MCPReveal      bool   `json:"mcp_reveal"`
}

var persistMCPToolCallAudit = func(log *models.OperationLog) error {
	// A live MCP request is authenticated against the database before it reaches
	// a tool handler. The nil guard keeps isolated registry unit tests database-free.
	if core.DB == nil {
		return nil
	}
	return services.DefaultProvider().LogManagement().CreateOperationLog(log)
}

func recordMCPToolCall(ctx context.Context, definition ToolDefinition, principal Principal, request *mcpgo.CallToolRequest, success bool, failure error) {
	detail, err := json.Marshal(toolCallAuditDetail{
		OperatorType:   "MCP",
		OperatorRole:   strings.TrimSpace(principal.Role),
		OperatorScope:  mcpOperatorScope(principal),
		MCPTokenID:     strings.TrimSpace(principal.TokenID),
		MCPTokenPrefix: strings.TrimSpace(principal.TokenPrefix),
		MCPTool:        definition.Name,
		MCPConfirm:     toolRequestConfirmed(request),
		MCPReveal:      toolRequestReveal(request),
	})
	if err != nil {
		logMCPToolAuditError("序列化 MCP 工具调用审计日志失败", definition.Name, principal.TokenID, err)
		return
	}

	userID := strings.TrimSpace(principal.UserID)
	if userID == "" {
		userID = "system"
	}
	clientIP, _ := ClientIPFromContext(ctx)
	userAgent, _ := ClientUserAgentFromContext(ctx)
	log := &models.OperationLog{
		LogID:     uuid.New().String(),
		UserID:    userID,
		Module:    mcpAuditModule,
		Action:    mcpAuditAction,
		TargetID:  definition.Name,
		Detail:    string(detail),
		IP:        clientIP,
		UserAgent: userAgent,
		Success:   success,
		Error:     mcpToolAuditFailureCode(failure),
	}
	if err := persistMCPToolCallAudit(log); err != nil {
		logMCPToolAuditError("记录 MCP 工具调用审计日志失败", definition.Name, principal.TokenID, err)
	}
}

func logMCPToolAuditError(message, toolName, tokenID string, err error) {
	if kit.Logger == nil {
		return
	}
	kit.Logger.Error(message,
		zap.String("tool", toolName),
		zap.String("token_id", tokenID),
		zap.Error(err))
}

func mcpOperatorScope(principal Principal) string {
	if principal.Role == models.UserRoleAgent && strings.TrimSpace(principal.AgentID) != "" {
		return "agent:" + strings.TrimSpace(principal.AgentID)
	}
	return "global"
}

func toolRequestConfirmed(request *mcpgo.CallToolRequest) bool {
	if request == nil || request.Params == nil {
		return false
	}
	var arguments struct {
		Confirm bool `json:"confirm"`
	}
	return json.Unmarshal(request.Params.Arguments, &arguments) == nil && arguments.Confirm
}

func toolRequestReveal(request *mcpgo.CallToolRequest) bool {
	if request == nil || request.Params == nil {
		return false
	}
	var arguments struct {
		Reveal bool `json:"reveal"`
	}
	return json.Unmarshal(request.Params.Arguments, &arguments) == nil && arguments.Reveal
}

func mcpToolAuditFailureCode(err error) string {
	switch {
	case err == nil:
		return ""
	case errors.Is(err, ErrToolNotAuthorized):
		return "not_authorized"
	case errors.Is(err, ErrToolAgentScopeRequired):
		return "agent_scope_required"
	case errors.Is(err, ErrToolConfirmationRequired):
		return "confirmation_required"
	case errors.Is(err, ErrToolConfirmationReason):
		return "confirmation_reason_required"
	case errors.Is(err, ErrToolSensitiveRevealRequired):
		return "sensitive_reveal_required"
	case errors.Is(err, ErrToolSensitiveRevealDenied):
		return "sensitive_reveal_denied"
	case errors.Is(err, ErrToolRateLimitConfig):
		return "rate_limit_configuration_error"
	case errors.Is(err, ErrToolRateLimitUnavailable):
		return "rate_limit_unavailable"
	case errors.Is(err, ErrToolRateLimited):
		return "rate_limited"
	default:
		return "tool_execution_failed"
	}
}
