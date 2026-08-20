package mcp

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"
	"unicode/utf8"

	"hexlm/internal/kit"
	"hexlm/internal/services"

	mcpgo "github.com/modelcontextprotocol/go-sdk/mcp"
	"go.uber.org/zap"
)

var (
	ErrToolSalesRecordsInvalidArguments = errors.New("MCP sales_records requires valid optional filters and pagination")
	ErrToolSalesRecordsUnavailable      = errors.New("MCP sales_records is temporarily unavailable")
)

type salesRecordsArguments struct {
	AppID     string
	Status    string
	Keyword   string
	StartDate *time.Time
	EndDate   *time.Time
	Page      int
	PageSize  int
}

type salesRecordsResult struct {
	Total int64                   `json:"total"`
	Items []mcpSupplyOrderSummary `json:"items"`
}

func salesRecordsHandler(_ context.Context, invocation ToolInvocation, request *mcpgo.CallToolRequest) (*mcpgo.CallToolResult, error) {
	arguments, err := parseSalesRecordsArguments(request)
	if err != nil {
		return toolErrorResult(err), nil
	}
	agent, err := agentFromInvocation(invocation)
	if err != nil {
		return toolErrorResult(err), nil
	}

	apps, err := mcpAgentPortalService().ListAuthorizedApps(agent)
	if err != nil {
		kit.Logger.Error("MCP 获取代理授权应用失败", zap.String("agent_id", agent.AgentID), zap.Error(err))
		return toolErrorResult(ErrToolSalesRecordsUnavailable), nil
	}
	appIDs := agentDashboardAppIDs(apps)
	if arguments.AppID != "" {
		if !containsAppID(appIDs, arguments.AppID) {
			return toolErrorResult(ErrToolAppNotAuthorized), nil
		}
		appIDs = []string{arguments.AppID}
	}

	records, err := mcpAgentPortalFinanceService().ListSalesRecords(agent.UserID, agent.AgentID, appIDs, services.AgentPortalSalesFilters{
		Keyword:   arguments.Keyword,
		Status:    arguments.Status,
		StartDate: arguments.StartDate,
		EndDate:   arguments.EndDate,
	}, arguments.Page, arguments.PageSize)
	if err != nil {
		kit.Logger.Error("MCP 获取代理销售流水失败", zap.String("agent_id", agent.AgentID), zap.String("app_id", arguments.AppID), zap.Error(err))
		return toolErrorResult(ErrToolSalesRecordsUnavailable), nil
	}
	payload, err := json.Marshal(salesRecordsResult{Total: records.Total, Items: mcpSupplyOrderSummaries(records.Items)})
	if err != nil {
		kit.Logger.Error("MCP 序列化代理销售流水失败", zap.String("agent_id", agent.AgentID), zap.String("app_id", arguments.AppID), zap.Error(err))
		return toolErrorResult(ErrToolSalesRecordsUnavailable), nil
	}
	return &mcpgo.CallToolResult{
		Content: []mcpgo.Content{&mcpgo.TextContent{Text: string(payload)}},
	}, nil
}

func parseSalesRecordsArguments(request *mcpgo.CallToolRequest) (salesRecordsArguments, error) {
	arguments := salesRecordsArguments{Page: 1, PageSize: defaultMCPListUsersPageSize}
	if request == nil || request.Params == nil || len(request.Params.Arguments) == 0 {
		return arguments, nil
	}

	var raw map[string]json.RawMessage
	if err := json.Unmarshal(request.Params.Arguments, &raw); err != nil || raw == nil {
		return salesRecordsArguments{}, ErrToolSalesRecordsInvalidArguments
	}
	for key := range raw {
		switch key {
		case "app_id", "status", "keyword", "start_date", "end_date", "page", "page_size":
		default:
			return salesRecordsArguments{}, ErrToolSalesRecordsInvalidArguments
		}
	}

	var startDate, endDate string
	if value, ok := raw["app_id"]; ok && (isJSONNull(value) || json.Unmarshal(value, &arguments.AppID) != nil) {
		return salesRecordsArguments{}, ErrToolSalesRecordsInvalidArguments
	}
	if value, ok := raw["status"]; ok && (isJSONNull(value) || json.Unmarshal(value, &arguments.Status) != nil) {
		return salesRecordsArguments{}, ErrToolSalesRecordsInvalidArguments
	}
	if value, ok := raw["keyword"]; ok && (isJSONNull(value) || json.Unmarshal(value, &arguments.Keyword) != nil) {
		return salesRecordsArguments{}, ErrToolSalesRecordsInvalidArguments
	}
	if value, ok := raw["start_date"]; ok && (isJSONNull(value) || json.Unmarshal(value, &startDate) != nil) {
		return salesRecordsArguments{}, ErrToolSalesRecordsInvalidArguments
	}
	if value, ok := raw["end_date"]; ok && (isJSONNull(value) || json.Unmarshal(value, &endDate) != nil) {
		return salesRecordsArguments{}, ErrToolSalesRecordsInvalidArguments
	}
	if value, ok := raw["page"]; ok && (isJSONNull(value) || json.Unmarshal(value, &arguments.Page) != nil) {
		return salesRecordsArguments{}, ErrToolSalesRecordsInvalidArguments
	}
	if value, ok := raw["page_size"]; ok && (isJSONNull(value) || json.Unmarshal(value, &arguments.PageSize) != nil) {
		return salesRecordsArguments{}, ErrToolSalesRecordsInvalidArguments
	}

	arguments.AppID = strings.TrimSpace(arguments.AppID)
	arguments.Status = strings.TrimSpace(arguments.Status)
	arguments.Keyword = strings.TrimSpace(arguments.Keyword)
	startDate = strings.TrimSpace(startDate)
	endDate = strings.TrimSpace(endDate)
	if utf8.RuneCountInString(arguments.AppID) > 36 ||
		utf8.RuneCountInString(arguments.Keyword) > maxMCPProductKeywordRunes ||
		arguments.Page < 1 || arguments.Page > maxMCPListUsersPage ||
		arguments.PageSize < 1 || arguments.PageSize > maxMCPListUsersPageSize ||
		!isMCPListSupplyOrderStatus(arguments.Status) ||
		!isMCPDate(startDate) || !isMCPDate(endDate) {
		return salesRecordsArguments{}, ErrToolSalesRecordsInvalidArguments
	}
	if arguments.Status == "all" {
		arguments.Status = ""
	}
	if startDate != "" {
		start, err := time.Parse("2006-01-02", startDate)
		if err != nil {
			return salesRecordsArguments{}, ErrToolSalesRecordsInvalidArguments
		}
		arguments.StartDate = &start
	}
	if endDate != "" {
		end, err := time.Parse("2006-01-02", endDate)
		if err != nil {
			return salesRecordsArguments{}, ErrToolSalesRecordsInvalidArguments
		}
		arguments.EndDate = &end
	}
	return arguments, nil
}
