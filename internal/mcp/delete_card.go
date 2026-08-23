/******************************************************************************
 *  File: internal/mcp/delete_card.go
 *  Description: MCP tools for card, providing deleteCardResult and related types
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

type deleteCardArguments struct {
	CardID string
	Reason string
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
	arguments, err := parseDeleteCardArguments(request)
	if err != nil {
		return toolErrorResult(err), nil
	}
	agent, err := agentFromInvocation(invocation)
	if err != nil {
		return toolErrorResult(ErrToolAgentScopeRequired), nil
	}
	card, err := mcpAgentPortalCardService().GetCard(agent.AgentID, "", arguments.CardID)
	if err != nil {
		if errors.Is(err, services.ErrAgentPortalCardNotFound) || errors.Is(err, services.ErrAgentPortalCardForbidden) {
			return toolErrorResult(ErrToolCardNotFound), nil
		}
		return toolErrorResult(ErrToolDeleteCardUnavailable), nil
	}
	if _, ok := mcpAgentPortalService().GetAuthorizedApp(agent, card.AppID); !ok {
		return toolErrorResult(ErrToolCardNotFound), nil
	}
	clientIP, _ := ClientIPFromContext(ctx)
	userAgent, _ := ClientUserAgentFromContext(ctx)
	if _, err := mcpAgentPortalCardService().DeleteCardWithAudit(ctx, agent.AgentID, arguments.CardID, services.AgentPortalCardDeleteAudit{
		UserID:    agent.UserID,
		Reason:    arguments.Reason,
		IP:        clientIP,
		UserAgent: userAgent,
	}); err != nil {
		switch {
		case errors.Is(err, services.ErrAgentPortalCardNotFound), errors.Is(err, services.ErrAgentPortalCardForbidden):
			return toolErrorResult(ErrToolCardNotFound), nil
		case errors.Is(err, services.ErrAgentPortalCardImmutable):
			return toolErrorResult(ErrToolDeleteCardImmutable), nil
		default:
			kit.Logger.Error("MCP 删除代理卡密失败", zap.String("agent_id", agent.AgentID), zap.String("card_id", arguments.CardID), zap.Error(err))
			return toolErrorResult(ErrToolDeleteCardUnavailable), nil
		}
	}
	payload, err := json.Marshal(deleteCardResult{Deleted: true, CardID: arguments.CardID})
	if err != nil {
		return toolErrorResult(ErrToolDeleteCardUnavailable), nil
	}
	return &mcpgo.CallToolResult{Content: []mcpgo.Content{&mcpgo.TextContent{Text: string(payload)}}}, nil
}

func parseDeleteCardArguments(request *mcpgo.CallToolRequest) (deleteCardArguments, error) {
	if request == nil || request.Params == nil || len(request.Params.Arguments) == 0 {
		return deleteCardArguments{}, ErrToolDeleteCardInvalidArguments
	}
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(request.Params.Arguments, &raw); err != nil || raw == nil {
		return deleteCardArguments{}, ErrToolDeleteCardInvalidArguments
	}
	for key := range raw {
		switch key {
		case "card_id", "confirm", "reason":
		default:
			return deleteCardArguments{}, ErrToolDeleteCardInvalidArguments
		}
	}
	var arguments deleteCardArguments
	var confirm bool
	confirmRaw, confirmOK := raw["confirm"]
	if !decodeRequiredMCPString(raw, "card_id", &arguments.CardID) ||
		!decodeRequiredMCPString(raw, "reason", &arguments.Reason) ||
		!confirmOK || isJSONNull(confirmRaw) || json.Unmarshal(confirmRaw, &confirm) != nil {
		return deleteCardArguments{}, ErrToolDeleteCardInvalidArguments
	}
	arguments.CardID = strings.TrimSpace(arguments.CardID)
	arguments.Reason = strings.TrimSpace(arguments.Reason)
	if arguments.CardID == "" || len(arguments.CardID) > 36 || !confirm || arguments.Reason == "" || len(arguments.Reason) > 255 {
		return deleteCardArguments{}, ErrToolDeleteCardInvalidArguments
	}
	return arguments, nil
}
