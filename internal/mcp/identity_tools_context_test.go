package mcp

import (
	"context"
	"testing"
	"time"

	mcpgo "github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

// The identity, card and audit tools run their queries under the request context: a call whose
// client goes away stops at the query in flight and answers with the tool's generic error.
func TestIdentityToolsStopWhenTheRequestIsCancelled(t *testing.T) {
	agent := ToolInvocation{Principal: mcpAgentPrincipal("agent-a", "line-1"), AgentScope: &AgentScope{AgentID: "agent-a", AgentOwnerUserID: "owner-a", AuthorizedAppIDs: []string{"line-1"}}}
	owner := ToolInvocation{Principal: mcpOwnerPrincipal("owner-a")}
	tests := []struct {
		name       string
		handler    ToolHandler
		invocation ToolInvocation
		request    string
		want       error
	}{
		{name: "list users", handler: listUsersHandler, invocation: agent, request: `{}`, want: ErrToolListUsersUnavailable},
		{name: "get user", handler: getUserHandler, invocation: agent, request: `{"user_id":"user-1"}`, want: ErrToolGetUserUnavailable},
		{name: "search user", handler: searchUsersHandler, invocation: agent, request: `{"keyword":"x"}`, want: ErrToolSearchUsersUnavailable},
		{name: "list card batches", handler: listCardBatchesHandler, invocation: agent, request: `{}`, want: ErrToolListCardBatchesUnavailable},
		{name: "query card", handler: queryCardHandler, invocation: agent, request: `{"code":"x"}`, want: ErrToolQueryCardUnavailable},
		{name: "card stats", handler: cardStatsHandler, invocation: agent, request: `{}`, want: ErrToolCardStatsUnavailable},
		{name: "audit records", handler: auditRecordsHandler, invocation: owner, request: `{}`, want: ErrToolAuditRecordsUnavailable},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			db := setupMCPScopeTestDB(t)
			entered := make(chan struct{}, 1)
			release := make(chan struct{})
			require.NoError(t, db.Callback().Query().Before("gorm:query").Register("mcp-identity-context", func(*gorm.DB) {
				select {
				case entered <- struct{}{}:
				default:
				}
				<-release
			}))
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			type outcome struct {
				result *mcpgo.CallToolResult
				err    error
			}
			done := make(chan outcome, 1)
			go func() {
				result, err := testCase.handler(ctx, testCase.invocation, toolCallRequest(testCase.request))
				done <- outcome{result, err}
			}()
			select {
			case <-entered:
			case <-time.After(time.Second):
				t.Fatal("handler did not reach the database query")
			}
			cancel()
			close(release)
			select {
			case got := <-done:
				require.NoError(t, got.err)
				requireMCPError(t, got.result, testCase.want)
			case <-time.After(time.Second):
				t.Fatal("handler did not return after the request was cancelled")
			}
		})
	}
}
