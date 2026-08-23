/******************************************************************************
 *  File: internal/mcp/restore_user_activation_test.go
 *  Description: Unit tests for restore_user_activation module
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

func TestRestoreUserActivationRequiresConfirmationBeforeLookup(t *testing.T) {
	original := mcpRestoreUserActivationLookup
	mcpRestoreUserActivationLookup = func(string) (*models.LicenseUser, error) {
		t.Fatal("restore_user_activation must reject missing confirmation before lookup")
		return nil, nil
	}
	t.Cleanup(func() { mcpRestoreUserActivationLookup = original })

	result, err := restoreUserActivationTool().call(context.Background(), mcpAdminOperationsPrincipal("owner-a"), toolCallRequest(`{"user_id":"user-1","reason":"restore"}`))
	require.NoError(t, err)
	require.True(t, result.IsError)
	require.Equal(t, ErrToolConfirmationRequired.Error(), toolErrorText(t, result))
}

func TestRestoreUserActivationDelegatesOwnershipAndAudits(t *testing.T) {
	originalLookup := mcpRestoreUserActivationLookup
	originalOwns := mcpRestoreUserActivationOwnsApp
	originalRestore := mcpRestoreUserActivation
	originalAudit := mcpRestoreUserActivationAudit
	t.Cleanup(func() {
		mcpRestoreUserActivationLookup = originalLookup
		mcpRestoreUserActivationOwnsApp = originalOwns
		mcpRestoreUserActivation = originalRestore
		mcpRestoreUserActivationAudit = originalAudit
	})
	user := &models.LicenseUser{UserID: "user-1", AppID: "app-1", Username: "frozen-user", Status: models.UserStatusFrozen}
	mcpRestoreUserActivationLookup = func(userID string) (*models.LicenseUser, error) {
		require.Equal(t, "user-1", userID)
		return user, nil
	}
	mcpRestoreUserActivationOwnsApp = func(userID, appID string) bool {
		require.Equal(t, "owner-a", userID)
		require.Equal(t, "app-1", appID)
		return true
	}
	mcpRestoreUserActivation = func(got *models.LicenseUser) (string, error) {
		require.Same(t, user, got)
		return models.UserStatusActive, nil
	}
	var audit *models.OperationLog
	mcpRestoreUserActivationAudit = func(log *models.OperationLog) error {
		audit = log
		return nil
	}

	result, err := restoreUserActivationTool().call(context.Background(), mcpAdminOperationsPrincipal("owner-a"), toolCallRequest(`{"user_id":"user-1","confirm":true,"reason":"restore after review"}`))
	require.NoError(t, err)
	require.False(t, result.IsError)
	require.JSONEq(t, `{"restored":true,"user_id":"user-1","status":"active"}`, toolErrorText(t, result))
	require.NotNil(t, audit)
	require.Equal(t, "app-1", audit.AppID)
	require.Equal(t, "license_user", audit.Module)
	require.Equal(t, "unfreeze", audit.Action)
	require.Contains(t, audit.Detail, "restore after review")
}

func TestRestoreUserActivationRejectsScopeAndStateConflicts(t *testing.T) {
	originalLookup := mcpRestoreUserActivationLookup
	originalOwns := mcpRestoreUserActivationOwnsApp
	t.Cleanup(func() {
		mcpRestoreUserActivationLookup = originalLookup
		mcpRestoreUserActivationOwnsApp = originalOwns
	})
	mcpRestoreUserActivationLookup = func(string) (*models.LicenseUser, error) {
		return &models.LicenseUser{UserID: "user-1", AppID: "app-1", Status: models.UserStatusActive}, nil
	}
	mcpRestoreUserActivationOwnsApp = func(string, string) bool { return true }
	result, err := restoreUserActivationTool().call(context.Background(), mcpAdminOperationsPrincipal("owner-a"), toolCallRequest(`{"user_id":"user-1","confirm":true,"reason":"restore"}`))
	require.NoError(t, err)
	require.Equal(t, ErrToolRestoreUserActivationConflict.Error(), toolErrorText(t, result))

	mcpRestoreUserActivationLookup = func(string) (*models.LicenseUser, error) {
		return &models.LicenseUser{UserID: "user-1", AppID: "app-1", Status: models.UserStatusFrozen}, nil
	}
	mcpRestoreUserActivationOwnsApp = func(string, string) bool { return false }
	result, err = restoreUserActivationTool().call(context.Background(), mcpAdminOperationsPrincipal("owner-a"), toolCallRequest(`{"user_id":"user-1","confirm":true,"reason":"restore"}`))
	require.NoError(t, err)
	require.Equal(t, ErrToolAppNotAuthorized.Error(), toolErrorText(t, result))

	mcpRestoreUserActivationOwnsApp = func(string, string) bool { return true }
	mcpRestoreUserActivation = func(*models.LicenseUser) (string, error) { return "", services.ErrLicenseUserManagementNotFrozen }
	result, err = restoreUserActivationTool().call(context.Background(), mcpAdminOperationsPrincipal("owner-a"), toolCallRequest(`{"user_id":"user-1","confirm":true,"reason":"restore"}`))
	require.NoError(t, err)
	require.Equal(t, ErrToolRestoreUserActivationConflict.Error(), toolErrorText(t, result))
}

func TestRestoreUserActivationMapsLookupAndServiceFailures(t *testing.T) {
	originalLookup := mcpRestoreUserActivationLookup
	t.Cleanup(func() { mcpRestoreUserActivationLookup = originalLookup })
	mcpRestoreUserActivationLookup = func(string) (*models.LicenseUser, error) { return nil, gorm.ErrRecordNotFound }
	result, err := restoreUserActivationTool().call(context.Background(), mcpAdminOperationsPrincipal("owner-a"), toolCallRequest(`{"user_id":"missing","confirm":true,"reason":"restore"}`))
	require.NoError(t, err)
	require.Equal(t, ErrToolUserNotFound.Error(), toolErrorText(t, result))

	mcpRestoreUserActivationLookup = func(string) (*models.LicenseUser, error) { return nil, errors.New("database unavailable") }
	result, err = restoreUserActivationTool().call(context.Background(), mcpAdminOperationsPrincipal("owner-a"), toolCallRequest(`{"user_id":"user-1","confirm":true,"reason":"restore"}`))
	require.NoError(t, err)
	require.Equal(t, ErrToolRestoreUserActivationUnavailable.Error(), toolErrorText(t, result))
}
