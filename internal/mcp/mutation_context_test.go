/******************************************************************************
 *  File: internal/mcp/mutation_context_test.go
 *  Description: Unit tests for mutation_context module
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

	"github.com/stretchr/testify/require"
)

func TestMCPMutationHandlersRejectCancelledContext(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	tests := []struct {
		name    string
		handler ToolHandler
		request string
	}{
		{name: "create user", handler: createUserHandler, request: `{"app_id":"app-1","user_name":"user-1"}`},
		{name: "reset password", handler: resetPasswordHandler, request: `{"user_id":"user-1"}`},
		{name: "issue trial cards", handler: issueTrialCardsHandler, request: `{"app_id":"app-1","item_code":"Days","count":1,"remark":"trial"}`},
		{name: "hold user", handler: holdUserHandler, request: `{"user_id":"user-1","confirm":true,"reason":"abuse"}`},
		{name: "release user", handler: releaseUserHandler, request: `{"user_id":"user-1"}`},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			result, err := testCase.handler(ctx, ToolInvocation{}, toolCallRequest(testCase.request))
			require.NoError(t, err)
			require.NotNil(t, result)
			require.True(t, result.IsError)
		})
	}
}
