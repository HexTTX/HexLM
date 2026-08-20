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
	"gorm.io/gorm"
)

var (
	ErrToolListCardsInvalidArguments = errors.New("MCP list_cards requires a valid app_id, optional filters, and pagination")
	ErrToolListCardsUnavailable      = errors.New("MCP list_cards is temporarily unavailable")
	ErrToolQueryCardInvalidArguments = errors.New("MCP query_card requires valid app_id and card_id")
	ErrToolQueryCardUnavailable      = errors.New("MCP query_card is temporarily unavailable")
	ErrToolCardNotFound              = errors.New("MCP card was not found in the authorized scope")
	ErrToolCardStatsInvalidArguments = errors.New("MCP card_stats accepts only an optional valid app_id")
	ErrToolCardStatsUnavailable      = errors.New("MCP card_stats is temporarily unavailable")
)

type listCardsArguments struct {
	AppID    string
	Status   string
	Type     string
	BatchNo  string
	Page     int
	PageSize int
}

type listCardsResult struct {
	Total int64            `json:"total"`
	Items []mcpCardSummary `json:"items"`
}

type mcpCardStatsResult struct {
	Total     int64                        `json:"total"`
	Unused    int64                        `json:"unused"`
	Used      int64                        `json:"used,omitempty"`
	Bound     int64                        `json:"bound,omitempty"`
	Recharged int64                        `json:"recharged,omitempty"`
	Expired   int64                        `json:"expired"`
	Disabled  int64                        `json:"disabled,omitempty"`
	ByApp     []services.AgentCardAppCount `json:"by_app,omitempty"`
}

// mcpCardSummary deliberately omits card code, remarks, fulfillment source,
// and user identifiers because list operations do not require those values.
type mcpCardSummary struct {
	CardID            string     `json:"id"`
	AppID             string     `json:"app_id"`
	Type              string     `json:"type"`
	UsageType         string     `json:"usage_type"`
	TimeValue         int        `json:"time_value"`
	PointsValue       int        `json:"points_value"`
	IsPermanent       bool       `json:"is_permanent"`
	IsUnlimitedPoints bool       `json:"is_unlimited_points"`
	UnbindQuota       int        `json:"unbind_quota"`
	Status            string     `json:"status"`
	UsedAt            *time.Time `json:"used_at"`
	ExpiresAt         *time.Time `json:"expires_at"`
	BatchNo           string     `json:"batch_no"`
	CreatedAt         time.Time  `json:"created_at"`
	UpdatedAt         time.Time  `json:"updated_at"`
}

type mcpCardQueryResult struct {
	mcpCardSummary
	Code string `json:"code,omitempty"`
}

var mcpAdminCardService = func() *services.AdminCardService {
	return services.DefaultProvider().AdminCard()
}

var mcpAgentPortalCardService = func() *services.AgentPortalCardService {
	return services.DefaultProvider().AgentPortalCard()
}

func listCardsHandler(_ context.Context, invocation ToolInvocation, request *mcpgo.CallToolRequest) (*mcpgo.CallToolResult, error) {
	arguments, err := parseListCardsArguments(request)
	if err != nil {
		return toolErrorResult(err), nil
	}

	var result *services.AdminCardListResult
	if invocation.Principal.Role == models.UserRoleAgent {
		result, err = listAgentCards(invocation, arguments)
	} else {
		result, err = listAdminCards(invocation, arguments)
	}
	if err != nil {
		if errors.Is(err, ErrToolAppNotAuthorized) {
			return toolErrorResult(err), nil
		}
		kit.Logger.Error("MCP 获取卡密列表失败", zap.String("role", invocation.Principal.Role), zap.String("app_id", arguments.AppID), zap.Error(err))
		return toolErrorResult(ErrToolListCardsUnavailable), nil
	}

	payload, err := json.Marshal(listCardsResult{Total: result.Total, Items: mcpCardSummaries(result.Items)})
	if err != nil {
		kit.Logger.Error("MCP 序列化卡密列表失败", zap.String("role", invocation.Principal.Role), zap.String("app_id", arguments.AppID), zap.Error(err))
		return toolErrorResult(ErrToolListCardsUnavailable), nil
	}
	return &mcpgo.CallToolResult{
		Content: []mcpgo.Content{&mcpgo.TextContent{Text: string(payload)}},
	}, nil
}

func queryCardHandler(_ context.Context, invocation ToolInvocation, request *mcpgo.CallToolRequest) (*mcpgo.CallToolResult, error) {
	arguments, err := parseQueryCardArguments(request)
	if err != nil {
		return toolErrorResult(err), nil
	}
	if arguments.Reveal && !canRevealCardCode(invocation.Principal) {
		return toolErrorResult(ErrToolSensitiveRevealDenied), nil
	}

	var card *models.Card
	if invocation.Principal.Role == models.UserRoleAgent {
		card, err = queryAgentCard(invocation, arguments)
	} else {
		card, err = queryAdminCard(invocation, arguments)
	}
	if err != nil {
		if errors.Is(err, ErrToolAppNotAuthorized) || errors.Is(err, ErrToolCardNotFound) {
			return toolErrorResult(err), nil
		}
		kit.Logger.Error("MCP 查询卡密状态失败", zap.String("role", invocation.Principal.Role), zap.String("app_id", arguments.AppID), zap.String("card_id", arguments.CardID), zap.Error(err))
		return toolErrorResult(ErrToolQueryCardUnavailable), nil
	}

	result := mcpCardQueryResult{mcpCardSummary: mcpCardSummaryFor(*card)}
	if arguments.Reveal {
		result.Code = card.Code
	}
	payload, err := json.Marshal(result)
	if err != nil {
		kit.Logger.Error("MCP 序列化卡密状态失败", zap.String("role", invocation.Principal.Role), zap.String("app_id", arguments.AppID), zap.String("card_id", arguments.CardID), zap.Error(err))
		return toolErrorResult(ErrToolQueryCardUnavailable), nil
	}
	return &mcpgo.CallToolResult{
		Content: []mcpgo.Content{&mcpgo.TextContent{Text: string(payload)}},
	}, nil
}

func cardStatsHandler(_ context.Context, invocation ToolInvocation, request *mcpgo.CallToolRequest) (*mcpgo.CallToolResult, error) {
	appID, err := parseCardStatsArguments(request)
	if err != nil {
		return toolErrorResult(err), nil
	}

	var result mcpCardStatsResult
	if invocation.Principal.Role == models.UserRoleAgent {
		result, err = agentCardStats(invocation, appID)
	} else {
		result, err = adminCardStats(invocation, appID)
	}
	if err != nil {
		if errors.Is(err, ErrToolAppNotAuthorized) {
			return toolErrorResult(err), nil
		}
		kit.Logger.Error("MCP 获取卡密统计失败", zap.String("role", invocation.Principal.Role), zap.String("app_id", appID), zap.Error(err))
		return toolErrorResult(ErrToolCardStatsUnavailable), nil
	}

	payload, err := json.Marshal(result)
	if err != nil {
		kit.Logger.Error("MCP 序列化卡密统计失败", zap.String("role", invocation.Principal.Role), zap.String("app_id", appID), zap.Error(err))
		return toolErrorResult(ErrToolCardStatsUnavailable), nil
	}
	return &mcpgo.CallToolResult{
		Content: []mcpgo.Content{&mcpgo.TextContent{Text: string(payload)}},
	}, nil
}

func listAgentCards(invocation ToolInvocation, arguments listCardsArguments) (*services.AdminCardListResult, error) {
	agent, err := agentFromInvocation(invocation)
	if err != nil {
		return nil, err
	}
	if _, ok := mcpAgentPortalService().GetAuthorizedApp(agent, arguments.AppID); !ok {
		return nil, ErrToolAppNotAuthorized
	}
	return mcpAdminCardService().ListAgentCards(agent.AgentID, services.AgentCardFilters{
		AppID:       arguments.AppID,
		Status:      arguments.Status,
		Type:        arguments.Type,
		SupplyOrder: arguments.BatchNo,
	}, arguments.Page, arguments.PageSize)
}

func listAdminCards(invocation ToolInvocation, arguments listCardsArguments) (*services.AdminCardListResult, error) {
	service := mcpAdminCardService()
	appIDs, err := service.ListOwnerAppIDs(invocation.Principal.UserID)
	if err != nil {
		return nil, err
	}
	if !containsAppID(appIDs, arguments.AppID) {
		return nil, ErrToolAppNotAuthorized
	}
	return service.ListCards(services.AdminCardFilters{
		AppIDs:  []string{arguments.AppID},
		Status:  arguments.Status,
		Type:    arguments.Type,
		BatchNo: arguments.BatchNo,
	}, arguments.Page, arguments.PageSize)
}

type queryCardArguments struct {
	AppID  string
	CardID string
	Reveal bool
}

func canRevealCardCode(principal Principal) bool {
	return principal.OwnerType == models.MCPTokenOwnerTypeAdmin &&
		models.IsLoginCapableAdminRole(principal.Role) &&
		principal.PermissionLevel == models.MCPTokenPermissionOperations
}

func queryAgentCard(invocation ToolInvocation, arguments queryCardArguments) (*models.Card, error) {
	agent, err := agentFromInvocation(invocation)
	if err != nil {
		return nil, err
	}
	if _, ok := mcpAgentPortalService().GetAuthorizedApp(agent, arguments.AppID); !ok {
		return nil, ErrToolAppNotAuthorized
	}
	card, err := mcpAgentPortalCardService().GetCard(agent.AgentID, arguments.AppID, arguments.CardID)
	if err != nil {
		if errors.Is(err, services.ErrAgentPortalCardNotFound) || errors.Is(err, services.ErrAgentPortalCardForbidden) {
			return nil, ErrToolCardNotFound
		}
		return nil, err
	}
	return card, nil
}

func queryAdminCard(invocation ToolInvocation, arguments queryCardArguments) (*models.Card, error) {
	service := mcpAdminCardService()
	appIDs, err := service.ListOwnerAppIDs(invocation.Principal.UserID)
	if err != nil {
		return nil, err
	}
	if !containsAppID(appIDs, arguments.AppID) {
		return nil, ErrToolAppNotAuthorized
	}
	card, err := service.GetCardInApps(arguments.CardID, []string{arguments.AppID})
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrToolCardNotFound
		}
		return nil, err
	}
	return card, nil
}

func agentCardStats(invocation ToolInvocation, appID string) (mcpCardStatsResult, error) {
	agent, err := agentFromInvocation(invocation)
	if err != nil {
		return mcpCardStatsResult{}, err
	}
	apps, err := mcpAgentPortalService().ListAuthorizedApps(agent)
	if err != nil {
		return mcpCardStatsResult{}, err
	}
	appIDs := agentDashboardAppIDs(apps)
	if appID != "" {
		if !containsAppID(appIDs, appID) {
			return mcpCardStatsResult{}, ErrToolAppNotAuthorized
		}
		appIDs = []string{appID}
	}
	stats, err := mcpAdminCardService().GetAgentCardStatsForApps(agent.AgentID, appIDs)
	if err != nil {
		return mcpCardStatsResult{}, err
	}
	return mcpCardStatsResult{
		Total:     stats.Total,
		Unused:    stats.Unused,
		Bound:     stats.Bound,
		Recharged: stats.Recharged,
		Expired:   stats.Expired,
		Disabled:  stats.Disabled,
		ByApp:     stats.ByApp,
	}, nil
}

func adminCardStats(invocation ToolInvocation, appID string) (mcpCardStatsResult, error) {
	service := mcpAdminCardService()
	appIDs, err := service.ListOwnerAppIDs(invocation.Principal.UserID)
	if err != nil {
		return mcpCardStatsResult{}, err
	}
	if appID != "" {
		if !containsAppID(appIDs, appID) {
			return mcpCardStatsResult{}, ErrToolAppNotAuthorized
		}
		appIDs = []string{appID}
	}
	stats, err := service.GetCardStats(appIDs)
	if err != nil {
		return mcpCardStatsResult{}, err
	}
	return mcpCardStatsResult{
		Total:   stats.Total,
		Unused:  stats.Unused,
		Used:    stats.Used,
		Expired: stats.Expired,
	}, nil
}

func parseListCardsArguments(request *mcpgo.CallToolRequest) (listCardsArguments, error) {
	arguments := listCardsArguments{Page: 1, PageSize: defaultMCPListUsersPageSize}
	if request == nil || request.Params == nil || len(request.Params.Arguments) == 0 {
		return listCardsArguments{}, ErrToolListCardsInvalidArguments
	}

	var raw map[string]json.RawMessage
	if err := json.Unmarshal(request.Params.Arguments, &raw); err != nil || raw == nil {
		return listCardsArguments{}, ErrToolListCardsInvalidArguments
	}
	for key := range raw {
		switch key {
		case "app_id", "status", "type", "batch_no", "page", "page_size":
		default:
			return listCardsArguments{}, ErrToolListCardsInvalidArguments
		}
	}

	if value, ok := raw["app_id"]; !ok || isJSONNull(value) || json.Unmarshal(value, &arguments.AppID) != nil {
		return listCardsArguments{}, ErrToolListCardsInvalidArguments
	}
	if value, ok := raw["status"]; ok {
		if isJSONNull(value) || json.Unmarshal(value, &arguments.Status) != nil {
			return listCardsArguments{}, ErrToolListCardsInvalidArguments
		}
	}
	if value, ok := raw["type"]; ok {
		if isJSONNull(value) || json.Unmarshal(value, &arguments.Type) != nil {
			return listCardsArguments{}, ErrToolListCardsInvalidArguments
		}
	}
	if value, ok := raw["batch_no"]; ok {
		if isJSONNull(value) || json.Unmarshal(value, &arguments.BatchNo) != nil {
			return listCardsArguments{}, ErrToolListCardsInvalidArguments
		}
	}
	if value, ok := raw["page"]; ok {
		if isJSONNull(value) || json.Unmarshal(value, &arguments.Page) != nil {
			return listCardsArguments{}, ErrToolListCardsInvalidArguments
		}
	}
	if value, ok := raw["page_size"]; ok {
		if isJSONNull(value) || json.Unmarshal(value, &arguments.PageSize) != nil {
			return listCardsArguments{}, ErrToolListCardsInvalidArguments
		}
	}

	arguments.AppID = strings.TrimSpace(arguments.AppID)
	arguments.Status = strings.TrimSpace(arguments.Status)
	arguments.Type = strings.TrimSpace(arguments.Type)
	arguments.BatchNo = strings.TrimSpace(arguments.BatchNo)
	if arguments.AppID == "" ||
		utf8.RuneCountInString(arguments.AppID) > 36 ||
		utf8.RuneCountInString(arguments.Type) > 32 ||
		utf8.RuneCountInString(arguments.BatchNo) > 32 ||
		arguments.Page < 1 || arguments.Page > maxMCPListUsersPage ||
		arguments.PageSize < 1 || arguments.PageSize > maxMCPListUsersPageSize ||
		!isMCPListCardStatus(arguments.Status) {
		return listCardsArguments{}, ErrToolListCardsInvalidArguments
	}
	return arguments, nil
}

func parseQueryCardArguments(request *mcpgo.CallToolRequest) (queryCardArguments, error) {
	if request == nil || request.Params == nil || len(request.Params.Arguments) == 0 {
		return queryCardArguments{}, ErrToolQueryCardInvalidArguments
	}

	var raw map[string]json.RawMessage
	if err := json.Unmarshal(request.Params.Arguments, &raw); err != nil || raw == nil {
		return queryCardArguments{}, ErrToolQueryCardInvalidArguments
	}
	for key := range raw {
		switch key {
		case "app_id", "card_id", "reveal":
		default:
			return queryCardArguments{}, ErrToolQueryCardInvalidArguments
		}
	}
	appIDRaw, hasAppID := raw["app_id"]
	cardIDRaw, hasCardID := raw["card_id"]
	if !hasAppID || !hasCardID || isJSONNull(appIDRaw) || isJSONNull(cardIDRaw) {
		return queryCardArguments{}, ErrToolQueryCardInvalidArguments
	}

	var arguments queryCardArguments
	if json.Unmarshal(appIDRaw, &arguments.AppID) != nil || json.Unmarshal(cardIDRaw, &arguments.CardID) != nil {
		return queryCardArguments{}, ErrToolQueryCardInvalidArguments
	}
	if revealRaw, ok := raw["reveal"]; ok && (isJSONNull(revealRaw) || json.Unmarshal(revealRaw, &arguments.Reveal) != nil) {
		return queryCardArguments{}, ErrToolQueryCardInvalidArguments
	}
	arguments.AppID = strings.TrimSpace(arguments.AppID)
	arguments.CardID = strings.TrimSpace(arguments.CardID)
	if arguments.AppID == "" || arguments.CardID == "" ||
		utf8.RuneCountInString(arguments.AppID) > 36 || utf8.RuneCountInString(arguments.CardID) > 36 {
		return queryCardArguments{}, ErrToolQueryCardInvalidArguments
	}
	return arguments, nil
}

func parseCardStatsArguments(request *mcpgo.CallToolRequest) (string, error) {
	if request == nil || request.Params == nil || len(request.Params.Arguments) == 0 {
		return "", nil
	}
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(request.Params.Arguments, &raw); err != nil || raw == nil || len(raw) > 1 {
		return "", ErrToolCardStatsInvalidArguments
	}
	if len(raw) == 0 {
		return "", nil
	}
	appIDRaw, ok := raw["app_id"]
	if !ok || isJSONNull(appIDRaw) {
		return "", ErrToolCardStatsInvalidArguments
	}
	var appID string
	if err := json.Unmarshal(appIDRaw, &appID); err != nil {
		return "", ErrToolCardStatsInvalidArguments
	}
	appID = strings.TrimSpace(appID)
	if utf8.RuneCountInString(appID) > 36 {
		return "", ErrToolCardStatsInvalidArguments
	}
	return appID, nil
}

func isMCPListCardStatus(status string) bool {
	switch status {
	case "", "all", models.CardStatusUnused, models.CardStatusBound, models.CardStatusRecharged, models.CardStatusExpired, models.CardStatusDisabled:
		return true
	default:
		return false
	}
}

func mcpCardSummaries(cards []models.Card) []mcpCardSummary {
	items := make([]mcpCardSummary, 0, len(cards))
	for _, card := range cards {
		items = append(items, mcpCardSummaryFor(card))
	}
	return items
}

func mcpCardSummaryFor(card models.Card) mcpCardSummary {
	return mcpCardSummary{
		CardID:            card.CardID,
		AppID:             card.AppID,
		Type:              card.Type,
		UsageType:         card.UsageType,
		TimeValue:         card.TimeValue,
		PointsValue:       card.PointsValue,
		IsPermanent:       card.IsPermanent,
		IsUnlimitedPoints: card.IsUnlimitedPoints,
		UnbindQuota:       card.UnbindQuota,
		Status:            card.Status,
		UsedAt:            card.UsedAt,
		ExpiresAt:         card.ExpiresAt,
		BatchNo:           card.BatchNo,
		CreatedAt:         card.CreatedAt,
		UpdatedAt:         card.UpdatedAt,
	}
}
