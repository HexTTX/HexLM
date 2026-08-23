/******************************************************************************
 *  File: internal/mcp/sales_records.go
 *  Description: MCP tools for sales records, providing salesRecordsArguments and related types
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

	"hexlm/internal/biztime"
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

func salesRecordsHandler(ctx context.Context, invocation ToolInvocation, request *mcpgo.CallToolRequest) (*mcpgo.CallToolResult, error) {
	arguments, err := parseSalesRecordsArguments(request)
	if err != nil {
		return toolErrorResult(err), nil
	}
	agent, err := agentFromInvocation(invocation)
	if err != nil {
		return toolErrorResult(err), nil
	}

	apps, err := mcpAgentPortalService().WithContext(ctx).ListAuthorizedApps(agent)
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

	records, err := mcpAgentPortalFinanceService().WithContext(ctx).ListSalesRecords(agent.UserID, agent.AgentID, appIDs, services.AgentPortalSalesFilters{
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
	raw, err := parseMCPRawArguments(request)
	if err != nil {
		return salesRecordsArguments{}, ErrToolSalesRecordsInvalidArguments
	}
	if raw == nil {
		return arguments, nil
	}
	if !hasOnlyMCPArguments(raw, "app_id", "status", "keyword", "start_date", "end_date", "page", "page_size") {
		return salesRecordsArguments{}, ErrToolSalesRecordsInvalidArguments
	}

	var startDate, endDate string
	if !decodeMCPOptionalString(raw, "app_id", &arguments.AppID) ||
		!decodeMCPOptionalString(raw, "status", &arguments.Status) ||
		!decodeMCPOptionalString(raw, "keyword", &arguments.Keyword) ||
		!decodeMCPOptionalString(raw, "start_date", &startDate) ||
		!decodeMCPOptionalString(raw, "end_date", &endDate) ||
		!decodeMCPOptionalInt(raw, "page", &arguments.Page) ||
		!decodeMCPOptionalInt(raw, "page_size", &arguments.PageSize) {
		return salesRecordsArguments{}, ErrToolSalesRecordsInvalidArguments
	}

	arguments.AppID = strings.TrimSpace(arguments.AppID)
	arguments.Status = strings.TrimSpace(arguments.Status)
	arguments.Keyword = strings.TrimSpace(arguments.Keyword)
	startDate = strings.TrimSpace(startDate)
	endDate = strings.TrimSpace(endDate)
	var ok bool
	if utf8.RuneCountInString(arguments.AppID) > 36 ||
		utf8.RuneCountInString(arguments.Keyword) > maxMCPProductKeywordRunes ||
		arguments.Page < 1 || arguments.Page > maxMCPListUsersPage ||
		arguments.PageSize < 1 || arguments.PageSize > maxMCPListUsersPageSize ||
		!isMCPListSupplyOrderStatus(arguments.Status) ||
		!isMCPDate(startDate) || !isMCPDate(endDate) {
		return salesRecordsArguments{}, ErrToolSalesRecordsInvalidArguments
	}
	arguments.Status = normalizeMCPAllStatus(arguments.Status)
	arguments.StartDate, ok = parseOptionalMCPDate(startDate)
	if !ok {
		return salesRecordsArguments{}, ErrToolSalesRecordsInvalidArguments
	}
	arguments.EndDate, ok = parseOptionalMCPDate(endDate)
	if !ok {
		return salesRecordsArguments{}, ErrToolSalesRecordsInvalidArguments
	}
	if arguments.StartDate != nil && arguments.EndDate != nil && arguments.StartDate.After(*arguments.EndDate) {
		return salesRecordsArguments{}, ErrToolSalesRecordsInvalidArguments
	}
	if arguments.EndDate != nil {
		exclusive := arguments.EndDate.AddDate(0, 0, 1)
		arguments.EndDate = &exclusive
	}
	return arguments, nil
}

func normalizeMCPAllStatus(status string) string {
	if status == "all" {
		return ""
	}
	return status
}

func parseOptionalMCPDate(value string) (*time.Time, bool) {
	if value == "" {
		return nil, true
	}
	parsed, err := time.ParseInLocation("2006-01-02", value, biztime.GetBizLocation())
	if err != nil {
		return nil, false
	}
	parsed = parsed.UTC()
	return &parsed, true
}
