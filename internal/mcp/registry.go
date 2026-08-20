package mcp

import (
	"context"
	"encoding/json"
	"errors"
	"strings"

	"hexlm/database/models"
	"hexlm/internal/kit"

	mcpgo "github.com/modelcontextprotocol/go-sdk/mcp"
)

type ToolRole string

const (
	ToolRoleAdmin ToolRole = "admin"
	ToolRoleAgent ToolRole = "agent"
	ToolRoleBoth  ToolRole = "both"
)

type ToolScope string

const (
	ToolScopeGlobal     ToolScope = "global"
	ToolScopeAgentApp   ToolScope = "agent_app"
	ToolScopeRoleScoped ToolScope = "role_scoped"
)

type ToolSeverity string

const (
	ToolSeverityRead        ToolSeverity = "read"
	ToolSeverityLowRisk     ToolSeverity = "low_risk"
	ToolSeverityDestructive ToolSeverity = "destructive"
)

var (
	ErrToolNotAuthorized        = errors.New("MCP tool is not authorized for this principal")
	ErrToolAgentScopeRequired   = errors.New("MCP tool requires an authenticated agent scope")
	ErrToolConfirmationRequired = errors.New("MCP destructive tool requires confirm:true")
	ErrToolConfirmationReason   = errors.New("MCP destructive tool requires a non-empty reason")
	ErrToolRateLimitConfig      = errors.New("MCP tool rate limit configuration is missing")
	ErrToolRateLimitUnavailable = errors.New("MCP tool rate limiter is unavailable")
	ErrToolRateLimited          = errors.New("MCP tool request rate limited")
)

// ToolInvocation is the server-side context passed to MCP business handlers.
// AgentScope is populated only from the authenticated token owner, never from
// an MCP argument, so handlers can require an authorized application before
// querying or mutating scoped records.
type ToolInvocation struct {
	Principal  Principal
	AgentScope *AgentScope
}

// ToolHandler is the business handler contract used by later MCP tool
// implementations. It receives only the server-derived invocation, so agent
// scope cannot be sourced from caller-controlled arguments.
type ToolHandler func(context.Context, ToolInvocation, *mcpgo.CallToolRequest) (*mcpgo.CallToolResult, error)

// ToolDefinition describes the security-relevant properties of one MCP tool.
// The catalog is the single discovery and dispatch policy source; REST route
// paths are not exposed to MCP clients.
type ToolDefinition struct {
	Name         string
	Description  string
	InputSchema  map[string]any
	Handler      ToolHandler
	Role         ToolRole
	Scope        ToolScope
	Severity     ToolSeverity
	RateLimitKey string
}

// AvailableTools returns a copy of every catalog entry available to the
// current principal. read_only credentials never discover write tools.
func AvailableTools(principal Principal) []ToolDefinition {
	available := make([]ToolDefinition, 0, len(toolRegistry))
	for _, definition := range toolRegistry {
		if definition.allows(principal) {
			available = append(available, definition)
		}
	}
	return available
}

// AddAvailableTools attaches only the current principal's discoverable tools
// to the short-lived stateless MCP server for this request.
func AddAvailableTools(server *mcpgo.Server, principal Principal) {
	for _, definition := range AvailableTools(principal) {
		definition := definition
		server.AddTool(&mcpgo.Tool{
			Name:        definition.Name,
			Description: definition.Description,
			InputSchema: definition.InputSchema,
		}, func(ctx context.Context, request *mcpgo.CallToolRequest) (*mcpgo.CallToolResult, error) {
			return definition.call(ctx, principal, request)
		})
	}
}

func (definition ToolDefinition) allows(principal Principal) bool {
	if !definition.allowsRole(principal.Role) {
		return false
	}
	if definition.Severity != ToolSeverityRead && principal.PermissionLevel != models.MCPTokenPermissionOperations {
		return false
	}
	return true
}

func (definition ToolDefinition) allowsRole(role string) bool {
	switch definition.Role {
	case ToolRoleAdmin:
		return models.IsLoginCapableAdminRole(role)
	case ToolRoleAgent:
		return role == models.UserRoleAgent
	case ToolRoleBoth:
		return models.IsLoginCapableAdminRole(role) || role == models.UserRoleAgent
	default:
		return false
	}
}

func (definition ToolDefinition) call(ctx context.Context, principal Principal, request *mcpgo.CallToolRequest) (*mcpgo.CallToolResult, error) {
	invocation, err := definition.authorizeInvocation(ctx, principal, request)
	if err != nil {
		recordMCPToolCall(ctx, definition, principal, request, false, err)
		return toolErrorResult(err), nil
	}
	if definition.Handler != nil {
		result, handlerErr := definition.Handler(ctx, invocation, request)
		if handlerErr != nil {
			recordMCPToolCall(ctx, definition, principal, request, false, handlerErr)
			return result, handlerErr
		}
		if result == nil {
			err := errors.New("MCP tool handler returned no result")
			recordMCPToolCall(ctx, definition, principal, request, false, err)
			return toolErrorResult(err), nil
		}
		if result.IsError {
			recordMCPToolCall(ctx, definition, principal, request, false, errors.New("MCP tool handler returned an error result"))
			return result, nil
		}
		recordMCPToolCall(ctx, definition, principal, request, true, nil)
		return result, nil
	}
	err = errors.New("MCP tool handler is unavailable")
	recordMCPToolCall(ctx, definition, principal, request, false, err)
	return &mcpgo.CallToolResult{
		Content: []mcpgo.Content{&mcpgo.TextContent{Text: "该 MCP 工具正在准备中，暂不可调用"}},
		IsError: true,
	}, nil
}

func (definition ToolDefinition) authorizeInvocation(ctx context.Context, principal Principal, request *mcpgo.CallToolRequest) (ToolInvocation, error) {
	if !definition.allows(principal) {
		return ToolInvocation{}, ErrToolNotAuthorized
	}

	invocation := ToolInvocation{Principal: principal}
	if principal.Role == models.UserRoleAgent && definition.Scope != ToolScopeGlobal {
		agentScope, ok := AgentScopeFromPrincipal(principal)
		if !ok {
			return ToolInvocation{}, ErrToolAgentScopeRequired
		}
		invocation.AgentScope = &agentScope
	}

	if definition.Severity == ToolSeverityDestructive {
		if err := requireToolConfirmation(request); err != nil {
			return ToolInvocation{}, err
		}
	}

	if principal.Role == models.UserRoleAgent && definition.Severity != ToolSeverityRead {
		if err := allowAgentWriteTool(ctx, principal, definition.RateLimitKey); err != nil {
			return ToolInvocation{}, err
		}
	}
	return invocation, nil
}

func requireToolConfirmation(request *mcpgo.CallToolRequest) error {
	if request == nil || request.Params == nil {
		return ErrToolConfirmationRequired
	}

	var arguments struct {
		Confirm bool   `json:"confirm"`
		Reason  string `json:"reason"`
	}
	if err := json.Unmarshal(request.Params.Arguments, &arguments); err != nil || !arguments.Confirm {
		return ErrToolConfirmationRequired
	}
	if strings.TrimSpace(arguments.Reason) == "" {
		return ErrToolConfirmationReason
	}
	return nil
}

func toolErrorResult(err error) *mcpgo.CallToolResult {
	return &mcpgo.CallToolResult{
		Content: []mcpgo.Content{&mcpgo.TextContent{Text: err.Error()}},
		IsError: true,
	}
}

var allowMCPAgentWrite = func(ctx context.Context, clientIP string, limit kit.AgentWriteRateLimit) (bool, error) {
	if kit.GlobalRateLimiter == nil {
		return false, ErrToolRateLimitUnavailable
	}
	return kit.GlobalRateLimiter.AllowWithLimit(ctx, clientIP, limit.Interval, limit.Burst)
}

func allowAgentWriteTool(ctx context.Context, principal Principal, rateLimitKey string) error {
	limit, ok := kit.AgentWriteRateLimitFor(rateLimitKey)
	if !ok {
		return ErrToolRateLimitConfig
	}
	clientIP, ok := ClientIPFromContext(ctx)
	if !ok {
		return ErrToolRateLimitUnavailable
	}
	allowed, err := allowMCPAgentWrite(ctx, clientIP, limit)
	if err != nil {
		return ErrToolRateLimitUnavailable
	}
	if !allowed {
		return ErrToolRateLimited
	}
	return nil
}

var toolRegistry = []ToolDefinition{
	dashboardStatsTool(),
	listUsersTool(),
	getUserTool(),
	searchUsersTool(),
	listCardsTool(),
	queryCardTool(),
	cardStatsTool(),
	listSupplyOrdersTool(),
	salesStatsTool(),
	balanceRecordsTool(),
	auditRecordsTool(),
	readTool("system_status", "获取系统状态", ToolRoleBoth, ToolScopeRoleScoped),
	agentDashboardStatsTool(),
	listProductsTool(),
	productStatsTool(),
	supplyOrderStatsTool(),
	salesRecordsTool(),
	balanceStatsTool(),
	listAppsTool(),
	writeTool("create_card", "创建单张卡密", ToolRoleBoth, ToolScopeRoleScoped, "agent.card.create"),
	writeTool("create_card_batch", "批量创建卡密", ToolRoleAdmin, ToolScopeGlobal, "card.batch_create"),
	writeTool("batch_create_cards", "批量创建卡密", ToolRoleAgent, ToolScopeAgentApp, "agent.card.batch_create"),
	writeTool("create_user", "创建授权用户", ToolRoleBoth, ToolScopeRoleScoped, "agent.user.create"),
	writeTool("batch_create_users", "批量创建授权用户", ToolRoleBoth, ToolScopeRoleScoped, "agent.user.batch_update"),
	writeTool("grant_trial", "发放试用授权", ToolRoleAdmin, ToolScopeGlobal, "user.grant_trial"),
	writeTool("update_user", "更新授权用户", ToolRoleAgent, ToolScopeAgentApp, "agent.user.update"),
	writeTool("delete_user", "删除授权用户", ToolRoleAgent, ToolScopeAgentApp, "agent.user.delete"),
	writeTool("unbind_device", "解绑授权设备", ToolRoleAgent, ToolScopeAgentApp, "agent.user.unbind"),
	writeTool("reset_password", "重置授权用户密码", ToolRoleAgent, ToolScopeAgentApp, "agent.user.reset_password"),
	writeTool("generate_reset_code", "生成授权用户重置代码", ToolRoleAgent, ToolScopeAgentApp, "agent.user.generate_reset_code"),
	writeTool("update_card_status", "更新卡密状态", ToolRoleAgent, ToolScopeAgentApp, "agent.card.update_status"),
	writeTool("delete_card", "删除卡密", ToolRoleAgent, ToolScopeAgentApp, "agent.card.delete"),
	writeTool("create_supply_order", "创建供货订单", ToolRoleAgent, ToolScopeAgentApp, "agent.supply_order.create"),
	destructiveTool("reconcile_payment", "执行支付订单对账", ToolRoleAdmin, ToolScopeGlobal, "payment.reconcile"),
}

func readTool(name, description string, role ToolRole, scope ToolScope) ToolDefinition {
	return ToolDefinition{
		Name:        name,
		Description: description,
		InputSchema: emptyObjectSchema(),
		Role:        role,
		Scope:       scope,
		Severity:    ToolSeverityRead,
	}
}

func dashboardStatsTool() ToolDefinition {
	return ToolDefinition{
		Name:        "dashboard_stats",
		Description: "获取运营仪表盘统计",
		InputSchema: strictEmptyObjectSchema(),
		Handler:     dashboardStatsHandler,
		Role:        ToolRoleAdmin,
		Scope:       ToolScopeGlobal,
		Severity:    ToolSeverityRead,
	}
}

func listAppsTool() ToolDefinition {
	return ToolDefinition{
		Name:        "list_apps",
		Description: "列出已授权应用",
		InputSchema: strictEmptyObjectSchema(),
		Handler:     listAppsHandler,
		Role:        ToolRoleAgent,
		Scope:       ToolScopeAgentApp,
		Severity:    ToolSeverityRead,
	}
}

func listProductsTool() ToolDefinition {
	return ToolDefinition{
		Name:        "list_products",
		Description: "列出商品",
		InputSchema: map[string]any{
			"type":                 "object",
			"additionalProperties": false,
			"required":             []string{"app_id"},
			"properties": map[string]any{
				"app_id":  map[string]any{"type": "string", "minLength": 1, "maxLength": 36},
				"keyword": map[string]any{"type": "string", "maxLength": maxMCPProductKeywordRunes},
			},
		},
		Handler:  listProductsHandler,
		Role:     ToolRoleAgent,
		Scope:    ToolScopeAgentApp,
		Severity: ToolSeverityRead,
	}
}

func productStatsTool() ToolDefinition {
	return ToolDefinition{
		Name:        "product_stats",
		Description: "获取商品统计",
		InputSchema: map[string]any{
			"type":                 "object",
			"additionalProperties": false,
			"required":             []string{"app_id"},
			"properties": map[string]any{
				"app_id": map[string]any{"type": "string", "minLength": 1, "maxLength": 36},
			},
		},
		Handler:  productStatsHandler,
		Role:     ToolRoleAgent,
		Scope:    ToolScopeAgentApp,
		Severity: ToolSeverityRead,
	}
}

func supplyOrderStatsTool() ToolDefinition {
	return ToolDefinition{
		Name:        "supply_order_stats",
		Description: "获取供货订单统计",
		InputSchema: map[string]any{
			"type":                 "object",
			"additionalProperties": false,
			"properties": map[string]any{
				"app_id": map[string]any{"type": "string", "minLength": 1, "maxLength": 36},
			},
		},
		Handler:  supplyOrderStatsHandler,
		Role:     ToolRoleAgent,
		Scope:    ToolScopeAgentApp,
		Severity: ToolSeverityRead,
	}
}

func salesRecordsTool() ToolDefinition {
	return ToolDefinition{
		Name:        "sales_records",
		Description: "列出销售流水",
		InputSchema: map[string]any{
			"type":                 "object",
			"additionalProperties": false,
			"properties": map[string]any{
				"app_id": map[string]any{"type": "string", "maxLength": 36},
				"status": map[string]any{"type": "string", "enum": []string{
					"all",
					models.SupplyOrderStatusPending,
					models.SupplyOrderStatusProcessing,
					models.SupplyOrderStatusCompleted,
					models.SupplyOrderStatusFailed,
				}},
				"keyword":    map[string]any{"type": "string", "maxLength": maxMCPProductKeywordRunes},
				"start_date": map[string]any{"type": "string", "maxLength": 10},
				"end_date":   map[string]any{"type": "string", "maxLength": 10},
				"page":       map[string]any{"type": "integer", "minimum": 1, "maximum": maxMCPListUsersPage},
				"page_size":  map[string]any{"type": "integer", "minimum": 1, "maximum": maxMCPListUsersPageSize},
			},
		},
		Handler:  salesRecordsHandler,
		Role:     ToolRoleAgent,
		Scope:    ToolScopeAgentApp,
		Severity: ToolSeverityRead,
	}
}

func agentDashboardStatsTool() ToolDefinition {
	return ToolDefinition{
		Name:        "agent_dashboard_stats",
		Description: "获取代理商仪表盘统计",
		InputSchema: strictEmptyObjectSchema(),
		Handler:     agentDashboardStatsHandler,
		Role:        ToolRoleAgent,
		Scope:       ToolScopeAgentApp,
		Severity:    ToolSeverityRead,
	}
}

func balanceStatsTool() ToolDefinition {
	return ToolDefinition{
		Name:        "balance_stats",
		Description: "获取余额统计",
		InputSchema: strictEmptyObjectSchema(),
		Handler:     balanceStatsHandler,
		Role:        ToolRoleAgent,
		Scope:       ToolScopeAgentApp,
		Severity:    ToolSeverityRead,
	}
}

func listUsersTool() ToolDefinition {
	return ToolDefinition{
		Name:        "list_users",
		Description: "列出授权用户",
		InputSchema: map[string]any{
			"type":                 "object",
			"additionalProperties": false,
			"properties": map[string]any{
				"app_id":    map[string]any{"type": "string", "maxLength": 36},
				"status":    map[string]any{"type": "string", "enum": []string{"all", models.UserStatusActive, models.UserStatusExpired, models.UserStatusBanned, models.UserStatusFrozen, models.UserStatusHidden}},
				"keyword":   map[string]any{"type": "string", "maxLength": maxMCPProductKeywordRunes},
				"page":      map[string]any{"type": "integer", "minimum": 1, "maximum": maxMCPListUsersPage},
				"page_size": map[string]any{"type": "integer", "minimum": 1, "maximum": maxMCPListUsersPageSize},
			},
		},
		Handler:  listUsersHandler,
		Role:     ToolRoleBoth,
		Scope:    ToolScopeRoleScoped,
		Severity: ToolSeverityRead,
	}
}

func getUserTool() ToolDefinition {
	return ToolDefinition{
		Name:        "get_user",
		Description: "获取授权用户详情",
		InputSchema: map[string]any{
			"type":                 "object",
			"additionalProperties": false,
			"required":             []string{"user_id"},
			"properties": map[string]any{
				"user_id": map[string]any{"type": "string", "minLength": 1, "maxLength": 36},
			},
		},
		Handler:  getUserHandler,
		Role:     ToolRoleBoth,
		Scope:    ToolScopeRoleScoped,
		Severity: ToolSeverityRead,
	}
}

func searchUsersTool() ToolDefinition {
	return ToolDefinition{
		Name:        "search_user",
		Description: "搜索授权用户",
		InputSchema: map[string]any{
			"type":                 "object",
			"additionalProperties": false,
			"required":             []string{"keyword"},
			"properties": map[string]any{
				"app_id":    map[string]any{"type": "string", "maxLength": 36},
				"keyword":   map[string]any{"type": "string", "minLength": 1, "maxLength": maxMCPProductKeywordRunes},
				"page":      map[string]any{"type": "integer", "minimum": 1, "maximum": maxMCPListUsersPage},
				"page_size": map[string]any{"type": "integer", "minimum": 1, "maximum": maxMCPListUsersPageSize},
			},
		},
		Handler:  searchUsersHandler,
		Role:     ToolRoleBoth,
		Scope:    ToolScopeRoleScoped,
		Severity: ToolSeverityRead,
	}
}

func listCardsTool() ToolDefinition {
	return ToolDefinition{
		Name:        "list_cards",
		Description: "列出卡密",
		InputSchema: map[string]any{
			"type":                 "object",
			"additionalProperties": false,
			"required":             []string{"app_id"},
			"properties": map[string]any{
				"app_id":    map[string]any{"type": "string", "minLength": 1, "maxLength": 36},
				"status":    map[string]any{"type": "string", "enum": []string{"all", models.CardStatusUnused, models.CardStatusBound, models.CardStatusRecharged, models.CardStatusExpired, models.CardStatusDisabled}},
				"type":      map[string]any{"type": "string", "maxLength": 32},
				"batch_no":  map[string]any{"type": "string", "maxLength": 32},
				"page":      map[string]any{"type": "integer", "minimum": 1, "maximum": maxMCPListUsersPage},
				"page_size": map[string]any{"type": "integer", "minimum": 1, "maximum": maxMCPListUsersPageSize},
			},
		},
		Handler:  listCardsHandler,
		Role:     ToolRoleBoth,
		Scope:    ToolScopeRoleScoped,
		Severity: ToolSeverityRead,
	}
}

func queryCardTool() ToolDefinition {
	return ToolDefinition{
		Name:        "query_card",
		Description: "查询卡密状态",
		InputSchema: map[string]any{
			"type":                 "object",
			"additionalProperties": false,
			"required":             []string{"app_id", "card_id"},
			"properties": map[string]any{
				"app_id":  map[string]any{"type": "string", "minLength": 1, "maxLength": 36},
				"card_id": map[string]any{"type": "string", "minLength": 1, "maxLength": 36},
			},
		},
		Handler:  queryCardHandler,
		Role:     ToolRoleBoth,
		Scope:    ToolScopeRoleScoped,
		Severity: ToolSeverityRead,
	}
}

func cardStatsTool() ToolDefinition {
	return ToolDefinition{
		Name:        "card_stats",
		Description: "获取卡密统计",
		InputSchema: map[string]any{
			"type":                 "object",
			"additionalProperties": false,
			"properties": map[string]any{
				"app_id": map[string]any{"type": "string", "maxLength": 36},
			},
		},
		Handler:  cardStatsHandler,
		Role:     ToolRoleBoth,
		Scope:    ToolScopeRoleScoped,
		Severity: ToolSeverityRead,
	}
}

func listSupplyOrdersTool() ToolDefinition {
	return ToolDefinition{
		Name:        "list_supply_orders",
		Description: "列出供货订单",
		InputSchema: map[string]any{
			"type":                 "object",
			"additionalProperties": false,
			"properties": map[string]any{
				"app_id":   map[string]any{"type": "string", "maxLength": 36},
				"agent_id": map[string]any{"type": "string", "maxLength": 36},
				"status": map[string]any{"type": "string", "enum": []string{
					"all",
					models.SupplyOrderStatusPending,
					models.SupplyOrderStatusProcessing,
					models.SupplyOrderStatusCompleted,
					models.SupplyOrderStatusFailed,
				}},
				"keyword":   map[string]any{"type": "string", "maxLength": maxMCPProductKeywordRunes},
				"page":      map[string]any{"type": "integer", "minimum": 1, "maximum": maxMCPListUsersPage},
				"page_size": map[string]any{"type": "integer", "minimum": 1, "maximum": maxMCPListUsersPageSize},
			},
		},
		Handler:  listSupplyOrdersHandler,
		Role:     ToolRoleBoth,
		Scope:    ToolScopeRoleScoped,
		Severity: ToolSeverityRead,
	}
}

func salesStatsTool() ToolDefinition {
	return ToolDefinition{
		Name:        "sales_stats",
		Description: "获取销售统计",
		InputSchema: map[string]any{
			"type":                 "object",
			"additionalProperties": false,
			"properties": map[string]any{
				"app_id": map[string]any{"type": "string", "maxLength": 36},
			},
		},
		Handler:  salesStatsHandler,
		Role:     ToolRoleBoth,
		Scope:    ToolScopeRoleScoped,
		Severity: ToolSeverityRead,
	}
}

func balanceRecordsTool() ToolDefinition {
	return ToolDefinition{
		Name:        "balance_records",
		Description: "列出余额流水",
		InputSchema: map[string]any{
			"type":                 "object",
			"additionalProperties": false,
			"properties": map[string]any{
				"app_id":          map[string]any{"type": "string", "maxLength": 36},
				"license_user_id": map[string]any{"type": "string", "maxLength": 36},
				"type": map[string]any{"type": "string", "enum": []string{
					"all",
					"expense",
					models.BalanceLogTypeRecharge,
					models.BalanceLogTypeConsume,
					models.BalanceLogTypeDeduct,
					models.BalanceLogTypeCompensate,
					models.BalanceLogTypeExpire,
					models.BalanceLogTypeAdmin,
				}},
				"keyword":    map[string]any{"type": "string", "maxLength": maxMCPProductKeywordRunes},
				"start_date": map[string]any{"type": "string", "maxLength": 10},
				"end_date":   map[string]any{"type": "string", "maxLength": 10},
				"page":       map[string]any{"type": "integer", "minimum": 1, "maximum": maxMCPListUsersPage},
				"page_size":  map[string]any{"type": "integer", "minimum": 1, "maximum": maxMCPListUsersPageSize},
			},
		},
		Handler:  balanceRecordsHandler,
		Role:     ToolRoleBoth,
		Scope:    ToolScopeRoleScoped,
		Severity: ToolSeverityRead,
	}
}

func auditRecordsTool() ToolDefinition {
	return ToolDefinition{
		Name:        "audit_records",
		Description: "列出代理提卡审计记录",
		InputSchema: map[string]any{
			"type":                 "object",
			"additionalProperties": false,
			"properties": map[string]any{
				"app_id":   map[string]any{"type": "string", "maxLength": 36},
				"agent_id": map[string]any{"type": "string", "maxLength": 36},
				"status": map[string]any{"type": "string", "enum": []string{
					"all",
					models.AuditRecordStatusUnused,
					models.AuditRecordStatusUsed,
					models.AuditRecordStatusExpired,
				}},
				"keyword":    map[string]any{"type": "string", "maxLength": maxMCPProductKeywordRunes},
				"start_date": map[string]any{"type": "string", "maxLength": 10},
				"end_date":   map[string]any{"type": "string", "maxLength": 10},
				"page":       map[string]any{"type": "integer", "minimum": 1, "maximum": maxMCPListUsersPage},
				"page_size":  map[string]any{"type": "integer", "minimum": 1, "maximum": maxMCPListUsersPageSize},
			},
		},
		Handler:  auditRecordsHandler,
		Role:     ToolRoleBoth,
		Scope:    ToolScopeRoleScoped,
		Severity: ToolSeverityRead,
	}
}

func writeTool(name, description string, role ToolRole, scope ToolScope, rateLimitKey string) ToolDefinition {
	return ToolDefinition{
		Name:         name,
		Description:  description,
		InputSchema:  emptyObjectSchema(),
		Role:         role,
		Scope:        scope,
		Severity:     ToolSeverityLowRisk,
		RateLimitKey: strings.TrimSpace(rateLimitKey),
	}
}

func destructiveTool(name, description string, role ToolRole, scope ToolScope, rateLimitKey string) ToolDefinition {
	return ToolDefinition{
		Name:         name,
		Description:  description,
		InputSchema:  confirmationObjectSchema(),
		Role:         role,
		Scope:        scope,
		Severity:     ToolSeverityDestructive,
		RateLimitKey: strings.TrimSpace(rateLimitKey),
	}
}

func emptyObjectSchema() map[string]any {
	return map[string]any{
		"type":                 "object",
		"additionalProperties": true,
	}
}

func strictEmptyObjectSchema() map[string]any {
	return map[string]any{
		"type":                 "object",
		"additionalProperties": false,
	}
}

func confirmationObjectSchema() map[string]any {
	schema := emptyObjectSchema()
	schema["properties"] = map[string]any{
		"confirm": map[string]any{"type": "boolean"},
		"reason":  map[string]any{"type": "string", "minLength": 1},
	}
	return schema
}
