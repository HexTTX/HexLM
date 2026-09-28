package mcp

import (
	"context"
	"errors"
	"strings"
	"time"
	"unicode/utf8"

	"hexlm/internal/services"

	mcpgo "github.com/modelcontextprotocol/go-sdk/mcp"
)

// The card tools read cards by batch, the way the card page does. Card numbers are stored as
// hashes and never come back; a card is looked up by the number the caller already holds.

const maxMCPCardCodeRunes = 64

var (
	ErrToolListCardBatchesInvalidArguments = errors.New("MCP list_card_batches requires valid optional filters and pagination")
	ErrToolListCardBatchesUnavailable      = errors.New("MCP list_card_batches is temporarily unavailable")
	ErrToolQueryCardInvalidArguments       = errors.New("MCP query_card requires a card code and an optional app_id")
	ErrToolQueryCardUnavailable            = errors.New("MCP query_card is temporarily unavailable")
	ErrToolCardNotFound                    = errors.New("MCP card was not found in the authorized scope")
	ErrToolCardStatsInvalidArguments       = errors.New("MCP card_stats accepts only an optional valid app_id")
	ErrToolCardStatsUnavailable            = errors.New("MCP card_stats is temporarily unavailable")
)

// The batch sources the list filters by: the owner's shop, agents' wholesale and trial issues.
var mcpCardBatchSources = []string{"all", services.CardBatchSourceShop, services.CardBatchSourceWholesale, services.CardBatchSourceTrial}

type listCardBatchesArguments struct {
	AppID    string
	Source   string
	Keyword  string
	Page     int
	PageSize int
}

type listCardBatchesResult struct {
	Total int64                `json:"total"`
	Items []services.CardBatch `json:"items"`
}

// listCardBatchesHandler lists batches newest first with their cards counted by state. An agent
// sees only the trial cards he issued and the wholesale cards he bought.
func listCardBatchesHandler(ctx context.Context, invocation ToolInvocation, request *mcpgo.CallToolRequest) (*mcpgo.CallToolResult, error) {
	arguments, err := parseListCardBatchesArguments(request)
	if err != nil {
		return toolErrorResult(err), nil
	}
	scope, err := resolveMCPScope(ctx, invocation, arguments.AppID)
	if err != nil {
		logUnexpectedScopeError("MCP 获取卡密批次失败", invocation, err)
		return toolErrorResult(scopeError(err, ErrToolListCardBatchesUnavailable)), nil
	}
	items, total, err := mcpProvider().CardBatchAdmin().WithContext(ctx).List(services.CardBatchListFilter{
		AppIDs: scope.Lines, AgentID: scope.AgentID, Source: arguments.Source, Keyword: arguments.Keyword,
		Page: arguments.Page, PageSize: arguments.PageSize, Now: time.Now(),
	})
	if err != nil {
		logMCPFailure("MCP 获取卡密批次失败", invocation, err)
		return toolErrorResult(ErrToolListCardBatchesUnavailable), nil
	}
	return jsonToolResult(listCardBatchesResult{Total: total, Items: items}, ErrToolListCardBatchesUnavailable), nil
}

// queryCardHandler finds a card by its number and answers with its state and batch, never the
// number. An agent finds only cards from his own batches; any other card reads as not found.
func queryCardHandler(ctx context.Context, invocation ToolInvocation, request *mcpgo.CallToolRequest) (*mcpgo.CallToolResult, error) {
	appID, code, err := parseQueryCardArguments(request)
	if err != nil {
		return toolErrorResult(err), nil
	}
	scope, err := resolveMCPScope(ctx, invocation, appID)
	if err != nil {
		logUnexpectedScopeError("MCP 按卡号查询卡密失败", invocation, err)
		return toolErrorResult(scopeError(err, ErrToolQueryCardUnavailable)), nil
	}
	service := mcpProvider().CardBatchAdmin().WithContext(ctx)
	var lookup *services.CardLookup
	if scope.AgentID != "" {
		lookup, err = service.AgentLookupByCode(scope.AgentID, scope.Lines, code, time.Now())
	} else {
		lookup, err = service.LookupByCode(scope.Lines, code, time.Now())
	}
	if errors.Is(err, services.ErrRedeemCodeNotFound) {
		return toolErrorResult(ErrToolCardNotFound), nil
	}
	if err != nil {
		logMCPFailure("MCP 按卡号查询卡密失败", invocation, err)
		return toolErrorResult(ErrToolQueryCardUnavailable), nil
	}
	return jsonToolResult(lookup, ErrToolQueryCardUnavailable), nil
}

// cardStatsHandler counts cards by state across the caller's batches.
func cardStatsHandler(ctx context.Context, invocation ToolInvocation, request *mcpgo.CallToolRequest) (*mcpgo.CallToolResult, error) {
	appID, err := parseOptionalAppIDArgument(request, ErrToolCardStatsInvalidArguments)
	if err != nil {
		return toolErrorResult(err), nil
	}
	scope, err := resolveMCPScope(ctx, invocation, appID)
	if err != nil {
		logUnexpectedScopeError("MCP 获取卡密统计失败", invocation, err)
		return toolErrorResult(scopeError(err, ErrToolCardStatsUnavailable)), nil
	}
	counts, err := mcpProvider().CardBatchAdmin().WithContext(ctx).StateCounts(scope.Lines, scope.AgentID, time.Now())
	if err != nil {
		logMCPFailure("MCP 获取卡密统计失败", invocation, err)
		return toolErrorResult(ErrToolCardStatsUnavailable), nil
	}
	return jsonToolResult(counts, ErrToolCardStatsUnavailable), nil
}

func parseListCardBatchesArguments(request *mcpgo.CallToolRequest) (listCardBatchesArguments, error) {
	arguments := listCardBatchesArguments{Page: 1, PageSize: defaultMCPListUsersPageSize}
	raw, err := parseMCPRawArguments(request)
	if err != nil || !hasOnlyMCPArguments(raw, "app_id", "source", "keyword", "page", "page_size") {
		return listCardBatchesArguments{}, ErrToolListCardBatchesInvalidArguments
	}
	if !decodeMCPOptionalString(raw, "app_id", &arguments.AppID) ||
		!decodeMCPOptionalString(raw, "source", &arguments.Source) ||
		!decodeMCPOptionalString(raw, "keyword", &arguments.Keyword) ||
		!decodeMCPOptionalInt(raw, "page", &arguments.Page) ||
		!decodeMCPOptionalInt(raw, "page_size", &arguments.PageSize) {
		return listCardBatchesArguments{}, ErrToolListCardBatchesInvalidArguments
	}
	arguments.AppID = strings.TrimSpace(arguments.AppID)
	arguments.Source = strings.TrimSpace(arguments.Source)
	arguments.Keyword = strings.TrimSpace(arguments.Keyword)
	if utf8.RuneCountInString(arguments.AppID) > 36 ||
		utf8.RuneCountInString(arguments.Keyword) > maxMCPProductKeywordRunes ||
		arguments.Page < 1 || arguments.Page > maxMCPListUsersPage ||
		arguments.PageSize < 1 || arguments.PageSize > maxMCPListUsersPageSize ||
		(arguments.Source != "" && !containsAppID(mcpCardBatchSources, arguments.Source)) {
		return listCardBatchesArguments{}, ErrToolListCardBatchesInvalidArguments
	}
	return arguments, nil
}

func parseQueryCardArguments(request *mcpgo.CallToolRequest) (string, string, error) {
	raw, err := parseMCPRawArguments(request)
	if err != nil || raw == nil || !hasOnlyMCPArguments(raw, "app_id", "code") {
		return "", "", ErrToolQueryCardInvalidArguments
	}
	var appID, code string
	if !decodeMCPOptionalString(raw, "app_id", &appID) || !decodeRequiredMCPString(raw, "code", &code) {
		return "", "", ErrToolQueryCardInvalidArguments
	}
	appID, code = strings.TrimSpace(appID), strings.TrimSpace(code)
	if utf8.RuneCountInString(appID) > 36 || code == "" || utf8.RuneCountInString(code) > maxMCPCardCodeRunes {
		return "", "", ErrToolQueryCardInvalidArguments
	}
	return appID, code, nil
}

// parseOptionalAppIDArgument reads a tool's only argument, an optional app_id.
func parseOptionalAppIDArgument(request *mcpgo.CallToolRequest, invalid error) (string, error) {
	raw, err := parseMCPRawArguments(request)
	if err != nil || !hasOnlyMCPArguments(raw, "app_id") {
		return "", invalid
	}
	var appID string
	if !decodeMCPOptionalString(raw, "app_id", &appID) {
		return "", invalid
	}
	appID = strings.TrimSpace(appID)
	if utf8.RuneCountInString(appID) > 36 {
		return "", invalid
	}
	return appID, nil
}
