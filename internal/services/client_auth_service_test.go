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
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"hexlm/config"
	"hexlm/database/core"
	"hexlm/database/models"
	"hexlm/internal/biztime"
	"hexlm/internal/kit"
	"hexlm/internal/kit/queue"

	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/require"
	"golang.org/x/crypto/bcrypt"
	"gorm.io/driver/mysql"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"gorm.io/gorm/logger"
)

func TestClientAuthFindOrCreateUserForCardPropagatesLookupErrors(t *testing.T) {
	db := setupClientAuthServiceTestDB(t)
	service := NewClientAuthService(db)
	card := &models.Card{AppID: "app-lookup-error", Code: "LOOKUPERROR", Type: models.ProductTypeTime}
	lookupErr := errors.New("license user lookup unavailable")
	callbackName := "test:client-auth-find-user-error"
	require.NoError(t, db.Callback().Query().Before("gorm:query").Register(callbackName, func(tx *gorm.DB) {
		if tx.Statement.Schema != nil && tx.Statement.Schema.Table == (models.LicenseUser{}).TableName() {
			_ = tx.AddError(lookupErr)
		}
	}))
	t.Cleanup(func() { _ = db.Callback().Query().Remove(callbackName) })

	user, created, err := service.findOrCreateUserForCard(card, "device")
	require.ErrorIs(t, err, lookupErr)
	require.Nil(t, user)
	require.False(t, created)
}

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

func installSEC016MySQLSessionInsertDelay(t *testing.T, db *gorm.DB) {
	t.Helper()

	triggerName := fmt.Sprintf("sec016_delay_%d", time.Now().UnixNano())
	createSQL := "CREATE TRIGGER `" + triggerName + "` BEFORE INSERT ON sessions FOR EACH ROW BEGIN DO SLEEP(0.4); END"
	require.NoError(t, db.Exec(createSQL).Error)
	t.Cleanup(func() {
		require.NoError(t, db.Exec("DROP TRIGGER IF EXISTS `"+triggerName+"`").Error)
	})
}

func installSEC016MySQLUnlockedPolicyBarrier(t *testing.T, dbs sec016MySQLTestDBs) {
	t.Helper()

	barrier := struct {
		mu      sync.Mutex
		arrived int
	}{}
	release := make(chan struct{})

	for index, db := range []*gorm.DB{dbs.first, dbs.second} {
		state := struct {
			mu                  sync.Mutex
			observedUserLock    bool
			blockedSessionQuery bool
		}{}
		callbackName := fmt.Sprintf("test:sec016-unlocked-policy-barrier-%d", index)
		require.NoError(t, db.Callback().Query().Before("gorm:query").Register(callbackName, func(tx *gorm.DB) {
			state.mu.Lock()
			if tx.Statement.Table == "license_users" {
				_, state.observedUserLock = tx.Statement.Clauses["FOR"]
			}
			block := tx.Statement.Table == "sessions" && !state.observedUserLock && !state.blockedSessionQuery
			if block {
				state.blockedSessionQuery = true
			}
			state.mu.Unlock()

			if block {
				barrier.mu.Lock()
				barrier.arrived++
				if barrier.arrived == 2 {
					close(release)
				}
				barrier.mu.Unlock()
				<-release
			}
		}))
		t.Cleanup(func() {
			require.NoError(t, db.Callback().Query().Remove(callbackName))
		})
	}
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

func runSEC016ConcurrentLoginCalls(t *testing.T, first, second func() error) {
	t.Helper()

	start := make(chan struct{})
	errs := make(chan error, 2)
	for _, call := range []func() error{first, second} {
		go func(login func() error) {
			<-start
			errs <- login()
		}(call)
	}
	close(start)
	require.NoError(t, <-errs)
	require.NoError(t, <-errs)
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

func cardLoginUsername(code string) string {
	return "card_" + strings.ReplaceAll(code, "-", "")[:8]
}

func TestClientAuthServiceRegisterLicenseUserCreatesUser(t *testing.T) {
	db := setupClientAuthServiceTestDB(t)
	service := NewClientAuthService(db)
	app := &models.App{
		AppID:              "app-register-service",
		BindDevice:         true,
		DefaultUnbindQuota: 5,
		AllowTrial:         true,
		TrialTime:          120,
		TrialPoints:        30,
	}

	result, err := service.RegisterLicenseUser(RegisterLicenseUserInput{
		App:      app,
		Username: "register_user",
		Password: "Secret123",
		Email:    "register@example.com",
		Phone:    "13800000000",
		DeviceID: "device-register",
	})
	require.NoError(t, err)
	require.NotNil(t, result.User)
	require.Equal(t, app.AppID, result.User.AppID)
	require.Equal(t, "register_user", result.User.Username)
	require.Equal(t, "register@example.com", result.User.Email)
	require.Equal(t, "13800000000", result.User.Phone)
	require.Equal(t, models.UserStatusActive, result.User.Status)
	require.Equal(t, "device-register", result.User.DeviceID)
	require.Equal(t, 5, result.User.UnbindQuota)
	// Time billing (the default) gifts time only; the configured points are not granted.
	require.Equal(t, 120, result.User.BalanceTime)
	require.Equal(t, 0, result.User.BalancePoints)
	require.True(t, result.User.TrialUsed)
	require.NoError(t, bcrypt.CompareHashAndPassword([]byte(result.User.PasswordHash), []byte("Secret123")))

	var storedUser models.LicenseUser
	require.NoError(t, db.Where("app_id = ? AND username = ?", app.AppID, "register_user").First(&storedUser).Error)
	require.Equal(t, result.User.UserID, storedUser.UserID)
	require.NoError(t, bcrypt.CompareHashAndPassword([]byte(storedUser.PasswordHash), []byte("Secret123")))
}

func TestClientAuthServiceRegisterLicenseUserGiftsPointsForPointsBilling(t *testing.T) {
	db := setupClientAuthServiceTestDB(t)
	service := NewClientAuthService(db)
	app := &models.App{
		AppID:       "app-register-points-gift",
		BillingMode: "points",
		AllowTrial:  true,
		TrialTime:   120,
		TrialPoints: 30,
	}

	result, err := service.RegisterLicenseUser(RegisterLicenseUserInput{
		App:      app,
		Username: "points_user",
		Password: "Secret123",
	})
	require.NoError(t, err)
	require.Equal(t, 0, result.User.BalanceTime)
	require.Equal(t, 30, result.User.BalancePoints)
	require.True(t, result.User.TrialUsed)
}

func TestSignupGiftInWindowJudgesByBusinessDate(t *testing.T) {
	// 2026-10-01 16:30 UTC is already 2026-10-02 00:30 in the business timezone.
	lateUTC := time.Date(2026, 10, 1, 16, 30, 0, 0, time.UTC)
	cases := []struct {
		name       string
		start, end string
		now        time.Time
		want       bool
	}{
		{"open on both sides", "", "", lateUTC, true},
		{"before the start date", "2026-10-03", "", lateUTC, false},
		{"on the start date", "2026-10-02", "", lateUTC, true},
		{"on the end date", "", "2026-10-02", lateUTC, true},
		{"after the end date by business day", "", "2026-10-01", lateUTC, false},
		{"inside a closed window", "2026-09-01", "2026-10-31", lateUTC, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			policy := models.SignupPolicy{GiftStart: tc.start, GiftEnd: tc.end}
			require.Equal(t, tc.want, SignupGiftInWindow(policy, tc.now))
		})
	}
}

func TestClientAuthServiceRegisterLicenseUserSkipsGiftOutsideWindow(t *testing.T) {
	db := setupClientAuthServiceTestDB(t)
	service := NewClientAuthService(db)
	app := &models.App{AppID: "app-register-gift-window", AllowTrial: true, TrialTime: 60}
	require.NoError(t, db.Create(&models.SignupPolicy{
		AppID: app.AppID, SignupMode: models.SignupModeScan, GiftStart: "2026-10-01", GiftEnd: "2026-10-31",
	}).Error)

	before, err := service.RegisterLicenseUser(RegisterLicenseUserInput{
		App: app, Username: "early_user", Password: "Secret123", TrialIP: "127.0.0.61",
		Now: time.Date(2026, 9, 30, 12, 0, 0, 0, time.UTC),
	})
	require.NoError(t, err)
	require.Zero(t, before.User.BalanceTime)
	require.False(t, before.User.TrialUsed)

	inside, err := service.RegisterLicenseUser(RegisterLicenseUserInput{
		App: app, Username: "window_user", Password: "Secret123", TrialIP: "127.0.0.62",
		Now: time.Date(2026, 10, 15, 12, 0, 0, 0, time.UTC),
	})
	require.NoError(t, err)
	require.Equal(t, 60, inside.User.BalanceTime)
	require.True(t, inside.User.TrialUsed)

	// Only the gifted sign-up leaves a trial record.
	var records int64
	require.NoError(t, db.Model(&models.TrialRecord{}).Where("app_id = ?", app.AppID).Count(&records).Error)
	require.EqualValues(t, 1, records)
}

func TestTrialGrantFollowsBillingMode(t *testing.T) {
	cases := []struct {
		name       string
		app        models.App
		wantTime   int
		wantPoints int
	}{
		{"time billing gifts time", models.App{BillingMode: "time", TrialTime: 60, TrialPoints: 10}, 60, 0},
		{"empty billing mode counts as time", models.App{TrialTime: 60, TrialPoints: 10}, 60, 0},
		{"points billing gifts points", models.App{BillingMode: "points", TrialTime: 60, TrialPoints: 10}, 0, 10},
		{"negative values gift nothing", models.App{BillingMode: "points", TrialPoints: -5}, 0, 0},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			gotTime, gotPoints := trialGrant(&tc.app)
			require.Equal(t, tc.wantTime, gotTime)
			require.Equal(t, tc.wantPoints, gotPoints)
		})
	}
}

func TestClientAuthServiceRegisterLicenseUserIgnoresLegacyTrialLimit(t *testing.T) {
	db := setupClientAuthServiceTestDB(t)
	service := NewClientAuthService(db)
	// The stored trial limit is no longer enforced, even when an old app still has it switched on.
	app := &models.App{
		AppID:             "app-register-trial-quota",
		TrialLimitEnabled: true,
		TrialLimit:        1,
		AllowTrial:        true,
		TrialTime:         60,
	}
	require.NoError(t, db.Create(app).Error)

	first, err := service.RegisterLicenseUser(RegisterLicenseUserInput{
		App: app, Username: "first_trial_user", Password: "Secret123",
		DeviceID: "device-register-trial", TrialIP: "127.0.0.51",
	})
	require.NoError(t, err)
	require.NotNil(t, first.User)
	require.True(t, first.User.TrialUsed)
	require.Equal(t, 60, first.User.BalanceTime)

	second, err := service.RegisterLicenseUser(RegisterLicenseUserInput{
		App: app, Username: "second_trial_user", Password: "Secret123",
		DeviceID: "device-register-trial", TrialIP: "127.0.0.52",
	})
	require.NoError(t, err)
	require.Equal(t, 60, second.User.BalanceTime)

	var users, records int64
	require.NoError(t, db.Model(&models.LicenseUser{}).Where("app_id = ?", app.AppID).Count(&users).Error)
	require.NoError(t, db.Model(&models.TrialRecord{}).Where("app_id = ?", app.AppID).Count(&records).Error)
	require.EqualValues(t, 2, users)
	require.EqualValues(t, 2, records)

	var record models.TrialRecord
	require.NoError(t, db.Where("app_id = ? AND username = ?", app.AppID, first.User.Username).First(&record).Error)
	require.Equal(t, "device-register-trial", record.DeviceID)
	require.Equal(t, "127.0.0.51", record.IP)
}

func TestClientAuthServiceControlLoginSessionsDeletesKickedSessionCaches(t *testing.T) {
	db := setupClientAuthServiceTestDB(t)
	oldCache := core.Cache
	cache := &recordingCache{}
	core.Cache = cache
	t.Cleanup(func() { core.Cache = oldCache })

	service := NewClientAuthService(db)
	app := &models.App{
		AppID:              "app-login-session-cache",
		AllowMultiInstance: false,
		AllowMultiDevice:   false,
	}
	user := &models.LicenseUser{UserID: "user-login-session-cache", AppID: app.AppID}
	now := time.Now()
	sessions := []models.Session{
		{SessionID: "session-login-cache-1", AppID: app.AppID, UserID: user.UserID, SessionToken: "token-login-cache-1", DeviceID: "device-a", Status: models.SessionStatusOnline, LastHeartbeatAt: now},
		{SessionID: "session-login-cache-2", AppID: app.AppID, UserID: user.UserID, SessionToken: "token-login-cache-2", DeviceID: "device-b", Status: models.SessionStatusOnline, LastHeartbeatAt: now},
	}
	require.NoError(t, db.Create(&sessions).Error)

	service.controlLoginSessions(app, user, "device-c")

	require.ElementsMatch(t, []string{
		core.SessionCachePrefix + "token-login-cache-1",
		core.SessionCachePrefix + "token-login-cache-2",
		heartbeatFreshCachePrefix + "token-login-cache-1",
		heartbeatFreshCachePrefix + "token-login-cache-2",
	}, cache.deleted)
}

func TestClientAuthServiceMarkLoginSessionTargetsOfflineDeletesKnownCaches(t *testing.T) {
	db := setupClientAuthServiceTestDB(t)
	oldCache := core.Cache
	cache := &recordingCache{}
	core.Cache = cache
	t.Cleanup(func() { core.Cache = oldCache })

	service := NewClientAuthService(db)
	sessions := []models.Session{
		{SessionID: "session-target-a", AppID: "app-target", UserID: "user-target", SessionToken: "token-target-a", Status: models.SessionStatusOnline},
		{SessionID: "session-target-b", AppID: "app-target", UserID: "user-target", SessionToken: "token-target-b", Status: models.SessionStatusOnline},
	}
	require.NoError(t, db.Create(&sessions).Error)

	service.markLoginSessionTargetsOffline([]loginSessionCleanupTarget{
		{SessionID: "session-target-a", SessionToken: "token-target-a"},
		{SessionID: "session-target-b", SessionToken: "token-target-b"},
	})

	var offlineCount int64
	require.NoError(t, db.Model(&models.Session{}).
		Where("app_id = ? AND status = ?", "app-target", models.SessionStatusOffline).
		Count(&offlineCount).Error)
	require.Equal(t, int64(2), offlineCount)
	require.ElementsMatch(t, []string{
		core.SessionCachePrefix + "token-target-a",
		core.SessionCachePrefix + "token-target-b",
		heartbeatFreshCachePrefix + "token-target-a",
		heartbeatFreshCachePrefix + "token-target-b",
	}, cache.deleted)
}

func TestClientAuthServiceRegisterLicenseUserRejectsDuplicateUsername(t *testing.T) {
	db := setupClientAuthServiceTestDB(t)
	service := NewClientAuthService(db)
	app := &models.App{AppID: "app-register-duplicate-username"}
	require.NoError(t, db.Create(&models.LicenseUser{
		AppID:        app.AppID,
		Username:     "same_user",
		PasswordHash: "hash",
		Status:       models.UserStatusActive,
	}).Error)

	_, err := service.RegisterLicenseUser(RegisterLicenseUserInput{
		App:      app,
		Username: "same_user",
		Password: "Secret123",
	})
	require.True(t, errors.Is(err, ErrRegisterUsernameExists))
}

func TestClientAuthServiceRegisterLicenseUserMapsCreateDuplicateUsername(t *testing.T) {
	db := setupClientAuthServiceTestDB(t)
	service := NewClientAuthService(db)
	app := &models.App{AppID: "app-register-create-duplicate"}

	callbackName := "test:insert_duplicate_license_user"
	insertedDuplicate := false
	require.NoError(t, db.Callback().Create().Before("gorm:create").Register(callbackName, func(tx *gorm.DB) {
		user, ok := tx.Statement.Dest.(*models.LicenseUser)
		if insertedDuplicate || !ok || user.AppID != app.AppID || user.Username != "race_user" {
			return
		}
		insertedDuplicate = true
		require.NoError(t, tx.Session(&gorm.Session{SkipHooks: true}).Create(&models.LicenseUser{
			AppID:        app.AppID,
			Username:     "race_user",
			PasswordHash: "other-hash",
			Status:       models.UserStatusActive,
		}).Error)
	}))
	t.Cleanup(func() {
		require.NoError(t, db.Callback().Create().Remove(callbackName))
	})

	_, err := service.RegisterLicenseUser(RegisterLicenseUserInput{
		App:      app,
		Username: "race_user",
		Password: "Secret123",
	})
	require.ErrorIs(t, err, ErrRegisterUsernameExists)
}

func TestClientAuthServiceRegisterLicenseUserRejectsDuplicateEmail(t *testing.T) {
	db := setupClientAuthServiceTestDB(t)
	service := NewClientAuthService(db)
	app := &models.App{AppID: "app-register-duplicate-email"}
	require.NoError(t, db.Create(&models.LicenseUser{
		AppID:        app.AppID,
		Username:     "existing_user",
		PasswordHash: "hash",
		Email:        "same@example.com",
		Status:       models.UserStatusActive,
	}).Error)

	_, err := service.RegisterLicenseUser(RegisterLicenseUserInput{
		App:      app,
		Username: "new_user",
		Password: "Secret123",
		Email:    "same@example.com",
	})
	require.True(t, errors.Is(err, ErrRegisterEmailExists))
}

func TestClientAuthServiceRegisterLicenseUserRejectsDuplicatePhone(t *testing.T) {
	db := setupClientAuthServiceTestDB(t)
	service := NewClientAuthService(db)
	app := &models.App{AppID: "app-register-duplicate-phone"}
	require.NoError(t, db.Create(&models.LicenseUser{
		AppID:        app.AppID,
		Username:     "existing_user",
		PasswordHash: "hash",
		Phone:        "13900000000",
		Status:       models.UserStatusActive,
	}).Error)

	_, err := service.RegisterLicenseUser(RegisterLicenseUserInput{
		App:      app,
		Username: "new_user",
		Password: "Secret123",
		Phone:    "13900000000",
	})
	require.True(t, errors.Is(err, ErrRegisterPhoneExists))
}

func TestClientAuthServiceCheckAccountLoginRejectsMissingAndLockedUsers(t *testing.T) {
	db := setupClientAuthServiceTestDB(t)
	service := NewClientAuthService(db)
	app := &models.App{
		AppID:                "app-account-check-missing-locked",
		ResetFailMaxAttempts: 3,
		ResetFailLockMinutes: 15,
	}

	missingResult, err := service.CheckAccountLogin(AccountLoginCheckInput{
		App:      app,
		Username: "missing_user",
		Password: "Secret123",
	})
	require.NoError(t, err)
	require.Equal(t, AccountLoginCheckFailureInvalidCredentials, missingResult.Failure)
	require.Nil(t, missingResult.User)

	passwordHash, err := bcrypt.GenerateFromPassword([]byte("Secret123"), bcrypt.DefaultCost)
	require.NoError(t, err)
	lockedUntil := time.Now().Add(10 * time.Minute)
	user := models.LicenseUser{
		UserID:         "user-account-check-locked",
		AppID:          app.AppID,
		Username:       "locked_user",
		PasswordHash:   string(passwordHash),
		Status:         models.UserStatusActive,
		LockedUntil:    &lockedUntil,
		BalanceTime:    60,
		LoginFailCount: 2,
	}
	require.NoError(t, db.Create(&user).Error)

	lockedResult, err := service.CheckAccountLogin(AccountLoginCheckInput{
		App:      app,
		Username: user.Username,
		Password: "Secret123",
		Now:      time.Now(),
	})
	require.NoError(t, err)
	require.Equal(t, AccountLoginCheckFailureLocked, lockedResult.Failure)
	require.Equal(t, user.UserID, lockedResult.User.UserID)

	var storedUser models.LicenseUser
	require.NoError(t, db.Where("user_id = ?", user.UserID).First(&storedUser).Error)
	require.Equal(t, 2, storedUser.LoginFailCount)
}

func TestClientAuthServiceCheckAccountLoginWrongPasswordIncrementsAndLocks(t *testing.T) {
	db := setupClientAuthServiceTestDB(t)
	service := NewClientAuthService(db)
	now := time.Date(2026, 5, 6, 12, 30, 0, 0, time.UTC)
	app := &models.App{
		AppID:                "app-account-check-wrong-password",
		ResetFailMaxAttempts: 3,
		ResetFailLockMinutes: 20,
	}
	passwordHash, err := bcrypt.GenerateFromPassword([]byte("Secret123"), bcrypt.DefaultCost)
	require.NoError(t, err)
	user := models.LicenseUser{
		UserID:         "user-account-check-wrong",
		AppID:          app.AppID,
		Username:       "wrong_user",
		PasswordHash:   string(passwordHash),
		Status:         models.UserStatusActive,
		BalanceTime:    60,
		LoginFailCount: 1,
	}
	require.NoError(t, db.Create(&user).Error)

	result, err := service.CheckAccountLogin(AccountLoginCheckInput{
		App:      app,
		Username: user.Username,
		Password: "Wrong123",
		Now:      now,
	})
	require.NoError(t, err)
	require.Equal(t, AccountLoginCheckFailureInvalidCredentials, result.Failure)
	require.Equal(t, 2, result.User.LoginFailCount)

	var storedUser models.LicenseUser
	require.NoError(t, db.Where("user_id = ?", user.UserID).First(&storedUser).Error)
	require.Equal(t, 2, storedUser.LoginFailCount)
	require.Nil(t, storedUser.LockedUntil)

	result, err = service.CheckAccountLogin(AccountLoginCheckInput{
		App:      app,
		Username: user.Username,
		Password: "Wrong123",
		Now:      now,
	})
	require.NoError(t, err)
	require.Equal(t, AccountLoginCheckFailureLockedByFailures, result.Failure)
	require.Equal(t, 3, result.User.LoginFailCount)
	require.NotNil(t, result.User.LockedUntil)
	require.True(t, result.User.LockedUntil.Equal(now.Add(20*time.Minute)))

	require.NoError(t, db.Where("user_id = ?", user.UserID).First(&storedUser).Error)
	require.Equal(t, 3, storedUser.LoginFailCount)
	require.NotNil(t, storedUser.LockedUntil)
	require.True(t, storedUser.LockedUntil.Equal(now.Add(20*time.Minute)))
}

func TestClientAuthServiceCheckAccountLoginRejectsBusyAdmissionBeforeFailedCredentialWrite(t *testing.T) {
	db := setupClientAuthServiceTestDB(t)
	service := NewClientAuthService(db)
	oldConfig := config.ConfigData
	config.ConfigData = config.DefaultConfig()
	config.ConfigData.Database.Type = "sqlite"
	t.Cleanup(func() {
		config.ConfigData = oldConfig
	})

	passwordHash, err := bcrypt.GenerateFromPassword([]byte("correct-password"), bcrypt.MinCost)
	require.NoError(t, err)
	app := &models.App{AppID: "app-account-login-failure-admission", ResetFailMaxAttempts: 3, ResetFailLockMinutes: 10}
	user := &models.LicenseUser{
		UserID:         "user-account-login-failure-admission",
		AppID:          app.AppID,
		Username:       "failure_admission_user",
		PasswordHash:   string(passwordHash),
		Status:         models.UserStatusActive,
		LoginFailCount: 1,
	}
	require.NoError(t, db.Create(user).Error)

	release, acquired := kit.TryAcquireSQLiteWriteAdmission()
	require.True(t, acquired)
	defer release()

	result, err := service.CheckAccountLogin(AccountLoginCheckInput{
		App:      app,
		Username: user.Username,
		Password: "wrong-password",
		Now:      time.Date(2026, 7, 17, 16, 0, 0, 0, time.UTC),
	})
	require.Nil(t, result)
	require.ErrorIs(t, err, ErrSQLiteWriteAdmissionBusy)

	var storedUser models.LicenseUser
	require.NoError(t, db.Where("user_id = ?", user.UserID).First(&storedUser).Error)
	require.Equal(t, 1, storedUser.LoginFailCount)
	require.Nil(t, storedUser.LockedUntil)
}

func TestClientAuthServiceCheckAccountLoginVerifiesCorrectPasswordWhileAdmissionIsBusy(t *testing.T) {
	db := setupClientAuthServiceTestDB(t)
	service := NewClientAuthService(db)
	oldConfig := config.ConfigData
	config.ConfigData = config.DefaultConfig()
	config.ConfigData.Database.Type = "sqlite"
	t.Cleanup(func() {
		config.ConfigData = oldConfig
	})

	passwordHash, err := bcrypt.GenerateFromPassword([]byte("correct-password"), bcrypt.MinCost)
	require.NoError(t, err)
	app := &models.App{AppID: "app-account-login-read-admission"}
	user := &models.LicenseUser{
		UserID:       "user-account-login-read-admission",
		AppID:        app.AppID,
		Username:     "read_admission_user",
		PasswordHash: string(passwordHash),
		Status:       models.UserStatusActive,
		BalanceTime:  1,
	}
	require.NoError(t, db.Create(user).Error)

	release, acquired := kit.TryAcquireSQLiteWriteAdmission()
	require.True(t, acquired)
	defer release()

	result, err := service.CheckAccountLogin(AccountLoginCheckInput{
		App:      app,
		Username: user.Username,
		Password: "correct-password",
		Now:      time.Date(2026, 7, 17, 16, 1, 0, 0, time.UTC),
	})
	require.NoError(t, err)
	require.NotNil(t, result)
	require.Empty(t, result.Failure)
	require.Equal(t, user.UserID, result.User.UserID)
}

func TestClientAuthServiceCheckAccountLoginStatusAndSuccess(t *testing.T) {
	db := setupClientAuthServiceTestDB(t)
	service := NewClientAuthService(db)
	app := &models.App{
		AppID:                "app-account-check-status",
		BillingMode:          "time",
		ResetFailMaxAttempts: 3,
		ResetFailLockMinutes: 15,
	}
	passwordHash, err := bcrypt.GenerateFromPassword([]byte("Secret123"), bcrypt.DefaultCost)
	require.NoError(t, err)

	bannedUser := models.LicenseUser{
		UserID:       "user-account-check-banned",
		AppID:        app.AppID,
		Username:     "banned_user",
		PasswordHash: string(passwordHash),
		Status:       models.UserStatusBanned,
		BalanceTime:  60,
	}
	expiredUser := models.LicenseUser{
		UserID:       "user-account-check-expired",
		AppID:        app.AppID,
		Username:     "expired_user",
		PasswordHash: string(passwordHash),
		Status:       models.UserStatusActive,
		BalanceTime:  0,
	}
	activeUser := models.LicenseUser{
		UserID:       "user-account-check-active",
		AppID:        app.AppID,
		Username:     "active_user",
		PasswordHash: string(passwordHash),
		Status:       models.UserStatusActive,
		BalanceTime:  30,
	}
	require.NoError(t, db.Create(&bannedUser).Error)
	require.NoError(t, db.Create(&expiredUser).Error)
	require.NoError(t, db.Create(&activeUser).Error)

	bannedResult, err := service.CheckAccountLogin(AccountLoginCheckInput{
		App:      app,
		Username: bannedUser.Username,
		Password: "Secret123",
	})
	require.NoError(t, err)
	require.Equal(t, AccountLoginCheckFailureBanned, bannedResult.Failure)
	require.Equal(t, bannedUser.UserID, bannedResult.User.UserID)

	expiredResult, err := service.CheckAccountLogin(AccountLoginCheckInput{
		App:      app,
		Username: expiredUser.Username,
		Password: "Secret123",
	})
	require.NoError(t, err)
	require.Equal(t, AccountLoginCheckFailureNone, expiredResult.Failure)
	require.True(t, expiredResult.IsExpired)
	require.Equal(t, expiredUser.UserID, expiredResult.User.UserID)

	activeResult, err := service.CheckAccountLogin(AccountLoginCheckInput{
		App:      app,
		Username: activeUser.Username,
		Password: "Secret123",
	})
	require.NoError(t, err)
	require.Equal(t, AccountLoginCheckFailureNone, activeResult.Failure)
	require.False(t, activeResult.IsExpired)
	require.Equal(t, activeUser.UserID, activeResult.User.UserID)
}

func TestClientAuthServiceCheckAccountLoginLoadsOnlyLoginFields(t *testing.T) {
	db := setupClientAuthServiceTestDB(t)
	service := NewClientAuthService(db)
	app := &models.App{
		AppID:       "app-account-check-slim-user",
		BillingMode: "points",
	}
	passwordHash, err := bcrypt.GenerateFromPassword([]byte("Secret123"), bcrypt.DefaultCost)
	require.NoError(t, err)
	pendingExpires := time.Date(2026, 5, 6, 11, 0, 0, 0, time.UTC)
	resetLockedUntil := time.Date(2026, 5, 6, 12, 0, 0, 0, time.UTC)
	lastResetAt := time.Date(2026, 5, 6, 10, 30, 0, 0, time.UTC)
	lastLoginAt := time.Date(2026, 5, 6, 9, 30, 0, 0, time.UTC)
	user := models.LicenseUser{
		UserID:               "user-account-check-slim",
		AppID:                app.AppID,
		AgentID:              "agent-cold-field",
		Username:             "slim_user",
		PasswordHash:         string(passwordHash),
		Email:                "slim@example.test",
		Phone:                "13800138000",
		Status:               models.UserStatusActive,
		VipLevel:             2,
		BalancePoints:        88,
		DeviceID:             "device-slim",
		UnbindQuota:          1,
		UnbindCountToday:     2,
		LastUnbindAt:         &lastResetAt,
		AdminUnbindCount:     3,
		LoginCount:           4,
		LoginFailCount:       1,
		LastLoginAt:          &lastLoginAt,
		LastLoginIP:          "10.0.0.8",
		PendingVerifyCode:    "cold-code",
		PendingVerifyExpires: &pendingExpires,
		ResetFailCount:       7,
		ResetLockedUntil:     &resetLockedUntil,
		LastResetAt:          &lastResetAt,
		TrialUsed:            true,
	}
	require.NoError(t, db.Create(&user).Error)

	result, err := service.CheckAccountLogin(AccountLoginCheckInput{
		App:      app,
		Username: user.Username,
		Password: "Secret123",
	})
	require.NoError(t, err)
	require.Empty(t, result.Failure)
	require.NotNil(t, result.User)
	require.Equal(t, user.UserID, result.User.UserID)
	require.Equal(t, user.AppID, result.User.AppID)
	require.Equal(t, user.Username, result.User.Username)
	require.Equal(t, user.Email, result.User.Email)
	require.Equal(t, user.Phone, result.User.Phone)
	require.Equal(t, user.VipLevel, result.User.VipLevel)
	require.Equal(t, user.BalancePoints, result.User.BalancePoints)
	require.Equal(t, user.DeviceID, result.User.DeviceID)
	require.Equal(t, user.UnbindQuota, result.User.UnbindQuota)
	require.Equal(t, user.UnbindCountToday, result.User.UnbindCountToday)
	require.NotNil(t, result.User.LastUnbindAt)
	require.Equal(t, user.AdminUnbindCount, result.User.AdminUnbindCount)
	require.Equal(t, user.LoginCount, result.User.LoginCount)
	require.Equal(t, user.LoginFailCount, result.User.LoginFailCount)
	require.NotNil(t, result.User.LastLoginAt)
	require.Equal(t, user.LastLoginIP, result.User.LastLoginIP)
	require.Empty(t, result.User.AgentID)
	require.Empty(t, result.User.PendingVerifyCode)
	require.Nil(t, result.User.PendingVerifyExpires)
	require.Zero(t, result.User.ResetFailCount)
	require.Nil(t, result.User.ResetLockedUntil)
	require.Nil(t, result.User.LastResetAt)
	require.False(t, result.User.TrialUsed)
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

func TestClientAuthServiceCheckChangePasswordRejectsMissingAndOldPassword(t *testing.T) {
	db := setupClientAuthServiceTestDB(t)
	service := NewClientAuthService(db)
	app := &models.App{AppID: "app-change-password-rejects"}

	_, err := service.CheckChangePassword(ChangePasswordCheckInput{
		App:         app,
		Username:    "missing_user",
		OldPassword: "Secret123",
	})
	require.True(t, errors.Is(err, ErrChangePasswordAccountNotFound))

	passwordHash, err := bcrypt.GenerateFromPassword([]byte("Secret123"), bcrypt.DefaultCost)
	require.NoError(t, err)
	user := models.LicenseUser{
		UserID:       "user-change-password-wrong-old",
		AppID:        app.AppID,
		Username:     "change_user",
		PasswordHash: string(passwordHash),
		Status:       models.UserStatusActive,
	}
	require.NoError(t, db.Create(&user).Error)

	_, err = service.CheckChangePassword(ChangePasswordCheckInput{
		App:         app,
		Username:    user.Username,
		OldPassword: "Wrong123",
	})
	require.True(t, errors.Is(err, ErrChangePasswordOldPasswordIncorrect))
}

func TestClientAuthServiceCheckChangePasswordRereadFailures(t *testing.T) {
	t.Run("missing on reread", func(t *testing.T) {
		db := setupClientAuthServiceTestDB(t)
		service := NewClientAuthService(db)
		app := &models.App{AppID: "app-change-password-reread-missing"}
		passwordHash, err := bcrypt.GenerateFromPassword([]byte("Secret123"), bcrypt.DefaultCost)
		require.NoError(t, err)
		user := models.LicenseUser{
			UserID:       "user-change-password-reread-missing",
			AppID:        app.AppID,
			Username:     "reread_missing",
			PasswordHash: string(passwordHash),
			Status:       models.UserStatusActive,
		}
		require.NoError(t, db.Create(&user).Error)

		queryCount := 0
		callbackName := "test:delete_change_password_user_after_first_query"
		require.NoError(t, db.Callback().Query().After("gorm:query").Register(callbackName, func(tx *gorm.DB) {
			if tx.Statement.Schema == nil || tx.Statement.Schema.Name != "LicenseUser" {
				return
			}
			queryCount++
			if queryCount == 1 {
				_ = tx.Session(&gorm.Session{NewDB: true}).Delete(&models.LicenseUser{}, "user_id = ?", user.UserID).Error
			}
		}))
		t.Cleanup(func() {
			_ = db.Callback().Query().Remove(callbackName)
		})

		_, err = service.CheckChangePassword(ChangePasswordCheckInput{
			App:         app,
			Username:    user.Username,
			OldPassword: "Secret123",
		})
		require.Error(t, err)
		require.False(t, errors.Is(err, ErrChangePasswordOldPasswordIncorrect))
		require.False(t, errors.Is(err, ErrChangePasswordAccountNotFound))
	})

	t.Run("changed password on reread", func(t *testing.T) {
		db := setupClientAuthServiceTestDB(t)
		service := NewClientAuthService(db)
		app := &models.App{AppID: "app-change-password-reread-changed"}
		passwordHash, err := bcrypt.GenerateFromPassword([]byte("Secret123"), bcrypt.DefaultCost)
		require.NoError(t, err)
		changedHash, err := bcrypt.GenerateFromPassword([]byte("Changed123"), bcrypt.DefaultCost)
		require.NoError(t, err)
		user := models.LicenseUser{
			UserID:       "user-change-password-reread-changed",
			AppID:        app.AppID,
			Username:     "reread_changed",
			PasswordHash: string(passwordHash),
			Status:       models.UserStatusActive,
		}
		require.NoError(t, db.Create(&user).Error)

		queryCount := 0
		callbackName := "test:update_change_password_hash_after_first_query"
		require.NoError(t, db.Callback().Query().After("gorm:query").Register(callbackName, func(tx *gorm.DB) {
			if tx.Statement.Schema == nil || tx.Statement.Schema.Name != "LicenseUser" {
				return
			}
			queryCount++
			if queryCount == 1 {
				_ = tx.Session(&gorm.Session{NewDB: true}).
					Model(&models.LicenseUser{}).
					Where("user_id = ?", user.UserID).
					Update("password_hash", string(changedHash)).Error
			}
		}))
		t.Cleanup(func() {
			_ = db.Callback().Query().Remove(callbackName)
		})

		_, err = service.CheckChangePassword(ChangePasswordCheckInput{
			App:         app,
			Username:    user.Username,
			OldPassword: "Secret123",
		})
		require.True(t, errors.Is(err, ErrChangePasswordOldPasswordIncorrect))
	})
}

func TestClientAuthServiceUpdateChangePassword(t *testing.T) {
	db := setupClientAuthServiceTestDB(t)
	service := NewClientAuthService(db)
	passwordHash, err := bcrypt.GenerateFromPassword([]byte("Secret123"), bcrypt.DefaultCost)
	require.NoError(t, err)
	user := models.LicenseUser{
		UserID:       "user-change-password-update",
		AppID:        "app-change-password-update",
		Username:     "update_user",
		PasswordHash: string(passwordHash),
		Status:       models.UserStatusActive,
	}
	require.NoError(t, db.Create(&user).Error)

	err = service.UpdateChangePassword(ChangePasswordUpdateInput{
		User:        &user,
		NewPassword: "NewSecret123",
	})
	require.NoError(t, err)

	var storedUser models.LicenseUser
	require.NoError(t, db.Where("user_id = ?", user.UserID).First(&storedUser).Error)
	require.NoError(t, bcrypt.CompareHashAndPassword([]byte(storedUser.PasswordHash), []byte("NewSecret123")))
	require.Error(t, bcrypt.CompareHashAndPassword([]byte(storedUser.PasswordHash), []byte("Secret123")))
}

func TestClientAuthServiceCreateChangePasswordLog(t *testing.T) {
	db := setupClientAuthServiceTestDB(t)
	service := NewClientAuthService(db)

	err := service.CreateChangePasswordLog(ChangePasswordLogInput{
		AppID:         "app-change-password-log",
		Username:      "log_user",
		EmailOrPhone:  "log@example.com",
		DeviceID:      "device-log",
		IP:            "127.0.0.10",
		UserAgent:     "HexLM-Test",
		DeviceInfo:    "Windows 11",
		ClientVersion: "1.0.0",
		Success:       false,
		FailReason:    "旧的密码不正确",
	})
	require.NoError(t, err)

	var log models.ChangePasswordLog
	require.NoError(t, db.Where("app_id = ? AND username = ?", "app-change-password-log", "log_user").First(&log).Error)
	require.Equal(t, "log@example.com", log.EmailOrPhone)
	require.Equal(t, "device-log", log.DeviceID)
	require.Equal(t, "Windows 11", log.DeviceInfo)
	require.Equal(t, "127.0.0.10", log.IP)
	require.Equal(t, "HexLM-Test", log.UserAgent)
	require.Equal(t, "1.0.0", log.ClientVersion)
	require.False(t, log.Success)
	require.Equal(t, "旧的密码不正确", log.FailReason)
}

func TestClientAuthServiceCheckForgetPasswordRejectsMissingAndContactMismatch(t *testing.T) {
	db := setupClientAuthServiceTestDB(t)
	service := NewClientAuthService(db)
	app := &models.App{AppID: "app-forget-password-rejects"}
	passwordHash, err := bcrypt.GenerateFromPassword([]byte("Secret123"), bcrypt.DefaultCost)
	require.NoError(t, err)
	user := models.LicenseUser{
		UserID:       "user-forget-password-rejects",
		AppID:        app.AppID,
		Username:     "forget_user",
		PasswordHash: string(passwordHash),
		Email:        "forget@example.com",
		Phone:        "13900000000",
		Status:       models.UserStatusActive,
	}
	require.NoError(t, db.Create(&user).Error)

	_, err = service.CheckForgetPassword(ForgetPasswordCheckInput{
		App:      app,
		Username: "missing_user",
	})
	require.True(t, errors.Is(err, ErrForgetPasswordAccountNotFound))

	result, err := service.CheckForgetPassword(ForgetPasswordCheckInput{
		App:      app,
		Username: user.Username,
	})
	require.NoError(t, err)
	require.Equal(t, user.UserID, result.User.UserID)

	err = service.ValidateForgetPasswordContact(ForgetPasswordContactInput{
		User:         result.User,
		EmailOrPhone: "wrong@example.com",
	})
	require.True(t, errors.Is(err, ErrForgetPasswordContactNotMatch))

	require.NoError(t, service.ValidateForgetPasswordContact(ForgetPasswordContactInput{
		User:         result.User,
		EmailOrPhone: user.Email,
	}))
	require.NoError(t, service.ValidateForgetPasswordContact(ForgetPasswordContactInput{
		User:         result.User,
		EmailOrPhone: user.Phone,
	}))
}

func TestClientAuthServiceUpdateForgetPassword(t *testing.T) {
	db := setupClientAuthServiceTestDB(t)
	service := NewClientAuthService(db)
	passwordHash, err := bcrypt.GenerateFromPassword([]byte("Secret123"), bcrypt.DefaultCost)
	require.NoError(t, err)
	user := models.LicenseUser{
		UserID:       "user-forget-password-update",
		AppID:        "app-forget-password-update",
		Username:     "forget_update_user",
		PasswordHash: string(passwordHash),
		Status:       models.UserStatusActive,
	}
	require.NoError(t, db.Create(&user).Error)

	err = service.UpdateForgetPassword(ForgetPasswordUpdateInput{
		User:        &user,
		NewPassword: "NewSecret123",
	})
	require.NoError(t, err)

	var storedUser models.LicenseUser
	require.NoError(t, db.Where("user_id = ?", user.UserID).First(&storedUser).Error)
	require.NoError(t, bcrypt.CompareHashAndPassword([]byte(storedUser.PasswordHash), []byte("NewSecret123")))
	require.Error(t, bcrypt.CompareHashAndPassword([]byte(storedUser.PasswordHash), []byte("Secret123")))
}

func TestClientAuthServiceCreateForgetPasswordLog(t *testing.T) {
	db := setupClientAuthServiceTestDB(t)
	service := NewClientAuthService(db)

	err := service.CreateForgetPasswordLog(ForgetPasswordLogInput{
		AppID:         "app-forget-password-log",
		Username:      "log_user",
		EmailOrPhone:  "log@example.com",
		DeviceID:      "device-log",
		IP:            "127.0.0.11",
		UserAgent:     "HexLM-Test",
		DeviceInfo:    "Windows 11",
		ClientVersion: "1.0.0",
		Success:       false,
		FailReason:    "邮箱/手机不存在",
	})
	require.NoError(t, err)

	var log models.ForgetPasswordLog
	require.NoError(t, db.Where("app_id = ? AND username = ?", "app-forget-password-log", "log_user").First(&log).Error)
	require.Equal(t, "log@example.com", log.EmailOrPhone)
	require.Equal(t, "device-log", log.DeviceID)
	require.Equal(t, "Windows 11", log.DeviceInfo)
	require.Equal(t, "127.0.0.11", log.IP)
	require.Equal(t, "HexLM-Test", log.UserAgent)
	require.Equal(t, "1.0.0", log.ClientVersion)
	require.False(t, log.Success)
	require.Equal(t, "邮箱/手机不存在", log.FailReason)
}

func TestClientAuthServiceCheckResetRequestRejectsMissingAndBanned(t *testing.T) {
	db := setupClientAuthServiceTestDB(t)
	service := NewClientAuthService(db)
	app := &models.App{AppID: "app-reset-request-rejects", ResetDailyLimit: 3}
	passwordHash, err := bcrypt.GenerateFromPassword([]byte("Secret123"), bcrypt.DefaultCost)
	require.NoError(t, err)
	bannedUser := models.LicenseUser{
		UserID:       "user-reset-request-banned",
		AppID:        app.AppID,
		Username:     "banned_reset_user",
		PasswordHash: string(passwordHash),
		Status:       models.UserStatusBanned,
	}
	require.NoError(t, db.Create(&bannedUser).Error)

	missingResult, err := service.CheckResetRequest(ResetRequestCheckInput{
		App:      app,
		Username: "missing_user",
	})
	require.NoError(t, err)
	require.Equal(t, ResetRequestFailureNotFound, missingResult.Failure)
	require.Nil(t, missingResult.User)

	bannedResult, err := service.CheckResetRequest(ResetRequestCheckInput{
		App:      app,
		Username: bannedUser.Username,
	})
	require.NoError(t, err)
	require.Equal(t, ResetRequestFailureBanned, bannedResult.Failure)
	require.Equal(t, bannedUser.UserID, bannedResult.User.UserID)
}

func TestClientAuthServiceCheckResetRequestRejectsLockedAndDailyLimit(t *testing.T) {
	db := setupClientAuthServiceTestDB(t)
	service := NewClientAuthService(db)
	now := time.Date(2026, 5, 12, 10, 0, 0, 0, time.UTC)
	app := &models.App{AppID: "app-reset-request-locked-daily", ResetDailyLimit: 3}
	passwordHash, err := bcrypt.GenerateFromPassword([]byte("Secret123"), bcrypt.DefaultCost)
	require.NoError(t, err)
	lockedUntil := now.Add(42 * time.Minute)
	lastLoginAt := now.Add(-time.Hour)
	users := []models.LicenseUser{
		{
			UserID:       "user-reset-request-locked",
			AppID:        app.AppID,
			Username:     "locked_reset_user",
			PasswordHash: string(passwordHash),
			Status:       models.UserStatusActive,
			LockedUntil:  &lockedUntil,
		},
		{
			UserID:       "user-reset-request-daily-limit",
			AppID:        app.AppID,
			Username:     "daily_limit_reset_user",
			PasswordHash: string(passwordHash),
			Status:       models.UserStatusActive,
			LoginCount:   3,
			LastLoginAt:  &lastLoginAt,
		},
	}
	require.NoError(t, db.Create(&users).Error)

	lockedResult, err := service.CheckResetRequest(ResetRequestCheckInput{
		App:      app,
		Username: "locked_reset_user",
		Now:      now,
	})
	require.NoError(t, err)
	require.Equal(t, ResetRequestFailureLocked, lockedResult.Failure)
	require.Equal(t, 42, lockedResult.LockedRemainingMinutes)

	dailyResult, err := service.CheckResetRequest(ResetRequestCheckInput{
		App:      app,
		Username: "daily_limit_reset_user",
		Now:      now,
	})
	require.NoError(t, err)
	require.Equal(t, ResetRequestFailureDailyLimit, dailyResult.Failure)
	require.Equal(t, "user-reset-request-daily-limit", dailyResult.User.UserID)
}

func TestClientAuthServiceCheckResetRequestAllowsValidUser(t *testing.T) {
	db := setupClientAuthServiceTestDB(t)
	service := NewClientAuthService(db)
	now := time.Date(2026, 5, 12, 10, 0, 0, 0, time.UTC)
	app := &models.App{AppID: "app-reset-request-valid", ResetDailyLimit: 3}
	passwordHash, err := bcrypt.GenerateFromPassword([]byte("Secret123"), bcrypt.DefaultCost)
	require.NoError(t, err)
	lastLoginAt := now.Add(-time.Hour)
	user := models.LicenseUser{
		UserID:       "user-reset-request-valid",
		AppID:        app.AppID,
		Username:     "valid_reset_user",
		PasswordHash: string(passwordHash),
		Status:       models.UserStatusActive,
		LoginCount:   2,
		LastLoginAt:  &lastLoginAt,
	}
	require.NoError(t, db.Create(&user).Error)

	result, err := service.CheckResetRequest(ResetRequestCheckInput{
		App:      app,
		Username: user.Username,
		Now:      now,
	})
	require.NoError(t, err)
	require.Equal(t, ResetRequestFailureNone, result.Failure)
	require.Equal(t, user.UserID, result.User.UserID)
}

func TestClientAuthServiceCheckResetCodeGateRejectsMissingBannedAndLocked(t *testing.T) {
	db := setupClientAuthServiceTestDB(t)
	service := NewClientAuthService(db)
	now := time.Date(2026, 5, 12, 11, 0, 0, 0, time.UTC)
	app := &models.App{AppID: "app-reset-code-gate-rejects", AuthMethods: "email", ResetCodeCooldown: 60, ResetCodeDailyLimit: 3}
	passwordHash, err := bcrypt.GenerateFromPassword([]byte("Secret123"), bcrypt.DefaultCost)
	require.NoError(t, err)
	lockedUntil := now.Add(20 * time.Minute)
	users := []models.LicenseUser{
		{
			UserID:       "user-reset-code-gate-banned",
			AppID:        app.AppID,
			Username:     "banned_code_user",
			PasswordHash: string(passwordHash),
			Status:       models.UserStatusBanned,
		},
		{
			UserID:       "user-reset-code-gate-locked",
			AppID:        app.AppID,
			Username:     "locked_code_user",
			PasswordHash: string(passwordHash),
			Status:       models.UserStatusActive,
			LockedUntil:  &lockedUntil,
		},
	}
	require.NoError(t, db.Create(&users).Error)

	missingResult, err := service.CheckResetCodeGate(ResetCodeGateInput{
		App:      app,
		Username: "missing_user",
		Method:   "email",
		Now:      now,
	})
	require.NoError(t, err)
	require.Equal(t, ResetCodeGateFailureNotFound, missingResult.Failure)
	require.Nil(t, missingResult.User)

	bannedResult, err := service.CheckResetCodeGate(ResetCodeGateInput{
		App:      app,
		Username: "banned_code_user",
		Method:   "email",
		Now:      now,
	})
	require.NoError(t, err)
	require.Equal(t, ResetCodeGateFailureBanned, bannedResult.Failure)
	require.Equal(t, "user-reset-code-gate-banned", bannedResult.User.UserID)

	lockedResult, err := service.CheckResetCodeGate(ResetCodeGateInput{
		App:      app,
		Username: "locked_code_user",
		Method:   "email",
		Now:      now,
	})
	require.NoError(t, err)
	require.Equal(t, ResetCodeGateFailureLocked, lockedResult.Failure)
	require.Equal(t, "user-reset-code-gate-locked", lockedResult.User.UserID)
}

func TestClientAuthServiceCheckResetCodeGateRejectsCooldownAndDailyLimit(t *testing.T) {
	db := setupClientAuthServiceTestDB(t)
	service := NewClientAuthService(db)
	now := time.Date(2026, 5, 12, 11, 0, 0, 0, time.UTC)
	app := &models.App{AppID: "app-reset-code-gate-limits", AuthMethods: "email", ResetCodeCooldown: 60, ResetCodeDailyLimit: 1}
	passwordHash, err := bcrypt.GenerateFromPassword([]byte("Secret123"), bcrypt.DefaultCost)
	require.NoError(t, err)
	cooldownUser := models.LicenseUser{
		UserID:       "user-reset-code-gate-cooldown",
		AppID:        app.AppID,
		Username:     "cooldown_code_user",
		PasswordHash: string(passwordHash),
		Status:       models.UserStatusActive,
		Email:        "cooldown@example.com",
	}
	dailyUser := models.LicenseUser{
		UserID:       "user-reset-code-gate-daily",
		AppID:        app.AppID,
		Username:     "daily_code_user",
		PasswordHash: string(passwordHash),
		Status:       models.UserStatusActive,
		Email:        "daily@example.com",
	}
	require.NoError(t, db.Create(&cooldownUser).Error)
	require.NoError(t, db.Create(&dailyUser).Error)
	require.NoError(t, db.Create(&models.EmailLog{
		AppID:      app.AppID,
		ToUserID:   cooldownUser.UserID,
		ToUsername: cooldownUser.Username,
		ToEmail:    cooldownUser.Email,
		Subject:    "code",
		Status:     models.EmailStatusSuccess,
		CreatedAt:  now.Add(-10 * time.Second),
	}).Error)
	require.NoError(t, db.Create(&[]models.EmailLog{
		{
			AppID:      app.AppID,
			ToUserID:   dailyUser.UserID,
			ToUsername: dailyUser.Username,
			ToEmail:    dailyUser.Email,
			Subject:    "code",
			Status:     models.EmailStatusFailed,
			CreatedAt:  now.Add(-2 * time.Hour),
		},
		{
			AppID:      app.AppID,
			ToUserID:   dailyUser.UserID,
			ToUsername: dailyUser.Username,
			ToEmail:    dailyUser.Email,
			Subject:    "code",
			Status:     models.EmailStatusSuccess,
			CreatedAt:  now.Add(-90 * time.Minute),
		},
	}).Error)

	cooldownResult, err := service.CheckResetCodeGate(ResetCodeGateInput{
		App:      app,
		Username: cooldownUser.Username,
		Method:   "email",
		Now:      now,
	})
	require.NoError(t, err)
	require.Equal(t, ResetCodeGateFailureCooldown, cooldownResult.Failure)
	require.Equal(t, 50, cooldownResult.CooldownRemaining)

	dailyResult, err := service.CheckResetCodeGate(ResetCodeGateInput{
		App:      app,
		Username: dailyUser.Username,
		Method:   "email",
		Now:      now,
	})
	require.NoError(t, err)
	require.Equal(t, ResetCodeGateFailureDailyLimit, dailyResult.Failure)
	require.Equal(t, dailyUser.UserID, dailyResult.User.UserID)
}

func TestCheckResetCodeSendCooldownFailsClosedOnDatabaseError(t *testing.T) {
	db := setupClientAuthServiceTestDB(t)
	sqlDB, err := db.DB()
	require.NoError(t, err)
	require.NoError(t, sqlDB.Close())

	allowed, remaining, err := checkResetCodeSendCooldownWithDB(
		db,
		"user-reset-code-gate-failure",
		"app-reset-code-gate-failure",
		"email",
		60,
		time.Date(2026, 8, 22, 12, 0, 0, 0, time.UTC),
	)
	require.Error(t, err)
	require.False(t, allowed)
	require.Zero(t, remaining)
}

func TestClientAuthServiceCheckResetCodeGateAllowsValidUser(t *testing.T) {
	db := setupClientAuthServiceTestDB(t)
	service := NewClientAuthService(db)
	now := time.Date(2026, 5, 12, 11, 0, 0, 0, time.UTC)
	app := &models.App{AppID: "app-reset-code-gate-valid", AuthMethods: "email", ResetCodeCooldown: 60, ResetCodeDailyLimit: 3}
	passwordHash, err := bcrypt.GenerateFromPassword([]byte("Secret123"), bcrypt.DefaultCost)
	require.NoError(t, err)
	user := models.LicenseUser{
		UserID:       "user-reset-code-gate-valid",
		AppID:        app.AppID,
		Username:     "valid_code_user",
		PasswordHash: string(passwordHash),
		Status:       models.UserStatusActive,
		Email:        "valid@example.com",
	}
	require.NoError(t, db.Create(&user).Error)
	require.NoError(t, db.Create(&models.EmailLog{
		AppID:      app.AppID,
		ToUserID:   user.UserID,
		ToUsername: user.Username,
		ToEmail:    user.Email,
		Subject:    "code",
		Status:     models.EmailStatusSuccess,
		CreatedAt:  now.Add(-2 * time.Hour),
	}).Error)

	result, err := service.CheckResetCodeGate(ResetCodeGateInput{
		App:      app,
		Username: user.Username,
		Method:   "email",
		Now:      now,
	})
	require.NoError(t, err)
	require.Equal(t, ResetCodeGateFailureNone, result.Failure)
	require.Equal(t, user.UserID, result.User.UserID)
}

func TestClientAuthServiceCheckResetCodeGateAllowsRetryAfterFailedDelivery(t *testing.T) {
	db := setupClientAuthServiceTestDB(t)
	service := NewClientAuthService(db)
	now := time.Date(2026, 5, 12, 11, 0, 0, 0, time.UTC)
	app := &models.App{AppID: "app-reset-code-gate-failed-retry", AuthMethods: "email", ResetCodeCooldown: 60, ResetCodeDailyLimit: 1}
	passwordHash, err := bcrypt.GenerateFromPassword([]byte("Secret123"), bcrypt.DefaultCost)
	require.NoError(t, err)
	user := models.LicenseUser{
		UserID:       "user-reset-code-gate-failed-retry",
		AppID:        app.AppID,
		Username:     "failed_delivery_user",
		PasswordHash: string(passwordHash),
		Status:       models.UserStatusActive,
		Email:        "failed-delivery@example.com",
	}
	require.NoError(t, db.Create(&user).Error)
	require.NoError(t, db.Create(&models.EmailLog{
		AppID:      app.AppID,
		ToUserID:   user.UserID,
		ToUsername: user.Username,
		ToEmail:    user.Email,
		Subject:    "code",
		Status:     models.EmailStatusFailed,
		CreatedAt:  now.Add(-10 * time.Second),
	}).Error)

	result, err := service.CheckResetCodeGate(ResetCodeGateInput{
		App:      app,
		Username: user.Username,
		Method:   "email",
		Now:      now,
	})
	require.NoError(t, err)
	require.Equal(t, ResetCodeGateFailureNone, result.Failure)
	require.Equal(t, user.UserID, result.User.UserID)
}

func TestClientAuthServiceCheckResetCodeGateExpiresStaleReservations(t *testing.T) {
	db := setupClientAuthServiceTestDB(t)
	service := NewClientAuthService(db)
	now := time.Date(2026, 5, 12, 11, 0, 0, 0, time.UTC)
	app := &models.App{AppID: "app-reset-code-gate-expired", AuthMethods: "email", ResetCodeCooldown: 60, ResetCodeDailyLimit: 1}
	passwordHash, err := bcrypt.GenerateFromPassword([]byte("Secret123"), bcrypt.DefaultCost)
	require.NoError(t, err)
	user := models.LicenseUser{
		UserID: "user-reset-code-gate-expired", AppID: app.AppID, Username: "expired_delivery_user",
		PasswordHash: string(passwordHash), Status: models.UserStatusActive, Email: "expired@example.com",
	}
	require.NoError(t, db.Create(&user).Error)
	expiredAt := now.Add(-time.Minute)
	require.NoError(t, db.Create(&models.EmailLog{
		AppID: app.AppID, ToUserID: user.UserID, ToUsername: user.Username, ToEmail: user.Email,
		Subject: "code", Status: models.EmailStatusSending, VerifyCodeExpiresAt: &expiredAt, CreatedAt: now.Add(-2 * time.Minute),
	}).Error)

	result, err := service.CheckResetCodeGate(ResetCodeGateInput{App: app, Username: user.Username, Method: "email", Now: now})
	require.NoError(t, err)
	require.Equal(t, ResetCodeGateFailureNone, result.Failure)

	var stored models.EmailLog
	require.NoError(t, db.Where("to_user_id = ?", user.UserID).First(&stored).Error)
	require.Equal(t, models.EmailStatusExpired, stored.Status)
}

func TestClientAuthServiceResetGatesRejectMethodDisabledByPolicy(t *testing.T) {
	db := setupClientAuthServiceTestDB(t)
	service := NewClientAuthService(db)
	now := time.Date(2026, 5, 12, 11, 0, 0, 0, time.UTC)
	app := &models.App{
		AppID:               "app-reset-code-gate-policy",
		AuthMethods:         "manual, email",
		ResetCodeCooldown:   60,
		ResetCodeDailyLimit: 3,
	}
	passwordHash, err := bcrypt.GenerateFromPassword([]byte("Secret123"), bcrypt.DefaultCost)
	require.NoError(t, err)
	user := models.LicenseUser{
		UserID:       "user-reset-code-gate-policy",
		AppID:        app.AppID,
		Username:     "policy_code_user",
		PasswordHash: string(passwordHash),
		Status:       models.UserStatusActive,
	}
	require.NoError(t, db.Create(&user).Error)

	disabledResult, err := service.CheckResetCodeGate(ResetCodeGateInput{
		App:      app,
		Username: user.Username,
		Method:   "device",
		Now:      now,
	})
	require.NoError(t, err)
	require.Equal(t, ResetCodeGateFailure("method_disabled"), disabledResult.Failure)
	require.Nil(t, disabledResult.User)

	enabledResult, err := service.CheckResetCodeGate(ResetCodeGateInput{
		App:      app,
		Username: user.Username,
		Method:   "email",
		Now:      now,
	})
	require.NoError(t, err)
	require.Equal(t, ResetCodeGateFailureNone, enabledResult.Failure)
	require.Equal(t, user.UserID, enabledResult.User.UserID)

	verifyDisabledResult, err := service.CheckResetVerifyGate(ResetVerifyGateInput{
		App:      app,
		Username: user.Username,
		Method:   "device",
		Now:      now,
	})
	require.NoError(t, err)
	require.Equal(t, ResetVerifyGateFailure("method_disabled"), verifyDisabledResult.Failure)
	require.Nil(t, verifyDisabledResult.User)

	verifyEnabledResult, err := service.CheckResetVerifyGate(ResetVerifyGateInput{
		App:      app,
		Username: user.Username,
		Method:   "manual",
		Now:      now,
	})
	require.NoError(t, err)
	require.Equal(t, ResetVerifyGateFailureNone, verifyEnabledResult.Failure)
	require.Equal(t, user.UserID, verifyEnabledResult.User.UserID)
}

func TestClientAuthServiceReserveResetCodeRejectsUndeliverableAndUnsupportedMethods(t *testing.T) {
	db := setupClientAuthServiceTestDB(t)
	service := NewClientAuthService(db)
	app := &models.App{AppID: "app-reset-contact", AuthMethods: "email, sms, device"}
	user := models.LicenseUser{
		UserID: "user-reset-contact", AppID: app.AppID, Username: "contact_user",
		Status: models.UserStatusActive,
	}
	require.NoError(t, db.Create(&user).Error)

	result, err := service.ReserveResetCodeSend(ReserveResetCodeInput{
		App: app, Username: user.Username, Method: "email", Code: "123456",
	})
	require.NoError(t, err)
	require.Equal(t, ResetCodeGateFailureContactMissing, result.Failure)
	require.Nil(t, result.EmailLog)

	result, err = service.ReserveResetCodeSend(ReserveResetCodeInput{
		App: app, Username: user.Username, Method: "device", Code: "123456",
	})
	require.NoError(t, err)
	require.Equal(t, ResetCodeGateFailureUnsupportedMethod, result.Failure)
}

func TestClientAuthServiceReserveResetCodeAllowsDisabledDailyLimit(t *testing.T) {
	db := setupClientAuthServiceTestDB(t)
	service := NewClientAuthService(db)
	now := time.Date(2026, 8, 25, 11, 0, 0, 0, time.UTC)
	app := &models.App{
		AppID:               "app-reset-unlimited-delivery",
		AuthMethods:         "email",
		ResetCodeDailyLimit: 0,
	}
	user := models.LicenseUser{
		UserID:   "user-reset-unlimited-delivery",
		AppID:    app.AppID,
		Username: "unlimited_delivery_user",
		Status:   models.UserStatusActive,
		Email:    "unlimited@example.com",
	}
	require.NoError(t, db.Create(&user).Error)
	require.NoError(t, db.Create(&models.EmailLog{
		AppID:      app.AppID,
		ToUserID:   user.UserID,
		ToUsername: user.Username,
		ToEmail:    user.Email,
		Subject:    "previous code",
		Status:     models.EmailStatusSuccess,
		CreatedAt:  now.Add(-time.Hour),
	}).Error)

	result, err := service.ReserveResetCodeSend(ReserveResetCodeInput{
		App: app, Username: user.Username, Method: "email", Code: "123456",
		Now: now, ExpiresAt: now.Add(10 * time.Minute),
	})
	require.NoError(t, err)
	require.Equal(t, ResetCodeGateFailureNone, result.Failure)
	require.NotNil(t, result.EmailLog)
	require.Equal(t, models.EmailStatusPending, result.EmailLog.Status)

	var count int64
	require.NoError(t, db.Model(&models.EmailLog{}).
		Where("app_id = ? AND to_user_id = ?", app.AppID, user.UserID).
		Count(&count).Error)
	require.EqualValues(t, 2, count)
}

func TestClientAuthServiceCheckResetVerifyGateRejectsMissingBannedAndResetLocked(t *testing.T) {
	db := setupClientAuthServiceTestDB(t)
	service := NewClientAuthService(db)
	now := time.Date(2026, 5, 12, 11, 0, 0, 0, time.UTC)
	app := &models.App{AppID: "app-reset-verify-gate-rejects", AuthMethods: "manual"}
	passwordHash, err := bcrypt.GenerateFromPassword([]byte("Secret123"), bcrypt.DefaultCost)
	require.NoError(t, err)
	resetLockedUntil := now.Add(20 * time.Minute)
	users := []models.LicenseUser{
		{
			UserID:       "user-reset-verify-banned",
			AppID:        app.AppID,
			Username:     "banned_verify_user",
			PasswordHash: string(passwordHash),
			Status:       models.UserStatusBanned,
		},
		{
			UserID:           "user-reset-verify-locked",
			AppID:            app.AppID,
			Username:         "locked_verify_user",
			PasswordHash:     string(passwordHash),
			Status:           models.UserStatusActive,
			ResetLockedUntil: &resetLockedUntil,
		},
	}
	require.NoError(t, db.Create(&users).Error)

	missingResult, err := service.CheckResetVerifyGate(ResetVerifyGateInput{
		App:      app,
		Username: "missing_user",
		Method:   "manual",
		Now:      now,
	})
	require.NoError(t, err)
	require.Equal(t, ResetVerifyGateFailureNotFound, missingResult.Failure)
	require.Nil(t, missingResult.User)

	bannedResult, err := service.CheckResetVerifyGate(ResetVerifyGateInput{
		App:      app,
		Username: "banned_verify_user",
		Method:   "manual",
		Now:      now,
	})
	require.NoError(t, err)
	require.Equal(t, ResetVerifyGateFailureBanned, bannedResult.Failure)
	require.Equal(t, "user-reset-verify-banned", bannedResult.User.UserID)

	lockedResult, err := service.CheckResetVerifyGate(ResetVerifyGateInput{
		App:      app,
		Username: "locked_verify_user",
		Method:   "manual",
		Now:      now,
	})
	require.NoError(t, err)
	require.Equal(t, ResetVerifyGateFailureLocked, lockedResult.Failure)
	require.Equal(t, "user-reset-verify-locked", lockedResult.User.UserID)
}

func TestClientAuthServiceValidateResetVerifyCard(t *testing.T) {
	db := setupClientAuthServiceTestDB(t)
	service := NewClientAuthService(db)
	appID := "app-reset-verify-card"
	userID := "user-reset-verify-card"
	otherUserID := "user-reset-verify-card-other"
	usedAt := time.Date(2026, 5, 12, 11, 0, 0, 0, time.UTC)
	require.NoError(t, db.Create(&models.Card{
		AppID:     appID,
		Code:      "CARD-VERIFY-OK",
		Type:      "month",
		UsageType: models.CardUsageLogin,
		Status:    models.CardStatusBound,
		UsedBy:    &userID,
		UsedAt:    &usedAt,
	}).Error)

	require.NoError(t, service.ValidateResetVerifyCard(appID, "CARD-VERIFY-OK", userID))
	require.True(t, errors.Is(service.ValidateResetVerifyCard(appID, "CARD-VERIFY-OK", otherUserID), ErrResetVerifyCardInvalid))
	require.True(t, errors.Is(service.ValidateResetVerifyCard(appID, "CARD-MISSING", userID), ErrResetVerifyCardInvalid))
}

func TestClientAuthServiceRecordResetVerifyFailureIncrementsCount(t *testing.T) {
	db := setupClientAuthServiceTestDB(t)
	service := NewClientAuthService(db)
	now := time.Date(2026, 5, 12, 12, 0, 0, 0, time.UTC)
	app := &models.App{
		AppID:                "app-reset-failure-increment",
		ResetFailMaxAttempts: 3,
		ResetFailLockMinutes: 15,
	}
	user := models.LicenseUser{
		UserID:         "user-reset-failure-increment",
		AppID:          app.AppID,
		Username:       "reset_failure_increment_user",
		PasswordHash:   "hash",
		Status:         models.UserStatusActive,
		ResetFailCount: 1,
	}
	require.NoError(t, db.Create(&user).Error)

	err := service.RecordResetVerifyFailure(app, &user, now)
	require.NoError(t, err)
	require.Equal(t, 2, user.ResetFailCount)
	require.Nil(t, user.ResetLockedUntil)

	var storedUser models.LicenseUser
	require.NoError(t, db.Where("user_id = ?", user.UserID).First(&storedUser).Error)
	require.Equal(t, 2, storedUser.ResetFailCount)
	require.Nil(t, storedUser.ResetLockedUntil)
}

func TestClientAuthServiceRecordResetVerifyFailureLocksAtMaxAttempts(t *testing.T) {
	db := setupClientAuthServiceTestDB(t)
	service := NewClientAuthService(db)
	now := time.Date(2026, 5, 12, 12, 0, 0, 0, time.UTC)
	app := &models.App{
		AppID:                "app-reset-failure-lock",
		ResetFailMaxAttempts: 3,
		ResetFailLockMinutes: 20,
	}
	user := models.LicenseUser{
		UserID:         "user-reset-failure-lock",
		AppID:          app.AppID,
		Username:       "reset_failure_lock_user",
		PasswordHash:   "hash",
		Status:         models.UserStatusActive,
		ResetFailCount: 2,
	}
	require.NoError(t, db.Create(&user).Error)

	err := service.RecordResetVerifyFailure(app, &user, now)
	require.NoError(t, err)
	require.Zero(t, user.ResetFailCount)
	require.NotNil(t, user.ResetLockedUntil)
	require.True(t, user.ResetLockedUntil.Equal(now.Add(20*time.Minute)))

	var storedUser models.LicenseUser
	require.NoError(t, db.Where("user_id = ?", user.UserID).First(&storedUser).Error)
	require.Zero(t, storedUser.ResetFailCount)
	require.NotNil(t, storedUser.ResetLockedUntil)
	require.True(t, storedUser.ResetLockedUntil.Equal(now.Add(20*time.Minute)))
}

func TestSEC014RecordResetVerifyFailureUsesLatestCountForStaleSnapshots(t *testing.T) {
	db := setupClientAuthServiceTestDB(t)
	service := NewClientAuthService(db)
	now := time.Date(2026, 7, 19, 10, 0, 0, 0, time.UTC)
	app := &models.App{
		AppID:                "app-sec014-stale-count",
		ResetFailMaxAttempts: 3,
		ResetFailLockMinutes: 15,
	}
	user := models.LicenseUser{
		UserID:       "user-sec014-stale-count",
		AppID:        app.AppID,
		Username:     "sec014_stale_count_user",
		PasswordHash: "hash",
		Status:       models.UserStatusActive,
	}
	require.NoError(t, db.Create(&user).Error)

	firstSnapshot := user
	secondSnapshot := user
	require.NoError(t, service.RecordResetVerifyFailure(app, &firstSnapshot, now))
	require.NoError(t, service.RecordResetVerifyFailure(app, &secondSnapshot, now))

	var storedUser models.LicenseUser
	require.NoError(t, db.Where("user_id = ?", user.UserID).First(&storedUser).Error)
	require.Equal(t, 2, storedUser.ResetFailCount)
	require.Nil(t, storedUser.ResetLockedUntil)
	require.Equal(t, 2, secondSnapshot.ResetFailCount)
	require.Nil(t, secondSnapshot.ResetLockedUntil)
}

func TestSEC014RecordResetVerifyFailureLocksFromLatestCountForStaleSnapshots(t *testing.T) {
	db := setupClientAuthServiceTestDB(t)
	service := NewClientAuthService(db)
	now := time.Date(2026, 7, 19, 10, 0, 0, 0, time.UTC)
	app := &models.App{
		AppID:                "app-sec014-stale-lock",
		ResetFailMaxAttempts: 2,
		ResetFailLockMinutes: 20,
	}
	user := models.LicenseUser{
		UserID:       "user-sec014-stale-lock",
		AppID:        app.AppID,
		Username:     "sec014_stale_lock_user",
		PasswordHash: "hash",
		Status:       models.UserStatusActive,
	}
	require.NoError(t, db.Create(&user).Error)

	firstSnapshot := user
	secondSnapshot := user
	require.NoError(t, service.RecordResetVerifyFailure(app, &firstSnapshot, now))
	require.NoError(t, service.RecordResetVerifyFailure(app, &secondSnapshot, now))

	lockedUntil := now.Add(20 * time.Minute)
	var storedUser models.LicenseUser
	require.NoError(t, db.Where("user_id = ?", user.UserID).First(&storedUser).Error)
	require.Zero(t, storedUser.ResetFailCount)
	require.NotNil(t, storedUser.ResetLockedUntil)
	require.True(t, storedUser.ResetLockedUntil.Equal(lockedUntil))
	require.Zero(t, secondSnapshot.ResetFailCount)
	require.NotNil(t, secondSnapshot.ResetLockedUntil)
	require.True(t, secondSnapshot.ResetLockedUntil.Equal(lockedUntil))
}

func TestSEC014RecordResetVerifyFailureReadsLockedStateAndUpdatesInSameTransaction(t *testing.T) { // NOSONAR: the fixture intentionally exercises transaction callbacks in one scenario.
	db := setupClientAuthServiceTestDB(t)
	service := NewClientAuthService(db)
	now := time.Date(2026, 7, 19, 10, 0, 0, 0, time.UTC)
	app := &models.App{
		AppID:                "app-sec014-transaction-lock",
		ResetFailMaxAttempts: 3,
		ResetFailLockMinutes: 15,
	}
	user := models.LicenseUser{
		UserID:       "user-sec014-transaction-lock",
		AppID:        app.AppID,
		Username:     "sec014_transaction_lock_user",
		PasswordHash: "hash",
		Status:       models.UserStatusActive,
	}
	require.NoError(t, db.Create(&user).Error)

	const queryCallbackName = "test:sec014-reset-verify-failure-locked-query"
	const updateCallbackName = "test:sec014-reset-verify-failure-transactional-update"
	var lockedReadTx *sql.Tx
	updatedInLockedReadTx := false
	require.NoError(t, db.Callback().Query().After("gorm:query").Register(queryCallbackName, func(tx *gorm.DB) {
		if tx.Statement == nil || tx.Statement.Schema == nil || tx.Statement.Schema.Name != "LicenseUser" {
			return
		}

		locking, ok := tx.Statement.Clauses["FOR"].Expression.(clause.Locking)
		if !ok || locking.Strength != "UPDATE" {
			return
		}

		whereClause, ok := tx.Statement.Clauses["WHERE"].Expression.(clause.Where)
		if !ok {
			return
		}
		matchesTarget := false
		for _, whereExpr := range whereClause.Exprs {
			expr, ok := whereExpr.(clause.Expr)
			if !ok || len(expr.Vars) != 2 {
				continue
			}

			firstVar, firstVarOK := expr.Vars[0].(string)
			secondVar, secondVarOK := expr.Vars[1].(string)
			if !firstVarOK || !secondVarOK {
				continue
			}

			if (strings.Contains(expr.SQL, "user_id = ? AND app_id = ?") && firstVar == user.UserID && secondVar == app.AppID) ||
				(strings.Contains(expr.SQL, "app_id = ? AND user_id = ?") && firstVar == app.AppID && secondVar == user.UserID) {
				matchesTarget = true
				break
			}
		}
		if !matchesTarget {
			return
		}

		sqlTx, ok := tx.Statement.ConnPool.(*sql.Tx)
		if ok {
			lockedReadTx = sqlTx
		}
	}))
	require.NoError(t, db.Callback().Update().Before("gorm:update").Register(updateCallbackName, func(tx *gorm.DB) {
		if lockedReadTx == nil || tx.Statement == nil || tx.Statement.Schema == nil || tx.Statement.Schema.Name != "LicenseUser" {
			return
		}

		sqlTx, ok := tx.Statement.ConnPool.(*sql.Tx)
		updatedInLockedReadTx = ok && sqlTx == lockedReadTx
	}))

	err := service.RecordResetVerifyFailure(app, &user, now)
	require.NoError(t, err)
	require.NotNil(t, lockedReadTx, "expected the latest reset failure state to be read with a FOR UPDATE lock in a transaction")
	require.True(t, updatedInLockedReadTx, "expected the reset failure update to use the transaction that read the locked state")
}

func TestSEC014RecordResetVerifyFailurePreservesExistingLockForStaleSnapshot(t *testing.T) {
	db := setupClientAuthServiceTestDB(t)
	service := NewClientAuthService(db)
	now := time.Date(2026, 7, 19, 10, 0, 0, 0, time.UTC)
	app := &models.App{
		AppID:                "app-sec014-stale-existing-lock",
		ResetFailMaxAttempts: 3,
		ResetFailLockMinutes: 20,
	}
	user := models.LicenseUser{
		UserID:         "user-sec014-stale-existing-lock",
		AppID:          app.AppID,
		Username:       "sec014_stale_existing_lock_user",
		PasswordHash:   "hash",
		Status:         models.UserStatusActive,
		ResetFailCount: 0,
	}
	require.NoError(t, db.Create(&user).Error)

	staleSnapshot := user
	lockedUntil := now.Add(5 * time.Minute)
	require.NoError(t, db.Model(&models.LicenseUser{}).
		Where("user_id = ?", user.UserID).
		Updates(map[string]any{
			"reset_fail_count":   0,
			"reset_locked_until": lockedUntil,
		}).Error)

	require.NoError(t, service.RecordResetVerifyFailure(app, &staleSnapshot, now))

	var storedUser models.LicenseUser
	require.NoError(t, db.Where("user_id = ?", user.UserID).First(&storedUser).Error)
	require.Zero(t, storedUser.ResetFailCount)
	require.NotNil(t, storedUser.ResetLockedUntil)
	require.True(t, storedUser.ResetLockedUntil.Equal(lockedUntil))
	require.Zero(t, staleSnapshot.ResetFailCount)
	require.NotNil(t, staleSnapshot.ResetLockedUntil)
	require.True(t, staleSnapshot.ResetLockedUntil.Equal(lockedUntil))
}

func TestClientAuthServiceStoreResetToken(t *testing.T) {
	db := setupClientAuthServiceTestDB(t)
	service := NewClientAuthService(db)
	existingExpires := time.Date(2026, 5, 12, 10, 0, 0, 0, time.UTC)
	tokenExpires := time.Date(2026, 5, 12, 11, 15, 0, 0, time.UTC)
	user := models.LicenseUser{
		UserID:               "user-store-reset-token",
		AppID:                "app-store-reset-token",
		Username:             "store_reset_token_user",
		PasswordHash:         "hash",
		Status:               models.UserStatusActive,
		PendingVerifyCode:    "MANUAL:old-code",
		PendingVerifyExpires: &existingExpires,
		ResetFailCount:       3,
	}
	require.NoError(t, db.Create(&user).Error)

	err := service.StoreResetToken(StoreResetTokenInput{
		User:      &user,
		Token:     "token-123",
		ExpiresAt: tokenExpires,
	})
	require.NoError(t, err)
	require.NotContains(t, user.PendingVerifyCode, "token-123")
	require.NotNil(t, user.PendingVerifyExpires)
	require.True(t, user.PendingVerifyExpires.Equal(tokenExpires))
	require.Zero(t, user.ResetFailCount)

	var storedUser models.LicenseUser
	require.NoError(t, db.Where("user_id = ?", user.UserID).First(&storedUser).Error)
	require.NotContains(t, storedUser.PendingVerifyCode, "token-123")
	require.NotNil(t, storedUser.PendingVerifyExpires)
	require.True(t, storedUser.PendingVerifyExpires.Equal(tokenExpires))
	require.Zero(t, storedUser.ResetFailCount)
}

func TestClientAuthServiceCheckResetPasswordRejectsMissingInvalidAndExpiredToken(t *testing.T) {
	db := setupClientAuthServiceTestDB(t)
	service := NewClientAuthService(db)
	now := time.Date(2026, 5, 12, 11, 0, 0, 0, time.UTC)
	app := &models.App{AppID: "app-reset-password-check"}
	validExpires := now.Add(15 * time.Minute)
	expiredAt := now.Add(-1 * time.Minute)
	expectedToken := mustEncodeCredentialVerifier(t, "RESET", "expected-token")
	expiredToken := mustEncodeCredentialVerifier(t, "RESET", "expired-token")
	passwordHash, err := bcrypt.GenerateFromPassword([]byte("OldPass123"), bcrypt.DefaultCost)
	require.NoError(t, err)
	require.NoError(t, db.Create(&[]models.LicenseUser{
		{
			UserID:               "user-reset-password-invalid-token",
			AppID:                app.AppID,
			Username:             "invalid_token_user",
			PasswordHash:         string(passwordHash),
			Status:               models.UserStatusActive,
			PendingVerifyCode:    expectedToken,
			PendingVerifyExpires: &validExpires,
		},
		{
			UserID:               "user-reset-password-expired-token",
			AppID:                app.AppID,
			Username:             "expired_token_user",
			PasswordHash:         string(passwordHash),
			Status:               models.UserStatusActive,
			PendingVerifyCode:    expiredToken,
			PendingVerifyExpires: &expiredAt,
		},
	}).Error)

	missingResult, err := service.CheckResetPassword(ResetPasswordCheckInput{
		App:        app,
		Username:   "missing_user",
		ResetToken: "any-token",
		Now:        now,
	})
	require.NoError(t, err)
	require.Equal(t, ResetPasswordFailureNotFound, missingResult.Failure)
	require.Nil(t, missingResult.User)

	invalidResult, err := service.CheckResetPassword(ResetPasswordCheckInput{
		App:        app,
		Username:   "invalid_token_user",
		ResetToken: "wrong-token",
		Now:        now,
	})
	require.NoError(t, err)
	require.Equal(t, ResetPasswordFailureTokenInvalid, invalidResult.Failure)
	require.Equal(t, "user-reset-password-invalid-token", invalidResult.User.UserID)

	expiredResult, err := service.CheckResetPassword(ResetPasswordCheckInput{
		App:        app,
		Username:   "expired_token_user",
		ResetToken: "expired-token",
		Now:        now,
	})
	require.NoError(t, err)
	require.Equal(t, ResetPasswordFailureTokenExpired, expiredResult.Failure)
	require.Equal(t, "user-reset-password-expired-token", expiredResult.User.UserID)
}

func TestClientAuthServiceCheckResetPasswordAllowsValidToken(t *testing.T) {
	db := setupClientAuthServiceTestDB(t)
	service := NewClientAuthService(db)
	now := time.Date(2026, 5, 12, 11, 0, 0, 0, time.UTC)
	app := &models.App{AppID: "app-reset-password-valid-token"}
	expiresAt := now.Add(15 * time.Minute)
	pendingToken := mustEncodeCredentialVerifier(t, "RESET", "valid-token")
	passwordHash, err := bcrypt.GenerateFromPassword([]byte("OldPass123"), bcrypt.DefaultCost)
	require.NoError(t, err)
	user := models.LicenseUser{
		UserID:               "user-reset-password-valid-token",
		AppID:                app.AppID,
		Username:             "valid_token_user",
		PasswordHash:         string(passwordHash),
		Status:               models.UserStatusActive,
		PendingVerifyCode:    pendingToken,
		PendingVerifyExpires: &expiresAt,
	}
	require.NoError(t, db.Create(&user).Error)

	result, err := service.CheckResetPassword(ResetPasswordCheckInput{
		App:        app,
		Username:   user.Username,
		ResetToken: "valid-token",
		Now:        now,
	})
	require.NoError(t, err)
	require.Equal(t, ResetPasswordFailureNone, result.Failure)
	require.Equal(t, user.UserID, result.User.UserID)
}

func TestClientAuthServiceCommitResetPasswordUpdatesUserAndSessions(t *testing.T) {
	db := setupClientAuthServiceTestDB(t)
	oldCache := core.Cache
	cache := &recordingCache{}
	core.Cache = cache
	t.Cleanup(func() {
		core.Cache = oldCache
	})
	service := NewClientAuthService(db)
	now := time.Date(2026, 5, 12, 11, 0, 0, 0, time.UTC)
	app := &models.App{AppID: "app-reset-password-commit"}
	expiresAt := now.Add(15 * time.Minute)
	resetLockedUntil := now.Add(30 * time.Minute)
	passwordHash, err := bcrypt.GenerateFromPassword([]byte("OldPass123"), bcrypt.DefaultCost)
	require.NoError(t, err)
	user := models.LicenseUser{
		UserID:               "user-reset-password-commit",
		AppID:                app.AppID,
		Username:             "commit_reset_user",
		PasswordHash:         string(passwordHash),
		Status:               models.UserStatusActive,
		PendingVerifyCode:    "RESET:valid-token",
		PendingVerifyExpires: &expiresAt,
		ResetFailCount:       3,
		ResetLockedUntil:     &resetLockedUntil,
	}
	require.NoError(t, db.Create(&user).Error)
	require.NoError(t, db.Create(&[]models.Session{
		{
			SessionID:    "session-reset-password-same-app",
			AppID:        app.AppID,
			UserID:       user.UserID,
			SessionToken: "token-reset-password-same-app",
			Status:       models.SessionStatusOnline,
		},
		{
			SessionID:    "session-reset-password-other-app",
			AppID:        "other-app",
			UserID:       user.UserID,
			SessionToken: "token-reset-password-other-app",
			Status:       models.SessionStatusOnline,
		},
		{
			SessionID:    "session-reset-password-other-user",
			AppID:        app.AppID,
			UserID:       "other-user",
			SessionToken: "token-reset-password-other-user",
			Status:       models.SessionStatusOnline,
		},
	}).Error)

	err = service.CommitResetPassword(ResetPasswordCommitInput{
		App:         app,
		User:        &user,
		NewPassword: "NewPass123",
		Now:         now,
	})
	require.NoError(t, err)
	require.NoError(t, bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte("NewPass123")))
	require.Empty(t, user.PendingVerifyCode)
	require.Nil(t, user.PendingVerifyExpires)
	require.Zero(t, user.ResetFailCount)
	require.Nil(t, user.ResetLockedUntil)
	require.NotNil(t, user.LastResetAt)
	require.True(t, user.LastResetAt.Equal(now))

	var storedUser models.LicenseUser
	require.NoError(t, db.Where("user_id = ?", user.UserID).First(&storedUser).Error)
	require.NoError(t, bcrypt.CompareHashAndPassword([]byte(storedUser.PasswordHash), []byte("NewPass123")))
	require.Empty(t, storedUser.PendingVerifyCode)
	require.Nil(t, storedUser.PendingVerifyExpires)
	require.Zero(t, storedUser.ResetFailCount)
	require.Nil(t, storedUser.ResetLockedUntil)
	require.NotNil(t, storedUser.LastResetAt)
	require.True(t, storedUser.LastResetAt.Equal(now))

	var sameAppSession models.Session
	require.NoError(t, db.Where("session_id = ?", "session-reset-password-same-app").First(&sameAppSession).Error)
	require.Equal(t, models.SessionStatusOffline, sameAppSession.Status)
	require.Contains(t, cache.deleted, core.SessionCachePrefix+"token-reset-password-same-app")

	var otherAppSession models.Session
	require.NoError(t, db.Where("session_id = ?", "session-reset-password-other-app").First(&otherAppSession).Error)
	require.Equal(t, models.SessionStatusOnline, otherAppSession.Status)
	require.NotContains(t, cache.deleted, core.SessionCachePrefix+"token-reset-password-other-app")

	var otherUserSession models.Session
	require.NoError(t, db.Where("session_id = ?", "session-reset-password-other-user").First(&otherUserSession).Error)
	require.Equal(t, models.SessionStatusOnline, otherUserSession.Status)
}

func TestClientAuthServiceCommitResetPasswordRejectsStaleVerifiedCredential(t *testing.T) {
	db := setupClientAuthServiceTestDB(t)
	oldCache := core.Cache
	cache := &recordingCache{}
	core.Cache = cache
	t.Cleanup(func() {
		core.Cache = oldCache
	})

	service := NewClientAuthService(db)
	now := time.Date(2026, 5, 12, 11, 0, 0, 0, time.UTC)
	app := &models.App{AppID: "app-reset-password-stale-credential"}
	expiresAt := now.Add(15 * time.Minute)
	oldPasswordHash, err := bcrypt.GenerateFromPassword([]byte("OldPass123"), bcrypt.DefaultCost)
	require.NoError(t, err)
	user := models.LicenseUser{
		UserID:               "user-reset-password-stale-credential",
		AppID:                app.AppID,
		Username:             "stale_credential_user",
		PasswordHash:         string(oldPasswordHash),
		Status:               models.UserStatusActive,
		PendingVerifyCode:    mustEncodeCredentialVerifier(t, "RESET", "valid-token"),
		PendingVerifyExpires: &expiresAt,
	}
	require.NoError(t, db.Create(&user).Error)
	require.NoError(t, db.Create(&models.Session{
		SessionID:    "session-reset-password-stale-credential",
		AppID:        app.AppID,
		UserID:       user.UserID,
		SessionToken: "token-reset-password-stale-credential",
		Status:       models.SessionStatusOnline,
	}).Error)

	firstCheck, err := service.CheckResetPassword(ResetPasswordCheckInput{
		App:        app,
		Username:   user.Username,
		ResetToken: "valid-token",
		Now:        now,
	})
	require.NoError(t, err)
	require.Equal(t, ResetPasswordFailureNone, firstCheck.Failure)
	secondCheck, err := service.CheckResetPassword(ResetPasswordCheckInput{
		App:        app,
		Username:   user.Username,
		ResetToken: "valid-token",
		Now:        now,
	})
	require.NoError(t, err)
	require.Equal(t, ResetPasswordFailureNone, secondCheck.Failure)

	require.NoError(t, service.CommitResetPassword(ResetPasswordCommitInput{
		App:         app,
		User:        firstCheck.User,
		NewPassword: "FirstPass123",
		Now:         now,
	}))
	require.Error(t, service.CommitResetPassword(ResetPasswordCommitInput{
		App:         app,
		User:        secondCheck.User,
		NewPassword: "SecondPass123",
		Now:         now,
	}))

	var storedUser models.LicenseUser
	require.NoError(t, db.Where("user_id = ?", user.UserID).First(&storedUser).Error)
	require.NoError(t, bcrypt.CompareHashAndPassword([]byte(storedUser.PasswordHash), []byte("FirstPass123")))
	require.Error(t, bcrypt.CompareHashAndPassword([]byte(storedUser.PasswordHash), []byte("SecondPass123")))
	require.Len(t, cache.deleted, 2)
}

func TestClientAuthServiceResetPasswordConsumesTokenOnlyOnce(t *testing.T) {
	db := setupClientAuthServiceTestDB(t)
	oldCache := core.Cache
	cache := &recordingCache{}
	core.Cache = cache
	t.Cleanup(func() {
		core.Cache = oldCache
	})

	service := NewClientAuthService(db)
	now := time.Date(2026, 5, 12, 11, 0, 0, 0, time.UTC)
	app := &models.App{AppID: "app-reset-password-atomic-consume"}
	expiresAt := now.Add(15 * time.Minute)
	oldPasswordHash, err := bcrypt.GenerateFromPassword([]byte("OldPass123"), bcrypt.DefaultCost)
	require.NoError(t, err)
	user := models.LicenseUser{
		UserID:               "user-reset-password-atomic-consume",
		AppID:                app.AppID,
		Username:             "atomic_consume_user",
		PasswordHash:         string(oldPasswordHash),
		Status:               models.UserStatusActive,
		PendingVerifyCode:    mustEncodeCredentialVerifier(t, "RESET", "valid-token"),
		PendingVerifyExpires: &expiresAt,
	}
	require.NoError(t, db.Create(&user).Error)
	require.NoError(t, db.Create(&models.Session{
		SessionID:    "session-reset-password-atomic-consume",
		AppID:        app.AppID,
		UserID:       user.UserID,
		SessionToken: "token-reset-password-atomic-consume",
		Status:       models.SessionStatusOnline,
	}).Error)

	first, err := service.ResetPassword(ResetPasswordInput{
		App:         app,
		Username:    user.Username,
		ResetToken:  "valid-token",
		NewPassword: "FirstPass123",
		Now:         now,
	})
	require.NoError(t, err)
	require.Equal(t, ResetPasswordFailureNone, first.Failure)

	second, err := service.ResetPassword(ResetPasswordInput{
		App:         app,
		Username:    user.Username,
		ResetToken:  "valid-token",
		NewPassword: "SecondPass123",
		Now:         now,
	})
	require.NoError(t, err)
	require.Equal(t, ResetPasswordFailureTokenInvalid, second.Failure)

	var storedUser models.LicenseUser
	require.NoError(t, db.Where("user_id = ?", user.UserID).First(&storedUser).Error)
	require.NoError(t, bcrypt.CompareHashAndPassword([]byte(storedUser.PasswordHash), []byte("FirstPass123")))
	require.Error(t, bcrypt.CompareHashAndPassword([]byte(storedUser.PasswordHash), []byte("SecondPass123")))
	require.Len(t, cache.deleted, 2)
}

func TestClientAuthServiceCheckVerificationCodeGateRejectsCooldownAndDailyLimit(t *testing.T) {
	db := setupClientAuthServiceTestDB(t)
	service := NewClientAuthService(db)
	now := time.Date(2026, 5, 12, 11, 0, 0, 0, time.UTC)
	appID := "app-verification-code-gate"
	require.NoError(t, db.Create(&models.VerificationCode{
		AppID:     appID,
		Code:      "111111",
		Type:      "register",
		Target:    "cooldown@example.com",
		ExpiresAt: now.Add(10 * time.Minute),
		CreatedAt: now.Add(-10 * time.Second),
	}).Error)
	require.NoError(t, db.Create(&models.VerificationCode{
		AppID:     appID,
		Code:      "222222",
		Type:      "register",
		Target:    "daily@example.com",
		ExpiresAt: now.Add(10 * time.Minute),
		CreatedAt: now.Add(-2 * time.Hour),
	}).Error)

	cooldownResult, err := service.CheckVerificationCodeGate(VerificationCodeGateInput{
		AppID:      appID,
		CodeType:   "register",
		Target:     "cooldown@example.com",
		Cooldown:   60,
		DailyLimit: 5,
		Now:        now,
	})
	require.NoError(t, err)
	require.Equal(t, VerificationCodeGateFailureCooldown, cooldownResult.Failure)

	dailyResult, err := service.CheckVerificationCodeGate(VerificationCodeGateInput{
		AppID:      appID,
		CodeType:   "register",
		Target:     "daily@example.com",
		Cooldown:   60,
		DailyLimit: 1,
		Now:        now,
	})
	require.NoError(t, err)
	require.Equal(t, VerificationCodeGateFailureDailyLimit, dailyResult.Failure)
}

func TestClientAuthServiceCheckVerificationCodeGateUsesBizDayStart(t *testing.T) {
	db := setupClientAuthServiceTestDB(t)
	service := NewClientAuthService(db)
	now := time.Date(2026, 5, 12, 8, 30, 0, 0, biztime.GetBizLocation())
	appID := "app-verification-code-gate-biz-day"
	require.NoError(t, db.Create(&models.VerificationCode{
		AppID:     appID,
		Code:      "333333",
		Type:      "register",
		Target:    "bizday@example.com",
		ExpiresAt: now.Add(10 * time.Minute),
		CreatedAt: now.Add(-2 * time.Hour),
	}).Error)

	result, err := service.CheckVerificationCodeGate(VerificationCodeGateInput{
		AppID:      appID,
		CodeType:   "register",
		Target:     "bizday@example.com",
		Cooldown:   60,
		DailyLimit: 1,
		Now:        now,
	})
	require.NoError(t, err)
	require.Equal(t, VerificationCodeGateFailureDailyLimit, result.Failure)
}

func TestClientAuthServiceCheckVerificationCodeGateUsesBizDayStartInNowLocation(t *testing.T) {
	db := setupClientAuthServiceTestDB(t)
	service := NewClientAuthService(db)
	now := time.Date(2026, 5, 27, 17, 31, 0, 0, time.UTC) // 2026-05-28 01:31 in Asia/Shanghai.
	appID := "app-verification-code-gate-utc-runner"
	require.NoError(t, db.Create(&models.VerificationCode{
		AppID:     appID,
		Code:      "444444",
		Type:      "register",
		Target:    "utc-runner@example.com",
		ExpiresAt: now.Add(10 * time.Minute),
		CreatedAt: now.Add(-1 * time.Minute),
	}).Error)

	result, err := service.CheckVerificationCodeGate(VerificationCodeGateInput{
		AppID:      appID,
		CodeType:   "register",
		Target:     "utc-runner@example.com",
		Cooldown:   0,
		DailyLimit: 1,
		Now:        now,
	})
	require.NoError(t, err)
	require.Equal(t, VerificationCodeGateFailureDailyLimit, result.Failure)
}

func TestClientAuthServiceCreateVerificationCode(t *testing.T) {
	db := setupClientAuthServiceTestDB(t)
	service := NewClientAuthService(db)
	expiresAt := time.Date(2026, 5, 12, 11, 10, 0, 0, time.UTC)

	code, err := service.CreateVerificationCode(CreateVerificationCodeInput{
		AppID:     "app-create-verification-code",
		CodeType:  "register",
		Target:    "create@example.com",
		Code:      "123456",
		ExpiresAt: expiresAt,
		IP:        "127.0.0.1",
	})
	require.NoError(t, err)
	require.NotZero(t, code.ID)
	require.Equal(t, "app-create-verification-code", code.AppID)
	require.Equal(t, "register", code.Type)
	require.Equal(t, "create@example.com", code.Target)
	require.NotContains(t, code.Code, "123456")
	require.Equal(t, kit.CredentialVerifierVersion, code.CodeVersion)
	require.False(t, code.Used)

	var stored models.VerificationCode
	require.NoError(t, db.Where("id = ?", code.ID).First(&stored).Error)
	require.NotContains(t, stored.Code, "123456")
	require.Equal(t, kit.CredentialVerifierVersion, stored.CodeVersion)
	require.Equal(t, "127.0.0.1", stored.IP)
	require.True(t, stored.ExpiresAt.Equal(expiresAt))
}

func TestClientAuthServiceVerificationCodeDeliveryState(t *testing.T) {
	db := setupClientAuthServiceTestDB(t)
	service := NewClientAuthService(db)
	now := time.Date(2026, 5, 12, 11, 0, 0, 0, time.UTC)
	pendingReservation, err := service.ReserveVerificationCode(ReserveVerificationCodeInput{
		AppID: "app-verification-delivery-state", CodeType: "register", Target: "pending@example.com",
		Code: "123456", ExpiresAt: now.Add(10 * time.Minute), Cooldown: 60, DailyLimit: 5, Now: now,
	})
	require.NoError(t, err)
	pending := pendingReservation.VerificationCode
	require.NotNil(t, pending)
	require.Equal(t, models.VerificationCodeStatusPending, pending.Status)
	require.NoError(t, service.FailVerificationCode(FailVerificationCodeInput{ID: pending.ID, Error: errors.New("provider unavailable"), Now: now}))
	var failed models.VerificationCode
	require.NoError(t, db.First(&failed, pending.ID).Error)
	require.Equal(t, models.VerificationCodeStatusFailed, failed.Status)
	require.Equal(t, "provider unavailable", failed.DeliveryError)
	require.ErrorIs(t, service.PublishVerificationCode(PublishVerificationCodeInput{ID: pending.ID, Now: now}), ErrVerificationCodeInvalid)
	require.ErrorIs(t, service.ConsumeVerificationCode(ConsumeVerificationCodeInput{
		AppID: pending.AppID, CodeType: pending.Type, Target: pending.Target, Code: "123456", Now: now,
	}), ErrVerificationCodeInvalid)

	successReservation, err := service.ReserveVerificationCode(ReserveVerificationCodeInput{
		AppID: "app-verification-delivery-state", CodeType: "register", Target: "success@example.com",
		Code: "654321", ExpiresAt: now.Add(10 * time.Minute), Cooldown: 60, DailyLimit: 5, Now: now,
	})
	require.NoError(t, err)
	success := successReservation.VerificationCode
	require.NotNil(t, success)
	require.NoError(t, service.PublishVerificationCode(PublishVerificationCodeInput{ID: success.ID, Now: now}))
	require.ErrorIs(t, service.FailVerificationCode(FailVerificationCodeInput{ID: success.ID, Now: now}), ErrVerificationCodeInvalid)
	require.NoError(t, service.ConsumeVerificationCode(ConsumeVerificationCodeInput{
		AppID: success.AppID, CodeType: success.Type, Target: success.Target, Code: "654321", Now: now,
	}))
}

func TestClientAuthServiceVerificationGateIgnoresFailedDelivery(t *testing.T) {
	db := setupClientAuthServiceTestDB(t)
	service := NewClientAuthService(db)
	now := time.Date(2026, 5, 12, 11, 0, 0, 0, time.UTC)
	salt, verifier := mustCreateCredentialVerifier(t, "123456")
	require.NoError(t, db.Create(&models.VerificationCode{
		AppID: "app-verification-gate-failed", Code: verifier, CodeSalt: salt, CodeVersion: kit.CredentialVerifierVersion,
		Type: "register", Target: "retry@example.com", Status: models.VerificationCodeStatusFailed,
		ExpiresAt: now.Add(10 * time.Minute), CreatedAt: now.Add(-time.Second),
	}).Error)
	result, err := service.CheckVerificationCodeGate(VerificationCodeGateInput{
		AppID: "app-verification-gate-failed", CodeType: "register", Target: "retry@example.com",
		Cooldown: 60, DailyLimit: 1, Now: now,
	})
	require.NoError(t, err)
	require.Equal(t, VerificationCodeGateFailureNone, result.Failure)
}

func TestClientAuthServiceVerificationReservationBlocksConcurrentDelivery(t *testing.T) {
	db := setupClientAuthServiceTestDB(t)
	service := NewClientAuthService(db)
	now := time.Date(2026, 5, 12, 11, 0, 0, 0, time.UTC)
	input := ReserveVerificationCodeInput{
		AppID: "app-verification-reservation", CodeType: "register", Target: "concurrent@example.com",
		Code: "123456", ExpiresAt: now.Add(10 * time.Minute), Cooldown: 0, DailyLimit: 5, Now: now,
	}
	first, err := service.ReserveVerificationCode(input)
	require.NoError(t, err)
	require.NotNil(t, first.VerificationCode)
	secondInput := input
	secondInput.Code = "654321"
	second, err := service.ReserveVerificationCode(secondInput)
	require.NoError(t, err)
	require.Equal(t, VerificationCodeGateFailureCooldown, second.Failure)
	require.Nil(t, second.VerificationCode)

	require.NoError(t, service.FailVerificationCode(FailVerificationCodeInput{ID: first.VerificationCode.ID, Error: errors.New("timeout"), Now: now}))
	third, err := service.ReserveVerificationCode(secondInput)
	require.NoError(t, err)
	require.NotNil(t, third.VerificationCode)
}

func TestClientAuthServicePublishVerificationCodeInvalidatesPriorSuccess(t *testing.T) {
	db := setupClientAuthServiceTestDB(t)
	service := NewClientAuthService(db)
	now := time.Date(2026, 5, 12, 11, 0, 0, 0, time.UTC)
	oldCode, err := service.CreateVerificationCode(CreateVerificationCodeInput{
		AppID: "app-verification-publish", CodeType: "register", Target: "rotate@example.com",
		Code: "123456", ExpiresAt: now.Add(10 * time.Minute),
	})
	require.NoError(t, err)
	pending, err := service.CreateVerificationCode(CreateVerificationCodeInput{
		AppID: "app-verification-publish", CodeType: "register", Target: "rotate@example.com",
		Code: "654321", ExpiresAt: now.Add(10 * time.Minute), Pending: true,
	})
	require.NoError(t, err)
	require.NoError(t, service.PublishVerificationCode(PublishVerificationCodeInput{ID: pending.ID, Now: now}))

	var storedOld models.VerificationCode
	require.NoError(t, db.First(&storedOld, oldCode.ID).Error)
	require.True(t, storedOld.Used)
	require.ErrorIs(t, service.ConsumeVerificationCode(ConsumeVerificationCodeInput{
		AppID: oldCode.AppID, CodeType: oldCode.Type, Target: oldCode.Target, Code: "123456", Now: now,
	}), ErrVerificationCodeUsed)
	require.NoError(t, service.ConsumeVerificationCode(ConsumeVerificationCodeInput{
		AppID: pending.AppID, CodeType: pending.Type, Target: pending.Target, Code: "654321", Now: now,
	}))
}

func TestClientAuthServiceConsumeVerificationCodeRejectsInvalidUsedAndExpired(t *testing.T) {
	db := setupClientAuthServiceTestDB(t)
	service := NewClientAuthService(db)
	now := time.Date(2026, 5, 12, 11, 0, 0, 0, time.UTC)
	usedAt := now.Add(-2 * time.Minute)
	appID := "app-consume-verification-code"
	usedSalt, usedVerifier := mustCreateCredentialVerifier(t, "111111")
	expiredSalt, expiredVerifier := mustCreateCredentialVerifier(t, "222222")
	require.NoError(t, db.Create(&[]models.VerificationCode{
		{
			AppID:       appID,
			Code:        usedVerifier,
			CodeSalt:    usedSalt,
			CodeVersion: kit.CredentialVerifierVersion,
			Type:        "register",
			Target:      "used@example.com",
			Used:        true,
			UsedAt:      &usedAt,
			ExpiresAt:   now.Add(10 * time.Minute),
			CreatedAt:   now.Add(-5 * time.Minute),
		},
		{
			AppID:       appID,
			Code:        expiredVerifier,
			CodeSalt:    expiredSalt,
			CodeVersion: kit.CredentialVerifierVersion,
			Type:        "register",
			Target:      "expired@example.com",
			ExpiresAt:   now.Add(-1 * time.Minute),
			CreatedAt:   now.Add(-5 * time.Minute),
		},
	}).Error)

	err := service.ConsumeVerificationCode(ConsumeVerificationCodeInput{
		AppID:    appID,
		CodeType: "register",
		Target:   "missing@example.com",
		Code:     "000000",
		Now:      now,
	})
	require.True(t, errors.Is(err, ErrVerificationCodeInvalid))

	err = service.ConsumeVerificationCode(ConsumeVerificationCodeInput{
		AppID:    appID,
		CodeType: "register",
		Target:   "used@example.com",
		Code:     "111111",
		Now:      now,
	})
	require.True(t, errors.Is(err, ErrVerificationCodeUsed))

	err = service.ConsumeVerificationCode(ConsumeVerificationCodeInput{
		AppID:    appID,
		CodeType: "register",
		Target:   "expired@example.com",
		Code:     "222222",
		Now:      now,
	})
	require.True(t, errors.Is(err, ErrVerificationCodeExpired))
}

func TestClientAuthServiceConsumeVerificationCodeMarksLatestCodeUsed(t *testing.T) {
	db := setupClientAuthServiceTestDB(t)
	service := NewClientAuthService(db)
	now := time.Date(2026, 5, 12, 11, 0, 0, 0, time.UTC)
	appID := "app-consume-verification-code-valid"
	firstSalt, firstVerifier := mustCreateCredentialVerifier(t, "333333")
	latestSalt, latestVerifier := mustCreateCredentialVerifier(t, "333333")
	require.NoError(t, db.Create(&[]models.VerificationCode{
		{
			AppID:       appID,
			Code:        firstVerifier,
			CodeSalt:    firstSalt,
			CodeVersion: kit.CredentialVerifierVersion,
			Type:        "register",
			Target:      "valid@example.com",
			ExpiresAt:   now.Add(10 * time.Minute),
			CreatedAt:   now.Add(-10 * time.Minute),
		},
		{
			AppID:       appID,
			Code:        latestVerifier,
			CodeSalt:    latestSalt,
			CodeVersion: kit.CredentialVerifierVersion,
			Type:        "register",
			Target:      "valid@example.com",
			ExpiresAt:   now.Add(10 * time.Minute),
			CreatedAt:   now.Add(-1 * time.Minute),
		},
	}).Error)

	err := service.ConsumeVerificationCode(ConsumeVerificationCodeInput{
		AppID:    appID,
		CodeType: "register",
		Target:   "valid@example.com",
		Code:     "333333",
		Now:      now,
	})
	require.NoError(t, err)

	var codes []models.VerificationCode
	require.NoError(t, db.Where("app_id = ? AND target = ?", appID, "valid@example.com").Order("created_at asc").Find(&codes).Error)
	require.Len(t, codes, 2)
	require.False(t, codes[0].Used)
	require.True(t, codes[1].Used)
	require.NotNil(t, codes[1].UsedAt)
	require.True(t, codes[1].UsedAt.Equal(now))
}

func TestClientAuthServiceConsumeVerificationCodeRejectsCompetingCredentialClaim(t *testing.T) {
	db := setupClientAuthServiceTestDB(t)
	service := NewClientAuthService(db)
	now := time.Date(2026, 5, 12, 11, 0, 0, 0, time.UTC)
	verificationCode, err := service.CreateVerificationCode(CreateVerificationCodeInput{
		AppID:     "app-consume-verification-code-race",
		CodeType:  "register",
		Target:    "race@example.com",
		Code:      "333333",
		ExpiresAt: now.Add(10 * time.Minute),
	})
	require.NoError(t, err)

	claimed := false
	var claimErr error
	callbackName := "test:claim_general_verification_code"
	require.NoError(t, db.Callback().Update().Before("gorm:update").Register(callbackName, func(tx *gorm.DB) {
		if claimed || tx.Statement.Table != verificationCode.TableName() {
			return
		}
		claimed = true
		claimErr = tx.Session(&gorm.Session{NewDB: true}).
			Exec("UPDATE verification_codes SET used = ?, used_at = ? WHERE id = ?", true, now, verificationCode.ID).Error
	}))
	t.Cleanup(func() {
		require.NoError(t, db.Callback().Update().Remove(callbackName))
	})

	err = service.ConsumeVerificationCode(ConsumeVerificationCodeInput{
		AppID:    verificationCode.AppID,
		CodeType: verificationCode.Type,
		Target:   verificationCode.Target,
		Code:     "333333",
		Now:      now,
	})
	require.NoError(t, claimErr)
	require.True(t, claimed)
	require.ErrorIs(t, err, ErrVerificationCodeUsed)
}

func TestClientAuthServiceCreateTrialRecord(t *testing.T) {
	db := setupClientAuthServiceTestDB(t)
	service := NewClientAuthService(db)

	err := service.CreateTrialRecord(TrialRecordInput{
		AppID:    "app-create-trial-record",
		DeviceID: "device-trial",
		IP:       "127.0.0.10",
		Username: "trial_user",
		Email:    "trial@example.com",
		Phone:    "13800000000",
	})
	require.NoError(t, err)

	var record models.TrialRecord
	require.NoError(t, db.Where("app_id = ? AND username = ?", "app-create-trial-record", "trial_user").First(&record).Error)
	require.Equal(t, "device-trial", record.DeviceID)
	require.Equal(t, "127.0.0.10", record.IP)
	require.Equal(t, "trial@example.com", record.Email)
	require.Equal(t, "13800000000", record.Phone)
}

func TestClientAuthServiceCreateTrialLoginSessionCreatesUserSessionAndRecord(t *testing.T) {
	db := setupClientAuthServiceTestDB(t)
	service := NewClientAuthService(db)
	now := time.Date(2026, 5, 14, 10, 0, 0, 0, time.UTC)
	app := &models.App{
		AppID:              "app-trial-login-session",
		TrialTime:          90,
		TrialPoints:        12,
		BindDevice:         true,
		DefaultUnbindQuota: 3,
	}

	result, err := service.CreateTrialLoginSession(CreateTrialLoginSessionInput{
		App:        app,
		DeviceID:   "device-trial-login",
		DeviceInfo: "Windows 11",
		IP:         "127.0.0.20",
		UserAgent:  "HexLM-Trial",
		Now:        now,
	})
	require.NoError(t, err)
	require.NotNil(t, result.User)
	require.NotNil(t, result.Session)
	require.Len(t, result.SessionToken, 64)
	require.Equal(t, result.SessionToken, result.Session.SessionToken)
	require.NotEmpty(t, result.Username)
	require.Equal(t, result.Username, result.User.Username)
	require.True(t, strings.HasPrefix(result.User.Username, "trial_"))
	require.Equal(t, app.AppID, result.User.AppID)
	require.Equal(t, models.UserStatusActive, result.User.Status)
	require.True(t, result.User.TrialUsed)
	require.Equal(t, 90, result.User.BalanceTime)
	require.Equal(t, 0, result.User.BalancePoints)
	require.Equal(t, "device-trial-login", result.User.DeviceID)
	require.Equal(t, 3, result.User.UnbindQuota)
	require.Equal(t, 1, result.User.LoginCount)
	require.Equal(t, "127.0.0.20", result.User.LastLoginIP)
	require.NotNil(t, result.User.LastLoginAt)
	require.True(t, result.User.LastLoginAt.Equal(now))

	require.Equal(t, app.AppID, result.Session.AppID)
	require.Equal(t, result.User.UserID, result.Session.UserID)
	require.Equal(t, models.SessionStatusOnline, result.Session.Status)
	require.Equal(t, "device-trial-login", result.Session.DeviceID)
	require.Equal(t, "Windows 11", result.Session.DeviceInfo)
	require.Equal(t, "127.0.0.20", result.Session.IP)
	require.Equal(t, "HexLM-Trial", result.Session.UserAgent)
	require.True(t, result.Session.LastHeartbeatAt.Equal(now))

	var storedUser models.LicenseUser
	require.NoError(t, db.Where("user_id = ?", result.User.UserID).First(&storedUser).Error)
	require.Equal(t, result.User.Username, storedUser.Username)
	require.True(t, storedUser.TrialUsed)
	require.Equal(t, 90, storedUser.BalanceTime)
	require.Equal(t, 0, storedUser.BalancePoints)
	require.Equal(t, "device-trial-login", storedUser.DeviceID)
	require.Equal(t, 3, storedUser.UnbindQuota)
	require.Equal(t, 1, storedUser.LoginCount)
	require.Equal(t, "127.0.0.20", storedUser.LastLoginIP)
	require.NotNil(t, storedUser.LastLoginAt)
	require.True(t, storedUser.LastLoginAt.Equal(now))

	var storedSession models.Session
	require.NoError(t, db.Where("session_token = ?", result.SessionToken).First(&storedSession).Error)
	require.Equal(t, result.User.UserID, storedSession.UserID)
	require.Equal(t, models.SessionStatusOnline, storedSession.Status)
	require.Equal(t, "device-trial-login", storedSession.DeviceID)
	require.Equal(t, "Windows 11", storedSession.DeviceInfo)

	var trialRecord models.TrialRecord
	require.NoError(t, db.Where("app_id = ? AND username = ?", app.AppID, result.User.Username).First(&trialRecord).Error)
	require.Equal(t, "device-trial-login", trialRecord.DeviceID)
	require.Equal(t, "127.0.0.20", trialRecord.IP)
}

func TestClientAuthServiceCreateTrialLoginSessionIgnoresLegacyTrialLimit(t *testing.T) {
	db := setupClientAuthServiceTestDB(t)
	service := NewClientAuthService(db)
	app := &models.App{
		AppID:             "app-trial-quota-atomic",
		UserID:            "owner-trial-quota-atomic",
		Name:              "Trial quota",
		TrialLimitEnabled: true,
		TrialLimit:        1,
	}
	require.NoError(t, db.Create(app).Error)

	first, err := service.CreateTrialLoginSession(CreateTrialLoginSessionInput{
		App: app, DeviceID: "device-trial-quota", IP: "127.0.0.42", Now: time.Now(),
	})
	require.NoError(t, err)
	require.NotNil(t, first)

	second, err := service.CreateTrialLoginSession(CreateTrialLoginSessionInput{
		App: app, DeviceID: "device-trial-quota", IP: "127.0.0.43", Now: time.Now(),
	})
	require.NoError(t, err)
	require.NotNil(t, second)

	var users, sessions, records int64
	require.NoError(t, db.Model(&models.LicenseUser{}).Where("app_id = ?", app.AppID).Count(&users).Error)
	require.NoError(t, db.Model(&models.Session{}).Where("app_id = ?", app.AppID).Count(&sessions).Error)
	require.NoError(t, db.Model(&models.TrialRecord{}).Where("app_id = ?", app.AppID).Count(&records).Error)
	require.EqualValues(t, 2, users)
	require.EqualValues(t, 2, sessions)
	require.EqualValues(t, 2, records)
}

func TestClientAuthServiceCreateRegisterAndLoginLog(t *testing.T) {
	db := setupClientAuthServiceTestDB(t)
	service := NewClientAuthService(db)

	require.NoError(t, service.CreateRegisterLog(RegisterLogInput{
		AppID:         "app-auth-support-log",
		UserID:        "user-register-log",
		Username:      "register_log_user",
		Email:         "register@example.com",
		Phone:         "13900000000",
		DeviceID:      "device-register-log",
		IP:            "127.0.0.11",
		UserAgent:     "register-agent",
		DeviceInfo:    "Windows",
		ClientIP:      "127.0.0.12",
		ClientVersion: "1.0.0",
		Status:        "success",
		ErrorMsg:      "",
	}))

	var registerLog models.RegisterLog
	require.NoError(t, db.Where("app_id = ? AND user_id = ?", "app-auth-support-log", "user-register-log").First(&registerLog).Error)
	require.Equal(t, "register_log_user", registerLog.Username)
	require.Equal(t, "register@example.com", registerLog.Email)
	require.Equal(t, "device-register-log", registerLog.DeviceID)
	require.Equal(t, "success", registerLog.Status)

	require.NoError(t, service.CreateLoginLog(LoginLogInput{
		AppID:         "app-auth-support-log",
		UserID:        "user-login-log",
		Username:      "login_log_user",
		DeviceID:      "device-login-log",
		IP:            "127.0.0.13",
		UserAgent:     "login-agent",
		DeviceInfo:    "Windows",
		ClientIP:      "127.0.0.14",
		ClientVersion: "1.0.1",
		LoginMethod:   "password",
		Status:        "failed",
		ErrorMsg:      "bad credentials",
	}))

	var loginLog models.LoginLog
	require.NoError(t, db.Where("app_id = ? AND user_id = ?", "app-auth-support-log", "user-login-log").First(&loginLog).Error)
	require.Equal(t, "login_log_user", loginLog.Username)
	require.Equal(t, "device-login-log", loginLog.DeviceID)
	require.Equal(t, "password", loginLog.LoginMethod)
	require.Equal(t, "failed", loginLog.Status)
	require.Equal(t, "bad credentials", loginLog.ErrorMsg)
}

func TestClientAuthServiceCreateLoginLogEnqueuesWhenQueueReady(t *testing.T) {
	db := setupClientAuthServiceTestDB(t)
	service := NewClientAuthService(db)
	oldEnqueue := enqueueClientLoginLogTask
	t.Cleanup(func() { enqueueClientLoginLogTask = oldEnqueue })

	var queued LoginLogInput
	enqueueClientLoginLogTask = func(input LoginLogInput) (bool, error) {
		queued = input
		return true, nil
	}

	require.NoError(t, service.CreateLoginLog(LoginLogInput{
		AppID:         "app-login-log-queued",
		UserID:        "user-login-log-queued",
		Username:      "queued_login_user",
		DeviceID:      "device-login-log-queued",
		IP:            "127.0.0.15",
		UserAgent:     "login-agent",
		DeviceInfo:    "Windows",
		ClientIP:      "127.0.0.16",
		ClientVersion: "1.0.2",
		LoginMethod:   "password",
		Status:        "success",
	}))

	require.Equal(t, "app-login-log-queued", queued.AppID)
	require.Equal(t, "user-login-log-queued", queued.UserID)

	var count int64
	require.NoError(t, db.Model(&models.LoginLog{}).
		Where("app_id = ? AND user_id = ?", "app-login-log-queued", "user-login-log-queued").
		Count(&count).Error)
	require.Equal(t, int64(0), count)
}

func TestClientAuthServiceCreateLoginLogRejectsBusySQLiteAdmissionWithoutQueue(t *testing.T) {
	db := setupClientAuthServiceTestDB(t)
	service := NewClientAuthService(db)
	oldConfig := config.ConfigData
	oldEnqueue := enqueueClientLoginLogTask
	config.ConfigData = config.DefaultConfig()
	config.ConfigData.Database.Type = "sqlite"
	enqueueClientLoginLogTask = func(LoginLogInput) (bool, error) { return false, nil }
	t.Cleanup(func() {
		config.ConfigData = oldConfig
		enqueueClientLoginLogTask = oldEnqueue
	})

	release, acquired := kit.TryAcquireSQLiteWriteAdmission()
	require.True(t, acquired)
	defer release()

	input := LoginLogInput{AppID: "app-login-log-admission", UserID: "user-login-log-admission", Username: "admission_user", Status: "failed"}
	require.ErrorIs(t, service.CreateLoginLog(input), ErrSQLiteWriteAdmissionBusy)

	var count int64
	require.NoError(t, db.Model(&models.LoginLog{}).Where("app_id = ?", input.AppID).Count(&count).Error)
	require.Zero(t, count)
}

func TestClientAuthServiceLoginLogQueueHandlerRejectsBusySQLiteAdmission(t *testing.T) {
	db := setupClientAuthServiceTestDB(t)
	oldConfig := config.ConfigData
	oldDB := core.DB
	config.ConfigData = config.DefaultConfig()
	config.ConfigData.Database.Type = "sqlite"
	core.DB = db
	t.Cleanup(func() {
		config.ConfigData = oldConfig
		core.DB = oldDB
	})

	input := LoginLogInput{AppID: "app-login-log-worker-admission", UserID: "user-login-log-worker-admission", Username: "worker_admission_user", Status: "failed"}
	payload, err := json.Marshal(input)
	require.NoError(t, err)
	release, acquired := kit.TryAcquireSQLiteWriteAdmission()
	require.True(t, acquired)
	defer release()

	require.ErrorIs(t, handleClientLoginLogTask(queue.Task{Payload: payload}), ErrSQLiteWriteAdmissionBusy)

	var count int64
	require.NoError(t, db.Model(&models.LoginLog{}).Where("app_id = ?", input.AppID).Count(&count).Error)
	require.Zero(t, count)
}

func TestClientAuthServiceCreateLoginLogWritesWhenCallerOwnsSQLiteAdmission(t *testing.T) {
	db := setupClientAuthServiceTestDB(t)
	service := NewClientAuthService(db)
	oldConfig := config.ConfigData
	config.ConfigData = config.DefaultConfig()
	config.ConfigData.Database.Type = "sqlite"
	t.Cleanup(func() { config.ConfigData = oldConfig })

	release, acquired := kit.TryAcquireSQLiteWriteAdmissionFor(kit.SQLiteWriteAdmissionOperationClientCardLogin)
	require.True(t, acquired)
	defer release()

	input := LoginLogInput{AppID: "app-login-log-owned-admission", UserID: "user-login-log-owned-admission", Username: "owned_admission_user", Status: "success"}
	require.NoError(t, service.CreateLoginLogWithSQLiteWriteAdmissionHeld(input))

	var count int64
	require.NoError(t, db.Model(&models.LoginLog{}).Where("app_id = ?", input.AppID).Count(&count).Error)
	require.EqualValues(t, 1, count)
}

func TestClientAuthServiceHeldLoginLogRejectsMissingSQLiteAdmission(t *testing.T) {
	db := setupClientAuthServiceTestDB(t)
	service := NewClientAuthService(db)
	oldConfig := config.ConfigData
	config.ConfigData = config.DefaultConfig()
	config.ConfigData.Database.Type = "sqlite"
	t.Cleanup(func() { config.ConfigData = oldConfig })

	input := LoginLogInput{AppID: "app-login-log-without-admission", UserID: "user-login-log-without-admission", Status: "failed"}
	require.ErrorIs(t, service.CreateLoginLogWithSQLiteWriteAdmissionHeld(input), ErrSQLiteWriteAdmissionNotHeld)

	var count int64
	require.NoError(t, db.Model(&models.LoginLog{}).Where("app_id = ?", input.AppID).Count(&count).Error)
	require.Zero(t, count)
}

func TestClientAuthServiceCreateAuthQueryLog(t *testing.T) {
	db := setupClientAuthServiceTestDB(t)
	service := NewClientAuthService(db)

	err := service.CreateAuthQueryLog(AuthQueryLogInput{
		AppID:         "app-auth-query-log",
		QueryType:     "account",
		Target:        "query_user",
		DeviceID:      "device-query-log",
		IP:            "127.0.0.15",
		UserAgent:     "query-agent",
		DeviceInfo:    "Windows 11",
		ClientVersion: "1.0.2",
		Status:        "success",
		ErrorMsg:      "",
		UserID:        "user-query-log",
		Username:      "query_user",
		BalanceTime:   120,
		BalancePoints: 15,
	})
	require.NoError(t, err)

	var queryLog models.AuthQueryLog
	require.NoError(t, db.Where("app_id = ? AND user_id = ?", "app-auth-query-log", "user-query-log").First(&queryLog).Error)
	require.Equal(t, "account", queryLog.QueryType)
	require.Equal(t, "query_user", queryLog.Target)
	require.Equal(t, "device-query-log", queryLog.DeviceID)
	require.Equal(t, "127.0.0.15", queryLog.IP)
	require.Equal(t, "query-agent", queryLog.UserAgent)
	require.Equal(t, "Windows 11", queryLog.DeviceInfo)
	require.Equal(t, "1.0.2", queryLog.ClientVersion)
	require.Equal(t, "success", queryLog.Status)
	require.Empty(t, queryLog.ErrorMsg)
	require.Equal(t, "query_user", queryLog.Username)
	require.Equal(t, 120, queryLog.BalanceTime)
	require.Equal(t, 15, queryLog.BalancePoints)
	require.NotEmpty(t, queryLog.LogID)
}

func TestClientAuthServiceCreateCardAuthQueryLogRedactsCardCode(t *testing.T) {
	db := setupClientAuthServiceTestDB(t)
	service := NewClientAuthService(db)

	require.NoError(t, service.CreateAuthQueryLog(AuthQueryLogInput{
		AppID:     "app-card-query-log",
		QueryType: "card",
		Target:    "CARD-QUERY-SECRET",
		Status:    "success",
	}))

	var queryLog models.AuthQueryLog
	require.NoError(t, db.Where("app_id = ?", "app-card-query-log").First(&queryLog).Error)
	require.NotContains(t, queryLog.Target, "CARD-QUERY-SECRET")
}

func TestClientAuthServiceFindQueryAccount(t *testing.T) {
	db := setupClientAuthServiceTestDB(t)
	service := NewClientAuthService(db)
	user := models.LicenseUser{
		UserID:        "user-query-account",
		AppID:         "app-query-account",
		Username:      "query_account_user",
		PasswordHash:  "hash",
		Status:        models.UserStatusActive,
		BalanceTime:   60,
		BalancePoints: 6,
	}
	require.NoError(t, db.Create(&user).Error)

	result, err := service.FindQueryAccount(user.AppID, user.Username)
	require.NoError(t, err)
	require.Equal(t, user.UserID, result.UserID)
	require.Equal(t, user.Username, result.Username)
	require.Equal(t, 60, result.BalanceTime)
	require.Equal(t, 6, result.BalancePoints)

	_, err = service.FindQueryAccount(user.AppID, "missing_user")
	require.Error(t, err)
}

func TestClientAuthServiceTouchAccountQueryAt(t *testing.T) {
	db := setupClientAuthServiceTestDB(t)
	service := NewClientAuthService(db)
	require.NoError(t, db.Exec("ALTER TABLE license_users ADD COLUMN last_query_at datetime").Error)
	now := time.Date(2026, 5, 14, 13, 0, 0, 0, time.UTC)
	user := models.LicenseUser{
		UserID:       "user-touch-account-query",
		AppID:        "app-touch-account-query",
		Username:     "touch_account_query_user",
		PasswordHash: "hash",
		Status:       models.UserStatusActive,
	}
	require.NoError(t, db.Create(&user).Error)

	err := service.TouchAccountQueryAt(&user, now)
	require.NoError(t, err)

	var stored struct {
		LastQueryAt time.Time `gorm:"column:last_query_at"`
	}
	require.NoError(t, db.Table("license_users").Select("last_query_at").Where("user_id = ?", user.UserID).Scan(&stored).Error)
	require.True(t, stored.LastQueryAt.Equal(now))
}

func TestClientAuthServiceFindQueryCard(t *testing.T) {
	db := setupClientAuthServiceTestDB(t)
	service := NewClientAuthService(db)
	card := models.Card{
		CardID:      "card-query-card",
		AppID:       "app-query-card",
		Code:        "QUERY-CARD",
		Type:        "month",
		UsageType:   models.CardUsageLogin,
		Status:      models.CardStatusUnused,
		TimeValue:   60,
		PointsValue: 8,
	}
	require.NoError(t, db.Create(&card).Error)

	result, err := service.FindQueryCard(card.AppID, card.Code)
	require.NoError(t, err)
	require.Equal(t, card.CardID, result.CardID)
	require.Equal(t, card.Code, result.Code)
	require.Equal(t, models.CardUsageLogin, result.UsageType)
	require.Equal(t, 60, result.TimeValue)
	require.Equal(t, 8, result.PointsValue)

	_, err = service.FindQueryCard(card.AppID, "MISSING-CARD")
	require.Error(t, err)
}

func TestClientAuthServiceTouchCardQueryAt(t *testing.T) {
	db := setupClientAuthServiceTestDB(t)
	service := NewClientAuthService(db)
	require.NoError(t, db.Exec("ALTER TABLE cards ADD COLUMN last_query_at datetime").Error)
	now := time.Date(2026, 5, 14, 14, 0, 0, 0, time.UTC)
	card := models.Card{
		CardID:    "card-touch-query",
		AppID:     "app-touch-card-query",
		Code:      "TOUCH-CARD",
		Type:      "month",
		UsageType: models.CardUsageLogin,
		Status:    models.CardStatusUnused,
	}
	require.NoError(t, db.Create(&card).Error)

	err := service.TouchCardQueryAt(&card, now)
	require.NoError(t, err)

	var stored struct {
		LastQueryAt time.Time `gorm:"column:last_query_at"`
	}
	require.NoError(t, db.Table("cards").Select("last_query_at").Where("card_id = ?", card.CardID).Scan(&stored).Error)
	require.True(t, stored.LastQueryAt.Equal(now))
}

func TestClientAuthServiceCheckDeviceBlacklist(t *testing.T) {
	db := setupClientAuthServiceTestDB(t)
	service := NewClientAuthService(db)
	now := time.Now()
	expiredAt := now.Add(-1 * time.Minute)
	futureAt := now.Add(1 * time.Hour)
	require.NoError(t, db.Create(&[]models.DeviceBlacklist{
		{
			BlacklistID: "blacklist-active",
			AppID:       "app-blacklist",
			DeviceID:    "device-active",
			Status:      models.BlacklistStatusActive,
			BannedAt:    now.Add(-1 * time.Hour),
			BannedUntil: &futureAt,
		},
		{
			BlacklistID: "blacklist-expired",
			AppID:       "app-blacklist",
			DeviceID:    "device-expired",
			Status:      models.BlacklistStatusActive,
			BannedAt:    now.Add(-2 * time.Hour),
			BannedUntil: &expiredAt,
		},
		{
			BlacklistID: "blacklist-lifted",
			AppID:       "app-blacklist",
			DeviceID:    "device-lifted",
			Status:      models.BlacklistStatusLifted,
			BannedAt:    now.Add(-2 * time.Hour),
		},
	}).Error)

	isBanned, err := service.CheckDeviceBlacklist("app-blacklist", "device-missing")
	require.NoError(t, err)
	require.False(t, isBanned)

	isBanned, err = service.CheckDeviceBlacklist("app-blacklist", "device-active")
	require.NoError(t, err)
	require.True(t, isBanned)

	isBanned, err = service.CheckDeviceBlacklist("app-blacklist", "device-expired")
	require.NoError(t, err)
	require.False(t, isBanned)

	isBanned, err = service.CheckDeviceBlacklist("app-blacklist", "device-lifted")
	require.NoError(t, err)
	require.False(t, isBanned)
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

func TestClientAuthServiceCheckDeviceUnbindLimit(t *testing.T) {
	db := setupClientAuthServiceTestDB(t)
	service := NewClientAuthService(db)
	now := time.Date(2026, 5, 12, 11, 0, 0, 0, time.UTC)
	require.NoError(t, db.Create(&[]models.UnbindLog{
		{
			UnbindLogID:   "unbind-log-today",
			AppID:         "app-unbind-limit",
			LicenseUserID: "user-unbind-limit",
			Username:      "limit_user",
			CreatedAt:     now.Add(-1 * time.Hour),
		},
		{
			UnbindLogID:   "unbind-log-yesterday",
			AppID:         "app-unbind-limit",
			LicenseUserID: "user-unbind-limit",
			Username:      "limit_user",
			CreatedAt:     now.Add(-25 * time.Hour),
		},
	}).Error)

	allowed, err := service.CheckDeviceUnbindLimit(DeviceUnbindLimitInput{
		App:    &models.App{AppID: "app-unbind-limit", MaxUnbindsDaily: 0},
		UserID: "user-unbind-limit",
		Now:    now,
	})
	require.NoError(t, err)
	require.True(t, allowed)

	allowed, err = service.CheckDeviceUnbindLimit(DeviceUnbindLimitInput{
		App:    &models.App{AppID: "app-unbind-limit", MaxUnbindsDaily: 1},
		UserID: "user-unbind-limit",
		Now:    now,
	})
	require.EqualError(t, err, "今日转绑次数已达上限（1次）")
	require.False(t, allowed)

	allowed, err = service.CheckDeviceUnbindLimit(DeviceUnbindLimitInput{
		App:    &models.App{AppID: "app-unbind-limit", MaxUnbindsDaily: 2},
		UserID: "user-unbind-limit",
		Now:    now,
	})
	require.NoError(t, err)
	require.True(t, allowed)
}

func TestClientAuthServiceFinalizeAccountLoginRechecksAutomaticRebindLimitInsideTransaction(t *testing.T) {
	db := setupClientAuthServiceTestDB(t)
	service := NewClientAuthService(db)
	now := time.Date(2026, 7, 17, 12, 30, 0, 0, time.UTC)
	app := &models.App{
		AppID:            "app-account-login-rebind-limit",
		BindDevice:       true,
		MaxUnbindsDaily:  1,
		UnbindCostTime:   10,
		AllowMultiDevice: true,
	}
	storedUser := &models.LicenseUser{
		UserID:        "user-account-login-rebind-limit",
		AppID:         app.AppID,
		Username:      "rebind_limit_user",
		Status:        models.UserStatusActive,
		DeviceID:      "device-old",
		BalanceTime:   120,
		BalancePoints: 30,
	}
	require.NoError(t, db.Create(storedUser).Error)
	require.NoError(t, db.Create(&models.UnbindLog{
		UnbindLogID:   "unbind-log-account-login-limit",
		AppID:         app.AppID,
		LicenseUserID: storedUser.UserID,
		Username:      storedUser.Username,
		CreatedAt:     now.Add(-time.Minute),
	}).Error)

	snapshot := *storedUser
	result, err := service.FinalizeAccountLogin(AccountLoginFinalizeInput{
		App:      app,
		User:     &snapshot,
		DeviceID: "device-new",
		Now:      now,
	})
	require.Nil(t, result)
	require.ErrorIs(t, err, ErrAccountLoginFinalizeDeviceRebindLimit)

	var reloaded models.LicenseUser
	require.NoError(t, db.Where("user_id = ?", storedUser.UserID).First(&reloaded).Error)
	require.Equal(t, "device-old", reloaded.DeviceID)
	require.Equal(t, 0, reloaded.UnbindQuota)
	require.Equal(t, 120, reloaded.BalanceTime)
	require.Equal(t, 30, reloaded.BalancePoints)
	require.Equal(t, 0, reloaded.UnbindCountToday)

	var sessionCount int64
	require.NoError(t, db.Model(&models.Session{}).Where("user_id = ?", storedUser.UserID).Count(&sessionCount).Error)
	require.Zero(t, sessionCount)
}

func TestClientAuthServiceFinalizeAccountLoginCreatesSessionAndUpdatesUser(t *testing.T) {
	db := setupClientAuthServiceTestDB(t)
	service := NewClientAuthService(db)
	now := time.Date(2026, 5, 6, 12, 0, 0, 0, time.UTC)
	app := &models.App{
		AppID:              "app-account-login-finalize",
		BindDevice:         true,
		AllowMultiInstance: false,
		AllowMultiDevice:   false,
	}
	user := &models.LicenseUser{
		UserID:         "user-account-login-finalize",
		AppID:          app.AppID,
		Username:       "finalize_user",
		Status:         models.UserStatusActive,
		BalanceTime:    60,
		LoginCount:     2,
		LoginFailCount: 3,
	}
	oldSession := &models.Session{
		SessionID:       "session-account-login-old",
		AppID:           app.AppID,
		UserID:          user.UserID,
		SessionToken:    "token-account-login-old",
		Status:          models.SessionStatusOnline,
		DeviceID:        "device-old",
		LastHeartbeatAt: now.Add(-time.Minute),
	}
	require.NoError(t, db.Create(user).Error)
	require.NoError(t, db.Create(oldSession).Error)

	result, err := service.FinalizeAccountLogin(AccountLoginFinalizeInput{
		App:        app,
		User:       user,
		DeviceID:   "device-new",
		DeviceInfo: "Windows 11",
		IP:         "127.0.0.10",
		UserAgent:  "HexLM-Test",
		Now:        now,
	})
	require.NoError(t, err)
	require.NotNil(t, result.Session)
	require.Len(t, result.SessionToken, 64)
	require.Equal(t, result.SessionToken, result.Session.SessionToken)
	require.Equal(t, "device-new", user.DeviceID)
	require.Equal(t, 3, user.LoginCount)
	require.Equal(t, 0, user.LoginFailCount)
	require.NotNil(t, user.LastLoginAt)
	require.True(t, user.LastLoginAt.Equal(now))
	require.Equal(t, "127.0.0.10", user.LastLoginIP)

	var storedOldSession models.Session
	require.NoError(t, db.Where("session_id = ?", oldSession.SessionID).First(&storedOldSession).Error)
	require.Equal(t, models.SessionStatusOffline, storedOldSession.Status)

	var storedNewSession models.Session
	require.NoError(t, db.Where("session_token = ?", result.SessionToken).First(&storedNewSession).Error)
	require.Equal(t, models.SessionStatusOnline, storedNewSession.Status)
	require.Equal(t, app.AppID, storedNewSession.AppID)
	require.Equal(t, user.UserID, storedNewSession.UserID)
	require.Equal(t, "device-new", storedNewSession.DeviceID)
	require.Equal(t, "Windows 11", storedNewSession.DeviceInfo)
	require.Equal(t, "127.0.0.10", storedNewSession.IP)
	require.Equal(t, "HexLM-Test", storedNewSession.UserAgent)
	require.True(t, storedNewSession.LastHeartbeatAt.Equal(now))

	var storedUser models.LicenseUser
	require.NoError(t, db.Where("user_id = ?", user.UserID).First(&storedUser).Error)
	require.Equal(t, "device-new", storedUser.DeviceID)
	require.Equal(t, 3, storedUser.LoginCount)
	require.Equal(t, 0, storedUser.LoginFailCount)
	require.NotNil(t, storedUser.LastLoginAt)
	require.True(t, storedUser.LastLoginAt.Equal(now))
	require.Equal(t, "127.0.0.10", storedUser.LastLoginIP)
}

func TestClientAuthServiceFinalizeAccountLoginRollsBackWhenSessionCreationFails(t *testing.T) {
	db := setupClientAuthServiceTestDB(t)
	service := NewClientAuthService(db)
	now := time.Date(2026, 7, 17, 15, 30, 0, 0, time.UTC)
	app := &models.App{
		AppID:              "app-account-login-rollback",
		BindDevice:         true,
		AllowMultiInstance: false,
		AllowMultiDevice:   false,
	}
	user := &models.LicenseUser{
		UserID:         "user-account-login-rollback",
		AppID:          app.AppID,
		Username:       "rollback_user",
		Status:         models.UserStatusActive,
		BalanceTime:    60,
		LoginCount:     4,
		LoginFailCount: 2,
	}
	oldSession := &models.Session{
		SessionID:       "session-account-login-rollback-old",
		AppID:           app.AppID,
		UserID:          user.UserID,
		SessionToken:    "token-account-login-rollback-old",
		Status:          models.SessionStatusOnline,
		DeviceID:        "device-old",
		LastHeartbeatAt: now.Add(-time.Minute),
	}
	require.NoError(t, db.Create(user).Error)
	require.NoError(t, db.Create(oldSession).Error)

	createErr := errors.New("injected session create failure")
	require.NoError(t, db.Callback().Create().Before("gorm:create").Register("test:account-login-session-create-failure", func(tx *gorm.DB) {
		if _, ok := tx.Statement.Model.(*models.Session); ok {
			_ = tx.AddError(createErr)
		}
	}))

	result, err := service.FinalizeAccountLogin(AccountLoginFinalizeInput{
		App:      app,
		User:     user,
		DeviceID: "device-new",
		IP:       "127.0.0.40",
		Now:      now,
	})
	require.ErrorIs(t, err, createErr)
	require.Nil(t, result)

	var storedUser models.LicenseUser
	require.NoError(t, db.Where("user_id = ?", user.UserID).First(&storedUser).Error)
	require.Empty(t, storedUser.DeviceID)
	require.Equal(t, 4, storedUser.LoginCount)
	require.Equal(t, 2, storedUser.LoginFailCount)
	require.Nil(t, storedUser.LastLoginAt)

	var storedOldSession models.Session
	require.NoError(t, db.Where("session_id = ?", oldSession.SessionID).First(&storedOldSession).Error)
	require.Equal(t, models.SessionStatusOnline, storedOldSession.Status)

	var sessionCount int64
	require.NoError(t, db.Model(&models.Session{}).Where("app_id = ? AND user_id = ?", app.AppID, user.UserID).Count(&sessionCount).Error)
	require.Equal(t, int64(1), sessionCount)
}

func TestClientAuthServiceFinalizeAccountLoginFailsWhenSessionPolicyUpdateFails(t *testing.T) {
	db := setupClientAuthServiceTestDB(t)
	service := NewClientAuthService(db)
	now := time.Date(2026, 7, 17, 15, 30, 30, 0, time.UTC)
	app := &models.App{AppID: "app-account-login-policy-failure", AllowMultiInstance: false, AllowMultiDevice: false}
	user := &models.LicenseUser{UserID: "user-account-login-policy-failure", AppID: app.AppID, Username: "policy_failure_user", Status: models.UserStatusActive, BalanceTime: 60}
	oldSession := &models.Session{
		SessionID:       "session-account-login-policy-failure-old",
		AppID:           app.AppID,
		UserID:          user.UserID,
		SessionToken:    "token-account-login-policy-failure-old",
		Status:          models.SessionStatusOnline,
		DeviceID:        "device-old",
		LastHeartbeatAt: now.Add(-time.Minute),
	}
	require.NoError(t, db.Create(user).Error)
	require.NoError(t, db.Create(oldSession).Error)

	policyErr := errors.New("injected session policy update failure")
	const callbackName = "test:account-login-session-policy-update-failure"
	require.NoError(t, db.Callback().Update().Before("gorm:update").Register(callbackName, func(tx *gorm.DB) {
		if tx.Statement.Table == (&models.Session{}).TableName() {
			_ = tx.AddError(policyErr)
		}
	}))
	t.Cleanup(func() {
		require.NoError(t, db.Callback().Update().Remove(callbackName))
	})

	result, err := service.FinalizeAccountLogin(AccountLoginFinalizeInput{
		App:      app,
		User:     user,
		DeviceID: "device-new",
		Now:      now,
	})
	require.ErrorIs(t, err, policyErr)
	require.Nil(t, result)

	var storedOldSession models.Session
	require.NoError(t, db.Where("session_id = ?", oldSession.SessionID).First(&storedOldSession).Error)
	require.Equal(t, models.SessionStatusOnline, storedOldSession.Status)

	var sessionCount int64
	require.NoError(t, db.Model(&models.Session{}).Where("app_id = ? AND user_id = ?", app.AppID, user.UserID).Count(&sessionCount).Error)
	require.Equal(t, int64(1), sessionCount)
}

func TestClientAuthServiceFinalizeAccountLoginRejectsBusySQLiteAdmission(t *testing.T) {
	db := setupClientAuthServiceTestDB(t)
	service := NewClientAuthService(db)
	oldConfig := config.ConfigData
	config.ConfigData = config.DefaultConfig()
	config.ConfigData.Database.Type = "sqlite"
	t.Cleanup(func() {
		config.ConfigData = oldConfig
	})

	app := &models.App{AppID: "app-account-login-admission"}
	user := &models.LicenseUser{UserID: "user-account-login-admission", AppID: app.AppID, Username: "admission_user", Status: models.UserStatusActive}
	require.NoError(t, db.Create(user).Error)

	release, acquired := kit.TryAcquireSQLiteWriteAdmission()
	require.True(t, acquired)
	defer release()

	result, err := service.FinalizeAccountLogin(AccountLoginFinalizeInput{
		App:  app,
		User: user,
		Now:  time.Date(2026, 7, 17, 15, 31, 0, 0, time.UTC),
	})
	require.Nil(t, result)
	require.EqualError(t, err, "SQLite write admission busy")
}

func TestClientAuthServiceFinalizeAccountLoginRechecksDeviceBindingInsideAdmission(t *testing.T) {
	db := setupClientAuthServiceTestDB(t)
	service := NewClientAuthService(db)
	now := time.Date(2026, 7, 17, 16, 1, 0, 0, time.UTC)
	app := &models.App{AppID: "app-account-login-device-binding-race", BindDevice: true}
	storedUser := &models.LicenseUser{
		UserID:        "user-account-login-device-binding-race",
		AppID:         app.AppID,
		Username:      "device_binding_race_user",
		Status:        models.UserStatusActive,
		UnbindQuota:   1,
		BalanceTime:   120,
		BalancePoints: 30,
	}
	require.NoError(t, db.Create(storedUser).Error)

	firstSnapshot := *storedUser
	secondSnapshot := *storedUser
	thirdSnapshot := *storedUser
	_, err := service.FinalizeAccountLogin(AccountLoginFinalizeInput{
		App:      app,
		User:     &firstSnapshot,
		DeviceID: "device-first",
		Now:      now,
	})
	require.NoError(t, err)

	_, err = service.FinalizeAccountLogin(AccountLoginFinalizeInput{
		App:      app,
		User:     &secondSnapshot,
		DeviceID: "device-second",
		Now:      now.Add(time.Second),
	})
	require.NoError(t, err)
	app.UnbindCostTime = 10
	_, err = service.FinalizeAccountLogin(AccountLoginFinalizeInput{
		App:      app,
		User:     &thirdSnapshot,
		DeviceID: "device-third",
		Now:      now.Add(2 * time.Second),
	})
	require.NoError(t, err)

	var reloaded models.LicenseUser
	require.NoError(t, db.Where("user_id = ?", storedUser.UserID).First(&reloaded).Error)
	require.Equal(t, "device-third", reloaded.DeviceID)
	require.Equal(t, 2, reloaded.UnbindCountToday)
	require.Equal(t, 0, reloaded.UnbindQuota)
	require.Equal(t, 110, reloaded.BalanceTime)
	require.Equal(t, 30, reloaded.BalancePoints)
}

func TestClientAuthServiceFinalizeAccountLoginRechecksCurrentAuthorizationState(t *testing.T) {
	now := time.Date(2026, 7, 17, 16, 3, 0, 0, time.UTC)
	tests := []struct {
		name    string
		updates map[string]interface{}
		wantErr error
	}{
		{name: "banned", updates: map[string]interface{}{"status": models.UserStatusBanned}, wantErr: ErrAccountLoginFinalizeUserBanned},
		{name: "locked", updates: map[string]interface{}{"locked_until": now.Add(time.Minute)}, wantErr: ErrAccountLoginFinalizeUserLocked},
		{name: "expired", updates: map[string]interface{}{"status": models.UserStatusExpired}, wantErr: ErrAccountLoginFinalizeUserExpired},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			db := setupClientAuthServiceTestDB(t)
			service := NewClientAuthService(db)
			app := &models.App{AppID: "app-account-login-state-" + tc.name, BindDevice: true}
			storedUser := &models.LicenseUser{
				UserID:      "user-account-login-state-" + tc.name,
				AppID:       app.AppID,
				Username:    "state_" + tc.name,
				Status:      models.UserStatusActive,
				BalanceTime: 120,
			}
			require.NoError(t, db.Create(storedUser).Error)
			snapshot := *storedUser
			require.NoError(t, db.Model(&models.LicenseUser{}).Where("user_id = ?", storedUser.UserID).Updates(tc.updates).Error)

			result, err := service.FinalizeAccountLogin(AccountLoginFinalizeInput{
				App:      app,
				User:     &snapshot,
				DeviceID: "device-state-" + tc.name,
				Now:      now,
			})
			require.Nil(t, result)
			require.ErrorIs(t, err, tc.wantErr)

			var sessionCount int64
			require.NoError(t, db.Model(&models.Session{}).Where("user_id = ?", storedUser.UserID).Count(&sessionCount).Error)
			require.Zero(t, sessionCount)
		})
	}
}

func TestClientAuthServiceFinalizeAccountLoginReleasesAdmissionBeforeCacheUpdate(t *testing.T) {
	db := setupClientAuthServiceTestDB(t)
	service := NewClientAuthService(db)
	oldConfig := config.ConfigData
	oldCache := core.Cache
	oldDB := core.DB
	config.ConfigData = config.DefaultConfig()
	config.ConfigData.Database.Type = "sqlite"
	cache := &blockingSetCache{started: make(chan struct{}), release: make(chan struct{})}
	core.Cache = cache
	core.DB = db
	t.Cleanup(func() {
		cache.releaseCacheSet()
		config.ConfigData = oldConfig
		core.Cache = oldCache
		core.DB = oldDB
	})

	app := &models.App{AppID: "app-account-login-cache-release"}
	user := &models.LicenseUser{UserID: "user-account-login-cache-release", AppID: app.AppID, Username: "cache_release_user", Status: models.UserStatusActive, BalanceTime: 60}
	require.NoError(t, db.Create(user).Error)

	resultErr := make(chan error, 1)
	go func() {
		_, err := service.FinalizeAccountLogin(AccountLoginFinalizeInput{
			App:      app,
			User:     user,
			DeviceID: "device-cache-release",
			Now:      time.Date(2026, 7, 17, 16, 2, 0, 0, time.UTC),
		})
		resultErr <- err
	}()
	<-cache.started

	release, acquired := kit.TryAcquireSQLiteWriteAdmission()
	require.True(t, acquired)
	release()

	cache.releaseCacheSet()
	require.NoError(t, <-resultErr)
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

func (c *blockingSetCache) releaseCacheSet() {
	c.releaseOnce.Do(func() { close(c.release) })
}

func TestClientAuthServiceFinalizeAccountLoginSkipsRecentLoginStatsUpdate(t *testing.T) {
	db := setupClientAuthServiceTestDB(t)
	service := NewClientAuthService(db)
	now := time.Date(2026, 5, 6, 12, 0, 0, 0, time.UTC)
	lastLoginAt := now.Add(-2 * time.Minute)
	app := &models.App{
		AppID:              "app-account-login-stats-throttle",
		AllowMultiInstance: true,
		AllowMultiDevice:   true,
	}
	user := &models.LicenseUser{
		UserID:         "user-account-login-stats-throttle",
		AppID:          app.AppID,
		Username:       "stats_throttle_user",
		Status:         models.UserStatusActive,
		BalanceTime:    60,
		LoginCount:     7,
		LastLoginAt:    &lastLoginAt,
		LastLoginIP:    "127.0.0.20",
		LoginFailCount: 0,
	}
	require.NoError(t, db.Create(user).Error)

	result, err := service.FinalizeAccountLogin(AccountLoginFinalizeInput{
		App:       app,
		User:      user,
		DeviceID:  "device-stats-throttle",
		IP:        "127.0.0.20",
		UserAgent: "HexLM-Test",
		Now:       now,
	})
	require.NoError(t, err)
	require.NotNil(t, result.Session)
	require.Equal(t, 7, user.LoginCount)
	require.NotNil(t, user.LastLoginAt)
	require.True(t, user.LastLoginAt.Equal(lastLoginAt))

	var storedNewSession models.Session
	require.NoError(t, db.Where("session_token = ?", result.SessionToken).First(&storedNewSession).Error)
	require.Equal(t, models.SessionStatusOnline, storedNewSession.Status)
	require.Equal(t, user.UserID, storedNewSession.UserID)

	var storedUser models.LicenseUser
	require.NoError(t, db.Where("user_id = ?", user.UserID).First(&storedUser).Error)
	require.Equal(t, 7, storedUser.LoginCount)
	require.NotNil(t, storedUser.LastLoginAt)
	require.True(t, storedUser.LastLoginAt.Equal(lastLoginAt))
	require.Equal(t, "127.0.0.20", storedUser.LastLoginIP)
}

func TestClientAuthServiceFinalizeAccountLoginReusesRecentSameDeviceSession(t *testing.T) {
	db := setupClientAuthServiceTestDB(t)
	service := NewClientAuthService(db)
	now := time.Date(2026, 5, 6, 12, 0, 0, 0, time.UTC)
	lastLoginAt := now.Add(-2 * time.Minute)
	app := &models.App{
		AppID:              "app-account-login-reuse",
		HeartbeatInterval:  60,
		AllowMultiInstance: false,
		AllowMultiDevice:   false,
	}
	user := &models.LicenseUser{
		UserID:      "user-account-login-reuse",
		AppID:       app.AppID,
		Username:    "reuse_user",
		Status:      models.UserStatusActive,
		DeviceID:    "device-reuse",
		BalanceTime: 60,
		LoginCount:  4,
		LastLoginAt: &lastLoginAt,
		LastLoginIP: "127.0.0.30",
	}
	existingSession := &models.Session{
		SessionID:       "session-account-login-reuse",
		AppID:           app.AppID,
		UserID:          user.UserID,
		SessionToken:    "token-account-login-reuse",
		DeviceID:        "device-reuse",
		DeviceInfo:      "Windows 10",
		IP:              "127.0.0.30",
		UserAgent:       "HexLM-Old",
		Status:          models.SessionStatusOnline,
		LastHeartbeatAt: now.Add(-30 * time.Second),
	}
	require.NoError(t, db.Create(user).Error)
	require.NoError(t, db.Create(existingSession).Error)

	result, err := service.FinalizeAccountLogin(AccountLoginFinalizeInput{
		App:        app,
		User:       user,
		DeviceID:   "device-reuse",
		DeviceInfo: "Windows 11",
		IP:         "127.0.0.30",
		UserAgent:  "HexLM-New",
		Now:        now,
	})

	require.NoError(t, err)
	require.Equal(t, existingSession.SessionToken, result.SessionToken)
	require.Equal(t, existingSession.SessionID, result.Session.SessionID)
	require.Equal(t, now, result.Session.LastHeartbeatAt)
	require.Equal(t, "127.0.0.30", result.Session.IP)

	var sessionCount int64
	require.NoError(t, db.Model(&models.Session{}).
		Where("app_id = ? AND user_id = ?", app.AppID, user.UserID).
		Count(&sessionCount).Error)
	require.Equal(t, int64(1), sessionCount)

	var storedSession models.Session
	require.NoError(t, db.Where("session_id = ?", existingSession.SessionID).First(&storedSession).Error)
	require.Equal(t, models.SessionStatusOnline, storedSession.Status)
	require.Equal(t, "token-account-login-reuse", storedSession.SessionToken)
}

func TestClientAuthServicePrepareCardLoginRejectsInvalidCards(t *testing.T) {
	db := setupClientAuthServiceTestDB(t)
	service := NewClientAuthService(db)
	appID := "app-card-invalid"

	_, err := service.PrepareCardLogin(PrepareCardLoginInput{AppID: appID, CardCode: "missing-card"})
	require.EqualError(t, err, "卡密不存在")

	rechargeCard := models.Card{
		CardID:    "card-invalid-recharge",
		AppID:     appID,
		Code:      "RECHARGE001",
		Type:      "points_100",
		UsageType: models.CardUsageRecharge,
		Status:    models.CardStatusUnused,
	}
	require.NoError(t, db.Create(&rechargeCard).Error)
	_, err = service.PrepareCardLogin(PrepareCardLoginInput{AppID: appID, CardCode: rechargeCard.Code})
	require.EqualError(t, err, "此卡密不支持登录")

	shortCodeCard := models.Card{
		CardID:    "card-invalid-short-code",
		AppID:     appID,
		Code:      "A-1",
		Type:      "week",
		UsageType: models.CardUsageLogin,
		Status:    models.CardStatusUnused,
	}
	require.NoError(t, db.Create(&shortCodeCard).Error)
	_, err = service.PrepareCardLogin(PrepareCardLoginInput{AppID: appID, CardCode: shortCodeCard.Code})
	require.EqualError(t, err, "卡密格式无效")

	expiredAt := time.Now().Add(-time.Hour)
	tests := []struct {
		name       string
		card       models.Card
		wantErrMsg string
	}{
		{
			name: "expired status",
			card: models.Card{
				CardID:    "card-invalid-expired-status",
				AppID:     appID,
				Code:      "EXPIRED001",
				Type:      "week",
				UsageType: models.CardUsageLogin,
				Status:    models.CardStatusExpired,
			},
			wantErrMsg: "卡密已过期",
		},
		{
			name: "expired at",
			card: models.Card{
				CardID:    "card-invalid-expired-at",
				AppID:     appID,
				Code:      "EXPIRED002",
				Type:      "week",
				UsageType: models.CardUsageLogin,
				Status:    models.CardStatusUnused,
				ExpiresAt: &expiredAt,
			},
			wantErrMsg: "卡密已过期",
		},
		{
			name: "disabled",
			card: models.Card{
				CardID:    "card-invalid-disabled",
				AppID:     appID,
				Code:      "DISABLED001",
				Type:      "week",
				UsageType: models.CardUsageLogin,
				Status:    models.CardStatusDisabled,
			},
			wantErrMsg: "卡密已被禁用",
		},
		{
			name: "recharged",
			card: models.Card{
				CardID:    "card-invalid-recharged",
				AppID:     appID,
				Code:      "RECHARGED01",
				Type:      "week",
				UsageType: models.CardUsageLogin,
				Status:    models.CardStatusRecharged,
			},
			wantErrMsg: "充值卡不可用于登录",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			require.NoError(t, db.Create(&tt.card).Error)
			_, err := service.PrepareCardLogin(PrepareCardLoginInput{AppID: appID, CardCode: tt.card.Code})
			require.EqualError(t, err, tt.wantErrMsg)
		})
	}
}

func TestClientAuthServiceCardLoginBoundCardSecondLogin(t *testing.T) {
	db := setupClientAuthServiceTestDB(t)
	service := NewClientAuthService(db)
	now := time.Date(2026, 5, 6, 13, 0, 0, 0, time.UTC)
	userID := "user-card-bound"
	user := models.LicenseUser{
		UserID:        userID,
		AppID:         "app-card-bound",
		Username:      "bound_user",
		Status:        models.UserStatusActive,
		BalanceTime:   100,
		BalancePoints: 10,
		LoginCount:    2,
	}
	card := models.Card{
		CardID:      "card-bound-login",
		AppID:       user.AppID,
		Code:        "BOUNDLOGIN01",
		Type:        "week",
		UsageType:   models.CardUsageLogin,
		Status:      models.CardStatusBound,
		TimeValue:   60,
		PointsValue: 5,
		UsedBy:      &userID,
	}
	require.NoError(t, db.Create(&user).Error)
	require.NoError(t, db.Create(&card).Error)

	result, err := service.PrepareCardLogin(PrepareCardLoginInput{
		AppID:    user.AppID,
		CardCode: card.Code,
		DeviceID: "device-bound",
	})
	require.NoError(t, err)
	require.True(t, result.IsCardUsedLogin)
	require.False(t, result.IsNewUser)
	require.Equal(t, user.UserID, result.User.UserID)

	require.NoError(t, service.CompleteCardLoginPreSession(CompleteCardLoginPreSessionInput{
		App:             &models.App{AppID: user.AppID, BindDevice: false},
		Card:            result.Card,
		User:            result.User,
		DeviceID:        "device-bound",
		IP:              "127.0.0.11",
		IsNewUser:       result.IsNewUser,
		IsCardUsedLogin: result.IsCardUsedLogin,
		Now:             now,
	}))

	var storedUser models.LicenseUser
	require.NoError(t, db.Where("user_id = ?", user.UserID).First(&storedUser).Error)
	require.Equal(t, 100, storedUser.BalanceTime)
	require.Equal(t, 10, storedUser.BalancePoints)
	require.Equal(t, 3, storedUser.LoginCount)
	require.Equal(t, "device-bound", storedUser.DeviceID)
	require.NotNil(t, storedUser.LastLoginAt)
	require.True(t, storedUser.LastLoginAt.Equal(now))
	require.Equal(t, "127.0.0.11", storedUser.LastLoginIP)
}

func TestClientAuthServiceCardLoginCreatesNewUserAndBindsCard(t *testing.T) {
	db := setupClientAuthServiceTestDB(t)
	service := NewClientAuthService(db)
	now := time.Date(2026, 5, 6, 14, 0, 0, 0, time.UTC)
	card := models.Card{
		CardID:      "card-new-user",
		AppID:       "app-card-new-user",
		Code:        "NEWUSER001",
		Type:        "week",
		UsageType:   models.CardUsageLogin,
		Status:      models.CardStatusUnused,
		TimeValue:   90,
		PointsValue: 7,
	}
	require.NoError(t, db.Create(&card).Error)

	result, err := service.PrepareCardLogin(PrepareCardLoginInput{
		AppID:    card.AppID,
		CardCode: card.Code,
		DeviceID: "device-new-card-user",
	})
	require.NoError(t, err)
	require.True(t, result.IsNewUser)
	require.False(t, result.IsCardUsedLogin)
	require.Equal(t, cardLoginUsername(card.Code), result.User.Username)
	require.Equal(t, 90, result.User.BalanceTime)
	require.Equal(t, 7, result.User.BalancePoints)

	require.NoError(t, service.CompleteCardLoginPreSession(CompleteCardLoginPreSessionInput{
		App:             &models.App{AppID: card.AppID, BindDevice: true},
		Card:            result.Card,
		User:            result.User,
		DeviceID:        "device-new-card-user",
		IP:              "127.0.0.12",
		IsNewUser:       result.IsNewUser,
		IsCardUsedLogin: result.IsCardUsedLogin,
		Now:             now,
	}))

	var storedCard models.Card
	require.NoError(t, db.Where("card_id = ?", card.CardID).First(&storedCard).Error)
	require.Equal(t, models.CardStatusBound, storedCard.Status)
	require.NotNil(t, storedCard.UsedBy)
	require.Equal(t, result.User.UserID, *storedCard.UsedBy)
	require.NotNil(t, storedCard.UsedAt)
	require.True(t, storedCard.UsedAt.Equal(now))

	var storedUser models.LicenseUser
	require.NoError(t, db.Where("user_id = ?", result.User.UserID).First(&storedUser).Error)
	require.Equal(t, "device-new-card-user", storedUser.DeviceID)
	require.Equal(t, 1, storedUser.LoginCount)
	require.Equal(t, "127.0.0.12", storedUser.LastLoginIP)
}

func TestClientAuthServiceCardLoginGrantsPermanentTimeEntitlement(t *testing.T) {
	db := setupClientAuthServiceTestDB(t)
	service := NewClientAuthService(db)
	card := models.Card{CardID: "card-permanent-user", AppID: "app-card-permanent", Code: "PERMANENT001", Type: models.ProductTypeTime, UsageType: models.CardUsageLogin, Status: models.CardStatusUnused, IsPermanent: true}
	require.NoError(t, db.Create(&card).Error)

	prepared, err := service.PrepareCardLogin(PrepareCardLoginInput{AppID: card.AppID, CardCode: card.Code, DeviceID: "device-permanent"})
	require.NoError(t, err)
	require.True(t, prepared.IsNewUser)
	require.True(t, prepared.User.IsPermanent)

	require.NoError(t, service.CompleteCardLoginPreSession(CompleteCardLoginPreSessionInput{App: &models.App{AppID: card.AppID}, Card: prepared.Card, User: prepared.User, DeviceID: "device-permanent", IsNewUser: true}))
	var storedUser models.LicenseUser
	require.NoError(t, db.Where("user_id = ?", prepared.User.UserID).First(&storedUser).Error)
	require.True(t, storedUser.IsPermanent)
}

func TestClientAuthServiceCardLoginGrantsUnlimitedPointsEntitlement(t *testing.T) {
	db := setupClientAuthServiceTestDB(t)
	service := NewClientAuthService(db)
	card := models.Card{CardID: "card-unlimited-user", AppID: "app-card-unlimited", Code: "UNLIMITED001", Type: models.ProductTypePoints, UsageType: models.CardUsageLogin, Status: models.CardStatusUnused, IsUnlimitedPoints: true}
	require.NoError(t, db.Create(&card).Error)

	prepared, err := service.PrepareCardLogin(PrepareCardLoginInput{AppID: card.AppID, CardCode: card.Code, DeviceID: "device-unlimited"})
	require.NoError(t, err)
	require.True(t, prepared.IsNewUser)
	require.True(t, prepared.User.IsUnlimitedPoints)

	require.NoError(t, service.CompleteCardLoginPreSession(CompleteCardLoginPreSessionInput{App: &models.App{AppID: card.AppID}, Card: prepared.Card, User: prepared.User, DeviceID: "device-unlimited", IsNewUser: true}))
	var storedUser models.LicenseUser
	require.NoError(t, db.Where("user_id = ?", prepared.User.UserID).First(&storedUser).Error)
	require.True(t, storedUser.IsUnlimitedPoints)
	require.Zero(t, storedUser.BalancePoints)
}

func TestClientAuthServiceCardLoginRechargesExistingUserAndBindsCard(t *testing.T) {
	db := setupClientAuthServiceTestDB(t)
	service := NewClientAuthService(db)
	useClientQueryMemoryCache(t)
	now := time.Date(2026, 5, 6, 15, 0, 0, 0, time.UTC)
	card := models.Card{
		CardID:      "card-existing-user",
		AppID:       "app-card-existing-user",
		Code:        "EXISTING01",
		Type:        "month",
		UsageType:   models.CardUsageLogin,
		Status:      models.CardStatusUnused,
		TimeValue:   120,
		PointsValue: 9,
	}
	user := models.LicenseUser{
		UserID:        "user-card-existing",
		AppID:         card.AppID,
		Username:      cardLoginUsername(card.Code),
		Status:        models.UserStatusExpired,
		BalanceTime:   10,
		BalancePoints: 1,
		LoginCount:    4,
	}
	require.NoError(t, db.Create(&card).Error)
	require.NoError(t, db.Create(&user).Error)
	accountCacheKey := "account:app-card-existing-user:" + user.Username
	seedClientQueryCache(t, accountCacheKey, user)
	seedClientQueryCache(t, "card:app-card-existing-user:EXISTING01", card)

	result, err := service.PrepareCardLogin(PrepareCardLoginInput{
		AppID:    card.AppID,
		CardCode: card.Code,
		DeviceID: "device-existing-card-user",
	})
	require.NoError(t, err)
	require.False(t, result.IsNewUser)
	require.False(t, result.IsCardUsedLogin)
	require.Equal(t, user.UserID, result.User.UserID)

	require.NoError(t, service.CompleteCardLoginPreSession(CompleteCardLoginPreSessionInput{
		App:             &models.App{AppID: card.AppID, UserID: "owner-card-existing", BindDevice: true},
		Card:            result.Card,
		User:            result.User,
		DeviceID:        "device-existing-card-user",
		IP:              "127.0.0.13",
		IsNewUser:       result.IsNewUser,
		IsCardUsedLogin: result.IsCardUsedLogin,
		Now:             now,
	}))
	requireClientQueryCacheMissing(t, accountCacheKey)
	requireClientQueryCacheMissing(t, "card:app-card-existing-user:EXISTING01")

	var storedUser models.LicenseUser
	require.NoError(t, db.Where("user_id = ?", user.UserID).First(&storedUser).Error)
	require.Equal(t, models.UserStatusActive, storedUser.Status)
	require.Equal(t, 130, storedUser.BalanceTime)
	require.Equal(t, 10, storedUser.BalancePoints)
	require.Equal(t, 5, storedUser.LoginCount)
	require.Equal(t, "device-existing-card-user", storedUser.DeviceID)

	var storedCard models.Card
	require.NoError(t, db.Where("card_id = ?", card.CardID).First(&storedCard).Error)
	require.Equal(t, models.CardStatusBound, storedCard.Status)
	require.NotNil(t, storedCard.UsedBy)
	require.Equal(t, user.UserID, *storedCard.UsedBy)

	var balanceLogs []models.BalanceLog
	require.NoError(t, db.Where("app_id = ? AND license_user_id = ?", card.AppID, user.UserID).Find(&balanceLogs).Error)
	require.Len(t, balanceLogs, 1)
	require.Equal(t, models.BalanceLogTypeRecharge, balanceLogs[0].Type)
	require.Equal(t, card.CardID, balanceLogs[0].RelatedID)
	require.Equal(t, "card", balanceLogs[0].RelatedType)
	require.Equal(t, 120, balanceLogs[0].TimeChange)
	require.Equal(t, 9, balanceLogs[0].PointsChange)
	require.Equal(t, 10, balanceLogs[0].BeforeTime)
	require.Equal(t, 1, balanceLogs[0].BeforePoints)
	require.Equal(t, 130, balanceLogs[0].AfterTime)
	require.Equal(t, 10, balanceLogs[0].AfterPoints)
	require.Equal(t, "owner-card-existing", balanceLogs[0].UserID)
}

func TestClientAuthServiceCardLoginRollsBackWhenBalanceLedgerWriteFails(t *testing.T) {
	db := setupClientAuthServiceTestDB(t)
	service := NewClientAuthService(db)
	now := time.Date(2026, 5, 6, 15, 0, 0, 0, time.UTC)
	card := models.Card{
		CardID:      "card-login-ledger-rollback",
		AppID:       "app-login-ledger-rollback",
		Code:        "LOGIN-LEDGER-ROLLBACK",
		Type:        "month",
		UsageType:   models.CardUsageLogin,
		Status:      models.CardStatusUnused,
		TimeValue:   120,
		PointsValue: 9,
	}
	user := models.LicenseUser{
		UserID:        "user-login-ledger-rollback",
		AppID:         card.AppID,
		Username:      cardLoginUsername(card.Code),
		Status:        models.UserStatusExpired,
		BalanceTime:   10,
		BalancePoints: 1,
	}
	require.NoError(t, db.Create(&card).Error)
	require.NoError(t, db.Create(&user).Error)
	require.NoError(t, db.Exec(`CREATE TRIGGER fail_login_balance_log BEFORE INSERT ON balance_logs WHEN NEW.related_id = 'card-login-ledger-rollback' BEGIN SELECT RAISE(ABORT, 'forced balance ledger failure'); END`).Error)

	result, err := service.PrepareCardLogin(PrepareCardLoginInput{
		AppID:    card.AppID,
		CardCode: card.Code,
		DeviceID: "device-login-ledger-rollback",
	})
	require.NoError(t, err)
	require.False(t, result.IsNewUser)

	err = service.CompleteCardLoginPreSession(CompleteCardLoginPreSessionInput{
		App:             &models.App{AppID: card.AppID},
		Card:            result.Card,
		User:            result.User,
		DeviceID:        "device-login-ledger-rollback",
		IsNewUser:       result.IsNewUser,
		IsCardUsedLogin: result.IsCardUsedLogin,
		Now:             now,
	})
	require.Error(t, err)

	var storedUser models.LicenseUser
	require.NoError(t, db.Where("user_id = ?", user.UserID).First(&storedUser).Error)
	require.Equal(t, models.UserStatusExpired, storedUser.Status)
	require.Equal(t, 10, storedUser.BalanceTime)
	require.Equal(t, 1, storedUser.BalancePoints)

	var storedCard models.Card
	require.NoError(t, db.Where("card_id = ?", card.CardID).First(&storedCard).Error)
	require.Equal(t, models.CardStatusUnused, storedCard.Status)
	require.Nil(t, storedCard.UsedBy)

	var balanceLogCount int64
	require.NoError(t, db.Model(&models.BalanceLog{}).Where("related_id = ?", card.CardID).Count(&balanceLogCount).Error)
	require.Zero(t, balanceLogCount)
}

func TestClientAuthServiceCreateCardLoginSessionCreatesSessionAndKicksSinglePointSessions(t *testing.T) {
	db := setupClientAuthServiceTestDB(t)
	service := NewClientAuthService(db)
	now := time.Date(2026, 5, 6, 16, 0, 0, 0, time.UTC)
	app := &models.App{
		AppID:              "app-card-session-single",
		AllowMultiInstance: false,
		AllowMultiDevice:   false,
	}
	user := &models.LicenseUser{
		UserID:   "user-card-session-single",
		AppID:    app.AppID,
		Username: "card_session_single",
		Status:   models.UserStatusActive,
	}
	oldSameDevice := models.Session{
		SessionID:       "session-card-same-device",
		AppID:           app.AppID,
		UserID:          user.UserID,
		SessionToken:    "token-card-same-device",
		Status:          models.SessionStatusOnline,
		DeviceID:        "device-new",
		LastHeartbeatAt: now.Add(-3 * time.Minute),
	}
	oldOtherDevice := models.Session{
		SessionID:       "session-card-other-device",
		AppID:           app.AppID,
		UserID:          user.UserID,
		SessionToken:    "token-card-other-device",
		Status:          models.SessionStatusOnline,
		DeviceID:        "device-old",
		LastHeartbeatAt: now.Add(-2 * time.Minute),
	}
	require.NoError(t, db.Create(user).Error)
	require.NoError(t, db.Create(&oldSameDevice).Error)
	require.NoError(t, db.Create(&oldOtherDevice).Error)

	result, err := service.CreateCardLoginSession(CreateCardLoginSessionInput{
		App:        app,
		User:       user,
		DeviceID:   "device-new",
		DeviceInfo: "Windows 11",
		IP:         "127.0.0.14",
		UserAgent:  "HexLM-Card-Session",
		Now:        now,
	})
	require.NoError(t, err)
	require.NotNil(t, result.Session)
	require.Len(t, result.SessionToken, 64)
	require.Equal(t, result.SessionToken, result.Session.SessionToken)
	require.NotEmpty(t, result.Session.SessionID)
	require.Equal(t, app.AppID, result.Session.AppID)
	require.Equal(t, user.UserID, result.Session.UserID)
	require.Equal(t, models.SessionStatusOnline, result.Session.Status)
	require.Equal(t, "device-new", result.Session.DeviceID)
	require.Equal(t, "Windows 11", result.Session.DeviceInfo)
	require.Equal(t, "127.0.0.14", result.Session.IP)
	require.Equal(t, "HexLM-Card-Session", result.Session.UserAgent)
	require.True(t, result.Session.LastHeartbeatAt.Equal(now))

	var storedOldSame models.Session
	require.NoError(t, db.Where("session_id = ?", oldSameDevice.SessionID).First(&storedOldSame).Error)
	require.Equal(t, models.SessionStatusOffline, storedOldSame.Status)

	var storedOldOther models.Session
	require.NoError(t, db.Where("session_id = ?", oldOtherDevice.SessionID).First(&storedOldOther).Error)
	require.Equal(t, models.SessionStatusOffline, storedOldOther.Status)
}

func TestClientAuthServiceCreateCardLoginSessionLimitsMultiInstance(t *testing.T) {
	db := setupClientAuthServiceTestDB(t)
	service := NewClientAuthService(db)
	now := time.Date(2026, 5, 6, 17, 0, 0, 0, time.UTC)
	app := &models.App{
		AppID:              "app-card-session-instance",
		AllowMultiInstance: true,
		MaxInstances:       2,
	}
	user := &models.LicenseUser{
		UserID:   "user-card-session-instance",
		AppID:    app.AppID,
		Username: "card_session_instance",
		Status:   models.UserStatusActive,
	}
	oldest := models.Session{
		SessionID:       "session-card-instance-oldest",
		AppID:           app.AppID,
		UserID:          user.UserID,
		SessionToken:    "token-card-instance-oldest",
		Status:          models.SessionStatusOnline,
		DeviceID:        "device-a",
		LastHeartbeatAt: now.Add(-3 * time.Minute),
	}
	newer := models.Session{
		SessionID:       "session-card-instance-newer",
		AppID:           app.AppID,
		UserID:          user.UserID,
		SessionToken:    "token-card-instance-newer",
		Status:          models.SessionStatusOnline,
		DeviceID:        "device-b",
		LastHeartbeatAt: now.Add(-2 * time.Minute),
	}
	require.NoError(t, db.Create(user).Error)
	require.NoError(t, db.Create(&oldest).Error)
	require.NoError(t, db.Create(&newer).Error)

	_, err := service.CreateCardLoginSession(CreateCardLoginSessionInput{
		App:      app,
		User:     user,
		DeviceID: "device-c",
		Now:      now,
	})
	require.NoError(t, err)

	var storedOldest models.Session
	require.NoError(t, db.Where("session_id = ?", oldest.SessionID).First(&storedOldest).Error)
	require.Equal(t, models.SessionStatusOffline, storedOldest.Status)

	var storedNewer models.Session
	require.NoError(t, db.Where("session_id = ?", newer.SessionID).First(&storedNewer).Error)
	require.Equal(t, models.SessionStatusOnline, storedNewer.Status)

	var onlineCount int64
	require.NoError(t, db.Model(&models.Session{}).
		Where("app_id = ? AND user_id = ? AND status = ?", app.AppID, user.UserID, models.SessionStatusOnline).
		Count(&onlineCount).Error)
	require.Equal(t, int64(2), onlineCount)
}

func TestClientAuthServiceCreateCardLoginSessionLimitsMultiDevice(t *testing.T) {
	db := setupClientAuthServiceTestDB(t)
	service := NewClientAuthService(db)
	now := time.Date(2026, 5, 6, 18, 0, 0, 0, time.UTC)
	app := &models.App{
		AppID:            "app-card-session-device",
		AllowMultiDevice: true,
		MaxDevices:       2,
	}
	user := &models.LicenseUser{
		UserID:   "user-card-session-device",
		AppID:    app.AppID,
		Username: "card_session_device",
		Status:   models.UserStatusActive,
	}
	oldestDevice := models.Session{
		SessionID:       "session-card-device-oldest",
		AppID:           app.AppID,
		UserID:          user.UserID,
		SessionToken:    "token-card-device-oldest",
		Status:          models.SessionStatusOnline,
		DeviceID:        "device-a",
		LastHeartbeatAt: now.Add(-3 * time.Minute),
	}
	newerDevice := models.Session{
		SessionID:       "session-card-device-newer",
		AppID:           app.AppID,
		UserID:          user.UserID,
		SessionToken:    "token-card-device-newer",
		Status:          models.SessionStatusOnline,
		DeviceID:        "device-b",
		LastHeartbeatAt: now.Add(-2 * time.Minute),
	}
	require.NoError(t, db.Create(user).Error)
	require.NoError(t, db.Create(&oldestDevice).Error)
	require.NoError(t, db.Create(&newerDevice).Error)

	_, err := service.CreateCardLoginSession(CreateCardLoginSessionInput{
		App:      app,
		User:     user,
		DeviceID: "device-c",
		Now:      now,
	})
	require.NoError(t, err)

	var storedOldestDevice models.Session
	require.NoError(t, db.Where("session_id = ?", oldestDevice.SessionID).First(&storedOldestDevice).Error)
	require.Equal(t, models.SessionStatusOffline, storedOldestDevice.Status)

	var storedNewerDevice models.Session
	require.NoError(t, db.Where("session_id = ?", newerDevice.SessionID).First(&storedNewerDevice).Error)
	require.Equal(t, models.SessionStatusOnline, storedNewerDevice.Status)

	var onlineCount int64
	require.NoError(t, db.Model(&models.Session{}).
		Where("app_id = ? AND user_id = ? AND status = ?", app.AppID, user.UserID, models.SessionStatusOnline).
		Count(&onlineCount).Error)
	require.Equal(t, int64(2), onlineCount)
}

func TestSEC016CreateCardLoginSessionRollsBackPolicyWhenSessionCreationFails(t *testing.T) {
	db := setupClientAuthServiceTestDB(t)
	oldCache := core.Cache
	cache := &recordingCache{}
	core.Cache = cache
	t.Cleanup(func() { core.Cache = oldCache })
	service := NewClientAuthService(db)
	now := time.Date(2026, 7, 20, 6, 30, 0, 0, time.UTC)
	app := &models.App{AppID: "app-sec016-card-rollback", AllowMultiInstance: false, AllowMultiDevice: false}
	user := &models.LicenseUser{UserID: "user-sec016-card-rollback", AppID: app.AppID, Username: "sec016_card_rollback", Status: models.UserStatusActive}
	oldSession := &models.Session{
		SessionID:       "session-sec016-card-rollback-old",
		AppID:           app.AppID,
		UserID:          user.UserID,
		SessionToken:    "token-sec016-card-rollback-old",
		Status:          models.SessionStatusOnline,
		DeviceID:        "device-old",
		LastHeartbeatAt: now.Add(-time.Minute),
	}
	require.NoError(t, db.Create(user).Error)
	require.NoError(t, db.Create(oldSession).Error)

	createErr := errors.New("injected card session create failure")
	callbackName := "test:sec016-card-session-create-failure"
	require.NoError(t, db.Callback().Create().Before("gorm:create").Register(callbackName, func(tx *gorm.DB) {
		if _, ok := tx.Statement.Model.(*models.Session); ok {
			_ = tx.AddError(createErr)
		}
	}))
	t.Cleanup(func() {
		require.NoError(t, db.Callback().Create().Remove(callbackName))
	})

	result, err := service.CreateCardLoginSession(CreateCardLoginSessionInput{
		App:      app,
		User:     user,
		DeviceID: "device-new",
		Now:      now,
	})
	require.ErrorIs(t, err, createErr)
	require.Nil(t, result)

	var storedOldSession models.Session
	require.NoError(t, db.Where("session_id = ?", oldSession.SessionID).First(&storedOldSession).Error)
	require.Equal(t, models.SessionStatusOnline, storedOldSession.Status)

	var sessionCount int64
	require.NoError(t, db.Model(&models.Session{}).Where("app_id = ? AND user_id = ?", app.AppID, user.UserID).Count(&sessionCount).Error)
	require.Equal(t, int64(1), sessionCount)
	require.Empty(t, cache.deleted)
}

func TestSEC016LockedSessionUserReloadUsesDialectAppropriateSQL(t *testing.T) {
	openMySQL := func(t *testing.T, capture *sec016SQLCaptureLogger) *gorm.DB {
		t.Helper()
		db, err := gorm.Open(mysql.New(mysql.Config{
			DSN:                       "root:password@tcp(127.0.0.1:1)/hexlm",
			SkipInitializeWithVersion: true,
		}), &gorm.Config{DryRun: true, DisableAutomaticPing: true, SkipDefaultTransaction: true, Logger: capture})
		require.NoError(t, err)
		return db
	}
	openPostgres := func(t *testing.T, capture *sec016SQLCaptureLogger) *gorm.DB {
		t.Helper()
		sqlDB, err := sql.Open("pgx", "host=127.0.0.1 port=1 user=postgres password=password dbname=hexlm sslmode=disable")
		require.NoError(t, err)
		t.Cleanup(func() { require.NoError(t, sqlDB.Close()) })
		db, err := gorm.Open(postgres.New(postgres.Config{
			Conn:                 sqlDB,
			PreferSimpleProtocol: true,
		}), &gorm.Config{DryRun: true, DisableAutomaticPing: true, SkipDefaultTransaction: true, Logger: capture})
		require.NoError(t, err)
		return db
	}

	for _, test := range []struct {
		name string
		open func(*testing.T, *sec016SQLCaptureLogger) *gorm.DB
	}{
		{name: "mysql", open: openMySQL},
		{name: "postgres", open: openPostgres},
	} {
		t.Run(test.name, func(t *testing.T) {
			capture := &sec016SQLCaptureLogger{Interface: logger.Default}
			db := test.open(t, capture)
			err := NewClientAuthService(db).lockLoginSessionUser(db, "app-sec016-lock", "user-sec016-lock", &models.LicenseUser{})
			require.NoError(t, err)
			require.Contains(t, strings.ToUpper(capture.sql), "FOR UPDATE")
		})
	}

	t.Run("sqlite", func(t *testing.T) {
		capture := &sec016SQLCaptureLogger{Interface: logger.Default}
		db := setupClientAuthServiceTestDB(t).Session(&gorm.Session{Logger: capture})
		user := &models.LicenseUser{UserID: "user-sec016-lock", AppID: "app-sec016-lock", Username: "sec016_lock", Status: models.UserStatusActive}
		require.NoError(t, db.Create(user).Error)

		lockedUser := models.LicenseUser{}
		err := NewClientAuthService(db).lockLoginSessionUser(db, user.AppID, user.UserID, &lockedUser)
		require.NoError(t, err)
		require.Equal(t, user.Status, lockedUser.Status)
		require.NotContains(t, strings.ToUpper(capture.sql), "FOR UPDATE")
		require.Contains(t, strings.ToUpper(capture.sql), "SELECT")
	})
}

func TestSEC016MySQLConcurrentAccountLoginRespectsInstanceLimit(t *testing.T) {
	dbs := setupSEC016MySQLTestDBs(t)
	oldConfig := config.ConfigData
	config.ConfigData = config.DefaultConfig()
	config.ConfigData.Database.Type = "mysql"
	t.Cleanup(func() { config.ConfigData = oldConfig })

	app, user := setupSEC016MySQLLoginState(t, dbs.first, "account-instance")
	installSEC016MySQLSessionInsertDelay(t, dbs.first)
	installSEC016MySQLUnlockedPolicyBarrier(t, dbs)
	firstService := NewClientAuthService(dbs.first)
	secondService := NewClientAuthService(dbs.second)
	firstUser := *user
	secondUser := *user
	now := time.Date(2026, 7, 20, 6, 31, 0, 0, time.UTC)

	runSEC016ConcurrentLoginCalls(t,
		func() error {
			_, err := firstService.FinalizeAccountLogin(AccountLoginFinalizeInput{App: app, User: &firstUser, DeviceID: "device-b", IP: "127.0.0.1", Now: now})
			return err
		},
		func() error {
			_, err := secondService.FinalizeAccountLogin(AccountLoginFinalizeInput{App: app, User: &secondUser, DeviceID: "device-c", IP: "127.0.0.2", Now: now})
			return err
		},
	)

	var onlineCount int64
	require.NoError(t, dbs.first.Model(&models.Session{}).Where("app_id = ? AND user_id = ? AND status = ?", app.AppID, user.UserID, models.SessionStatusOnline).Count(&onlineCount).Error)
	require.Equal(t, int64(2), onlineCount)
}

func TestSEC016MySQLConcurrentCardLoginRespectsInstanceLimit(t *testing.T) {
	dbs := setupSEC016MySQLTestDBs(t)
	oldConfig := config.ConfigData
	config.ConfigData = config.DefaultConfig()
	config.ConfigData.Database.Type = "mysql"
	t.Cleanup(func() { config.ConfigData = oldConfig })

	app, user := setupSEC016MySQLLoginState(t, dbs.first, "card-instance")
	installSEC016MySQLSessionInsertDelay(t, dbs.first)
	installSEC016MySQLUnlockedPolicyBarrier(t, dbs)
	firstService := NewClientAuthService(dbs.first)
	secondService := NewClientAuthService(dbs.second)
	now := time.Date(2026, 7, 20, 6, 32, 0, 0, time.UTC)

	runSEC016ConcurrentLoginCalls(t,
		func() error {
			_, err := firstService.CreateCardLoginSession(CreateCardLoginSessionInput{App: app, User: user, DeviceID: "device-b", Now: now})
			return err
		},
		func() error {
			_, err := secondService.CreateCardLoginSession(CreateCardLoginSessionInput{App: app, User: user, DeviceID: "device-c", Now: now})
			return err
		},
	)

	var onlineCount int64
	require.NoError(t, dbs.first.Model(&models.Session{}).Where("app_id = ? AND user_id = ? AND status = ?", app.AppID, user.UserID, models.SessionStatusOnline).Count(&onlineCount).Error)
	require.Equal(t, int64(2), onlineCount)
}

func TestSEC016MySQLConcurrentAccountLoginRespectsDeviceLimit(t *testing.T) {
	dbs := setupSEC016MySQLTestDBs(t)
	oldConfig := config.ConfigData
	config.ConfigData = config.DefaultConfig()
	config.ConfigData.Database.Type = "mysql"
	t.Cleanup(func() { config.ConfigData = oldConfig })

	app, user := setupSEC016MySQLLoginState(t, dbs.first, "account-device")
	app.MaxInstances = 10
	installSEC016MySQLSessionInsertDelay(t, dbs.first)
	installSEC016MySQLUnlockedPolicyBarrier(t, dbs)
	firstService := NewClientAuthService(dbs.first)
	secondService := NewClientAuthService(dbs.second)
	firstUser := *user
	secondUser := *user
	now := time.Date(2026, 7, 20, 6, 33, 0, 0, time.UTC)

	runSEC016ConcurrentLoginCalls(t,
		func() error {
			_, err := firstService.FinalizeAccountLogin(AccountLoginFinalizeInput{App: app, User: &firstUser, DeviceID: "device-b", IP: "127.0.0.1", Now: now})
			return err
		},
		func() error {
			_, err := secondService.FinalizeAccountLogin(AccountLoginFinalizeInput{App: app, User: &secondUser, DeviceID: "device-c", IP: "127.0.0.2", Now: now})
			return err
		},
	)

	var onlineDeviceCount int64
	require.NoError(t, dbs.first.Model(&models.Session{}).Where("app_id = ? AND user_id = ? AND status = ? AND device_id != ?", app.AppID, user.UserID, models.SessionStatusOnline, "").Distinct("device_id").Count(&onlineDeviceCount).Error)
	require.Equal(t, int64(2), onlineDeviceCount)
}

func TestSEC016MySQLLoginAndSingleSessionSettlementCompleteWithoutDeadlock(t *testing.T) {
	runSEC016MySQLLoginAndSettlementDeadlockRegression(t, "single-settlement", func(service *UsageSettlementService, app *models.App, session *models.Session, user *models.LicenseUser, now time.Time) error {
		_, err := service.SettleTimeUsage(app, session, user, now)
		return err
	})
}

func TestSEC016MySQLLoginAndGroupSettlementCompleteWithoutDeadlock(t *testing.T) {
	runSEC016MySQLLoginAndSettlementDeadlockRegression(t, "group-settlement", func(service *UsageSettlementService, app *models.App, session *models.Session, user *models.LicenseUser, now time.Time) error {
		_, err := service.SettleTimeUsageGroupWithTrigger(app, []*models.Session{session}, user, now, "sec016_deadlock_regression")
		return err
	})
}

func runSEC016MySQLLoginAndSettlementDeadlockRegression(t *testing.T, suffix string, settle func(*UsageSettlementService, *models.App, *models.Session, *models.LicenseUser, time.Time) error) {
	t.Helper()

	dbs := setupSEC016MySQLTestDBs(t)
	require.NoError(t, dbs.first.AutoMigrate(&models.BalanceLog{}))
	oldConfig := config.ConfigData
	config.ConfigData = config.DefaultConfig()
	config.ConfigData.Database.Type = "mysql"
	t.Cleanup(func() { config.ConfigData = oldConfig })

	now := time.Date(2026, 7, 20, 6, 34, 0, 0, time.UTC)
	app, user := setupSEC016MySQLLoginState(t, dbs.first, suffix)
	app.BillingMode = "time"
	app.MaxInstances = 1
	user.BalanceTime = 60
	require.NoError(t, dbs.first.Model(&models.LicenseUser{}).Where("user_id = ?", user.UserID).Update("balance_time", user.BalanceTime).Error)
	require.NoError(t, dbs.first.Model(&models.Session{}).Where("user_id = ?", user.UserID).Updates(map[string]interface{}{
		"last_heartbeat_at": now,
		"last_settled_at":   now.Add(-2 * time.Minute),
	}).Error)
	var settlementSession models.Session
	require.NoError(t, dbs.first.Where("app_id = ? AND user_id = ?", app.AppID, user.UserID).First(&settlementSession).Error)

	loginUserLocked := make(chan struct{})
	settlementUserLockAttempted := make(chan struct{}, 1)
	settlementSessionLocked := make(chan struct{}, 1)
	releaseLogin := make(chan struct{})
	var releaseLoginOnce sync.Once
	release := func() { releaseLoginOnce.Do(func() { close(releaseLogin) }) }
	t.Cleanup(release)

	loginCallbackName := "test:sec016-login-user-lock-" + suffix
	var pauseLogin sync.Once
	require.NoError(t, dbs.first.Callback().Query().After("gorm:query").Register(loginCallbackName, func(tx *gorm.DB) {
		if tx.Statement.Table != "license_users" {
			return
		}
		if _, locked := tx.Statement.Clauses["FOR"]; !locked {
			return
		}
		pauseLogin.Do(func() {
			close(loginUserLocked)
			<-releaseLogin
		})
	}))
	t.Cleanup(func() { require.NoError(t, dbs.first.Callback().Query().Remove(loginCallbackName)) })

	settlementQueryCallbackName := "test:sec016-settlement-user-lock-" + suffix
	require.NoError(t, dbs.second.Callback().Query().Before("gorm:query").Register(settlementQueryCallbackName, func(tx *gorm.DB) {
		if tx.Statement.Table != "license_users" {
			return
		}
		if _, locked := tx.Statement.Clauses["FOR"]; locked {
			select {
			case settlementUserLockAttempted <- struct{}{}:
			default:
			}
		}
	}))
	t.Cleanup(func() { require.NoError(t, dbs.second.Callback().Query().Remove(settlementQueryCallbackName)) })

	settlementUpdateCallbackName := "test:sec016-settlement-session-lock-" + suffix
	require.NoError(t, dbs.second.Callback().Update().After("gorm:update").Register(settlementUpdateCallbackName, func(tx *gorm.DB) {
		if tx.Statement.Table != "sessions" {
			return
		}
		select {
		case settlementSessionLocked <- struct{}{}:
		default:
		}
	}))
	t.Cleanup(func() { require.NoError(t, dbs.second.Callback().Update().Remove(settlementUpdateCallbackName)) })

	loginErr := make(chan error, 1)
	loginUser := *user
	go func() {
		_, err := NewClientAuthService(dbs.first).FinalizeAccountLogin(AccountLoginFinalizeInput{
			App:      app,
			User:     &loginUser,
			DeviceID: "device-login",
			IP:       "127.0.0.1",
			Now:      now,
		})
		loginErr <- err
	}()

	select {
	case <-loginUserLocked:
	case <-time.After(3 * time.Second):
		t.Fatal("login did not acquire the application-user update lock")
	}

	settlementErr := make(chan error, 1)
	settlementUser := *user
	go func() {
		settlementErr <- settle(NewUsageSettlementService(dbs.second), app, &settlementSession, &settlementUser, now)
	}()

	select {
	case <-settlementUserLockAttempted:
	case <-settlementSessionLocked:
	case <-time.After(3 * time.Second):
		t.Fatal("settlement did not attempt a user lock or acquire the session update lock")
	}
	release()

	require.NoError(t, <-loginErr)
	require.NoError(t, <-settlementErr)
}

func TestSEC016MySQLLoginAndLicenseUserDeletionCompleteWithoutDeadlock(t *testing.T) {
	dbs := setupSEC016MySQLTestDBs(t)
	require.NoError(t, dbs.first.AutoMigrate(&models.UserStorage{}))
	oldConfig := config.ConfigData
	config.ConfigData = config.DefaultConfig()
	config.ConfigData.Database.Type = "mysql"
	t.Cleanup(func() { config.ConfigData = oldConfig })

	now := time.Date(2026, 7, 20, 6, 35, 0, 0, time.UTC)
	app, user := setupSEC016MySQLLoginState(t, dbs.first, "delete-user")
	app.MaxInstances = 1

	loginUserLocked := make(chan struct{})
	cleanupUserLockAttempted := make(chan struct{}, 1)
	cleanupSessionDeleted := make(chan struct{}, 1)
	releaseLogin := make(chan struct{})
	var releaseLoginOnce sync.Once
	release := func() { releaseLoginOnce.Do(func() { close(releaseLogin) }) }
	t.Cleanup(release)

	loginCallbackName := "test:sec016-login-user-lock-delete-user"
	var pauseLogin sync.Once
	require.NoError(t, dbs.first.Callback().Query().After("gorm:query").Register(loginCallbackName, func(tx *gorm.DB) {
		if tx.Statement.Table != "license_users" {
			return
		}
		if _, locked := tx.Statement.Clauses["FOR"]; !locked {
			return
		}
		pauseLogin.Do(func() {
			close(loginUserLocked)
			<-releaseLogin
		})
	}))
	t.Cleanup(func() { require.NoError(t, dbs.first.Callback().Query().Remove(loginCallbackName)) })

	cleanupQueryCallbackName := "test:sec016-cleanup-user-lock-delete-user"
	require.NoError(t, dbs.second.Callback().Query().Before("gorm:query").Register(cleanupQueryCallbackName, func(tx *gorm.DB) {
		if tx.Statement.Table != "license_users" {
			return
		}
		if _, locked := tx.Statement.Clauses["FOR"]; locked {
			select {
			case cleanupUserLockAttempted <- struct{}{}:
			default:
			}
		}
	}))
	t.Cleanup(func() { require.NoError(t, dbs.second.Callback().Query().Remove(cleanupQueryCallbackName)) })

	cleanupDeleteCallbackName := "test:sec016-cleanup-session-delete-delete-user"
	require.NoError(t, dbs.second.Callback().Delete().After("gorm:delete").Register(cleanupDeleteCallbackName, func(tx *gorm.DB) {
		if tx.Statement.Table != "sessions" {
			return
		}
		select {
		case cleanupSessionDeleted <- struct{}{}:
		default:
		}
	}))
	t.Cleanup(func() { require.NoError(t, dbs.second.Callback().Delete().Remove(cleanupDeleteCallbackName)) })

	loginErr := make(chan error, 1)
	loginUser := *user
	go func() {
		_, err := NewClientAuthService(dbs.first).FinalizeAccountLogin(AccountLoginFinalizeInput{
			App:      app,
			User:     &loginUser,
			DeviceID: "device-login",
			IP:       "127.0.0.1",
			Now:      now,
		})
		loginErr <- err
	}()

	select {
	case <-loginUserLocked:
	case <-time.After(3 * time.Second):
		t.Fatal("login did not acquire the application-user update lock")
	}

	deleteErr := make(chan error, 1)
	deleteUser := *user
	go func() {
		deleteErr <- NewLicenseUserManagementService(dbs.second).DeleteLicenseUser(&deleteUser)
	}()

	select {
	case <-cleanupUserLockAttempted:
	case <-cleanupSessionDeleted:
	case <-time.After(3 * time.Second):
		t.Fatal("user deletion did not attempt a user lock or delete the session")
	}
	release()

	require.NoError(t, <-loginErr)
	require.NoError(t, <-deleteErr)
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

func TestGenerateAccountSessionTokenProducesUniqueTokens(t *testing.T) {
	const iterations = 64
	seen := make(map[string]struct{}, iterations)

	for i := 0; i < iterations; i++ {
		token, err := generateAccountSessionToken()
		require.NoError(t, err, "CSPRNG 读取失败必须向上返回错误，不能静默生成可预测令牌")
		require.Len(t, token, 64, "32 字节随机数应编码为 64 位十六进制")
		// 全零令牌是 rand.Read 失败的典型后果，必须杜绝
		require.NotEqual(t, "0000000000000000000000000000000000000000000000000000000000000000", token)
		_, dup := seen[token]
		require.False(t, dup, "会话令牌不可重复")
		seen[token] = struct{}{}
	}
}
