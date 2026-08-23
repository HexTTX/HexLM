/******************************************************************************
 *  File: internal/services/mcp_token_service_test.go
 *  Description: Unit tests for mcp_token_service module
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

package services

import (
	"encoding/base64"
	"strings"
	"testing"
	"time"

	"hexlm/database/models"
	"hexlm/internal/kit"

	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func setupMCPTokenServiceTestDB(t *testing.T) *gorm.DB {
	t.Helper()

	db, err := gorm.Open(sqlite.Open("file:"+t.Name()+"?mode=memory&cache=shared"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&models.User{}, &models.Agent{}, &models.MCPToken{}))
	return db
}

func createMCPTokenOwner(t *testing.T, db *gorm.DB, userID string) {
	t.Helper()
	require.NoError(t, db.Create(&models.User{
		UserID:       userID,
		Username:     userID,
		PasswordHash: "hash",
		Role:         models.UserRoleAdmin,
		Status:       models.AdminAccountStatusEnabled,
	}).Error)
}

func createMCPTokenAgent(t *testing.T, db *gorm.DB, agentID string, authorizedApps []string) {
	t.Helper()
	require.NoError(t, db.Create(&models.Agent{
		AgentID:        agentID,
		Name:           "MCP agent " + agentID,
		UserID:         "admin-owner",
		Username:       agentID,
		PasswordHash:   "hash",
		Status:         models.AgentStatusActive,
		AuthorizedApps: models.StringArray(authorizedApps),
	}).Error)
}

func TestMCPTokenServiceIssueStoresOnlyOneWayVerifier(t *testing.T) {
	db := setupMCPTokenServiceTestDB(t)
	createMCPTokenOwner(t, db, "mcp-owner")
	service := NewMCPTokenService(db)

	issued, err := service.Issue(MCPTokenIssueInput{
		OwnerUserID:     "mcp-owner",
		Name:            "Local assistant",
		PermissionLevel: models.MCPTokenPermissionReadOnly,
		ExpiresAt:       time.Now().Add(90 * 24 * time.Hour),
	})
	require.NoError(t, err)
	require.NotEmpty(t, issued.Token.ID)
	require.True(t, strings.HasPrefix(issued.Plaintext, MCPTokenSecretPrefix))
	require.Equal(t, issued.Plaintext[:MCPTokenPublicPrefixLength], issued.Token.Prefix)

	rawSecret, err := base64.RawURLEncoding.DecodeString(strings.TrimPrefix(issued.Plaintext, MCPTokenSecretPrefix))
	require.NoError(t, err)
	require.Len(t, rawSecret, MCPTokenSecretBytes)

	var stored models.MCPToken
	require.NoError(t, db.Where("token_id = ?", issued.Token.ID).First(&stored).Error)
	require.NotEqual(t, issued.Plaintext, stored.TokenHash)
	require.NotEqual(t, issued.Plaintext, stored.Prefix)
	require.Equal(t, kit.MCPTokenHash(issued.Plaintext), stored.TokenHash)
	require.Equal(t, issued.Token.Prefix, stored.Prefix)

	listed, err := service.ListByOwner("mcp-owner")
	require.NoError(t, err)
	require.Len(t, listed, 1)
	require.Equal(t, issued.Token, listed[0])
}

func TestMCPTokenServiceIssueRejectsInvalidInput(t *testing.T) {
	db := setupMCPTokenServiceTestDB(t)
	createMCPTokenOwner(t, db, "mcp-owner")
	service := NewMCPTokenService(db)

	validInput := MCPTokenIssueInput{
		OwnerUserID:     "mcp-owner",
		Name:            "Production automation",
		PermissionLevel: models.MCPTokenPermissionOperations,
		ExpiresAt:       time.Now().Add(time.Hour),
	}
	testCases := []struct {
		name   string
		mutate func(*MCPTokenIssueInput)
		err    error
	}{
		{
			name: "unknown owner",
			mutate: func(input *MCPTokenIssueInput) {
				input.OwnerUserID = "missing-owner"
			},
			err: ErrMCPTokenOwnerNotFound,
		},
		{
			name: "empty name",
			mutate: func(input *MCPTokenIssueInput) {
				input.Name = ""
			},
			err: ErrMCPTokenInvalidInput,
		},
		{
			name: "control character in name",
			mutate: func(input *MCPTokenIssueInput) {
				input.Name = "Unsafe\nname"
			},
			err: ErrMCPTokenInvalidInput,
		},
		{
			name: "name too long",
			mutate: func(input *MCPTokenIssueInput) {
				input.Name = strings.Repeat("a", MCPTokenNameMaxRunes+1)
			},
			err: ErrMCPTokenInvalidInput,
		},
		{
			name: "invalid permission",
			mutate: func(input *MCPTokenIssueInput) {
				input.PermissionLevel = "admin"
			},
			err: ErrMCPTokenInvalidInput,
		},
		{
			name: "past expiration",
			mutate: func(input *MCPTokenIssueInput) {
				input.ExpiresAt = time.Now().Add(-time.Second)
			},
			err: ErrMCPTokenInvalidInput,
		},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			input := validInput
			testCase.mutate(&input)
			_, err := service.Issue(input)
			require.ErrorIs(t, err, testCase.err)
		})
	}
}

func TestMCPTokenServiceRejectsForgedExpiredAndRevokedSecrets(t *testing.T) {
	db := setupMCPTokenServiceTestDB(t)
	createMCPTokenOwner(t, db, "mcp-owner")
	service := NewMCPTokenService(db)

	issued, err := service.Issue(MCPTokenIssueInput{
		OwnerUserID:     "mcp-owner",
		Name:            "Runtime integration",
		PermissionLevel: models.MCPTokenPermissionOperations,
		ExpiresAt:       time.Now().Add(time.Hour),
	})
	require.NoError(t, err)

	active, err := service.FindActiveBySecret(issued.Plaintext, time.Now())
	require.NoError(t, err)
	require.Equal(t, issued.Token.ID, active.TokenID)

	forged := issued.Plaintext[:len(issued.Plaintext)-1] + "A"
	if forged == issued.Plaintext {
		forged = issued.Plaintext[:len(issued.Plaintext)-1] + "B"
	}
	_, err = service.FindActiveBySecret(forged, time.Now())
	require.ErrorIs(t, err, ErrMCPTokenInvalidSecret)

	expiredAt := time.Now().Add(-time.Second)
	require.NoError(t, db.Model(&models.MCPToken{}).Where("token_id = ?", issued.Token.ID).Update("expires_at", expiredAt).Error)
	_, err = service.FindActiveBySecret(issued.Plaintext, time.Now())
	require.ErrorIs(t, err, ErrMCPTokenInactive)

	require.NoError(t, db.Model(&models.MCPToken{}).Where("token_id = ?", issued.Token.ID).Update("expires_at", time.Now().Add(time.Hour)).Error)
	revoked, err := service.Revoke("mcp-owner", issued.Token.ID)
	require.NoError(t, err)
	require.NotNil(t, revoked.RevokedAt)

	_, err = service.FindActiveBySecret(issued.Plaintext, time.Now())
	require.ErrorIs(t, err, ErrMCPTokenInactive)

	revokedAgain, err := service.Revoke("mcp-owner", issued.Token.ID)
	require.NoError(t, err)
	require.NotNil(t, revokedAgain.RevokedAt)
}

func TestMCPTokenServiceTouchLastUsedIsThrottledAndFailsShut(t *testing.T) {
	db := setupMCPTokenServiceTestDB(t)
	createMCPTokenOwner(t, db, "mcp-owner")
	service := NewMCPTokenService(db)

	issued, err := service.Issue(MCPTokenIssueInput{
		OwnerUserID:     "mcp-owner",
		Name:            "Throttled integration",
		PermissionLevel: models.MCPTokenPermissionReadOnly,
		ExpiresAt:       time.Now().Add(time.Hour),
	})
	require.NoError(t, err)

	firstTouch := time.Now().UTC()
	require.NoError(t, service.TouchLastUsed(issued.Token.ID, firstTouch))
	var stored models.MCPToken
	require.NoError(t, db.Where("token_id = ?", issued.Token.ID).First(&stored).Error)
	require.NotNil(t, stored.LastUsedAt)
	require.WithinDuration(t, firstTouch, *stored.LastUsedAt, time.Millisecond)

	secondTouch := firstTouch.Add(MCPTokenTouchInterval / 2)
	require.NoError(t, service.TouchLastUsed(issued.Token.ID, secondTouch))
	require.NoError(t, db.Where("token_id = ?", issued.Token.ID).First(&stored).Error)
	require.WithinDuration(t, firstTouch, *stored.LastUsedAt, time.Millisecond)

	thirdTouch := firstTouch.Add(MCPTokenTouchInterval + time.Second)
	require.NoError(t, service.TouchLastUsed(issued.Token.ID, thirdTouch))
	require.NoError(t, db.Where("token_id = ?", issued.Token.ID).First(&stored).Error)
	require.WithinDuration(t, thirdTouch, *stored.LastUsedAt, time.Millisecond)

	_, err = service.Revoke("mcp-owner", issued.Token.ID)
	require.NoError(t, err)
	require.ErrorIs(t, service.TouchLastUsed(issued.Token.ID, thirdTouch.Add(time.Second)), ErrMCPTokenInactive)
}

func TestMCPTokenServiceScopesRevocationToOwner(t *testing.T) {
	db := setupMCPTokenServiceTestDB(t)
	createMCPTokenOwner(t, db, "mcp-owner-a")
	createMCPTokenOwner(t, db, "mcp-owner-b")
	service := NewMCPTokenService(db)

	issued, err := service.Issue(MCPTokenIssueInput{
		OwnerUserID:     "mcp-owner-a",
		Name:            "Owner isolated token",
		PermissionLevel: models.MCPTokenPermissionReadOnly,
		ExpiresAt:       time.Now().Add(time.Hour),
	})
	require.NoError(t, err)

	_, err = service.Revoke("mcp-owner-b", issued.Token.ID)
	require.ErrorIs(t, err, ErrMCPTokenNotFound)
	_, err = service.FindActiveBySecret(issued.Plaintext, time.Now())
	require.NoError(t, err)
}

func TestMCPTokenServiceSeparatesImmutableOwnerTypes(t *testing.T) {
	db := setupMCPTokenServiceTestDB(t)
	createMCPTokenOwner(t, db, "shared-owner")
	createMCPTokenAgent(t, db, "shared-owner", []string{"app-a", "app-b"})
	createMCPTokenAgent(t, db, "agent-only", []string{"app-c"})
	service := NewMCPTokenService(db)

	adminIssued, err := service.Issue(MCPTokenIssueInput{
		OwnerUserID:     "shared-owner",
		Name:            "Admin token",
		PermissionLevel: models.MCPTokenPermissionReadOnly,
		ExpiresAt:       time.Now().Add(time.Hour),
	})
	require.NoError(t, err)
	agentIssued, err := service.Issue(MCPTokenIssueInput{
		OwnerType:       models.MCPTokenOwnerTypeAgent,
		OwnerUserID:     "shared-owner",
		Name:            "Agent token",
		PermissionLevel: models.MCPTokenPermissionOperations,
		ExpiresAt:       time.Now().Add(time.Hour),
	})
	require.NoError(t, err)
	agentOnlyIssued, err := service.Issue(MCPTokenIssueInput{
		OwnerType:       models.MCPTokenOwnerTypeAgent,
		OwnerUserID:     "agent-only",
		Name:            "Agent-only token",
		PermissionLevel: models.MCPTokenPermissionReadOnly,
		ExpiresAt:       time.Now().Add(time.Hour),
	})
	require.NoError(t, err)

	adminTokens, err := service.ListByOwner("shared-owner")
	require.NoError(t, err)
	require.Equal(t, []MCPTokenMetadata{adminIssued.Token}, adminTokens)
	agentTokens, err := service.ListByOwnerType(models.MCPTokenOwnerTypeAgent, "shared-owner")
	require.NoError(t, err)
	require.Equal(t, []MCPTokenMetadata{agentIssued.Token}, agentTokens)

	_, subject, err := NewMCPAuthenticationService(db).Authenticate(agentIssued.Plaintext, time.Now())
	require.NoError(t, err)
	require.Equal(t, models.MCPTokenOwnerTypeAgent, subject.OwnerType)
	require.Equal(t, "shared-owner", subject.AgentID)
	require.Equal(t, models.UserRoleAgent, subject.Role)
	require.Equal(t, []string{"app-a", "app-b"}, subject.AuthorizedAppIDs)

	// A mismatched type must not fall back to agents when the declared admin
	// owner is absent, even if an agent with that ID exists.
	require.NoError(t, db.Model(&models.MCPToken{}).
		Where("token_id = ?", agentOnlyIssued.Token.ID).
		Update("owner_type", models.MCPTokenOwnerTypeAdmin).Error)
	_, _, err = NewMCPAuthenticationService(db).Authenticate(agentOnlyIssued.Plaintext, time.Now())
	require.ErrorIs(t, err, ErrMCPTokenInactive)

	revoked, err := service.RevokeByOwnerType(models.MCPTokenOwnerTypeAgent, "shared-owner", agentIssued.Token.ID)
	require.NoError(t, err)
	require.NotNil(t, revoked.RevokedAt)
	_, err = service.Revoke("shared-owner", agentIssued.Token.ID)
	require.ErrorIs(t, err, ErrMCPTokenNotFound)
}
