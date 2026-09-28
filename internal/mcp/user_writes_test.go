package mcp

import (
	"testing"

	"hexlm/database/models"
	"hexlm/internal/kit"
	"hexlm/internal/services"

	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func requirePassword(t *testing.T, db *gorm.DB, appID, endUserID, password string, want bool) {
	t.Helper()
	identities := services.NewIdentityService(db)
	identity, err := identities.Get(appID, endUserID)
	require.NoError(t, err)
	ok, err := identities.VerifyPassword(identity, password)
	require.NoError(t, err)
	require.Equal(t, want, ok)
}

func grant(t *testing.T, db *gorm.DB, agentID string, grants ...string) {
	t.Helper()
	require.NoError(t, db.Model(&models.Agent{}).Where("agent_id = ?", agentID).Update("granted_cfg", models.StringArray(grants)).Error)
}

func TestResetPasswordNeedsTheGrantAndReachesOnlyTheAgentsCustomers(t *testing.T) {
	db := setupMCPScopeTestDB(t)
	f := seedMCPScope(t, db)
	allowMCPAgentWritesForTest(t)
	agent := mcpAgentPrincipal("agent-a", "line-1")

	// Without UserPwdReset the agent is refused before anything is looked up or changed.
	requireMCPError(t, callMCPTool(t, resetPasswordTool(), agent, `{"user_id":"`+f.mine+`"}`), ErrToolGrantMissing)
	requirePassword(t, db, "line-1", f.mine, "Correct-Horse-9", true)

	grant(t, db, "agent-a", models.AgentGrantUserPwdReset)
	var reset resetPasswordResult
	decodeMCPResult(t, callMCPTool(t, resetPasswordTool(), agent, `{"user_id":"`+f.mine+`"}`), &reset)
	require.True(t, reset.Reset)
	require.Equal(t, f.mine, reset.UserID)
	require.NoError(t, kit.ValidateAccountPassword(reset.NewPassword))
	requirePassword(t, db, "line-1", f.mine, reset.NewPassword, true)
	requirePassword(t, db, "line-1", f.mine, "Correct-Horse-9", false)

	// Another agent's customer, the store's customer and his customer outside his lines are not found.
	for _, id := range []string{f.theirs, f.store, f.second} {
		requireMCPError(t, callMCPTool(t, resetPasswordTool(), agent, `{"user_id":"`+id+`"}`), ErrToolUserNotFound)
	}
	requirePassword(t, db, "line-1", f.theirs, "Correct-Horse-9", true)

	// The owner needs no grant; a card sign-in identity has no password to reset.
	decodeMCPResult(t, callMCPTool(t, resetPasswordTool(), mcpOwnerPrincipal("owner-a"), `{"user_id":"`+f.store+`"}`), &reset)
	requirePassword(t, db, "line-1", f.store, reset.NewPassword, true)
	requireMCPError(t, callMCPTool(t, resetPasswordTool(), mcpOwnerPrincipal("owner-a"), `{"user_id":"`+f.cardUser+`"}`), ErrToolResetPasswordNotAccount)
	requireMCPError(t, callMCPTool(t, resetPasswordTool(), mcpOwnerPrincipal("owner-b"), `{"user_id":"`+f.store+`"}`), ErrToolUserNotFound)
	requireMCPError(t, callMCPTool(t, resetPasswordTool(), agent, `{"user_id":"`+f.mine+`","new_password":"Chosen-Pass-1"}`), ErrToolResetPasswordInvalidArguments)

	// Switching the grant off takes effect on the next call.
	grant(t, db, "agent-a")
	requireMCPError(t, callMCPTool(t, resetPasswordTool(), agent, `{"user_id":"`+f.mine+`"}`), ErrToolGrantMissing)

	// Both resets are in the operation log with their operator; the owner's log includes the agent's.
	logs := operationLogs(t, db, "end_user", "reset_password")
	require.Len(t, logs, 2)
	require.Equal(t, "agent-a", logs[0].UserID)
	require.Equal(t, "line-1", logs[0].AppID)
	require.Equal(t, f.mine, logs[0].TargetID)
	require.Equal(t, "重置口令（MCP）", logs[0].Detail)
	require.Equal(t, "owner-a", logs[1].UserID)
	ownerLog, err := services.NewLogManagementService(db).ListOperationLogs("owner-a", services.OperationLogFilters{Module: "end_user"}, 1, 20)
	require.NoError(t, err)
	require.EqualValues(t, 2, ownerLog.Total)
	operators := map[string]string{}
	for _, item := range ownerLog.Items {
		operators[item.UserID] = item.OperatorRole
	}
	require.Equal(t, map[string]string{"agent-a": models.UserRoleAgent, "owner-a": ""}, operators)
}

func TestCreateUserIsOwnerOnlyAndCreatesAnAccountWithoutEntitlement(t *testing.T) {
	db := setupMCPScopeTestDB(t)
	seedMCPScope(t, db)
	owner := mcpOwnerPrincipal("owner-a")

	var created createUserResult
	decodeMCPResult(t, callMCPTool(t, createUserTool(), owner, `{"app_id":"line-1","user_name":"fresh","email":"fresh@example.test"}`), &created)
	require.Equal(t, "line-1", created.User.AppID)
	require.Equal(t, models.EndUserModeAccount, created.User.Mode)
	require.Equal(t, services.EndUserStateExpired, created.User.State)
	require.Nil(t, created.User.Entitlement.ExpiresAt)
	require.Zero(t, created.User.Entitlement.CoinBalance)
	require.NotEqual(t, "fresh@example.test", created.User.EmailMasked)
	require.NoError(t, kit.ValidateAccountPassword(created.Password))
	requirePassword(t, db, "line-1", created.User.ID, created.Password, true)

	// A password the owner chooses is not echoed back.
	var chosen createUserResult
	result := callMCPTool(t, createUserTool(), owner, `{"app_id":"line-1","user_name":"chosen","password":"Chosen-Pass-1"}`)
	decodeMCPResult(t, result, &chosen)
	require.Empty(t, chosen.Password)
	require.NotContains(t, toolErrorText(t, result), "Chosen-Pass-1")

	requireMCPError(t, callMCPTool(t, createUserTool(), owner, `{"app_id":"line-1","user_name":"fresh"}`), ErrToolCreateUserConflict)
	requireMCPError(t, callMCPTool(t, createUserTool(), owner, `{"app_id":"other-line","user_name":"elsewhere"}`), ErrToolAppNotAuthorized)
	requireMCPError(t, callMCPTool(t, createUserTool(), owner, `{"app_id":"line-1"}`), ErrToolCreateUserInvalidArguments)
	requireMCPError(t, callMCPTool(t, createUserTool(), owner, `{"app_id":"line-1","user_name":"weak","password":"weakpass"}`), ErrToolPasswordPolicy)
	requireMCPError(t, callMCPTool(t, createUserTool(), owner, `{"app_id":"line-1","user_name":"rich","balance_time":60}`), ErrToolCreateUserInvalidArguments)

	// Agents can no longer create accounts.
	requireMCPError(t, callMCPTool(t, createUserTool(), mcpAgentPrincipal("agent-a", "line-1"), `{"app_id":"line-1","user_name":"agent-made"}`), ErrToolNotAuthorized)

	logs := operationLogs(t, db, "end_user", "create")
	require.Len(t, logs, 2)
	require.Equal(t, "owner-a", logs[0].UserID)
	require.Equal(t, "新建账号（MCP）", logs[0].Detail)
}

func TestHoldAndReleaseUserUseEnforcementRecords(t *testing.T) {
	db := setupMCPScopeTestDB(t)
	f := seedMCPScope(t, db)
	owner := mcpOwnerPrincipal("owner-a")
	require.NoError(t, db.Create(&models.Session{
		SessionID: "session-store", AppID: "line-1", UserID: f.store, SessionToken: "token-store", Status: models.SessionStatusOnline,
	}).Error)

	// Holding cuts sessions, so it needs confirm:true and a reason.
	requireMCPError(t, callMCPTool(t, holdUserTool(), owner, `{"user_id":"`+f.store+`"}`), ErrToolConfirmationRequired)
	requireMCPError(t, callMCPTool(t, holdUserTool(), owner, `{"user_id":"`+f.store+`","confirm":true,"reason":" "}`), ErrToolConfirmationReason)

	var held holdUserResult
	decodeMCPResult(t, callMCPTool(t, holdUserTool(), owner, `{"user_id":"`+f.store+`","confirm":true,"reason":"chargeback"}`), &held)
	require.True(t, held.Held)
	require.NotNil(t, held.Hold)
	require.Equal(t, models.EnforceTagManualHold, held.Hold.TriggeredByTag)
	profile, err := services.NewEndUserAdminService(db).Profile("line-1", f.store, held.Hold.OccurredAt)
	require.NoError(t, err)
	require.True(t, profile.Held)
	var session models.Session
	require.NoError(t, db.Where("session_id = ?", "session-store").Take(&session).Error)
	require.NotEqual(t, models.SessionStatusOnline, session.Status)

	var released releaseUserResult
	decodeMCPResult(t, callMCPTool(t, releaseUserTool(), owner, `{"user_id":"`+f.store+`"}`), &released)
	require.True(t, released.Released)
	profile, err = services.NewEndUserAdminService(db).Profile("line-1", f.store, held.Hold.OccurredAt)
	require.NoError(t, err)
	require.False(t, profile.Held)
	requireMCPError(t, callMCPTool(t, releaseUserTool(), owner, `{"user_id":"`+f.store+`"}`), ErrToolReleaseUserNotHeld)

	requireMCPError(t, callMCPTool(t, holdUserTool(), owner, `{"user_id":"`+f.stranger+`","confirm":true,"reason":"x"}`), ErrToolUserNotFound)
	for _, definition := range []ToolDefinition{holdUserTool(), releaseUserTool()} {
		requireMCPError(t, callMCPTool(t, definition, mcpAgentPrincipal("agent-a", "line-1"), `{"user_id":"`+f.mine+`","confirm":true,"reason":"x"}`), ErrToolNotAuthorized)
	}

	holds := operationLogs(t, db, "end_user", "hold")
	require.Len(t, holds, 1)
	require.Equal(t, "人工冻结：chargeback（MCP）", holds[0].Detail)
	require.Len(t, operationLogs(t, db, "end_user", "release"), 1)
}
