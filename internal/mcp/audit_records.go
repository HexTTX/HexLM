/******************************************************************************
 *  File: internal/mcp/audit_records.go
 *  Description: MCP tools for audit, providing auditRecordsArguments and related types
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
	"hexlm/internal/biztime"
	"hexlm/internal/kit"
	"hexlm/internal/services"

	mcpgo "github.com/modelcontextprotocol/go-sdk/mcp"
	"go.uber.org/zap"
)

// auditDateLayout 是 MCP 审计记录日期筛选使用的时间布局。
const auditDateLayout = "2006-01-02"

var (
	ErrToolAuditRecordsInvalidArguments = errors.New("MCP audit_records requires valid optional filters and pagination")
	ErrToolAuditRecordsUnavailable      = errors.New("MCP audit_records is temporarily unavailable")
	ErrToolAgentAuditRecordFilterDenied = errors.New("MCP agent credentials cannot filter audit records by agent or date")
)

type auditRecordsArguments struct {
	AppID     string
	AgentID   string
	Status    string
	Keyword   string
	StartDate string
	EndDate   string
	Page      int
	PageSize  int
}

type auditRecordsResult struct {
	Total int64            `json:"total"`
	Items []mcpAuditRecord `json:"items"`
}

// mcpAuditRecord intentionally omits the card credential and administrator
// owner identifier. Neither is required to track a card collection event.
type mcpAuditRecord struct {
	ID            string     `json:"id"`
	CardID        string     `json:"card_id"`
	AppID         string     `json:"app_id"`
	AgentID       string     `json:"agent_id"`
	AgentName     string     `json:"agent_name"`
	ProductName   string     `json:"product_name"`
	SupplyOrderID string     `json:"supply_order_id"`
	SupplyOrder   string     `json:"supply_order"`
	FetchTime     time.Time  `json:"fetch_time"`
	UseTime       *time.Time `json:"use_time"`
	UseUser       string     `json:"use_user"`
	Status        string     `json:"status"`
}

var mcpAgentAuditService = func() *services.AgentAuditService {
	return services.DefaultProvider().AgentAudit()
}

var mcpAgentPortalAuditService = func() *services.AgentPortalAuditService {
	return services.DefaultProvider().AgentPortalAudit()
}

func auditRecordsHandler(_ context.Context, invocation ToolInvocation, request *mcpgo.CallToolRequest) (*mcpgo.CallToolResult, error) {
	arguments, err := parseAuditRecordsArguments(request)
	if err != nil {
		return toolErrorResult(err), nil
	}

	var result auditRecordsResult
	if invocation.Principal.Role == models.UserRoleAgent {
		result, err = listAgentAuditRecords(invocation, arguments)
	} else {
		result, err = listAdminAuditRecords(invocation, arguments)
	}
	if err != nil {
		if errors.Is(err, ErrToolAppNotAuthorized) || errors.Is(err, ErrToolAgentAuditRecordFilterDenied) {
			return toolErrorResult(err), nil
		}
		kit.Logger.Error("MCP 获取审计记录失败", zap.String("role", invocation.Principal.Role), zap.String("app_id", arguments.AppID), zap.Error(err))
		return toolErrorResult(ErrToolAuditRecordsUnavailable), nil
	}

	payload, err := json.Marshal(result)
	if err != nil {
		kit.Logger.Error("MCP 序列化审计记录失败", zap.String("role", invocation.Principal.Role), zap.String("app_id", arguments.AppID), zap.Error(err))
		return toolErrorResult(ErrToolAuditRecordsUnavailable), nil
	}
	return &mcpgo.CallToolResult{
		Content: []mcpgo.Content{&mcpgo.TextContent{Text: string(payload)}},
	}, nil
}

func listAgentAuditRecords(invocation ToolInvocation, arguments auditRecordsArguments) (auditRecordsResult, error) {
	if arguments.AgentID != "" || arguments.StartDate != "" || arguments.EndDate != "" {
		return auditRecordsResult{}, ErrToolAgentAuditRecordFilterDenied
	}

	agent, err := agentFromInvocation(invocation)
	if err != nil {
		return auditRecordsResult{}, err
	}
	apps, err := mcpAgentPortalService().ListAuthorizedApps(agent)
	if err != nil {
		return auditRecordsResult{}, err
	}
	appIDs := agentDashboardAppIDs(apps)
	if arguments.AppID != "" {
		if !containsAppID(appIDs, arguments.AppID) {
			return auditRecordsResult{}, ErrToolAppNotAuthorized
		}
		appIDs = []string{arguments.AppID}
	}

	records, err := mcpAgentPortalAuditService().ListRecords(agent.UserID, agent.AgentID, appIDs, services.AgentPortalAuditFilters{
		Status:  arguments.Status,
		Keyword: arguments.Keyword,
	}, arguments.Page, arguments.PageSize)
	if err != nil {
		return auditRecordsResult{}, err
	}
	return auditRecordsResult{Total: records.Total, Items: mcpAuditRecords(records.Items)}, nil
}

func listAdminAuditRecords(invocation ToolInvocation, arguments auditRecordsArguments) (auditRecordsResult, error) {
	if arguments.AppID != "" {
		appIDs, err := mcpAdminSupplyOrderService().ListOwnerAppIDs(invocation.Principal.UserID)
		if err != nil {
			return auditRecordsResult{}, err
		}
		if !containsAppID(appIDs, arguments.AppID) {
			return auditRecordsResult{}, ErrToolAppNotAuthorized
		}
	}

	startDate, endDate := mcpAuditRecordDateRange(arguments)
	records, err := mcpAgentAuditService().ListRecords(invocation.Principal.UserID, services.AgentAuditFilters{
		AppID:     arguments.AppID,
		AgentID:   arguments.AgentID,
		Status:    arguments.Status,
		Keyword:   arguments.Keyword,
		StartDate: startDate,
		EndDate:   endDate,
	}, arguments.Page, arguments.PageSize)
	if err != nil {
		return auditRecordsResult{}, err
	}
	return auditRecordsResult{Total: records.Total, Items: mcpAuditRecords(records.Items)}, nil
}

func parseAuditRecordsArguments(request *mcpgo.CallToolRequest) (auditRecordsArguments, error) {
	arguments := auditRecordsArguments{Page: 1, PageSize: defaultMCPListUsersPageSize}
	raw, err := parseMCPRawArguments(request)
	if err != nil {
		return auditRecordsArguments{}, ErrToolAuditRecordsInvalidArguments
	}
	if raw == nil {
		return arguments, nil
	}
	if !hasOnlyMCPArguments(raw, "app_id", "agent_id", "status", "keyword", "start_date", "end_date", "page", "page_size") {
		return auditRecordsArguments{}, ErrToolAuditRecordsInvalidArguments
	}

	if !decodeMCPOptionalString(raw, "app_id", &arguments.AppID) ||
		!decodeMCPOptionalString(raw, "agent_id", &arguments.AgentID) ||
		!decodeMCPOptionalString(raw, "status", &arguments.Status) ||
		!decodeMCPOptionalString(raw, "keyword", &arguments.Keyword) ||
		!decodeMCPOptionalString(raw, "start_date", &arguments.StartDate) ||
		!decodeMCPOptionalString(raw, "end_date", &arguments.EndDate) ||
		!decodeMCPOptionalInt(raw, "page", &arguments.Page) ||
		!decodeMCPOptionalInt(raw, "page_size", &arguments.PageSize) {
		return auditRecordsArguments{}, ErrToolAuditRecordsInvalidArguments
	}

	arguments.AppID = strings.TrimSpace(arguments.AppID)
	arguments.AgentID = strings.TrimSpace(arguments.AgentID)
	arguments.Status = strings.TrimSpace(arguments.Status)
	arguments.Keyword = strings.TrimSpace(arguments.Keyword)
	arguments.StartDate = strings.TrimSpace(arguments.StartDate)
	arguments.EndDate = strings.TrimSpace(arguments.EndDate)
	if utf8.RuneCountInString(arguments.AppID) > 36 ||
		utf8.RuneCountInString(arguments.AgentID) > 36 ||
		utf8.RuneCountInString(arguments.Keyword) > maxMCPProductKeywordRunes ||
		arguments.Page < 1 || arguments.Page > maxMCPListUsersPage ||
		arguments.PageSize < 1 || arguments.PageSize > maxMCPListUsersPageSize ||
		!isMCPAuditRecordStatus(arguments.Status) ||
		!isMCPDate(arguments.StartDate) || !isMCPDate(arguments.EndDate) {
		return auditRecordsArguments{}, ErrToolAuditRecordsInvalidArguments
	}
	if arguments.StartDate != "" && arguments.EndDate != "" {
		start, _ := time.ParseInLocation(auditDateLayout, arguments.StartDate, biztime.GetBizLocation())
		end, _ := time.ParseInLocation(auditDateLayout, arguments.EndDate, biztime.GetBizLocation())
		if start.After(end) {
			return auditRecordsArguments{}, ErrToolAuditRecordsInvalidArguments
		}
	}
	return arguments, nil
}

func isMCPAuditRecordStatus(status string) bool {
	switch status {
	case "", "all", models.AuditRecordStatusUnused, models.AuditRecordStatusUsed, models.AuditRecordStatusExpired:
		return true
	default:
		return false
	}
}

func mcpAuditRecordDateRange(arguments auditRecordsArguments) (*time.Time, *time.Time) {
	var startDate, endDate *time.Time
	if arguments.StartDate != "" {
		parsed, _ := time.ParseInLocation(auditDateLayout, arguments.StartDate, biztime.GetBizLocation())
		parsed = parsed.UTC()
		startDate = &parsed
	}
	if arguments.EndDate != "" {
		parsed, _ := time.ParseInLocation(auditDateLayout, arguments.EndDate, biztime.GetBizLocation())
		parsed = parsed.AddDate(0, 0, 1).UTC()
		endDate = &parsed
	}
	return startDate, endDate
}

func mcpAuditRecords(records []models.AgentAuditRecord) []mcpAuditRecord {
	items := make([]mcpAuditRecord, 0, len(records))
	for _, record := range records {
		items = append(items, mcpAuditRecord{
			ID:            record.RecordID,
			CardID:        record.CardID,
			AppID:         record.AppID,
			AgentID:       record.AgentID,
			AgentName:     record.AgentName,
			ProductName:   record.ProductName,
			SupplyOrderID: record.SupplyOrderID,
			SupplyOrder:   record.SupplyOrder,
			FetchTime:     record.FetchTime,
			UseTime:       record.UseTime,
			UseUser:       record.UseUser,
			Status:        record.Status,
		})
	}
	return items
}
