/******************************************************************************
 *  File: internal/mcp/suspend_user_test.go
 *  Description: Unit tests for suspend_user module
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
	"gorm.io/gorm"
)

func TestSuspendUserRequiresConfirmationBeforeLookup(t *testing.T) {
	original := mcpSuspendUserLookup
	mcpSuspendUserLookup = func(context.Context, string) (*models.LicenseUser, error) {
		t.Fatal("suspend_user must reject missing confirmation before lookup")
		return nil, nil
	}
	t.Cleanup(func() { mcpSuspendUserLookup = original })

	result, err := suspendUserTool().call(context.Background(), mcpAdminOperationsPrincipal("owner-a"), toolCallRequest(`{"user_id":"user-1","reason":"abuse"}`))
	require.NoError(t, err)
	require.True(t, result.IsError)
	require.Equal(t, ErrToolConfirmationRequired.Error(), toolErrorText(t, result))
}

func TestSuspendUserDelegatesGloballyAndAudits(t *testing.T) {
	originalLookup := mcpSuspendUserLookup
	originalSuspend := mcpSuspendUser
	originalAudit := mcpSuspendUserAudit
	t.Cleanup(func() {
		mcpSuspendUserLookup = originalLookup
		mcpSuspendUser = originalSuspend
		mcpSuspendUserAudit = originalAudit
	})
	user := &models.LicenseUser{UserID: "user-1", AppID: "app-1", Username: "active-user", Status: models.UserStatusActive}
	mcpSuspendUserLookup = func(_ context.Context, userID string) (*models.LicenseUser, error) {
		require.Equal(t, "user-1", userID)
		return user, nil
	}
	called := false
	mcpSuspendUser = func(_ context.Context, got *models.LicenseUser) error {
		called = true
		require.Same(t, user, got)
		return nil
	}
	var audit *models.OperationLog
	mcpSuspendUserAudit = func(_ context.Context, log *models.OperationLog) error {
		audit = log
		return nil
	}

	result, err := suspendUserTool().call(context.Background(), mcpAdminOperationsPrincipal("owner-a"), toolCallRequest(`{"user_id":"user-1","confirm":true,"reason":"security review"}`))
	require.NoError(t, err)
	require.False(t, result.IsError)
	require.True(t, called)
	require.JSONEq(t, `{"suspended":true,"user_id":"user-1","status":"frozen"}`, toolErrorText(t, result))
	require.NotNil(t, audit)
	require.Equal(t, "suspend", audit.Action)
	require.Contains(t, audit.Detail, "security review")
}

func TestSuspendUserMapsConflictsAndFailures(t *testing.T) {
	originalLookup := mcpSuspendUserLookup
	originalSuspend := mcpSuspendUser
	t.Cleanup(func() {
		mcpSuspendUserLookup = originalLookup
		mcpSuspendUser = originalSuspend
	})
	mcpSuspendUserLookup = func(context.Context, string) (*models.LicenseUser, error) { return nil, gorm.ErrRecordNotFound }
	result, err := suspendUserTool().call(context.Background(), mcpAdminOperationsPrincipal("owner-a"), toolCallRequest(`{"user_id":"missing","confirm":true,"reason":"security review"}`))
	require.NoError(t, err)
	require.Equal(t, ErrToolUserNotFound.Error(), toolErrorText(t, result))

	mcpSuspendUserLookup = func(context.Context, string) (*models.LicenseUser, error) {
		return &models.LicenseUser{UserID: "user-1", AppID: "app-1", Username: "frozen", Status: models.UserStatusFrozen}, nil
	}
	mcpSuspendUser = func(context.Context, *models.LicenseUser) error {
		return services.ErrLicenseUserManagementNotSuspendable
	}
	result, err = suspendUserTool().call(context.Background(), mcpAdminOperationsPrincipal("owner-a"), toolCallRequest(`{"user_id":"user-1","confirm":true,"reason":"security review"}`))
	require.NoError(t, err)
	require.Equal(t, ErrToolSuspendUserConflict.Error(), toolErrorText(t, result))

	mcpSuspendUser = func(context.Context, *models.LicenseUser) error { return errors.New("database unavailable") }
	result, err = suspendUserTool().call(context.Background(), mcpAdminOperationsPrincipal("owner-a"), toolCallRequest(`{"user_id":"user-1","confirm":true,"reason":"security review"}`))
	require.NoError(t, err)
	require.Equal(t, ErrToolSuspendUserUnavailable.Error(), toolErrorText(t, result))
}

func TestSuspendUserParserRejectsInvalidArguments(t *testing.T) {
	for _, args := range []string{
		`{"user_id":"","confirm":true,"reason":"security review"}`,
		`{"user_id":"user-1","confirm":true,"reason":""}`,
		`{"user_id":"user-1","confirm":true,"reason":"security review","extra":true}`,
	} {
		_, err := parseSuspendUserArguments(toolCallRequest(args))
		require.ErrorIs(t, err, ErrToolSuspendUserInvalidArguments)
	}
}
