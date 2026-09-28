package mcp

import (
	"context"
	"errors"
	"strings"
	"time"
	"unicode/utf8"

	"hexlm/database/models"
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
	ErrToolGetUserInvalidArguments   = errors.New("MCP get_user requires a valid user_id")
	ErrToolGetUserUnavailable        = errors.New("MCP get_user is temporarily unavailable")
	ErrToolSearchUsersInvalidArgs    = errors.New("MCP search_user requires a valid keyword, optional filters, and pagination")
	ErrToolSearchUsersUnavailable    = errors.New("MCP search_user is temporarily unavailable")
	ErrToolUserNotFound              = errors.New("MCP user was not found in the authorized scope")
)

// The statuses and modes the user tools filter by, the same as the user profile page.
var (
	mcpUserStatuses = []string{"all", services.EndUserStateActive, services.EndUserStateExpired, services.EndUserStatePaused, services.EndUserFilterHeld}
	mcpUserModes    = []string{models.EndUserModeAccount, models.EndUserModeOneCard, models.EndUserModeHardKey, models.EndUserModeOAuthID}
	mcpUserFields   = []string{services.EndUserSearchUserName, services.EndUserSearchEmail, services.EndUserSearchPhone, services.EndUserSearchCard, services.EndUserSearchDog, services.EndUserSearchID}
)

type listUsersArguments struct {
	AppID    string
	Status   string
	Mode     string
	Field    string
	Keyword  string
	Page     int
	PageSize int
}

type listUsersResult struct {
	Total int64                      `json:"total"`
	Items []services.EndUserListItem `json:"items"`
}

// listUsersHandler lists identities the way the user profile page does: contacts masked, card
// numbers never shown. An agent sees only his customers.
func listUsersHandler(ctx context.Context, invocation ToolInvocation, request *mcpgo.CallToolRequest) (*mcpgo.CallToolResult, error) {
	arguments, err := parseListUsersArguments(request, false)
	if err != nil {
		return toolErrorResult(err), nil
	}
	return listUsers(ctx, invocation, arguments, ErrToolListUsersUnavailable), nil
}

// searchUsersHandler finds identities by one field: the user name partially, the other fields
// exactly. An agent's card search matches only cards from his own batches.
func searchUsersHandler(ctx context.Context, invocation ToolInvocation, request *mcpgo.CallToolRequest) (*mcpgo.CallToolResult, error) {
	arguments, err := parseListUsersArguments(request, true)
	if err != nil {
		return toolErrorResult(err), nil
	}
	return listUsers(ctx, invocation, arguments, ErrToolSearchUsersUnavailable), nil
}

func listUsers(ctx context.Context, invocation ToolInvocation, arguments listUsersArguments, unavailable error) *mcpgo.CallToolResult {
	scope, err := resolveMCPScope(ctx, invocation, arguments.AppID)
	if err != nil {
		logUnexpectedScopeError("MCP 获取用户档案失败", invocation, err)
		return toolErrorResult(scopeError(err, unavailable))
	}
	items, total, err := mcpProvider().EndUserAdmin().WithContext(ctx).List(services.EndUserListFilter{
		AppIDs: scope.Lines, AgentID: scope.AgentID, Status: arguments.Status, Mode: arguments.Mode,
		Field: arguments.Field, Keyword: arguments.Keyword, Page: arguments.Page, PageSize: arguments.PageSize, Now: time.Now(),
	})
	if err != nil {
		logMCPFailure("MCP 获取用户档案失败", invocation, err)
		return toolErrorResult(unavailable)
	}
	return jsonToolResult(listUsersResult{Total: total, Items: items}, unavailable)
}

// getUserHandler returns one identity's profile: what it holds, its contacts masked and a manual
// hold if one is in effect.
func getUserHandler(ctx context.Context, invocation ToolInvocation, request *mcpgo.CallToolRequest) (*mcpgo.CallToolResult, error) {
	endUserID, err := parseUserIDArgument(request, ErrToolGetUserInvalidArguments)
	if err != nil {
		return toolErrorResult(err), nil
	}
	scope, err := resolveMCPScope(ctx, invocation, "")
	var appID string
	if err == nil {
		appID, err = scope.endUserLine(ctx, endUserID)
	}
	if err != nil {
		logUnexpectedScopeError("MCP 获取用户档案详情失败", invocation, err, zap.String("user_id", endUserID))
		return toolErrorResult(scopeError(err, ErrToolGetUserUnavailable)), nil
	}
	profile, err := mcpProvider().EndUserAdmin().WithContext(ctx).Profile(appID, endUserID, time.Now())
	if errors.Is(err, services.ErrEndUserNotFound) {
		return toolErrorResult(ErrToolUserNotFound), nil
	}
	if err != nil {
		logMCPFailure("MCP 获取用户档案详情失败", invocation, err, zap.String("user_id", endUserID))
		return toolErrorResult(ErrToolGetUserUnavailable), nil
	}
	return jsonToolResult(profile, ErrToolGetUserUnavailable), nil
}

// logUnexpectedScopeError logs a scope failure unless it is a refusal the caller is told about.
func logUnexpectedScopeError(message string, invocation ToolInvocation, err error, fields ...zap.Field) {
	if errors.Is(err, ErrToolAppNotAuthorized) || errors.Is(err, ErrToolAgentScopeRequired) || errors.Is(err, ErrToolUserNotFound) {
		return
	}
	logMCPFailure(message, invocation, err, fields...)
}

// parseListUsersArguments reads list_users arguments, or search_user ones when search is set: a
// keyword is then required and may name the field it matches.
func parseListUsersArguments(request *mcpgo.CallToolRequest, search bool) (listUsersArguments, error) {
	invalid := ErrToolListUsersInvalidArguments
	allowed := []string{"app_id", "status", "mode", "keyword", "page", "page_size"}
	if search {
		invalid = ErrToolSearchUsersInvalidArgs
		allowed = []string{"app_id", "status", "mode", "field", "keyword", "page", "page_size"}
	}
	arguments := listUsersArguments{Page: 1, PageSize: defaultMCPListUsersPageSize}
	raw, err := parseMCPRawArguments(request)
	if err != nil || !hasOnlyMCPArguments(raw, allowed...) {
		return listUsersArguments{}, invalid
	}
	if !decodeMCPOptionalString(raw, "app_id", &arguments.AppID) ||
		!decodeMCPOptionalString(raw, "status", &arguments.Status) ||
		!decodeMCPOptionalString(raw, "mode", &arguments.Mode) ||
		!decodeMCPOptionalString(raw, "field", &arguments.Field) ||
		!decodeMCPOptionalString(raw, "keyword", &arguments.Keyword) ||
		!decodeMCPOptionalInt(raw, "page", &arguments.Page) ||
		!decodeMCPOptionalInt(raw, "page_size", &arguments.PageSize) {
		return listUsersArguments{}, invalid
	}
	arguments.AppID = strings.TrimSpace(arguments.AppID)
	arguments.Status = strings.TrimSpace(arguments.Status)
	arguments.Mode = strings.TrimSpace(arguments.Mode)
	arguments.Field = strings.TrimSpace(arguments.Field)
	arguments.Keyword = strings.TrimSpace(arguments.Keyword)
	if utf8.RuneCountInString(arguments.AppID) > 36 ||
		utf8.RuneCountInString(arguments.Keyword) > maxMCPProductKeywordRunes ||
		arguments.Page < 1 || arguments.Page > maxMCPListUsersPage ||
		arguments.PageSize < 1 || arguments.PageSize > maxMCPListUsersPageSize ||
		(arguments.Status != "" && !containsAppID(mcpUserStatuses, arguments.Status)) ||
		(arguments.Mode != "" && !containsAppID(mcpUserModes, arguments.Mode)) ||
		(arguments.Field != "" && !containsAppID(mcpUserFields, arguments.Field)) ||
		(search && arguments.Keyword == "") {
		return listUsersArguments{}, invalid
	}
	return arguments, nil
}

// parseUserIDArgument reads the one argument user_id of the tools that act on one identity.
func parseUserIDArgument(request *mcpgo.CallToolRequest, invalid error, extra ...string) (string, error) {
	raw, err := parseMCPRawArguments(request)
	if err != nil || raw == nil || !hasOnlyMCPArguments(raw, append([]string{"user_id"}, extra...)...) {
		return "", invalid
	}
	var endUserID string
	if !decodeRequiredMCPString(raw, "user_id", &endUserID) {
		return "", invalid
	}
	endUserID = strings.TrimSpace(endUserID)
	if endUserID == "" || utf8.RuneCountInString(endUserID) > 36 {
		return "", invalid
	}
	return endUserID, nil
}

func containsAppID(values []string, target string) bool {
	for _, value := range values {
		if value == target {
			return true
		}
	}
	return false
}
