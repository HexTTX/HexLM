/******************************************************************************
 *  File: internal/services/client_auth_service_test.go
 *  Description: Unit tests for client_auth_service module
 *
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-05-27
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
	"context"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"hexlm/database/core"
	"hexlm/database/models"
	"hexlm/internal/kit"

	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/mysql"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

func setupClientAuthServiceTestDB(t *testing.T) *gorm.DB {
	t.Helper()

	db, err := gorm.Open(sqlite.Open("file:"+t.Name()+"?mode=memory&cache=shared"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&models.App{}, &models.LicenseUser{}, &models.Session{}, &models.Card{}, &models.ChangePasswordLog{}, &models.ForgetPasswordLog{}, &models.EmailLog{}, &models.SMSLog{}, &models.VerificationCode{}, &models.VerificationCodeDeliveryLock{}, &models.TrialRecord{}, &models.RegisterLog{}, &models.LoginLog{}, &models.AuthQueryLog{}, &models.DeviceBlacklist{}, &models.UnbindLog{}, &models.BalanceLog{}, &models.SignupPolicy{}))
	return db
}

const sec016MySQLDSNEnv = "HEXLM_SEC016_MYSQL_DSN"

type sec016MySQLTestDBs struct {
	first  *gorm.DB
	second *gorm.DB
}

type sec016SQLCaptureLogger struct {
	logger.Interface
	sql string
}

func (l *sec016SQLCaptureLogger) Trace(_ context.Context, _ time.Time, fc func() (string, int64), _ error) {
	l.sql, _ = fc()
}

func setupSEC016MySQLTestDBs(t *testing.T) sec016MySQLTestDBs {
	t.Helper()

	dsn := strings.TrimSpace(os.Getenv(sec016MySQLDSNEnv))
	if dsn == "" {
		t.Skipf("%s is required for MySQL concurrency coverage", sec016MySQLDSNEnv)
	}

	open := func() *gorm.DB {
		db, err := gorm.Open(mysql.Open(dsn), &gorm.Config{})
		require.NoError(t, err)
		return db
	}
	first := open()
	second := open()
	require.NoError(t, first.AutoMigrate(&models.LicenseUser{}, &models.Session{}))

	for _, db := range []*gorm.DB{first, second} {
		sqlDB, err := db.DB()
		require.NoError(t, err)
		t.Cleanup(func() {
			_ = sqlDB.Close()
		})
	}

	return sec016MySQLTestDBs{first: first, second: second}
}

func setupSEC016MySQLLoginState(t *testing.T, db *gorm.DB, suffix string) (*models.App, *models.LicenseUser) {
	t.Helper()

	lastLoginAt := time.Now().Add(-time.Hour)
	app := &models.App{
		AppID:              "app-sec016-" + suffix,
		AllowMultiInstance: true,
		AllowMultiDevice:   true,
		MaxInstances:       2,
		MaxDevices:         2,
	}
	user := &models.LicenseUser{
		UserID:      "user-sec016-" + suffix,
		AppID:       app.AppID,
		Username:    "sec016_" + suffix,
		Status:      models.UserStatusActive,
		BalanceTime: 60,
		LoginCount:  1,
		LastLoginAt: &lastLoginAt,
	}
	oldSession := &models.Session{
		SessionID:       "session-sec016-" + suffix,
		AppID:           app.AppID,
		UserID:          user.UserID,
		SessionToken:    "token-sec016-" + suffix,
		Status:          models.SessionStatusOnline,
		DeviceID:        "device-a",
		LastHeartbeatAt: time.Now().Add(-time.Minute),
	}
	require.NoError(t, db.Unscoped().Where("user_id = ?", user.UserID).Delete(&models.Session{}).Error)
	require.NoError(t, db.Unscoped().Where("user_id = ?", user.UserID).Delete(&models.LicenseUser{}).Error)
	require.NoError(t, db.Create(user).Error)
	require.NoError(t, db.Create(oldSession).Error)
	t.Cleanup(func() {
		require.NoError(t, db.Unscoped().Where("user_id = ?", user.UserID).Delete(&models.Session{}).Error)
		require.NoError(t, db.Unscoped().Where("user_id = ?", user.UserID).Delete(&models.LicenseUser{}).Error)
	})

	return app, user
}

func mustEncodeCredentialVerifier(t *testing.T, kind, credential string) string {
	t.Helper()

	encoded, err := kit.EncodeCredentialVerifier(kind, credential)
	require.NoError(t, err)
	return encoded
}

func mustCreateCredentialVerifier(t *testing.T, credential string) (string, string) {
	t.Helper()

	salt, verifier, err := kit.NewCredentialVerifier(credential)
	require.NoError(t, err)
	return salt, verifier
}

func TestClientAuthServiceUnbindDeviceInternalPreservesColdFieldsWithSlimUser(t *testing.T) {
	db := setupClientAuthServiceTestDB(t)
	service := NewClientAuthService(db)
	lastResetAt := time.Date(2026, 5, 6, 8, 30, 0, 0, time.UTC)
	pendingExpires := time.Date(2026, 5, 6, 9, 30, 0, 0, time.UTC)
	user := models.LicenseUser{
		UserID:               "user-unbind-slim-preserve",
		AppID:                "app-unbind-slim-preserve",
		Username:             "unbind_slim_preserve",
		Status:               models.UserStatusActive,
		BalanceTime:          120,
		BalancePoints:        20,
		DeviceID:             "old-device",
		PendingVerifyCode:    "keep-code",
		PendingVerifyExpires: &pendingExpires,
		ResetFailCount:       5,
		LastResetAt:          &lastResetAt,
		TrialUsed:            true,
	}
	require.NoError(t, db.Create(&user).Error)

	slimUser := models.LicenseUser{
		UserID:        user.UserID,
		AppID:         user.AppID,
		Username:      user.Username,
		Status:        user.Status,
		BalanceTime:   user.BalanceTime,
		BalancePoints: user.BalancePoints,
		DeviceID:      user.DeviceID,
	}
	err := service.UnbindDeviceInternal(DeviceUnbindInput{
		App:         &models.App{AppID: user.AppID},
		User:        &slimUser,
		NewDeviceID: "new-device",
		Now:         time.Date(2026, 5, 6, 10, 0, 0, 0, time.UTC),
	})
	require.NoError(t, err)

	var stored models.LicenseUser
	require.NoError(t, db.Where("user_id = ?", user.UserID).First(&stored).Error)
	require.Equal(t, "new-device", stored.DeviceID)
	require.Equal(t, "keep-code", stored.PendingVerifyCode)
	require.NotNil(t, stored.PendingVerifyExpires)
	require.Equal(t, 5, stored.ResetFailCount)
	require.NotNil(t, stored.LastResetAt)
	require.True(t, stored.TrialUsed)
}

func TestClientAuthServiceUnbindDeviceInternalUsesFreeQuota(t *testing.T) {
	db := setupClientAuthServiceTestDB(t)
	service := NewClientAuthService(db)
	now := time.Date(2026, 5, 12, 11, 0, 0, 0, time.UTC)
	user := models.LicenseUser{
		UserID:           "user-unbind-free-quota",
		AppID:            "app-unbind-free-quota",
		Username:         "unbind_free_user",
		DeviceID:         "old-device",
		UnbindQuota:      2,
		UnbindCountToday: 1,
		BalanceTime:      100,
		BalancePoints:    20,
	}
	require.NoError(t, db.Create(&user).Error)

	err := service.UnbindDeviceInternal(DeviceUnbindInput{
		App:         &models.App{AppID: user.AppID, UnbindCostTime: 30, UnbindCost: 5},
		User:        &user,
		NewDeviceID: "new-device",
		UnbindType:  "auto",
		Now:         now,
	})
	require.NoError(t, err)
	require.Equal(t, "new-device", user.DeviceID)
	require.Equal(t, 2, user.UnbindCountToday)
	require.Equal(t, 1, user.UnbindQuota)
	require.Equal(t, 100, user.BalanceTime)
	require.Equal(t, 20, user.BalancePoints)
	require.NotNil(t, user.LastUnbindAt)
	require.True(t, user.LastUnbindAt.Equal(now))

	var storedUser models.LicenseUser
	require.NoError(t, db.Where("user_id = ?", user.UserID).First(&storedUser).Error)
	require.Equal(t, "new-device", storedUser.DeviceID)
	require.Equal(t, 2, storedUser.UnbindCountToday)
	require.Equal(t, 1, storedUser.UnbindQuota)
	require.NotNil(t, storedUser.LastUnbindAt)
	require.True(t, storedUser.LastUnbindAt.Equal(now))
}

func TestClientAuthServiceUnbindDeviceInternalChargesBalanceAndRejectsInsufficient(t *testing.T) {
	db := setupClientAuthServiceTestDB(t)
	service := NewClientAuthService(db)
	now := time.Date(2026, 5, 12, 11, 0, 0, 0, time.UTC)
	user := models.LicenseUser{
		UserID:        "user-unbind-charge",
		AppID:         "app-unbind-charge",
		Username:      "unbind_charge_user",
		DeviceID:      "old-device",
		UnbindQuota:   0,
		BalanceTime:   90,
		BalancePoints: 10,
	}
	require.NoError(t, db.Create(&user).Error)

	err := service.UnbindDeviceInternal(DeviceUnbindInput{
		App:         &models.App{AppID: user.AppID, UnbindCostTime: 30, UnbindCost: 4},
		User:        &user,
		NewDeviceID: "new-device",
		Now:         now,
	})
	require.NoError(t, err)
	require.Equal(t, 60, user.BalanceTime)
	require.Equal(t, 6, user.BalancePoints)

	var storedUser models.LicenseUser
	require.NoError(t, db.Where("user_id = ?", user.UserID).First(&storedUser).Error)
	require.Equal(t, "new-device", storedUser.DeviceID)
	require.Equal(t, 60, storedUser.BalanceTime)
	require.Equal(t, 6, storedUser.BalancePoints)

	poorTimeUser := models.LicenseUser{
		UserID:      "user-unbind-poor-time",
		AppID:       "app-unbind-charge",
		Username:    "poor_time_user",
		DeviceID:    "old-device",
		BalanceTime: 10,
	}
	require.NoError(t, db.Create(&poorTimeUser).Error)
	err = service.UnbindDeviceInternal(DeviceUnbindInput{
		App:         &models.App{AppID: poorTimeUser.AppID, UnbindCostTime: 30},
		User:        &poorTimeUser,
		NewDeviceID: "new-device",
		Now:         now,
	})
	require.EqualError(t, err, "时长不足，需要 30 分钟")

	poorPointsUser := models.LicenseUser{
		UserID:        "user-unbind-poor-points",
		AppID:         "app-unbind-charge",
		Username:      "poor_points_user",
		DeviceID:      "old-device",
		BalancePoints: 1,
	}
	require.NoError(t, db.Create(&poorPointsUser).Error)
	err = service.UnbindDeviceInternal(DeviceUnbindInput{
		App:         &models.App{AppID: poorPointsUser.AppID, UnbindCost: 5},
		User:        &poorPointsUser,
		NewDeviceID: "new-device",
		Now:         now,
	})
	require.EqualError(t, err, "点数不足，需要 5 点")
}

func TestClientAuthServiceUnbindDeviceInternalUsesAdminAccountingWithoutApp(t *testing.T) {
	db := setupClientAuthServiceTestDB(t)
	oldCache := core.Cache
	cache := &recordingCache{}
	core.Cache = cache
	t.Cleanup(func() { core.Cache = oldCache })

	service := NewClientAuthService(db)
	now := time.Date(2026, 5, 12, 11, 0, 0, 0, time.UTC)
	user := models.LicenseUser{
		UserID:           "user-unbind-admin",
		AppID:            "app-unbind-admin",
		Username:         "unbind_admin_user",
		DeviceID:         "old-device",
		UnbindQuota:      1,
		AdminUnbindCount: 2,
	}
	require.NoError(t, db.Create(&user).Error)
	require.NoError(t, db.Create(&models.Session{
		SessionID:    "session-unbind-admin",
		AppID:        user.AppID,
		UserID:       user.UserID,
		SessionToken: "token-unbind-admin",
		Status:       models.SessionStatusOnline,
	}).Error)

	err := service.UnbindDeviceInternal(DeviceUnbindInput{
		User:        &user,
		NewDeviceID: "",
		UnbindType:  "admin",
		Now:         now,
	})
	require.NoError(t, err)
	require.Empty(t, user.DeviceID)
	require.Zero(t, user.UnbindCountToday)
	require.Equal(t, 1, user.UnbindQuota)
	require.Equal(t, 3, user.AdminUnbindCount)

	var storedUser models.LicenseUser
	require.NoError(t, db.Where("user_id = ?", user.UserID).First(&storedUser).Error)
	require.Empty(t, storedUser.DeviceID)
	require.Zero(t, storedUser.UnbindCountToday)
	require.Equal(t, 1, storedUser.UnbindQuota)
	require.Equal(t, 3, storedUser.AdminUnbindCount)

	var session models.Session
	require.NoError(t, db.Where("session_id = ?", "session-unbind-admin").First(&session).Error)
	require.Equal(t, models.SessionStatusOffline, session.Status)
	require.Contains(t, cache.deleted, core.SessionCachePrefix+"token-unbind-admin")
	require.Contains(t, cache.deleted, core.SessionAuthUserCachePrefix+"app-unbind-admin:user-unbind-admin")
}

func TestClientAuthServiceAdminUnbindRejectsUnboundDevice(t *testing.T) {
	db := setupClientAuthServiceTestDB(t)
	service := NewClientAuthService(db)
	user := &models.LicenseUser{UserID: "user-unbind-admin-empty", AppID: "app-unbind-admin-empty", Username: "empty-device", UnbindQuota: 1}
	require.NoError(t, db.Create(user).Error)

	err := service.UnbindDeviceInternal(DeviceUnbindInput{User: user, UnbindType: "admin", Now: time.Date(2026, 5, 12, 11, 0, 0, 0, time.UTC)})
	require.ErrorIs(t, err, ErrClientAuthUnbindDeviceNotBound)

	var storedUser models.LicenseUser
	require.NoError(t, db.Where("user_id = ?", user.UserID).First(&storedUser).Error)
	require.Zero(t, storedUser.AdminUnbindCount)
	require.Equal(t, 1, storedUser.UnbindQuota)
}

type blockingSetCache struct {
	recordingCache
	started     chan struct{}
	release     chan struct{}
	startedOnce sync.Once
	releaseOnce sync.Once
}

func (c *blockingSetCache) Set(key string, value string, expiration time.Duration) error {
	c.startedOnce.Do(func() { close(c.started) })
	<-c.release
	return c.recordingCache.Set(key, value, expiration)
}

func TestSEC016MySQLDestructiveSessionCleanupLocksUsersBeforeSessions(t *testing.T) { // NOSONAR: table-driven cleanup cases share the full concurrency fixture by design.
	testCases := []struct {
		suffix  string
		name    string
		prepare func(*testing.T, *gorm.DB, *models.App, *models.LicenseUser)
		cleanup func(*testing.T, *gorm.DB, *models.App, *models.LicenseUser) error
	}{
		{
			suffix: "cleanup-license",
			name:   "license user deletion",
			cleanup: func(_ *testing.T, db *gorm.DB, _ *models.App, user *models.LicenseUser) error {
				return NewLicenseUserManagementService(db).DeleteLicenseUser(user)
			},
		},
		{
			suffix: "cleanup-batch",
			name:   "license user batch deletion",
			cleanup: func(_ *testing.T, db *gorm.DB, _ *models.App, user *models.LicenseUser) error {
				return NewLicenseUserManagementService(db).batchDeleteUsers([]string{user.UserID})
			},
		},
		{
			suffix: "cleanup-agent",
			name:   "agent portal user deletion",
			prepare: func(t *testing.T, db *gorm.DB, _ *models.App, user *models.LicenseUser) {
				user.AgentID = "agent-sec016"
				require.NoError(t, db.Model(&models.LicenseUser{}).Where("user_id = ?", user.UserID).Update("agent_id", user.AgentID).Error)
			},
			cleanup: func(_ *testing.T, db *gorm.DB, _ *models.App, user *models.LicenseUser) error {
				return NewAgentPortalUserService(db).DeleteUser(user.AgentID, user.UserID)
			},
		},
		{
			suffix: "cleanup-agent-batch",
			name:   "agent portal batch deletion",
			prepare: func(t *testing.T, db *gorm.DB, _ *models.App, user *models.LicenseUser) {
				user.AgentID = "agent-sec016"
				require.NoError(t, db.Model(&models.LicenseUser{}).Where("user_id = ?", user.UserID).Update("agent_id", user.AgentID).Error)
			},
			cleanup: func(_ *testing.T, db *gorm.DB, _ *models.App, user *models.LicenseUser) error {
				return NewAgentPortalUserService(db).deleteUsers(user.AgentID, []string{user.UserID})
			},
		},
		{
			suffix: "cleanup-app-two",
			name:   "application cascade deletion",
			prepare: func(t *testing.T, db *gorm.DB, app *models.App, _ *models.LicenseUser) {
				require.NoError(t, db.AutoMigrate(&models.App{}))
				require.NoError(t, db.Create(app).Error)
			},
			cleanup: func(_ *testing.T, db *gorm.DB, app *models.App, _ *models.LicenseUser) error {
				return NewAdminAppService(db).DeleteAppCascade(app)
			},
		},
	}

	for _, test := range testCases {
		t.Run(test.name, func(t *testing.T) {
			dbs := setupSEC016MySQLTestDBs(t)
			require.NoError(t, dbs.first.AutoMigrate(&models.UserStorage{}))
			app, user := setupSEC016MySQLLoginState(t, dbs.first, test.suffix)
			t.Cleanup(func() {
				if dbs.first.Migrator().HasTable(&models.App{}) {
					_ = dbs.first.Unscoped().Where("app_id = ?", app.AppID).Delete(&models.App{}).Error
				}
			})
			if test.prepare != nil {
				test.prepare(t, dbs.first, app, user)
			}

			var events []string
			var eventsMu sync.Mutex
			queryCallbackName := "test:sec016-cleanup-order-query-" + strings.ReplaceAll(test.name, " ", "-")
			require.NoError(t, dbs.first.Callback().Query().Before("gorm:query").Register(queryCallbackName, func(tx *gorm.DB) {
				if tx.Statement.Table != "license_users" {
					return
				}
				if _, locked := tx.Statement.Clauses["FOR"]; !locked {
					return
				}
				eventsMu.Lock()
				events = append(events, "user")
				eventsMu.Unlock()
			}))
			t.Cleanup(func() { require.NoError(t, dbs.first.Callback().Query().Remove(queryCallbackName)) })

			deleteCallbackName := "test:sec016-cleanup-order-delete-" + strings.ReplaceAll(test.name, " ", "-")
			require.NoError(t, dbs.first.Callback().Delete().Before("gorm:delete").Register(deleteCallbackName, func(tx *gorm.DB) {
				if tx.Statement.Table != "sessions" {
					return
				}
				eventsMu.Lock()
				events = append(events, "session")
				eventsMu.Unlock()
			}))
			t.Cleanup(func() { require.NoError(t, dbs.first.Callback().Delete().Remove(deleteCallbackName)) })

			require.NoError(t, test.cleanup(t, dbs.first, app, user))
			require.Equal(t, []string{"user", "session"}, events)
		})
	}
}

func TestSEC016MySQLBatchCleanupLocksUsersInStableOrder(t *testing.T) {
	dbs := setupSEC016MySQLTestDBs(t)
	firstUser := &models.LicenseUser{UserID: "user-sec016-order-a", AppID: "app-sec016-order", Username: "sec016_order_a", Status: models.UserStatusActive}
	secondUser := &models.LicenseUser{UserID: "user-sec016-order-b", AppID: firstUser.AppID, Username: "sec016_order_b", Status: models.UserStatusActive}
	for _, user := range []*models.LicenseUser{firstUser, secondUser} {
		require.NoError(t, dbs.first.Unscoped().Where("user_id = ?", user.UserID).Delete(&models.LicenseUser{}).Error)
		require.NoError(t, dbs.first.Create(user).Error)
	}
	t.Cleanup(func() {
		for _, user := range []*models.LicenseUser{firstUser, secondUser} {
			require.NoError(t, dbs.first.Unscoped().Where("user_id = ?", user.UserID).Delete(&models.LicenseUser{}).Error)
		}
	})

	capture := &sec016SQLCaptureLogger{Interface: logger.Default}
	require.NoError(t, dbs.first.Session(&gorm.Session{Logger: capture}).Transaction(func(tx *gorm.DB) error {
		return lockLicenseUsersBeforeSessionMutation(tx, "user_id IN ?", []string{secondUser.UserID, firstUser.UserID})
	}))
	sql := strings.ToUpper(capture.sql)
	require.Contains(t, sql, "ORDER BY USER_ID ASC")
	require.Contains(t, sql, "FOR UPDATE")
}
