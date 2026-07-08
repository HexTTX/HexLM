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
	require.NoError(t, db.AutoMigrate(&models.User{}, &models.Session{}, &models.OperationLog{}))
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
		Role:         models.UserRoleAdmin,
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

	displayName := "Operator Renamed"
	status := models.AdminAccountStatusLocked
	note := "updated note"
	updated, err := service.UpdateAccount(created.ID, AdminAccountUpdateInput{
		DisplayName: &displayName,
		Status:      &status,
		Note:        &note,
	}, AdminAccountOperationContext{UserID: "admin-root", IP: "127.0.0.1", UserAgent: "test"})
	require.NoError(t, err)
	require.Equal(t, displayName, updated.DisplayName)
	require.Equal(t, status, updated.Status)
	require.Equal(t, note, updated.Note)

	require.NoError(t, service.DeleteAccount(created.ID, "admin-root", AdminAccountOperationContext{UserID: "admin-root", IP: "127.0.0.1", UserAgent: "test"}))
	require.Error(t, db.Where("user_id = ?", created.ID).First(&models.User{}).Error)

	var logCount int64
	require.NoError(t, db.Model(&models.OperationLog{}).Where("module = ? AND target_id = ?", "account", created.ID).Count(&logCount).Error)
	require.Equal(t, int64(3), logCount)
}

func TestAdminAccountServiceListAccountAuditLogsFiltersTargetAccount(t *testing.T) {
	db := setupAdminAccountServiceTestDB(t)
	service := NewAdminAccountService(db)
	now := time.Date(2026, 7, 5, 1, 48, 0, 0, time.UTC)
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

	result, err := service.ListAccountAuditLogs("account-target", 10)
	require.NoError(t, err)
	require.Equal(t, int64(2), result.Total)
	require.Len(t, result.Items, 2)
	require.Equal(t, "account-log-new", result.Items[0].LogID)
	require.Equal(t, "account-log-old", result.Items[1].LogID)
}

func TestAdminAccountServiceRejectsWeakAccountPasswords(t *testing.T) {
	db := setupAdminAccountServiceTestDB(t)
	service := NewAdminAccountService(db)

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
		{UserID: "admin-one", Username: "one", PasswordHash: "hash", Role: models.UserRoleAdmin, Status: models.AdminAccountStatusEnabled},
		{UserID: "audit-one", Username: "audit", PasswordHash: "hash", Role: models.UserRoleAuditor, Status: models.AdminAccountStatusEnabled},
	}).Error)

	err := service.DeleteAccount("admin-one", "admin-one", AdminAccountOperationContext{UserID: "admin-one"})
	require.ErrorIs(t, err, ErrAdminAccountCannotDeleteSelf)

	err = service.DeleteAccount("admin-one", "other-admin", AdminAccountOperationContext{UserID: "other-admin"})
	require.ErrorIs(t, err, ErrAdminAccountCannotDeleteLastAdmin)

	require.NoError(t, db.Create(&models.User{
		UserID: "admin-two", Username: "two", PasswordHash: "hash", Role: models.UserRoleAdmin, Status: models.AdminAccountStatusEnabled,
	}).Error)
	require.NoError(t, service.DeleteAccount("admin-one", "admin-two", AdminAccountOperationContext{UserID: "admin-two"}))

	err = service.DeleteAccount("missing", "admin-two", AdminAccountOperationContext{UserID: "admin-two"})
	require.True(t, errors.Is(err, ErrAdminAccountNotFound))
}

func TestAdminAccountServiceSecurityActions(t *testing.T) {
	db := setupAdminAccountServiceTestDB(t)
	service := NewAdminAccountService(db)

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
	require.NoError(t, service.UnlockAccount("admin-security", AdminAccountOperationContext{UserID: "admin-root"}))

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

	sessions, err := service.ListAccountSessions("admin-sessions")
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
	require.NoError(t, service.DeleteAccount("admin-security-revoke", "admin-root", AdminAccountOperationContext{UserID: "admin-root"}))
	var remainingSessions int64
	require.NoError(t, db.Model(&models.Session{}).Where("app_id = ? AND user_id = ?", models.AdminConsoleAppID, "admin-security-revoke").Count(&remainingSessions).Error)
	require.Zero(t, remainingSessions)
	require.Contains(t, cache.deleted, core.AdminCachePrefix+"admin-security-revoke")
}

func TestAdminAccountServiceEnrichesAuditLogIPMetadata(t *testing.T) {
	db := setupAdminAccountServiceTestDB(t)
	service := NewAdminAccountService(db)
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

	result, err := service.ListAccountAuditLogs("admin-audit-ip", 10)
	require.NoError(t, err)
	require.Len(t, result.Items, 1)
	require.Equal(t, "内网地址", result.Items[0].Location)
	require.Empty(t, result.Items[0].Carrier)
}

func TestProviderCreatesAdminAccountServiceWithInjectedDB(t *testing.T) {
	db := &gorm.DB{}
	require.Same(t, db, NewProvider(db).AdminAccount().db)
}
