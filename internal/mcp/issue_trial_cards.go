package mcp

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"hexlm/database/models"
	"hexlm/internal/services"

	mcpgo "github.com/modelcontextprotocol/go-sdk/mcp"
	"go.uber.org/zap"
)

const (
	maxMCPTrialCards       = 1000
	maxMCPTrialRemarkRunes = 255
	maxMCPItemCodeRunes    = 32
)

var (
	ErrToolIssueTrialCardsInvalidArguments = errors.New("MCP issue_trial_cards requires app_id, item_code, a count of 1-1000 and a remark of up to 255 characters")
	ErrToolIssueTrialCardsCapReached       = errors.New("MCP trial card cap of this line is reached; wait for issued cards to be redeemed or expire")
	ErrToolIssueTrialCardsInvalidGrant     = errors.New("MCP trial cards cannot be permanent and must grant what the line bills: time on a timed line, coins on a coin line")
	ErrToolIssueTrialCardsUnavailable      = errors.New("MCP issue_trial_cards is temporarily unavailable")
)

type issueTrialCardsArguments struct {
	AppID    string
	ItemCode string
	Count    int
	Remark   string
}

type issueTrialCardsResult struct {
	Batch *services.CardBatch `json:"batch"`
	// Codes are the card numbers, shown in this result only; nothing can show them again.
	Codes []string `json:"codes"`
}

func issueTrialCardsTool() ToolDefinition {
	return ToolDefinition{
		Name:        "issue_trial_cards",
		Description: "发放试用卡（计入软件线的试用卡上限，卡号只在返回里给一次）",
		InputSchema: map[string]any{
			"type":                 "object",
			"additionalProperties": false,
			"required":             []string{"app_id", "item_code", "count", "remark"},
			"properties": map[string]any{
				"app_id": map[string]any{"type": "string", "minLength": 1, "maxLength": 36},
				"item_code": map[string]any{
					"type": "string", "minLength": 1, "maxLength": maxMCPItemCodeRunes,
					"description": "每张给什么：计时线用时长档 Days、Week、Mont、Seas、Year，或自定分钟 Time-Cstm:60；计币线用 Coin-Cstm:100",
				},
				"count":  map[string]any{"type": "integer", "minimum": 1, "maximum": maxMCPTrialCards},
				"remark": map[string]any{"type": "string", "minLength": 1, "maxLength": maxMCPTrialRemarkRunes, "description": "用途备注"},
			},
		},
		Handler:      issueTrialCardsHandler,
		Role:         ToolRoleBoth,
		Scope:        ToolScopeRoleScoped,
		Severity:     ToolSeverityLowRisk,
		RateLimitKey: "agent.card.issue_trial",
	}
}

// issueTrialCardsHandler issues one batch of free trial cards under the line's trial cap, which the
// owner's and every agent's live trial cards share. An agent issues only on his authorized lines,
// and the batch is credited to him, so whoever redeems a card becomes his customer.
func issueTrialCardsHandler(ctx context.Context, invocation ToolInvocation, request *mcpgo.CallToolRequest) (*mcpgo.CallToolResult, error) {
	arguments, err := parseIssueTrialCardsArguments(request)
	if err != nil {
		return toolErrorResult(err), nil
	}
	if ctx.Err() != nil {
		return toolErrorResult(ErrToolIssueTrialCardsUnavailable), nil
	}
	scope, err := resolveMCPScope(ctx, invocation, arguments.AppID)
	if err != nil {
		logUnexpectedScopeError("MCP 发放试用卡失败", invocation, err)
		return toolErrorResult(scopeError(err, ErrToolIssueTrialCardsUnavailable)), nil
	}
	now := time.Now()
	input := services.IssueTrialCardsInput{
		AppID: arguments.AppID, ItemCode: arguments.ItemCode, Count: arguments.Count, Remark: arguments.Remark,
		OperatorID: invocation.Principal.UserID, OperatorName: invocation.Principal.Username, OperatorType: "admin", Now: now,
	}
	if scope.AgentID != "" {
		input.AgentID, input.OperatorID, input.OperatorType = scope.AgentID, scope.AgentID, models.UserRoleAgent
	}
	issue, err := mcpProvider().TrialCards().WithContext(ctx).Issue(input)
	switch {
	case errors.Is(err, services.ErrTrialCapReached):
		return toolErrorResult(ErrToolIssueTrialCardsCapReached), nil
	case errors.Is(err, services.ErrTrialPermanent), errors.Is(err, services.ErrTrialGrantMismatch):
		return toolErrorResult(ErrToolIssueTrialCardsInvalidGrant), nil
	case errors.Is(err, services.ErrTrialIssueInvalid):
		return toolErrorResult(ErrToolIssueTrialCardsInvalidArguments), nil
	case err != nil:
		logMCPFailure("MCP 发放试用卡失败", invocation, err, zap.String("app_id", arguments.AppID))
		return toolErrorResult(ErrToolIssueTrialCardsUnavailable), nil
	}
	recordMCPOperation(ctx, invocation, arguments.AppID, "card", "issue_trial", issue.Order.OrderID,
		fmt.Sprintf("发放试用卡 %d 张（%s）：%s", len(issue.Cards), arguments.ItemCode, arguments.Remark))
	codes := make([]string, len(issue.Cards))
	for i, card := range issue.Cards {
		codes[i] = card.Code
	}
	batch, err := mcpProvider().CardBatchAdmin().WithContext(ctx).Batch(arguments.AppID, issue.Order.OrderID, now)
	if err != nil {
		// The cards exist; their numbers must still reach the caller, who cannot see them again.
		logMCPFailure("MCP 读取试用卡批次失败", invocation, err, zap.String("batch_id", issue.Order.OrderID))
	}
	return jsonToolResult(issueTrialCardsResult{Batch: batch, Codes: codes}, ErrToolIssueTrialCardsUnavailable), nil
}

func parseIssueTrialCardsArguments(request *mcpgo.CallToolRequest) (issueTrialCardsArguments, error) {
	raw, err := parseMCPRawArguments(request)
	if err != nil || raw == nil || !hasOnlyMCPArguments(raw, "app_id", "item_code", "count", "remark") {
		return issueTrialCardsArguments{}, ErrToolIssueTrialCardsInvalidArguments
	}
	var arguments issueTrialCardsArguments
	if !decodeRequiredMCPString(raw, "app_id", &arguments.AppID) ||
		!decodeRequiredMCPString(raw, "item_code", &arguments.ItemCode) ||
		!decodeRequiredMCPInt(raw, "count", &arguments.Count) ||
		!decodeRequiredMCPString(raw, "remark", &arguments.Remark) {
		return issueTrialCardsArguments{}, ErrToolIssueTrialCardsInvalidArguments
	}
	arguments.AppID = strings.TrimSpace(arguments.AppID)
	arguments.ItemCode = strings.TrimSpace(arguments.ItemCode)
	arguments.Remark = strings.TrimSpace(arguments.Remark)
	if arguments.AppID == "" || utf8.RuneCountInString(arguments.AppID) > 36 ||
		arguments.ItemCode == "" || utf8.RuneCountInString(arguments.ItemCode) > maxMCPItemCodeRunes ||
		arguments.Count < 1 || arguments.Count > maxMCPTrialCards ||
		arguments.Remark == "" || utf8.RuneCountInString(arguments.Remark) > maxMCPTrialRemarkRunes {
		return issueTrialCardsArguments{}, ErrToolIssueTrialCardsInvalidArguments
	}
	return arguments, nil
}
