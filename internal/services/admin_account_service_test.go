package services

import (
	"errors"
	"testing"
	"time"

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
		{AppID: "app-1", UserID: user.UserID, SessionToken: "token-1", Status: models.SessionStatusOnline, LastHeartbeatAt: time.Now()},
		{AppID: "app-1", UserID: user.UserID, SessionToken: "token-2", Status: models.SessionStatusOffline, LastHeartbeatAt: time.Now()},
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

func TestProviderCreatesAdminAccountServiceWithInjectedDB(t *testing.T) {
	db := &gorm.DB{}
	require.Same(t, db, NewProvider(db).AdminAccount().db)
}
