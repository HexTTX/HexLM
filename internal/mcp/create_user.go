/******************************************************************************
 *  File: internal/mcp/create_user.go
 *  Description: MCP tools for user, providing createUserArguments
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
	"unicode/utf8"

	"hexlm/database/models"
	"hexlm/internal/kit"
	"hexlm/internal/services"

	mcpgo "github.com/modelcontextprotocol/go-sdk/mcp"
	"go.uber.org/zap"
	"golang.org/x/crypto/bcrypt"
)

const maxMCPCreateUserUsernameRunes = 64

var (
	ErrToolCreateUserInvalidArguments = errors.New("MCP create_user requires a valid app_id, username, and optional user details")
	ErrToolCreateUserConflict         = errors.New("MCP user already exists in this application")
	ErrToolCreateUserUnavailable      = errors.New("MCP create_user is temporarily unavailable")
)

type createUserArguments struct {
	AppID         string
	Username      string
	Password      string
	Email         string
	VipLevel      int
	BalanceTime   int
	BalancePoints int
}

func createUserTool() ToolDefinition {
	return ToolDefinition{
		Name:        "create_user",
		Description: "创建授权用户",
		InputSchema: map[string]any{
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
		},
		Handler:      createUserHandler,
		Role:         ToolRoleBoth,
		Scope:        ToolScopeRoleScoped,
		Severity:     ToolSeverityLowRisk,
		RateLimitKey: "agent.user.create",
	}
}

func createUserHandler(ctx context.Context, invocation ToolInvocation, request *mcpgo.CallToolRequest) (*mcpgo.CallToolResult, error) {
	arguments, err := parseCreateUserArguments(request)
	if err != nil {
		return toolErrorResult(err), nil
	}
	if err := ctx.Err(); err != nil {
		return toolErrorResult(ErrToolCreateUserUnavailable), nil
	}

	user := models.LicenseUser{
		AppID:         arguments.AppID,
		Username:      arguments.Username,
		Email:         arguments.Email,
		VipLevel:      arguments.VipLevel,
		BalanceTime:   arguments.BalanceTime,
		BalancePoints: arguments.BalancePoints,
		Status:        models.UserStatusActive,
	}
	if arguments.Password != "" {
		hash, hashErr := bcrypt.GenerateFromPassword([]byte(arguments.Password), bcrypt.DefaultCost)
		if hashErr != nil {
			return toolErrorResult(ErrToolCreateUserUnavailable), nil
		}
		if err := ctx.Err(); err != nil {
			return toolErrorResult(ErrToolCreateUserUnavailable), nil
		}
		user.PasswordHash = string(hash)
	}

	created, err := createUserForInvocation(ctx, invocation, &user)
	if err != nil {
		switch {
		case errors.Is(err, ErrToolAppNotAuthorized), errors.Is(err, ErrToolCreateUserConflict):
			return toolErrorResult(err), nil
		default:
			kit.Logger.Error("MCP 创建授权用户失败", zap.String("role", invocation.Principal.Role), zap.String("app_id", user.AppID), zap.Error(err))
			return toolErrorResult(ErrToolCreateUserUnavailable), nil
		}
	}

	payload, err := json.Marshal(mcpUserSummaryFor(*created))
	if err != nil {
		kit.Logger.Error("MCP 序列化创建授权用户响应失败", zap.String("role", invocation.Principal.Role), zap.String("app_id", user.AppID), zap.Error(err))
		return toolErrorResult(ErrToolCreateUserUnavailable), nil
	}
	return &mcpgo.CallToolResult{
		Content: []mcpgo.Content{&mcpgo.TextContent{Text: string(payload)}},
	}, nil
}

func createUserForInvocation(ctx context.Context, invocation ToolInvocation, user *models.LicenseUser) (*models.LicenseUser, error) {
	if invocation.Principal.Role == models.UserRoleAgent {
		return createAgentUser(ctx, invocation, user)
	}
	return createAdminUser(ctx, invocation, user)
}

func createAgentUser(ctx context.Context, invocation ToolInvocation, user *models.LicenseUser) (*models.LicenseUser, error) {
	agent, err := agentFromInvocation(invocation)
	if err != nil {
		return nil, err
	}
	app, ok, err := mcpAgentPortalService().WithContext(ctx).GetAuthorizedAppWithError(agent, user.AppID)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, ErrToolAppNotAuthorized
	}
	user.AgentID = agent.AgentID
	user.UnbindQuota = app.DefaultUnbindQuota
	created, err := mcpAgentPortalUserService().WithContext(ctx).CreateUser(*user)
	if errors.Is(err, services.ErrAgentPortalUserConflict) {
		return nil, ErrToolCreateUserConflict
	}
	return created, err
}

func createAdminUser(ctx context.Context, invocation ToolInvocation, user *models.LicenseUser) (*models.LicenseUser, error) {
	service := mcpLicenseUserManagementService().WithContext(ctx)
	appIDs, err := service.ListOwnerAppIDs(invocation.Principal.UserID)
	if err != nil {
		return nil, err
	}
	if !containsAppID(appIDs, user.AppID) {
		return nil, ErrToolAppNotAuthorized
	}
	if err := service.CreateLicenseUser(user); err != nil {
		if errors.Is(err, services.ErrLicenseUserManagementUsernameExists) {
			return nil, ErrToolCreateUserConflict
		}
		return nil, err
	}
	return user, nil
}

func parseCreateUserArguments(request *mcpgo.CallToolRequest) (createUserArguments, error) {
	if request == nil || request.Params == nil || len(request.Params.Arguments) == 0 {
		return createUserArguments{}, ErrToolCreateUserInvalidArguments
	}

	var raw map[string]json.RawMessage
	if err := json.Unmarshal(request.Params.Arguments, &raw); err != nil || raw == nil {
		return createUserArguments{}, ErrToolCreateUserInvalidArguments
	}
	return parseCreateUserRaw(raw)
}

func parseCreateUserRaw(raw map[string]json.RawMessage) (createUserArguments, error) {
	if raw == nil {
		return createUserArguments{}, ErrToolCreateUserInvalidArguments
	}
	for key := range raw {
		switch key {
		case "app_id", "username", "password", "email", "vip_level", "balance_time", "balance_points":
		default:
			return createUserArguments{}, ErrToolCreateUserInvalidArguments
		}
	}

	arguments := createUserArguments{}
	if !decodeRequiredMCPString(raw, "app_id", &arguments.AppID) ||
		!decodeRequiredMCPString(raw, "username", &arguments.Username) ||
		!decodeOptionalMCPString(raw, "password", &arguments.Password) ||
		!decodeOptionalMCPString(raw, "email", &arguments.Email) ||
		!decodeOptionalMCPInteger(raw, "vip_level", &arguments.VipLevel) ||
		!decodeOptionalMCPInteger(raw, "balance_time", &arguments.BalanceTime) ||
		!decodeOptionalMCPInteger(raw, "balance_points", &arguments.BalancePoints) {
		return createUserArguments{}, ErrToolCreateUserInvalidArguments
	}

	arguments.AppID = strings.TrimSpace(arguments.AppID)
	arguments.Username = strings.TrimSpace(arguments.Username)
	arguments.Email = strings.TrimSpace(arguments.Email)
	if arguments.AppID == "" || arguments.Username == "" ||
		utf8.RuneCountInString(arguments.AppID) > 36 ||
		utf8.RuneCountInString(arguments.Username) > maxMCPCreateUserUsernameRunes ||
		utf8.RuneCountInString(arguments.Password) > 16 {
		return createUserArguments{}, ErrToolCreateUserInvalidArguments
	}
	if arguments.VipLevel < 0 || arguments.BalanceTime < 0 || arguments.BalancePoints < 0 {
		return createUserArguments{}, ErrToolCreateUserInvalidArguments
	}
	if err := services.ValidateLicenseUserEmail(arguments.Email); err != nil {
		return createUserArguments{}, ErrToolCreateUserInvalidArguments
	}
	if arguments.Password != "" {
		if err := kit.ValidateAccountPassword(arguments.Password); err != nil {
			return createUserArguments{}, ErrToolCreateUserInvalidArguments
		}
	}
	return arguments, nil
}

func decodeRequiredMCPString(raw map[string]json.RawMessage, key string, target *string) bool {
	value, ok := raw[key]
	return ok && !isJSONNull(value) && json.Unmarshal(value, target) == nil
}

func decodeOptionalMCPString(raw map[string]json.RawMessage, key string, target *string) bool {
	value, ok := raw[key]
	return !ok || (!isJSONNull(value) && json.Unmarshal(value, target) == nil)
}

func decodeOptionalMCPInteger(raw map[string]json.RawMessage, key string, target *int) bool {
	value, ok := raw[key]
	return !ok || (!isJSONNull(value) && json.Unmarshal(value, target) == nil)
}
