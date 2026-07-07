package services

import (
	"fmt"
	"testing"
	"time"

	"hexlm/database/core"
	"hexlm/database/models"
	"hexlm/internal/kit"

	"github.com/glebarez/sqlite"
	"go.uber.org/zap"
	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"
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
