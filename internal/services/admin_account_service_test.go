package services

import (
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
	require.NoError(t, db.AutoMigrate(&models.User{}, &models.Session{}))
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

	result, err := service.ListAccounts()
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

func TestProviderCreatesAdminAccountServiceWithInjectedDB(t *testing.T) {
	db := &gorm.DB{}
	require.Same(t, db, NewProvider(db).AdminAccount().db)
}
