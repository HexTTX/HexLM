/******************************************************************************
 *  File: internal/mcp/query_context_test.go
 *  Description: Unit tests for query_context module
 *  
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-08-22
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
	"testing"
	"time"

	"hexlm/database/models"
	"hexlm/internal/kit"
	"hexlm/internal/services"

	mcpgo "github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
	"gorm.io/gorm"
)

func useMCPQueryContextTestLogger(t *testing.T) {
	t.Helper()

	original := kit.Logger
	kit.Logger = zap.NewNop()
	t.Cleanup(func() { kit.Logger = original })
}

func mcpQueryContextAgentInvocation() ToolInvocation {
	return ToolInvocation{
		Principal: Principal{
			OwnerType:       models.MCPTokenOwnerTypeAgent,
			Role:            models.UserRoleAgent,
			PermissionLevel: models.MCPTokenPermissionReadOnly,
		},
		AgentScope: &AgentScope{
			AgentID:          "agent-a",
			AgentOwnerUserID: "owner-a",
			AuthorizedAppIDs: []string{"app-authorized"},
		},
	}
}

func TestMCPQueryHandlersPropagateCancelledContext(t *testing.T) {
	tests := []struct {
		name    string
		handler ToolHandler
		request string
		want    error
	}{
		{name: "balance records", handler: balanceRecordsHandler, request: `{}`, want: ErrToolBalanceRecordsUnavailable},
		{name: "balance statistics", handler: balanceStatsHandler, request: `{}`, want: ErrToolBalanceStatsUnavailable},
		{name: "product statistics", handler: productStatsHandler, request: `{"app_id":"app-authorized"}`, want: ErrToolProductStatsUnavailable},
		{name: "sales records", handler: salesRecordsHandler, request: `{}`, want: ErrToolSalesRecordsUnavailable},
		{name: "sales statistics", handler: salesStatsHandler, request: `{}`, want: ErrToolSalesStatsUnavailable},
		{name: "agent dashboard", handler: agentDashboardStatsHandler, request: `{}`, want: ErrToolAgentDashboardStatsUnavailable},
		{name: "product list", handler: listProductsHandler, request: `{"app_id":"app-authorized"}`, want: ErrToolListProductsUnavailable},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			db := setupMCPAgentAppsTestDB(t)
			useMCPQueryContextTestLogger(t)
			useMCPAgentAppsTestService(t, db)
			useMCPSalesTestServices(t, db)
			useMCPSupplyOrderTestServices(t, db)
			useMCPAgentProductsTestService(t, db)
			discardMCPToolCallAudit(t)

			entered := make(chan struct{}, 1)
			release := make(chan struct{})
			require.NoError(t, db.Callback().Query().Before("gorm:query").Register("mcp-query-context", func(*gorm.DB) {
				entered <- struct{}{}
				<-release
			}))
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			type handlerResult struct {
				result *mcpgo.CallToolResult
				err    error
			}
			completed := make(chan handlerResult, 1)
			go func() {
				result, err := testCase.handler(ctx, mcpQueryContextAgentInvocation(), toolCallRequest(testCase.request))
				completed <- handlerResult{result: result, err: err}
			}()
			select {
			case <-entered:
			case <-time.After(time.Second):
				t.Fatal("handler did not reach the database query")
			}
			cancel()
			close(release)
			var outcome handlerResult
			select {
			case outcome = <-completed:
			case <-time.After(time.Second):
				t.Fatal("handler did not exit after context cancellation")
			}
			result, err := outcome.result, outcome.err
			require.NoError(t, err)
			require.True(t, result.IsError)
			require.Equal(t, testCase.want.Error(), toolErrorText(t, result))
		})
	}
}

func TestMCPQueryHandlerPropagatesExpiredDeadline(t *testing.T) {
	db := setupMCPAgentAppsTestDB(t)
	useMCPQueryContextTestLogger(t)
	useMCPAgentAppsTestService(t, db)
	useMCPAgentProductsTestService(t, db)
	discardMCPToolCallAudit(t)

	ctx, cancel := context.WithDeadline(context.Background(), time.Now().Add(-time.Second))
	defer cancel()
	result, err := listProductsHandler(ctx, mcpQueryContextAgentInvocation(), toolCallRequest(`{"app_id":"app-authorized"}`))
	require.NoError(t, err)
	require.True(t, result.IsError)
	require.Equal(t, ErrToolListProductsUnavailable.Error(), toolErrorText(t, result))
}

func TestAgentPortalServiceWithContextDoesNotMutateSharedService(t *testing.T) {
	db := setupMCPAgentAppsTestDB(t)
	require.NoError(t, db.Session(&gorm.Session{SkipHooks: true}).Create(&models.App{
		AppID: "app-authorized", UserID: "owner-a", Name: "Authorized", Status: "active", AgentEnabled: true,
	}).Error)
	service := services.NewAgentPortalService(db)
	agent := &models.Agent{AgentID: "agent-a", UserID: "owner-a", AuthorizedApps: models.StringArray{"app-authorized"}}

	canceled, cancel := context.WithCancel(context.Background())
	cancel()
	derived := service.WithContext(canceled)
	parallel := service.WithContext(context.Background())

	var cancelledErr error
	var apps []models.App
	var appsErr error
	done := make(chan struct{}, 2)
	go func() {
		_, cancelledErr = derived.ListAuthorizedApps(agent)
		done <- struct{}{}
	}()
	go func() {
		apps, appsErr = parallel.ListAuthorizedApps(agent)
		done <- struct{}{}
	}()
	<-done
	<-done
	require.ErrorIs(t, cancelledErr, context.Canceled)
	require.NoError(t, appsErr)
	require.Len(t, apps, 1)

	apps, err := service.ListAuthorizedApps(agent)
	require.NoError(t, err)
	require.Len(t, apps, 1)
}
