/******************************************************************************
 *  File: internal/mcp/update_card_status.go
 *  Description: MCP tools for card, with helper functions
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

	"hexlm/database/models"
	"hexlm/internal/kit"
	"hexlm/internal/services"

	mcpgo "github.com/modelcontextprotocol/go-sdk/mcp"
	"go.uber.org/zap"
)

var (
	ErrToolUpdateCardStatusInvalidArguments = errors.New("MCP update_card_status requires a card_id and valid status")
	ErrToolUpdateCardStatusImmutable        = errors.New("MCP card status cannot be changed after use")
	ErrToolUpdateCardStatusUnavailable      = errors.New("MCP update_card_status is temporarily unavailable")
)

func updateCardStatusTool() ToolDefinition {
	return ToolDefinition{
		Name:        "update_card_status",
		Description: "更新代理商卡密状态",
		InputSchema: map[string]any{
			"type":                 "object",
			"additionalProperties": false,
			"required":             []string{"card_id", "status"},
			"properties": map[string]any{
				"card_id": map[string]any{"type": "string", "minLength": 1, "maxLength": 36},
				"status":  map[string]any{"type": "string", "enum": []string{models.CardStatusUnused, models.CardStatusDisabled, models.CardStatusExpired}},
			},
		},
		Handler:      updateCardStatusHandler,
		Role:         ToolRoleAgent,
		Scope:        ToolScopeAgentApp,
		Severity:     ToolSeverityLowRisk,
		RateLimitKey: "agent.card.update_status",
	}
}

func updateCardStatusHandler(ctx context.Context, invocation ToolInvocation, request *mcpgo.CallToolRequest) (*mcpgo.CallToolResult, error) {
	cardID, status, err := parseUpdateCardStatusArguments(request)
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
		return toolErrorResult(ErrToolUpdateCardStatusUnavailable), nil
	}
	if _, ok := mcpAgentPortalService().GetAuthorizedApp(agent, card.AppID); !ok {
		return toolErrorResult(ErrToolCardNotFound), nil
	}
	card, err = mcpAgentPortalCardService().UpdateCardStatus(ctx, agent.AgentID, cardID, status)
	if err != nil {
		switch {
		case errors.Is(err, services.ErrAgentPortalCardNotFound), errors.Is(err, services.ErrAgentPortalCardForbidden):
			return toolErrorResult(ErrToolCardNotFound), nil
		case errors.Is(err, services.ErrAgentPortalCardImmutable):
			return toolErrorResult(ErrToolUpdateCardStatusImmutable), nil
		case errors.Is(err, services.ErrAgentPortalCardInvalidTransition):
			return toolErrorResult(ErrToolUpdateCardStatusImmutable), nil
		default:
			kit.Logger.Error("MCP 更新代理卡密状态失败", zap.String("agent_id", invocation.AgentScope.AgentID), zap.String("card_id", cardID), zap.Error(err))
			return toolErrorResult(ErrToolUpdateCardStatusUnavailable), nil
		}
	}
	payload, err := json.Marshal(mcpCardSummaryFor(*card))
	if err != nil {
		return toolErrorResult(ErrToolUpdateCardStatusUnavailable), nil
	}
	return &mcpgo.CallToolResult{Content: []mcpgo.Content{&mcpgo.TextContent{Text: string(payload)}}}, nil
}

func parseUpdateCardStatusArguments(request *mcpgo.CallToolRequest) (string, string, error) {
	if request == nil || request.Params == nil || len(request.Params.Arguments) == 0 {
		return "", "", ErrToolUpdateCardStatusInvalidArguments
	}
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(request.Params.Arguments, &raw); err != nil || raw == nil {
		return "", "", ErrToolUpdateCardStatusInvalidArguments
	}
	for key := range raw {
		switch key {
		case "card_id", "status":
		default:
			return "", "", ErrToolUpdateCardStatusInvalidArguments
		}
	}
	var cardID, status string
	if !decodeRequiredMCPString(raw, "card_id", &cardID) || !decodeRequiredMCPString(raw, "status", &status) {
		return "", "", ErrToolUpdateCardStatusInvalidArguments
	}
	cardID, status = strings.TrimSpace(cardID), strings.TrimSpace(status)
	if cardID == "" || len(cardID) > 36 {
		return "", "", ErrToolUpdateCardStatusInvalidArguments
	}
	switch status {
	case models.CardStatusUnused, models.CardStatusDisabled, models.CardStatusExpired:
		return cardID, status, nil
	default:
		return "", "", ErrToolUpdateCardStatusInvalidArguments
	}
}
