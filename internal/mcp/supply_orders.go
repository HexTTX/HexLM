/******************************************************************************
 *  File: internal/mcp/supply_orders.go
 *  Description: MCP tools for supply orders, providing listSupplyOrdersArguments and related types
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
	ErrToolListSupplyOrdersInvalidArguments = errors.New("MCP list_supply_orders requires valid optional filters and pagination")
	ErrToolListSupplyOrdersUnavailable      = errors.New("MCP list_supply_orders is temporarily unavailable")
	ErrToolAgentSupplyOrderFilterForbidden  = errors.New("MCP agent credentials cannot filter supply orders by agent_id")
)

type listSupplyOrdersArguments struct {
	AppID    string
	AgentID  string
	Status   string
	Keyword  string
	Page     int
	PageSize int
}

type listSupplyOrdersResult struct {
	Total int64                   `json:"total"`
	Items []mcpSupplyOrderSummary `json:"items"`
}

// mcpSupplyOrderSummary excludes card payloads, notes, agent and administrator
// identifiers, and frozen fulfillment details that are unnecessary for order
// tracking through MCP.
type mcpSupplyOrderSummary struct {
	OrderNo        string     `json:"order_no"`
	AppID          string     `json:"app_id"`
	ProductID      string     `json:"product_id"`
	ProductName    string     `json:"product_name"`
	ProductType    string     `json:"product_type"`
	Quantity       int        `json:"quantity"`
	UnitPrice      float64    `json:"unit_price"`
	TotalPrice     float64    `json:"total_price"`
	Status         string     `json:"status"`
	SnapshotStatus string     `json:"snapshot_status"`
	CreatedAt      time.Time  `json:"created_at"`
	CompletedAt    *time.Time `json:"completed_at"`
}

var mcpAdminSupplyOrderService = func() *services.AdminSupplyOrderService {
	return services.DefaultProvider().AdminSupplyOrder()
}

func listSupplyOrdersHandler(_ context.Context, invocation ToolInvocation, request *mcpgo.CallToolRequest) (*mcpgo.CallToolResult, error) {
	arguments, err := parseListSupplyOrdersArguments(request)
	if err != nil {
		return toolErrorResult(err), nil
	}

	var result listSupplyOrdersResult
	if invocation.Principal.Role == models.UserRoleAgent {
		result, err = listAgentSupplyOrders(invocation, arguments)
	} else {
		result, err = listAdminSupplyOrders(invocation, arguments)
	}
	if err != nil {
		if errors.Is(err, ErrToolAppNotAuthorized) || errors.Is(err, ErrToolAgentSupplyOrderFilterForbidden) {
			return toolErrorResult(err), nil
		}
		kit.Logger.Error("MCP 获取供货订单列表失败", zap.String("role", invocation.Principal.Role), zap.String("app_id", arguments.AppID), zap.Error(err))
		return toolErrorResult(ErrToolListSupplyOrdersUnavailable), nil
	}

	payload, err := json.Marshal(result)
	if err != nil {
		kit.Logger.Error("MCP 序列化供货订单列表失败", zap.String("role", invocation.Principal.Role), zap.String("app_id", arguments.AppID), zap.Error(err))
		return toolErrorResult(ErrToolListSupplyOrdersUnavailable), nil
	}
	return &mcpgo.CallToolResult{
		Content: []mcpgo.Content{&mcpgo.TextContent{Text: string(payload)}},
	}, nil
}

func listAgentSupplyOrders(invocation ToolInvocation, arguments listSupplyOrdersArguments) (listSupplyOrdersResult, error) {
	if arguments.AgentID != "" {
		return listSupplyOrdersResult{}, ErrToolAgentSupplyOrderFilterForbidden
	}

	agent, err := agentFromInvocation(invocation)
	if err != nil {
		return listSupplyOrdersResult{}, err
	}
	apps, err := mcpAgentPortalService().ListAuthorizedApps(agent)
	if err != nil {
		return listSupplyOrdersResult{}, err
	}
	appIDs := agentDashboardAppIDs(apps)
	if arguments.AppID != "" {
		if !containsAppID(appIDs, arguments.AppID) {
			return listSupplyOrdersResult{}, ErrToolAppNotAuthorized
		}
		appIDs = []string{arguments.AppID}
	}

	orders, err := mcpAgentPortalOrderService().ListSupplyOrders(agent.UserID, agent.AgentID, appIDs, services.AgentPortalSupplyOrderFilters{
		Status:  arguments.Status,
		Keyword: arguments.Keyword,
	}, arguments.Page, arguments.PageSize)
	if err != nil {
		return listSupplyOrdersResult{}, err
	}
	return listSupplyOrdersResult{Total: orders.Total, Items: mcpSupplyOrderSummaries(orders.Items)}, nil
}

func listAdminSupplyOrders(invocation ToolInvocation, arguments listSupplyOrdersArguments) (listSupplyOrdersResult, error) {
	service := mcpAdminSupplyOrderService()
	if arguments.AppID != "" {
		appIDs, err := service.ListOwnerAppIDs(invocation.Principal.UserID)
		if err != nil {
			return listSupplyOrdersResult{}, err
		}
		if !containsAppID(appIDs, arguments.AppID) {
			return listSupplyOrdersResult{}, ErrToolAppNotAuthorized
		}
	}

	orders, err := service.ListSupplyOrders(invocation.Principal.UserID, services.AdminSupplyOrderFilters{
		AppID:   arguments.AppID,
		AgentID: arguments.AgentID,
		Status:  arguments.Status,
		Keyword: arguments.Keyword,
	}, arguments.Page, arguments.PageSize)
	if err != nil {
		return listSupplyOrdersResult{}, err
	}
	return listSupplyOrdersResult{Total: orders.Total, Items: mcpSupplyOrderSummaries(orders.Items)}, nil
}

func parseListSupplyOrdersArguments(request *mcpgo.CallToolRequest) (listSupplyOrdersArguments, error) {
	arguments := listSupplyOrdersArguments{Page: 1, PageSize: defaultMCPListUsersPageSize}
	raw, err := parseMCPRawArguments(request)
	if err != nil {
		return listSupplyOrdersArguments{}, ErrToolListSupplyOrdersInvalidArguments
	}
	if raw == nil {
		return arguments, nil
	}
	if !hasOnlyMCPArguments(raw, "app_id", "agent_id", "status", "keyword", "page", "page_size") {
		return listSupplyOrdersArguments{}, ErrToolListSupplyOrdersInvalidArguments
	}

	if !decodeMCPOptionalString(raw, "app_id", &arguments.AppID) ||
		!decodeMCPOptionalString(raw, "agent_id", &arguments.AgentID) ||
		!decodeMCPOptionalString(raw, "status", &arguments.Status) ||
		!decodeMCPOptionalString(raw, "keyword", &arguments.Keyword) ||
		!decodeMCPOptionalInt(raw, "page", &arguments.Page) ||
		!decodeMCPOptionalInt(raw, "page_size", &arguments.PageSize) {
		return listSupplyOrdersArguments{}, ErrToolListSupplyOrdersInvalidArguments
	}

	arguments.AppID = strings.TrimSpace(arguments.AppID)
	arguments.AgentID = strings.TrimSpace(arguments.AgentID)
	arguments.Status = strings.TrimSpace(arguments.Status)
	arguments.Keyword = strings.TrimSpace(arguments.Keyword)
	if utf8.RuneCountInString(arguments.AppID) > 36 ||
		utf8.RuneCountInString(arguments.AgentID) > 36 ||
		utf8.RuneCountInString(arguments.Keyword) > maxMCPProductKeywordRunes ||
		arguments.Page < 1 || arguments.Page > maxMCPListUsersPage ||
		arguments.PageSize < 1 || arguments.PageSize > maxMCPListUsersPageSize ||
		!isMCPListSupplyOrderStatus(arguments.Status) {
		return listSupplyOrdersArguments{}, ErrToolListSupplyOrdersInvalidArguments
	}
	return arguments, nil
}

func isMCPListSupplyOrderStatus(status string) bool {
	switch status {
	case "", "all", models.SupplyOrderStatusPending, models.SupplyOrderStatusProcessing, models.SupplyOrderStatusCompleted, models.SupplyOrderStatusFailed:
		return true
	default:
		return false
	}
}

func mcpSupplyOrderSummaries(orders []models.SupplyOrder) []mcpSupplyOrderSummary {
	items := make([]mcpSupplyOrderSummary, 0, len(orders))
	for _, order := range orders {
		items = append(items, mcpSupplyOrderSummary{
			OrderNo:        order.OrderNo,
			AppID:          order.AppID,
			ProductID:      order.ProductID,
			ProductName:    order.ProductName,
			ProductType:    order.ProductType,
			Quantity:       order.Quantity,
			UnitPrice:      order.UnitPrice,
			TotalPrice:     order.TotalPrice,
			Status:         order.Status,
			SnapshotStatus: order.SnapshotStatus,
			CreatedAt:      order.CreatedAt,
			CompletedAt:    order.CompletedAt,
		})
	}
	return items
}
