/******************************************************************************
 *  File: internal/mcp/rotate_app_keys_arguments_test.go
 *  Description: Unit tests for rotate_app_keys_arguments module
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
	"encoding/json"
	"strings"
	"testing"

	"hexlm/internal/services"

	"github.com/stretchr/testify/require"
)

func TestParseRotateAppKeysArgumentsRejectsOverlongReason(t *testing.T) {
	arguments, err := json.Marshal(map[string]any{
		"confirm": true,
		"reason":  strings.Repeat("a", 501),
	})
	require.NoError(t, err)

	_, err = parseRotateAppKeysArguments(toolCallRequest(string(arguments)))
	require.ErrorIs(t, err, ErrToolRotateAppKeysInvalidArguments)
}

func TestRotateAppKeysHandlerPassesReasonAndRequestMetadataWithoutEchoingReason(t *testing.T) {
	originalRotate := mcpRotateAppKeys
	t.Cleanup(func() { mcpRotateAppKeys = originalRotate })
	var got services.AppKeyReencryptionRequest
	mcpRotateAppKeys = func(_ context.Context, input services.AppKeyReencryptionRequest) (*services.AppKeyReencryptionResult, error) {
		got = input
		return &services.AppKeyReencryptionResult{DryRun: true}, nil
	}
	arguments, err := json.Marshal(map[string]any{
		"dry_run": true,
		"confirm": true,
		"reason":  "preflight review",
	})
	require.NoError(t, err)

	ctx := WithClientUserAgent(WithClientIP(context.Background(), "127.0.0.1"), "mcp-rotate-keys-test")
	result, err := rotateAppKeysTool().call(ctx, rotateAppKeysAdminPrincipal("owner-a"), toolCallRequest(string(arguments)))
	require.NoError(t, err)
	require.False(t, result.IsError)
	require.Equal(t, services.AppKeyReencryptionRequest{
		DryRun:    true,
		Confirm:   true,
		UserID:    "owner-a",
		Reason:    "preflight review",
		IP:        "127.0.0.1",
		UserAgent: "mcp-rotate-keys-test",
	}, got)
	require.NotContains(t, toolErrorText(t, result), "preflight review")
}
