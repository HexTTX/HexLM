/******************************************************************************
 *  File: internal/mcp/balance_records.go
 *  Description: MCP tools for balance records, providing balanceRecordsArguments and related types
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
)

var (
	ErrToolBalanceRecordsInvalidArguments = errors.New("MCP balance_records requires valid optional filters and pagination")
	ErrToolBalanceRecordsUnavailable      = errors.New("MCP balance_records is temporarily unavailable")
	ErrToolAgentBalanceRecordFilterDenied = errors.New("MCP agent credentials cannot filter balance records by license user or date")
)

type balanceRecordsArguments struct {
	AppID         string
	LicenseUserID string
	Type          string
	Keyword       string
	StartDate     string
	EndDate       string
	Page          int
	PageSize      int
}

type balanceRecordsResult struct {
	Total int64 `json:"total"`
	Items any   `json:"items"`
}

// mcpBalanceLogRecord intentionally omits remark and the administrator owner
// identifier. Neither is required to reconcile a balance movement through MCP.
type mcpBalanceLogRecord struct {
	ID            string    `json:"id"`
	AppID         string    `json:"app_id"`
	LicenseUserID string    `json:"license_user_id"`
	Username      string    `json:"username"`
	Type          string    `json:"type"`
	TimeChange    int       `json:"time_change"`
	PointsChange  int       `json:"points_change"`
	MoneyChange   float64   `json:"money_change"`
	BeforeTime    int       `json:"before_time"`
	BeforePoints  int       `json:"before_points"`
	BeforeMoney   float64   `json:"before_money"`
	AfterTime     int       `json:"after_time"`
	AfterPoints   int       `json:"after_points"`
	AfterMoney    float64   `json:"after_money"`
	RelatedType   string    `json:"related_type"`
	RelatedID     string    `json:"related_id"`
	CreatedAt     time.Time `json:"created_at"`
}

// mcpAgentBalanceRecord mirrors the agent portal balance output while keeping
// the MCP response explicitly limited to fields useful for purchase tracking.
type mcpAgentBalanceRecord struct {
	ID           string  `json:"id"`
	Type         string  `json:"type"`
	Amount       float64 `json:"amount"`
	BalanceAfter float64 `json:"balance_after"`
	Description  string  `json:"description"`
	CreatedAt    string  `json:"created_at"`
}

func balanceRecordsHandler(ctx context.Context, invocation ToolInvocation, request *mcpgo.CallToolRequest) (*mcpgo.CallToolResult, error) {
	arguments, err := parseBalanceRecordsArguments(request)
	if err != nil {
		return toolErrorResult(err), nil
	}

	var result balanceRecordsResult
	if invocation.Principal.Role == models.UserRoleAgent {
		result, err = listAgentBalanceRecords(ctx, invocation, arguments)
	} else {
		result, err = listAdminBalanceRecords(ctx, invocation, arguments)
	}
	if err != nil {
		if errors.Is(err, ErrToolAppNotAuthorized) || errors.Is(err, ErrToolAgentBalanceRecordFilterDenied) {
			return toolErrorResult(err), nil
		}
		kit.Logger.Error("MCP 获取余额流水失败", zap.String("role", invocation.Principal.Role), zap.String("app_id", arguments.AppID), zap.Error(err))
		return toolErrorResult(ErrToolBalanceRecordsUnavailable), nil
	}

	payload, err := json.Marshal(result)
	if err != nil {
		kit.Logger.Error("MCP 序列化余额流水失败", zap.String("role", invocation.Principal.Role), zap.String("app_id", arguments.AppID), zap.Error(err))
		return toolErrorResult(ErrToolBalanceRecordsUnavailable), nil
	}
	return &mcpgo.CallToolResult{
		Content: []mcpgo.Content{&mcpgo.TextContent{Text: string(payload)}},
	}, nil
}

func listAgentBalanceRecords(ctx context.Context, invocation ToolInvocation, arguments balanceRecordsArguments) (balanceRecordsResult, error) {
	if arguments.LicenseUserID != "" || arguments.StartDate != "" || arguments.EndDate != "" {
		return balanceRecordsResult{}, ErrToolAgentBalanceRecordFilterDenied
	}

	agent, err := agentFromInvocation(invocation)
	if err != nil {
		return balanceRecordsResult{}, err
	}
	apps, err := mcpAgentPortalService().WithContext(ctx).ListAuthorizedApps(agent)
	if err != nil {
		return balanceRecordsResult{}, err
	}
	appIDs := agentDashboardAppIDs(apps)
	if arguments.AppID != "" {
		if !containsAppID(appIDs, arguments.AppID) {
			return balanceRecordsResult{}, ErrToolAppNotAuthorized
		}
		appIDs = []string{arguments.AppID}
	}

	finance := mcpAgentPortalFinanceService().WithContext(ctx)
	balance, err := finance.GetAgentBalance(agent.UserID, agent.AgentID)
	if err != nil {
		return balanceRecordsResult{}, err
	}
	records, err := finance.ListBalanceRecordsForApps(agent.UserID, agent.AgentID, appIDs, balance, services.AgentPortalBalanceFilters{
		Keyword: arguments.Keyword,
		Type:    arguments.Type,
	}, arguments.Page, arguments.PageSize)
	if err != nil {
		return balanceRecordsResult{}, err
	}
	return balanceRecordsResult{Total: records.Total, Items: mcpAgentBalanceRecords(records.Items)}, nil
}

func listAdminBalanceRecords(ctx context.Context, invocation ToolInvocation, arguments balanceRecordsArguments) (balanceRecordsResult, error) {
	if arguments.AppID != "" {
		appIDs, err := mcpAdminSupplyOrderService().WithContext(ctx).ListOwnerAppIDs(invocation.Principal.UserID)
		if err != nil {
			return balanceRecordsResult{}, err
		}
		if !containsAppID(appIDs, arguments.AppID) {
			return balanceRecordsResult{}, ErrToolAppNotAuthorized
		}
	}

	records, err := mcpLogManagementService().WithContext(ctx).ListBalanceLogs(invocation.Principal.UserID, services.BalanceLogFilters{
		AppID:         arguments.AppID,
		LicenseUserID: arguments.LicenseUserID,
		Type:          arguments.Type,
		Keyword:       arguments.Keyword,
		StartDate:     arguments.StartDate,
		EndDate:       arguments.EndDate,
	}, arguments.Page, arguments.PageSize)
	if err != nil {
		return balanceRecordsResult{}, err
	}
	return balanceRecordsResult{Total: records.Total, Items: mcpBalanceLogRecords(records.Items)}, nil
}

func parseBalanceRecordsArguments(request *mcpgo.CallToolRequest) (balanceRecordsArguments, error) {
	arguments := balanceRecordsArguments{Page: 1, PageSize: defaultMCPListUsersPageSize}
	raw, err := parseMCPRawArguments(request)
	if err != nil {
		return balanceRecordsArguments{}, ErrToolBalanceRecordsInvalidArguments
	}
	if raw == nil {
		return arguments, nil
	}
	if !hasOnlyMCPArguments(raw, "app_id", "license_user_id", "type", "keyword", "start_date", "end_date", "page", "page_size") {
		return balanceRecordsArguments{}, ErrToolBalanceRecordsInvalidArguments
	}

	if !decodeMCPOptionalString(raw, "app_id", &arguments.AppID) ||
		!decodeMCPOptionalString(raw, "license_user_id", &arguments.LicenseUserID) ||
		!decodeMCPOptionalString(raw, "type", &arguments.Type) ||
		!decodeMCPOptionalString(raw, "keyword", &arguments.Keyword) ||
		!decodeMCPOptionalString(raw, "start_date", &arguments.StartDate) ||
		!decodeMCPOptionalString(raw, "end_date", &arguments.EndDate) ||
		!decodeMCPOptionalInt(raw, "page", &arguments.Page) ||
		!decodeMCPOptionalInt(raw, "page_size", &arguments.PageSize) {
		return balanceRecordsArguments{}, ErrToolBalanceRecordsInvalidArguments
	}

	arguments.AppID = strings.TrimSpace(arguments.AppID)
	arguments.LicenseUserID = strings.TrimSpace(arguments.LicenseUserID)
	arguments.Type = strings.TrimSpace(arguments.Type)
	arguments.Keyword = strings.TrimSpace(arguments.Keyword)
	arguments.StartDate = strings.TrimSpace(arguments.StartDate)
	arguments.EndDate = strings.TrimSpace(arguments.EndDate)
	if utf8.RuneCountInString(arguments.AppID) > 36 ||
		utf8.RuneCountInString(arguments.LicenseUserID) > 36 ||
		utf8.RuneCountInString(arguments.Keyword) > maxMCPProductKeywordRunes ||
		arguments.Page < 1 || arguments.Page > maxMCPListUsersPage ||
		arguments.PageSize < 1 || arguments.PageSize > maxMCPListUsersPageSize ||
		!isMCPBalanceRecordType(arguments.Type) ||
		!isMCPDate(arguments.StartDate) || !isMCPDate(arguments.EndDate) {
		return balanceRecordsArguments{}, ErrToolBalanceRecordsInvalidArguments
	}
	return arguments, nil
}

func isMCPBalanceRecordType(recordType string) bool {
	switch recordType {
	case "", "all", "expense", models.BalanceLogTypeRecharge, models.BalanceLogTypeConsume, models.BalanceLogTypeDeduct, models.BalanceLogTypeCompensate, models.BalanceLogTypeExpire, models.BalanceLogTypeAdmin:
		return true
	default:
		return false
	}
}

func isMCPDate(value string) bool {
	if value == "" {
		return true
	}
	_, err := time.Parse("2006-01-02", value)
	return err == nil
}

func mcpBalanceLogRecords(records []models.BalanceLog) []mcpBalanceLogRecord {
	items := make([]mcpBalanceLogRecord, 0, len(records))
	for _, record := range records {
		items = append(items, mcpBalanceLogRecord{
			ID:            record.LogID,
			AppID:         record.AppID,
			LicenseUserID: record.LicenseUserID,
			Username:      record.Username,
			Type:          record.Type,
			TimeChange:    record.TimeChange,
			PointsChange:  record.PointsChange,
			MoneyChange:   record.MoneyChange,
			BeforeTime:    record.BeforeTime,
			BeforePoints:  record.BeforePoints,
			BeforeMoney:   record.BeforeMoney,
			AfterTime:     record.AfterTime,
			AfterPoints:   record.AfterPoints,
			AfterMoney:    record.AfterMoney,
			RelatedType:   record.RelatedType,
			RelatedID:     record.RelatedID,
			CreatedAt:     record.CreatedAt,
		})
	}
	return items
}

func mcpAgentBalanceRecords(records []services.AgentPortalBalanceRecord) []mcpAgentBalanceRecord {
	items := make([]mcpAgentBalanceRecord, 0, len(records))
	for _, record := range records {
		items = append(items, mcpAgentBalanceRecord{
			ID:           record.ID,
			Type:         record.Type,
			Amount:       record.Amount,
			BalanceAfter: record.BalanceAfter,
			Description:  record.Description,
			CreatedAt:    record.CreatedAt,
		})
	}
	return items
}
