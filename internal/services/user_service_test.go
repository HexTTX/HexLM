package services

import (
	"testing"
	"time"

	"hexlm/database/models"

	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func setupUserServiceTestDB(t *testing.T) *gorm.DB {
	t.Helper()

	db, err := gorm.Open(sqlite.Open("file:"+t.Name()+"?mode=memory&cache=shared"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&models.App{}, &models.LicenseUser{}))
	return db
}

func seedUserServiceApp(t *testing.T, db *gorm.DB, appID, billingMode string) {
	t.Helper()
	require.NoError(t, db.Create(&models.App{
		AppID:       appID,
		UserID:      "owner",
		Name:        appID,
		BillingMode: billingMode,
		Status:      "active",
	}).Error)
}

func loadUserServiceUser(t *testing.T, db *gorm.DB, userID string) models.LicenseUser {
	t.Helper()

	var user models.LicenseUser
	require.NoError(t, db.Where("user_id = ?", userID).First(&user).Error)
	return user
}

func TestUserServiceCheckUserStatusMaintainsUsers(t *testing.T) {
	db := setupUserServiceTestDB(t)
	service := NewUserService(db)
	useClientQueryMemoryCache(t)
	seedUserServiceApp(t, db, "app-time", "time")
	seedUserServiceApp(t, db, "app-points", "points")

	now := time.Now()
	past := now.Add(-time.Hour)
	future := now.Add(time.Hour)
	yesterday := now.Add(-24 * time.Hour)

	users := []models.LicenseUser{
		{UserID: "time-empty", AppID: "app-time", Username: "time-empty", Status: models.UserStatusActive, BalanceTime: 0},
		{UserID: "time-ok", AppID: "app-time", Username: "time-ok", Status: models.UserStatusActive, BalanceTime: 10},
		{UserID: "points-empty", AppID: "app-points", Username: "points-empty", Status: models.UserStatusActive, BalancePoints: 0},
		{UserID: "locked-active", AppID: "app-time", Username: "locked-active", Status: models.UserStatusFrozen, LockedUntil: &past, LoginFailCount: 3, BalanceTime: 10},
		{UserID: "locked-expired", AppID: "app-points", Username: "locked-expired", Status: models.UserStatusFrozen, LockedUntil: &past, LoginFailCount: 4, BalancePoints: 0},
		{UserID: "locked-future", AppID: "app-time", Username: "locked-future", Status: models.UserStatusFrozen, LockedUntil: &future, LoginFailCount: 5, BalanceTime: 10},
		{UserID: "verify-expired", AppID: "app-time", Username: "verify-expired", Status: models.UserStatusActive, BalanceTime: 10, PendingVerifyCode: "code", PendingVerifyExpires: &past, ResetFailCount: 2},
		{UserID: "verify-valid", AppID: "app-time", Username: "verify-valid", Status: models.UserStatusActive, BalanceTime: 10, PendingVerifyCode: "valid", PendingVerifyExpires: &future, ResetFailCount: 2},
		{UserID: "reset-lock-expired", AppID: "app-time", Username: "reset-lock-expired", Status: models.UserStatusActive, BalanceTime: 10, ResetLockedUntil: &past, ResetFailCount: 3},
		{UserID: "reset-lock-valid", AppID: "app-time", Username: "reset-lock-valid", Status: models.UserStatusActive, BalanceTime: 10, ResetLockedUntil: &future, ResetFailCount: 3},
		{UserID: "unbind-old", AppID: "app-time", Username: "unbind-old", Status: models.UserStatusActive, BalanceTime: 10, LastUnbindAt: &yesterday, UnbindCountToday: 2},
		{UserID: "unbind-today", AppID: "app-time", Username: "unbind-today", Status: models.UserStatusActive, BalanceTime: 10, LastUnbindAt: &now, UnbindCountToday: 2},
	}
	for _, user := range users {
		require.NoError(t, db.Create(&user).Error)
	}
	seedClientQueryCache(t, "account:app-time:time-empty", users[0])
	seedClientQueryCache(t, "account:app-points:points-empty", users[2])
	seedClientQueryCache(t, "account:app-time:locked-active", users[3])
	seedClientQueryCache(t, "account:app-points:locked-expired", users[4])

	updated := service.CheckUserStatus()
	require.Equal(t, 7, updated)
	requireClientQueryCacheMissing(t, "account:app-time:time-empty")
	requireClientQueryCacheMissing(t, "account:app-points:points-empty")
	requireClientQueryCacheMissing(t, "account:app-time:locked-active")
	requireClientQueryCacheMissing(t, "account:app-points:locked-expired")

	user := loadUserServiceUser(t, db, "time-empty")
	require.Equal(t, models.UserStatusExpired, user.Status)
	user = loadUserServiceUser(t, db, "points-empty")
	require.Equal(t, models.UserStatusExpired, user.Status)
	user = loadUserServiceUser(t, db, "time-ok")
	require.Equal(t, models.UserStatusActive, user.Status)

	user = loadUserServiceUser(t, db, "locked-active")
	require.Equal(t, models.UserStatusActive, user.Status)
	require.Nil(t, user.LockedUntil)
	require.Equal(t, 0, user.LoginFailCount)
	user = loadUserServiceUser(t, db, "locked-expired")
	require.Equal(t, models.UserStatusExpired, user.Status)
	require.Nil(t, user.LockedUntil)
	require.Equal(t, 0, user.LoginFailCount)
	user = loadUserServiceUser(t, db, "locked-future")
	require.Equal(t, models.UserStatusFrozen, user.Status)
	require.NotNil(t, user.LockedUntil)

	user = loadUserServiceUser(t, db, "verify-expired")
	require.Empty(t, user.PendingVerifyCode)
	require.Nil(t, user.PendingVerifyExpires)
	require.Equal(t, 0, user.ResetFailCount)
	user = loadUserServiceUser(t, db, "verify-valid")
	require.Equal(t, "valid", user.PendingVerifyCode)
	require.NotNil(t, user.PendingVerifyExpires)

	user = loadUserServiceUser(t, db, "reset-lock-expired")
	require.Nil(t, user.ResetLockedUntil)
	require.Equal(t, 0, user.ResetFailCount)
	user = loadUserServiceUser(t, db, "reset-lock-valid")
	require.NotNil(t, user.ResetLockedUntil)
	require.Equal(t, 3, user.ResetFailCount)

	user = loadUserServiceUser(t, db, "unbind-old")
	require.Equal(t, 0, user.UnbindCountToday)
	user = loadUserServiceUser(t, db, "unbind-today")
	require.Equal(t, 2, user.UnbindCountToday)
}

func TestUserServiceFreezeAndUnfreezeUser(t *testing.T) {
	db := setupUserServiceTestDB(t)
	service := NewUserService(db)
	seedUserServiceApp(t, db, "app-time", "time")
	seedUserServiceApp(t, db, "app-points", "points")
	require.NoError(t, db.Create(&models.LicenseUser{UserID: "time-ok", AppID: "app-time", Username: "time-ok", Status: models.UserStatusActive, BalanceTime: 10}).Error)
	require.NoError(t, db.Create(&models.LicenseUser{UserID: "points-empty", AppID: "app-points", Username: "points-empty", Status: models.UserStatusActive, BalancePoints: 0}).Error)

	require.NoError(t, service.FreezeUser("time-ok", time.Hour, "test"))
	user := loadUserServiceUser(t, db, "time-ok")
	require.Equal(t, models.UserStatusFrozen, user.Status)
	require.NotNil(t, user.LockedUntil)

	require.NoError(t, service.UnfreezeUser("time-ok"))
	user = loadUserServiceUser(t, db, "time-ok")
	require.Equal(t, models.UserStatusActive, user.Status)
	require.Nil(t, user.LockedUntil)

	require.NoError(t, service.FreezeUser("points-empty", time.Hour, "test"))
	require.NoError(t, service.UnfreezeUser("points-empty"))
	user = loadUserServiceUser(t, db, "points-empty")
	require.Equal(t, models.UserStatusExpired, user.Status)
}

func TestUserServiceGetUser(t *testing.T) {
	db := setupUserServiceTestDB(t)
	service := NewUserService(db)
	require.NoError(t, db.Create(&models.LicenseUser{UserID: "user-1", AppID: "app-1", Username: "alice", Status: models.UserStatusActive}).Error)

	user, err := service.GetUserByID("user-1")
	require.NoError(t, err)
	require.Equal(t, "alice", user.Username)

	user, err = service.GetUserByUsername("app-1", "alice")
	require.NoError(t, err)
	require.Equal(t, "user-1", user.UserID)
}

func TestUserServiceBalanceOperations(t *testing.T) {
	db := setupUserServiceTestDB(t)
	service := NewUserService(db)
	require.NoError(t, db.Create(&models.LicenseUser{UserID: "user-1", AppID: "app-1", Username: "alice", Status: models.UserStatusActive, BalanceTime: 100, BalancePoints: 50}).Error)

	require.NoError(t, service.UpdateUserBalance("user-1", 20, 5))
	user := loadUserServiceUser(t, db, "user-1")
	require.Equal(t, 120, user.BalanceTime)
	require.Equal(t, 55, user.BalancePoints)

	require.NoError(t, service.DeductUserTime("user-1", 30))
	require.NoError(t, service.DeductUserPoints("user-1", 10))
	user = loadUserServiceUser(t, db, "user-1")
	require.Equal(t, 90, user.BalanceTime)
	require.Equal(t, 45, user.BalancePoints)

	require.NoError(t, service.DeductUserTime("user-1", 1000))
	require.NoError(t, service.DeductUserPoints("user-1", 1000))
	user = loadUserServiceUser(t, db, "user-1")
	require.Equal(t, 90, user.BalanceTime)
	require.Equal(t, 45, user.BalancePoints)
}
