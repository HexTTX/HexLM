package mcp

import (
	"context"
	"errors"
	"strings"
	"unicode/utf8"

	"hexlm/database/models"
	"hexlm/internal/services"

	mcpgo "github.com/modelcontextprotocol/go-sdk/mcp"
)

var (
	ErrToolAuditRecordsInvalidArguments = errors.New("MCP audit_records requires valid optional filters and pagination")
	ErrToolAuditRecordsUnavailable      = errors.New("MCP audit_records is temporarily unavailable")
)

type auditRecordsArguments struct {
	AppID    string
	Keyword  string
	Page     int
	PageSize int
}

type auditRecordsResult struct {
	Total int64                    `json:"total"`
	Items []models.CardFetchRecord `json:"items"`
}

// auditRecordsHandler lists the times the owner's agents fetched card numbers from their supply
// orders: who, which supply order and product, how many and when, never the numbers. The keyword
// matches the agent's name or the supply order number.
func auditRecordsHandler(ctx context.Context, invocation ToolInvocation, request *mcpgo.CallToolRequest) (*mcpgo.CallToolResult, error) {
	arguments, err := parseAuditRecordsArguments(request)
	if err != nil {
		return toolErrorResult(err), nil
	}
	scope, err := resolveMCPScope(ctx, invocation, arguments.AppID)
	if err != nil {
		logUnexpectedScopeError("MCP 获取提卡审计记录失败", invocation, err)
		return toolErrorResult(scopeError(err, ErrToolAuditRecordsUnavailable)), nil
	}
	items, total, err := mcpProvider().CardFetch().WithContext(ctx).List(services.CardFetchFilter{
		UserID: invocation.Principal.UserID, AppIDs: scope.Lines, Keyword: arguments.Keyword,
		Page: arguments.Page, PageSize: arguments.PageSize,
	})
	if err != nil {
		logMCPFailure("MCP 获取提卡审计记录失败", invocation, err)
		return toolErrorResult(ErrToolAuditRecordsUnavailable), nil
	}
	return jsonToolResult(auditRecordsResult{Total: total, Items: items}, ErrToolAuditRecordsUnavailable), nil
}

func parseAuditRecordsArguments(request *mcpgo.CallToolRequest) (auditRecordsArguments, error) {
	arguments := auditRecordsArguments{Page: 1, PageSize: defaultMCPListUsersPageSize}
	raw, err := parseMCPRawArguments(request)
	if err != nil || !hasOnlyMCPArguments(raw, "app_id", "keyword", "page", "page_size") {
		return auditRecordsArguments{}, ErrToolAuditRecordsInvalidArguments
	}
	if !decodeMCPOptionalString(raw, "app_id", &arguments.AppID) ||
		!decodeMCPOptionalString(raw, "keyword", &arguments.Keyword) ||
		!decodeMCPOptionalInt(raw, "page", &arguments.Page) ||
		!decodeMCPOptionalInt(raw, "page_size", &arguments.PageSize) {
		return auditRecordsArguments{}, ErrToolAuditRecordsInvalidArguments
	}
	arguments.AppID = strings.TrimSpace(arguments.AppID)
	arguments.Keyword = strings.TrimSpace(arguments.Keyword)
	if utf8.RuneCountInString(arguments.AppID) > 36 ||
		utf8.RuneCountInString(arguments.Keyword) > maxMCPProductKeywordRunes ||
		arguments.Page < 1 || arguments.Page > maxMCPListUsersPage ||
		arguments.PageSize < 1 || arguments.PageSize > maxMCPListUsersPageSize {
		return auditRecordsArguments{}, ErrToolAuditRecordsInvalidArguments
	}
	return arguments, nil
}
