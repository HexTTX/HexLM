/******************************************************************************
 *  File: internal/mcp/users.go
 *  Description: MCP tools for users, providing listUsersArguments and related types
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
	"time"
	"unicode/utf8"

	"hexlm/database/models"
	"hexlm/internal/kit"
	"hexlm/internal/services"

	mcpgo "github.com/modelcontextprotocol/go-sdk/mcp"
	"go.uber.org/zap"
	"gorm.io/gorm"
)

const (
	defaultMCPListUsersPageSize = 20
	maxMCPListUsersPage         = 10000
	maxMCPListUsersPageSize     = 100
)

var (
	ErrToolListUsersInvalidArguments = errors.New("MCP list_users requires valid optional filters and pagination")
	ErrToolListUsersUnavailable      = errors.New("MCP list_users is temporarily unavailable")
	ErrToolGetUserInvalidArguments   = errors.New("MCP get_user requires a valid user_id")
	ErrToolGetUserUnavailable        = errors.New("MCP get_user is temporarily unavailable")
	ErrToolSearchUsersInvalidArgs    = errors.New("MCP search_user requires a valid keyword, optional filters, and pagination")
	ErrToolSearchUsersUnavailable    = errors.New("MCP search_user is temporarily unavailable")
	ErrToolUserNotFound              = errors.New("MCP user was not found in the authorized scope")
)

type listUsersArguments struct {
	AppID    string
	Status   string
	Keyword  string
	Page     int
	PageSize int
}

type listUsersResult struct {
	Total int64            `json:"total"`
	Items []mcpUserSummary `json:"items"`
}

// mcpUserSummary intentionally omits contact, device, IP, password, and reset
// fields that are unnecessary for a list operation.
type mcpUserSummary struct {
	UserID            string     `json:"id"`
	AppID             string     `json:"app_id"`
	Username          string     `json:"username"`
	Status            string     `json:"status"`
	VipLevel          int        `json:"vip_level"`
	BalanceTime       int        `json:"balance_time"`
	BalancePoints     int        `json:"balance_points"`
	IsPermanent       bool       `json:"is_permanent"`
	IsUnlimitedPoints bool       `json:"is_unlimited_points"`
	UnbindQuota       int        `json:"unbind_quota"`
	LoginCount        int        `json:"login_count"`
	LastLoginAt       *time.Time `json:"last_login_at"`
	CreatedAt         time.Time  `json:"created_at"`
	UpdatedAt         time.Time  `json:"updated_at"`
}

var mcpAgentPortalUserService = func() *services.AgentPortalUserService {
	return services.DefaultProvider().AgentPortalUser()
}

var mcpLicenseUserManagementService = func() *services.LicenseUserManagementService {
	return services.DefaultProvider().LicenseUserManagement()
}

// listUsersHandler returns user summaries in the caller's server-derived
// role scope. Agents are additionally limited to users they created.
func listUsersHandler(_ context.Context, invocation ToolInvocation, request *mcpgo.CallToolRequest) (*mcpgo.CallToolResult, error) {
	arguments, err := parseListUsersArguments(request)
	if err != nil {
		return toolErrorResult(err), nil
	}

	result, err := listUsersForInvocation(invocation, arguments)
	if err != nil {
		if errors.Is(err, ErrToolAppNotAuthorized) || errors.Is(err, ErrToolAgentScopeRequired) {
			return toolErrorResult(err), nil
		}
		kit.Logger.Error("MCP 获取终端用户列表失败", zap.String("role", invocation.Principal.Role), zap.Error(err))
		return toolErrorResult(ErrToolListUsersUnavailable), nil
	}

	payload, err := json.Marshal(listUsersResult{Total: result.Total, Items: mcpUserSummaries(result.Items)})
	if err != nil {
		kit.Logger.Error("MCP 序列化用户列表失败", zap.String("role", invocation.Principal.Role), zap.Error(err))
		return toolErrorResult(ErrToolListUsersUnavailable), nil
	}
	return &mcpgo.CallToolResult{
		Content: []mcpgo.Content{&mcpgo.TextContent{Text: string(payload)}},
	}, nil
}

func searchUsersHandler(_ context.Context, invocation ToolInvocation, request *mcpgo.CallToolRequest) (*mcpgo.CallToolResult, error) {
	arguments, err := parseSearchUsersArguments(request)
	if err != nil {
		return toolErrorResult(err), nil
	}

	result, err := listUsersForInvocation(invocation, arguments)
	if err != nil {
		if errors.Is(err, ErrToolAppNotAuthorized) {
			return toolErrorResult(err), nil
		}
		kit.Logger.Error("MCP 搜索终端用户失败", zap.String("role", invocation.Principal.Role), zap.Error(err))
		return toolErrorResult(ErrToolSearchUsersUnavailable), nil
	}

	payload, err := json.Marshal(listUsersResult{Total: result.Total, Items: mcpUserSummaries(result.Items)})
	if err != nil {
		kit.Logger.Error("MCP 序列化用户搜索结果失败", zap.String("role", invocation.Principal.Role), zap.Error(err))
		return toolErrorResult(ErrToolSearchUsersUnavailable), nil
	}
	return &mcpgo.CallToolResult{
		Content: []mcpgo.Content{&mcpgo.TextContent{Text: string(payload)}},
	}, nil
}

func getUserHandler(_ context.Context, invocation ToolInvocation, request *mcpgo.CallToolRequest) (*mcpgo.CallToolResult, error) {
	userID, err := parseGetUserArguments(request)
	if err != nil {
		return toolErrorResult(err), nil
	}

	user, err := getUserForInvocation(invocation, userID)
	if err != nil {
		if errors.Is(err, ErrToolUserNotFound) {
			return toolErrorResult(err), nil
		}
		kit.Logger.Error("MCP 获取终端用户详情失败", zap.String("role", invocation.Principal.Role), zap.String("user_id", userID), zap.Error(err))
		return toolErrorResult(ErrToolGetUserUnavailable), nil
	}

	payload, err := json.Marshal(mcpUserSummaryFor(*user))
	if err != nil {
		kit.Logger.Error("MCP 序列化用户详情失败", zap.String("role", invocation.Principal.Role), zap.String("user_id", userID), zap.Error(err))
		return toolErrorResult(ErrToolGetUserUnavailable), nil
	}
	return &mcpgo.CallToolResult{
		Content: []mcpgo.Content{&mcpgo.TextContent{Text: string(payload)}},
	}, nil
}

func listUsersForInvocation(invocation ToolInvocation, arguments listUsersArguments) (*services.AgentPortalUserListResult, error) {
	if invocation.Principal.Role == models.UserRoleAgent {
		return listAgentUsers(invocation, arguments)
	}
	return listAdminUsers(invocation, arguments)
}

func listAgentUsers(invocation ToolInvocation, arguments listUsersArguments) (*services.AgentPortalUserListResult, error) {
	agent, err := agentFromInvocation(invocation)
	if err != nil {
		return nil, err
	}
	portal := mcpAgentPortalService()
	apps, err := portal.ListAuthorizedApps(agent)
	if err != nil {
		kit.Logger.Error("MCP 获取代理授权应用失败", zap.String("agent_id", agent.AgentID), zap.Error(err))
		return nil, ErrToolListUsersUnavailable
	}
	appIDs := agentDashboardAppIDs(apps)
	if arguments.AppID != "" {
		if !containsAppID(appIDs, arguments.AppID) {
			return nil, ErrToolAppNotAuthorized
		}
		appIDs = []string{arguments.AppID}
	}

	result, err := mcpAgentPortalUserService().ListUsers(agent.AgentID, appIDs, services.AgentPortalUserFilters{
		Status:  arguments.Status,
		Keyword: arguments.Keyword,
	}, arguments.Page, arguments.PageSize)
	if err != nil {
		kit.Logger.Error("MCP 获取代理终端用户列表失败", zap.String("agent_id", agent.AgentID), zap.Error(err))
		return nil, ErrToolListUsersUnavailable
	}
	if err := mcpLicenseUserManagementService().ApplyEffectiveStatuses(result.Items); err != nil {
		kit.Logger.Error("MCP 映射代理终端用户有效状态失败", zap.String("agent_id", agent.AgentID), zap.Error(err))
		return nil, ErrToolListUsersUnavailable
	}
	return result, nil
}

func listAdminUsers(invocation ToolInvocation, arguments listUsersArguments) (*services.AgentPortalUserListResult, error) {
	management := mcpLicenseUserManagementService()
	appIDs, err := management.ListOwnerAppIDs(invocation.Principal.UserID)
	if err != nil {
		kit.Logger.Error("MCP 获取管理员应用范围失败", zap.String("user_id", invocation.Principal.UserID), zap.Error(err))
		return nil, ErrToolListUsersUnavailable
	}
	if arguments.AppID != "" {
		if !containsAppID(appIDs, arguments.AppID) {
			return nil, ErrToolAppNotAuthorized
		}
		appIDs = []string{arguments.AppID}
	}

	result, err := management.ListLicenseUsers(appIDs, services.LicenseUserFilters{
		Status:  arguments.Status,
		Keyword: arguments.Keyword,
	}, arguments.Page, arguments.PageSize)
	if err != nil {
		kit.Logger.Error("MCP 获取管理员终端用户列表失败", zap.String("user_id", invocation.Principal.UserID), zap.Error(err))
		return nil, ErrToolListUsersUnavailable
	}
	return &services.AgentPortalUserListResult{Total: result.Total, Items: result.Items}, nil
}

func getUserForInvocation(invocation ToolInvocation, userID string) (*models.LicenseUser, error) {
	if invocation.Principal.Role == models.UserRoleAgent {
		return getAgentUser(invocation, userID)
	}
	return getAdminUser(invocation, userID)
}

func getAgentUser(invocation ToolInvocation, userID string) (*models.LicenseUser, error) {
	agent, err := agentFromInvocation(invocation)
	if err != nil {
		return nil, err
	}
	apps, err := mcpAgentPortalService().ListAuthorizedApps(agent)
	if err != nil {
		return nil, err
	}
	user, err := mcpAgentPortalUserService().GetUser(agent.AgentID, userID)
	if err != nil {
		if errors.Is(err, services.ErrAgentPortalUserNotFound) {
			return nil, ErrToolUserNotFound
		}
		return nil, err
	}
	if !containsAppID(agentDashboardAppIDs(apps), user.AppID) {
		return nil, ErrToolUserNotFound
	}
	return applyMCPUserEffectiveStatus(user)
}

func getAdminUser(invocation ToolInvocation, userID string) (*models.LicenseUser, error) {
	return getAdminUserWithManagement(mcpLicenseUserManagementService(), invocation, userID)
}

func getAdminUserWithContext(ctx context.Context, invocation ToolInvocation, userID string) (*models.LicenseUser, error) {
	return getAdminUserWithManagement(mcpLicenseUserManagementService().WithContext(ctx), invocation, userID)
}

func getAdminUserWithManagement(management *services.LicenseUserManagementService, invocation ToolInvocation, userID string) (*models.LicenseUser, error) {
	user, err := management.GetLicenseUser(userID)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrToolUserNotFound
		}
		return nil, err
	}
	appIDs, err := management.ListOwnerAppIDs(invocation.Principal.UserID)
	if err != nil {
		return nil, err
	}
	if !containsAppID(appIDs, user.AppID) {
		return nil, ErrToolUserNotFound
	}
	return applyMCPUserEffectiveStatusWithManagement(management, user)
}

func applyMCPUserEffectiveStatus(user *models.LicenseUser) (*models.LicenseUser, error) {
	return applyMCPUserEffectiveStatusWithManagement(mcpLicenseUserManagementService(), user)
}

func applyMCPUserEffectiveStatusWithManagement(management *services.LicenseUserManagementService, user *models.LicenseUser) (*models.LicenseUser, error) {
	items := []models.LicenseUser{*user}
	if err := management.ApplyEffectiveStatuses(items); err != nil {
		return nil, err
	}
	return &items[0], nil
}

func parseListUsersArguments(request *mcpgo.CallToolRequest) (listUsersArguments, error) {
	arguments := listUsersArguments{Page: 1, PageSize: defaultMCPListUsersPageSize}
	raw, err := parseMCPRawArguments(request)
	if err != nil {
		return listUsersArguments{}, ErrToolListUsersInvalidArguments
	}
	if raw == nil {
		return arguments, nil
	}
	if !hasOnlyMCPArguments(raw, "app_id", "status", "keyword", "page", "page_size") {
		return listUsersArguments{}, ErrToolListUsersInvalidArguments
	}

	if !decodeMCPOptionalString(raw, "app_id", &arguments.AppID) ||
		!decodeMCPOptionalString(raw, "status", &arguments.Status) ||
		!decodeMCPOptionalString(raw, "keyword", &arguments.Keyword) ||
		!decodeMCPOptionalInt(raw, "page", &arguments.Page) ||
		!decodeMCPOptionalInt(raw, "page_size", &arguments.PageSize) {
		return listUsersArguments{}, ErrToolListUsersInvalidArguments
	}

	arguments.AppID = strings.TrimSpace(arguments.AppID)
	arguments.Status = strings.TrimSpace(arguments.Status)
	arguments.Keyword = strings.TrimSpace(arguments.Keyword)
	if utf8.RuneCountInString(arguments.AppID) > 36 ||
		utf8.RuneCountInString(arguments.Keyword) > maxMCPProductKeywordRunes ||
		arguments.Page < 1 || arguments.Page > maxMCPListUsersPage ||
		arguments.PageSize < 1 || arguments.PageSize > maxMCPListUsersPageSize ||
		!isMCPListUserStatus(arguments.Status) {
		return listUsersArguments{}, ErrToolListUsersInvalidArguments
	}
	return arguments, nil
}

func parseSearchUsersArguments(request *mcpgo.CallToolRequest) (listUsersArguments, error) {
	arguments, err := parseListUsersArguments(request)
	if err != nil || arguments.Keyword == "" {
		return listUsersArguments{}, ErrToolSearchUsersInvalidArgs
	}
	return arguments, nil
}

func parseGetUserArguments(request *mcpgo.CallToolRequest) (string, error) {
	if request == nil || request.Params == nil || len(request.Params.Arguments) == 0 {
		return "", ErrToolGetUserInvalidArguments
	}

	var raw map[string]json.RawMessage
	if err := json.Unmarshal(request.Params.Arguments, &raw); err != nil || raw == nil || len(raw) != 1 {
		return "", ErrToolGetUserInvalidArguments
	}
	userIDRaw, ok := raw["user_id"]
	if !ok || isJSONNull(userIDRaw) {
		return "", ErrToolGetUserInvalidArguments
	}
	var userID string
	if err := json.Unmarshal(userIDRaw, &userID); err != nil {
		return "", ErrToolGetUserInvalidArguments
	}
	userID = strings.TrimSpace(userID)
	if userID == "" || utf8.RuneCountInString(userID) > 36 {
		return "", ErrToolGetUserInvalidArguments
	}
	return userID, nil
}

func isMCPListUserStatus(status string) bool {
	switch status {
	case "", "all", models.UserStatusActive, models.UserStatusExpired, models.UserStatusBanned, models.UserStatusFrozen, models.UserStatusHidden:
		return true
	default:
		return false
	}
}

func containsAppID(appIDs []string, target string) bool {
	for _, appID := range appIDs {
		if appID == target {
			return true
		}
	}
	return false
}

func mcpUserSummaries(users []models.LicenseUser) []mcpUserSummary {
	items := make([]mcpUserSummary, 0, len(users))
	for _, user := range users {
		items = append(items, mcpUserSummaryFor(user))
	}
	return items
}

func mcpUserSummaryFor(user models.LicenseUser) mcpUserSummary {
	return mcpUserSummary{
		UserID:            user.UserID,
		AppID:             user.AppID,
		Username:          user.Username,
		Status:            user.Status,
		VipLevel:          user.VipLevel,
		BalanceTime:       user.BalanceTime,
		BalancePoints:     user.BalancePoints,
		IsPermanent:       user.IsPermanent,
		IsUnlimitedPoints: user.IsUnlimitedPoints,
		UnbindQuota:       user.UnbindQuota,
		LoginCount:        user.LoginCount,
		LastLoginAt:       user.LastLoginAt,
		CreatedAt:         user.CreatedAt,
		UpdatedAt:         user.UpdatedAt,
	}
}
