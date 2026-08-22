package mcp

import (
	"context"
	"encoding/json"
	"errors"

	"hexlm/database/models"
	"hexlm/internal/kit"
	"hexlm/internal/services"

	mcpgo "github.com/modelcontextprotocol/go-sdk/mcp"
	"go.uber.org/zap"
	"golang.org/x/crypto/bcrypt"
)

var (
	ErrToolBatchCreateUsersInvalidArguments = errors.New("MCP batch_create_users requires a non-empty users array with valid user details")
	ErrToolBatchCreateUsersUnavailable      = errors.New("MCP batch_create_users is temporarily unavailable")
)

type batchCreateUsersArguments struct {
	Users []createUserArguments
}

type batchCreateUsersResult struct {
	Count int              `json:"count"`
	Items []mcpUserSummary `json:"items"`
}

func batchCreateUsersTool() ToolDefinition {
	userSchema := map[string]any{
		"type":                 "object",
		"additionalProperties": false,
		"required":             []string{"app_id", "username"},
		"properties": map[string]any{
			"app_id":         map[string]any{"type": "string", "minLength": 1, "maxLength": 36},
			"username":       map[string]any{"type": "string", "minLength": 1, "maxLength": maxMCPCreateUserUsernameRunes},
			"password":       map[string]any{"type": "string", "maxLength": 16},
			"email":          map[string]any{"type": "string", "maxLength": 128},
			"vip_level":      map[string]any{"type": "integer"},
			"balance_time":   map[string]any{"type": "integer"},
			"balance_points": map[string]any{"type": "integer"},
		},
	}
	return ToolDefinition{
		Name:        "batch_create_users",
		Description: "批量创建授权用户",
		InputSchema: map[string]any{
			"type":                 "object",
			"additionalProperties": false,
			"required":             []string{"users"},
			"properties": map[string]any{
				"users": map[string]any{
					"type":     "array",
					"minItems": 1,
					"maxItems": services.MaxLicenseUserBatchCreateCount,
					"items":    userSchema,
				},
			},
		},
		Handler:      batchCreateUsersHandler,
		Role:         ToolRoleBoth,
		Scope:        ToolScopeRoleScoped,
		Severity:     ToolSeverityLowRisk,
		RateLimitKey: "agent.user.batch_update",
	}
}

func batchCreateUsersHandler(ctx context.Context, invocation ToolInvocation, request *mcpgo.CallToolRequest) (*mcpgo.CallToolResult, error) {
	arguments, err := parseBatchCreateUsersArguments(request)
	if err != nil {
		return toolErrorResult(err), nil
	}
	if err := ctx.Err(); err != nil {
		return toolErrorResult(ErrToolBatchCreateUsersUnavailable), nil
	}

	var created []models.LicenseUser
	if invocation.Principal.Role == models.UserRoleAgent {
		created, err = batchCreateAgentUsers(ctx, invocation, arguments.Users)
	} else {
		created, err = batchCreateAdminUsers(ctx, invocation, arguments.Users)
	}
	if err != nil {
		switch {
		case errors.Is(err, ErrToolAppNotAuthorized), errors.Is(err, services.ErrAgentPortalUserForbidden):
			return toolErrorResult(ErrToolAppNotAuthorized), nil
		case errors.Is(err, ErrToolCreateUserConflict), errors.Is(err, services.ErrAgentPortalUserConflict), errors.Is(err, services.ErrLicenseUserManagementUsernameExists):
			return toolErrorResult(ErrToolCreateUserConflict), nil
		default:
			kit.Logger.Error("MCP 批量创建授权用户失败", zap.String("role", invocation.Principal.Role), zap.Error(err))
			return toolErrorResult(ErrToolBatchCreateUsersUnavailable), nil
		}
	}

	payload, err := json.Marshal(batchCreateUsersResult{Count: len(created), Items: mcpUserSummaries(created)})
	if err != nil {
		kit.Logger.Error("MCP 序列化批量创建授权用户响应失败", zap.String("role", invocation.Principal.Role), zap.Error(err))
		return toolErrorResult(ErrToolBatchCreateUsersUnavailable), nil
	}
	return &mcpgo.CallToolResult{Content: []mcpgo.Content{&mcpgo.TextContent{Text: string(payload)}}}, nil
}

func batchCreateAdminUsers(ctx context.Context, invocation ToolInvocation, arguments []createUserArguments) ([]models.LicenseUser, error) {
	management := mcpLicenseUserManagementService().WithContext(ctx)
	appIDs, err := management.ListOwnerAppIDs(invocation.Principal.UserID)
	if err != nil {
		return nil, err
	}
	for _, argument := range arguments {
		if !containsAppID(appIDs, argument.AppID) {
			return nil, ErrToolAppNotAuthorized
		}
	}
	users, err := buildMCPCreateUsers(ctx, arguments)
	if err != nil {
		return nil, err
	}
	return management.CreateLicenseUsers(users)
}

func batchCreateAgentUsers(ctx context.Context, invocation ToolInvocation, arguments []createUserArguments) ([]models.LicenseUser, error) {
	agent, err := agentFromInvocation(invocation)
	if err != nil {
		return nil, err
	}
	portal := mcpAgentPortalService().WithContext(ctx)
	appUnbindQuotas := make(map[string]int)
	for _, argument := range arguments {
		if _, ok := appUnbindQuotas[argument.AppID]; ok {
			continue
		}
		app, ok, err := portal.GetAuthorizedAppWithError(agent, argument.AppID)
		if err != nil {
			return nil, err
		}
		if !ok {
			return nil, ErrToolAppNotAuthorized
		}
		appUnbindQuotas[argument.AppID] = app.DefaultUnbindQuota
	}
	users, err := buildMCPCreateUsers(ctx, arguments)
	if err != nil {
		return nil, err
	}
	return mcpAgentPortalUserService().WithContext(ctx).CreateUsersBatch(agent.AgentID, appUnbindQuotas, users)
}

func buildMCPCreateUsers(ctx context.Context, arguments []createUserArguments) ([]models.LicenseUser, error) {
	users := make([]models.LicenseUser, len(arguments))
	for i, argument := range arguments {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		users[i] = models.LicenseUser{
			AppID:         argument.AppID,
			Username:      argument.Username,
			Email:         argument.Email,
			VipLevel:      argument.VipLevel,
			BalanceTime:   argument.BalanceTime,
			BalancePoints: argument.BalancePoints,
			Status:        models.UserStatusActive,
		}
		if argument.Password == "" {
			continue
		}
		hash, err := bcrypt.GenerateFromPassword([]byte(argument.Password), bcrypt.DefaultCost)
		if err != nil {
			return nil, ErrToolBatchCreateUsersUnavailable
		}
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		users[i].PasswordHash = string(hash)
	}
	return users, nil
}

func parseBatchCreateUsersArguments(request *mcpgo.CallToolRequest) (batchCreateUsersArguments, error) {
	if request == nil || request.Params == nil || len(request.Params.Arguments) == 0 {
		return batchCreateUsersArguments{}, ErrToolBatchCreateUsersInvalidArguments
	}
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(request.Params.Arguments, &raw); err != nil || raw == nil {
		return batchCreateUsersArguments{}, ErrToolBatchCreateUsersInvalidArguments
	}
	if len(raw) != 1 {
		return batchCreateUsersArguments{}, ErrToolBatchCreateUsersInvalidArguments
	}
	usersRaw, ok := raw["users"]
	if !ok || isJSONNull(usersRaw) {
		return batchCreateUsersArguments{}, ErrToolBatchCreateUsersInvalidArguments
	}
	var itemRaws []json.RawMessage
	if err := json.Unmarshal(usersRaw, &itemRaws); err != nil || len(itemRaws) == 0 || len(itemRaws) > services.MaxLicenseUserBatchCreateCount {
		return batchCreateUsersArguments{}, ErrToolBatchCreateUsersInvalidArguments
	}

	arguments := batchCreateUsersArguments{Users: make([]createUserArguments, 0, len(itemRaws))}
	for _, itemRaw := range itemRaws {
		var item map[string]json.RawMessage
		if err := json.Unmarshal(itemRaw, &item); err != nil {
			return batchCreateUsersArguments{}, ErrToolBatchCreateUsersInvalidArguments
		}
		argument, err := parseCreateUserRaw(item)
		if err != nil {
			return batchCreateUsersArguments{}, ErrToolBatchCreateUsersInvalidArguments
		}
		arguments.Users = append(arguments.Users, argument)
	}
	return arguments, nil
}
