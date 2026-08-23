/******************************************************************************
 *  File: internal/services/hot_path_bench_test.go
 *  Description: Unit tests for hot_path_bench module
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
	"fmt"
	"testing"
	"time"

	"hexlm/config"
	"hexlm/database/core"
	"hexlm/database/models"
	"hexlm/internal/kit"

	"github.com/glebarez/sqlite"
	"go.uber.org/zap"
	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

func setupHotPathBenchDB(b *testing.B, modelsToMigrate ...interface{}) *gorm.DB {
	b.Helper()

	oldDB := core.DB
	oldCache := core.Cache
	oldLogger := kit.Logger
	b.Cleanup(func() {
		core.DB = oldDB
		core.Cache = oldCache
		kit.Logger = oldLogger
	})

	// 用唯一 DSN（含时间戳 + b.Name）避免共享内存库跨 bench/count 残留数据。
	// 之前用固定 cache=shared 内存库，count>1 时第二次插入相同主键会 UNIQUE 冲突。
	// mode=memory 不带 cache=shared：每个连接独立内存库，进程内天然隔离。
	dsn := fmt.Sprintf("file:%s-%d?mode=memory", b.Name(), time.Now().UnixNano())
	db, err := gorm.Open(sqlite.Open(dsn), &gorm.Config{})
	if err != nil {
		b.Fatal(err)
	}
	if err := db.AutoMigrate(modelsToMigrate...); err != nil {
		b.Fatal(err)
	}
	core.DB = db
	core.Cache = nil
	kit.Logger = zap.NewNop()
	return db
}

func BenchmarkSessionServiceProcessHeartbeatSQLite(b *testing.B) {
	db := setupHotPathBenchDB(b, &models.App{}, &models.LicenseUser{}, &models.Session{})
	service := NewSessionService(db)
	app := &models.App{AppID: "bench-heartbeat-app", Name: "Bench", BillingMode: "time", HeartbeatInterval: 60}
	user := &models.LicenseUser{
		UserID:      "bench-heartbeat-user",
		AppID:       app.AppID,
		Username:    "bench-heartbeat-user",
		Status:      models.UserStatusActive,
		BalanceTime: b.N + 600,
	}
	session := &models.Session{
		SessionID:       "bench-heartbeat-session",
		SessionToken:    "bench-heartbeat-token",
		AppID:           app.AppID,
		UserID:          user.UserID,
		Status:          models.SessionStatusOnline,
		LastHeartbeatAt: time.Now().Add(-time.Minute),
	}
	if err := db.Create(app).Error; err != nil {
		b.Fatal(err)
	}
	if err := db.Create(user).Error; err != nil {
		b.Fatal(err)
	}
	if err := db.Create(session).Error; err != nil {
		b.Fatal(err)
	}

	now := time.Now()
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		heartbeatAt := now.Add(time.Duration(i) * time.Minute)
		session.LastHeartbeatAt = heartbeatAt.Add(-time.Minute)
		result, err := service.ProcessHeartbeat(app, session, user, "127.0.0.1", heartbeatAt)
		if err != nil {
			b.Fatal(err)
		}
		if result.NextHeartbeat != app.HeartbeatInterval {
			b.Fatalf("expected next heartbeat %d, got %d", app.HeartbeatInterval, result.NextHeartbeat)
		}
	}
}

func BenchmarkSessionServiceProcessHeartbeatPointsModeSQLite(b *testing.B) {
	db := setupHotPathBenchDB(b, &models.App{}, &models.LicenseUser{}, &models.Session{})
	service := NewSessionService(db)
	app := &models.App{AppID: "bench-heartbeat-points-app", Name: "Bench", BillingMode: "points", HeartbeatInterval: 60}
	user := &models.LicenseUser{
		UserID:        "bench-heartbeat-points-user",
		AppID:         app.AppID,
		Username:      "bench-heartbeat-points-user",
		Status:        models.UserStatusActive,
		BalancePoints: b.N + 600,
	}
	session := &models.Session{
		SessionID:       "bench-heartbeat-points-session",
		SessionToken:    "bench-heartbeat-points-token",
		AppID:           app.AppID,
		UserID:          user.UserID,
		Status:          models.SessionStatusOnline,
		LastHeartbeatAt: time.Now().Add(-time.Minute),
	}
	if err := db.Create(app).Error; err != nil {
		b.Fatal(err)
	}
	if err := db.Create(user).Error; err != nil {
		b.Fatal(err)
	}
	if err := db.Create(session).Error; err != nil {
		b.Fatal(err)
	}

	now := time.Now()
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		heartbeatAt := now.Add(time.Duration(i) * time.Minute)
		session.LastHeartbeatAt = heartbeatAt.Add(-time.Minute)
		result, err := service.ProcessHeartbeat(app, session, user, "127.0.0.1", heartbeatAt)
		if err != nil {
			b.Fatal(err)
		}
		if result.NextHeartbeat != app.HeartbeatInterval {
			b.Fatalf("expected next heartbeat %d, got %d", app.HeartbeatInterval, result.NextHeartbeat)
		}
	}
}

func BenchmarkSessionServiceBuildSessionAuthContextSQLite(b *testing.B) {
	db := setupHotPathBenchDB(b, &models.App{}, &models.LicenseUser{}, &models.Session{})
	service := NewSessionService(db)
	app := &models.App{AppID: "bench-auth-app", Name: "Bench", HeartbeatInterval: 60}
	user := &models.LicenseUser{UserID: "bench-auth-user", AppID: app.AppID, Username: "bench-auth-user", Status: models.UserStatusActive}
	session := &models.Session{
		SessionID:       "bench-auth-session",
		SessionToken:    "bench-auth-token",
		AppID:           app.AppID,
		UserID:          user.UserID,
		Status:          models.SessionStatusOnline,
		LastHeartbeatAt: time.Now(),
	}
	if err := db.Create(app).Error; err != nil {
		b.Fatal(err)
	}
	if err := db.Create(user).Error; err != nil {
		b.Fatal(err)
	}
	if err := db.Create(session).Error; err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		context, err := service.BuildSessionAuthContext(session.SessionToken)
		if err != nil {
			b.Fatal(err)
		}
		if context.Failure != "" {
			b.Fatalf("unexpected session auth failure: %s", context.Failure)
		}
	}
}

func BenchmarkClientAuthServiceCheckAccountLoginSQLite(b *testing.B) {
	db := setupHotPathBenchDB(b, &models.LicenseUser{})
	service := NewClientAuthService(db)
	app := &models.App{AppID: "bench-login-app", BillingMode: "time", ResetFailMaxAttempts: 5, ResetFailLockMinutes: 15}
	passwordHash, err := bcrypt.GenerateFromPassword([]byte("BenchPass123"), bcrypt.MinCost)
	if err != nil {
		b.Fatal(err)
	}
	user := &models.LicenseUser{
		UserID:       "bench-login-user",
		AppID:        app.AppID,
		Username:     "bench-login-user",
		PasswordHash: string(passwordHash),
		Status:       models.UserStatusActive,
		BalanceTime:  3600,
	}
	if err := db.Create(user).Error; err != nil {
		b.Fatal(err)
	}

	now := time.Now()
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		result, err := service.CheckAccountLogin(AccountLoginCheckInput{
			App:      app,
			Username: user.Username,
			Password: "BenchPass123",
			Now:      now,
		})
		if err != nil {
			b.Fatal(err)
		}
		if result.Failure != AccountLoginCheckFailureNone {
			b.Fatalf("unexpected account login failure: %s", result.Failure)
		}
	}
}

func BenchmarkClientAuthServiceFinalizeAccountLoginReuseSQLite(b *testing.B) {
	db := setupHotPathBenchDB(b, &models.LicenseUser{}, &models.Session{})
	service := NewClientAuthService(db)
	base := time.Now()
	app := &models.App{
		AppID:              "bench-login-reuse-app",
		HeartbeatInterval:  60,
		BindDevice:         true,
		AllowMultiInstance: false,
		AllowMultiDevice:   false,
	}
	user := &models.LicenseUser{
		UserID:         "bench-login-reuse-user",
		AppID:          app.AppID,
		Username:       "bench-login-reuse-user",
		Status:         models.UserStatusActive,
		DeviceID:       "bench-device",
		BalanceTime:    3600,
		LoginCount:     1,
		LoginFailCount: 1,
	}
	session := &models.Session{
		SessionID:       "bench-login-reuse-session",
		SessionToken:    "bench-login-reuse-token",
		AppID:           app.AppID,
		UserID:          user.UserID,
		DeviceID:        user.DeviceID,
		Status:          models.SessionStatusOnline,
		LastHeartbeatAt: base,
		LastSettledAt:   base,
	}
	if err := db.Create(user).Error; err != nil {
		b.Fatal(err)
	}
	if err := db.Create(session).Error; err != nil {
		b.Fatal(err)
	}

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		result, err := service.FinalizeAccountLogin(AccountLoginFinalizeInput{
			App:        app,
			User:       user,
			DeviceID:   user.DeviceID,
			DeviceInfo: "Windows 11",
			IP:         "127.0.0.1",
			UserAgent:  "HexLM-Bench",
			Now:        base.Add(time.Duration(i%30) * time.Second),
		})
		if err != nil {
			b.Fatal(err)
		}
		if result.SessionToken != session.SessionToken {
			b.Fatalf("expected reused session token %s, got %s", session.SessionToken, result.SessionToken)
		}
	}
}

func BenchmarkClientAuthServiceFinalizeAccountLoginCreateSQLite(b *testing.B) {
	db := setupHotPathBenchDB(b, &models.LicenseUser{}, &models.Session{})
	oldConfig := config.ConfigData
	config.ConfigData = config.DefaultConfig()
	config.ConfigData.Database.Type = "sqlite"
	b.Cleanup(func() { config.ConfigData = oldConfig })

	service := NewClientAuthService(db.Session(&gorm.Session{Logger: logger.Default.LogMode(logger.Silent)}))
	base := time.Now()
	app := &models.App{
		AppID:              "bench-login-create-app",
		HeartbeatInterval:  60,
		BindDevice:         true,
		AllowMultiInstance: false,
		AllowMultiDevice:   false,
	}
	users := make([]models.LicenseUser, b.N)
	for i := range users {
		users[i] = models.LicenseUser{
			UserID:         fmt.Sprintf("bench-login-create-user-%d", i),
			AppID:          app.AppID,
			Username:       fmt.Sprintf("bench-login-create-user-%d", i),
			Status:         models.UserStatusActive,
			BalanceTime:    3600,
			LoginFailCount: 1,
		}
		oldSession := &models.Session{
			SessionID:       fmt.Sprintf("bench-login-create-old-session-%d", i),
			SessionToken:    fmt.Sprintf("bench-login-create-old-token-%d", i),
			AppID:           app.AppID,
			UserID:          users[i].UserID,
			DeviceID:        "bench-device-old",
			Status:          models.SessionStatusOnline,
			LastHeartbeatAt: base,
			LastSettledAt:   base,
		}
		if err := db.Create(&users[i]).Error; err != nil {
			b.Fatal(err)
		}
		if err := db.Create(oldSession).Error; err != nil {
			b.Fatal(err)
		}
	}

	b.ReportAllocs()
	b.ResetTimer()
	for i := range users {
		result, err := service.FinalizeAccountLogin(AccountLoginFinalizeInput{
			App:        app,
			User:       &users[i],
			DeviceID:   "bench-device-new",
			DeviceInfo: "Windows 11",
			IP:         "127.0.0.1",
			UserAgent:  "HexLM-Bench",
			Now:        base.Add(time.Duration(i) * time.Second),
		})
		if err != nil {
			b.Fatal(err)
		}
		if result.Session == nil || result.Session.DeviceID != "bench-device-new" {
			b.Fatal("expected a newly created session for the new device")
		}
	}
}

func BenchmarkUsageSettlementCursorBatching(b *testing.B) {
	cursorBase := time.Date(2026, 5, 6, 10, 0, 0, 0, time.UTC)
	updates := make([]settlementCursorUpdate, 256)
	for i := range updates {
		group := i % 4
		cursor := cursorBase.Add(time.Duration(group) * time.Minute)
		elapsed := group + 1
		updates[i] = settlementCursorUpdate{
			SessionID:    fmt.Sprintf("bench-settlement-session-%03d", i),
			Cursor:       cursor,
			SettledUntil: cursor.Add(time.Duration(elapsed) * time.Minute),
			Elapsed:      elapsed,
		}
	}

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		batches := groupSettlementCursorUpdates(updates)
		if len(batches) != 4 {
			b.Fatalf("expected 4 batches, got %d", len(batches))
		}
	}
}
