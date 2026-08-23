/******************************************************************************
 *  File: internal/mcp/rotate_app_keys_test.go
 *  Description: Unit tests for rotate_app_keys module
 *  
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-08-21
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
	"errors"
	"testing"

	"hexlm/database/models"
	"hexlm/internal/services"

	"github.com/stretchr/testify/require"
)

func rotateAppKeysAdminPrincipal(userID string) Principal {
	return Principal{
		OwnerType:       models.MCPTokenOwnerTypeAdmin,
		UserID:          userID,
		Role:            models.UserRoleAdmin,
		PermissionLevel: models.MCPTokenPermissionOperations,
	}
}

func TestRotateAppKeysHandlerRequiresConfirmationBeforeService(t *testing.T) {
	originalRotate := mcpRotateAppKeys
	mcpRotateAppKeys = func(context.Context, services.AppKeyReencryptionRequest) (*services.AppKeyReencryptionResult, error) {
		t.Fatal("rotate_app_keys must reject missing confirmation before invoking the service")
		return nil, nil
	}
	t.Cleanup(func() { mcpRotateAppKeys = originalRotate })

	result, err := rotateAppKeysTool().call(context.Background(), rotateAppKeysAdminPrincipal("owner-a"), toolCallRequest(`{"dry_run":true,"reason":"preflight"}`))
	require.NoError(t, err)
	require.True(t, result.IsError)
	require.Equal(t, ErrToolConfirmationRequired.Error(), toolErrorText(t, result))
}

func TestRotateAppKeysHandlerDelegatesAndReturnsSafeResult(t *testing.T) {
	originalRotate := mcpRotateAppKeys
	t.Cleanup(func() { mcpRotateAppKeys = originalRotate })
	var got services.AppKeyReencryptionRequest
	mcpRotateAppKeys = func(_ context.Context, input services.AppKeyReencryptionRequest) (*services.AppKeyReencryptionResult, error) {
		got = input
		return &services.AppKeyReencryptionResult{DryRun: true, TotalApps: 2, CheckedApps: 2, TotalFields: 4, CheckedFields: 4}, nil
	}

	result, err := rotateAppKeysTool().call(context.Background(), rotateAppKeysAdminPrincipal("owner-a"), toolCallRequest(`{"dry_run":true,"confirm":true,"reason":"preflight"}`))
	require.NoError(t, err)
	require.False(t, result.IsError)
	require.Equal(t, services.AppKeyReencryptionRequest{DryRun: true, Confirm: true, UserID: "owner-a", Reason: "preflight"}, got)
	require.JSONEq(t, `{"dry_run":true,"total_apps":2,"checked_apps":2,"reencrypted_apps":0,"skipped_apps":0,"total_fields":4,"checked_fields":4,"reencrypted_fields":0,"failed_fields":0,"failures":null}`, toolErrorText(t, result))
	require.NotContains(t, toolErrorText(t, result), "secret")
}

func TestRotateAppKeysHandlerMarksPartialFailureWithoutExposingSecrets(t *testing.T) {
	originalRotate := mcpRotateAppKeys
	t.Cleanup(func() { mcpRotateAppKeys = originalRotate })
	mcpRotateAppKeys = func(context.Context, services.AppKeyReencryptionRequest) (*services.AppKeyReencryptionResult, error) {
		return &services.AppKeyReencryptionResult{
			DryRun: true, FailedFields: 1,
			Failures: []services.AppKeyReencryptionFailure{{AppID: "app-1", Name: "Demo", Field: "secret_key_encrypted", Error: "ciphertext authentication failed"}},
		}, nil
	}

	result, err := rotateAppKeysTool().call(context.Background(), rotateAppKeysAdminPrincipal("owner-a"), toolCallRequest(`{"dry_run":true,"confirm":true,"reason":"preflight"}`))
	require.NoError(t, err)
	require.True(t, result.IsError)
	require.Contains(t, toolErrorText(t, result), `"failed_fields":1`)
	require.Contains(t, toolErrorText(t, result), "ciphertext authentication failed")
	require.NotContains(t, toolErrorText(t, result), "plaintext")
}

func TestRotateAppKeysHandlerMapsUnavailableAndRejectsInvalidArguments(t *testing.T) {
	originalRotate := mcpRotateAppKeys
	t.Cleanup(func() { mcpRotateAppKeys = originalRotate })
	mcpRotateAppKeys = func(context.Context, services.AppKeyReencryptionRequest) (*services.AppKeyReencryptionResult, error) {
		return nil, errors.New("database unavailable")
	}
	result, err := rotateAppKeysTool().call(context.Background(), rotateAppKeysAdminPrincipal("owner-a"), toolCallRequest(`{"confirm":true,"reason":"execute"}`))
	require.NoError(t, err)
	require.True(t, result.IsError)
	require.Equal(t, ErrToolRotateAppKeysUnavailable.Error(), toolErrorText(t, result))

	_, err = parseRotateAppKeysArguments(toolCallRequest(`{"dry_run":"yes","confirm":true,"reason":"execute"}`))
	require.ErrorIs(t, err, ErrToolRotateAppKeysInvalidArguments)
	_, err = parseRotateAppKeysArguments(toolCallRequest(`{"confirm":true,"reason":null}`))
	require.ErrorIs(t, err, ErrToolRotateAppKeysInvalidArguments)
	_, err = parseRotateAppKeysArguments(toolCallRequest(`{"confirm":true,"reason":"   "}`))
	require.ErrorIs(t, err, ErrToolRotateAppKeysInvalidArguments)
	_, err = parseRotateAppKeysArguments(toolCallRequest(`{"confirm":true,"reason":123}`))
	require.ErrorIs(t, err, ErrToolRotateAppKeysInvalidArguments)
	_, err = parseRotateAppKeysArguments(toolCallRequest(`{"confirm":false,"reason":"execute"}`))
	require.ErrorIs(t, err, ErrToolRotateAppKeysInvalidArguments)
	_, err = parseRotateAppKeysArguments(toolCallRequest(`{"confirm":true,"reason":"execute","unexpected":true}`))
	require.ErrorIs(t, err, ErrToolRotateAppKeysInvalidArguments)
}
