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
)

const (
	defaultMCPListUsersPageSize = 20
	maxMCPListUsersPage         = 10000
	maxMCPListUsersPageSize     = 100
)

var (
	ErrToolListUsersInvalidArguments = errors.New("MCP list_users requires valid optional filters and pagination")
	ErrToolListUsersUnavailable      = errors.New("MCP list_users is temporarily unavailable")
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

	var result *services.AgentPortalUserListResult
	switch invocation.Principal.Role {
	case models.UserRoleAgent:
		result, err = listAgentUsers(invocation, arguments)
	default:
		result, err = listAdminUsers(invocation, arguments)
	}
	if err != nil {
		return toolErrorResult(err), nil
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

func parseListUsersArguments(request *mcpgo.CallToolRequest) (listUsersArguments, error) {
	arguments := listUsersArguments{Page: 1, PageSize: defaultMCPListUsersPageSize}
	if request == nil || request.Params == nil || len(request.Params.Arguments) == 0 {
		return arguments, nil
	}

	var raw map[string]json.RawMessage
	if err := json.Unmarshal(request.Params.Arguments, &raw); err != nil || raw == nil {
		return listUsersArguments{}, ErrToolListUsersInvalidArguments
	}
	for key := range raw {
		switch key {
		case "app_id", "status", "keyword", "page", "page_size":
		default:
			return listUsersArguments{}, ErrToolListUsersInvalidArguments
		}
	}

	if appID, ok := raw["app_id"]; ok {
		if isJSONNull(appID) || json.Unmarshal(appID, &arguments.AppID) != nil {
			return listUsersArguments{}, ErrToolListUsersInvalidArguments
		}
	}
	if status, ok := raw["status"]; ok {
		if isJSONNull(status) || json.Unmarshal(status, &arguments.Status) != nil {
			return listUsersArguments{}, ErrToolListUsersInvalidArguments
		}
	}
	if keyword, ok := raw["keyword"]; ok {
		if isJSONNull(keyword) || json.Unmarshal(keyword, &arguments.Keyword) != nil {
			return listUsersArguments{}, ErrToolListUsersInvalidArguments
		}
	}
	if page, ok := raw["page"]; ok {
		if isJSONNull(page) || json.Unmarshal(page, &arguments.Page) != nil {
			return listUsersArguments{}, ErrToolListUsersInvalidArguments
		}
	}
	if pageSize, ok := raw["page_size"]; ok {
		if isJSONNull(pageSize) || json.Unmarshal(pageSize, &arguments.PageSize) != nil {
			return listUsersArguments{}, ErrToolListUsersInvalidArguments
		}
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
		items = append(items, mcpUserSummary{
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
		})
	}
	return items
}
