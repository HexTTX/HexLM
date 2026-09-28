package mcp

import (
	"context"
	"errors"
	"time"

	"hexlm/database/models"
	"hexlm/internal/kit"
	"hexlm/internal/services"

	mcpgo "github.com/modelcontextprotocol/go-sdk/mcp"
	"go.uber.org/zap"
)

var (
	ErrToolResetPasswordInvalidArguments = errors.New("MCP reset_password requires a valid user_id")
	ErrToolResetPasswordNotAccount       = errors.New("MCP reset_password applies only to account users")
	ErrToolResetPasswordUnavailable      = errors.New("MCP reset_password is temporarily unavailable")
	ErrToolGrantMissing                  = errors.New("MCP agent has not been granted this operation by the owner")
)

type resetPasswordResult struct {
	Reset  bool   `json:"reset"`
	UserID string `json:"user_id"`
	// NewPassword is made up by the server and shown this once; nothing can show it again.
	NewPassword string `json:"new_password"`
}

func resetPasswordTool() ToolDefinition {
	return ToolDefinition{
		Name:        "reset_password",
		Description: "重置账号用户的口令（新口令由服务端生成，只在返回里给一次）",
		InputSchema: map[string]any{
			"type":                 "object",
			"additionalProperties": false,
			"required":             []string{"user_id"},
			"properties": map[string]any{
				"user_id": map[string]any{"type": "string", "minLength": 1, "maxLength": 36},
			},
		},
		Handler:      resetPasswordHandler,
		Role:         ToolRoleBoth,
		Scope:        ToolScopeRoleScoped,
		Severity:     ToolSeverityLowRisk,
		RateLimitKey: "agent.user.reset_password",
	}
}

// resetPasswordHandler gives an account identity a new password. An agent needs the owner's
// UserPwdReset grant, checked before anything is looked up, and reaches only his customers.
// Established sessions stay until they run out; only new sign-ins need the new password.
func resetPasswordHandler(ctx context.Context, invocation ToolInvocation, request *mcpgo.CallToolRequest) (*mcpgo.CallToolResult, error) {
	endUserID, err := parseUserIDArgument(request, ErrToolResetPasswordInvalidArguments)
	if err != nil {
		return toolErrorResult(err), nil
	}
	if ctx.Err() != nil {
		return toolErrorResult(ErrToolResetPasswordUnavailable), nil
	}
	if err := requireMCPAgentGrant(ctx, invocation, models.AgentGrantUserPwdReset); err != nil {
		return toolErrorResult(scopeError(err, ErrToolResetPasswordUnavailable)), nil
	}
	scope, err := resolveMCPScope(ctx, invocation, "")
	var appID string
	if err == nil {
		appID, err = scope.endUserLine(ctx, endUserID)
	}
	if err != nil {
		logUnexpectedScopeError("MCP 重置口令失败", invocation, err, zap.String("user_id", endUserID))
		return toolErrorResult(scopeError(err, ErrToolResetPasswordUnavailable)), nil
	}
	password, err := kit.GenerateAccountPassword()
	if err != nil {
		logMCPFailure("MCP 生成新口令失败", invocation, err)
		return toolErrorResult(ErrToolResetPasswordUnavailable), nil
	}
	err = mcpProvider().Identity().WithContext(ctx).ResetPassword(appID, endUserID, password, time.Now())
	switch {
	case errors.Is(err, services.ErrPasswordNotApplicable):
		return toolErrorResult(ErrToolResetPasswordNotAccount), nil
	case errors.Is(err, services.ErrEndUserNotFound):
		return toolErrorResult(ErrToolUserNotFound), nil
	case err != nil:
		logMCPFailure("MCP 重置口令失败", invocation, err, zap.String("user_id", endUserID))
		return toolErrorResult(ErrToolResetPasswordUnavailable), nil
	}
	recordMCPOperation(ctx, invocation, appID, "end_user", "reset_password", endUserID, "重置口令")
	return jsonToolResult(resetPasswordResult{Reset: true, UserID: endUserID, NewPassword: password}, ErrToolResetPasswordUnavailable), nil
}

// requireMCPAgentGrant refuses an agent's delegated write the owner has not granted. It reads the
// agent record on every call, so switching a grant off takes effect at once. Owners pass.
func requireMCPAgentGrant(ctx context.Context, invocation ToolInvocation, grant string) error {
	if invocation.Principal.Role != models.UserRoleAgent {
		return nil
	}
	if invocation.AgentScope == nil {
		return ErrToolAgentScopeRequired
	}
	granted, err := mcpProvider().AgentPortal().WithContext(ctx).HasGrant(invocation.AgentScope.AgentID, grant)
	if err != nil {
		logMCPFailure("MCP 读取委托权限失败", invocation, err)
		return err
	}
	if !granted {
		return ErrToolGrantMissing
	}
	return nil
}
