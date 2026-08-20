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
	ErrToolListCardsInvalidArguments = errors.New("MCP list_cards requires a valid app_id, optional filters, and pagination")
	ErrToolListCardsUnavailable      = errors.New("MCP list_cards is temporarily unavailable")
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

var mcpAdminCardService = func() *services.AdminCardService {
	return services.DefaultProvider().AdminCard()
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
		items = append(items, mcpCardSummary{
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
		})
	}
	return items
}
