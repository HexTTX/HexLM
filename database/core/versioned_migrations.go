/******************************************************************************
 *  File: database/core/versioned_migrations.go
 *  Description: Core database for versioned migrations, providing SchemaMigration and related types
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
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"errors"
	"fmt"
	"path"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"hexlm/database/models"
	"hexlm/internal/kit"

	"go.uber.org/zap"
	"gorm.io/gorm"
)

//go:embed migrations/sqlite/*.sql migrations/mysql/*.sql migrations/postgres/*.sql
var migrationFiles embed.FS

// SchemaMigration records an applied database migration.
type SchemaMigration struct {
	Version   int64     `gorm:"primaryKey;column:version"`
	Name      string    `gorm:"size:190;not null;column:name"`
	Checksum  string    `gorm:"size:64;not null;column:checksum"`
	AppliedAt time.Time `gorm:"column:applied_at"`
}

func (SchemaMigration) TableName() string {
	return "schema_migrations"
}

// VersionedMigration is a single embedded SQL migration.
type VersionedMigration struct {
	Version  int64
	Name     string
	Driver   string
	SQL      string
	Checksum string
}

const (
	migrationLockTimeout                                          = 30 * time.Second
	migrationLockRetryInterval                                    = 100 * time.Millisecond
	mysqlMigrationLockNamePrefix                                  = "hexlm_migrations_"
	migrationLockKey                                        int64 = 4_798_294_137_386_512_111
	migrationAlterProducts                                        = "alter table products"
	migrationAlterOrders                                          = "alter table orders"
	migrationAlterSupplyOrders                                    = "alter table supply_orders"
	migrationAlterCards                                           = "alter table cards"
	migrationAddColumnPrefix                                      = "add column "
	migrationAddCardUsageType                                     = "add column card_usage_type"
	migrationAddUnbindQuota                                       = "add column unbind_quota"
	migrationAddPermanent                                         = "add column is_permanent"
	migrationAddUnlimitedPoints                                   = "add column is_unlimited_points"
	migrationColumnCardUsageType                                  = "card_usage_type"
	migrationColumnUnbindQuota                                    = "unbind_quota"
	migrationColumnPermanent                                      = "is_permanent"
	migrationColumnUnlimitedPoints                                = "is_unlimited_points"
	migrationCreateTable                                          = "create table"
	cloudConfigReconciliationRecoveryMigrationVersion       int64 = 42
	productLegacyRestrictionRecoveryMigrationVersion        int64 = 43
	paymentChannelHistoricalPinningRecoveryMigrationVersion int64 = 44
	shopNotificationDeliveryOrderingMigrationVersion        int64 = 45
	lineDeviceSessionSettingsMigrationVersion               int64 = 46
	lineEnterpriseEnabledMigrationVersion                   int64 = 47
	lineRiskLevelMigrationVersion                           int64 = 48
	lineRebindSettingsMigrationVersion                      int64 = 49
	billingModePointsMigrationVersion                       int64 = 50
	legacyEncryptionModesMigrationVersion                   int64 = 54
	agentGrantedCfgMigrationVersion                         int64 = 56
	legacyIdentityTablesDropMigrationVersion                int64 = 58
	unlimitedPointsDropMigrationVersion                     int64 = 59
	appConfigCleanupMigrationVersion                        int64 = 60
	appClientKeysDropMigrationVersion                       int64 = 62
	rebindSwitchMigrationVersion                            int64 = 66
	deviceLabelMigrationVersion                             int64 = 67
	dogSerialMigrationVersion                               int64 = 68
	pushMessagesMigrationVersion                            int64 = 69
	legacyCodeDropMigrationVersion                          int64 = 72
	riskSignalsMigrationVersion                             int64 = 74
	orgAdminAccountsMigrationVersion                        int64 = 76
	cloudVarNotesMigrationVersion                           int64 = 78
	linkHostNotesMigrationVersion                           int64 = 79
	releaseFeedMigrationVersion                             int64 = 80
	purchasesMigrationVersion                               int64 = 81
	merchantConfigsMigrationVersion                         int64 = 83
	paymentFlowMigrationVersion                             int64 = 84
	reconRunsMigrationVersion                               int64 = 85
	storeLinksMigrationVersion                              int64 = 86
	storeCheckoutMigrationVersion                           int64 = 87
	storeNoticesMigrationVersion                            int64 = 88
	refundAsksMigrationVersion                              int64 = 89
	agentTermsMigrationVersion                              int64 = 90
	commissionRecordsMigrationVersion                       int64 = 91
	agentPeriodsMigrationVersion                            int64 = 92
	promotionsMigrationVersion                              int64 = 93
	alertChannelsMigrationVersion                           int64 = 94
	userLevelsMigrationVersion                              int64 = 96
	purchasePerksMigrationVersion                           int64 = 97
	invitesMigrationVersion                                 int64 = 98
	appealsMigrationVersion                                 int64 = 99
	orgProvidersMigrationVersion                            int64 = 100
	funcCredentialsMigrationVersion                         int64 = 101
	dataHostMigrationVersion                                int64 = 102
	jwtKeyringsMigrationVersion                             int64 = 103
	consoleMFAMigrationVersion                              int64 = 104
	hotQueryIndexesMigrationVersion                         int64 = 105
	reissueAppDeviceIndexMigrationVersion                   int64 = 106
	inviteRewardTriggerPurchaseMigrationVersion             int64 = 107
	shopProductMaximumQuantityMigrationVersion              int64 = 32
)

// legacyCloudStorageTable is the old storage index, dropped by 000102; older steps name it by table.
const legacyCloudStorageTable = "cloud_storage"

var historicalMigrationChecksums = map[string]map[int64]map[string]struct{}{
	"sqlite": {
		25: {
			"b6c0ac7f3b440b2d25535d58c61213b1d1bde0c97af6b07bb1df1ca22e22a876": {},
		},
		shopProductMaximumQuantityMigrationVersion: {
			"390b6d3ec61b407cfe3cf2d8e80baa239da5f480593d4a2db016ae46c5132f6e": {},
		},
	},
	"mysql": {
		22: {
			"eb30331db7a987b1b41e2b0d9b7bfd5d13914614f8ed154c43cea89f5bce1589": {},
		},
		25: {
			"08d8e6e01bccf1c86295a0c274c95c04fcd1e48be659bc1d232419ac3f362e34": {},
		},
		shopProductMaximumQuantityMigrationVersion: {
			"ac970af5d2776f1c9cea23a3d6d7a236344b6362febaf882f5aad9f423772d38": {},
		},
	},
	"postgres": {
		25: {
			"bb1562fa0bdeb78d2d5bbd4482593679f966ef28fe58094f863011c796ef52a5": {},
		},
		shopProductMaximumQuantityMigrationVersion: {
			"390b6d3ec61b407cfe3cf2d8e80baa239da5f480593d4a2db016ae46c5132f6e": {},
		},
	},
}

// LoadVersionedMigrations loads embedded SQL migrations for the requested driver.
func LoadVersionedMigrations(driver string) ([]VersionedMigration, error) {
	driver = normalizeMigrationDriver(driver)
	dir := path.Join("migrations", driver)
	entries, err := migrationFiles.ReadDir(dir)
	if err != nil {
		return nil, fmt.Errorf("read migrations: %w", err)
	}

	migrations := make([]VersionedMigration, 0, len(entries))
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".sql") {
			continue
		}
		version, name, err := parseMigrationFilename(entry.Name())
		if err != nil {
			return nil, err
		}
		content, err := migrationFiles.ReadFile(path.Join(dir, entry.Name()))
		if err != nil {
			return nil, fmt.Errorf("read migration %s: %w", entry.Name(), err)
		}
		sql := string(content)
		migrations = append(migrations, VersionedMigration{
			Version:  version,
			Name:     name,
			Driver:   driver,
			SQL:      sql,
			Checksum: migrationChecksum(sql),
		})
	}

	sort.Slice(migrations, func(i, j int) bool {
		return migrations[i].Version < migrations[j].Version
	})
	return migrations, nil
}

// ApplyVersionedMigrations applies all pending embedded migrations.
func ApplyVersionedMigrations(db *gorm.DB, driver string) error {
	migrations, err := LoadVersionedMigrations(driver)
	if err != nil {
		return err
	}

	driver = normalizeMigrationDriver(driver)
	return withVersionedMigrationLock(db, driver, func(lockedDB *gorm.DB) error {
		return applyVersionedMigrationsLocked(lockedDB, migrations, driver)
	})
}

func applyVersionedMigrationsLocked(db *gorm.DB, migrations []VersionedMigration, driver string) error {
	if err := ensureSchemaMigrationsTable(db); err != nil {
		return err
	}
	return applyPendingVersionedMigrations(db, migrations, driver)
}

func applyPendingVersionedMigrations(db *gorm.DB, migrations []VersionedMigration, driver string) error {
	normalizedDriver := normalizeMigrationDriver(driver)
	for _, migration := range migrations {
		if err := applyPendingVersionedMigration(db, migration, normalizedDriver); err != nil {
			return err
		}
	}
	return nil
}

func applyPendingVersionedMigration(db *gorm.DB, migration VersionedMigration, driver string) error {
	applied, err := getAppliedMigration(db, migration.Version)
	if err != nil {
		return err
	}
	if applied != nil {
		if !migrationChecksumMatches(driver, migration.Version, applied.Checksum, migration.Checksum) {
			return fmt.Errorf("migration %d checksum mismatch", migration.Version)
		}
		return nil
	}
	if driver == "sqlite" || (driver == "mysql" && migration.Version == cloudConfigReconciliationRecoveryMigrationVersion) {
		return applyVersionedMigrationStatements(db, migration)
	}
	return applyVersionedMigration(db, migration)
}

func withVersionedMigrationLock(db *gorm.DB, driver string, run func(*gorm.DB) error) error {
	switch normalizeMigrationDriver(driver) {
	case "mysql":
		return withMySQLVersionedMigrationLock(db, run)
	case "postgres":
		return withPostgresVersionedMigrationLock(db, run)
	default:
		return withSQLiteVersionedMigrationLock(db, run)
	}
}

func withSQLiteVersionedMigrationLock(db *gorm.DB, run func(*gorm.DB) error) error {
	return db.Connection(func(conn *gorm.DB) (err error) {
		if err := acquireSQLiteMigrationLock(conn); err != nil {
			return err
		}

		committed := false
		defer func() {
			if !committed {
				_ = conn.Exec("ROLLBACK").Error
			}
		}()

		lockedConn := conn.Session(&gorm.Session{SkipDefaultTransaction: true})
		if err = run(lockedConn); err != nil {
			return err
		}
		if err = conn.Exec("COMMIT").Error; err != nil {
			return fmt.Errorf("commit SQLite migrations: %w", err)
		}
		committed = true
		return nil
	})
}

func acquireSQLiteMigrationLock(conn *gorm.DB) error {
	deadline := time.Now().Add(migrationLockTimeout)
	for {
		err := conn.Exec("BEGIN IMMEDIATE").Error
		if err == nil {
			return nil
		}
		if !isSQLiteMigrationLockError(err) || time.Now().After(deadline) {
			return fmt.Errorf("acquire SQLite migration lock: %w", err)
		}
		time.Sleep(migrationLockRetryInterval)
	}
}

func withMySQLVersionedMigrationLock(db *gorm.DB, run func(*gorm.DB) error) error {
	return db.Connection(func(conn *gorm.DB) (err error) {
		var databaseName string
		if err = conn.Raw("SELECT DATABASE()").Scan(&databaseName).Error; err != nil {
			return fmt.Errorf("resolve MySQL migration lock database: %w", err)
		}
		lockName, err := mysqlMigrationLockName(databaseName)
		if err != nil {
			return err
		}

		var acquired int
		if err = conn.Raw("SELECT GET_LOCK(?, ?)", lockName, int(migrationLockTimeout.Seconds())).Scan(&acquired).Error; err != nil {
			return fmt.Errorf("acquire MySQL migration lock: %w", err)
		}
		if acquired != 1 {
			return fmt.Errorf("acquire MySQL migration lock: timed out after %s", migrationLockTimeout)
		}
		defer func() {
			var released int
			if releaseErr := conn.Raw("SELECT RELEASE_LOCK(?)", lockName).Scan(&released).Error; releaseErr != nil && err == nil {
				err = fmt.Errorf("release MySQL migration lock: %w", releaseErr)
			}
		}()
		return run(conn.Session(&gorm.Session{SkipDefaultTransaction: true}))
	})
}

func mysqlMigrationLockName(databaseName string) (string, error) {
	databaseName = strings.TrimSpace(databaseName)
	if databaseName == "" {
		return "", errors.New("MySQL migration lock requires a selected database")
	}
	sum := sha256.Sum256([]byte(databaseName))
	return mysqlMigrationLockNamePrefix + hex.EncodeToString(sum[:16]), nil
}

func withPostgresVersionedMigrationLock(db *gorm.DB, run func(*gorm.DB) error) error {
	return db.Connection(func(conn *gorm.DB) (err error) {
		deadline := time.Now().Add(migrationLockTimeout)
		for {
			var acquired bool
			if err = conn.Raw("SELECT pg_try_advisory_lock(?)", migrationLockKey).Scan(&acquired).Error; err != nil {
				return fmt.Errorf("acquire PostgreSQL migration lock: %w", err)
			}
			if acquired {
				break
			}
			if time.Now().After(deadline) {
				return fmt.Errorf("acquire PostgreSQL migration lock: timed out after %s", migrationLockTimeout)
			}
			time.Sleep(migrationLockRetryInterval)
		}
		defer func() {
			var released bool
			if releaseErr := conn.Raw("SELECT pg_advisory_unlock(?)", migrationLockKey).Scan(&released).Error; releaseErr != nil && err == nil {
				err = fmt.Errorf("release PostgreSQL migration lock: %w", releaseErr)
			}
		}()
		return run(conn.Session(&gorm.Session{SkipDefaultTransaction: true}))
	})
}

func isSQLiteMigrationLockError(err error) bool {
	message := strings.ToLower(err.Error())
	return strings.Contains(message, "database is locked") || strings.Contains(message, "database is busy")
}

// CheckVersionedMigrationStatus checks whether the database is at the latest embedded migration.
func CheckVersionedMigrationStatus(db *gorm.DB, driver string) error {
	migrations, err := LoadVersionedMigrations(driver)
	if err != nil {
		return err
	}
	if len(migrations) == 0 {
		return nil
	}
	if !db.Migrator().HasTable(&SchemaMigration{}) {
		return fmt.Errorf("schema_migrations table missing; run dbmigrate before production startup")
	}

	var applied []SchemaMigration
	if err := db.Find(&applied).Error; err != nil {
		return err
	}
	appliedByVersion := make(map[int64]SchemaMigration, len(applied))
	for _, item := range applied {
		appliedByVersion[item.Version] = item
	}

	pending := make([]string, 0)
	for _, migration := range migrations {
		appliedMigration, ok := appliedByVersion[migration.Version]
		if !ok {
			pending = append(pending, fmt.Sprintf("%06d_%s", migration.Version, migration.Name))
			continue
		}
		if !migrationChecksumMatches(driver, migration.Version, appliedMigration.Checksum, migration.Checksum) {
			return fmt.Errorf("migration %d checksum mismatch", migration.Version)
		}
	}
	if len(pending) > 0 {
		return fmt.Errorf("pending database migrations: %s", strings.Join(pending, ", "))
	}
	return nil
}

func migrationChecksumMatches(driver string, version int64, appliedChecksum, currentChecksum string) bool {
	if appliedChecksum == currentChecksum {
		return true
	}
	allowedByVersion, ok := historicalMigrationChecksums[normalizeMigrationDriver(driver)]
	if !ok {
		return false
	}
	allowedChecksums, ok := allowedByVersion[version]
	if !ok {
		return false
	}
	_, ok = allowedChecksums[appliedChecksum]
	return ok
}

// LogVersionedMigrationStatus writes a startup migration status log without applying migrations.
func LogVersionedMigrationStatus(db *gorm.DB, driver string) {
	if err := CheckVersionedMigrationStatus(db, driver); err != nil {
		kit.Logger.Warn("database migration status check failed", zap.Error(err))
		return
	}
	kit.Logger.Info("database migration status is up to date")
}

func ensureSchemaMigrationsTable(db *gorm.DB) error {
	return db.AutoMigrate(&SchemaMigration{})
}

func getAppliedMigration(db *gorm.DB, version int64) (*SchemaMigration, error) {
	var applied SchemaMigration
	err := db.Model(&SchemaMigration{}).Where("version = ?", version).First(&applied).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &applied, nil
}

func applyVersionedMigration(db *gorm.DB, migration VersionedMigration) error {
	return db.Transaction(func(tx *gorm.DB) error {
		return applyVersionedMigrationStatements(tx.Session(&gorm.Session{SkipDefaultTransaction: true}), migration)
	})
}

func applyVersionedMigrationStatements(db *gorm.DB, migration VersionedMigration) error {
	sql := strings.TrimSpace(migration.SQL)
	if sql != "" {
		for _, statement := range splitMigrationStatements(sql) {
			if skipAlreadyAppliedMigrationStatement(db, migration, statement) {
				continue
			}
			if err := db.Exec(statement).Error; err != nil {
				return fmt.Errorf("apply migration %d %s: %w", migration.Version, migration.Name, err)
			}
		}
	}
	if err := runVersionedMigrationPostApply(db, migration); err != nil {
		return fmt.Errorf("complete migration %d %s: %w", migration.Version, migration.Name, err)
	}
	return db.Model(&SchemaMigration{}).Create(&SchemaMigration{
		Version:   migration.Version,
		Name:      migration.Name,
		Checksum:  migration.Checksum,
		AppliedAt: time.Now(),
	}).Error
}

// retiredCommerceTables are the old shop and order tables that 000081 drops. Their models are
// gone, so a new install never has them.
var retiredCommerceTables = []string{
	"products", "product_legacy_limit_review_cases", "product_legacy_restriction_migration_audits",
	"orders", "order_audit_logs", "order_fulfillments", "order_fulfillment_reconciliation_cases",
	"order_paid_time_reconciliation_cases", "supply_orders", "promotions", "promotion_usages",
	"sales_records", "balance_logs", "shop_order_accesses", "shop_order_sessions",
	"shop_order_password_failures", "shop_payment_receipts", "shop_notification_deliveries",
	"shop_notification_delivery_sequences", "payment_limit_buckets", "payment_limit_reservations",
	"payment_reconciliation_states", "payment_channel_reconciliation_cases", "refunds",
	"refund_reconciliation_cases", "outbox_tasks",
}

// retiredTables maps every retired table to the migration that drops it.
var retiredTables = func() map[string]int64 {
	tables := map[string]int64{"payment_channels": merchantConfigsMigrationVersion}
	for _, table := range retiredCommerceTables {
		tables[table] = purchasesMigrationVersion
	}
	return tables
}()

var retiredTablePatterns = func() map[string]*regexp.Regexp {
	patterns := make(map[string]*regexp.Regexp, len(retiredTables))
	for table := range retiredTables {
		patterns[table] = regexp.MustCompile(`(^|[^a-z0-9_])` + table + `([^a-z0-9_]|$)`)
	}
	return patterns
}()

// namesMissingRetiredTable reports whether a statement of a migration older than the one that
// drops a retired table names that table while this database does not have it. Such a statement
// only ever served the retired feature: on a new install it would build a table a later migration
// drops again, or fail on one that was never made, so it is skipped. A database that still has
// the table runs it as before.
func namesMissingRetiredTable(db *gorm.DB, migration VersionedMigration, normalized string) bool {
	for table, droppedBy := range retiredTables {
		if migration.Version < droppedBy && retiredTablePatterns[table].MatchString(normalized) && !db.Migrator().HasTable(table) {
			return true
		}
	}
	return false
}

func skipAlreadyAppliedMigrationStatement(db *gorm.DB, migration VersionedMigration, statement string) bool {
	normalized := strings.ToLower(strings.Join(strings.Fields(statement), " "))
	if namesMissingRetiredTable(db, migration, normalized) {
		return true
	}
	if migration.Version == 6 && normalizeMigrationDriver(migration.Driver) == "mysql" {
		switch {
		case strings.Contains(normalized, "create unique index idx_client_config_nonces_app_hash"):
			return db.Migrator().HasIndex("client_config_nonces", "idx_client_config_nonces_app_hash")
		case strings.Contains(normalized, "create index idx_client_config_nonces_expires_at"):
			return db.Migrator().HasIndex("client_config_nonces", "idx_client_config_nonces_expires_at")
		}
	}

	if migration.Version == 8 {
		return skipMigration8Statement(db, migration, normalized)
	}

	return skipMigrationStatementByVersion(db, migration, normalized)
}

type migrationStatementSkipper func(db *gorm.DB, migration VersionedMigration, normalized string) bool

var migrationStatementSkippers = map[int64]migrationStatementSkipper{
	paymentChannelHistoricalPinningRecoveryMigrationVersion: skipRecentMigrationStatement,
	shopNotificationDeliveryOrderingMigrationVersion:        skipRecentMigrationStatement,
	lineDeviceSessionSettingsMigrationVersion:               skipRecentMigrationStatement,
	lineEnterpriseEnabledMigrationVersion:                   skipRecentMigrationStatement,
	lineRiskLevelMigrationVersion:                           skipRecentMigrationStatement,
	lineRebindSettingsMigrationVersion:                      skipRecentMigrationStatement,
	billingModePointsMigrationVersion:                       skipRecentMigrationStatement,
	legacyEncryptionModesMigrationVersion:                   skipRecentMigrationStatement,
	agentGrantedCfgMigrationVersion:                         skipRecentMigrationStatement,
	legacyIdentityTablesDropMigrationVersion:                skipRecentMigrationStatement,
	unlimitedPointsDropMigrationVersion:                     skipRecentMigrationStatement,
	appConfigCleanupMigrationVersion:                        skipRecentMigrationStatement,
	appClientKeysDropMigrationVersion:                       skipRecentMigrationStatement,
	rebindSwitchMigrationVersion:                            skipRecentMigrationStatement,
	deviceLabelMigrationVersion:                             skipRecentMigrationStatement,
	dogSerialMigrationVersion:                               skipRecentMigrationStatement,
	pushMessagesMigrationVersion:                            skipRecentMigrationStatement,
	legacyCodeDropMigrationVersion:                          skipRecentMigrationStatement,
	riskSignalsMigrationVersion:                             skipRecentMigrationStatement,
	orgAdminAccountsMigrationVersion:                        skipRecentMigrationStatement,
	cloudVarNotesMigrationVersion:                           skipRecentMigrationStatement,
	linkHostNotesMigrationVersion:                           skipRecentMigrationStatement,
	releaseFeedMigrationVersion:                             skipRecentMigrationStatement,
	purchasesMigrationVersion:                               skipRecentMigrationStatement,
	merchantConfigsMigrationVersion:                         skipRecentMigrationStatement,
	paymentFlowMigrationVersion:                             skipRecentMigrationStatement,
	reconRunsMigrationVersion:                               skipRecentMigrationStatement,
	storeLinksMigrationVersion:                              skipRecentMigrationStatement,
	storeCheckoutMigrationVersion:                           skipRecentMigrationStatement,
	agentTermsMigrationVersion:                              skipRecentMigrationStatement,
	promotionsMigrationVersion:                              skipRecentMigrationStatement,
	alertChannelsMigrationVersion:                           skipRecentMigrationStatement,
	userLevelsMigrationVersion:                              skipRecentMigrationStatement,
	purchasePerksMigrationVersion:                           skipRecentMigrationStatement,
	invitesMigrationVersion:                                 skipRecentMigrationStatement,
	appealsMigrationVersion:                                 skipRecentMigrationStatement,
	orgProvidersMigrationVersion:                            skipRecentMigrationStatement,
	funcCredentialsMigrationVersion:                         skipRecentMigrationStatement,
	dataHostMigrationVersion:                                skipRecentMigrationStatement,
	jwtKeyringsMigrationVersion:                             skipRecentMigrationStatement,
	consoleMFAMigrationVersion:                              skipRecentMigrationStatement,
	hotQueryIndexesMigrationVersion:                         skipRecentMigrationStatement,
	reissueAppDeviceIndexMigrationVersion:                   skipRecentMigrationStatement,
	inviteRewardTriggerPurchaseMigrationVersion:             skipRecentMigrationStatement,
	productLegacyRestrictionRecoveryMigrationVersion:        skipRecentMigrationStatement,
	cloudConfigReconciliationRecoveryMigrationVersion:       skipRecentMigrationStatement,
	40: skipRecentMigrationStatement,
	38: skipRecentMigrationStatement,
	39: skipRecentMigrationStatement,
	36: skipRecentMigrationStatement,
	35: skipRecentMigrationStatement,
	34: skipRecentMigrationStatement,
	33: skipRecentMigrationStatement,
	32: skipRecentMigrationStatement,
	31: skipRecentMigrationStatement,
	30: skipCommerceMigrationStatement,
	25: skipCommerceMigrationStatement,
	24: skipCommerceMigrationStatement,
	26: skipCommerceMigrationStatement,
	27: skipCommerceMigrationStatement,
	28: skipCommerceMigrationStatement,
	29: skipCommerceMigrationStatement,
	22: skipCommerceMigrationStatement,
	21: skipCommerceMigrationStatement,
	20: skipCommerceMigrationStatement,
	19: skipIndexesMigrationStatement,
	18: skipIndexesMigrationStatement,
	16: skipIndexesMigrationStatement,
	15: skipIndexesMigrationStatement,
	14: skipIndexesMigrationStatement,
	13: skipIndexesMigrationStatement,
	12: skipIndexesMigrationStatement,
	11: skipIndexesMigrationStatement,
	10: skipIndexesMigrationStatement,
	9:  skipIndexesMigrationStatement,
	2:  skipFoundationalMigrationStatement,
	3:  skipFoundationalMigrationStatement,
	4:  skipFoundationalMigrationStatement,
	5:  skipFoundationalMigrationStatement,
	7:  skipFoundationalMigrationStatement,
}

func skipMigrationStatementByVersion(db *gorm.DB, migration VersionedMigration, normalized string) bool {
	skipper, ok := migrationStatementSkippers[migration.Version]
	return ok && skipper(db, migration, normalized)
}

func skipRecentMigrationStatement(db *gorm.DB, migration VersionedMigration, normalized string) bool {
	skipper, ok := recentMigrationStatementSkippers[migration.Version]
	return ok && skipper(db, normalized)
}

type normalizedMigrationStatementSkipper func(db *gorm.DB, normalized string) bool

var recentMigrationStatementSkippers = map[int64]normalizedMigrationStatementSkipper{
	paymentChannelHistoricalPinningRecoveryMigrationVersion: skipMigration44Statement,
	shopNotificationDeliveryOrderingMigrationVersion:        skipMigration45Statement,
	lineDeviceSessionSettingsMigrationVersion:               skipMigration46Statement,
	lineEnterpriseEnabledMigrationVersion:                   skipMigration47Statement,
	lineRiskLevelMigrationVersion:                           skipMigration48Statement,
	lineRebindSettingsMigrationVersion:                      skipMigration49Statement,
	billingModePointsMigrationVersion:                       skipMigration50Statement,
	legacyEncryptionModesMigrationVersion:                   skipMigration54Statement,
	agentGrantedCfgMigrationVersion:                         skipMigration56Statement,
	legacyIdentityTablesDropMigrationVersion:                skipMigration58Statement,
	unlimitedPointsDropMigrationVersion:                     skipMigration59Statement,
	appConfigCleanupMigrationVersion:                        skipColumnPresenceStatement,
	appClientKeysDropMigrationVersion:                       skipColumnPresenceStatement,
	rebindSwitchMigrationVersion:                            skipColumnPresenceStatement,
	deviceLabelMigrationVersion:                             skipColumnPresenceStatement,
	dogSerialMigrationVersion:                               skipMigration68Statement,
	pushMessagesMigrationVersion:                            skipMigration69Statement,
	legacyCodeDropMigrationVersion:                          skipMigration72Statement,
	riskSignalsMigrationVersion:                             skipMigration74Statement,
	orgAdminAccountsMigrationVersion:                        skipMigration76Statement,
	cloudVarNotesMigrationVersion:                           skipColumnPresenceStatement,
	linkHostNotesMigrationVersion:                           skipColumnPresenceStatement,
	releaseFeedMigrationVersion:                             skipMigration80Statement,
	purchasesMigrationVersion:                               skipColumnPresenceStatement,
	merchantConfigsMigrationVersion:                         skipColumnPresenceStatement,
	paymentFlowMigrationVersion:                             skipMigration84Statement,
	reconRunsMigrationVersion:                               skipColumnPresenceStatement,
	storeLinksMigrationVersion:                              skipColumnPresenceStatement,
	storeCheckoutMigrationVersion:                           skipMigration87Statement,
	agentTermsMigrationVersion:                              skipMigration90Statement,
	promotionsMigrationVersion:                              skipMigration93Statement,
	alertChannelsMigrationVersion:                           skipMigration94Statement,
	userLevelsMigrationVersion:                              skipColumnPresenceStatement,
	purchasePerksMigrationVersion:                           skipColumnPresenceStatement,
	invitesMigrationVersion:                                 skipMigration98Statement,
	appealsMigrationVersion:                                 skipColumnPresenceStatement,
	orgProvidersMigrationVersion:                            skipColumnPresenceStatement,
	funcCredentialsMigrationVersion:                         skipColumnPresenceStatement,
	dataHostMigrationVersion:                                skipMigration102Statement,
	jwtKeyringsMigrationVersion:                             skipColumnPresenceStatement,
	consoleMFAMigrationVersion:                              skipColumnPresenceStatement,
	hotQueryIndexesMigrationVersion:                         skipMigration105Statement,
	reissueAppDeviceIndexMigrationVersion:                   skipMigration106Statement,
	inviteRewardTriggerPurchaseMigrationVersion:             skipMigration107Statement,
	productLegacyRestrictionRecoveryMigrationVersion:        skipMigration43Statement,
	cloudConfigReconciliationRecoveryMigrationVersion:       skipMigration42Statement,
	40: skipMigration40Statement,
	39: skipMigration39Statement,
	38: skipMigration38Statement,
	36: skipMigration36Statement,
	35: skipMigration35Statement,
	34: skipMigration34Statement,
	33: skipMigration33Statement,
	32: skipMigration32Statement,
	31: skipMigration31Statement,
}

func skipMigration44Statement(db *gorm.DB, normalized string) bool {
	if !db.Migrator().HasTable("orders") ||
		!db.Migrator().HasTable("payment_channels") ||
		!db.Migrator().HasTable("payment_channel_reconciliation_cases") {
		return true
	}
	for _, column := range []string{"order_id", "app_id", "order_no", "payment_method", "payment_channel_id", "created_at", "paid_at"} {
		if !db.Migrator().HasColumn("orders", column) {
			return true
		}
	}
	for _, column := range []string{"id", "user_id", "code", "created_at", "deleted_at"} {
		if !db.Migrator().HasColumn("payment_channels", column) {
			return true
		}
	}
	if strings.Contains(normalized, "join apps") || strings.Contains(normalized, "from apps") {
		return !db.Migrator().HasTable("apps")
	}
	return false
}

func skipMigration45Statement(db *gorm.DB, normalized string) bool {
	switch {
	case strings.Contains(normalized, "alter table shop_notification_deliveries add column generation_sequence"):
		return db.Migrator().HasColumn("shop_notification_deliveries", "generation_sequence")
	case strings.Contains(normalized, migrationCreateTable) && strings.Contains(normalized, "shop_notification_delivery_sequences"):
		return db.Migrator().HasTable("shop_notification_delivery_sequences")
	case strings.Contains(normalized, "idx_shop_notification_deliveries_generation"):
		return db.Migrator().HasIndex("shop_notification_deliveries", "idx_shop_notification_deliveries_generation")
	default:
		return false
	}
}

// migration46AppColumns lists the per-line device and session columns added
// by 000046. AutoMigrate may create them before the versioned baseline runs,
// so each ADD COLUMN is skipped when the column already exists.
var migration46AppColumns = []string{
	"device_quota", "session_quota", "reissue_ttl_seconds",
	"rate_limit_rate", "grace_window_seconds", "pin_policy",
}

func skipMigration46Statement(db *gorm.DB, normalized string) bool {
	if !strings.HasPrefix(normalized, "alter table apps add column ") {
		return false
	}
	if !db.Migrator().HasTable(&models.App{}) {
		return true
	}
	for _, column := range migration46AppColumns {
		if strings.HasPrefix(normalized, "alter table apps "+migrationAddColumnPrefix+column+" ") {
			return db.Migrator().HasColumn(&models.App{}, column)
		}
	}
	return false
}

// skipMigration47Statement skips the enterprise_enabled column when the apps
// table is missing or AutoMigrate already created the column.
func skipMigration47Statement(db *gorm.DB, normalized string) bool {
	if !strings.HasPrefix(normalized, "alter table apps "+migrationAddColumnPrefix+"enterprise_enabled ") {
		return false
	}
	if !db.Migrator().HasTable(&models.App{}) {
		return true
	}
	return db.Migrator().HasColumn(&models.App{}, "enterprise_enabled")
}

// skipMigration48Statement skips the risk_level column when the apps table is
// missing or AutoMigrate already created the column.
func skipMigration48Statement(db *gorm.DB, normalized string) bool {
	if !strings.HasPrefix(normalized, "alter table apps "+migrationAddColumnPrefix+"risk_level ") {
		return false
	}
	if !db.Migrator().HasTable(&models.App{}) {
		return true
	}
	return db.Migrator().HasColumn(&models.App{}, "risk_level")
}

// migration49AppColumns lists the per-line rebind and multi-device overflow
// columns added by 000049.
// AutoMigrate may create them before the versioned baseline runs, so each ADD
// COLUMN is skipped when the column already exists.
var migration49AppColumns = []string{
	"free_rebind_quota", "rebind_reset_count", "rebind_reset_unit",
	"rebind_overflow", "rebind_cost_points", "rebind_cost_seconds",
	"device_overflow", "device_switch_count", "device_switch_unit", "rebind_strategy",
}

func skipMigration49Statement(db *gorm.DB, normalized string) bool {
	if !strings.HasPrefix(normalized, "alter table apps add column ") {
		return false
	}
	if !db.Migrator().HasTable(&models.App{}) {
		return true
	}
	for _, column := range migration49AppColumns {
		if strings.HasPrefix(normalized, "alter table apps "+migrationAddColumnPrefix+column+" ") {
			return db.Migrator().HasColumn(&models.App{}, column)
		}
	}
	return false
}

// skipMigration50Statement skips the billing_mode rewrite when the apps table or its
// billing_mode column does not exist yet; the UPDATE itself is safe to repeat.
func skipMigration50Statement(db *gorm.DB, normalized string) bool {
	if !strings.HasPrefix(normalized, "update apps set billing_mode ") {
		return false
	}
	if !db.Migrator().HasTable(&models.App{}) {
		return true
	}
	return !db.Migrator().HasColumn(&models.App{}, "billing_mode")
}

// skipMigration56Statement skips the granted_cfg column when the agents table is
// missing or AutoMigrate already created the column.
func skipMigration56Statement(db *gorm.DB, normalized string) bool {
	if !strings.HasPrefix(normalized, "alter table agents "+migrationAddColumnPrefix+"granted_cfg ") {
		return false
	}
	if !db.Migrator().HasTable(&models.Agent{}) {
		return true
	}
	return db.Migrator().HasColumn(&models.Agent{}, "granted_cfg")
}

// skipMigration58Statement keeps the legacy table drop idempotent: MySQL has no IF EXISTS for
// dropping columns and indexes, and AutoMigrate adds redeem_code_id and its index before this runs.
func skipMigration58Statement(db *gorm.DB, normalized string) bool {
	migrator := db.Migrator()
	switch {
	case strings.HasPrefix(normalized, "drop index") && strings.Contains(normalized, "idx_session_settlement"):
		return !migrator.HasTable("sessions") || !migrator.HasIndex("sessions", "idx_session_settlement")
	case strings.HasPrefix(normalized, "alter table sessions drop column"):
		return !migrator.HasTable("sessions") || !migrator.HasColumn("sessions", "last_settled_at")
	case strings.HasPrefix(normalized, "alter table supply_orders drop column"):
		return !migrator.HasTable("supply_orders") || !migrator.HasColumn("supply_orders", "cards")
	case strings.HasPrefix(normalized, "alter table order_fulfillments add column"):
		return !migrator.HasTable("order_fulfillments") || migrator.HasColumn("order_fulfillments", "redeem_code_id")
	case strings.HasPrefix(normalized, "update order_fulfillments"):
		return !migrator.HasTable("order_fulfillments") || !migrator.HasColumn("order_fulfillments", "card_id")
	case strings.HasPrefix(normalized, "drop index") && strings.Contains(normalized, "idx_order_fulfillment_card"):
		return !migrator.HasTable("order_fulfillments") || !migrator.HasIndex("order_fulfillments", "idx_order_fulfillment_card")
	case strings.Contains(normalized, "create unique index") && strings.Contains(normalized, "idx_order_fulfillment_redeem_code"):
		return !migrator.HasTable("order_fulfillments") || migrator.HasIndex("order_fulfillments", "idx_order_fulfillment_redeem_code")
	case strings.HasPrefix(normalized, "alter table order_fulfillments drop column"):
		return !migrator.HasTable("order_fulfillments") || !migrator.HasColumn("order_fulfillments", "card_id")
	}
	return false
}

// skipMigration54Statement skips normalizing encryption modes once 000062 has dropped the column,
// which a new install never had.
func skipMigration54Statement(db *gorm.DB, _ string) bool {
	return !db.Migrator().HasTable("apps") || !db.Migrator().HasColumn("apps", "encryption_mode")
}

// skipMigration59Statement skips dropping the unlimited-points flag from a table that no longer has it.
func skipMigration59Statement(db *gorm.DB, normalized string) bool {
	for _, table := range []string{"products", "orders", "supply_orders"} {
		if strings.HasPrefix(normalized, "alter table "+table+" drop column") {
			return !db.Migrator().HasTable(table) || !db.Migrator().HasColumn(table, migrationColumnUnlimitedPoints)
		}
	}
	return false
}

// skipColumnPresenceStatement keeps column additions and drops idempotent (000060, 000062):
// AutoMigrate adds new columns before the migration runs, and a new install never had the
// dropped ones.
func skipColumnPresenceStatement(db *gorm.DB, normalized string) bool {
	normalized = strings.Replace(normalized, " if not exists ", " ", 1)
	normalized = strings.Replace(normalized, " if exists ", " ", 1)
	fields := strings.Fields(normalized)
	if len(fields) < 6 || fields[0] != "alter" || fields[1] != "table" || fields[4] != "column" {
		return false
	}
	table, column := fields[2], strings.TrimSuffix(fields[5], ";")
	if !db.Migrator().HasTable(table) {
		return true
	}
	switch fields[3] {
	case "add":
		return db.Migrator().HasColumn(table, column)
	case "drop":
		return !db.Migrator().HasColumn(table, column)
	}
	return false
}

// skipMigration84Statement skips the purchase columns and the order number index where
// AutoMigrate already made them; MySQL cannot say IF NOT EXISTS for an index.
func skipMigration84Statement(db *gorm.DB, normalized string) bool {
	if strings.Contains(normalized, "create unique index") && strings.Contains(normalized, "idx_purchases_out_trade_no") {
		return !db.Migrator().HasTable("purchases") || db.Migrator().HasIndex("purchases", "idx_purchases_out_trade_no")
	}
	return skipColumnPresenceStatement(db, normalized)
}

// skipMigration90Statement skips the agent columns and the upline index where AutoMigrate already
// made them, and the old columns where they are gone; MySQL cannot say IF NOT EXISTS for an index.
func skipMigration90Statement(db *gorm.DB, normalized string) bool {
	if strings.Contains(normalized, "create index") && strings.Contains(normalized, "idx_agents_parent_agent_id") {
		return !db.Migrator().HasTable("agents") || db.Migrator().HasIndex("agents", "idx_agents_parent_agent_id")
	}
	return skipColumnPresenceStatement(db, normalized)
}

// skipMigration93Statement skips the purchase columns and their coupon index where AutoMigrate
// already made them; MySQL cannot say IF NOT EXISTS for an index.
func skipMigration93Statement(db *gorm.DB, normalized string) bool {
	if strings.Contains(normalized, "create index") && strings.Contains(normalized, "idx_purchases_coupon") {
		return !db.Migrator().HasTable("purchases") || db.Migrator().HasIndex("purchases", "idx_purchases_coupon")
	}
	return skipColumnPresenceStatement(db, normalized)
}

// skipMigration98Statement skips the invite columns and the end_users indexes where AutoMigrate
// already made them; MySQL cannot say IF NOT EXISTS for an index.
func skipMigration98Statement(db *gorm.DB, normalized string) bool {
	for _, index := range []string{"idx_end_users_app_invite", "idx_end_users_invited_by"} {
		if strings.Contains(normalized, " index ") && strings.Contains(normalized, index) {
			return !db.Migrator().HasTable("end_users") || db.Migrator().HasIndex("end_users", index)
		}
	}
	return skipColumnPresenceStatement(db, normalized)
}

// skipMigration94Statement copies the old webhook channel tables into the alert tables only where
// the old ones remain and the copy has not run yet; a new install never had them.
func skipMigration94Statement(db *gorm.DB, normalized string) bool {
	for _, move := range []struct{ to, from, column string }{
		{"alert_channels", "webhook_channels", "last_error"},
		{"alert_deliveries", "webhook_deliveries", "error_message"},
	} {
		if !strings.HasPrefix(normalized, "insert into "+move.to+" ") {
			continue
		}
		// A table the old models never fully made (a partial legacy table) has nothing to carry.
		if !db.Migrator().HasTable(move.from) || !db.Migrator().HasColumn(move.from, "created_by") && move.from == "webhook_channels" ||
			!db.Migrator().HasColumn(move.from, move.column) || !db.Migrator().HasColumn(move.from, "updated_at") {
			return true
		}
		var copied int64
		return db.Table(move.to).Count(&copied).Error == nil && copied > 0
	}
	return false
}

// skipMigration87Statement skips the store checkout columns and their two indexes where AutoMigrate
// already made them; MySQL cannot say IF NOT EXISTS for an index.
func skipMigration87Statement(db *gorm.DB, normalized string) bool {
	for _, index := range []string{"idx_purchases_return_ticket", "idx_purchases_next_attempt"} {
		if strings.Contains(normalized, "create ") && strings.Contains(normalized, " index ") && strings.Contains(normalized, index) {
			return !db.Migrator().HasTable("purchases") || db.Migrator().HasIndex("purchases", index)
		}
	}
	return skipColumnPresenceStatement(db, normalized)
}

// skipMigration68Statement skips the dog serial columns and their index where AutoMigrate already
// made them.
func skipMigration68Statement(db *gorm.DB, normalized string) bool {
	if strings.Contains(normalized, "idx_credentials_app_dog_serial") {
		return !db.Migrator().HasTable("credentials") || db.Migrator().HasIndex("credentials", "idx_credentials_app_dog_serial")
	}
	return skipColumnPresenceStatement(db, normalized)
}

// skipMigration69Statement skips the two entitlement indexes where AutoMigrate already made them;
// MySQL cannot say IF NOT EXISTS for an index. The new tables use IF NOT EXISTS themselves.
func skipMigration69Statement(db *gorm.DB, normalized string) bool {
	for _, index := range []string{"idx_entitlements_expires", "idx_entitlements_freeze"} {
		if strings.Contains(normalized, index) {
			return !db.Migrator().HasTable("entitlements") || db.Migrator().HasIndex("entitlements", index)
		}
	}
	return false
}

// skipMigration72Statement skips the stale settings cleanup where system_configs is missing; such a
// schema holds no rows to clear. The table drops use IF EXISTS themselves.
func skipMigration72Statement(db *gorm.DB, normalized string) bool {
	return strings.HasPrefix(normalized, "delete from system_configs") && !db.Migrator().HasTable("system_configs")
}

// skipMigration74Statement skips the enforcement index where AutoMigrate already made it; MySQL
// cannot say IF NOT EXISTS for an index. The signal table uses IF NOT EXISTS itself.
func skipMigration74Statement(db *gorm.DB, normalized string) bool {
	const index = "idx_enforcement_records_status_expires"
	if strings.Contains(normalized, index) {
		return !db.Migrator().HasTable("enforcement_records") || db.Migrator().HasIndex("enforcement_records", index)
	}
	return false
}

// skipMigration76Statement skips the enterprise admin column and its index where AutoMigrate
// already made them; MySQL cannot say IF NOT EXISTS for either.
func skipMigration76Statement(db *gorm.DB, normalized string) bool {
	const index = "idx_users_organization"
	if strings.Contains(normalized, index) {
		return !db.Migrator().HasTable("users") || db.Migrator().HasIndex("users", index)
	}
	return skipColumnPresenceStatement(db, normalized)
}

// skipMigration80Statement skips the code signing columns and the per-platform index where
// AutoMigrate already made them, and the per-line index where it is already gone; MySQL cannot
// say IF EXISTS for an index.
func skipMigration80Statement(db *gorm.DB, normalized string) bool {
	switch {
	case strings.Contains(normalized, "idx_versions_app_number"):
		return !db.Migrator().HasTable("versions") || !db.Migrator().HasIndex("versions", "idx_versions_app_number")
	case strings.Contains(normalized, "idx_versions_app_platform_number"):
		return !db.Migrator().HasTable("versions") || db.Migrator().HasIndex("versions", "idx_versions_app_platform_number")
	}
	return skipColumnPresenceStatement(db, normalized)
}

// skipMigration42Statement names the table rather than a model: the cloud config model is gone,
// so a new install never has the table and every statement is skipped.
func skipMigration42Statement(db *gorm.DB, normalized string) bool {
	if !db.Migrator().HasTable(legacyCloudConfigsTable) {
		return true
	}
	return strings.Contains(normalized, "alter table cloud_configs add column client_visible_key") &&
		db.Migrator().HasColumn(legacyCloudConfigsTable, "client_visible_key")
}

func skipMigration43Statement(db *gorm.DB, normalized string) bool {
	switch {
	case strings.Contains(normalized, "insert into product_legacy_limit_review_cases"):
		if !db.Migrator().HasTable("products") {
			return true
		}
		if strings.Contains(normalized, "from products as p join schema_migrations") {
			return !db.Migrator().HasColumn("products", "created_at")
		}
		return !db.Migrator().HasColumn("products", "limit_per_user")
	case strings.HasPrefix(normalized, "update supply_orders"):
		return !hasMigration43SupplyOrderContract(db)
	}
	return false
}

func hasMigration43SupplyOrderContract(db *gorm.DB) bool {
	if !db.Migrator().HasTable("supply_orders") {
		return false
	}
	for _, column := range []string{
		"status", "snapshot_status", "snapshot_source", "card_usage_type", "unbind_quota",
		"product_type", "time_value", "points_value", "is_permanent", "is_unlimited_points",
	} {
		if !db.Migrator().HasColumn("supply_orders", column) {
			return false
		}
	}
	return true
}

func skipMigration40Statement(db *gorm.DB, normalized string) bool {
	switch {
	case strings.HasPrefix(normalized, "alter table app_file_cleanup_tasks add column resource_key"):
		return !db.Migrator().HasTable(&models.AppFileCleanupTask{}) || db.Migrator().HasColumn(&models.AppFileCleanupTask{}, "resource_key")
	case strings.HasPrefix(normalized, "alter table app_file_cleanup_tasks add column resource_path"):
		return !db.Migrator().HasTable(&models.AppFileCleanupTask{}) || db.Migrator().HasColumn(&models.AppFileCleanupTask{}, "resource_path")
	case strings.HasPrefix(normalized, "alter table cloud_storage add column delete_pending"):
		return !db.Migrator().HasTable(legacyCloudStorageTable) || db.Migrator().HasColumn(legacyCloudStorageTable, "delete_pending")
	case strings.Contains(normalized, "drop index") && strings.Contains(normalized, "idx_app_file_cleanup_tasks_app_resource"):
		return !db.Migrator().HasTable(&models.AppFileCleanupTask{}) || !db.Migrator().HasIndex(&models.AppFileCleanupTask{}, "idx_app_file_cleanup_tasks_app_resource")
	case strings.Contains(normalized, "create unique index idx_app_file_cleanup_tasks_app_resource"):
		return !db.Migrator().HasTable(&models.AppFileCleanupTask{}) || db.Migrator().HasIndex(&models.AppFileCleanupTask{}, "idx_app_file_cleanup_tasks_app_resource")
	}
	return false
}

// skipMigration38Statement names the tables rather than models: verification codes and their
// delivery locks were dropped by 000072, so a new install never has verification_codes.
func skipMigration38Statement(db *gorm.DB, normalized string) bool {
	switch {
	case strings.Contains(normalized, migrationCreateTable) && strings.Contains(normalized, "verification_code_delivery_locks"):
		return db.Migrator().HasTable("verification_code_delivery_locks")
	case strings.HasPrefix(normalized, "alter table verification_codes add column status"):
		return !db.Migrator().HasTable("verification_codes") || db.Migrator().HasColumn("verification_codes", "status")
	case strings.HasPrefix(normalized, "alter table verification_codes add column delivery_error"):
		return !db.Migrator().HasTable("verification_codes") || db.Migrator().HasColumn("verification_codes", "delivery_error")
	}
	return false
}

func skipMigration39Statement(db *gorm.DB, normalized string) bool {
	// app_versions is gone from the models; migration 64 drops the table.
	if strings.Contains(normalized, "delete from app_versions") {
		return !db.Migrator().HasTable("app_versions")
	}
	if strings.Contains(normalized, "create unique index idx_app_versions_app_version") {
		return !db.Migrator().HasTable("app_versions") || db.Migrator().HasIndex("app_versions", "idx_app_versions_app_version")
	}
	return false
}

func skipMigration36Statement(db *gorm.DB, normalized string) bool {
	return strings.HasPrefix(normalized, "alter table shop_order_accesses add column recovery_code_last_sent_at") &&
		(!db.Migrator().HasTable("shop_order_accesses") || db.Migrator().HasColumn("shop_order_accesses", "recovery_code_last_sent_at"))
}

func skipMigration35Statement(db *gorm.DB, normalized string) bool {
	switch {
	case strings.HasPrefix(normalized, "alter table mcp_tokens add column owner_type"):
		return !db.Migrator().HasTable(&models.MCPToken{}) || db.Migrator().HasColumn(&models.MCPToken{}, "owner_type")
	case strings.Contains(normalized, "idx_mcp_tokens_owner_type_created"):
		return !db.Migrator().HasTable(&models.MCPToken{}) || db.Migrator().HasIndex(&models.MCPToken{}, "idx_mcp_tokens_owner_type_created")
	}
	return false
}

func skipMigration34Statement(db *gorm.DB, normalized string) bool {
	switch {
	case strings.Contains(normalized, migrationCreateTable) && strings.Contains(normalized, "mcp_tokens"):
		return db.Migrator().HasTable(&models.MCPToken{})
	case strings.Contains(normalized, "idx_mcp_tokens_prefix"):
		return !db.Migrator().HasTable(&models.MCPToken{}) || db.Migrator().HasIndex(&models.MCPToken{}, "idx_mcp_tokens_prefix")
	case strings.Contains(normalized, "idx_mcp_tokens_token_hash"):
		return !db.Migrator().HasTable(&models.MCPToken{}) || db.Migrator().HasIndex(&models.MCPToken{}, "idx_mcp_tokens_token_hash")
	case strings.Contains(normalized, "idx_mcp_tokens_owner_created"):
		return !db.Migrator().HasTable(&models.MCPToken{}) || db.Migrator().HasIndex(&models.MCPToken{}, "idx_mcp_tokens_owner_created")
	case strings.Contains(normalized, "idx_mcp_tokens_expiry"):
		return !db.Migrator().HasTable(&models.MCPToken{}) || db.Migrator().HasIndex(&models.MCPToken{}, "idx_mcp_tokens_expiry")
	case strings.Contains(normalized, "idx_mcp_tokens_revoked_at"):
		return !db.Migrator().HasTable(&models.MCPToken{}) || db.Migrator().HasIndex(&models.MCPToken{}, "idx_mcp_tokens_revoked_at")
	}
	return false
}

func skipMigration33Statement(db *gorm.DB, normalized string) bool {
	switch {
	case strings.HasPrefix(normalized, "alter table promotions add column code_key"):
		return !db.Migrator().HasTable("promotions") || db.Migrator().HasColumn("promotions", "code_key")
	case strings.HasPrefix(normalized, "alter table promotions add column code"):
		return !db.Migrator().HasTable("promotions") || db.Migrator().HasColumn("promotions", "code")
	case strings.Contains(normalized, "create unique index idx_promotions_app_code"):
		return !db.Migrator().HasTable("promotions") || db.Migrator().HasIndex("promotions", "idx_promotions_app_code")
	}
	return false
}

func skipMigration32Statement(db *gorm.DB, normalized string) bool {
	switch {
	case strings.Contains(normalized, "insert into product_legacy_limit_review_cases"):
		return !db.Migrator().HasTable("products") || !db.Migrator().HasColumn("products", "limit_per_user")
	case strings.HasPrefix(normalized, "alter table products add column max_quantity_per_order"):
		return !db.Migrator().HasTable("products") || db.Migrator().HasColumn("products", "max_quantity_per_order")
	case strings.HasPrefix(normalized, "update products set max_quantity_per_order"):
		return !db.Migrator().HasTable("products") || !db.Migrator().HasColumn("products", "max_quantity_per_order")
	case strings.HasPrefix(normalized, "alter table products drop column limit_per_user"):
		return !db.Migrator().HasTable("products") || !db.Migrator().HasColumn("products", "limit_per_user")
	}
	return false
}

func skipMigration31Statement(db *gorm.DB, normalized string) bool {
	// AutoMigrate runs before the versioned baseline on newly initialized
	// databases. Treat every 000031 DDL statement as idempotent when that
	// column/table/index is already present, while still allowing a legacy
	// database with only the old schema to apply the missing pieces.
	switch {
	case strings.HasPrefix(normalized, "alter table orders"):
		return !db.Migrator().HasTable("orders") || hasMigration31OrderColumn(db, normalized)
	case strings.HasPrefix(normalized, "alter table refunds"):
		return !db.Migrator().HasTable("refunds") || hasMigration31RefundColumn(db, normalized)
	case strings.HasPrefix(normalized, "alter table apps"):
		return !db.Migrator().HasTable(&models.App{}) || hasMigration31AppColumn(db, normalized)
	case strings.HasPrefix(normalized, "alter table cards"):
		return !db.Migrator().HasTable("cards") || hasMigration31CardColumn(db, normalized)
	case strings.Contains(normalized, migrationCreateTable):
		return migration31TableAlreadyExists(db, normalized)
	case strings.Contains(normalized, "create unique index") || strings.Contains(normalized, "create index"):
		return migration31IndexAlreadyExists(db, normalized)
	}
	return false
}

func skipCommerceMigrationStatement(db *gorm.DB, migration VersionedMigration, normalized string) bool {
	skipper, ok := commerceMigrationStatementSkippers[migration.Version]
	return ok && skipper(db, normalized)
}

var commerceMigrationStatementSkippers = map[int64]normalizedMigrationStatementSkipper{
	30: skipMigration30Statement,
	29: skipMigration29Statement,
	28: skipMigration28Statement,
	27: skipMigration27Statement,
	26: skipMigration26Statement,
	25: skipMigration25Statement,
	24: skipMigration24Statement,
	22: skipMigration22Statement,
	21: skipMigration21Statement,
	20: skipMigration20Statement,
}

func skipMigration30Statement(db *gorm.DB, normalized string) bool {
	switch {
	case strings.Contains(normalized, migrationAlterProducts):
		return skipMigration30ProductStatement(db, normalized)
	case strings.Contains(normalized, migrationAlterOrders):
		return skipMigration30OrderStatement(db, normalized)
	case strings.Contains(normalized, migrationAlterSupplyOrders):
		return skipMigration30SupplyOrderStatement(db, normalized)
	case strings.Contains(normalized, "update supply_orders"):
		return skipMigration30SupplyOrderBackfill(db, normalized)
	}
	return false
}

func skipMigration30ProductStatement(db *gorm.DB, normalized string) bool {
	switch {
	case strings.Contains(normalized, migrationAddCardUsageType):
		return !db.Migrator().HasTable("products") || db.Migrator().HasColumn("products", migrationColumnCardUsageType)
	case strings.Contains(normalized, migrationAddUnbindQuota):
		return !db.Migrator().HasTable("products") || db.Migrator().HasColumn("products", migrationColumnUnbindQuota)
	}
	return false
}

func skipMigration30OrderStatement(db *gorm.DB, normalized string) bool {
	switch {
	case strings.Contains(normalized, migrationAddCardUsageType):
		return !db.Migrator().HasTable("orders") || db.Migrator().HasColumn("orders", migrationColumnCardUsageType)
	case strings.Contains(normalized, migrationAddUnbindQuota):
		return !db.Migrator().HasTable("orders") || db.Migrator().HasColumn("orders", migrationColumnUnbindQuota)
	}
	return false
}

func skipMigration30SupplyOrderStatement(db *gorm.DB, normalized string) bool {
	switch {
	case strings.Contains(normalized, migrationAddCardUsageType):
		return !db.Migrator().HasTable("supply_orders") || db.Migrator().HasColumn("supply_orders", migrationColumnCardUsageType)
	case strings.Contains(normalized, migrationAddUnbindQuota):
		return !db.Migrator().HasTable("supply_orders") || db.Migrator().HasColumn("supply_orders", migrationColumnUnbindQuota)
	case strings.Contains(normalized, "add column snapshot_status"):
		return !db.Migrator().HasTable("supply_orders") || db.Migrator().HasColumn("supply_orders", "snapshot_status")
	case strings.Contains(normalized, "add column snapshot_source"):
		return !db.Migrator().HasTable("supply_orders") || db.Migrator().HasColumn("supply_orders", "snapshot_source")
	}
	return false
}

func skipMigration30SupplyOrderBackfill(db *gorm.DB, normalized string) bool {
	switch {
	case strings.Contains(normalized, "legacy_product_backfill"):
		return !db.Migrator().HasTable("supply_orders") || !db.Migrator().HasTable("products")
	case strings.Contains(normalized, "manual_review"):
		return !db.Migrator().HasTable("supply_orders")
	}
	return false
}

func skipMigration25Statement(db *gorm.DB, normalized string) bool {
	switch {
	case strings.Contains(normalized, "add column payment_channel_id"):
		return !db.Migrator().HasTable("orders") || db.Migrator().HasColumn("orders", "payment_channel_id")
	case strings.Contains(normalized, "idx_orders_payment_channel_created_status"):
		return !db.Migrator().HasColumn("orders", "created_at") ||
			!db.Migrator().HasColumn("orders", "status") ||
			db.Migrator().HasIndex("orders", "idx_orders_payment_channel_created_status")
	case strings.HasPrefix(normalized, "update orders"):
		return !db.Migrator().HasTable("payment_channels")
	}
	return false
}

func skipMigration24Statement(db *gorm.DB, normalized string) bool {
	switch {
	case strings.Contains(normalized, "add column refund_order_key"):
		return !db.Migrator().HasTable("refunds") || db.Migrator().HasColumn("refunds", "refund_order_key")
	case strings.Contains(normalized, "idx_refunds_active_order"):
		return !db.Migrator().HasTable("refunds") || db.Migrator().HasIndex("refunds", "idx_refunds_active_order")
	case strings.Contains(normalized, "idx_refund_reconciliation_order"):
		return !db.Migrator().HasTable("refund_reconciliation_cases") || db.Migrator().HasIndex("refund_reconciliation_cases", "idx_refund_reconciliation_order")
	case strings.Contains(normalized, "idx_refund_reconciliation_status"):
		return !db.Migrator().HasTable("refund_reconciliation_cases") || db.Migrator().HasIndex("refund_reconciliation_cases", "idx_refund_reconciliation_status")
	}
	return false
}

func skipMigration26Statement(db *gorm.DB, normalized string) bool {
	return strings.Contains(normalized, "insert") && strings.Contains(normalized, "order_fulfillment_reconciliation_cases") &&
		(!db.Migrator().HasTable("orders") || !db.Migrator().HasTable("balance_logs"))
}

func skipMigration27Statement(db *gorm.DB, normalized string) bool {
	switch {
	case strings.Contains(normalized, "add column paid_at_unix_ms"):
		return !db.Migrator().HasTable("orders") || db.Migrator().HasColumn("orders", "paid_at_unix_ms")
	case strings.Contains(normalized, migrationCreateTable) && strings.Contains(normalized, "order_paid_time_reconciliation_cases"):
		return db.Migrator().HasTable("order_paid_time_reconciliation_cases")
	case strings.Contains(normalized, "idx_order_paid_time_reconciliation_order"):
		return !db.Migrator().HasTable("order_paid_time_reconciliation_cases") || db.Migrator().HasIndex("order_paid_time_reconciliation_cases", "idx_order_paid_time_reconciliation_order")
	case strings.Contains(normalized, "idx_order_paid_time_reconciliation_status"):
		return !db.Migrator().HasTable("order_paid_time_reconciliation_cases") || db.Migrator().HasIndex("order_paid_time_reconciliation_cases", "idx_order_paid_time_reconciliation_status")
	case strings.Contains(normalized, "insert") && strings.Contains(normalized, "order_paid_time_reconciliation_cases"):
		return !db.Migrator().HasTable("orders") ||
			!db.Migrator().HasColumn("orders", "order_id") ||
			!db.Migrator().HasColumn("orders", "order_no") ||
			!db.Migrator().HasColumn("orders", "app_id") ||
			!db.Migrator().HasColumn("orders", "paid_at") ||
			!db.Migrator().HasTable("order_paid_time_reconciliation_cases")
	}
	return false
}

func skipMigration28Statement(db *gorm.DB, normalized string) bool {
	switch {
	case strings.Contains(normalized, migrationAlterProducts) && strings.Contains(normalized, migrationAddPermanent):
		return !db.Migrator().HasTable("products") || db.Migrator().HasColumn("products", migrationColumnPermanent)
	case strings.Contains(normalized, migrationAlterOrders) && strings.Contains(normalized, migrationAddPermanent):
		return !db.Migrator().HasTable("orders") || db.Migrator().HasColumn("orders", migrationColumnPermanent)
	case strings.Contains(normalized, migrationAlterSupplyOrders) && strings.Contains(normalized, migrationAddPermanent):
		return !db.Migrator().HasTable("supply_orders") || db.Migrator().HasColumn("supply_orders", migrationColumnPermanent)
	case strings.Contains(normalized, migrationAlterCards) && strings.Contains(normalized, migrationAddPermanent):
		return !db.Migrator().HasTable("cards") || db.Migrator().HasColumn("cards", migrationColumnPermanent)
	case strings.Contains(normalized, "alter table license_users") && strings.Contains(normalized, migrationAddPermanent):
		return !db.Migrator().HasTable("license_users") || db.Migrator().HasColumn("license_users", migrationColumnPermanent)
	}
	return false
}

func skipMigration29Statement(db *gorm.DB, normalized string) bool {
	switch {
	case strings.Contains(normalized, migrationAlterProducts) && strings.Contains(normalized, migrationAddUnlimitedPoints):
		return !db.Migrator().HasTable("products") || db.Migrator().HasColumn("products", migrationColumnUnlimitedPoints)
	case strings.Contains(normalized, migrationAlterOrders) && strings.Contains(normalized, migrationAddUnlimitedPoints):
		return !db.Migrator().HasTable("orders") || db.Migrator().HasColumn("orders", migrationColumnUnlimitedPoints)
	case strings.Contains(normalized, migrationAlterSupplyOrders) && strings.Contains(normalized, "add column time_value"):
		return !db.Migrator().HasTable("supply_orders") || db.Migrator().HasColumn("supply_orders", "time_value")
	case strings.Contains(normalized, migrationAlterSupplyOrders) && strings.Contains(normalized, "add column points_value"):
		return !db.Migrator().HasTable("supply_orders") || db.Migrator().HasColumn("supply_orders", "points_value")
	case strings.Contains(normalized, migrationAlterSupplyOrders) && strings.Contains(normalized, migrationAddUnlimitedPoints):
		return !db.Migrator().HasTable("supply_orders") || db.Migrator().HasColumn("supply_orders", migrationColumnUnlimitedPoints)
	case strings.Contains(normalized, migrationAlterCards) && strings.Contains(normalized, migrationAddUnlimitedPoints):
		return !db.Migrator().HasTable("cards") || db.Migrator().HasColumn("cards", migrationColumnUnlimitedPoints)
	case strings.Contains(normalized, "alter table license_users") && strings.Contains(normalized, migrationAddUnlimitedPoints):
		return !db.Migrator().HasTable("license_users") || db.Migrator().HasColumn("license_users", migrationColumnUnlimitedPoints)
	}
	return false
}

// skipMigration22Statement names the table rather than a model: the old cloud functions were
// dropped by 000101, so a new install never has the table and the statement is skipped.
func skipMigration22Statement(db *gorm.DB, _ string) bool {
	return !db.Migrator().HasTable("cloud_functions")
}

// skipMigration21Statement names the table rather than a model: cloud pushes were dropped by
// 000070, so a new install never has the table and the statement is skipped.
func skipMigration21Statement(db *gorm.DB, normalized string) bool {
	if !db.Migrator().HasTable("cloud_pushes") {
		return true
	}
	return strings.Contains(normalized, "add column failure_reason") && db.Migrator().HasColumn("cloud_pushes", "failure_reason")
}

// skipMigration20Statement names the table rather than a model: the cloud config model is gone,
// so a new install never has the table and every statement is skipped.
func skipMigration20Statement(db *gorm.DB, normalized string) bool {
	if !db.Migrator().HasTable(legacyCloudConfigsTable) {
		return true
	}
	switch {
	case strings.Contains(normalized, "add column client_visible_key"):
		return db.Migrator().HasColumn(legacyCloudConfigsTable, "client_visible_key")
	case strings.Contains(normalized, "create unique index idx_cloud_configs_app_visible_key"):
		return db.Migrator().HasIndex(legacyCloudConfigsTable, cloudConfigVisibleKeyIndex)
	}
	return false
}

func skipIndexesMigrationStatement(db *gorm.DB, migration VersionedMigration, normalized string) bool {
	skipper, ok := indexesMigrationStatementSkippers[migration.Version]
	return ok && skipper(db, normalized)
}

var indexesMigrationStatementSkippers = map[int64]normalizedMigrationStatementSkipper{
	19: skipMigration19Statement,
	18: skipMigration18Statement,
	16: skipMigration16Statement,
	15: skipMigration15Statement,
	14: skipMigration14Statement,
	13: skipMigration13Statement,
	12: skipMigration12Statement,
	11: skipMigration11Statement,
	10: skipMigration10Statement,
	9:  skipMigration9Statement,
}

// skipMigration19Statement names the table rather than a model: the old storage index was dropped by
// 000102, so a new install never has the table and every statement is skipped.
func skipMigration19Statement(db *gorm.DB, normalized string) bool {
	if !db.Migrator().HasTable(legacyCloudStorageTable) {
		return true
	}
	return strings.Contains(normalized, "create unique index idx_cloud_storage_owner_app_path") &&
		db.Migrator().HasIndex(legacyCloudStorageTable, "idx_cloud_storage_owner_app_path")
}

// skipMigration107Statement skips the trigger_purchase_id column and index where AutoMigrate
// already created them; MySQL does not support CREATE INDEX IF NOT EXISTS.
func skipMigration107Statement(db *gorm.DB, normalized string) bool {
	if strings.Contains(normalized, " index ") && strings.Contains(normalized, "idx_invite_rewards_trigger_purchase_id") {
		return !db.Migrator().HasTable("invite_rewards") || db.Migrator().HasIndex("invite_rewards", "idx_invite_rewards_trigger_purchase_id")
	}
	return skipColumnPresenceStatement(db, normalized)
}

// skipMigration106Statement skips the reissue_credentials covering index where AutoMigrate
// already created it; MySQL does not support CREATE INDEX IF NOT EXISTS.
func skipMigration106Statement(db *gorm.DB, normalized string) bool {
	if !strings.Contains(normalized, "create index") || !strings.Contains(normalized, "idx_reissue_credentials_app_device") {
		return false
	}
	return !db.Migrator().HasTable("reissue_credentials") || db.Migrator().HasIndex("reissue_credentials", "idx_reissue_credentials_app_device")
}

// skipMigration105Statement skips hot-query indexes where AutoMigrate already created them;
// MySQL does not support CREATE INDEX IF NOT EXISTS.
func skipMigration105Statement(db *gorm.DB, normalized string) bool {
	if !strings.Contains(normalized, "create index") {
		return false
	}
	for _, item := range []struct {
		table string
		index string
	}{
		{"login_logs", "idx_login_logs_created_at"},
		{"end_users", "idx_end_users_created_at"},
		{"end_users", "idx_end_users_last_seen_at"},
		{"push_messages", "idx_push_messages_acked_at"},
		{"push_messages", "idx_push_messages_withdrawn_at"},
		{"reissue_credentials", "idx_reissue_credentials_expires_at"},
	} {
		if strings.Contains(normalized, item.index) {
			return !db.Migrator().HasTable(item.table) || db.Migrator().HasIndex(item.table, item.index)
		}
	}
	return false
}

// skipMigration102Statement leaves the old cleanup tasks alone where there is no task table yet.
func skipMigration102Statement(db *gorm.DB, normalized string) bool {
	if strings.HasPrefix(normalized, "delete from app_file_cleanup_tasks") {
		return !db.Migrator().HasTable(&models.AppFileCleanupTask{})
	}
	return false
}

func skipMigration18Statement(db *gorm.DB, normalized string) bool {
	switch {
	case strings.Contains(normalized, "idx_operation_logs_user_created"):
		return !db.Migrator().HasTable(&models.OperationLog{}) || db.Migrator().HasIndex(&models.OperationLog{}, "idx_operation_logs_user_created")
	case strings.Contains(normalized, "idx_activation_logs_user_created"):
		return !db.Migrator().HasTable("activation_logs") || db.Migrator().HasIndex("activation_logs", "idx_activation_logs_user_created")
	case strings.Contains(normalized, "idx_balance_logs_user_created"):
		return !db.Migrator().HasTable("balance_logs") || db.Migrator().HasIndex("balance_logs", "idx_balance_logs_user_created")
	case strings.Contains(normalized, "idx_unbind_logs_user_created"):
		return !db.Migrator().HasTable("unbind_logs") || db.Migrator().HasIndex("unbind_logs", "idx_unbind_logs_user_created")
	case strings.Contains(normalized, "idx_compensation_records_user_created"):
		return !db.Migrator().HasTable("compensation_records") || db.Migrator().HasIndex("compensation_records", "idx_compensation_records_user_created")
	case strings.Contains(normalized, "idx_sales_records_user_created"):
		return !db.Migrator().HasTable("sales_records") || db.Migrator().HasIndex("sales_records", "idx_sales_records_user_created")
	case strings.Contains(normalized, "idx_script_error_user_created"):
		return !db.Migrator().HasTable(&models.ScriptErrorLog{}) || db.Migrator().HasIndex(&models.ScriptErrorLog{}, "idx_script_error_user_created")
	}
	return false
}

func skipMigration16Statement(db *gorm.DB, normalized string) bool {
	switch {
	case strings.Contains(normalized, "idx_webhook_deliveries_status_created_at"):
		return !db.Migrator().HasTable("webhook_deliveries") || db.Migrator().HasIndex("webhook_deliveries", "idx_webhook_deliveries_status_created_at")
	case strings.Contains(normalized, "idx_refunds_status_next_retry_at"):
		return db.Migrator().HasIndex("refunds", "idx_refunds_status_next_retry_at")
	}
	return false
}

func skipMigration15Statement(db *gorm.DB, normalized string) bool {
	return strings.Contains(normalized, "idx_sessions_status_heartbeat") &&
		(!db.Migrator().HasTable(&models.Session{}) || db.Migrator().HasIndex(&models.Session{}, "idx_sessions_status_heartbeat"))
}

func skipMigration14Statement(db *gorm.DB, normalized string) bool {
	switch {
	case strings.Contains(normalized, "idx_orders_status_created_at"):
		return !db.Migrator().HasTable("orders") || db.Migrator().HasIndex("orders", "idx_orders_status_created_at")
	case strings.Contains(normalized, "idx_cloud_pushes_status_scheduled_at"):
		return !db.Migrator().HasTable("cloud_pushes") || db.Migrator().HasIndex("cloud_pushes", "idx_cloud_pushes_status_scheduled_at")
	}
	return false
}

func skipMigration13Statement(db *gorm.DB, normalized string) bool {
	return strings.Contains(normalized, "idx_agent_audit_records_user_status") &&
		(!db.Migrator().HasTable("agent_audit_records") || db.Migrator().HasIndex("agent_audit_records", "idx_agent_audit_records_user_status"))
}

func skipMigration12Statement(db *gorm.DB, normalized string) bool {
	switch {
	case strings.Contains(normalized, "idx_supply_orders_user_agent_app_created"):
		return !db.Migrator().HasTable("supply_orders") || db.Migrator().HasIndex("supply_orders", "idx_supply_orders_user_agent_app_created")
	case strings.Contains(normalized, "idx_supply_orders_user_agent_app_status"):
		return !db.Migrator().HasTable("supply_orders") || db.Migrator().HasIndex("supply_orders", "idx_supply_orders_user_agent_app_status")
	case strings.Contains(normalized, "idx_supply_orders_user_agent_created"):
		return !db.Migrator().HasTable("supply_orders") || db.Migrator().HasIndex("supply_orders", "idx_supply_orders_user_agent_created")
	}
	return false
}

func skipMigration11Statement(db *gorm.DB, normalized string) bool {
	return strings.Contains(normalized, "idx_script_error_user_app_created") &&
		(!db.Migrator().HasTable(&models.ScriptErrorLog{}) || db.Migrator().HasIndex(&models.ScriptErrorLog{}, "idx_script_error_user_app_created"))
}

func skipMigration10Statement(db *gorm.DB, normalized string) bool {
	switch {
	case strings.Contains(normalized, "idx_operation_logs_user_app_created"):
		return !db.Migrator().HasTable(&models.OperationLog{}) || db.Migrator().HasIndex(&models.OperationLog{}, "idx_operation_logs_user_app_created")
	case strings.Contains(normalized, "idx_activation_logs_user_app_created"):
		return !db.Migrator().HasTable("activation_logs") || db.Migrator().HasIndex("activation_logs", "idx_activation_logs_user_app_created")
	case strings.Contains(normalized, "idx_balance_logs_user_app_created"):
		return !db.Migrator().HasTable("balance_logs") || db.Migrator().HasIndex("balance_logs", "idx_balance_logs_user_app_created")
	case strings.Contains(normalized, "idx_unbind_logs_user_app_created"):
		return !db.Migrator().HasTable("unbind_logs") || db.Migrator().HasIndex("unbind_logs", "idx_unbind_logs_user_app_created")
	case strings.Contains(normalized, "idx_compensation_records_user_app_created"):
		return !db.Migrator().HasTable("compensation_records") || db.Migrator().HasIndex("compensation_records", "idx_compensation_records_user_app_created")
	case strings.Contains(normalized, "idx_sales_records_user_app_created"):
		return !db.Migrator().HasTable("sales_records") || db.Migrator().HasIndex("sales_records", "idx_sales_records_user_app_created")
	}
	return false
}

func skipMigration9Statement(db *gorm.DB, normalized string) bool {
	switch {
	case strings.Contains(normalized, "idx_promotion_usages_order_id"):
		return db.Migrator().HasIndex("promotion_usages", "idx_promotion_usages_order_id")
	case strings.Contains(normalized, "idx_promotion_usages_promotion_buyer_status"):
		return db.Migrator().HasIndex("promotion_usages", "idx_promotion_usages_promotion_buyer_status")
	case strings.Contains(normalized, "idx_promotion_usages_app_id"):
		return db.Migrator().HasIndex("promotion_usages", "idx_promotion_usages_app_id")
	}
	return false
}

func skipFoundationalMigrationStatement(db *gorm.DB, migration VersionedMigration, normalized string) bool {
	switch migration.Version {
	case 2:
		if normalizeMigrationDriver(migration.Driver) != "mysql" {
			return false
		}
		switch {
		case strings.Contains(normalized, "add column payment_no_unique"):
			return db.Migrator().HasColumn("orders", "payment_no_unique")
		case strings.Contains(normalized, "create unique index idx_orders_payment_no_unique"):
			return db.Migrator().HasIndex("orders", "idx_orders_payment_no_unique")
		}
	case 3:
		switch {
		case strings.Contains(normalized, "add column claim_expires_at"):
			return !db.Migrator().HasTable("webhook_deliveries") || db.Migrator().HasColumn("webhook_deliveries", "claim_expires_at")
		case strings.Contains(normalized, "create index idx_webhook_deliveries_claim_expires_at"):
			return !db.Migrator().HasTable("webhook_deliveries") || db.Migrator().HasIndex("webhook_deliveries", "idx_webhook_deliveries_claim_expires_at")
		}
	case 4:
		switch {
		case strings.Contains(normalized, "add column sort_order"):
			return db.Migrator().HasColumn(&models.App{}, "sort_order")
		case strings.Contains(normalized, "create index idx_apps_user_sort_order"):
			return db.Migrator().HasIndex(&models.App{}, "idx_apps_user_sort_order")
		}
	case 5:
		// Announcement tasks were dropped by 000070; a new install never has the table.
		if strings.Contains(normalized, "add column category") {
			return !db.Migrator().HasTable("announcement_tasks") || db.Migrator().HasColumn("announcement_tasks", "category")
		}
	case 7:
		// Verification codes were dropped by 000072; a new install never has the table.
		if !db.Migrator().HasTable("verification_codes") {
			return true
		}
		switch {
		case strings.Contains(normalized, "add column code_salt"):
			return db.Migrator().HasColumn("verification_codes", "code_salt")
		case strings.Contains(normalized, "add column code_version"):
			return db.Migrator().HasColumn("verification_codes", "code_version")
		case strings.Contains(normalized, "modify column code") || strings.Contains(normalized, "alter column code type"):
			return credentialVerifierCodeColumnHasCapacity(db)
		}
	}
	return false
}

// skipMigration8Statement 判断 000008 迁移语句是否已应用（仅 MySQL 驱动需要）。
func skipMigration8Statement(db *gorm.DB, migration VersionedMigration, normalized string) bool {
	if normalizeMigrationDriver(migration.Driver) != "mysql" {
		return false
	}
	switch {
	case strings.Contains(normalized, "create unique index idx_app_file_cleanup_tasks_app_resource"):
		return db.Migrator().HasIndex(&models.AppFileCleanupTask{}, "idx_app_file_cleanup_tasks_app_resource")
	case strings.Contains(normalized, "create index idx_app_file_cleanup_tasks_due"):
		return db.Migrator().HasIndex(&models.AppFileCleanupTask{}, "idx_app_file_cleanup_tasks_due")
	}
	return false
}

func hasMigration31OrderColumn(db *gorm.DB, statement string) bool {
	for _, column := range []string{
		"shop_contract_version", "expires_at", "currency", "total_amount_minor",
		"payment_provider", "payment_channel_snapshot_encrypted",
		"payment_channel_snapshot_fingerprint", "cancel_reason", "payment_init_status",
		"payment_payload_encrypted",
		"payment_init_attempts", "payment_next_check_at", "payment_claim_token",
		"payment_claimed_at", "payment_claim_expires_at", "payment_init_error", "lifecycle_fence",
	} {
		if strings.Contains(statement, migrationAddColumnPrefix+column) {
			return db.Migrator().HasColumn("orders", column)
		}
	}
	return false
}

func hasMigration31RefundColumn(db *gorm.DB, statement string) bool {
	for _, column := range []string{
		"currency", "refund_amount_minor", "shop_order_key", "claim_token",
		"claimed_at", "claim_expires_at", "lifecycle_fence",
	} {
		if strings.Contains(statement, migrationAddColumnPrefix+column) {
			return db.Migrator().HasColumn("refunds", column)
		}
	}
	return false
}

func hasMigration31AppColumn(db *gorm.DB, statement string) bool {
	for _, column := range []string{"lifecycle_state", "lifecycle_fence", "lifecycle_claim_token", "lifecycle_claimed_at", "lifecycle_claim_expires_at"} {
		if strings.Contains(statement, migrationAddColumnPrefix+column) {
			return db.Migrator().HasColumn(&models.App{}, column)
		}
	}
	return false
}

func hasMigration31CardColumn(db *gorm.DB, statement string) bool {
	for _, column := range []string{"source_fulfillment_id", "source"} {
		if strings.Contains(statement, migrationAddColumnPrefix+column) {
			return db.Migrator().HasColumn("cards", column)
		}
	}
	return false
}

func migration31TableAlreadyExists(db *gorm.DB, statement string) bool {
	for _, table := range []string{
		"shop_order_accesses", "shop_order_sessions", "shop_payment_receipts",
		"order_fulfillments", "shop_notification_deliveries",
	} {
		if strings.Contains(statement, migrationCreateTable+" if not exists "+table) || strings.Contains(statement, migrationCreateTable+" "+table) {
			return db.Migrator().HasTable(table)
		}
	}
	return false
}

func migration31IndexAlreadyExists(db *gorm.DB, statement string) bool {
	indexModels := map[string]interface{}{
		"idx_shop_order_access_order":                       "shop_order_accesses",
		"idx_shop_order_access_app":                         "shop_order_accesses",
		"idx_shop_order_access_email_digest":                "shop_order_accesses",
		"idx_shop_order_access_recovery":                    "shop_order_accesses",
		"idx_shop_order_access_recovery_expires":            "shop_order_accesses",
		"idx_shop_order_sessions_token_hash":                "shop_order_sessions",
		"idx_shop_order_sessions_order":                     "shop_order_sessions",
		"idx_shop_order_sessions_app":                       "shop_order_sessions",
		"idx_shop_order_sessions_expiry":                    "shop_order_sessions",
		"idx_shop_order_sessions_revoked_at":                "shop_order_sessions",
		"idx_shop_payment_receipts_order":                   "shop_payment_receipts",
		"idx_shop_payment_receipts_key":                     "shop_payment_receipts",
		"idx_shop_payment_receipts_app":                     "shop_payment_receipts",
		"idx_shop_payment_receipts_channel":                 "shop_payment_receipts",
		"idx_shop_payment_receipts_provider_trade":          "shop_payment_receipts",
		"idx_shop_payment_receipts_status":                  "shop_payment_receipts",
		"idx_order_fulfillment_order":                       "order_fulfillments",
		"idx_order_fulfillment_card":                        "order_fulfillments",
		"idx_order_fulfillment_app":                         "order_fulfillments",
		"idx_order_fulfillment_order_no":                    "order_fulfillments",
		"idx_order_fulfillment_status":                      "order_fulfillments",
		"idx_order_fulfillment_due":                         "order_fulfillments",
		"idx_order_fulfillment_claim":                       "order_fulfillments",
		"idx_order_fulfillment_claim_expires":               "order_fulfillments",
		"idx_order_fulfillments_refund_freeze":              "order_fulfillments",
		"idx_shop_notification_deliveries_event_generation": "shop_notification_deliveries",
		"idx_shop_notification_deliveries_app":              "shop_notification_deliveries",
		"idx_shop_notification_deliveries_order":            "shop_notification_deliveries",
		"idx_shop_notification_deliveries_status":           "shop_notification_deliveries",
		"idx_shop_notification_deliveries_due":              "shop_notification_deliveries",
		"idx_shop_notification_deliveries_claim":            "shop_notification_deliveries",
		"idx_shop_notification_deliveries_claim_expires":    "shop_notification_deliveries",
		"idx_refunds_shop_order_key":                        "refunds",
		"idx_refunds_claim_token":                           "refunds",
		"idx_refunds_claim_expires_at":                      "refunds",
		"idx_cards_source_fulfillment_id":                   "cards",
		"idx_orders_shop_contract_version":                  "orders",
		"idx_orders_expires_at":                             "orders",
		"idx_orders_payment_init_status":                    "orders",
		"idx_orders_payment_next_check_at":                  "orders",
		"idx_orders_payment_claim_token":                    "orders",
		"idx_orders_payment_claim_expires_at":               "orders",
		"idx_apps_lifecycle_state":                          &models.App{},
		"idx_apps_lifecycle_claim_token":                    &models.App{},
		"idx_apps_lifecycle_claim_expires_at":               &models.App{},
		"idx_cards_source":                                  "cards",
	}
	fields := strings.Fields(statement)
	indexPosition := -1
	for i, field := range fields {
		if field == "index" {
			indexPosition = i
			break
		}
	}
	if indexPosition < 0 || indexPosition+1 >= len(fields) {
		return false
	}

	namePosition := indexPosition + 1
	if fields[namePosition] == "if" {
		namePosition += 3 // IF NOT EXISTS
	}
	if namePosition >= len(fields) {
		return false
	}
	indexName := strings.Trim(fields[namePosition], "`\"")
	model, ok := indexModels[indexName]
	if !ok {
		return false
	}
	if !db.Migrator().HasTable(model) {
		return true
	}
	if !migrationIndexColumnsExist(db, model, statement) {
		return true
	}
	return db.Migrator().HasIndex(model, indexName)
}

// migrationIndexColumnsExist reports whether every column an index statement covers is present. A
// later migration may have dropped or renamed the column, and on a fresh install AutoMigrate only
// creates the current schema, so such an index is skipped instead of failing on a missing column.
func migrationIndexColumnsExist(db *gorm.DB, model interface{}, statement string) bool {
	open := strings.Index(statement, "(")
	end := strings.LastIndex(statement, ")")
	if open < 0 || end <= open {
		return true
	}
	for _, column := range strings.Split(statement[open+1:end], ",") {
		column = strings.Trim(strings.TrimSpace(column), "`\"")
		if column != "" && !db.Migrator().HasColumn(model, column) {
			return false
		}
	}
	return true
}

func credentialVerifierCodeColumnHasCapacity(db *gorm.DB) bool {
	columnTypes, err := db.Migrator().ColumnTypes("verification_codes")
	if err != nil {
		return false
	}
	for _, columnType := range columnTypes {
		if !strings.EqualFold(columnType.Name(), "code") {
			continue
		}
		if strings.Contains(strings.ToUpper(columnType.DatabaseTypeName()), "TEXT") {
			return true
		}
		length, ok := columnType.Length()
		return ok && length >= 64
	}
	return false
}

func splitMigrationStatements(sql string) []string {
	sql = stripMigrationLineComments(sql)
	parts := strings.Split(sql, ";")
	statements := make([]string, 0, len(parts))
	for _, part := range parts {
		statement := strings.TrimSpace(part)
		if statement == "" {
			continue
		}
		statements = append(statements, statement)
	}
	return statements
}

func stripMigrationLineComments(sql string) string {
	lines := strings.Split(sql, "\n")
	kept := make([]string, 0, len(lines))
	for _, line := range lines {
		if strings.HasPrefix(strings.TrimSpace(line), "--") {
			continue
		}
		kept = append(kept, line)
	}
	return strings.Join(kept, "\n")
}

func parseMigrationFilename(filename string) (int64, string, error) {
	name := strings.TrimSuffix(filename, ".sql")
	parts := strings.SplitN(name, "_", 2)
	if len(parts) != 2 {
		return 0, "", fmt.Errorf("invalid migration filename: %s", filename)
	}
	version, err := strconv.ParseInt(parts[0], 10, 64)
	if err != nil {
		return 0, "", fmt.Errorf("invalid migration version %s: %w", filename, err)
	}
	return version, parts[1], nil
}

// migrationChecksum hashes the migration content so the versioned baseline can
// detect drift. Line endings are normalized before hashing: an EOL-only change
// (e.g. LF -> CRLF by a Windows tool) is not a content change and must not
// invalidate an already applied migration. Migration statements themselves are
// already EOL-agnostic (splitMigrationStatements splits on ';', comment
// stripping trims whitespace).
func migrationChecksum(sql string) string {
	normalized := strings.ReplaceAll(strings.TrimSpace(sql), "\r\n", "\n")
	sum := sha256.Sum256([]byte(normalized))
	return hex.EncodeToString(sum[:])
}

func normalizeMigrationDriver(driver string) string {
	switch strings.ToLower(driver) {
	case "mysql":
		return "mysql"
	case "postgres", "postgresql":
		return "postgres"
	default:
		return "sqlite"
	}
}
