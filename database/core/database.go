/******************************************************************************
 *  File: database/core/database.go
 *  Description: Core database for database, providing SlowQueryMonitor and related types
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

package core

import (
	"database/sql"
	"errors"
	"fmt"
	"hexlm/config"
	"hexlm/database/models"
	"hexlm/internal/kit"
	"hexlm/internal/kit/alert"
	"net"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/glebarez/sqlite"
	mysqldriver "github.com/go-sql-driver/mysql"
	"go.uber.org/zap"
	gormmysql "gorm.io/driver/mysql"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

var (
	DB                       *gorm.DB
	initializeDatabaseSchema = InitializeDatabaseSchema
)

// InitDatabaseForInstall initializes the database from a staged configuration
// while keeping the published runtime configuration unchanged.
func InitDatabaseForInstall(staged *config.Config) error {
	if staged == nil {
		return fmt.Errorf("staged configuration is nil")
	}
	previous := config.Current()
	config.SetCurrent(staged)
	defer func() { config.SetCurrent(previous) }()
	return initDatabase(true)
}

// CloseDatabase releases the active database connection after a failed staged install.
func CloseDatabase() {
	if ActiveDB() == nil {
		return
	}
	closeDatabase(ActiveDB())
	SetActiveDB(nil)
}

func closeDatabase(db *gorm.DB) {
	if db == nil {
		return
	}
	if db.Config != nil {
		if splitPool, ok := db.Config.ConnPool.(*sqliteReadWritePool); ok {
			splitPool.closeReader()
		}
	}
	if sqlDB, err := db.DB(); err == nil {
		_ = sqlDB.Close()
	}
}

// SlowQueryMonitor 慢查询监控器
type SlowQueryMonitor struct {
	totalQueries   int64         // 总查询数
	slowQueries    int64         // 慢查询数
	alertThreshold int64         // 告警阈值（慢查询数量）
	windowDuration time.Duration // 告警窗口期
	lastAlertTime  time.Time     // 上次告警时间
	mu             sync.Mutex
}

var slowQueryMonitor *SlowQueryMonitor
var slowQueryBeforeResetHook func()

// InitSlowQueryMonitor 初始化慢查询监控器
func InitSlowQueryMonitor(threshold int64, windowDuration time.Duration) {
	slowQueryMonitor = newSlowQueryMonitor(threshold, windowDuration)
}

func newSlowQueryMonitor(threshold int64, windowDuration time.Duration) *SlowQueryMonitor {
	return &SlowQueryMonitor{
		totalQueries:   0,
		slowQueries:    0,
		alertThreshold: threshold,
		windowDuration: windowDuration,
		lastAlertTime:  time.Time{},
	}
}

// RecordSlowQuery 记录慢查询
func (m *SlowQueryMonitor) RecordSlowQuery() {
	atomic.AddInt64(&m.slowQueries, 1)
	atomic.AddInt64(&m.totalQueries, 1)

	// 检查是否需要触发告警
	m.checkAndTriggerAlert()
}

// RecordQuery 记录普通查询
func (m *SlowQueryMonitor) RecordQuery() {
	atomic.AddInt64(&m.totalQueries, 1)
}

// checkAndTriggerAlert 检查并触发告警
func (m *SlowQueryMonitor) checkAndTriggerAlert() {
	m.mu.Lock()
	defer m.mu.Unlock()

	now := time.Now()
	slowCount := atomic.LoadInt64(&m.slowQueries)

	// 检查是否在告警窗口期内
	if !m.lastAlertTime.IsZero() && now.Sub(m.lastAlertTime) < m.windowDuration {
		return // 窗口期内不再告警
	}

	// 检查是否超过告警阈值
	if slowCount >= m.alertThreshold {
		totalCount := atomic.LoadInt64(&m.totalQueries)
		slowRate := float64(slowCount) / float64(totalCount) * 100

		kit.Logger.Error("慢查询告警：检测到大量慢查询",
			zap.Int64("slow_queries", slowCount),
			zap.Int64("total_queries", totalCount),
			zap.Float64("slow_rate", slowRate),
			zap.Int64("threshold", m.alertThreshold),
			zap.String("message", "请检查数据库性能，考虑添加索引或优化SQL语句"),
		)
		alert.SendEvent("system.slow_query", alert.LevelWarning,
			"database_slow_query_threshold",
			"数据库慢查询超过阈值",
			fmt.Sprintf("检测到 %d 条慢查询，慢查询比例 %.2f%%，请检查数据库性能和索引", slowCount, slowRate),
			alert.Field{Key: "slow_queries", Value: fmt.Sprintf("%d", slowCount)},
			alert.Field{Key: "total_queries", Value: fmt.Sprintf("%d", totalCount)},
			alert.Field{Key: "slow_rate", Value: fmt.Sprintf("%.2f", slowRate)},
			alert.Field{Key: "threshold", Value: fmt.Sprintf("%d", m.alertThreshold)},
			alert.Field{Key: "window_duration", Value: m.windowDuration.String()},
		)

		m.lastAlertTime = now

		if slowQueryBeforeResetHook != nil {
			slowQueryBeforeResetHook()
		}

		// 重置本次告警已经统计的快照，保留告警发送窗口内新增的查询计数。
		atomic.AddInt64(&m.slowQueries, -slowCount)
		atomic.AddInt64(&m.totalQueries, -totalCount)
	}
}

// GetSlowQueryStats 获取慢查询统计信息
func GetSlowQueryStats() map[string]interface{} {
	if slowQueryMonitor == nil {
		return map[string]interface{}{
			"enabled": false,
		}
	}

	slowCount := atomic.LoadInt64(&slowQueryMonitor.slowQueries)
	totalCount := atomic.LoadInt64(&slowQueryMonitor.totalQueries)
	slowRate := 0.0
	if totalCount > 0 {
		slowRate = float64(slowCount) / float64(totalCount) * 100
	}

	return map[string]interface{}{
		"enabled":         true,
		"total_queries":   totalCount,
		"slow_queries":    slowCount,
		"slow_rate":       slowRate,
		"alert_threshold": slowQueryMonitor.alertThreshold,
		"window_duration": slowQueryMonitor.windowDuration.String(),
		"last_alert_time": slowQueryMonitor.lastAlertTime.Format("2006-01-02 15:04:05"),
	}
}

func InitDatabase() error {
	return initDatabase(false)
}

func initDatabase(forInstall bool) error {
	var err error
	dbCfg := config.GetDatabaseConfig()
	dbCfg, err = ResolveDatabaseConfig(dbCfg)
	if err != nil {
		return fmt.Errorf("failed to resolve database configuration: %w", err)
	}
	stagedDB, err := OpenDatabaseWithConfig(dbCfg)
	if err != nil {
		return fmt.Errorf("failed to connect to database: %w", err)
	}
	if err := initializeStagedDatabase(stagedDB, dbCfg, forInstall); err != nil {
		closeDatabase(stagedDB)
		return err
	}

	SetActiveDB(stagedDB)
	return nil
}

func validateProductionAutoMigrateGate(forInstall bool) error {
	if forInstall || !IsRuntimeInstalled() || !config.GetDatabaseAutoMigrate() {
		return nil
	}
	if !strings.EqualFold(strings.TrimSpace(config.GetAppEnvironment()), "production") {
		return nil
	}
	if config.GetSecurityPreflightBypass() && strings.TrimSpace(config.GetSecurityPreflightBypassReason()) != "" {
		return nil
	}
	return errors.New("production auto_migrate is disabled by policy; set database.auto_migrate=false and run dbmigrate before starting, or provide security_preflight_bypass with a reason")
}

func initializeStagedDatabase(db *gorm.DB, dbCfg config.DatabaseConfig, forInstall bool) error {
	if err := configureDatabaseRuntime(db, dbCfg); err != nil {
		return err
	}
	monitor, err := prepareDatabaseObservability(db)
	if err != nil {
		return err
	}

	// Reject production startup auto-migration before any DDL can mutate the database.
	if err := validateProductionAutoMigrateGate(forInstall); err != nil {
		return err
	}

	if forInstall || shouldAutoMigrate() {
		backupDatabaseBeforeMigration(db)
		if err := initializeDatabaseSchema(db, dbCfg.Type); err != nil {
			return fmt.Errorf("failed to initialize database schema: %w", err)
		}
	} else {
		kit.Logger.Info("auto_migrate disabled, skipping schema migration")
		if err := requireVersionedMigrationStatus(db, config.GetDatabaseType()); err != nil {
			return err
		}
	}
	LogVersionedMigrationStatus(db, config.GetDatabaseType())

	// Initial install always seeds the administrator configured in the install wizard
	// even though persisted production configs keep auto_seed disabled.
	shouldSeed := config.GetDatabaseAutoSeed() || (forInstall && strings.TrimSpace(config.GetAdminUsername()) != "" && config.GetAdminPassword() != "")
	if shouldSeed {
		seedAdminUser(db)
	} else {
		kit.Logger.Info("auto_seed disabled, skipping bootstrap data")
	}
	slowQueryMonitor = monitor
	return nil
}

func configureDatabaseRuntime(db *gorm.DB, dbCfg config.DatabaseConfig) error {
	// 获取底层SQL DB
	sqlDB, err := db.DB()
	if err != nil {
		return fmt.Errorf("failed to get database instance: %w", err)
	}

	configureDatabasePool(sqlDB, dbCfg)
	if err := applySQLiteRuntimeSettings(db, dbCfg); err != nil {
		return fmt.Errorf("failed to apply sqlite runtime settings: %w", err)
	}
	if isSQLiteDatabase(dbCfg.Type) {
		if err := attachSQLiteReadPool(db, dbCfg); err != nil {
			return fmt.Errorf("failed to attach sqlite read pool: %w", err)
		}
		if err := registerSQLiteLockConflictCallbacks(db); err != nil {
			return fmt.Errorf("failed to register sqlite runtime metrics: %w", err)
		}
	}

	if config.GetLoggingLevel() == "debug" {
		poolSettings := databasePoolSettings(dbCfg)
		kit.Logger.Info("database connection pool configured",
			zap.Int("max_idle_conns", poolSettings.maxIdleConns),
			zap.Int("max_open_conns", poolSettings.maxOpenConns),
			zap.Duration("conn_max_lifetime", poolSettings.connMaxLifetime),
			zap.Duration("conn_max_idle_time", poolSettings.connMaxIdleTime),
		)
	}

	return nil
}

func configureDatabaseObservability(db *gorm.DB) error {
	monitor, err := prepareDatabaseObservability(db)
	if err != nil {
		return err
	}
	slowQueryMonitor = monitor
	return nil
}

func prepareDatabaseObservability(db *gorm.DB) (*SlowQueryMonitor, error) {
	configureGORMLogger(db)

	// 添加慢查询监控回调
	slowQueryThreshold := time.Duration(config.GetDatabaseSlowQueryThreshold()) * time.Millisecond
	slowQueryAlert := config.GetDatabaseSlowQueryAlert()
	slowQueryWindow := time.Duration(config.GetDatabaseSlowQueryWindow()) * time.Second

	monitor := newSlowQueryMonitor(int64(slowQueryAlert), slowQueryWindow)

	if err := registerSlowQueryCallbacksWithMonitor(db, slowQueryThreshold, monitor); err != nil {
		return nil, err
	}
	if config.GetLoggingLevel() == "debug" {
		kit.Logger.Info("slow query monitor enabled",
			zap.Duration("threshold", slowQueryThreshold),
			zap.Int("alert_threshold", slowQueryAlert),
			zap.Duration("window_duration", slowQueryWindow),
		)
	}

	return monitor, nil
}

func configureGORMLogger(db *gorm.DB) {
	logLevel := logger.Silent
	if config.GetAppEnvironment() == "development" {
		logLevel = logger.Info
	}
	db.Logger = logger.Default.LogMode(logLevel)
}

func registerSlowQueryCallbacks(db *gorm.DB, slowQueryThreshold time.Duration) error {
	return registerSlowQueryCallbacksWithMonitor(db, slowQueryThreshold, nil)
}

func registerSlowQueryCallbacksWithMonitor(db *gorm.DB, slowQueryThreshold time.Duration, monitor *SlowQueryMonitor) error {
	if err := db.Callback().Query().Before("gorm:query").Register("slow_query:start", func(db *gorm.DB) {
		db.InstanceSet("query_start_time", time.Now())
	}); err != nil {
		return fmt.Errorf("failed to register slow query start callback: %w", err)
	}
	if err := db.Callback().Query().After("gorm:query").Register("slow_query:end", func(db *gorm.DB) {
		if monitor == nil {
			recordSlowQuery(db, slowQueryThreshold)
			return
		}
		recordSlowQueryWithMonitor(db, slowQueryThreshold, monitor)
	}); err != nil {
		return fmt.Errorf("failed to register slow query end callback: %w", err)
	}
	return nil
}

func recordSlowQuery(db *gorm.DB, slowQueryThreshold time.Duration) {
	recordSlowQueryWithMonitor(db, slowQueryThreshold, slowQueryMonitor)
}

func recordSlowQueryWithMonitor(db *gorm.DB, slowQueryThreshold time.Duration, monitor *SlowQueryMonitor) {
	startTime, ok := db.InstanceGet("query_start_time")
	if !ok {
		return
	}
	duration := time.Since(startTime.(time.Time))

	// 记录所有查询
	if monitor != nil {
		monitor.RecordQuery()
	}

	if duration <= slowQueryThreshold {
		return
	}

	kit.Logger.Warn("慢查询检测",
		zap.String("sql", db.Statement.SQL.String()),
		zap.String("duration", duration.String()),
		zap.Int64("rows", db.Statement.RowsAffected),
	)

	if monitor != nil {
		monitor.RecordSlowQuery()
	}
}

func requireVersionedMigrationStatus(db *gorm.DB, driver string) error {
	if err := CheckVersionedMigrationStatus(db, driver); err != nil {
		return fmt.Errorf("database migrations are not up to date; run dbmigrate before starting: %w", err)
	}
	return nil
}

func recordAutoMigratedSchemaVersion(db *gorm.DB, driver string) error {
	if err := ApplyVersionedMigrations(db, driver); err != nil {
		return fmt.Errorf("record auto-migrated schema version: %w", err)
	}
	return nil
}

// InitializeDatabaseSchema creates the application schema and records the matching migration baseline.
func InitializeDatabaseSchema(db *gorm.DB, driver string) error {
	if db == nil {
		return errors.New("database is required")
	}
	migrations, err := LoadVersionedMigrations(driver)
	if err != nil {
		return err
	}

	driver = normalizeMigrationDriver(driver)
	runInitialization := func(lockedDB *gorm.DB) error {
		if err := lockedDB.AutoMigrate(databaseSchemaModels()...); err != nil {
			return fmt.Errorf("migrate database schema: %w", err)
		}
		if err := applyVersionedMigrationsLocked(lockedDB, migrations, driver); err != nil {
			return fmt.Errorf("establish versioned migration baseline: %w", err)
		}
		return nil
	}
	if driver == "sqlite" {
		return withSQLiteSchemaInitializationLock(db, runInitialization)
	}
	return withVersionedMigrationLock(db, driver, runInitialization)
}

func withSQLiteSchemaInitializationLock(db *gorm.DB, run func(*gorm.DB) error) error {
	dialector, ok := db.Dialector.(*sqlite.Dialector)
	if !ok || dialector.DSN == "" {
		return errors.New("SQLite schema initialization requires a SQLite DSN")
	}

	dbConfig := *db.Config
	lockedDB, err := gorm.Open(sqlite.Open(sqliteImmediateTransactionDSN(dialector.DSN)), &dbConfig)
	if err != nil {
		return fmt.Errorf("open SQLite schema initialization connection: %w", err)
	}
	sqlDB, err := lockedDB.DB()
	if err != nil {
		return fmt.Errorf("get SQLite schema initialization connection: %w", err)
	}
	defer func() { _ = sqlDB.Close() }()

	deadline := time.Now().Add(migrationLockTimeout)
	for {
		err = lockedDB.Transaction(run)
		if err == nil {
			return nil
		}
		if !isSQLiteMigrationLockError(err) || time.Now().After(deadline) {
			return fmt.Errorf("initialize SQLite schema under migration lock: %w", err)
		}
		time.Sleep(migrationLockRetryInterval)
	}
}

func sqliteImmediateTransactionDSN(dsn string) string {
	path, query, hasQuery := strings.Cut(dsn, "?")
	params, err := url.ParseQuery(query)
	if err != nil {
		separator := "?"
		if hasQuery {
			separator = "&"
		}
		return dsn + separator + "_txlock=immediate"
	}
	params.Set("_txlock", "immediate")
	return path + "?" + params.Encode()
}

func databaseSchemaModels() []interface{} {
	return []interface{}{
		&models.User{},
		&models.App{},
		&models.StoreLink{},
		&models.Session{},
		&models.MCPToken{},
		&models.Agent{},
		&models.AgentTerms{},
		&models.AgentProgram{},
		&models.CommissionRecord{},
		&models.AgentPeriod{},
		&models.Coupon{},
		&models.PriceSale{},
		&models.StoreNotice{},
		&models.SignupPolicy{},
		&models.StorePolicy{},
		&models.LevelPolicy{},
		&models.EditionBase{},
		&models.Edition{},
		&models.OAuthApp{},
		&models.SenderConfig{},
		&models.EndUser{},
		&models.Credential{},
		&models.Entitlement{},
		&models.EnforcementRecord{},
		&models.RedeemCode{},
		&models.CoinSpend{},
		&models.TimeSpend{},
		&models.CardFetchRecord{},
		&models.Purchase{},
		&models.RefundAsk{},
		&models.Pricing{},
		&models.TierFeatureMap{},
		&models.Device{},
		&models.ReissueCredential{},
		&models.BootNonce{},
		&models.PushMessage{},
		&models.PushSend{},
		&models.ReachSceneText{},
		&models.VerifyCode{},
		&models.CodeSendLog{},
		&models.OAuthBinding{},
		&models.RiskSignal{},
		&models.Organization{},
		&models.SeatGrant{},
		&models.SeatLog{},
		&models.CloudVarEntry{},
		&models.LinkHostEntry{},
		&models.CredHostEntry{},
		&models.TelemetryEvent{},
		&models.QueueTask{},
		&models.OperationLog{},
		&models.MerchantConfig{},
		&models.PayCase{},
		&models.PayCapBucket{},
		&models.ReconRun{},
		&models.SchedulerLease{},
		&models.FuncAccount{},
		&models.FuncCredential{},
		&models.DataHostCfg{},
		&models.DataHostObject{},
		&models.JWTKeyring{},
		&models.ConsoleTOTPCredential{},
		&models.ConsolePasskey{},
		&models.Version{},
		&models.AppFileCleanupTask{},
		&models.Changelog{},
		&models.SystemConfig{},
		&models.AlertChannel{},
		&models.AlertDelivery{},
		&models.WebhookConfig{},
		&models.WebhookDelivery{},
		&models.LevelLedger{},
		&models.ActiveDay{},
		&models.LevelCredit{},
		&models.LevelTrial{},
		&models.InviteReward{},
		&models.Appeal{},
		&models.OrgProvider{},
		&models.LoginLog{},
		&models.ScriptErrorLog{},
	}
}

func shouldAutoMigrate() bool {
	return config.GetDatabaseAutoMigrate() || !IsRuntimeInstalled()
}

// ResolveDatabaseConfig resolves an explicit driver or probes the ordered auto mode.
func ResolveDatabaseConfig(dbCfg config.DatabaseConfig) (config.DatabaseConfig, error) {
	dbCfg.Type = config.NormalizeDatabaseType(dbCfg.Type)
	if dbCfg.Type != "auto" {
		return dbCfg, nil
	}

	candidates := []config.DatabaseConfig{
		func() config.DatabaseConfig {
			candidate := dbCfg
			candidate.Type = "mysql"
			candidate.Port = 3306
			return candidate
		}(),
		func() config.DatabaseConfig {
			candidate := dbCfg
			candidate.Type = "postgres"
			candidate.Port = 5432
			return candidate
		}(),
	}

	probeErrors := make([]string, 0, len(candidates))
	for _, candidate := range candidates {
		probe, err := openDatabaseByType(candidate)
		if err != nil {
			probeErrors = append(probeErrors, fmt.Sprintf("%s: %v", candidate.Type, err))
			continue
		}
		sqlDB, err := probe.DB()
		if err != nil {
			probeErrors = append(probeErrors, fmt.Sprintf("%s: %v", candidate.Type, err))
			continue
		}
		pingErr := sqlDB.Ping()
		_ = sqlDB.Close()
		if pingErr == nil {
			rememberResolvedDatabaseType(candidate.Type)
			return candidate, nil
		}
		probeErrors = append(probeErrors, fmt.Sprintf("%s: %v", candidate.Type, pingErr))
	}

	return config.DatabaseConfig{}, fmt.Errorf("auto database detection could not reach a server database; configure sqlite explicitly or restore the intended server database (%s)", strings.Join(probeErrors, "; "))
}

func rememberResolvedDatabaseType(dbType string) {
	if cfg := config.Current(); cfg != nil && config.NormalizeDatabaseType(cfg.Database.Type) == "auto" {
		config.UpdateDatabaseType(dbType)
	}
}

type databasePoolConfig struct {
	maxIdleConns    int
	maxOpenConns    int
	connMaxLifetime time.Duration
	connMaxIdleTime time.Duration
}

func databasePoolSettings(dbCfg config.DatabaseConfig) databasePoolConfig {
	profile := databasePoolProfile(dbCfg.Type)
	maxIdleConns := dbCfg.MaxIdleConns
	if maxIdleConns <= 0 {
		maxIdleConns = profile.maxIdleConns
	}
	maxOpenConns := dbCfg.MaxOpenConns
	if maxOpenConns <= 0 {
		maxOpenConns = profile.maxOpenConns
	}

	if isSQLiteDatabase(dbCfg.Type) {
		maxOpenConns = dbCfg.SQLiteMaxOpenConns
		if maxOpenConns <= 0 {
			maxOpenConns = profile.maxOpenConns
		}
		if maxIdleConns > maxOpenConns {
			maxIdleConns = maxOpenConns
		}
	}

	connMaxLifetime := time.Duration(dbCfg.ConnMaxLifetime) * time.Second
	if connMaxLifetime <= 0 {
		connMaxLifetime = profile.connMaxLifetime
	}
	connMaxIdleTime := time.Duration(dbCfg.ConnMaxIdleTime) * time.Second
	if connMaxIdleTime <= 0 {
		connMaxIdleTime = profile.connMaxIdleTime
	}

	return databasePoolConfig{
		maxIdleConns:    maxIdleConns,
		maxOpenConns:    maxOpenConns,
		connMaxLifetime: connMaxLifetime,
		connMaxIdleTime: connMaxIdleTime,
	}
}

func databasePoolProfile(dbType string) databasePoolConfig {
	if isSQLiteDatabase(dbType) {
		return databasePoolConfig{
			// SQLite 轻量模式优先保证单写者稳定性。服务端数据库可使用更高并发 profile。
			maxIdleConns:    1,
			maxOpenConns:    1,
			connMaxLifetime: 2 * time.Hour,
			connMaxIdleTime: 10 * time.Minute,
		}
	}
	return serverDatabasePoolProfile()
}

func serverDatabasePoolProfile() databasePoolConfig {
	return databasePoolConfig{
		maxIdleConns:    10,
		maxOpenConns:    25,
		connMaxLifetime: 30 * time.Minute,
		connMaxIdleTime: 5 * time.Minute,
	}
}

func configureDatabasePool(sqlDB *sql.DB, dbCfg config.DatabaseConfig) {
	poolSettings := databasePoolSettings(dbCfg)
	sqlDB.SetMaxIdleConns(poolSettings.maxIdleConns)
	sqlDB.SetMaxOpenConns(poolSettings.maxOpenConns)
	sqlDB.SetConnMaxLifetime(poolSettings.connMaxLifetime)
	sqlDB.SetConnMaxIdleTime(poolSettings.connMaxIdleTime)
}

func applySQLiteRuntimeSettings(db *gorm.DB, dbCfg config.DatabaseConfig) error {
	if db == nil || !isSQLiteDatabase(dbCfg.Type) {
		return nil
	}

	journalMode := sqliteJournalMode(dbCfg.SQLiteJournalMode)
	if err := db.Exec("PRAGMA journal_mode = " + journalMode).Error; err != nil {
		return err
	}
	if journalMode == "WAL" {
		// WAL remains crash-safe at NORMAL synchronous while avoiding an fsync on every commit.
		if err := db.Exec("PRAGMA synchronous = NORMAL").Error; err != nil {
			return err
		}
	}

	busyTimeoutMS := dbCfg.SQLiteBusyTimeoutMS
	if busyTimeoutMS <= 0 {
		busyTimeoutMS = 5000
	}
	if err := db.Exec(fmt.Sprintf("PRAGMA busy_timeout = %d", busyTimeoutMS)).Error; err != nil {
		return err
	}

	cacheSize := dbCfg.SQLiteCacheSize
	if cacheSize == 0 {
		cacheSize = -20000
	}
	if err := db.Exec(fmt.Sprintf("PRAGMA cache_size = %d", cacheSize)).Error; err != nil {
		return err
	}

	// Enable incremental auto-vacuum for newly initialized databases so deleted rows can be
	// reclaimed gradually without a blocking full VACUUM.
	if err := db.Exec("PRAGMA auto_vacuum = INCREMENTAL").Error; err != nil {
		return err
	}

	return nil
}

// MaintainSQLiteStorage reclaims up to maxPages freelist pages incrementally and runs a
// non-blocking PASSIVE WAL checkpoint so the database and WAL files stay bounded on small disks.
func MaintainSQLiteStorage(db *gorm.DB, maxPages int) error {
	if db == nil || db.Dialector == nil || db.Dialector.Name() != "sqlite" {
		return nil
	}
	if maxPages <= 0 {
		maxPages = 500
	}
	if err := db.Exec(fmt.Sprintf("PRAGMA incremental_vacuum(%d)", maxPages)).Error; err != nil {
		return err
	}
	return db.Exec("PRAGMA wal_checkpoint(PASSIVE)").Error
}

func isSQLiteDatabase(dbType string) bool {
	return config.NormalizeDatabaseType(dbType) == "sqlite"
}

func sqliteJournalMode(mode string) string {
	switch strings.ToUpper(strings.TrimSpace(mode)) {
	case "DELETE", "TRUNCATE", "PERSIST", "MEMORY", "WAL", "OFF":
		return strings.ToUpper(strings.TrimSpace(mode))
	default:
		return "WAL"
	}
}

func OpenDatabaseWithConfig(dbCfg config.DatabaseConfig) (*gorm.DB, error) {
	resolved, err := ResolveDatabaseConfig(dbCfg)
	if err != nil {
		return nil, err
	}
	return openDatabaseByType(resolved)
}

func openDatabaseByType(dbCfg config.DatabaseConfig) (*gorm.DB, error) {
	dbCfg.Type = config.NormalizeDatabaseType(dbCfg.Type)
	switch dbCfg.Type {
	case "mysql":
		return gorm.Open(gormmysql.Open(mysqlDSN(dbCfg)), &gorm.Config{DisableForeignKeyConstraintWhenMigrating: true})
	case "postgres":
		return gorm.Open(postgres.Open(postgresDSN(dbCfg)), &gorm.Config{DisableForeignKeyConstraintWhenMigrating: true})
	case "sqlite":
		return gorm.Open(sqlite.Open(sqliteDSN(dbCfg)), &gorm.Config{DisableForeignKeyConstraintWhenMigrating: true})
	default:
		return nil, fmt.Errorf("unsupported database type: %s", dbCfg.Type)
	}
}

func mysqlDSN(dbCfg config.DatabaseConfig) string {
	params := make(map[string]string)
	if charset := strings.TrimSpace(dbCfg.Charset); charset != "" {
		params["charset"] = charset
	}
	return (&mysqldriver.Config{
		User:      dbCfg.Username,
		Passwd:    dbCfg.Password,
		Net:       "tcp",
		Addr:      net.JoinHostPort(dbCfg.Host, strconv.Itoa(dbCfg.Port)),
		DBName:    dbCfg.Name,
		Params:    params,
		ParseTime: true,
		Loc:       time.Local,
	}).FormatDSN()
}

func sqliteDSN(dbCfg config.DatabaseConfig) string {
	journalMode := sqliteJournalMode(dbCfg.SQLiteJournalMode)
	busyTimeoutMS := dbCfg.SQLiteBusyTimeoutMS
	if busyTimeoutMS <= 0 {
		busyTimeoutMS = 5000
	}
	cacheSize := dbCfg.SQLiteCacheSize
	if cacheSize == 0 {
		cacheSize = -20000
	}

	params := url.Values{}
	params.Add("_pragma", "journal_mode="+journalMode)
	if journalMode == "WAL" {
		params.Add("_pragma", "synchronous=NORMAL")
	}
	params.Add("_pragma", fmt.Sprintf("busy_timeout=%d", busyTimeoutMS))
	params.Add("_pragma", fmt.Sprintf("cache_size=%d", cacheSize))
	params.Add("_pragma", "auto_vacuum=INCREMENTAL")

	path := config.ResolvePath(dbCfg.Path)
	separator := "?"
	if strings.Contains(path, "?") {
		separator = "&"
	}
	return path + separator + params.Encode()
}

func postgresDSN(dbCfg config.DatabaseConfig) string {
	sslMode := strings.ToLower(strings.TrimSpace(dbCfg.SSLMode))
	switch sslMode {
	case "disable", "allow", "prefer", "require", "verify-ca", "verify-full":
	default:
		sslMode = "require"
	}

	dsn := &url.URL{
		Scheme: "postgres",
		User:   url.UserPassword(dbCfg.Username, dbCfg.Password),
		Host:   net.JoinHostPort(dbCfg.Host, fmt.Sprintf("%d", dbCfg.Port)),
		Path:   dbCfg.Name,
	}
	query := dsn.Query()
	query.Set("sslmode", sslMode)
	dsn.RawQuery = query.Encode()
	return dsn.String()
}

func TestDatabaseConnection(dbCfg config.DatabaseConfig) error {
	db, err := OpenDatabaseWithConfig(dbCfg)
	if err != nil {
		return err
	}
	sqlDB, err := db.DB()
	if err != nil {
		return err
	}
	defer func() { _ = sqlDB.Close() }()
	return sqlDB.Ping()
}

func CreateAdminUser(username, password, email string) error {
	return createAdminUser(DB, username, password, email)
}

func createAdminUser(db *gorm.DB, username, password, email string) error {
	if db == nil {
		return errors.New("database is required")
	}
	hashedPassword, err := kit.HashPassword(password)
	if err != nil {
		return err
	}

	admin := models.User{
		Username:     username,
		PasswordHash: hashedPassword,
		Email:        email,
		Role:         models.UserRoleSuperAdmin,
	}
	return db.Create(&admin).Error
}

func HasAdminUser() (bool, error) {
	if DB == nil {
		return false, nil
	}
	var count int64
	if err := DB.Model(&models.User{}).Count(&count).Error; err != nil {
		return false, err
	}
	return count > 0, nil
}

// seedAdminUser 创建默认管理员账号
func seedAdminUser(db *gorm.DB) {
	if db == nil {
		return
	}
	var count int64
	if err := db.Model(&models.User{}).Count(&count).Error; err != nil {
		kit.Logger.Warn("failed to count admin users during bootstrap", zap.Error(err))
		return
	}

	if count == 0 {
		// 检查是否有预设的配置
		adminUser := config.GetAdminUsername()
		adminPwd := config.GetAdminPassword()
		adminEmail := config.GetAdminEmail()

		// 如果配置文件中有设置，使用配置的账号
		if adminUser != "" && adminPwd != "" {
			if err := createAdminUser(db, adminUser, adminPwd, adminEmail); err == nil {
				if config.GetLoggingLevel() == "debug" {
					kit.Logger.Info("admin user created from config", zap.String("username", adminUser))
				}
				return
			} else {
				kit.Logger.Warn("failed to create admin user during bootstrap", zap.Error(err))
				return
			}
		}

		kit.Logger.Warn("admin bootstrap skipped because admin.username or admin.password is empty")
		kit.Logger.Warn("create the first administrator through the install flow or explicit admin configuration")
	}
}
