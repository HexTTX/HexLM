/******************************************************************************
 *  File: internal/services/admin_account_service_test.go
 *  Description: Unit tests for admin_account_service module
 *
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-07-06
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
	"errors"
	"testing"
	"time"

	"hexlm/database/core"
	"hexlm/database/models"

	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func setupAdminAccountServiceTestDB(t *testing.T) *gorm.DB {
	t.Helper()

	db, err := gorm.Open(sqlite.Open("file:"+t.Name()+"?mode=memory&cache=shared"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&models.User{}, &models.Session{}, &models.OperationLog{}, &models.MCPToken{}))
	return db
}

func TestAdminAccountServiceListAccountsIncludesAvatarMetadata(t *testing.T) {
	db := setupAdminAccountServiceTestDB(t)
	service := NewAdminAccountService(db)

	createdAt := time.Date(2026, 7, 1, 10, 18, 0, 0, time.UTC)
	lastLoginAt := time.Date(2026, 7, 5, 1, 48, 0, 0, time.UTC)
	user := models.User{
		UserID:       "admin-account-1",
		Username:     "admin",
		Email:        "admin@example.test",
		PasswordHash: "hash",
		Role:         models.UserRoleAdmin,
		CreatedAt:    createdAt,
		UpdatedAt:    createdAt.Add(24 * time.Hour),
		LastLoginAt:  &lastLoginAt,
	}
	require.NoError(t, db.Create(&user).Error)
	require.NoError(t, db.Create(&[]models.Session{
		{AppID: models.AdminConsoleAppID, UserID: user.UserID, SessionToken: "token-1", Status: models.SessionStatusOnline, LastHeartbeatAt: time.Now()},
		{AppID: models.AdminConsoleAppID, UserID: user.UserID, SessionToken: "token-2", Status: models.SessionStatusOffline, LastHeartbeatAt: time.Now()},
		{AppID: "app-1", UserID: user.UserID, SessionToken: "client-token", Status: models.SessionStatusOnline, LastHeartbeatAt: time.Now()},
	}).Error)

	result, err := service.ListAccounts(AdminAccountListFilters{})
	require.NoError(t, err)
	require.Equal(t, int64(1), result.Total)
	require.Len(t, result.Items, 1)

	account := result.Items[0]
	require.Equal(t, "admin-account-1", account.ID)
	require.Equal(t, "系统管理员", account.DisplayName)
	require.Equal(t, "super_admin", account.Role)
	require.Equal(t, "enabled", account.Status)
	require.Equal(t, "verified", account.EmailState)
	require.Equal(t, int64(1), account.ActiveSessions)
	require.Equal(t, "正常", account.PasswordState)
	require.Equal(t, "无", account.LockedReason)
	require.Equal(t, user.AvatarSeed, account.Avatar.Seed)
	require.Equal(t, user.AvatarColor, account.Avatar.Color)
	require.Equal(t, user.AvatarInitials, account.Avatar.Initials)
}

func TestAdminAccountServiceListAccountsFilters(t *testing.T) {
	db := setupAdminAccountServiceTestDB(t)
	service := NewAdminAccountService(db)

	require.NoError(t, db.Create(&[]models.User{
		{
			UserID:       "account-enabled-admin",
			Username:     "alice",
			Email:        "alice@example.test",
			PasswordHash: "hash",
			Role:         models.UserRoleAdmin,
			DisplayName:  "Alice Admin",
			Status:       models.AdminAccountStatusEnabled,
		},
		{
			UserID:       "account-locked-auditor",
			Username:     "bob",
			Email:        "bob@example.test",
			PasswordHash: "hash",
			Role:         models.UserRoleAuditor,
			DisplayName:  "Audit Bob",
			Status:       models.AdminAccountStatusLocked,
		},
	}).Error)

	result, err := service.ListAccounts(AdminAccountListFilters{
		Keyword: "audit",
		Role:    models.UserRoleAuditor,
		Status:  models.AdminAccountStatusLocked,
	})
	require.NoError(t, err)
	require.Equal(t, int64(1), result.Total)
	require.Equal(t, "account-locked-auditor", result.Items[0].ID)
	require.Equal(t, models.UserRoleAuditor, result.Items[0].Role)
	require.Equal(t, models.AdminAccountStatusLocked, result.Items[0].Status)
}

func TestAdminAccountServiceListAccountsWithoutFiltersReturnsAllRolesAndStatuses(t *testing.T) {
	db := setupAdminAccountServiceTestDB(t)
	service := NewAdminAccountService(db)

	require.NoError(t, db.Create(&[]models.User{
		{
			UserID:       "account-super-admin",
			Username:     "HexTTX",
			Email:        "hexttx@example.test",
			PasswordHash: "hash",
			Role:         models.UserRoleSuperAdmin,
			Status:       models.AdminAccountStatusEnabled,
		},
		{
			UserID:       "account-admin",
			Username:     "alice",
			Email:        "alice@example.test",
			PasswordHash: "hash",
			Role:         models.UserRoleAdmin,
			Status:       models.AdminAccountStatusDisabled,
		},
		{
			UserID:       "account-auditor",
			Username:     "bob",
			Email:        "bob@example.test",
			PasswordHash: "hash",
			Role:         models.UserRoleAuditor,
			Status:       models.AdminAccountStatusLocked,
		},
	}).Error)

	result, err := service.ListAccounts(AdminAccountListFilters{})
	require.NoError(t, err)
	require.Equal(t, int64(3), result.Total)
	require.ElementsMatch(t, []string{"account-super-admin", "account-admin", "account-auditor"}, []string{
		result.Items[0].ID,
		result.Items[1].ID,
		result.Items[2].ID,
	})
}

func TestAdminAccountServiceGetAccountReturnsStoredMetadata(t *testing.T) {
	db := setupAdminAccountServiceTestDB(t)
	service := NewAdminAccountService(db)

	lastFailed := time.Date(2026, 7, 5, 1, 48, 0, 0, time.UTC)
	require.NoError(t, db.Create(&models.User{
		UserID:              "account-detail",
		Username:            "detail",
		Email:               "",
		PasswordHash:        "hash",
		Role:                models.UserRoleReadonlyOps,
		DisplayName:         "Detail User",
		Status:              models.AdminAccountStatusDisabled,
		EmailState:          models.AdminAccountEmailStateMissing,
		FailedLoginCount:    2,
		LastFailedLoginAt:   &lastFailed,
		LastFailedLoginIP:   "10.0.0.8",
		LockedReason:        "manual",
		Note:                "readonly note",
		ForcePasswordChange: true,
	}).Error)

	account, err := service.GetAccount("account-detail")
	require.NoError(t, err)
	require.Equal(t, "Detail User", account.DisplayName)
	require.Equal(t, models.UserRoleReadonlyOps, account.Role)
	require.Equal(t, models.AdminAccountStatusDisabled, account.Status)
	require.Equal(t, models.AdminAccountEmailStateMissing, account.EmailState)
	require.Equal(t, 2, account.FailedLoginCount)
	require.Equal(t, "manual", account.LockedReason)
	require.Equal(t, "readonly note", account.Note)
	require.Equal(t, "2026-07-05 01:48", account.LastFailedLogin)
}

func TestAdminAccountServiceCreateUpdateDeleteWritesOperationLogs(t *testing.T) {
	db := setupAdminAccountServiceTestDB(t)
	service := NewAdminAccountService(db)
	require.NoError(t, db.Create(&models.User{
		UserID:       "admin-root",
		Username:     "root",
		PasswordHash: "hash",
		Role:         models.UserRoleSuperAdmin,
		Status:       models.AdminAccountStatusEnabled,
	}).Error)

	created, err := service.CreateAccount(AdminAccountCreateInput{
		Username:    "operator",
		Password:    "Secret123",
		DisplayName: "Operator",
		Email:       "operator@example.test",
		Role:        models.UserRoleAdmin,
		Status:      models.AdminAccountStatusEnabled,
		Note:        "created note",
	}, AdminAccountOperationContext{UserID: "admin-root", IP: "127.0.0.1", UserAgent: "test"})
	require.NoError(t, err)
	require.Equal(t, "operator", created.Username)
	require.Equal(t, "Operator", created.DisplayName)

	var stored models.User
	require.NoError(t, db.Where("user_id = ?", created.ID).First(&stored).Error)
	require.NotEqual(t, "Secret123", stored.PasswordHash)
	require.Equal(t, models.AdminAccountEmailStateVerified, stored.EmailState)

	newEmail := "operator-new@example.test"
	updated, err := service.UpdateAccount(created.ID, AdminAccountUpdateInput{Email: &newEmail}, AdminAccountOperationContext{UserID: "admin-root"})
	require.NoError(t, err)
	require.Equal(t, models.AdminAccountEmailStatePending, updated.EmailState)

	updated, err = service.UpdateAccount(created.ID, AdminAccountUpdateInput{Email: &newEmail}, AdminAccountOperationContext{UserID: "admin-root"})
	require.NoError(t, err)
	require.Equal(t, models.AdminAccountEmailStatePending, updated.EmailState)

	displayName := "Operator Renamed"
	status := models.AdminAccountStatusLocked
	note := "updated note"
	updated, err = service.UpdateAccount(created.ID, AdminAccountUpdateInput{
		DisplayName: &displayName,
		Status:      &status,
		Note:        &note,
	}, AdminAccountOperationContext{UserID: "admin-root", IP: "127.0.0.1", UserAgent: "test"})
	require.NoError(t, err)
	require.Equal(t, displayName, updated.DisplayName)
	require.Equal(t, status, updated.Status)
	require.Equal(t, note, updated.Note)

	require.NoError(t, service.DeleteAccount(created.ID, AdminAccountOperationContext{UserID: "admin-root", IP: "127.0.0.1", UserAgent: "test"}))
	require.Error(t, db.Where("user_id = ?", created.ID).First(&models.User{}).Error)

	var logCount int64
	require.NoError(t, db.Model(&models.OperationLog{}).Where("module = ? AND target_id = ?", "account", created.ID).Count(&logCount).Error)
	require.Equal(t, int64(5), logCount)
}

func TestAdminAccountServiceRejectsNonSuperAdminWriteOperations(t *testing.T) {
	cases := []struct {
		name   string
		action func(service *AdminAccountService, ctx AdminAccountOperationContext) error
	}{
		{
			name: "create",
			action: func(service *AdminAccountService, ctx AdminAccountOperationContext) error {
				_, err := service.CreateAccount(AdminAccountCreateInput{Username: "forbidden-created", Password: "Secret123", Role: models.UserRoleAdmin, Status: models.AdminAccountStatusEnabled}, ctx)
				return err
			},
		},
		{
			name: "update",
			action: func(service *AdminAccountService, ctx AdminAccountOperationContext) error {
				name := "Forbidden Update"
				_, err := service.UpdateAccount("account-target", AdminAccountUpdateInput{DisplayName: &name}, ctx)
				return err
			},
		},
		{
			name: "delete",
			action: func(service *AdminAccountService, ctx AdminAccountOperationContext) error {
				return service.DeleteAccount("account-target", ctx)
			},
		},
		{
			name: "reset password",
			action: func(service *AdminAccountService, ctx AdminAccountOperationContext) error {
				return service.ResetPassword("account-target", "NewSecret123", ctx)
			},
		},
		{
			name: "force password change",
			action: func(service *AdminAccountService, ctx AdminAccountOperationContext) error {
				return service.SetForcePasswordChange("account-target", false, ctx)
			},
		},
		{
			name: "unlock",
			action: func(service *AdminAccountService, ctx AdminAccountOperationContext) error {
				return service.UnlockAccount("account-target", ctx)
			},
		},
		{
			name: "send verification email",
			action: func(service *AdminAccountService, ctx AdminAccountOperationContext) error {
				return service.SendVerificationEmail("account-target", ctx)
			},
		},
		{
			name: "revoke all sessions",
			action: func(service *AdminAccountService, ctx AdminAccountOperationContext) error {
				_, err := service.RevokeAllAccountSessions("account-target", ctx)
				return err
			},
		},
		{
			name: "revoke one session",
			action: func(service *AdminAccountService, ctx AdminAccountOperationContext) error {
				return service.RevokeAccountSession("account-target", "session-target", ctx)
			},
		},
	}

	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			db := setupAdminAccountServiceTestDB(t)
			service := NewAdminAccountService(db)
			seedAdminAccountAuthorizationServiceTestData(t, db)

			err := testCase.action(service, AdminAccountOperationContext{UserID: "admin-operator"})
			require.EqualError(t, err, "admin account management requires super-admin")
			assertAdminAccountAuthorizationServiceTargetUnchanged(t, db)
		})
	}
}

func TestAdminAccountServiceRejectsNonSuperAdminBeforeInputValidation(t *testing.T) {
	db := setupAdminAccountServiceTestDB(t)
	service := NewAdminAccountService(db)
	seedAdminAccountAuthorizationServiceTestData(t, db)
	ctx := AdminAccountOperationContext{UserID: "admin-operator"}

	_, err := service.CreateAccount(AdminAccountCreateInput{Username: "", Password: "weak"}, ctx)
	require.ErrorIs(t, err, ErrAdminAccountForbidden)

	err = service.ResetPassword("account-target", "weak", ctx)
	require.ErrorIs(t, err, ErrAdminAccountForbidden)
	assertAdminAccountAuthorizationServiceTargetUnchanged(t, db)
}

func TestAdminAccountServicePreservesLastEnabledSuperAdmin(t *testing.T) {
	db := setupAdminAccountServiceTestDB(t)
	service := NewAdminAccountService(db)
	require.NoError(t, db.Create(&models.User{
		UserID: "admin-root", Username: "root", PasswordHash: "root-hash", Role: models.UserRoleSuperAdmin, Status: models.AdminAccountStatusEnabled,
	}).Error)

	role := models.UserRoleAdmin
	_, err := service.UpdateAccount("admin-root", AdminAccountUpdateInput{Role: &role}, AdminAccountOperationContext{UserID: "admin-root"})
	require.EqualError(t, err, "cannot remove last enabled super-admin")

	status := models.AdminAccountStatusDisabled
	_, err = service.UpdateAccount("admin-root", AdminAccountUpdateInput{Status: &status}, AdminAccountOperationContext{UserID: "admin-root"})
	require.EqualError(t, err, "cannot remove last enabled super-admin")

	var stored models.User
	require.NoError(t, db.Where("user_id = ?", "admin-root").First(&stored).Error)
	require.Equal(t, models.UserRoleSuperAdmin, stored.Role)
	require.Equal(t, models.AdminAccountStatusEnabled, stored.Status)

	var logCount int64
	require.NoError(t, db.Model(&models.OperationLog{}).Where("module = ?", "account").Count(&logCount).Error)
	require.Zero(t, logCount)
}

func TestAdminAccountServicePreservesLegacyRootSuperAdmin(t *testing.T) {
	db := setupAdminAccountServiceTestDB(t)
	service := NewAdminAccountService(db)
	require.NoError(t, db.Create(&models.User{
		UserID: "legacy-root", Username: "admin", PasswordHash: "root-hash", Role: models.UserRoleAdmin, Status: models.AdminAccountStatusEnabled,
	}).Error)

	disabled := models.AdminAccountStatusDisabled
	_, err := service.UpdateAccount("legacy-root", AdminAccountUpdateInput{Status: &disabled}, AdminAccountOperationContext{UserID: "legacy-root"})
	require.ErrorIs(t, err, ErrAdminAccountCannotRemoveLastSuperAdmin)

	var stored models.User
	require.NoError(t, db.Where("user_id = ?", "legacy-root").First(&stored).Error)
	require.Equal(t, models.AdminAccountStatusEnabled, stored.Status)
}

func TestAdminAccountServiceRequireSuperAdminUsesPersistedStatus(t *testing.T) {
	db := setupAdminAccountServiceTestDB(t)
	service := NewAdminAccountService(db)
	require.NoError(t, db.Create(&[]models.User{
		{UserID: "super-disabled", Username: "disabled", PasswordHash: "hash", Role: models.UserRoleSuperAdmin, Status: models.AdminAccountStatusDisabled},
		{UserID: "super-locked", Username: "locked", PasswordHash: "hash", Role: models.UserRoleSuperAdmin, Status: models.AdminAccountStatusLocked},
		{UserID: "legacy-root", Username: "admin", PasswordHash: "hash", Role: models.UserRoleAdmin, Status: models.AdminAccountStatusEnabled},
	}).Error)

	require.ErrorIs(t, service.RequireSuperAdmin("super-disabled"), ErrAdminAccountForbidden)
	require.ErrorIs(t, service.RequireSuperAdmin("super-locked"), ErrAdminAccountForbidden)
	require.NoError(t, service.RequireSuperAdmin("legacy-root"))
}

func TestAdminAccountServicePreventsSelfDeleteUsingOperationContext(t *testing.T) {
	db := setupAdminAccountServiceTestDB(t)
	service := NewAdminAccountService(db)
	require.NoError(t, db.Create(&[]models.User{
		{UserID: "admin-root", Username: "root", PasswordHash: "root-hash", Role: models.UserRoleSuperAdmin, Status: models.AdminAccountStatusEnabled},
		{UserID: "admin-other", Username: "other", PasswordHash: "other-hash", Role: models.UserRoleSuperAdmin, Status: models.AdminAccountStatusEnabled},
	}).Error)

	err := service.DeleteAccount("admin-root", AdminAccountOperationContext{UserID: "admin-root"})
	require.ErrorIs(t, err, ErrAdminAccountCannotDeleteSelf)

	var root models.User
	require.NoError(t, db.Where("user_id = ?", "admin-root").First(&root).Error)
}

func seedAdminAccountAuthorizationServiceTestData(t *testing.T, db *gorm.DB) {
	t.Helper()
	require.NoError(t, db.Create(&[]models.User{
		{UserID: "admin-operator", Username: "operator", PasswordHash: "operator-hash", Role: models.UserRoleAdmin, Status: models.AdminAccountStatusEnabled},
		{UserID: "account-target", Username: "target", Email: "target@example.test", PasswordHash: "target-hash", Role: models.UserRoleSuperAdmin, Status: models.AdminAccountStatusLocked, ForcePasswordChange: true, FailedLoginCount: 3, LockedReason: "manual"},
	}).Error)
	require.NoError(t, db.Create(&models.Session{
		SessionID: "session-target", AppID: models.AdminConsoleAppID, UserID: "account-target", SessionToken: "session-target-token", Status: models.SessionStatusOnline, LastHeartbeatAt: time.Now(),
	}).Error)
}

func assertAdminAccountAuthorizationServiceTargetUnchanged(t *testing.T, db *gorm.DB) {
	t.Helper()
	var target models.User
	require.NoError(t, db.Where("user_id = ?", "account-target").First(&target).Error)
	require.Equal(t, "target-hash", target.PasswordHash)
	require.Equal(t, models.UserRoleSuperAdmin, target.Role)
	require.Equal(t, models.AdminAccountStatusLocked, target.Status)
	require.True(t, target.ForcePasswordChange)
	require.Equal(t, 3, target.FailedLoginCount)

	var session models.Session
	require.NoError(t, db.Where("session_id = ?", "session-target").First(&session).Error)
	require.Equal(t, models.SessionStatusOnline, session.Status)

	var logCount int64
	require.NoError(t, db.Model(&models.OperationLog{}).Where("module = ?", "account").Count(&logCount).Error)
	require.Zero(t, logCount)
}

func TestAdminAccountServiceListAccountAuditLogsFiltersTargetAccount(t *testing.T) {
	db := setupAdminAccountServiceTestDB(t)
	service := NewAdminAccountService(db)
	now := time.Date(2026, 7, 5, 1, 48, 0, 0, time.UTC)
	require.NoError(t, db.Create(&models.User{
		UserID: "operator-admin", Username: "operator", PasswordHash: "hash",
		Role: models.UserRoleSuperAdmin, Status: models.AdminAccountStatusEnabled,
	}).Error)
	require.NoError(t, db.Create(&models.User{
		UserID:       "account-target",
		Username:     "target",
		PasswordHash: "hash",
		Role:         models.UserRoleAdmin,
		Status:       models.AdminAccountStatusEnabled,
	}).Error)
	require.NoError(t, db.Create(&[]models.OperationLog{
		{
			LogID:     "account-log-new",
			CreatedAt: now,
			UserID:    "operator-admin",
			Module:    "account",
			Action:    "update",
			TargetID:  "account-target",
			Detail:    "更新账户: target",
			IP:        "127.0.0.1",
			UserAgent: "Mozilla/5.0",
			Success:   true,
		},
		{
			LogID:     "mcp-token-log",
			CreatedAt: now.Add(-30 * time.Minute),
			UserID:    "operator-admin",
			Module:    "account",
			Action:    "mcp_token_create",
			TargetID:  "mcp-token-target",
			Detail:    "创建 MCP Token: account_id=account-target, id=mcp-token-target, prefix=hlm_mcp_test",
			Success:   true,
		},
		{
			LogID:     "mcp-token-log-other-account",
			CreatedAt: now.Add(-45 * time.Minute),
			UserID:    "operator-admin",
			Module:    "account",
			Action:    "mcp_token_revoke",
			TargetID:  "mcp-token-other-target",
			Detail:    "撤销 MCP Token: account_id=other-account, id=mcp-token-other-target, prefix=hlm_mcp_other",
			Success:   true,
		},
		{
			LogID:     "account-log-old",
			CreatedAt: now.Add(-time.Hour),
			UserID:    "operator-admin",
			Module:    "account",
			Action:    "reset_password",
			TargetID:  "account-target",
			Detail:    "重置账户密码: target",
			IP:        "127.0.0.2",
			Success:   true,
		},
		{
			LogID:     "account-log-other-target",
			CreatedAt: now.Add(-2 * time.Hour),
			UserID:    "operator-admin",
			Module:    "account",
			Action:    "update",
			TargetID:  "other-account",
			Detail:    "更新账户: other",
			Success:   true,
		},
		{
			LogID:     "agent-log-same-target",
			CreatedAt: now.Add(-3 * time.Hour),
			UserID:    "operator-admin",
			Module:    "agent",
			Action:    "update",
			TargetID:  "account-target",
			Detail:    "更新代理",
			Success:   true,
		},
	}).Error)

	result, err := service.ListAccountAuditLogs("account-target", 10, AdminAccountOperationContext{UserID: "operator-admin"})
	require.NoError(t, err)
	require.Equal(t, int64(3), result.Total)
	require.Len(t, result.Items, 3)
	require.Equal(t, "account-log-new", result.Items[0].LogID)
	require.Equal(t, "mcp-token-log", result.Items[1].LogID)
	require.Equal(t, "account-log-old", result.Items[2].LogID)
}

func TestAdminAccountServiceMCPTokenLifecycleWritesSafeAuditEvents(t *testing.T) {
	db := setupAdminAccountServiceTestDB(t)
	service := NewAdminAccountService(db)
	require.NoError(t, db.Create(&[]models.User{
		{UserID: "admin-root", Username: "root", PasswordHash: "root-hash", Role: models.UserRoleSuperAdmin, Status: models.AdminAccountStatusEnabled},
		{UserID: "mcp-target", Username: "target", PasswordHash: "target-hash", Role: models.UserRoleAdmin, Status: models.AdminAccountStatusEnabled},
	}).Error)
	ctx := AdminAccountOperationContext{UserID: "admin-root", IP: "127.0.0.1", UserAgent: "test"}

	issued, err := service.IssueMCPToken("mcp-target", MCPTokenIssueInput{
		Name:            "Operational automation",
		PermissionLevel: models.MCPTokenPermissionOperations,
		ExpiresAt:       time.Now().Add(24 * time.Hour),
	}, ctx)
	require.NoError(t, err)
	require.NotEmpty(t, issued.Plaintext)

	listed, err := service.ListMCPTokenMetadata("mcp-target", ctx)
	require.NoError(t, err)
	require.Equal(t, []MCPTokenMetadata{issued.Token}, listed)

	revoked, err := service.RevokeMCPToken("mcp-target", issued.Token.ID, ctx)
	require.NoError(t, err)
	require.NotNil(t, revoked.RevokedAt)

	var stored models.MCPToken
	require.NoError(t, db.Where("token_id = ?", issued.Token.ID).First(&stored).Error)
	var logs []models.OperationLog
	require.NoError(t, db.Where("module = ? AND action IN ?", "account", []string{"mcp_token_create", "mcp_token_reveal", "mcp_token_view", "mcp_token_revoke"}).Find(&logs).Error)
	require.Len(t, logs, 4)
	logsByAction := make(map[string]models.OperationLog, len(logs))
	for _, log := range logs {
		logsByAction[log.Action] = log
		require.NotContains(t, log.Detail, issued.Plaintext)
		require.NotContains(t, log.Detail, stored.TokenHash)
	}
	require.Equal(t, issued.Token.ID, logsByAction["mcp_token_create"].TargetID)
	require.Equal(t, issued.Token.ID, logsByAction["mcp_token_reveal"].TargetID)
	require.Equal(t, "mcp-target", logsByAction["mcp_token_view"].TargetID)
	require.Equal(t, issued.Token.ID, logsByAction["mcp_token_revoke"].TargetID)
	for _, action := range []string{"mcp_token_create", "mcp_token_reveal", "mcp_token_revoke"} {
		require.Contains(t, logsByAction[action].Detail, "account_id=mcp-target")
		require.Contains(t, logsByAction[action].Detail, issued.Token.ID)
		require.Contains(t, logsByAction[action].Detail, issued.Token.Prefix)
	}
}

func TestAdminAccountServiceMCPTokenLifecycleRequiresSuperAdmin(t *testing.T) {
	db := setupAdminAccountServiceTestDB(t)
	service := NewAdminAccountService(db)
	seedAdminAccountAuthorizationServiceTestData(t, db)
	ctx := AdminAccountOperationContext{UserID: "admin-operator"}

	_, err := service.ListMCPTokenMetadata("account-target", ctx)
	require.ErrorIs(t, err, ErrAdminAccountForbidden)
	_, err = service.IssueMCPToken("account-target", MCPTokenIssueInput{}, ctx)
	require.ErrorIs(t, err, ErrAdminAccountForbidden)
	_, err = service.RevokeMCPToken("account-target", "missing-token", ctx)
	require.ErrorIs(t, err, ErrAdminAccountForbidden)
	assertAdminAccountAuthorizationServiceTargetUnchanged(t, db)
}

func TestAdminAccountServiceRejectsWeakAccountPasswords(t *testing.T) {
	db := setupAdminAccountServiceTestDB(t)
	service := NewAdminAccountService(db)
	require.NoError(t, db.Create(&models.User{
		UserID: "admin-root", Username: "root", PasswordHash: "root-hash", Role: models.UserRoleSuperAdmin, Status: models.AdminAccountStatusEnabled,
	}).Error)

	_, err := service.CreateAccount(AdminAccountCreateInput{
		Username: "weak-operator",
		Password: "secret123",
		Role:     models.UserRoleAdmin,
		Status:   models.AdminAccountStatusEnabled,
	}, AdminAccountOperationContext{UserID: "admin-root"})
	require.ErrorIs(t, err, ErrAdminAccountInvalidInput)
	require.Contains(t, err.Error(), "8-16 位")

	require.NoError(t, db.Create(&models.User{
		UserID:       "admin-weak-reset",
		Username:     "weak-reset",
		PasswordHash: hashAuthTestPassword(t, "OldSecret123"),
		Role:         models.UserRoleAdmin,
		Status:       models.AdminAccountStatusEnabled,
	}).Error)

	err = service.ResetPassword("admin-weak-reset", "Secret12345678901", AdminAccountOperationContext{UserID: "admin-root"})
	require.ErrorIs(t, err, ErrAdminAccountInvalidInput)
	require.Contains(t, err.Error(), "8-16 位")
}

func TestAdminAccountServiceDeleteAccountProtections(t *testing.T) {
	db := setupAdminAccountServiceTestDB(t)
	service := NewAdminAccountService(db)

	require.NoError(t, db.Create(&[]models.User{
		{UserID: "admin-root", Username: "root", PasswordHash: "hash", Role: models.UserRoleSuperAdmin, Status: models.AdminAccountStatusEnabled},
		{UserID: "admin-one", Username: "one", PasswordHash: "hash", Role: models.UserRoleAdmin, Status: models.AdminAccountStatusEnabled},
		{UserID: "audit-one", Username: "audit", PasswordHash: "hash", Role: models.UserRoleAuditor, Status: models.AdminAccountStatusEnabled},
	}).Error)

	err := service.DeleteAccount("admin-root", AdminAccountOperationContext{UserID: "admin-root"})
	require.ErrorIs(t, err, ErrAdminAccountCannotDeleteSelf)

	require.NoError(t, service.DeleteAccount("admin-one", AdminAccountOperationContext{UserID: "admin-root"}))

	err = service.DeleteAccount("missing", AdminAccountOperationContext{UserID: "admin-root"})
	require.True(t, errors.Is(err, ErrAdminAccountNotFound))
}

func TestAdminAccountServiceSecurityActions(t *testing.T) {
	db := setupAdminAccountServiceTestDB(t)
	service := NewAdminAccountService(db)

	require.NoError(t, db.Create(&models.User{
		UserID:       "admin-root",
		Username:     "root",
		PasswordHash: "hash",
		Role:         models.UserRoleSuperAdmin,
		Status:       models.AdminAccountStatusEnabled,
	}).Error)
	require.NoError(t, db.Create(&models.User{
		UserID:              "admin-security",
		Username:            "security",
		Email:               "security@example.test",
		PasswordHash:        hashAuthTestPassword(t, "OldSecret123"),
		Role:                models.UserRoleAdmin,
		Status:              models.AdminAccountStatusLocked,
		ForcePasswordChange: false,
		FailedLoginCount:    5,
		LockedReason:        "too many failures",
		LastFailedLoginIP:   "10.0.0.9",
	}).Error)

	require.NoError(t, service.SetForcePasswordChange("admin-security", true, AdminAccountOperationContext{UserID: "admin-root"}))
	require.NoError(t, service.ResetPassword("admin-security", "NewSecret123", AdminAccountOperationContext{UserID: "admin-root"}))
	cache := &recordingCache{}
	oldCache := core.Cache
	core.Cache = cache
	t.Cleanup(func() { core.Cache = oldCache })
	require.NoError(t, service.UnlockAccount("admin-security", AdminAccountOperationContext{UserID: "admin-root"}))
	require.Contains(t, cache.deleted, core.AdminCachePrefix+"admin-security")

	var user models.User
	require.NoError(t, db.Where("user_id = ?", "admin-security").First(&user).Error)
	require.Equal(t, models.AdminAccountStatusEnabled, user.Status)
	require.False(t, user.ForcePasswordChange)
	require.Zero(t, user.FailedLoginCount)
	require.Equal(t, "无", user.LockedReason)
	require.NotNil(t, user.PasswordChangedAt)
	require.True(t, NewAuthService(db).CheckPassword(user.PasswordHash, "NewSecret123"))

	var logCount int64
	require.NoError(t, db.Model(&models.OperationLog{}).Where("module = ? AND target_id = ?", "account", "admin-security").Count(&logCount).Error)
	require.Equal(t, int64(3), logCount)
}

func TestAdminAccountServiceSendVerificationEmailReturnsExplicitStatus(t *testing.T) {
	db := setupAdminAccountServiceTestDB(t)
	service := NewAdminAccountService(db)

	require.NoError(t, db.Create(&models.User{
		UserID:       "admin-root",
		Username:     "root",
		PasswordHash: "hash",
		Role:         models.UserRoleSuperAdmin,
		Status:       models.AdminAccountStatusEnabled,
	}).Error)
	require.NoError(t, db.Create(&models.User{
		UserID:       "admin-no-email",
		Username:     "no_email",
		PasswordHash: "hash",
		Role:         models.UserRoleAdmin,
		Status:       models.AdminAccountStatusEnabled,
	}).Error)
	require.ErrorIs(t, service.SendVerificationEmail("admin-no-email", AdminAccountOperationContext{UserID: "admin-root"}), ErrAdminAccountEmailMissing)

	require.NoError(t, db.Create(&models.User{
		UserID:       "admin-email",
		Username:     "has_email",
		Email:        "has@example.test",
		PasswordHash: "hash",
		Role:         models.UserRoleAdmin,
		Status:       models.AdminAccountStatusEnabled,
	}).Error)
	require.ErrorIs(t, service.SendVerificationEmail("admin-email", AdminAccountOperationContext{UserID: "admin-root"}), ErrAdminAccountEmailVerificationUnavailable)
}

func TestAdminAccountServiceAccountSessions(t *testing.T) {
	db := setupAdminAccountServiceTestDB(t)
	service := NewAdminAccountService(db)
	now := time.Date(2026, 7, 6, 2, 0, 0, 0, time.UTC)

	require.NoError(t, db.Create(&models.User{
		UserID:       "admin-root",
		Username:     "root",
		PasswordHash: "hash",
		Role:         models.UserRoleSuperAdmin,
		Status:       models.AdminAccountStatusEnabled,
	}).Error)
	require.NoError(t, db.Create(&models.User{
		UserID:       "admin-sessions",
		Username:     "sessions",
		PasswordHash: "hash",
		Role:         models.UserRoleAdmin,
		Status:       models.AdminAccountStatusEnabled,
	}).Error)
	require.NoError(t, db.Create(&[]models.Session{
		{SessionID: "session-account-a", AppID: models.AdminConsoleAppID, UserID: "admin-sessions", SessionToken: "account-token-a", DeviceID: "device-a", IP: "10.0.0.1", Status: models.SessionStatusOnline, LastHeartbeatAt: now},
		{SessionID: "session-account-b", AppID: models.AdminConsoleAppID, UserID: "admin-sessions", SessionToken: "account-token-b", DeviceID: "device-b", IP: "10.0.0.2", Status: models.SessionStatusOffline, LastHeartbeatAt: now.Add(-time.Hour)},
		{SessionID: "session-client", AppID: "app-1", UserID: "admin-sessions", SessionToken: "client-token", DeviceID: "client-device", IP: "10.0.0.3", Status: models.SessionStatusOnline, LastHeartbeatAt: now},
		{SessionID: "session-other", AppID: models.AdminConsoleAppID, UserID: "other", SessionToken: "account-token-other", Status: models.SessionStatusOnline, LastHeartbeatAt: now},
	}).Error)

	sessions, err := service.ListAccountSessions("admin-sessions", AdminAccountOperationContext{UserID: "admin-root"})
	require.NoError(t, err)
	require.Len(t, sessions, 2)
	require.Equal(t, "session-account-a", sessions[0].ID)
	require.Equal(t, "device-a", sessions[0].DeviceID)
	require.Equal(t, "内网地址", sessions[0].Location)
	require.Empty(t, sessions[0].Carrier)

	revoked, err := service.RevokeAllAccountSessions("admin-sessions", AdminAccountOperationContext{UserID: "admin-root"})
	require.NoError(t, err)
	require.Equal(t, int64(1), revoked)

	var onlineCount int64
	require.NoError(t, db.Model(&models.Session{}).Where("app_id = ? AND user_id = ? AND status = ?", models.AdminConsoleAppID, "admin-sessions", models.SessionStatusOnline).Count(&onlineCount).Error)
	require.Zero(t, onlineCount)

	var clientOnlineCount int64
	require.NoError(t, db.Model(&models.Session{}).Where("app_id = ? AND user_id = ? AND status = ?", "app-1", "admin-sessions", models.SessionStatusOnline).Count(&clientOnlineCount).Error)
	require.Equal(t, int64(1), clientOnlineCount)
}

func TestAdminAccountServiceSecurityChangesRevokeAdminSessions(t *testing.T) {
	db := setupAdminAccountServiceTestDB(t)
	oldCache := core.Cache
	cache := &recordingCache{}
	core.Cache = cache
	t.Cleanup(func() { core.Cache = oldCache })

	service := NewAdminAccountService(db)
	require.NoError(t, db.Create(&models.User{
		UserID:       "admin-security-revoke",
		Username:     "security_revoke",
		PasswordHash: "hash",
		Role:         models.UserRoleAdmin,
		Status:       models.AdminAccountStatusEnabled,
	}).Error)
	require.NoError(t, db.Create(&models.User{
		UserID:       "admin-root",
		Username:     "root",
		PasswordHash: "hash",
		Role:         models.UserRoleSuperAdmin,
		Status:       models.AdminAccountStatusEnabled,
	}).Error)
	now := time.Now()
	require.NoError(t, db.Create(&[]models.Session{
		{SessionID: "session-disable", AppID: models.AdminConsoleAppID, UserID: "admin-security-revoke", SessionToken: "token-disable", Status: models.SessionStatusOnline, LastHeartbeatAt: now},
		{SessionID: "session-client", AppID: "app-1", UserID: "admin-security-revoke", SessionToken: "client-token", Status: models.SessionStatusOnline, LastHeartbeatAt: now},
	}).Error)

	disabledStatus := models.AdminAccountStatusDisabled
	_, err := service.UpdateAccount("admin-security-revoke", AdminAccountUpdateInput{Status: &disabledStatus}, AdminAccountOperationContext{UserID: "admin-root"})
	require.NoError(t, err)

	var adminSession models.Session
	require.NoError(t, db.Where("session_id = ?", "session-disable").First(&adminSession).Error)
	require.Equal(t, models.SessionStatusOffline, adminSession.Status)
	require.Contains(t, cache.deleted, core.AdminCachePrefix+"admin-security-revoke")

	var clientSession models.Session
	require.NoError(t, db.Where("session_id = ?", "session-client").First(&clientSession).Error)
	require.Equal(t, models.SessionStatusOnline, clientSession.Status)

	require.NoError(t, db.Model(&adminSession).Update("status", models.SessionStatusOnline).Error)
	cache.deleted = nil
	require.NoError(t, service.ResetPassword("admin-security-revoke", "StrongPass123!", AdminAccountOperationContext{UserID: "admin-root"}))
	require.NoError(t, db.Where("session_id = ?", "session-disable").First(&adminSession).Error)
	require.Equal(t, models.SessionStatusOffline, adminSession.Status)
	require.Contains(t, cache.deleted, core.AdminCachePrefix+"admin-security-revoke")

	require.NoError(t, db.Model(&adminSession).Update("status", models.SessionStatusOnline).Error)
	cache.deleted = nil
	require.NoError(t, service.DeleteAccount("admin-security-revoke", AdminAccountOperationContext{UserID: "admin-root"}))
	var remainingSessions int64
	require.NoError(t, db.Model(&models.Session{}).Where("app_id = ? AND user_id = ?", models.AdminConsoleAppID, "admin-security-revoke").Count(&remainingSessions).Error)
	require.Zero(t, remainingSessions)
	require.Contains(t, cache.deleted, core.AdminCachePrefix+"admin-security-revoke")
}

func TestAdminAccountServiceEnrichesAuditLogIPMetadata(t *testing.T) {
	db := setupAdminAccountServiceTestDB(t)
	service := NewAdminAccountService(db)
	require.NoError(t, db.Create(&models.User{
		UserID: "admin-root", Username: "root", PasswordHash: "hash",
		Role: models.UserRoleSuperAdmin, Status: models.AdminAccountStatusEnabled,
	}).Error)
	require.NoError(t, db.Create(&models.User{UserID: "admin-audit-ip", Username: "audit_ip", PasswordHash: "hash", Role: models.UserRoleAdmin}).Error)
	require.NoError(t, db.Create(&models.OperationLog{
		LogID:    "log-audit-ip",
		UserID:   "admin-root",
		Module:   "account",
		Action:   "update",
		TargetID: "admin-audit-ip",
		Detail:   "更新账户",
		IP:       "127.0.0.1",
		Success:  true,
	}).Error)

	result, err := service.ListAccountAuditLogs("admin-audit-ip", 10, AdminAccountOperationContext{UserID: "admin-root"})
	require.NoError(t, err)
	require.Len(t, result.Items, 1)
	require.Equal(t, "内网地址", result.Items[0].Location)
	require.Empty(t, result.Items[0].Carrier)
}

func TestProviderCreatesAdminAccountServiceWithInjectedDB(t *testing.T) {
	db := &gorm.DB{}
	require.Same(t, db, NewProvider(db).AdminAccount().db)
}
