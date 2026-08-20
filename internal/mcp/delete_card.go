package mcp

import (
	"context"
	"encoding/json"
	"errors"
	"strings"

	"hexlm/internal/kit"
	"hexlm/internal/services"

	mcpgo "github.com/modelcontextprotocol/go-sdk/mcp"
	"go.uber.org/zap"
)

var (
	ErrToolDeleteCardInvalidArguments = errors.New("MCP delete_card requires card_id, confirm:true, and a reason")
	ErrToolDeleteCardImmutable        = errors.New("MCP card cannot be deleted after use")
	ErrToolDeleteCardUnavailable      = errors.New("MCP delete_card is temporarily unavailable")
)

type deleteCardResult struct {
	Deleted bool   `json:"deleted"`
	CardID  string `json:"card_id"`
}

func deleteCardTool() ToolDefinition {
	return ToolDefinition{
		Name:        "delete_card",
		Description: "删除代理商卡密及其关联审计记录",
		InputSchema: map[string]any{
			"type":                 "object",
			"additionalProperties": false,
			"required":             []string{"card_id", "confirm", "reason"},
			"properties": map[string]any{
				"card_id": map[string]any{"type": "string", "minLength": 1, "maxLength": 36},
				"confirm": map[string]any{"type": "boolean"},
				"reason":  map[string]any{"type": "string", "minLength": 1, "maxLength": 255},
			},
		},
		Handler:      deleteCardHandler,
		Role:         ToolRoleAgent,
		Scope:        ToolScopeAgentApp,
		Severity:     ToolSeverityDestructive,
		RateLimitKey: "agent.card.delete",
	}
}

func deleteCardHandler(ctx context.Context, invocation ToolInvocation, request *mcpgo.CallToolRequest) (*mcpgo.CallToolResult, error) {
	cardID, err := parseDeleteCardArguments(request)
	if err != nil {
		return toolErrorResult(err), nil
	}
	agent, err := agentFromInvocation(invocation)
	if err != nil {
		return toolErrorResult(ErrToolAgentScopeRequired), nil
	}
	card, err := mcpAgentPortalCardService().GetCard(agent.AgentID, "", cardID)
	if err != nil {
		if errors.Is(err, services.ErrAgentPortalCardNotFound) || errors.Is(err, services.ErrAgentPortalCardForbidden) {
			return toolErrorResult(ErrToolCardNotFound), nil
		}
		return toolErrorResult(ErrToolDeleteCardUnavailable), nil
	}
	if _, ok := mcpAgentPortalService().GetAuthorizedApp(agent, card.AppID); !ok {
		return toolErrorResult(ErrToolCardNotFound), nil
	}
	if _, err := mcpAgentPortalCardService().DeleteCard(ctx, agent.AgentID, cardID); err != nil {
		switch {
		case errors.Is(err, services.ErrAgentPortalCardNotFound), errors.Is(err, services.ErrAgentPortalCardForbidden):
			return toolErrorResult(ErrToolCardNotFound), nil
		case errors.Is(err, services.ErrAgentPortalCardImmutable):
			return toolErrorResult(ErrToolDeleteCardImmutable), nil
		default:
			kit.Logger.Error("MCP 删除代理卡密失败", zap.String("agent_id", agent.AgentID), zap.String("card_id", cardID), zap.Error(err))
			return toolErrorResult(ErrToolDeleteCardUnavailable), nil
		}
	}
	payload, err := json.Marshal(deleteCardResult{Deleted: true, CardID: cardID})
	if err != nil {
		return toolErrorResult(ErrToolDeleteCardUnavailable), nil
	}
	return &mcpgo.CallToolResult{Content: []mcpgo.Content{&mcpgo.TextContent{Text: string(payload)}}}, nil
}

func parseDeleteCardArguments(request *mcpgo.CallToolRequest) (string, error) {
	if request == nil || request.Params == nil || len(request.Params.Arguments) == 0 {
		return "", ErrToolDeleteCardInvalidArguments
	}
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(request.Params.Arguments, &raw); err != nil || raw == nil {
		return "", ErrToolDeleteCardInvalidArguments
	}
	for key := range raw {
		switch key {
		case "card_id", "confirm", "reason":
		default:
			return "", ErrToolDeleteCardInvalidArguments
		}
	}
	var cardID, reason string
	var confirm bool
	confirmRaw, confirmOK := raw["confirm"]
	if !decodeRequiredMCPString(raw, "card_id", &cardID) ||
		!decodeRequiredMCPString(raw, "reason", &reason) ||
		!confirmOK || isJSONNull(confirmRaw) || json.Unmarshal(confirmRaw, &confirm) != nil {
		return "", ErrToolDeleteCardInvalidArguments
	}
	cardID, reason = strings.TrimSpace(cardID), strings.TrimSpace(reason)
	if cardID == "" || len(cardID) > 36 || !confirm || reason == "" || len(reason) > 255 {
		return "", ErrToolDeleteCardInvalidArguments
	}
	return cardID, nil
}
