package mcp

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"
	"hexlm/database/models"
)

func TestWithPrincipalCopiesAuthorizedAppIDs(t *testing.T) {
	apps := []string{"app-a"}
	ctx := WithPrincipal(context.Background(), Principal{
		OwnerType:        models.MCPTokenOwnerTypeAgent,
		Role:             models.UserRoleAgent,
		AgentID:          "agent-a",
		AgentOwnerUserID: "owner-a",
		AuthorizedAppIDs: apps,
	})
	apps[0] = "app-mutated"

	principal, ok := PrincipalFromContext(ctx)
	require.True(t, ok)
	require.Equal(t, []string{"app-a"}, principal.AuthorizedAppIDs)

	principal.AuthorizedAppIDs[0] = "app-local-mutation"
	stored, ok := PrincipalFromContext(ctx)
	require.True(t, ok)
	require.Equal(t, []string{"app-a"}, stored.AuthorizedAppIDs)
}

func TestAgentScopeFromPrincipalCopiesAuthorizedAppIDs(t *testing.T) {
	principal := Principal{
		OwnerType:        models.MCPTokenOwnerTypeAgent,
		Role:             models.UserRoleAgent,
		AgentID:          "agent-a",
		AgentOwnerUserID: "owner-a",
		AuthorizedAppIDs: []string{"app-a"},
	}
	scope, ok := AgentScopeFromPrincipal(principal)
	require.True(t, ok)
	scope.AuthorizedAppIDs[0] = "app-mutated"
	require.Equal(t, []string{"app-a"}, principal.AuthorizedAppIDs)
}
