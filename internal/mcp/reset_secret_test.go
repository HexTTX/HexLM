/******************************************************************************
 *  File: internal/mcp/reset_secret_test.go
 *  Description: Unit tests for reset_secret module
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

	"hexlm/internal/services"

	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func TestResetSecretHandlerRequiresConfirmationBeforeService(t *testing.T) {
	original := mcpResetAppSecret
	mcpResetAppSecret = func(context.Context, services.ResetAppSecretRequest) (*services.ResetAppSecretResult, error) {
		t.Fatal("reset_secret must reject missing confirmation before invoking the service")
		return nil, nil
	}
	t.Cleanup(func() { mcpResetAppSecret = original })

	result, err := resetSecretTool().call(context.Background(), mcpAdminOperationsPrincipal("owner-a"), toolCallRequest(`{"app_id":"app-1","type":"lightweight","reason":"rotate"}`))
	require.NoError(t, err)
	require.True(t, result.IsError)
	require.Equal(t, ErrToolConfirmationRequired.Error(), toolErrorText(t, result))
}

func TestResetSecretHandlerDelegatesAndReturnsLightweightSecret(t *testing.T) {
	original := mcpResetAppSecret
	t.Cleanup(func() { mcpResetAppSecret = original })
	var got services.ResetAppSecretRequest
	mcpResetAppSecret = func(_ context.Context, request services.ResetAppSecretRequest) (*services.ResetAppSecretResult, error) {
		got = request
		return &services.ResetAppSecretResult{AppID: "app-1", Type: "lightweight", SecretKey: "super-secret"}, nil
	}

	result, err := resetSecretTool().call(context.Background(), mcpAdminOperationsPrincipal("owner-a"), toolCallRequest(`{"app_id":"app-1","type":"lightweight","confirm":true,"reason":"rotate"}`))
	require.NoError(t, err)
	require.False(t, result.IsError)
	require.Equal(t, services.ResetAppSecretRequest{AppID: "app-1", UserID: "owner-a", Type: "lightweight", Reason: "rotate"}, got)
	require.JSONEq(t, `{"app_id":"app-1","type":"lightweight","rotated":true,"x25519_public_key":"","secret_key":"super-secret"}`, toolErrorText(t, result))
}

func TestResetSecretHandlerReturnsPublicKeyAndMapsErrors(t *testing.T) {
	original := mcpResetAppSecret
	t.Cleanup(func() { mcpResetAppSecret = original })
	mcpResetAppSecret = func(context.Context, services.ResetAppSecretRequest) (*services.ResetAppSecretResult, error) {
		return &services.ResetAppSecretResult{AppID: "app-1", Type: "x25519", X25519PublicKey: "public-key"}, nil
	}
	result, err := resetSecretTool().call(context.Background(), mcpAdminOperationsPrincipal("owner-a"), toolCallRequest(`{"app_id":"app-1","type":"x25519","confirm":true,"reason":"rotate"}`))
	require.NoError(t, err)
	require.JSONEq(t, `{"app_id":"app-1","type":"x25519","rotated":true,"x25519_public_key":"public-key"}`, toolErrorText(t, result))

	mcpResetAppSecret = func(context.Context, services.ResetAppSecretRequest) (*services.ResetAppSecretResult, error) {
		return nil, gorm.ErrRecordNotFound
	}
	result, err = resetSecretTool().call(context.Background(), mcpAdminOperationsPrincipal("owner-a"), toolCallRequest(`{"app_id":"missing","type":"x25519","confirm":true,"reason":"rotate"}`))
	require.NoError(t, err)
	require.Equal(t, ErrToolResetSecretNotFound.Error(), toolErrorText(t, result))

	mcpResetAppSecret = func(context.Context, services.ResetAppSecretRequest) (*services.ResetAppSecretResult, error) {
		return nil, errors.New("database unavailable")
	}
	result, err = resetSecretTool().call(context.Background(), mcpAdminOperationsPrincipal("owner-a"), toolCallRequest(`{"app_id":"app-1","type":"x25519","confirm":true,"reason":"rotate"}`))
	require.NoError(t, err)
	require.Equal(t, ErrToolResetSecretUnavailable.Error(), toolErrorText(t, result))
}

func TestResetSecretParserRejectsInvalidArguments(t *testing.T) {
	for _, args := range []string{
		`{"app_id":"app-1","type":"appid","confirm":true,"reason":"rotate"}`,
		`{"app_id":"app-1","type":"lightweight","confirm":true,"reason":""}`,
		`{"app_id":"app-1","type":"lightweight","confirm":true,"reason":"rotate","extra":true}`,
	} {
		_, err := parseResetSecretArguments(toolCallRequest(args))
		require.ErrorIs(t, err, ErrToolResetSecretInvalidArguments)
	}
}
