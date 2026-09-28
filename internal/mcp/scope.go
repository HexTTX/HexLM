package mcp

import (
	"context"
	"encoding/json"
	"errors"
	"strings"

	"hexlm/database/models"
	"hexlm/internal/kit"
	"hexlm/internal/services"

	"github.com/google/uuid"
	mcpgo "github.com/modelcontextprotocol/go-sdk/mcp"
	"go.uber.org/zap"
)

// The user, card, trial and audit tools work on the identity tables and the card batches the
// console uses, in the console's scope. An owner reaches the lines he owns. An agent reaches the
// lines authorized to him and, on them, only his customers (the identities that redeemed a card
// from his trial or wholesale batches) and his own batches: the agent portal's scope.

// mcpProvider builds the services the tools use; tests point it at their own database.
var mcpProvider = services.DefaultProvider

// mcpScope is where one call may look: the lines, and the agent for an agent's call.
type mcpScope struct {
	Lines []string
	// AgentID is set for an agent's call; it narrows every read and write to his customers and
	// batches. It is empty for an owner.
	AgentID string
}

// resolveMCPScope finds the caller's lines. A requested line outside them is refused with
// ErrToolAppNotAuthorized; an agent's call without its server-derived scope is refused outright.
func resolveMCPScope(ctx context.Context, invocation ToolInvocation, requested string) (mcpScope, error) {
	var scope mcpScope
	if invocation.Principal.Role == models.UserRoleAgent {
		agent, err := agentFromInvocation(invocation)
		if err != nil {
			return mcpScope{}, ErrToolAgentScopeRequired
		}
		apps, err := mcpProvider().AgentPortal().WithContext(ctx).ListAuthorizedApps(agent)
		if err != nil {
			return mcpScope{}, err
		}
		scope = mcpScope{Lines: agentDashboardAppIDs(apps), AgentID: agent.AgentID}
	} else {
		lines, err := mcpProvider().EndUserAdmin().WithContext(ctx).OwnerAppIDs(invocation.Principal.UserID)
		if err != nil {
			return mcpScope{}, err
		}
		scope = mcpScope{Lines: lines}
	}
	if requested = strings.TrimSpace(requested); requested != "" {
		if !containsAppID(scope.Lines, requested) {
			return mcpScope{}, ErrToolAppNotAuthorized
		}
		scope.Lines = []string{requested}
	}
	return scope, nil
}

// endUserLine returns the line of an identity in the scope. Anyone outside it, another agent's
// customer or an identity on someone else's line, reads as ErrToolUserNotFound, the same as an
// identity that does not exist.
func (scope mcpScope) endUserLine(ctx context.Context, endUserID string) (string, error) {
	service := mcpProvider().EndUserAdmin().WithContext(ctx)
	if scope.AgentID != "" {
		appID, err := service.AgentCustomerAppID(scope.AgentID, scope.Lines, endUserID)
		if errors.Is(err, services.ErrEndUserNotFound) {
			return "", ErrToolUserNotFound
		}
		return appID, err
	}
	appID, err := service.AppIDOf(endUserID)
	if errors.Is(err, services.ErrEndUserNotFound) || (err == nil && !containsAppID(scope.Lines, appID)) {
		return "", ErrToolUserNotFound
	}
	return appID, err
}

// persistMCPOperation stores the operation log row of a change made through MCP.
var persistMCPOperation = func(ctx context.Context, log *models.OperationLog) error {
	return mcpProvider().LogManagement().WithContext(ctx).CreateOperationLog(log)
}

// recordMCPOperation writes the operation log row the console writes for the same change, with the
// caller as operator: the owner, or the agent, whose rows the owner's operation log includes. The
// registry separately records every tool call itself.
func recordMCPOperation(ctx context.Context, invocation ToolInvocation, appID, module, action, targetID, detail string) {
	clientIP, _ := ClientIPFromContext(ctx)
	userAgent, _ := ClientUserAgentFromContext(ctx)
	log := &models.OperationLog{
		LogID: uuid.NewString(), AppID: appID, UserID: strings.TrimSpace(invocation.Principal.UserID),
		Module: module, Action: action, TargetID: targetID, Detail: detail + "（MCP）",
		IP: clientIP, UserAgent: userAgent, Success: true,
	}
	if err := persistMCPOperation(ctx, log); err != nil && kit.Logger != nil {
		kit.Logger.Warn("MCP 操作日志记录失败", zap.String("module", module), zap.String("action", action), zap.String("target_id", targetID), zap.Error(err))
	}
}

// jsonToolResult answers with value as JSON, or with unavailable when it cannot be encoded.
func jsonToolResult(value any, unavailable error) *mcpgo.CallToolResult {
	payload, err := json.Marshal(value)
	if err != nil {
		return toolErrorResult(unavailable)
	}
	return &mcpgo.CallToolResult{Content: []mcpgo.Content{&mcpgo.TextContent{Text: string(payload)}}}
}

// logMCPFailure logs an unexpected failure of a tool; the caller only sees the tool's generic error.
func logMCPFailure(message string, invocation ToolInvocation, err error, fields ...zap.Field) {
	if kit.Logger == nil {
		return
	}
	fields = append(fields, zap.String("role", invocation.Principal.Role), zap.Error(err))
	if invocation.AgentScope != nil {
		fields = append(fields, zap.String("agent_id", invocation.AgentScope.AgentID))
	}
	kit.Logger.Error(message, fields...)
}

// scopeError passes the refusals a caller should see through and hides everything else behind
// the tool's generic error.
func scopeError(err, unavailable error) error {
	switch {
	case errors.Is(err, ErrToolAppNotAuthorized), errors.Is(err, ErrToolAgentScopeRequired), errors.Is(err, ErrToolUserNotFound),
		errors.Is(err, ErrToolGrantMissing):
		return err
	default:
		return unavailable
	}
}
