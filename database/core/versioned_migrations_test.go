/******************************************************************************
 *  File: database/core/versioned_migrations_test.go
 *  Description: Unit tests for versioned_migrations module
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
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"hexlm/database/models"

	"github.com/glebarez/sqlite"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/mysql"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

const expectedMigrationCount = 55

func setupVersionedMigrationTestDB(t *testing.T) *gorm.DB {
	t.Helper()

	// A unique database name keeps repeated test runs from reusing a shared
	// in-memory SQLite database left alive by another connection pool.
	db, err := gorm.Open(sqlite.Open("file:versioned-migrations-"+strings.ReplaceAll(uuid.NewString(), "-", "")+"?mode=memory&cache=shared"), &gorm.Config{})
	require.NoError(t, err)
	t.Cleanup(func() {
		sqlDB, dbErr := db.DB()
		require.NoError(t, dbErr)
		require.NoError(t, sqlDB.Close())
	})
	return db
}

func createLegacyWebhookDeliveriesTable(t *testing.T, db *gorm.DB) {
	t.Helper()
	require.NoError(t, db.Exec(`CREATE TABLE webhook_deliveries (
		delivery_id TEXT PRIMARY KEY,
		status TEXT NOT NULL DEFAULT 'pending',
		created_at DATETIME
	)`).Error)
}

func createLegacyVersionedMigrationTables(t *testing.T, db *gorm.DB) {
	t.Helper()
	// Complete versioned-migration runs happen after all current models are
	// auto-migrated; include the schema models constrained by later migrations.
	require.NoError(t, db.AutoMigrate(
		&models.CloudStorage{}, &models.CloudConfig{}, &models.CloudConfigKeyReconciliationCase{}, &models.CloudPush{},
		&models.PaymentChannel{}, &models.PaymentChannelReconciliationCase{},
		&models.Product{}, &models.Order{}, &models.Refund{}, &models.SupplyOrder{}, &models.Card{}, &models.LicenseUser{},
	))
	createLegacyWebhookDeliveriesTable(t, db)
	require.NoError(t, db.Exec(`CREATE TABLE apps (
		app_id TEXT PRIMARY KEY,
		user_id TEXT NOT NULL,
		encryption_mode TEXT NOT NULL DEFAULT 'plain',
		created_at DATETIME
	)`).Error)
	require.NoError(t, db.Exec(`CREATE TABLE announcement_tasks (
		task_id TEXT PRIMARY KEY
	)`).Error)
	require.NoError(t, db.Exec(`CREATE TABLE verification_codes (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		created_at DATETIME,
		updated_at DATETIME,
		deleted_at DATETIME,
		app_id TEXT NOT NULL,
		code VARCHAR(10) NOT NULL,
		type TEXT NOT NULL,
		target TEXT NOT NULL,
		used BOOLEAN NOT NULL DEFAULT FALSE,
		used_at DATETIME,
		expires_at DATETIME NOT NULL,
		ip TEXT
	)`).Error)
}

func TestApplyVersionedMigrationsCreatesBaseline(t *testing.T) {
	db := setupVersionedMigrationTestDB(t)
	require.NoError(t, db.AutoMigrate(&models.Order{}))
	createLegacyVersionedMigrationTables(t, db)

	require.NoError(t, ApplyVersionedMigrations(db, "sqlite"))

	var records []SchemaMigration
	require.NoError(t, db.Order("version ASC").Find(&records).Error)
	require.Len(t, records, expectedMigrationCount)
	require.EqualValues(t, 1, records[0].Version)
	require.Equal(t, "baseline", records[0].Name)
	require.NotEmpty(t, records[0].Checksum)
	require.False(t, records[0].AppliedAt.IsZero())
	require.EqualValues(t, 2, records[1].Version)
	require.Equal(t, "unique_order_payment_no", records[1].Name)
	require.NotEmpty(t, records[1].Checksum)
	require.False(t, records[1].AppliedAt.IsZero())
	require.EqualValues(t, 3, records[2].Version)
	require.Equal(t, "webhook_delivery_claim_expires_at", records[2].Name)
	require.NotEmpty(t, records[2].Checksum)
	require.False(t, records[2].AppliedAt.IsZero())
	require.EqualValues(t, 4, records[3].Version)
	require.Equal(t, "app_sort_order", records[3].Name)
	require.EqualValues(t, 5, records[4].Version)
	require.Equal(t, "announcement_task_category", records[4].Name)
	require.EqualValues(t, 6, records[5].Version)
	require.Equal(t, "client_config_nonces", records[5].Name)
	require.EqualValues(t, 7, records[6].Version)
	require.Equal(t, "credential_verifier_storage", records[6].Name)
	require.EqualValues(t, 8, records[7].Version)
	require.Equal(t, "app_file_cleanup_tasks", records[7].Name)
	require.EqualValues(t, 9, records[8].Version)
	require.Equal(t, "promotion_usages", records[8].Name)
	require.EqualValues(t, 10, records[9].Version)
	require.Equal(t, "log_pagination_indexes", records[9].Name)
	require.EqualValues(t, 11, records[10].Version)
	require.Equal(t, "script_error_log_indexes", records[10].Name)
	require.EqualValues(t, 12, records[11].Version)
	require.Equal(t, "supply_order_query_indexes", records[11].Name)
	require.EqualValues(t, 13, records[12].Version)
	require.Equal(t, "agent_audit_sync_indexes", records[12].Name)
	require.EqualValues(t, 14, records[13].Version)
	require.Equal(t, "scheduled_query_indexes", records[13].Name)
	require.EqualValues(t, 15, records[14].Version)
	require.Equal(t, "session_liveness_indexes", records[14].Name)
	require.EqualValues(t, 16, records[15].Version)
	require.Equal(t, "queue_claim_indexes", records[15].Name)
	require.EqualValues(t, 17, records[16].Version)
	require.Equal(t, "scheduler_leases", records[16].Name)
	require.EqualValues(t, 18, records[17].Version)
	require.Equal(t, "cross_application_log_indexes", records[17].Name)
	require.EqualValues(t, 19, records[18].Version)
	require.Equal(t, "cloud_storage_unique_index", records[18].Name)
	require.EqualValues(t, 20, records[19].Version)
	require.Equal(t, "cloud_config_key_integrity", records[19].Name)
	require.EqualValues(t, 21, records[20].Version)
	require.Equal(t, "cloud_push_target_contract", records[20].Name)
	require.EqualValues(t, 41, records[40].Version)
	require.Equal(t, "scheduler_lease_expiry_integrity", records[40].Name)
	require.EqualValues(t, 42, records[41].Version)
	require.Equal(t, "cloud_config_reconciliation_recovery", records[41].Name)
	require.EqualValues(t, 28, records[27].Version)
	require.Equal(t, "permanent_time_entitlements", records[27].Name)
	require.EqualValues(t, 29, records[28].Version)
	require.Equal(t, "unlimited_points_entitlements", records[28].Name)
	require.EqualValues(t, 30, records[29].Version)
	require.Equal(t, "product_card_fulfillment_contract", records[29].Name)
	require.EqualValues(t, 31, records[30].Version)
	require.Equal(t, "guest_order_security_primitives", records[30].Name)
	require.NotEmpty(t, records[30].Checksum)
	require.False(t, records[30].AppliedAt.IsZero())
	require.EqualValues(t, 33, records[32].Version)
	require.Equal(t, "promotion_codes", records[32].Name)
	require.NotEmpty(t, records[32].Checksum)
	require.False(t, records[32].AppliedAt.IsZero())
	require.True(t, db.Migrator().HasTable(&models.ClientConfigNonce{}))
	require.True(t, db.Migrator().HasIndex(&models.ClientConfigNonce{}, "idx_client_config_nonces_app_hash"))
	require.True(t, db.Migrator().HasIndex(&models.ClientConfigNonce{}, "idx_client_config_nonces_expires_at"))
	require.True(t, db.Migrator().HasColumn(&models.VerificationCode{}, "code_salt"))
	require.True(t, db.Migrator().HasColumn(&models.VerificationCode{}, "code_version"))
	require.True(t, db.Migrator().HasColumn(&models.VerificationCode{}, "status"))
	require.True(t, db.Migrator().HasColumn(&models.VerificationCode{}, "delivery_error"))
	require.True(t, db.Migrator().HasTable(&models.VerificationCodeDeliveryLock{}))
	require.True(t, db.Migrator().HasTable("app_file_cleanup_tasks"))
	require.True(t, db.Migrator().HasTable("promotion_usages"))
	require.True(t, db.Migrator().HasIndex("promotion_usages", "idx_promotion_usages_order_id"))
	require.True(t, db.Migrator().HasIndex("promotion_usages", "idx_promotion_usages_promotion_buyer_status"))
	require.True(t, db.Migrator().HasColumn(&models.Product{}, "is_permanent"))
	require.True(t, db.Migrator().HasColumn(&models.Order{}, "is_permanent"))
	require.True(t, db.Migrator().HasColumn(&models.SupplyOrder{}, "is_permanent"))
	require.True(t, db.Migrator().HasColumn(&models.Card{}, "is_permanent"))
	require.True(t, db.Migrator().HasColumn(&models.LicenseUser{}, "is_permanent"))
	require.True(t, db.Migrator().HasColumn(&models.Product{}, "is_unlimited_points"))
	require.True(t, db.Migrator().HasColumn(&models.Order{}, "is_unlimited_points"))
	require.True(t, db.Migrator().HasColumn(&models.SupplyOrder{}, "time_value"))
	require.True(t, db.Migrator().HasColumn(&models.SupplyOrder{}, "points_value"))
	require.True(t, db.Migrator().HasColumn(&models.SupplyOrder{}, "is_unlimited_points"))
	require.True(t, db.Migrator().HasColumn(&models.Card{}, "is_unlimited_points"))
	require.True(t, db.Migrator().HasColumn(&models.LicenseUser{}, "is_unlimited_points"))
	require.True(t, db.Migrator().HasColumn(&models.Product{}, "card_usage_type"))
	require.True(t, db.Migrator().HasColumn(&models.Product{}, "unbind_quota"))
	require.True(t, db.Migrator().HasColumn(&models.Order{}, "card_usage_type"))
	require.True(t, db.Migrator().HasColumn(&models.Order{}, "unbind_quota"))
	require.True(t, db.Migrator().HasColumn(&models.SupplyOrder{}, "card_usage_type"))
	require.True(t, db.Migrator().HasColumn(&models.SupplyOrder{}, "unbind_quota"))
	require.True(t, db.Migrator().HasColumn(&models.SupplyOrder{}, "snapshot_status"))
	require.True(t, db.Migrator().HasColumn(&models.SupplyOrder{}, "snapshot_source"))
	require.True(t, db.Migrator().HasColumn(&models.Product{}, "max_quantity_per_order"))
	require.False(t, db.Migrator().HasColumn("products", "limit_per_user"))
}

func TestSchedulerLeaseExpiryIntegrityMigrationBackfillsLegacyNullableRows(t *testing.T) {
	db := setupVersionedMigrationTestDB(t)
	require.NoError(t, db.AutoMigrate(&SchemaMigration{}))
	require.NoError(t, db.Exec(`CREATE TABLE scheduler_leases (
		task_name TEXT PRIMARY KEY,
		owner_id TEXT NOT NULL,
		expires_at DATETIME,
		updated_at DATETIME
	)`).Error)
	require.NoError(t, db.Exec(
		"INSERT INTO scheduler_leases (task_name, owner_id, expires_at, updated_at) VALUES (?, ?, NULL, ?)",
		"legacy-task", "legacy-owner", time.Date(2026, 8, 25, 12, 0, 0, 0, time.UTC),
	).Error)

	migrations, err := LoadVersionedMigrations("sqlite")
	require.NoError(t, err)
	require.Len(t, migrations, expectedMigrationCount)
	migration := migrations[40]
	require.EqualValues(t, 41, migration.Version)
	require.Equal(t, "scheduler_lease_expiry_integrity", migration.Name)
	require.NoError(t, applyPendingVersionedMigrations(db, []VersionedMigration{migration}, "sqlite"))

	var expiry time.Time
	require.NoError(t, db.Raw("SELECT expires_at FROM scheduler_leases WHERE task_name = ?", "legacy-task").Scan(&expiry).Error)
	require.Equal(t, time.Date(1970, 1, 1, 0, 0, 0, 0, time.UTC), expiry.UTC())
	require.Error(t, db.Exec(
		"INSERT INTO scheduler_leases (task_name, owner_id, expires_at, updated_at) VALUES (?, ?, NULL, ?)",
		"invalid-task", "invalid-owner", time.Now().UTC(),
	).Error)
	require.NoError(t, applyPendingVersionedMigrations(db, []VersionedMigration{migration}, "sqlite"))
}

func TestSchedulerLeaseExpiryIntegrityMigrationRestoresMissingLegacyTable(t *testing.T) {
	db := setupVersionedMigrationTestDB(t)
	require.NoError(t, db.AutoMigrate(&SchemaMigration{}))

	migrations, err := LoadVersionedMigrations("sqlite")
	require.NoError(t, err)
	migration := migrations[40]
	require.NoError(t, applyPendingVersionedMigrations(db, []VersionedMigration{migration}, "sqlite"))

	require.True(t, db.Migrator().HasTable("scheduler_leases"))
	require.True(t, db.Migrator().HasIndex("scheduler_leases", "idx_scheduler_leases_expires_at"))
	require.Error(t, db.Exec(
		"INSERT INTO scheduler_leases (task_name, owner_id, expires_at, updated_at) VALUES (?, ?, NULL, ?)",
		"invalid-task", "invalid-owner", time.Now().UTC(),
	).Error)
}

func TestSchedulerLeaseExpiryIntegrityMigrationIsDefinedForAllDrivers(t *testing.T) {
	for _, driver := range []string{"sqlite", "mysql", "postgres"} {
		t.Run(driver, func(t *testing.T) {
			migrations, err := LoadVersionedMigrations(driver)
			require.NoError(t, err)
			require.Len(t, migrations, expectedMigrationCount)
			migration := migrations[40]
			require.EqualValues(t, 41, migration.Version)
			require.Equal(t, "scheduler_lease_expiry_integrity", migration.Name)
			require.Contains(t, migration.SQL, "CREATE TABLE IF NOT EXISTS scheduler_leases")
			require.Contains(t, migration.SQL, "scheduler_leases")
			require.Contains(t, migration.SQL, "expires_at")
			require.Contains(t, migration.SQL, "NOT NULL")
		})
	}
}

func TestShopProductMaximumQuantityMigrationReplacesLegacyLimit(t *testing.T) {
	db := setupVersionedMigrationTestDB(t)
	require.NoError(t, db.AutoMigrate(&SchemaMigration{}))
	require.NoError(t, db.Exec(`CREATE TABLE products (
		product_id TEXT PRIMARY KEY,
		limit_per_user INTEGER NOT NULL DEFAULT 0
	)`).Error)
	require.NoError(t, db.Exec(`INSERT INTO products (product_id, limit_per_user) VALUES ('legacy-product', 9)`).Error)

	migrations, err := LoadVersionedMigrations("sqlite")
	require.NoError(t, err)
	require.Len(t, migrations, expectedMigrationCount)
	require.NoError(t, applyPendingVersionedMigrations(db, []VersionedMigration{migrations[31]}, "sqlite"))

	require.True(t, db.Migrator().HasColumn("products", "max_quantity_per_order"))
	require.False(t, db.Migrator().HasColumn("products", "limit_per_user"))
	var quantity int
	require.NoError(t, db.Table("products").Select("max_quantity_per_order").Where("product_id = ?", "legacy-product").Scan(&quantity).Error)
	require.Equal(t, 1, quantity)
	var reviewCase struct {
		ProductID          string
		LegacyLimitPerUser int
		Status             string
	}
	require.NoError(t, db.Table("product_legacy_limit_review_cases").First(&reviewCase, "product_id = ?", "legacy-product").Error)
	require.Equal(t, "legacy-product", reviewCase.ProductID)
	require.Equal(t, 9, reviewCase.LegacyLimitPerUser)
	require.Equal(t, "pending", reviewCase.Status)
	var auditCount int64
	require.NoError(t, db.Table("product_legacy_restriction_migration_audits").Where("migration_version = ?", 32).Count(&auditCount).Error)
	require.EqualValues(t, 1, auditCount)
}

func TestProductLegacyRestrictionRecoveryMigrationQuarantinesUnrecoverableState(t *testing.T) {
	db := setupVersionedMigrationTestDB(t)
	require.NoError(t, db.AutoMigrate(&SchemaMigration{}))
	require.NoError(t, db.Exec(`CREATE TABLE products (
		product_id TEXT PRIMARY KEY,
		created_at DATETIME NOT NULL,
		max_quantity_per_order INTEGER NOT NULL DEFAULT 1
	)`).Error)
	require.NoError(t, db.Exec(`CREATE TABLE supply_orders (
		supply_order_id INTEGER PRIMARY KEY,
		status TEXT NOT NULL,
		snapshot_status TEXT,
		snapshot_source TEXT,
		card_usage_type TEXT,
		unbind_quota INTEGER,
		product_type TEXT,
		time_value INTEGER,
		points_value INTEGER,
		is_permanent BOOLEAN,
		is_unlimited_points BOOLEAN
	)`).Error)

	appliedAt := time.Date(2026, 8, 24, 9, 0, 0, 0, time.UTC)
	require.NoError(t, db.Create(&SchemaMigration{
		Version: shopProductMaximumQuantityMigrationVersion, Name: "shop_product_max_quantity",
		Checksum: historicalMigrationChecksumForTest("sqlite"), AppliedAt: appliedAt,
	}).Error)
	require.NoError(t, db.Exec("INSERT INTO products (product_id, created_at) VALUES (?, ?)", "legacy-product", appliedAt.Add(-time.Minute)).Error)
	require.NoError(t, db.Exec(`INSERT INTO supply_orders (
		supply_order_id, status, snapshot_status, snapshot_source, card_usage_type, unbind_quota,
		product_type, time_value, points_value, is_permanent, is_unlimited_points
	) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		1, "pending", "ready", "self", nil, 0, nil, 0, 0, false, false).Error)
	require.NoError(t, db.Exec(`INSERT INTO supply_orders (
		supply_order_id, status, snapshot_status, snapshot_source, card_usage_type, unbind_quota,
		product_type, time_value, points_value, is_permanent, is_unlimited_points
	) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		2, "failed", "ready", "self", "login", 0, "time", 1, 0, false, false).Error)

	migrations, err := LoadVersionedMigrations("sqlite")
	require.NoError(t, err)
	require.Len(t, migrations, expectedMigrationCount)
	migration := migrations[42]
	require.EqualValues(t, productLegacyRestrictionRecoveryMigrationVersion, migration.Version)
	require.NoError(t, applySQLiteVersionedMigrationForTest(db, migration))

	var reviewCase struct {
		ProductID          string
		LegacyLimitPerUser *int
		Status             string
	}
	require.NoError(t, db.Table("product_legacy_limit_review_cases").First(&reviewCase, "product_id = ?", "legacy-product").Error)
	require.Equal(t, "legacy-product", reviewCase.ProductID)
	require.Nil(t, reviewCase.LegacyLimitPerUser)
	require.Equal(t, "pending", reviewCase.Status)

	var snapshots []struct {
		ID             int `gorm:"column:supply_order_id"`
		SnapshotStatus string
	}
	require.NoError(t, db.Table("supply_orders").Select("supply_order_id, snapshot_status").Order("supply_order_id ASC").Find(&snapshots).Error)
	require.Len(t, snapshots, 2)
	require.Equal(t, "manual_review", snapshots[0].SnapshotStatus)
	require.Equal(t, "ready", snapshots[1].SnapshotStatus)
	assertMigrationVersionRecorded(t, db, migration.Version)

	require.NoError(t, db.Where("version = ?", migration.Version).Delete(&SchemaMigration{}).Error)
	require.NoError(t, applySQLiteVersionedMigrationForTest(db, migration))
	var reviewCaseCount int64
	require.NoError(t, db.Table("product_legacy_limit_review_cases").Count(&reviewCaseCount).Error)
	require.EqualValues(t, 1, reviewCaseCount)
}

func TestProductLegacyRestrictionRecoveryMigrationResourcesCoverEveryDriver(t *testing.T) {
	for _, driver := range []string{"sqlite", "mysql", "postgresql"} {
		t.Run(driver, func(t *testing.T) {
			migrations, err := LoadVersionedMigrations(driver)
			require.NoError(t, err)
			require.Len(t, migrations, expectedMigrationCount)
			migration := migrations[42]
			require.EqualValues(t, productLegacyRestrictionRecoveryMigrationVersion, migration.Version)
			require.Equal(t, "product_legacy_restriction_recovery", migration.Name)
			require.Contains(t, migration.SQL, "product_legacy_limit_review_cases")
			require.Contains(t, migration.SQL, "product_legacy_restriction_migration_audits")
			require.Contains(t, migration.SQL, "COALESCE")
			require.Contains(t, migration.SQL, "manual_review")
		})
	}
}

func TestCheckVersionedMigrationStatusAcceptsShopProductHistoricalChecksums(t *testing.T) {
	for _, driver := range []string{"sqlite", "mysql", "postgresql"} {
		t.Run(driver, func(t *testing.T) {
			db := setupVersionedMigrationTestDB(t)
			require.NoError(t, db.AutoMigrate(&SchemaMigration{}))
			migrations, err := LoadVersionedMigrations(driver)
			require.NoError(t, err)
			for _, migration := range migrations {
				checksum := migration.Checksum
				if migration.Version == shopProductMaximumQuantityMigrationVersion {
					checksum = historicalMigrationChecksumForTest(driver)
				}
				require.NoError(t, db.Create(&SchemaMigration{
					Version: migration.Version, Name: migration.Name, Checksum: checksum,
				}).Error)
			}
			require.NoError(t, CheckVersionedMigrationStatus(db, driver))
		})
	}
}

func TestCheckVersionedMigrationStatusAcceptsPaymentChannelHistoricalChecksums(t *testing.T) {
	for _, driver := range []string{"sqlite", "mysql", "postgresql"} {
		t.Run(driver, func(t *testing.T) {
			db := setupVersionedMigrationTestDB(t)
			require.NoError(t, db.AutoMigrate(&SchemaMigration{}))
			migrations, err := LoadVersionedMigrations(driver)
			require.NoError(t, err)
			for _, migration := range migrations {
				checksum := migration.Checksum
				if migration.Version == 25 {
					checksum = historicalPaymentChannelMigrationChecksumForTest(driver)
				}
				require.NoError(t, db.Create(&SchemaMigration{
					Version: migration.Version, Name: migration.Name, Checksum: checksum,
				}).Error)
			}
			require.NoError(t, CheckVersionedMigrationStatus(db, driver))
		})
	}
}

func historicalMigrationChecksumForTest(driver string) string {
	checksums := historicalMigrationChecksums[normalizeMigrationDriver(driver)][shopProductMaximumQuantityMigrationVersion]
	for checksum := range checksums {
		return checksum
	}
	return ""
}

func historicalPaymentChannelMigrationChecksumForTest(driver string) string {
	checksums := historicalMigrationChecksums[normalizeMigrationDriver(driver)][25]
	for checksum := range checksums {
		return checksum
	}
	return ""
}

func TestPermanentTimeEntitlementMigrationAddsColumnsToLegacyTables(t *testing.T) {
	db := setupVersionedMigrationTestDB(t)
	require.NoError(t, db.AutoMigrate(&SchemaMigration{}))

	for _, table := range []string{"products", "orders", "supply_orders", "cards", "license_users"} {
		require.NoError(t, db.Exec("CREATE TABLE "+table+" (id INTEGER PRIMARY KEY)").Error)
	}

	migrations, err := LoadVersionedMigrations("sqlite")
	require.NoError(t, err)
	require.Len(t, migrations, expectedMigrationCount)
	require.NoError(t, applyPendingVersionedMigrations(db, []VersionedMigration{migrations[27]}, "sqlite"))

	for _, table := range []string{"products", "orders", "supply_orders", "cards", "license_users"} {
		require.True(t, db.Migrator().HasColumn(table, "is_permanent"), table)
	}
}

func TestPermanentTimeEntitlementMigrationResourcesCoverEveryDriver(t *testing.T) {
	for _, driver := range []string{"sqlite", "mysql", "postgresql"} {
		t.Run(driver, func(t *testing.T) {
			migrations, err := LoadVersionedMigrations(driver)
			require.NoError(t, err)
			require.Len(t, migrations, expectedMigrationCount)

			migration := migrations[27]
			require.EqualValues(t, 28, migration.Version)
			require.Equal(t, "permanent_time_entitlements", migration.Name)
			for _, table := range []string{"products", "orders", "supply_orders", "cards", "license_users"} {
				require.Contains(t, migration.SQL, "ALTER TABLE "+table+" ADD COLUMN is_permanent")
			}
		})
	}
}

func TestUnlimitedPointsEntitlementMigrationAddsColumnsToLegacyTables(t *testing.T) {
	db := setupVersionedMigrationTestDB(t)
	require.NoError(t, db.AutoMigrate(&SchemaMigration{}))

	for _, table := range []string{"products", "orders", "supply_orders", "cards", "license_users"} {
		require.NoError(t, db.Exec("CREATE TABLE "+table+" (id INTEGER PRIMARY KEY)").Error)
	}

	migrations, err := LoadVersionedMigrations("sqlite")
	require.NoError(t, err)
	require.Len(t, migrations, expectedMigrationCount)
	require.NoError(t, applyPendingVersionedMigrations(db, []VersionedMigration{migrations[28]}, "sqlite"))

	for _, table := range []string{"products", "orders", "supply_orders", "cards", "license_users"} {
		require.True(t, db.Migrator().HasColumn(table, "is_unlimited_points"), table)
	}
	require.True(t, db.Migrator().HasColumn("supply_orders", "time_value"))
	require.True(t, db.Migrator().HasColumn("supply_orders", "points_value"))
}

func TestUnlimitedPointsEntitlementMigrationResourcesCoverEveryDriver(t *testing.T) {
	for _, driver := range []string{"sqlite", "mysql", "postgresql"} {
		t.Run(driver, func(t *testing.T) {
			migrations, err := LoadVersionedMigrations(driver)
			require.NoError(t, err)
			require.Len(t, migrations, expectedMigrationCount)

			migration := migrations[28]
			require.EqualValues(t, 29, migration.Version)
			require.Equal(t, "unlimited_points_entitlements", migration.Name)
			for _, table := range []string{"products", "orders", "supply_orders", "cards", "license_users"} {
				require.Contains(t, migration.SQL, "ALTER TABLE "+table+" ADD COLUMN is_unlimited_points")
			}
			require.Contains(t, migration.SQL, "ALTER TABLE supply_orders ADD COLUMN time_value")
			require.Contains(t, migration.SQL, "ALTER TABLE supply_orders ADD COLUMN points_value")
		})
	}
}

func TestProductCardFulfillmentContractMigrationResourcesCoverEveryDriver(t *testing.T) {
	for _, driver := range []string{"sqlite", "mysql", "postgresql"} {
		t.Run(driver, func(t *testing.T) {
			migrations, err := LoadVersionedMigrations(driver)
			require.NoError(t, err)
			require.Len(t, migrations, expectedMigrationCount)

			migration := migrations[29]
			require.EqualValues(t, 30, migration.Version)
			require.Equal(t, "product_card_fulfillment_contract", migration.Name)
			for _, table := range []string{"products", "orders", "supply_orders"} {
				require.Contains(t, migration.SQL, "ALTER TABLE "+table+" ADD COLUMN card_usage_type")
				require.Contains(t, migration.SQL, "ALTER TABLE "+table+" ADD COLUMN unbind_quota")
			}
			require.Contains(t, migration.SQL, "ALTER TABLE supply_orders ADD COLUMN snapshot_status")
			require.Contains(t, migration.SQL, "ALTER TABLE supply_orders ADD COLUMN snapshot_source")
			require.Contains(t, migration.SQL, "legacy_product_backfill")
			require.Contains(t, migration.SQL, "manual_review")
			require.Contains(t, migration.SQL, "p.deleted_at IS NULL")
			require.GreaterOrEqual(t, strings.Count(migration.SQL, "status IN ('pending', 'failed')"), 2)
			upperSQL := strings.ToUpper(migration.SQL)
			require.NotContains(t, upperSQL, "FOREIGN KEY")
			require.NotContains(t, upperSQL, "REFERENCES")
		})
	}
}

func TestGuestOrderSecurityMigrationResourcesCoverEveryDriver(t *testing.T) {
	for _, driver := range []string{"sqlite", "mysql", "postgresql"} {
		t.Run(driver, func(t *testing.T) {
			migrations, err := LoadVersionedMigrations(driver)
			require.NoError(t, err)
			require.Len(t, migrations, expectedMigrationCount)

			migration := migrations[30]
			require.EqualValues(t, 31, migration.Version)
			require.Equal(t, "guest_order_security_primitives", migration.Name)
			for _, table := range []string{
				"shop_order_accesses", "shop_order_sessions", "shop_payment_receipts",
				"order_fulfillments", "shop_notification_deliveries",
			} {
				require.Contains(t, migration.SQL, "CREATE TABLE IF NOT EXISTS "+table)
			}
			for _, column := range []string{
				"shop_contract_version", "expires_at", "total_amount_minor",
				"payment_channel_snapshot_encrypted", "payment_init_status",
				"payment_claim_token", "currency", "refund_amount_minor",
				"shop_order_key", "claim_token", "claimed_at", "claim_expires_at",
				"lifecycle_fence", "source_fulfillment_id", "recovery_code_send_window_started_at",
			} {
				require.Contains(t, migration.SQL, column)
			}
			for _, index := range []string{
				"idx_shop_order_access_recovery_expires",
				"idx_refunds_claim_token", "idx_refunds_claim_expires_at",
				"idx_orders_shop_contract_version", "idx_orders_expires_at",
				"idx_orders_payment_init_status", "idx_orders_payment_next_check_at",
				"idx_orders_payment_claim_token", "idx_orders_payment_claim_expires_at",
				"idx_apps_lifecycle_state", "idx_apps_lifecycle_claim_token",
				"idx_apps_lifecycle_claim_expires_at", "idx_cards_source",
			} {
				require.Contains(t, migration.SQL, index)
			}
			upperSQL := strings.ToUpper(migration.SQL)
			require.NotContains(t, upperSQL, "FOREIGN KEY")
			require.NotContains(t, upperSQL, "REFERENCES")
			if driver == "mysql" {
				require.Contains(t, upperSQL, "MODIFY COLUMN PAYMENT_CHANNEL_SNAPSHOT_ENCRYPTED TEXT NOT NULL")
				require.Contains(t, upperSQL, "MODIFY COLUMN PAYMENT_PAYLOAD_ENCRYPTED TEXT NOT NULL")
				require.Contains(t, upperSQL, "MODIFY COLUMN PAYMENT_INIT_ERROR TEXT NOT NULL")
			}
		})
	}
}

func TestGuestOrderSecurityAutoMigrateKeepsRequiredColumnsNonNullable(t *testing.T) {
	db := setupVersionedMigrationTestDB(t)
	require.NoError(t, db.AutoMigrate(
		&models.Order{}, &models.Refund{}, &models.App{}, &models.Card{},
		&models.ShopOrderAccess{}, &models.ShopOrderSession{}, &models.ShopPaymentReceipt{},
		&models.OrderFulfillment{}, &models.ShopNotificationDelivery{},
	))

	requireNotNullable := func(model interface{}, columns ...string) {
		columnTypes, err := db.Migrator().ColumnTypes(model)
		require.NoError(t, err)
		byName := make(map[string]gorm.ColumnType, len(columnTypes))
		for _, columnType := range columnTypes {
			byName[columnType.Name()] = columnType
		}
		for _, column := range columns {
			columnType, ok := byName[column]
			require.True(t, ok, "%T.%s", model, column)
			nullable, known := columnType.Nullable()
			require.True(t, known, "%T.%s nullable metadata", model, column)
			require.False(t, nullable, "%T.%s", model, column)
		}
	}

	requireNotNullable(&models.Order{},
		"currency", "payment_provider", "payment_channel_snapshot_encrypted",
		"payment_channel_snapshot_fingerprint", "cancel_reason", "payment_init_status",
		"payment_payload_encrypted", "payment_claim_token", "payment_init_error",
	)
	requireNotNullable(&models.Refund{}, "currency", "claim_token", "lifecycle_fence")
	requireNotNullable(&models.App{}, "lifecycle_state", "lifecycle_fence", "lifecycle_claim_token")
	requireNotNullable(&models.Card{}, "source")
	requireNotNullable(&models.ShopOrderAccess{}, "recovery_generation_id")
	requireNotNullable(&models.ShopPaymentReceipt{}, "verified_by", "failure_reason", "lifecycle_fence")
	requireNotNullable(&models.OrderFulfillment{}, "review_reason", "claim_token", "lifecycle_fence", "last_error")
	requireNotNullable(&models.ShopNotificationDelivery{}, "claim_token", "lifecycle_fence", "error_message")
	require.True(t, db.Migrator().HasIndex(&models.OrderFulfillment{}, "idx_order_fulfillments_refund_freeze"))
	require.False(t, db.Migrator().HasIndex(&models.OrderFulfillment{}, "idx_order_fulfillments_refund_freeze_id"))
}

func TestGuestOrderSecurityMigrationAddsSchemaToLegacyTables(t *testing.T) {
	db := setupVersionedMigrationTestDB(t)
	require.NoError(t, db.AutoMigrate(&SchemaMigration{}))
	for _, statement := range []string{
		"CREATE TABLE orders (order_id TEXT PRIMARY KEY)",
		"CREATE TABLE refunds (refund_id TEXT PRIMARY KEY)",
		"CREATE TABLE apps (app_id TEXT PRIMARY KEY)",
		"CREATE TABLE cards (card_id TEXT PRIMARY KEY)",
	} {
		require.NoError(t, db.Exec(statement).Error)
	}

	migrations, err := LoadVersionedMigrations("sqlite")
	require.NoError(t, err)
	require.Len(t, migrations, expectedMigrationCount)
	require.NoError(t, applyPendingVersionedMigrations(db, []VersionedMigration{migrations[30]}, "sqlite"))

	for _, column := range []string{
		"shop_contract_version", "expires_at", "currency", "total_amount_minor",
		"payment_provider", "payment_channel_snapshot_encrypted", "payment_init_status",
		"payment_payload_encrypted", "payment_claim_token", "lifecycle_fence",
	} {
		require.True(t, db.Migrator().HasColumn(&models.Order{}, column), "orders.%s", column)
	}
	for _, column := range []string{
		"currency", "refund_amount_minor", "shop_order_key", "claim_token",
		"claimed_at", "claim_expires_at", "lifecycle_fence",
	} {
		require.True(t, db.Migrator().HasColumn(&models.Refund{}, column), "refunds.%s", column)
	}
	for _, column := range []string{"lifecycle_state", "lifecycle_fence", "lifecycle_claim_token"} {
		require.True(t, db.Migrator().HasColumn(&models.App{}, column), "apps.%s", column)
	}
	for _, column := range []string{"source_fulfillment_id", "source"} {
		require.True(t, db.Migrator().HasColumn(&models.Card{}, column), "cards.%s", column)
	}
	for _, model := range []interface{}{
		&models.ShopOrderAccess{}, &models.ShopOrderSession{}, &models.ShopPaymentReceipt{},
		&models.OrderFulfillment{}, &models.ShopNotificationDelivery{},
	} {
		require.True(t, db.Migrator().HasTable(model), model)
	}
	require.True(t, db.Migrator().HasIndex(&models.ShopPaymentReceipt{}, "idx_shop_payment_receipts_key"))
	require.True(t, db.Migrator().HasIndex(&models.ShopNotificationDelivery{}, "idx_shop_notification_deliveries_event_generation"))
	require.True(t, db.Migrator().HasIndex(&models.Card{}, "idx_cards_source_fulfillment_id"))
	for _, indexedModel := range []struct {
		model interface{}
		index string
	}{
		{&models.ShopOrderAccess{}, "idx_shop_order_access_recovery_expires"},
		{&models.Refund{}, "idx_refunds_claim_token"},
		{&models.Refund{}, "idx_refunds_claim_expires_at"},
		{&models.Order{}, "idx_orders_shop_contract_version"},
		{&models.Order{}, "idx_orders_expires_at"},
		{&models.Order{}, "idx_orders_payment_init_status"},
		{&models.Order{}, "idx_orders_payment_next_check_at"},
		{&models.Order{}, "idx_orders_payment_claim_token"},
		{&models.Order{}, "idx_orders_payment_claim_expires_at"},
		{&models.App{}, "idx_apps_lifecycle_state"},
		{&models.App{}, "idx_apps_lifecycle_claim_token"},
		{&models.App{}, "idx_apps_lifecycle_claim_expires_at"},
		{&models.Card{}, "idx_cards_source"},
	} {
		require.True(t, db.Migrator().HasIndex(indexedModel.model, indexedModel.index), indexedModel.index)
	}
}

func TestGuestOrderSecurityMigrationUpgradesFromVersion30Idempotently(t *testing.T) {
	db := setupVersionedMigrationTestDB(t)
	require.NoError(t, db.AutoMigrate(append(databaseSchemaModels(), &SchemaMigration{})...))
	migrations, err := LoadVersionedMigrations("sqlite")
	require.NoError(t, err)
	require.Len(t, migrations, expectedMigrationCount)
	for _, migration := range migrations[:29] {
		require.NoError(t, db.Create(&SchemaMigration{
			Version: migration.Version, Name: migration.Name, Checksum: migration.Checksum,
		}).Error)
	}

	require.NoError(t, ApplyVersionedMigrations(db, "sqlite"))
	require.NoError(t, ApplyVersionedMigrations(db, "sqlite"))
	var records []SchemaMigration
	require.NoError(t, db.Order("version ASC").Find(&records).Error)
	require.Len(t, records, expectedMigrationCount)
	require.EqualValues(t, 30, records[29].Version)
	require.Equal(t, migrations[29].Checksum, records[29].Checksum)
	require.EqualValues(t, 31, records[30].Version)
	require.Equal(t, migrations[30].Checksum, records[30].Checksum)
	require.True(t, db.Migrator().HasTable(&models.ShopOrderAccess{}))
	require.True(t, db.Migrator().HasTable(&models.ShopOrderSession{}))
	require.True(t, db.Migrator().HasTable(&models.ShopPaymentReceipt{}))
	require.True(t, db.Migrator().HasTable(&models.OrderFulfillment{}))
	require.True(t, db.Migrator().HasTable(&models.ShopNotificationDelivery{}))
}

func TestGuestOrderSecurityMigrationIndexSkipMatchesExactName(t *testing.T) {
	db := setupVersionedMigrationTestDB(t)
	require.NoError(t, db.AutoMigrate(&models.Card{}))
	require.NoError(t, db.Migrator().DropIndex(&models.Card{}, "idx_cards_source_fulfillment_id"))
	require.True(t, db.Migrator().HasIndex(&models.Card{}, "idx_cards_source"))
	require.False(t, db.Migrator().HasIndex(&models.Card{}, "idx_cards_source_fulfillment_id"))

	migration := VersionedMigration{Version: 31}
	require.False(t, skipAlreadyAppliedMigrationStatement(
		db,
		migration,
		"CREATE UNIQUE INDEX IF NOT EXISTS idx_cards_source_fulfillment_id ON cards(source_fulfillment_id)",
	))
	require.True(t, skipAlreadyAppliedMigrationStatement(
		db,
		migration,
		"CREATE INDEX IF NOT EXISTS idx_cards_source ON cards(source)",
	))
}

func TestMCPTokenOwnerTypeMigrationIsIdempotentAfterAutoMigrate(t *testing.T) {
	db := setupVersionedMigrationTestDB(t)
	require.NoError(t, db.AutoMigrate(append(databaseSchemaModels(), &SchemaMigration{})...))

	migrations, err := LoadVersionedMigrations("sqlite")
	require.NoError(t, err)
	require.Len(t, migrations, expectedMigrationCount)
	for _, migration := range migrations[:34] {
		require.NoError(t, db.Create(&SchemaMigration{
			Version: migration.Version, Name: migration.Name, Checksum: migration.Checksum,
		}).Error)
	}

	require.NoError(t, ApplyVersionedMigrations(db, "sqlite"))
	require.NoError(t, ApplyVersionedMigrations(db, "sqlite"))
	require.True(t, db.Migrator().HasTable(&models.MCPToken{}))
	for _, index := range []string{
		"idx_mcp_tokens_prefix",
		"idx_mcp_tokens_token_hash",
		"idx_mcp_tokens_owner_type_created",
		"idx_mcp_tokens_expiry",
		"idx_mcp_tokens_revoked_at",
	} {
		require.True(t, db.Migrator().HasIndex(&models.MCPToken{}, index), index)
	}

	var record SchemaMigration
	require.NoError(t, db.Where("version = ?", 35).First(&record).Error)
	require.Equal(t, "mcp_token_owner_types", record.Name)
}

func TestMCPTokenMigrationCreatesTableOnLegacySchema(t *testing.T) {
	db := setupVersionedMigrationTestDB(t)
	require.NoError(t, db.AutoMigrate(&SchemaMigration{}))

	migrations, err := LoadVersionedMigrations("sqlite")
	require.NoError(t, err)
	require.Len(t, migrations, expectedMigrationCount)
	// Version 35 upgrades an existing table, so a legacy database must first
	// receive the original table-creation migration.
	require.NoError(t, applyVersionedMigration(db, migrations[33]))

	require.True(t, db.Migrator().HasTable(&models.MCPToken{}))
	for _, index := range []string{
		"idx_mcp_tokens_prefix",
		"idx_mcp_tokens_token_hash",
		"idx_mcp_tokens_owner_created",
		"idx_mcp_tokens_expiry",
		"idx_mcp_tokens_revoked_at",
	} {
		require.True(t, db.Migrator().HasIndex(&models.MCPToken{}, index), index)
	}
}

func TestMCPTokenOwnerTypeMigrationBackfillsLegacyTokens(t *testing.T) {
	db := setupVersionedMigrationTestDB(t)
	require.NoError(t, db.AutoMigrate(&SchemaMigration{}))

	migrations, err := LoadVersionedMigrations("sqlite")
	require.NoError(t, err)
	require.Len(t, migrations, expectedMigrationCount)
	require.NoError(t, applyVersionedMigration(db, migrations[33]))

	now := time.Now().UTC()
	require.NoError(t, db.Exec(`INSERT INTO mcp_tokens (
		token_id, owner_user_id, name, prefix, token_hash, permission_level,
		expires_at, created_at, updated_at
	) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		"legacy-mcp-token", "legacy-admin", "Legacy automation", "hlm_mcp_legacy",
		"legacy-hash", models.MCPTokenPermissionReadOnly, now.Add(time.Hour), now, now,
	).Error)

	require.NoError(t, applyVersionedMigration(db, migrations[34]))
	require.True(t, db.Migrator().HasColumn(&models.MCPToken{}, "owner_type"))
	require.True(t, db.Migrator().HasIndex(&models.MCPToken{}, "idx_mcp_tokens_owner_type_created"))

	var token models.MCPToken
	require.NoError(t, db.Where("token_id = ?", "legacy-mcp-token").First(&token).Error)
	require.Equal(t, models.MCPTokenOwnerTypeAdmin, token.OwnerType)
}

func TestMCPTokenMigrationResourcesAreDefinedForEveryDialect(t *testing.T) {
	for _, driver := range []string{"sqlite", "mysql", "postgres"} {
		t.Run(driver, func(t *testing.T) {
			migrations, err := LoadVersionedMigrations(driver)
			require.NoError(t, err)
			require.Len(t, migrations, expectedMigrationCount)

			createMigration := migrations[33]
			require.EqualValues(t, 34, createMigration.Version)
			require.Equal(t, "mcp_tokens", createMigration.Name)
			require.Contains(t, createMigration.SQL, "CREATE TABLE IF NOT EXISTS mcp_tokens")
			require.Contains(t, createMigration.SQL, "idx_mcp_tokens_prefix")
			require.Contains(t, createMigration.SQL, "idx_mcp_tokens_token_hash")
			require.Contains(t, createMigration.SQL, "idx_mcp_tokens_owner_created")
			require.Contains(t, createMigration.SQL, "idx_mcp_tokens_expiry")
			require.Contains(t, createMigration.SQL, "idx_mcp_tokens_revoked_at")

			ownerTypeMigration := migrations[34]
			require.EqualValues(t, 35, ownerTypeMigration.Version)
			require.Equal(t, "mcp_token_owner_types", ownerTypeMigration.Name)
			require.Contains(t, ownerTypeMigration.SQL, "owner_type")
			require.Contains(t, ownerTypeMigration.SQL, "idx_mcp_tokens_owner_type_created")
		})
	}
}

func TestProductCardFulfillmentContractMigrationBackfillsLegacySnapshots(t *testing.T) {
	db := setupVersionedMigrationTestDB(t)
	require.NoError(t, db.AutoMigrate(&SchemaMigration{}))
	require.NoError(t, db.Exec(`CREATE TABLE products (
		product_id TEXT PRIMARY KEY,
		app_id TEXT NOT NULL,
		type TEXT NOT NULL,
		time_value INTEGER NOT NULL DEFAULT 0,
		points_value INTEGER NOT NULL DEFAULT 0,
		is_permanent BOOLEAN NOT NULL DEFAULT FALSE,
		is_unlimited_points BOOLEAN NOT NULL DEFAULT FALSE,
		deleted_at DATETIME
	)`).Error)
	require.NoError(t, db.Exec(`CREATE TABLE orders (
		order_id TEXT PRIMARY KEY,
		app_id TEXT NOT NULL,
		product_type TEXT,
		time_value INTEGER NOT NULL DEFAULT 0,
		points_value INTEGER NOT NULL DEFAULT 0,
		is_permanent BOOLEAN NOT NULL DEFAULT FALSE,
		is_unlimited_points BOOLEAN NOT NULL DEFAULT FALSE
	)`).Error)
	require.NoError(t, db.Exec(`CREATE TABLE supply_orders (
		supply_order_id INTEGER PRIMARY KEY AUTOINCREMENT,
		order_id TEXT NOT NULL,
		app_id TEXT NOT NULL,
		product_id TEXT,
		product_type TEXT,
		time_value INTEGER NOT NULL DEFAULT 0,
		points_value INTEGER NOT NULL DEFAULT 0,
		is_permanent BOOLEAN NOT NULL DEFAULT FALSE,
		is_unlimited_points BOOLEAN NOT NULL DEFAULT FALSE,
		status TEXT NOT NULL
	)`).Error)

	require.NoError(t, db.Exec(`INSERT INTO products
		(product_id, app_id, type, time_value, points_value, is_permanent, is_unlimited_points)
		VALUES
		('product-time', 'app-a', 'time', 30, 0, FALSE, FALSE),
		('product-unlimited', 'app-a', 'points', 0, 0, FALSE, TRUE),
		('product-invalid', 'app-a', 'time', 0, 0, FALSE, FALSE),
		('product-cross-app', 'app-b', 'time', 90, 0, FALSE, FALSE)`).Error)
	require.NoError(t, db.Exec(`INSERT INTO products
		(product_id, app_id, type, time_value, points_value, is_permanent, is_unlimited_points, deleted_at)
		VALUES ('product-deleted', 'app-a', 'time', 45, 0, FALSE, FALSE, CURRENT_TIMESTAMP)`).Error)
	require.NoError(t, db.Exec(`INSERT INTO orders
		(order_id, app_id, product_type, time_value, points_value, is_permanent, is_unlimited_points)
		VALUES ('order-legacy', 'app-a', 'time', 7, 0, FALSE, FALSE)`).Error)
	require.NoError(t, db.Exec(`INSERT INTO supply_orders
		(order_id, app_id, product_id, product_type, time_value, points_value, is_permanent, is_unlimited_points, status)
		VALUES
		('supply-self', 'app-a', 'product-time', 'time', 10, 0, FALSE, FALSE, 'pending'),
		('supply-backfill-time', 'app-a', 'product-time', '', 0, 0, FALSE, FALSE, 'pending'),
		('supply-backfill-failed', 'app-a', 'product-time', '', 0, 0, FALSE, FALSE, 'failed'),
		('supply-backfill-unlimited', 'app-a', 'product-unlimited', '', 0, 0, FALSE, FALSE, 'pending'),
		('supply-missing-product', 'app-a', 'product-missing', '', 0, 0, FALSE, FALSE, 'pending'),
		('supply-cross-app', 'app-a', 'product-cross-app', '', 0, 0, FALSE, FALSE, 'pending'),
		('supply-deleted-product', 'app-a', 'product-deleted', '', 0, 0, FALSE, FALSE, 'pending'),
		('supply-invalid-product', 'app-a', 'product-invalid', '', 0, 0, FALSE, FALSE, 'failed'),
		('supply-invalid-self', 'app-a', 'product-time', 'time', 0, 5, FALSE, FALSE, 'pending'),
		('supply-completed', 'app-a', 'product-time', '', 0, 0, FALSE, FALSE, 'completed')`).Error)

	migrations, err := LoadVersionedMigrations("sqlite")
	require.NoError(t, err)
	require.Len(t, migrations, expectedMigrationCount)
	require.NoError(t, applyPendingVersionedMigrations(db, []VersionedMigration{migrations[29]}, "sqlite"))

	type contractState struct {
		OrderID           string
		ProductType       string
		TimeValue         int
		PointsValue       int
		IsPermanent       bool
		IsUnlimitedPoints bool
		CardUsageType     string
		UnbindQuota       int
		SnapshotStatus    string
		SnapshotSource    string
		Status            string
	}
	var productState struct {
		CardUsageType string
		UnbindQuota   int
	}
	require.NoError(t, db.Table("products").Select("card_usage_type, unbind_quota").Where("product_id = ?", "product-time").Scan(&productState).Error)
	require.Equal(t, "login", productState.CardUsageType)
	require.Zero(t, productState.UnbindQuota)
	var orderState struct {
		CardUsageType string
		UnbindQuota   int
	}
	require.NoError(t, db.Table("orders").Select("card_usage_type, unbind_quota").Where("order_id = ?", "order-legacy").Scan(&orderState).Error)
	require.Equal(t, "login", orderState.CardUsageType)
	require.Zero(t, orderState.UnbindQuota)

	var rows []contractState
	require.NoError(t, db.Table("supply_orders").Order("order_id ASC").Scan(&rows).Error)
	require.Len(t, rows, 10)
	byOrderID := make(map[string]contractState, len(rows))
	for _, row := range rows {
		byOrderID[row.OrderID] = row
		require.Equal(t, "login", row.CardUsageType)
		require.Zero(t, row.UnbindQuota)
	}

	self := byOrderID["supply-self"]
	require.Equal(t, "time", self.ProductType)
	require.Equal(t, 10, self.TimeValue)
	require.Equal(t, "ready", self.SnapshotStatus)
	require.Equal(t, "self", self.SnapshotSource)

	backfilledTime := byOrderID["supply-backfill-time"]
	require.Equal(t, "time", backfilledTime.ProductType)
	require.Equal(t, 30, backfilledTime.TimeValue)
	require.Equal(t, "ready", backfilledTime.SnapshotStatus)
	require.Equal(t, "legacy_product_backfill", backfilledTime.SnapshotSource)
	backfilledFailed := byOrderID["supply-backfill-failed"]
	require.Equal(t, 30, backfilledFailed.TimeValue)
	require.Equal(t, "failed", backfilledFailed.Status)
	require.Equal(t, "legacy_product_backfill", backfilledFailed.SnapshotSource)

	backfilledUnlimited := byOrderID["supply-backfill-unlimited"]
	require.Equal(t, "points", backfilledUnlimited.ProductType)
	require.True(t, backfilledUnlimited.IsUnlimitedPoints)
	require.Equal(t, "ready", backfilledUnlimited.SnapshotStatus)
	require.Equal(t, "legacy_product_backfill", backfilledUnlimited.SnapshotSource)

	for _, orderID := range []string{"supply-missing-product", "supply-cross-app", "supply-deleted-product", "supply-invalid-product", "supply-invalid-self"} {
		state := byOrderID[orderID]
		require.Equal(t, "manual_review", state.SnapshotStatus, orderID)
		require.Equal(t, "self", state.SnapshotSource, orderID)
	}
	require.Equal(t, "failed", byOrderID["supply-invalid-product"].Status)
	completed := byOrderID["supply-completed"]
	require.Empty(t, completed.ProductType)
	require.Zero(t, completed.TimeValue)
	require.Equal(t, "ready", completed.SnapshotStatus)
	require.Equal(t, "self", completed.SnapshotSource)

	require.NoError(t, db.Exec("UPDATE products SET time_value = 99 WHERE product_id = ?", "product-time").Error)
	require.NoError(t, db.Where("version = ?", 30).Delete(&SchemaMigration{}).Error)
	require.NoError(t, applyPendingVersionedMigrations(db, []VersionedMigration{migrations[29]}, "sqlite"))
	var frozen contractState
	require.NoError(t, db.Table("supply_orders").Where("order_id = ?", "supply-backfill-time").Scan(&frozen).Error)
	require.Equal(t, 30, frozen.TimeValue)
	require.Equal(t, "legacy_product_backfill", frozen.SnapshotSource)
}

func TestApplyVersionedMigrationsAddsWebhookDeliveryClaimExpiryToLegacyTable(t *testing.T) {
	db := setupVersionedMigrationTestDB(t)
	require.NoError(t, db.AutoMigrate(&models.Order{}))
	createLegacyVersionedMigrationTables(t, db)

	require.NoError(t, ApplyVersionedMigrations(db, "sqlite"))
	require.True(t, db.Migrator().HasColumn(&models.WebhookDelivery{}, "claim_expires_at"))
	require.True(t, db.Migrator().HasIndex(&models.WebhookDelivery{}, "idx_webhook_deliveries_claim_expires_at"))

	require.NoError(t, db.Exec("INSERT INTO webhook_deliveries (delivery_id, status, claim_expires_at) VALUES (?, ?, ?)", "delivery-legacy", "processing", "2026-01-01T00:00:00Z").Error)
	var claimExpiresAt string
	require.NoError(t, db.Raw("SELECT claim_expires_at FROM webhook_deliveries WHERE delivery_id = ?", "delivery-legacy").Scan(&claimExpiresAt).Error)
	require.Equal(t, "2026-01-01T00:00:00Z", claimExpiresAt)

	require.NoError(t, ApplyVersionedMigrations(db, "sqlite"))
}

func TestApplyVersionedMigrationsIsIdempotent(t *testing.T) {
	db := setupVersionedMigrationTestDB(t)
	require.NoError(t, db.AutoMigrate(&models.Order{}))
	createLegacyVersionedMigrationTables(t, db)

	require.NoError(t, ApplyVersionedMigrations(db, "sqlite"))
	require.NoError(t, ApplyVersionedMigrations(db, "sqlite"))

	var count int64
	require.NoError(t, db.Model(&SchemaMigration{}).Where("version = ?", 1).Count(&count).Error)
	require.EqualValues(t, 1, count)
	require.NoError(t, db.Model(&SchemaMigration{}).Where("version = ?", 2).Count(&count).Error)
	require.EqualValues(t, 1, count)
}

func TestApplyVersionedMigrationsSerializesConcurrentSQLiteRunners(t *testing.T) {
	databasePath := filepath.Join(t.TempDir(), "versioned-migrations.db")
	first, err := gorm.Open(sqlite.Open(databasePath), &gorm.Config{})
	require.NoError(t, err)
	second, err := gorm.Open(sqlite.Open(databasePath), &gorm.Config{})
	require.NoError(t, err)

	for _, db := range []*gorm.DB{first, second} {
		sqlDB, dbErr := db.DB()
		require.NoError(t, dbErr)
		sqlDB.SetMaxOpenConns(1)
		t.Cleanup(func() { require.NoError(t, sqlDB.Close()) })
		require.NoError(t, db.Exec("PRAGMA busy_timeout = 5000").Error)
	}

	require.NoError(t, first.AutoMigrate(&models.Order{}))
	createLegacyVersionedMigrationTables(t, first)

	start := make(chan struct{})
	errs := make(chan error, 2)
	var runners sync.WaitGroup
	for _, db := range []*gorm.DB{first, second} {
		runners.Add(1)
		go func(db *gorm.DB) {
			defer runners.Done()
			<-start
			errs <- ApplyVersionedMigrations(db, "sqlite")
		}(db)
	}
	close(start)
	runners.Wait()
	close(errs)

	for err := range errs {
		require.NoError(t, err)
	}
	require.NoError(t, CheckVersionedMigrationStatus(first, "sqlite"))

	var records []SchemaMigration
	require.NoError(t, first.Order("version ASC").Find(&records).Error)
	require.Len(t, records, expectedMigrationCount)
}

func TestMySQLMigrationLockNameScopesByDatabase(t *testing.T) {
	first, err := mysqlMigrationLockName("hexlm_primary")
	require.NoError(t, err)
	same, err := mysqlMigrationLockName("hexlm_primary")
	require.NoError(t, err)
	second, err := mysqlMigrationLockName("hexlm_secondary")
	require.NoError(t, err)

	require.Equal(t, first, same)
	require.NotEqual(t, first, second)
	require.LessOrEqual(t, len(first), 64)
	require.Error(t, func() error {
		_, err := mysqlMigrationLockName("")
		return err
	}())
}

func TestSQLiteVersionedMigrationLockRollsBackFailedDDLAndAllowsRecovery(t *testing.T) {
	databasePath := filepath.Join(t.TempDir(), "versioned-migration-recovery.db")
	first, err := gorm.Open(sqlite.Open(databasePath), &gorm.Config{})
	require.NoError(t, err)
	second, err := gorm.Open(sqlite.Open(databasePath), &gorm.Config{})
	require.NoError(t, err)
	for _, db := range []*gorm.DB{first, second} {
		sqlDB, dbErr := db.DB()
		require.NoError(t, dbErr)
		sqlDB.SetMaxOpenConns(1)
		t.Cleanup(func() { require.NoError(t, sqlDB.Close()) })
	}

	err = withVersionedMigrationLock(first, "sqlite", func(lockedDB *gorm.DB) error {
		return applyVersionedMigrationStatements(lockedDB, VersionedMigration{
			Version:  999,
			Name:     "failure_recovery_probe",
			Driver:   "sqlite",
			SQL:      "CREATE TABLE migration_failure_probe (id INTEGER PRIMARY KEY); INVALID MIGRATION SQL;",
			Checksum: "failure-recovery-probe",
		})
	})
	require.Error(t, err)
	require.False(t, first.Migrator().HasTable("migration_failure_probe"))
	require.False(t, first.Migrator().HasTable(&SchemaMigration{}))

	recovered := false
	require.NoError(t, withVersionedMigrationLock(second, "sqlite", func(*gorm.DB) error {
		recovered = true
		return nil
	}))
	require.True(t, recovered)
}

func TestVersionedMigrationServerLocksSerializeConnections(t *testing.T) {
	tests := []struct {
		name   string
		driver string
		dsnEnv string
		open   func(string) (*gorm.DB, error)
	}{
		{
			name:   "mysql",
			driver: "mysql",
			dsnEnv: "HEXLM_TEST_MYSQL_DSN",
			open: func(dsn string) (*gorm.DB, error) {
				return gorm.Open(mysql.Open(dsn), &gorm.Config{})
			},
		},
		{
			name:   "postgres",
			driver: "postgres",
			dsnEnv: "HEXLM_TEST_POSTGRES_DSN",
			open: func(dsn string) (*gorm.DB, error) {
				return gorm.Open(postgres.Open(dsn), &gorm.Config{})
			},
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			dsn := os.Getenv(test.dsnEnv)
			if dsn == "" {
				t.Skipf("set %s to run the server lock integration test", test.dsnEnv)
			}
			first, err := test.open(dsn)
			require.NoError(t, err)
			second, err := test.open(dsn)
			require.NoError(t, err)
			for _, db := range []*gorm.DB{first, second} {
				sqlDB, dbErr := db.DB()
				require.NoError(t, dbErr)
				sqlDB.SetMaxOpenConns(1)
				t.Cleanup(func() { require.NoError(t, sqlDB.Close()) })
			}

			ownerEntered := make(chan struct{})
			releaseOwner := make(chan struct{})
			ownerErr := make(chan error, 1)
			go func() {
				ownerErr <- withVersionedMigrationLock(first, test.driver, func(*gorm.DB) error {
					close(ownerEntered)
					<-releaseOwner
					return nil
				})
			}()
			<-ownerEntered

			secondEntered := make(chan struct{})
			secondErr := make(chan error, 1)
			go func() {
				secondErr <- withVersionedMigrationLock(second, test.driver, func(*gorm.DB) error {
					close(secondEntered)
					return nil
				})
			}()

			select {
			case <-secondEntered:
				t.Fatal("second connection acquired the migration lock while the owner still held it")
			case <-time.After(250 * time.Millisecond):
			}

			close(releaseOwner)
			require.NoError(t, <-ownerErr)
			require.NoError(t, <-secondErr)
			select {
			case <-secondEntered:
			case <-time.After(5 * time.Second):
				t.Fatal("second connection did not acquire the migration lock after release")
			}
		})
	}
}

func TestServerVersionedMigrationLockAppliesAndCommitsMigration(t *testing.T) {
	tests := []struct {
		name   string
		driver string
		dsnEnv string
		open   func(string) (*gorm.DB, error)
	}{
		{
			name:   "mysql",
			driver: "mysql",
			dsnEnv: "HEXLM_TEST_MYSQL_DSN",
			open: func(dsn string) (*gorm.DB, error) {
				return gorm.Open(mysql.Open(dsn), &gorm.Config{})
			},
		},
		{
			name:   "postgres",
			driver: "postgres",
			dsnEnv: "HEXLM_TEST_POSTGRES_DSN",
			open: func(dsn string) (*gorm.DB, error) {
				return gorm.Open(postgres.Open(dsn), &gorm.Config{})
			},
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			dsn := os.Getenv(test.dsnEnv)
			if dsn == "" {
				t.Skipf("set %s to run the server migration integration test", test.dsnEnv)
			}
			db, err := test.open(dsn)
			require.NoError(t, err)
			sqlDB, err := db.DB()
			require.NoError(t, err)
			t.Cleanup(func() { require.NoError(t, sqlDB.Close()) })
			require.NoError(t, ensureSchemaMigrationsTable(db))

			suffix := strings.ReplaceAll(uuid.NewString(), "-", "")[:12]
			tableName := "migration_lock_commit_probe_" + suffix
			migration := VersionedMigration{
				Version:  time.Now().UnixNano(),
				Name:     "server_lock_commit_probe_" + suffix,
				Driver:   test.driver,
				SQL:      "CREATE TABLE " + tableName + " (id BIGINT PRIMARY KEY)",
				Checksum: "server-lock-commit-probe-" + suffix,
			}
			t.Cleanup(func() { _ = db.Migrator().DropTable(tableName) })
			require.NoError(t, withVersionedMigrationLock(db, test.driver, func(lockedDB *gorm.DB) error {
				return applyVersionedMigration(lockedDB, migration)
			}))
			require.True(t, db.Migrator().HasTable(tableName))

			applied, err := getAppliedMigration(db, migration.Version)
			require.NoError(t, err)
			require.NotNil(t, applied)
		})
	}
}

func TestMySQLMigrationSkipsAlreadyAppliedDDLAfterPartialFailure(t *testing.T) {
	db := setupVersionedMigrationTestDB(t)
	require.NoError(t, db.AutoMigrate(&models.Order{}))
	createLegacyVersionedMigrationTables(t, db)
	require.NoError(t, db.Exec("ALTER TABLE orders ADD COLUMN payment_no_unique TEXT").Error)
	require.NoError(t, db.Exec("CREATE UNIQUE INDEX idx_orders_payment_no_unique ON orders(payment_no_unique)").Error)

	migration := VersionedMigration{Driver: "mysql", Version: 2, Name: "unique_order_payment_no"}
	require.True(t, skipAlreadyAppliedMigrationStatement(db, migration, "ALTER TABLE orders ADD COLUMN payment_no_unique VARCHAR(64)"))
	require.True(t, skipAlreadyAppliedMigrationStatement(db, migration, "CREATE UNIQUE INDEX idx_orders_payment_no_unique ON orders(payment_no_unique)"))
}

func TestPromotionMigrationDoesNotSkipGeneratedCodeKeyWhenCodeExists(t *testing.T) {
	db := setupVersionedMigrationTestDB(t)
	require.NoError(t, db.AutoMigrate(&models.Promotion{}))

	migration := VersionedMigration{Driver: "mysql", Version: 33, Name: "promotion_codes"}
	require.False(t, skipAlreadyAppliedMigrationStatement(db, migration,
		"ALTER TABLE promotions ADD COLUMN code_key VARCHAR(64) GENERATED ALWAYS AS (NULLIF(code, '')) STORED"))
}

func TestMySQLWebhookMigrationSkipsAlreadyAppliedDDLAfterPartialFailure(t *testing.T) {
	db := setupVersionedMigrationTestDB(t)
	createLegacyVersionedMigrationTables(t, db)
	require.NoError(t, db.Exec("ALTER TABLE webhook_deliveries ADD COLUMN claim_expires_at DATETIME").Error)
	require.NoError(t, db.Exec("CREATE INDEX idx_webhook_deliveries_claim_expires_at ON webhook_deliveries(claim_expires_at)").Error)

	migration := VersionedMigration{Driver: "mysql", Version: 3, Name: "webhook_delivery_claim_expires_at"}
	require.True(t, skipAlreadyAppliedMigrationStatement(db, migration, "ALTER TABLE webhook_deliveries ADD COLUMN claim_expires_at DATETIME NULL"))
	require.True(t, skipAlreadyAppliedMigrationStatement(db, migration, "CREATE INDEX idx_webhook_deliveries_claim_expires_at ON webhook_deliveries(claim_expires_at)"))
}

func TestMySQLClientConfigNonceMigrationSkipsAutoMigratedIndexes(t *testing.T) {
	db := setupVersionedMigrationTestDB(t)
	require.NoError(t, db.AutoMigrate(&models.ClientConfigNonce{}))

	migration := VersionedMigration{Driver: "mysql", Version: 6, Name: "client_config_nonces"}
	require.True(t, skipAlreadyAppliedMigrationStatement(db, migration, "CREATE UNIQUE INDEX idx_client_config_nonces_app_hash ON client_config_nonces(app_id, nonce_hash)"))
	require.True(t, skipAlreadyAppliedMigrationStatement(db, migration, "CREATE INDEX idx_client_config_nonces_expires_at ON client_config_nonces(expires_at)"))
}

func TestMySQLCloudStorageUniqueIndexMigrationSkipsCreatedIndexAfterPartialFailure(t *testing.T) {
	db := setupVersionedMigrationTestDB(t)
	require.NoError(t, db.AutoMigrate(&models.CloudStorage{}))
	require.NoError(t, db.Exec("CREATE UNIQUE INDEX idx_cloud_storage_owner_app_path ON cloud_storage(user_id, app_id, path)").Error)

	migration := VersionedMigration{Driver: "mysql", Version: 19, Name: "cloud_storage_unique_index"}
	require.True(t, skipAlreadyAppliedMigrationStatement(db, migration, "CREATE UNIQUE INDEX idx_cloud_storage_owner_app_path ON cloud_storage(user_id, app_id, path)"))
}

func TestCredentialVerifierStorageMigrationSkipsAutoMigratedColumns(t *testing.T) {
	db := setupVersionedMigrationTestDB(t)
	require.NoError(t, db.AutoMigrate(&models.VerificationCode{}))

	migration := VersionedMigration{Driver: "mysql", Version: 7, Name: "credential_verifier_storage"}
	require.True(t, skipAlreadyAppliedMigrationStatement(db, migration, "ALTER TABLE verification_codes MODIFY COLUMN code VARCHAR(64) NOT NULL"))
	require.True(t, skipAlreadyAppliedMigrationStatement(db, migration, "ALTER TABLE verification_codes ADD COLUMN code_salt VARCHAR(32) NULL"))
	require.True(t, skipAlreadyAppliedMigrationStatement(db, migration, "ALTER TABLE verification_codes ADD COLUMN code_version VARCHAR(10) NOT NULL DEFAULT 'v1'"))
}

func TestAppFileCleanupTaskMigrationSkipsAutoMigratedIndexes(t *testing.T) {
	db := setupVersionedMigrationTestDB(t)
	require.NoError(t, db.AutoMigrate(&models.AppFileCleanupTask{}))

	migration := VersionedMigration{Driver: "mysql", Version: 8, Name: "app_file_cleanup_tasks"}
	require.True(t, skipAlreadyAppliedMigrationStatement(db, migration, "CREATE UNIQUE INDEX idx_app_file_cleanup_tasks_app_resource ON app_file_cleanup_tasks(app_id, resource_type)"))
	require.True(t, skipAlreadyAppliedMigrationStatement(db, migration, "CREATE INDEX idx_app_file_cleanup_tasks_due ON app_file_cleanup_tasks(status, next_attempt_at)"))
}

func TestPromotionUsageMigrationSkipsAutoMigratedIndexes(t *testing.T) {
	db := setupVersionedMigrationTestDB(t)
	require.NoError(t, db.AutoMigrate(&models.PromotionUsage{}))

	migration := VersionedMigration{Driver: "mysql", Version: 9, Name: "promotion_usages"}
	require.True(t, skipAlreadyAppliedMigrationStatement(db, migration, "CREATE UNIQUE INDEX idx_promotion_usages_order_id ON promotion_usages(order_id)"))
	require.True(t, skipAlreadyAppliedMigrationStatement(db, migration, "CREATE INDEX idx_promotion_usages_promotion_buyer_status ON promotion_usages(promotion_id, buyer_key, status)"))
	require.True(t, skipAlreadyAppliedMigrationStatement(db, migration, "CREATE INDEX idx_promotion_usages_app_id ON promotion_usages(app_id)"))
}

func TestVersionedMigrationsSkipColumnsAlreadyCreatedByCurrentModels(t *testing.T) {
	db := setupVersionedMigrationTestDB(t)
	require.NoError(t, db.AutoMigrate(
		&models.WebhookDelivery{},
		&models.App{},
		&models.AnnouncementTask{},
	))

	testCases := []struct {
		name      string
		migration VersionedMigration
		statement string
	}{
		{
			name:      "postgres webhook claim expiry",
			migration: VersionedMigration{Driver: "postgres", Version: 3, Name: "webhook_delivery_claim_expires_at"},
			statement: "ALTER TABLE webhook_deliveries ADD COLUMN claim_expires_at TIMESTAMP WITH TIME ZONE",
		},
		{
			name:      "mysql app sort order",
			migration: VersionedMigration{Driver: "mysql", Version: 4, Name: "app_sort_order"},
			statement: "ALTER TABLE apps ADD COLUMN sort_order INT NOT NULL DEFAULT 0",
		},
		{
			name:      "postgres announcement task category",
			migration: VersionedMigration{Driver: "postgres", Version: 5, Name: "announcement_task_category"},
			statement: "ALTER TABLE announcement_tasks ADD COLUMN category VARCHAR(20) NOT NULL DEFAULT 'user'",
		},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			require.True(t, skipAlreadyAppliedMigrationStatement(db, testCase.migration, testCase.statement))
		})
	}
}

func TestMySQLClientConfigNonceMigrationAddsMissingIndexesToExistingTable(t *testing.T) {
	db := setupVersionedMigrationTestDB(t)
	require.NoError(t, db.AutoMigrate(&SchemaMigration{}))
	require.NoError(t, db.Exec(`CREATE TABLE client_config_nonces (
		id VARCHAR(36) PRIMARY KEY,
		app_id VARCHAR(36) NOT NULL,
		nonce_hash CHAR(64) NOT NULL,
		expires_at DATETIME NOT NULL,
		created_at DATETIME NOT NULL
	)`).Error)

	migrations, err := LoadVersionedMigrations("mysql")
	require.NoError(t, err)
	require.NoError(t, applyVersionedMigration(db, migrations[5]))
	require.True(t, db.Migrator().HasIndex(&models.ClientConfigNonce{}, "idx_client_config_nonces_app_hash"))
	require.True(t, db.Migrator().HasIndex(&models.ClientConfigNonce{}, "idx_client_config_nonces_expires_at"))

	now := time.Now().UTC()
	require.NoError(t, db.Create(&models.ClientConfigNonce{AppID: "app-mysql-migration", NonceHash: "hash", ExpiresAt: now, CreatedAt: now}).Error)
	require.Error(t, db.Create(&models.ClientConfigNonce{AppID: "app-mysql-migration", NonceHash: "hash", ExpiresAt: now, CreatedAt: now}).Error)

	var applied int64
	require.NoError(t, db.Model(&SchemaMigration{}).Where("version = ?", 6).Count(&applied).Error)
	require.EqualValues(t, 1, applied)
}

func TestApplyVersionedMigrationsAddsUniqueOrderPaymentNoIndex(t *testing.T) {
	db := setupVersionedMigrationTestDB(t)
	require.NoError(t, db.AutoMigrate(&models.Order{}))
	createLegacyVersionedMigrationTables(t, db)

	require.NoError(t, ApplyVersionedMigrations(db, "sqlite"))

	require.NoError(t, db.Create(&models.Order{
		OrderID:     "order-payment-no-a",
		OrderNo:     "ORD-PAYMENT-NO-A",
		AppID:       "app-payment-no",
		Status:      models.OrderStatusPaid,
		PaymentNo:   "TRADE-UNIQUE",
		TotalAmount: 100,
	}).Error)
	require.NoError(t, db.Create(&models.Order{
		OrderID:   "order-payment-no-empty-a",
		OrderNo:   "ORD-PAYMENT-NO-EMPTY-A",
		AppID:     "app-payment-no",
		Status:    models.OrderStatusPending,
		PaymentNo: "",
	}).Error)
	require.NoError(t, db.Create(&models.Order{
		OrderID:   "order-payment-no-empty-b",
		OrderNo:   "ORD-PAYMENT-NO-EMPTY-B",
		AppID:     "app-payment-no",
		Status:    models.OrderStatusPending,
		PaymentNo: "",
	}).Error)

	err := db.Create(&models.Order{
		OrderID:     "order-payment-no-b",
		OrderNo:     "ORD-PAYMENT-NO-B",
		AppID:       "app-payment-no",
		Status:      models.OrderStatusPaid,
		PaymentNo:   "TRADE-UNIQUE",
		TotalAmount: 100,
	}).Error
	require.Error(t, err)
	require.Contains(t, strings.ToLower(err.Error()), "unique")
}

func TestCheckVersionedMigrationStatusRequiresBaseline(t *testing.T) {
	db := setupVersionedMigrationTestDB(t)

	err := CheckVersionedMigrationStatus(db, "sqlite")
	require.Error(t, err)
	require.Contains(t, err.Error(), "schema_migrations table missing")
}

func TestCheckVersionedMigrationStatusDetectsChecksumMismatch(t *testing.T) {
	db := setupVersionedMigrationTestDB(t)
	require.NoError(t, db.AutoMigrate(&SchemaMigration{}))
	require.NoError(t, db.Create(&SchemaMigration{
		Version:  1,
		Name:     "baseline",
		Checksum: "bad-checksum",
	}).Error)

	err := CheckVersionedMigrationStatus(db, "sqlite")
	require.Error(t, err)
	require.Contains(t, err.Error(), "checksum mismatch")
}

func TestMigrationChecksumIgnoresLineEndings(t *testing.T) {
	lf := "ALTER TABLE orders ADD COLUMN x TEXT NOT NULL DEFAULT '';\nALTER TABLE orders ADD COLUMN y INTEGER NOT NULL DEFAULT 0;\n"
	crlf := strings.ReplaceAll(lf, "\n", "\r\n")

	require.Equal(t, migrationChecksum(lf), migrationChecksum(crlf),
		"an EOL-only change (e.g. LF -> CRLF by a Windows tool) must not alter the migration checksum")

	altered := strings.Replace(lf, "NOT NULL DEFAULT ''", "NOT NULL DEFAULT 'changed'", 1)
	require.NotEqual(t, migrationChecksum(lf), migrationChecksum(altered),
		"a real content change must still be detected by the checksum")
}

func TestLoadVersionedMigrationsSupportsMySQLBaseline(t *testing.T) {
	migrations, err := LoadVersionedMigrations("mysql")
	require.NoError(t, err)
	require.Len(t, migrations, expectedMigrationCount)
	require.EqualValues(t, 1, migrations[0].Version)
	require.Equal(t, "baseline", migrations[0].Name)
	require.Equal(t, "mysql", migrations[0].Driver)
	require.EqualValues(t, 2, migrations[1].Version)
	require.Equal(t, "unique_order_payment_no", migrations[1].Name)
	require.Equal(t, "mysql", migrations[1].Driver)
	require.EqualValues(t, 3, migrations[2].Version)
	require.Equal(t, "webhook_delivery_claim_expires_at", migrations[2].Name)
	require.EqualValues(t, 4, migrations[3].Version)
	require.Equal(t, "app_sort_order", migrations[3].Name)
	require.EqualValues(t, 5, migrations[4].Version)
	require.Equal(t, "announcement_task_category", migrations[4].Name)
	require.EqualValues(t, 6, migrations[5].Version)
	require.Equal(t, "client_config_nonces", migrations[5].Name)
	require.EqualValues(t, 7, migrations[6].Version)
	require.Equal(t, "credential_verifier_storage", migrations[6].Name)
	require.EqualValues(t, 8, migrations[7].Version)
	require.Equal(t, "app_file_cleanup_tasks", migrations[7].Name)
	require.EqualValues(t, 9, migrations[8].Version)
	require.Equal(t, "promotion_usages", migrations[8].Name)
	require.EqualValues(t, 10, migrations[9].Version)
	require.Equal(t, "log_pagination_indexes", migrations[9].Name)
	require.EqualValues(t, 11, migrations[10].Version)
	require.Equal(t, "script_error_log_indexes", migrations[10].Name)
	require.EqualValues(t, 12, migrations[11].Version)
	require.Equal(t, "supply_order_query_indexes", migrations[11].Name)
	require.EqualValues(t, 13, migrations[12].Version)
	require.Equal(t, "agent_audit_sync_indexes", migrations[12].Name)
	require.EqualValues(t, 14, migrations[13].Version)
	require.Equal(t, "scheduled_query_indexes", migrations[13].Name)
	require.EqualValues(t, 15, migrations[14].Version)
	require.Equal(t, "session_liveness_indexes", migrations[14].Name)
	require.EqualValues(t, 16, migrations[15].Version)
	require.Equal(t, "queue_claim_indexes", migrations[15].Name)
	require.EqualValues(t, 17, migrations[16].Version)
	require.Equal(t, "scheduler_leases", migrations[16].Name)
	require.EqualValues(t, 18, migrations[17].Version)
	require.Equal(t, "cross_application_log_indexes", migrations[17].Name)
	require.EqualValues(t, 19, migrations[18].Version)
	require.Equal(t, "cloud_storage_unique_index", migrations[18].Name)
	require.EqualValues(t, 20, migrations[19].Version)
	require.Equal(t, "cloud_config_key_integrity", migrations[19].Name)
	require.EqualValues(t, 21, migrations[20].Version)
	require.Equal(t, "cloud_push_target_contract", migrations[20].Name)
	require.Equal(t, "mysql", migrations[2].Driver)
}

func TestPaidAtTimeMigrationQuarantinesLegacyRowsAndIsIdempotent(t *testing.T) {
	db := setupVersionedMigrationTestDB(t)
	require.NoError(t, db.AutoMigrate(&models.Order{}, &SchemaMigration{}))
	legacyPaidAt := time.Date(2026, 7, 30, 10, 11, 12, 0, time.UTC)
	require.NoError(t, db.Create(&models.Order{
		OrderID: "order-paid-time-legacy",
		OrderNo: "order-paid-time-legacy",
		AppID:   "app-paid-time-legacy",
		Status:  models.OrderStatusPaid,
		PaidAt:  &legacyPaidAt,
	}).Error)

	migrations, err := LoadVersionedMigrations("sqlite")
	require.NoError(t, err)
	require.Len(t, migrations, expectedMigrationCount)
	for _, migration := range migrations[:26] {
		require.NoError(t, db.Create(&SchemaMigration{
			Version:  migration.Version,
			Name:     migration.Name,
			Checksum: migration.Checksum,
		}).Error)
	}

	require.NoError(t, applySQLiteVersionedMigrationForTest(db, migrations[26]))
	require.NoError(t, applySQLiteVersionedMigrationForTest(db, migrations[26]))

	var storedPaidAt string
	require.NoError(t, db.Raw("SELECT paid_at FROM orders WHERE order_id = ?", "order-paid-time-legacy").Scan(&storedPaidAt).Error)
	require.Contains(t, storedPaidAt, "2026-07-30")
	var canonical sql.NullInt64
	require.NoError(t, db.Raw("SELECT paid_at_unix_ms FROM orders WHERE order_id = ?", "order-paid-time-legacy").Scan(&canonical).Error)
	require.False(t, canonical.Valid)

	var caseCount int64
	require.NoError(t, db.Table("order_paid_time_reconciliation_cases").Where("order_id = ? AND status = ?", "order-paid-time-legacy", "pending").Count(&caseCount).Error)
	require.EqualValues(t, 1, caseCount)
}

func TestCloudConfigKeyIntegrityMigrationQuarantinesLegacyDuplicates(t *testing.T) {
	db := setupVersionedMigrationTestDB(t)
	createLegacyCloudConfigsTable(t, db)
	require.NoError(t, db.AutoMigrate(&SchemaMigration{}))

	insertLegacyCloudConfig := func(id, key, status string, deletedAt any) {
		t.Helper()
		require.NoError(t, db.Exec(
			"INSERT INTO cloud_configs (id, app_id, key, status, deleted_at, updated_at) VALUES (?, ?, ?, ?, ?, CURRENT_TIMESTAMP)",
			id, "app-1", key, status, deletedAt,
		).Error)
	}
	insertLegacyCloudConfig("duplicate-a", "feature_flag", models.CloudConfigStatusActive, nil)
	insertLegacyCloudConfig("duplicate-b", "feature_flag", models.CloudConfigStatusActive, nil)
	insertLegacyCloudConfig("unique-active", "welcome_text", models.CloudConfigStatusActive, nil)
	insertLegacyCloudConfig("inactive-history", "feature_flag", models.CloudConfigStatusInactive, nil)
	insertLegacyCloudConfig("deleted-history", "feature_flag", models.CloudConfigStatusActive, "2026-01-01T00:00:00Z")

	migrations, err := LoadVersionedMigrations("sqlite")
	require.NoError(t, err)
	require.Len(t, migrations, expectedMigrationCount)
	for _, migration := range migrations[:19] {
		require.NoError(t, db.Create(&SchemaMigration{
			Version: migration.Version, Name: migration.Name, Checksum: migration.Checksum,
		}).Error)
	}

	require.NoError(t, applySQLiteVersionedMigrationForTest(db, migrations[19]))

	type cloudConfigState struct {
		ID               string
		Status           string
		ClientVisibleKey sql.NullString
	}
	loadState := func(id string) cloudConfigState {
		t.Helper()
		var state cloudConfigState
		require.NoError(t, db.Raw(
			"SELECT id, status, client_visible_key FROM cloud_configs WHERE id = ?", id,
		).Scan(&state).Error)
		return state
	}

	for _, id := range []string{"duplicate-a", "duplicate-b"} {
		state := loadState(id)
		require.Equal(t, models.CloudConfigStatusInactive, state.Status)
		require.False(t, state.ClientVisibleKey.Valid)
	}
	unique := loadState("unique-active")
	require.Equal(t, models.CloudConfigStatusActive, unique.Status)
	require.Equal(t, "welcome_text", unique.ClientVisibleKey.String)
	require.True(t, unique.ClientVisibleKey.Valid)
	for _, id := range []string{"inactive-history", "deleted-history"} {
		require.False(t, loadState(id).ClientVisibleKey.Valid)
	}

	var reconciliationCase struct {
		AppID     string
		ConfigKey string
		ConfigIDs string
		Status    string
	}
	require.NoError(t, db.Raw(`SELECT app_id, config_key, config_ids, status
		FROM cloud_config_key_reconciliation_cases`).Scan(&reconciliationCase).Error)
	require.Equal(t, "app-1", reconciliationCase.AppID)
	require.Equal(t, "feature_flag", reconciliationCase.ConfigKey)
	require.Equal(t, models.CloudConfigKeyReconciliationStatusPending, reconciliationCase.Status)
	require.ElementsMatch(t, []string{"duplicate-a", "duplicate-b"}, strings.Split(reconciliationCase.ConfigIDs, ","))

	require.Error(t, db.Exec(
		"INSERT INTO cloud_configs (id, app_id, key, status, client_visible_key, updated_at) VALUES (?, ?, ?, ?, ?, CURRENT_TIMESTAMP)",
		"duplicate-visible", "app-1", "welcome_text", models.CloudConfigStatusActive, "welcome_text",
	).Error)
	require.NoError(t, db.Exec(
		"INSERT INTO cloud_configs (id, app_id, key, status, client_visible_key, updated_at) VALUES (?, ?, ?, ?, NULL, CURRENT_TIMESTAMP)",
		"second-inactive-history", "app-1", "welcome_text", models.CloudConfigStatusInactive,
	).Error)

	require.NoError(t, applySQLiteVersionedMigrationForTest(db, migrations[19]))
	var caseCount int64
	require.NoError(t, db.Table("cloud_config_key_reconciliation_cases").Count(&caseCount).Error)
	require.EqualValues(t, 1, caseCount)
}

func TestCloudConfigKeyIntegrityMigrationIsDefinedForAllDrivers(t *testing.T) {
	for _, driver := range []string{"sqlite", "mysql", "postgres"} {
		t.Run(driver, func(t *testing.T) {
			migrations, err := LoadVersionedMigrations(driver)
			require.NoError(t, err)
			require.Len(t, migrations, expectedMigrationCount)
			migration := migrations[19]
			require.EqualValues(t, 20, migration.Version)
			require.Equal(t, "cloud_config_key_integrity", migration.Name)
			require.Contains(t, migration.SQL, "client_visible_key")
			require.Contains(t, migration.SQL, "cloud_config_key_reconciliation_cases")
			require.Contains(t, migration.SQL, "idx_cloud_configs_app_visible_key")
		})
	}
}

func TestQueueClaimIndexesDoNotRecordVersionWhenRequiredTablesAreMissing(t *testing.T) {
	db := setupVersionedMigrationTestDB(t)
	require.NoError(t, db.AutoMigrate(&SchemaMigration{}))

	migrations, err := LoadVersionedMigrations("sqlite")
	require.NoError(t, err)
	migration := migrations[15]
	require.EqualValues(t, 16, migration.Version)

	require.Error(t, applySQLiteVersionedMigrationForTest(db, migration))
	assertMigrationVersionMissing(t, db, migration.Version)

	require.NoError(t, db.Exec(`CREATE TABLE webhook_deliveries (
		delivery_id TEXT PRIMARY KEY,
		status TEXT NOT NULL,
		created_at DATETIME NOT NULL
	)`).Error)
	require.NoError(t, db.Exec(`CREATE TABLE refunds (
		refund_id TEXT PRIMARY KEY,
		status TEXT NOT NULL,
		next_retry_at DATETIME
	)`).Error)

	require.NoError(t, applySQLiteVersionedMigrationForTest(db, migration))
	require.True(t, db.Migrator().HasIndex("webhook_deliveries", "idx_webhook_deliveries_status_created_at"))
	require.True(t, db.Migrator().HasIndex("refunds", "idx_refunds_status_next_retry_at"))
	assertMigrationVersionRecorded(t, db, migration.Version)
}

func TestPaymentChannelMigrationDoesNotRecordVersionWhenRequiredOrderFieldsAreMissing(t *testing.T) {
	db := setupVersionedMigrationTestDB(t)
	require.NoError(t, db.AutoMigrate(&SchemaMigration{}))
	require.NoError(t, db.Exec(`CREATE TABLE orders (
		order_id TEXT PRIMARY KEY,
		app_id TEXT NOT NULL,
		payment_method TEXT NOT NULL,
		created_at DATETIME NOT NULL,
		status TEXT NOT NULL
	)`).Error)

	migrations, err := LoadVersionedMigrations("sqlite")
	require.NoError(t, err)
	migration := migrations[24]
	require.EqualValues(t, 25, migration.Version)

	require.Error(t, applySQLiteVersionedMigrationForTest(db, migration))
	assertMigrationVersionMissing(t, db, migration.Version)

	require.NoError(t, db.Exec("ALTER TABLE orders ADD COLUMN order_no TEXT NOT NULL DEFAULT ''").Error)
	require.NoError(t, applySQLiteVersionedMigrationForTest(db, migration))
	require.True(t, db.Migrator().HasColumn("orders", "payment_channel_id"))
	require.True(t, db.Migrator().HasTable("payment_channel_reconciliation_cases"))
	assertMigrationVersionRecorded(t, db, migration.Version)
}

func TestCloudConfigReconciliationRecoveryMigrationCompletesLongDuplicateGroupsAndRetries(t *testing.T) {
	db := setupVersionedMigrationTestDB(t)
	createLegacyRecoverableCloudConfigsTable(t, db)
	require.NoError(t, db.AutoMigrate(&SchemaMigration{}))

	migrations, err := LoadVersionedMigrations("sqlite")
	require.NoError(t, err)
	require.NoError(t, recordPriorMigrationsForTest(db, migrations, 41))
	migration := migrations[41]
	require.EqualValues(t, 42, migration.Version)

	now := time.Now().UTC()
	configIDs := make([]string, 0, 40)
	for range 40 {
		configID := uuid.NewString()
		configIDs = append(configIDs, configID)
		require.NoError(t, db.Exec(
			"INSERT INTO cloud_configs (id, app_id, key, status, deleted_at, updated_at) VALUES (?, ?, ?, ?, NULL, ?)",
			configID, "recovery-app", "duplicate-key", models.CloudConfigStatusActive, now,
		).Error)
	}
	require.Greater(t, len(configIDs), cloudConfigMigrationPageSize)
	require.NoError(t, db.Exec(
		"INSERT INTO cloud_configs (id, app_id, key, status, deleted_at, updated_at) VALUES (?, ?, ?, ?, NULL, ?)",
		"visible-config", "recovery-app", "visible-key", models.CloudConfigStatusActive, now,
	).Error)
	require.NoError(t, db.Exec(
		"INSERT INTO cloud_configs (id, app_id, key, status, deleted_at, updated_at) VALUES (?, ?, NULL, ?, NULL, ?)",
		"legacy-null-key", "recovery-app", models.CloudConfigStatusActive, now,
	).Error)

	require.NoError(t, applySQLiteVersionedMigrationForTest(db, migration))

	var reconciliationCase models.CloudConfigKeyReconciliationCase
	require.NoError(t, db.Where("app_id = ? AND config_key = ?", "recovery-app", "duplicate-key").First(&reconciliationCase).Error)
	require.Equal(t, models.CloudConfigKeyReconciliationStatusPending, reconciliationCase.Status)
	require.Greater(t, len(reconciliationCase.ConfigIDs), 1024)
	require.ElementsMatch(t, configIDs, strings.Split(reconciliationCase.ConfigIDs, ","))

	var inactiveCount int64
	require.NoError(t, db.Table("cloud_configs").Where("app_id = ? AND status = ?", "recovery-app", models.CloudConfigStatusInactive).Count(&inactiveCount).Error)
	require.EqualValues(t, len(configIDs)+1, inactiveCount)
	var visibleKey sql.NullString
	require.NoError(t, db.Raw("SELECT client_visible_key FROM cloud_configs WHERE id = ?", "visible-config").Scan(&visibleKey).Error)
	require.True(t, visibleKey.Valid)
	require.Equal(t, "visible-key", visibleKey.String)
	require.True(t, db.Migrator().HasIndex("cloud_configs", cloudConfigVisibleKeyIndex))
	assertMigrationVersionRecorded(t, db, migration.Version)

	require.NoError(t, db.Where("version = ?", migration.Version).Delete(&SchemaMigration{}).Error)
	require.NoError(t, applySQLiteVersionedMigrationForTest(db, migration))
	assertMigrationVersionRecorded(t, db, migration.Version)
	var retriedCase models.CloudConfigKeyReconciliationCase
	require.NoError(t, db.Where("app_id = ? AND config_key = ?", "recovery-app", "duplicate-key").First(&retriedCase).Error)
	require.Equal(t, reconciliationCase.ConfigIDs, retriedCase.ConfigIDs)
}

func TestCloudConfigReconciliationRecoveryMigrationCanRetryAfterCaseWriteFailure(t *testing.T) {
	db := setupVersionedMigrationTestDB(t)
	createLegacyRecoverableCloudConfigsTable(t, db)
	require.NoError(t, db.AutoMigrate(&SchemaMigration{}))
	require.NoError(t, db.Exec("ALTER TABLE cloud_configs ADD COLUMN client_visible_key VARCHAR(100) NULL").Error)
	require.NoError(t, db.Exec(`CREATE TABLE cloud_config_key_reconciliation_cases (
		app_id VARCHAR(36) NOT NULL,
		config_key VARCHAR(100) NOT NULL,
		config_ids TEXT NOT NULL,
		status VARCHAR(20) NOT NULL,
		resolved_config_id VARCHAR(36) NULL,
		resolved_by_user_id VARCHAR(36) NULL,
		resolved_at DATETIME NULL,
		created_at DATETIME NOT NULL,
		updated_at DATETIME NOT NULL,
		PRIMARY KEY (app_id, config_key)
	)`).Error)
	require.NoError(t, db.Exec(`CREATE TRIGGER reject_reconciliation_case
		BEFORE INSERT ON cloud_config_key_reconciliation_cases
		BEGIN
			SELECT RAISE(ABORT, 'injected reconciliation case failure');
		END`).Error)

	migrations, err := LoadVersionedMigrations("sqlite")
	require.NoError(t, err)
	require.NoError(t, recordPriorMigrationsForTest(db, migrations, 41))
	migration := migrations[41]
	now := time.Now().UTC()
	for _, configID := range []string{"case-failure-a", "case-failure-b"} {
		require.NoError(t, db.Exec(
			"INSERT INTO cloud_configs (id, app_id, key, status, deleted_at, updated_at) VALUES (?, ?, ?, ?, NULL, ?)",
			configID, "failure-app", "failure-key", models.CloudConfigStatusActive, now,
		).Error)
	}

	err = applySQLiteVersionedMigrationForTest(db, migration)
	require.Error(t, err)
	require.Contains(t, err.Error(), "injected reconciliation case failure")
	assertMigrationVersionMissing(t, db, migration.Version)
	var activeCount int64
	require.NoError(t, db.Table("cloud_configs").Where("app_id = ? AND status = ?", "failure-app", models.CloudConfigStatusActive).Count(&activeCount).Error)
	require.EqualValues(t, 2, activeCount)

	require.NoError(t, db.Exec("DROP TRIGGER reject_reconciliation_case").Error)
	require.NoError(t, applySQLiteVersionedMigrationForTest(db, migration))
	assertMigrationVersionRecorded(t, db, migration.Version)
	var inactiveCount int64
	require.NoError(t, db.Table("cloud_configs").Where("app_id = ? AND status = ?", "failure-app", models.CloudConfigStatusInactive).Count(&inactiveCount).Error)
	require.EqualValues(t, 2, inactiveCount)
}

func TestCloudConfigReconciliationRecoveryMigrationIsDefinedForAllDrivers(t *testing.T) {
	for _, driver := range []string{"sqlite", "mysql", "postgres"} {
		t.Run(driver, func(t *testing.T) {
			migrations, err := LoadVersionedMigrations(driver)
			require.NoError(t, err)
			require.Len(t, migrations, expectedMigrationCount)
			migration := migrations[41]
			require.EqualValues(t, 42, migration.Version)
			require.Equal(t, "cloud_config_reconciliation_recovery", migration.Name)
			require.Contains(t, migration.SQL, "client_visible_key")
			require.Contains(t, migration.SQL, "cloud_config_key_reconciliation_cases")
			require.NotContains(t, migration.SQL, "GROUP_CONCAT")
			if driver == "mysql" {
				require.Contains(t, migration.SQL, "utf8mb4_bin")
			}
		})
	}
}

func applySQLiteVersionedMigrationForTest(db *gorm.DB, migration VersionedMigration) error {
	return withSQLiteVersionedMigrationLock(db, func(lockedDB *gorm.DB) error {
		return applyPendingVersionedMigrations(lockedDB, []VersionedMigration{migration}, "sqlite")
	})
}

func recordPriorMigrationsForTest(db *gorm.DB, migrations []VersionedMigration, throughVersion int64) error {
	for _, migration := range migrations {
		if migration.Version > throughVersion {
			break
		}
		if err := db.Create(&SchemaMigration{
			Version: migration.Version, Name: migration.Name, Checksum: migration.Checksum,
		}).Error; err != nil {
			return err
		}
	}
	return nil
}

func assertMigrationVersionMissing(t *testing.T, db *gorm.DB, version int64) {
	t.Helper()
	var count int64
	require.NoError(t, db.Model(&SchemaMigration{}).Where("version = ?", version).Count(&count).Error)
	require.Zero(t, count)
}

func assertMigrationVersionRecorded(t *testing.T, db *gorm.DB, version int64) {
	t.Helper()
	var count int64
	require.NoError(t, db.Model(&SchemaMigration{}).Where("version = ?", version).Count(&count).Error)
	require.EqualValues(t, 1, count)
}

func TestMySQLCloudConfigKeyIntegrityMigrationPreservesKeyCase(t *testing.T) {
	migrations, err := LoadVersionedMigrations("mysql")
	require.NoError(t, err)
	require.Len(t, migrations, expectedMigrationCount)

	sql := migrations[19].SQL
	require.Contains(t, sql, "GROUP BY app_id, CONVERT(`key` USING utf8mb4) COLLATE utf8mb4_bin")
	require.Contains(t, sql, "reconciliation_case.config_key = CONVERT(config.`key` USING utf8mb4) COLLATE utf8mb4_bin")
}

func createLegacyCloudConfigsTable(t *testing.T, db *gorm.DB) {
	t.Helper()
	require.NoError(t, db.Exec(`CREATE TABLE cloud_configs (
		id TEXT PRIMARY KEY,
		app_id TEXT NOT NULL,
		key TEXT NOT NULL,
		status TEXT NOT NULL,
		deleted_at DATETIME,
		updated_at DATETIME NOT NULL
	)`).Error)
}

func createLegacyRecoverableCloudConfigsTable(t *testing.T, db *gorm.DB) {
	t.Helper()
	require.NoError(t, db.Exec(`CREATE TABLE cloud_configs (
		id TEXT PRIMARY KEY,
		app_id TEXT NOT NULL,
		key TEXT,
		status TEXT NOT NULL,
		deleted_at DATETIME,
		updated_at DATETIME NOT NULL
	)`).Error)
}

func createLegacyCloudPushesTable(t *testing.T, db *gorm.DB) {
	t.Helper()
	require.NoError(t, db.Exec(`CREATE TABLE cloud_pushes (
		id TEXT PRIMARY KEY,
		app_id TEXT NOT NULL,
		title TEXT NOT NULL,
		target_type TEXT NOT NULL,
		target_value TEXT NOT NULL DEFAULT '',
		status TEXT NOT NULL,
		total_count INTEGER NOT NULL DEFAULT 0,
		success_count INTEGER NOT NULL DEFAULT 0,
		fail_count INTEGER NOT NULL DEFAULT 0,
		sent_at DATETIME,
		deleted_at DATETIME,
		created_at DATETIME NOT NULL,
		updated_at DATETIME NOT NULL
	)`).Error)
}

func TestCloudPushTargetMigrationMarksHistoricalTagsFailed(t *testing.T) {
	db := setupVersionedMigrationTestDB(t)
	require.NoError(t, db.AutoMigrate(&SchemaMigration{}))
	createLegacyCloudPushesTable(t, db)
	now := time.Date(2026, 7, 30, 10, 0, 0, 0, time.UTC)
	require.NoError(t, db.Exec(
		"INSERT INTO cloud_pushes (id, app_id, title, target_type, target_value, status, sent_at, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?), (?, ?, ?, ?, ?, ?, ?, ?, ?), (?, ?, ?, ?, ?, ?, ?, ?, ?), (?, ?, ?, ?, ?, ?, ?, ?, ?), (?, ?, ?, ?, ?, ?, ?, ?, ?), (?, ?, ?, ?, ?, ?, ?, ?, ?)",
		"tag-pending", "app-1", "pending tag", "tag", "vip", models.CloudPushStatusPending, nil, now, now,
		"tag-sent", "app-1", "sent tag", "tag", "vip", models.CloudPushStatusSent, now, now, now,
		"tag-failed", "app-1", "failed tag", "tag", "vip", models.CloudPushStatusFailed, nil, now, now,
		"supported-all", "app-1", "all users", "all", "", models.CloudPushStatusPending, nil, now, now,
		"supported-user", "app-1", "one user", "user", "user-1", models.CloudPushStatusPending, nil, now, now,
		"supported-device", "app-1", "one device", "device", "device-1", models.CloudPushStatusPending, nil, now, now,
	).Error)

	migrations, err := LoadVersionedMigrations("sqlite")
	require.NoError(t, err)
	require.GreaterOrEqual(t, len(migrations), 22)
	migration := migrations[20]
	require.NoError(t, applyPendingVersionedMigrations(db, []VersionedMigration{migration}, "sqlite"))

	var rows []struct {
		ID            string
		Status        string
		FailureReason string
		SentAt        *time.Time
	}
	require.NoError(t, db.Table("cloud_pushes").Select("id, status, failure_reason, sent_at").Order("id ASC").Scan(&rows).Error)
	require.Len(t, rows, 6)
	stateByID := make(map[string]struct {
		Status        string
		FailureReason string
		SentAt        *time.Time
	}, len(rows))
	for _, row := range rows {
		stateByID[row.ID] = struct {
			Status        string
			FailureReason string
			SentAt        *time.Time
		}{row.Status, row.FailureReason, row.SentAt}
	}
	for _, id := range []string{"supported-all", "supported-user", "supported-device"} {
		state := stateByID[id]
		require.Equal(t, models.CloudPushStatusPending, state.Status)
		require.Empty(t, state.FailureReason)
	}
	for _, id := range []string{"tag-pending", "tag-failed", "tag-sent"} {
		state := stateByID[id]
		require.Equal(t, models.CloudPushStatusFailed, state.Status)
		require.Equal(t, "unsupported_target_type", state.FailureReason)
	}
	require.Nil(t, stateByID["tag-pending"].SentAt)
	require.NotNil(t, stateByID["tag-sent"].SentAt)

	require.NoError(t, db.Where("version = ?", migration.Version).Delete(&SchemaMigration{}).Error)
	require.NoError(t, applyPendingVersionedMigrations(db, []VersionedMigration{migration}, "sqlite"))
	var migratedRows []struct {
		ID            string
		Status        string
		FailureReason string
	}
	require.NoError(t, db.Table("cloud_pushes").Select("id, status, failure_reason").Order("id ASC").Scan(&migratedRows).Error)
	require.Len(t, migratedRows, len(rows))
	for _, row := range migratedRows {
		first := stateByID[row.ID]
		require.Equal(t, first.Status, row.Status)
		require.Equal(t, first.FailureReason, row.FailureReason)
	}
}

func TestCloudPushTargetMigrationIsDefinedForAllDrivers(t *testing.T) {
	for _, driver := range []string{"sqlite", "mysql", "postgres"} {
		t.Run(driver, func(t *testing.T) {
			migrations, err := LoadVersionedMigrations(driver)
			require.NoError(t, err)
			require.GreaterOrEqual(t, len(migrations), 22)
			migration := migrations[20]
			require.EqualValues(t, 21, migration.Version)
			require.Equal(t, "cloud_push_target_contract", migration.Name)
			require.Contains(t, migration.SQL, "failure_reason")
			require.Contains(t, migration.SQL, "unsupported_target_type")
		})
	}
}

func TestLoadVersionedMigrationsSupportsPostgresBaseline(t *testing.T) {
	migrations, err := LoadVersionedMigrations("postgresql")
	require.NoError(t, err)
	require.Len(t, migrations, expectedMigrationCount)
	require.EqualValues(t, 1, migrations[0].Version)
	require.Equal(t, "baseline", migrations[0].Name)
	require.Equal(t, "postgres", migrations[0].Driver)
	require.EqualValues(t, 2, migrations[1].Version)
	require.Equal(t, "unique_order_payment_no", migrations[1].Name)
	require.Equal(t, "postgres", migrations[1].Driver)
	require.EqualValues(t, 3, migrations[2].Version)
	require.Equal(t, "webhook_delivery_claim_expires_at", migrations[2].Name)
	require.EqualValues(t, 4, migrations[3].Version)
	require.Equal(t, "app_sort_order", migrations[3].Name)
	require.EqualValues(t, 5, migrations[4].Version)
	require.Equal(t, "announcement_task_category", migrations[4].Name)
	require.EqualValues(t, 6, migrations[5].Version)
	require.Equal(t, "client_config_nonces", migrations[5].Name)
	require.EqualValues(t, 7, migrations[6].Version)
	require.Equal(t, "credential_verifier_storage", migrations[6].Name)
	require.EqualValues(t, 8, migrations[7].Version)
	require.Equal(t, "app_file_cleanup_tasks", migrations[7].Name)
	require.EqualValues(t, 9, migrations[8].Version)
	require.Equal(t, "promotion_usages", migrations[8].Name)
	require.EqualValues(t, 10, migrations[9].Version)
	require.Equal(t, "log_pagination_indexes", migrations[9].Name)
	require.EqualValues(t, 11, migrations[10].Version)
	require.Equal(t, "script_error_log_indexes", migrations[10].Name)
	require.EqualValues(t, 12, migrations[11].Version)
	require.Equal(t, "supply_order_query_indexes", migrations[11].Name)
	require.EqualValues(t, 13, migrations[12].Version)
	require.Equal(t, "agent_audit_sync_indexes", migrations[12].Name)
	require.EqualValues(t, 14, migrations[13].Version)
	require.Equal(t, "scheduled_query_indexes", migrations[13].Name)
	require.EqualValues(t, 15, migrations[14].Version)
	require.Equal(t, "session_liveness_indexes", migrations[14].Name)
	require.EqualValues(t, 16, migrations[15].Version)
	require.Equal(t, "queue_claim_indexes", migrations[15].Name)
	require.EqualValues(t, 17, migrations[16].Version)
	require.Equal(t, "scheduler_leases", migrations[16].Name)
	require.EqualValues(t, 18, migrations[17].Version)
	require.Equal(t, "cross_application_log_indexes", migrations[17].Name)
	require.EqualValues(t, 19, migrations[18].Version)
	require.Equal(t, "cloud_storage_unique_index", migrations[18].Name)
	require.EqualValues(t, 20, migrations[19].Version)
	require.Equal(t, "cloud_config_key_integrity", migrations[19].Name)
	require.EqualValues(t, 21, migrations[20].Version)
	require.Equal(t, "cloud_push_target_contract", migrations[20].Name)
	require.Equal(t, "postgres", migrations[2].Driver)
}

func TestClientConfigNonceMigrationResourcesDefineRecoveryIndexes(t *testing.T) {
	for _, driver := range []string{"sqlite", "mysql", "postgres"} {
		t.Run(driver, func(t *testing.T) {
			migrations, err := LoadVersionedMigrations(driver)
			require.NoError(t, err)
			sql := migrations[5].SQL
			require.Contains(t, sql, "CREATE TABLE IF NOT EXISTS client_config_nonces")
			require.Contains(t, sql, "CREATE UNIQUE INDEX")
			require.Contains(t, sql, "idx_client_config_nonces_app_hash")
			require.Contains(t, sql, "CREATE INDEX")
			require.Contains(t, sql, "idx_client_config_nonces_expires_at")
		})
	}
}

func TestCredentialVerifierStorageMigrationResourcesDefineSchemaUpgrade(t *testing.T) {
	for _, driver := range []string{"sqlite", "mysql", "postgres"} {
		t.Run(driver, func(t *testing.T) {
			migrations, err := LoadVersionedMigrations(driver)
			require.NoError(t, err)
			require.EqualValues(t, 7, migrations[6].Version)
			require.Contains(t, migrations[6].SQL, "code_salt")
			require.Contains(t, migrations[6].SQL, "code_version")
			switch driver {
			case "mysql":
				require.Contains(t, migrations[6].SQL, "MODIFY COLUMN code VARCHAR(64)")
			case "postgres":
				require.Contains(t, migrations[6].SQL, "ALTER COLUMN code TYPE VARCHAR(64)")
			}
		})
	}
}

func TestAppFileCleanupTasksMigrationResourcesDefineDurableRetryState(t *testing.T) {
	for _, driver := range []string{"sqlite", "mysql", "postgres"} {
		t.Run(driver, func(t *testing.T) {
			migrations, err := LoadVersionedMigrations(driver)
			require.NoError(t, err)
			require.Len(t, migrations, expectedMigrationCount)
			require.EqualValues(t, 8, migrations[7].Version)
			require.Equal(t, "app_file_cleanup_tasks", migrations[7].Name)
			require.Contains(t, migrations[7].SQL, "app_file_cleanup_tasks")
			require.Contains(t, migrations[7].SQL, "next_attempt_at")
			require.Contains(t, migrations[7].SQL, "idx_app_file_cleanup_tasks_due")
		})
	}
}

func TestPromotionUsageMigrationResourcesDefineLedgerAndIndexes(t *testing.T) {
	for _, driver := range []string{"sqlite", "mysql", "postgres"} {
		t.Run(driver, func(t *testing.T) {
			migrations, err := LoadVersionedMigrations(driver)
			require.NoError(t, err)
			require.Len(t, migrations, expectedMigrationCount)
			require.EqualValues(t, 9, migrations[8].Version)
			require.Equal(t, "promotion_usages", migrations[8].Name)
			require.Contains(t, migrations[8].SQL, "CREATE TABLE IF NOT EXISTS promotion_usages")
			require.Contains(t, migrations[8].SQL, "idx_promotion_usages_order_id")
			require.Contains(t, migrations[8].SQL, "idx_promotion_usages_promotion_buyer_status")
			require.EqualValues(t, 10, migrations[9].Version)
			require.Contains(t, migrations[9].SQL, "idx_operation_logs_user_app_created")
			require.EqualValues(t, 11, migrations[10].Version)
			require.Contains(t, migrations[10].SQL, "idx_script_error_user_app_created")
			require.EqualValues(t, 12, migrations[11].Version)
			require.Contains(t, migrations[11].SQL, "idx_supply_orders_user_agent_app_created")
			require.EqualValues(t, 13, migrations[12].Version)
			require.Contains(t, migrations[12].SQL, "idx_agent_audit_records_user_status")
			require.EqualValues(t, 14, migrations[13].Version)
			require.Contains(t, migrations[13].SQL, "idx_orders_status_created_at")
			require.Contains(t, migrations[13].SQL, "idx_cloud_pushes_status_scheduled_at")
			require.EqualValues(t, 15, migrations[14].Version)
			require.Contains(t, migrations[14].SQL, "idx_sessions_status_heartbeat")
			require.EqualValues(t, 16, migrations[15].Version)
			require.Contains(t, migrations[15].SQL, "idx_webhook_deliveries_status_created_at")
			require.Contains(t, migrations[15].SQL, "idx_refunds_status_next_retry_at")
		})
	}
}

func TestScheduledQueryIndexMigrationResourcesAreAvailableForAllDrivers(t *testing.T) {
	for _, driver := range []string{"sqlite", "mysql", "postgres"} {
		t.Run(driver, func(t *testing.T) {
			migrations, err := LoadVersionedMigrations(driver)
			require.NoError(t, err)
			require.Len(t, migrations, expectedMigrationCount)
			require.EqualValues(t, 14, migrations[13].Version)
			require.Equal(t, "scheduled_query_indexes", migrations[13].Name)
			require.Contains(t, migrations[13].SQL, "idx_orders_status_created_at")
			require.Contains(t, migrations[13].SQL, "idx_cloud_pushes_status_scheduled_at")
		})
	}
}

func TestCrossApplicationLogIndexMigrationsExistForEveryDriver(t *testing.T) {
	for _, driver := range []string{"sqlite", "mysql", "postgres"} {
		t.Run(driver, func(t *testing.T) {
			migrations, err := LoadVersionedMigrations(driver)
			require.NoError(t, err)
			require.Len(t, migrations, expectedMigrationCount)
			migration := migrations[17]
			require.EqualValues(t, 18, migration.Version)
			require.Equal(t, "cross_application_log_indexes", migration.Name)
			for _, index := range []string{
				"idx_operation_logs_user_created",
				"idx_activation_logs_user_created",
				"idx_balance_logs_user_created",
				"idx_unbind_logs_user_created",
				"idx_compensation_records_user_created",
				"idx_sales_records_user_created",
				"idx_script_error_user_created",
			} {
				require.Contains(t, migration.SQL, index)
			}
		})
	}
}

func TestCrossApplicationLogIndexMigrationAppliesAndSkipsAutoMigratedIndexes(t *testing.T) {
	db := setupVersionedMigrationTestDB(t)
	require.NoError(t, db.AutoMigrate(&SchemaMigration{}))
	indexes := []struct {
		model interface{}
		name  string
	}{
		{&models.OperationLog{}, "idx_operation_logs_user_created"},
		{&models.ActivationLog{}, "idx_activation_logs_user_created"},
		{&models.BalanceLog{}, "idx_balance_logs_user_created"},
		{&models.UnbindLog{}, "idx_unbind_logs_user_created"},
		{&models.CompensationRecord{}, "idx_compensation_records_user_created"},
		{&models.SalesRecord{}, "idx_sales_records_user_created"},
		{&models.ScriptErrorLog{}, "idx_script_error_user_created"},
	}
	require.NoError(t, db.AutoMigrate(
		&models.OperationLog{},
		&models.ActivationLog{},
		&models.BalanceLog{},
		&models.UnbindLog{},
		&models.CompensationRecord{},
		&models.SalesRecord{},
		&models.ScriptErrorLog{},
	))
	for _, index := range indexes {
		require.NoError(t, db.Migrator().DropIndex(index.model, index.name))
	}

	migrations, err := LoadVersionedMigrations("sqlite")
	require.NoError(t, err)
	crossApplicationIndexMigration := []VersionedMigration{migrations[17]}
	require.NoError(t, applyPendingVersionedMigrations(db, crossApplicationIndexMigration, "sqlite"))
	for _, index := range indexes {
		require.True(t, db.Migrator().HasIndex(index.model, index.name))
	}
	require.NoError(t, db.Where("version = ?", 18).Delete(&SchemaMigration{}).Error)
	require.NoError(t, applyPendingVersionedMigrations(db, crossApplicationIndexMigration, "sqlite"))
}

func TestCloudStorageUniqueIndexMigrationDeduplicatesAndConstrainsIndexes(t *testing.T) {
	db := setupVersionedMigrationTestDB(t)
	require.NoError(t, db.AutoMigrate(&SchemaMigration{}, &models.CloudStorage{}))

	active := &models.CloudStorage{ID: "storage-active", UserID: "owner-1", AppID: "app-1", Name: "report.txt", Path: "apps/app-1/report.txt", Category: "document", Size: 12}
	deleted := &models.CloudStorage{ID: "storage-deleted", UserID: "owner-1", AppID: "app-1", Name: "old-report.txt", Path: "apps/app-1/report.txt", Category: "document", Size: 1}
	deletedLater := &models.CloudStorage{ID: "storage-deleted-later", UserID: "owner-1", AppID: "app-1", Name: "later-deleted-report.txt", Path: "apps/app-1/report.txt", Category: "document", Size: 1}
	duplicate := &models.CloudStorage{ID: "storage-duplicate", UserID: "owner-1", AppID: "app-1", Name: "duplicate-report.txt", Path: "apps/app-1/report.txt", Category: "document", Size: 2}
	require.NoError(t, db.Create(active).Error)
	require.NoError(t, db.Create(deleted).Error)
	require.NoError(t, db.Create(deletedLater).Error)
	require.NoError(t, db.Create(duplicate).Error)
	require.NoError(t, db.Delete(deleted).Error)
	require.NoError(t, db.Delete(deletedLater).Error)
	require.NoError(t, db.Unscoped().Model(deleted).Update("deleted_at", time.Now().Add(-time.Hour)).Error)

	migrations, err := LoadVersionedMigrations("sqlite")
	require.NoError(t, err)
	require.Len(t, migrations, expectedMigrationCount)
	require.NoError(t, applyPendingVersionedMigrations(db, []VersionedMigration{migrations[18]}, "sqlite"))

	var rows []models.CloudStorage
	require.NoError(t, db.Unscoped().
		Where("user_id = ? AND app_id = ? AND path = ?", "owner-1", "app-1", "apps/app-1/report.txt").
		Find(&rows).Error)
	require.Len(t, rows, 1)
	require.False(t, rows[0].DeletedAt.Valid)
	require.True(t, db.Migrator().HasIndex(&models.CloudStorage{}, "idx_cloud_storage_owner_app_path"))

	err = db.Create(&models.CloudStorage{ID: "storage-later-duplicate", UserID: "owner-1", AppID: "app-1", Name: "later.txt", Path: "apps/app-1/report.txt", Category: "document"}).Error
	require.Error(t, err)
	require.Contains(t, err.Error(), "UNIQUE")
}

func TestAppVersionUniqueIndexMigrationDeduplicatesAndConstrainsVersions(t *testing.T) {
	db := setupVersionedMigrationTestDB(t)
	require.NoError(t, db.AutoMigrate(&SchemaMigration{}, &models.AppVersion{}))
	require.False(t, db.Migrator().HasIndex(&models.AppVersion{}, "idx_app_versions_app_version"))

	now := time.Now()
	require.NoError(t, db.Create([]models.AppVersion{
		{ID: "version-legacy-old", AppID: "app-version", UserID: "admin-version", Version: "1.0.0", VersionKey: "version-key-old", CreatedAt: now.Add(-time.Hour), UpdatedAt: now.Add(-time.Hour)},
		{ID: "version-legacy-new", AppID: "app-version", UserID: "admin-version", Version: "1.0.0", VersionKey: "version-key-new", CreatedAt: now, UpdatedAt: now},
	}).Error)

	migrations, err := LoadVersionedMigrations("sqlite")
	require.NoError(t, err)
	require.NoError(t, applyPendingVersionedMigrations(db, []VersionedMigration{migrations[38]}, "sqlite"))

	var versions []models.AppVersion
	require.NoError(t, db.Where("app_id = ? AND version = ?", "app-version", "1.0.0").Find(&versions).Error)
	require.Len(t, versions, 1)
	require.Equal(t, "version-legacy-new", versions[0].ID)
	require.True(t, db.Migrator().HasIndex(&models.AppVersion{}, "idx_app_versions_app_version"))

	err = db.Create(&models.AppVersion{ID: "version-duplicate", AppID: "app-version", UserID: "admin-version", Version: "1.0.0", VersionKey: "version-key-duplicate"}).Error
	require.Error(t, err)
}

func TestCloudStorageUniqueIndexMigrationResourcesDeduplicateSoftDeletedRows(t *testing.T) {
	for _, driver := range []string{"sqlite", "mysql", "postgres"} {
		t.Run(driver, func(t *testing.T) {
			migrations, err := LoadVersionedMigrations(driver)
			require.NoError(t, err)
			require.Len(t, migrations, expectedMigrationCount)
			sql := migrations[18].SQL
			require.Contains(t, sql, "idx_cloud_storage_owner_app_path")
			require.Contains(t, sql, "user_id, app_id, path")
			if driver == "postgres" {
				require.Contains(t, sql, "duplicate.deleted_at IS NULL AND retained.deleted_at IS NULL")
				require.Contains(t, sql, "duplicate.deleted_at IS NOT NULL AND retained.deleted_at IS NOT NULL")
				require.NotContains(t, sql, "IS NOT DISTINCT FROM")
			}
		})
	}
}

func TestCloudFunctionTriggerMigrationQuarantinesLegacyConfigurations(t *testing.T) {
	db := setupVersionedMigrationTestDB(t)
	require.NoError(t, db.AutoMigrate(&SchemaMigration{}))
	createLegacyCloudFunctionsTable(t, db)
	now := time.Date(2026, 7, 30, 10, 0, 0, 0, time.UTC)
	require.NoError(t, db.Exec(
		"INSERT INTO cloud_functions (id, app_id, user_id, name, trigger_type, trigger_config, status, invoke_count, avg_duration, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?), (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?), (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?), (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?), (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)",
		"fn-schedule", "app-1", "owner-1", "schedule", "schedule", `{"cron":"0 * * * *"}`, models.CloudFunctionStatusActive, 7, 12.5, now, now,
		"fn-event", "app-1", "owner-1", "event", "event", `{"topic":"user.created"}`, models.CloudFunctionStatusInactive, 3, 4.5, now, now,
		"fn-empty", "app-1", "owner-1", "empty", "", "", models.CloudFunctionStatusActive, 2, 1.5, now, now,
		"fn-manual-config", "app-1", "owner-1", "manual config", "manual", `{"ignored":true}`, models.CloudFunctionStatusActive, 5, 9.5, now, now,
		"fn-manual", "app-1", "owner-1", "manual", "manual", "", models.CloudFunctionStatusActive, 11, 20.5, now, now,
	).Error)

	migrations, err := LoadVersionedMigrations("sqlite")
	require.NoError(t, err)
	require.Len(t, migrations, expectedMigrationCount)
	for _, migration := range migrations[:21] {
		require.NoError(t, db.Create(&SchemaMigration{
			Version: migration.Version, Name: migration.Name, Checksum: migration.Checksum,
		}).Error)
	}

	require.NoError(t, applySQLiteVersionedMigrationForTest(db, migrations[21]))

	var rows []struct {
		ID            string
		TriggerType   string
		TriggerConfig string
		Status        string
		InvokeCount   int
		AvgDuration   float64
	}
	require.NoError(t, db.Table("cloud_functions").Select("id, trigger_type, trigger_config, status, invoke_count, avg_duration").Order("id ASC").Scan(&rows).Error)
	require.Len(t, rows, 5)
	byID := make(map[string]struct {
		TriggerType   string
		TriggerConfig string
		Status        string
		InvokeCount   int
		AvgDuration   float64
	}, len(rows))
	for _, row := range rows {
		byID[row.ID] = struct {
			TriggerType   string
			TriggerConfig string
			Status        string
			InvokeCount   int
			AvgDuration   float64
		}{row.TriggerType, row.TriggerConfig, row.Status, row.InvokeCount, row.AvgDuration}
	}
	for _, id := range []string{"fn-schedule", "fn-event", "fn-manual-config"} {
		state := byID[id]
		require.Equal(t, "manual", state.TriggerType)
		require.Empty(t, state.TriggerConfig)
		require.Equal(t, models.CloudFunctionStatusInactive, state.Status)
	}
	require.Equal(t, models.CloudFunctionStatusActive, byID["fn-empty"].Status)
	require.Equal(t, models.CloudFunctionStatusActive, byID["fn-manual"].Status)
	require.Equal(t, 7, byID["fn-schedule"].InvokeCount)
	require.InDelta(t, 12.5, byID["fn-schedule"].AvgDuration, 0.001)

	var cases []models.CloudFunctionTriggerReconciliationCase
	require.NoError(t, db.Order("cloud_function_id ASC").Find(&cases).Error)
	require.Len(t, cases, 3)
	caseByID := make(map[string]models.CloudFunctionTriggerReconciliationCase, len(cases))
	for _, item := range cases {
		caseByID[item.CloudFunctionID] = item
	}
	require.Equal(t, "schedule", caseByID["fn-schedule"].OriginalTriggerType)
	require.Equal(t, `{"cron":"0 * * * *"}`, caseByID["fn-schedule"].OriginalTriggerConfig)
	require.Equal(t, models.CloudFunctionTriggerReconciliationStatusPending, caseByID["fn-schedule"].Status)
	require.Equal(t, "manual", byID["fn-manual-config"].TriggerType)

	require.NoError(t, db.Where("version = ?", 22).Delete(&SchemaMigration{}).Error)
	require.NoError(t, applySQLiteVersionedMigrationForTest(db, migrations[21]))
	var caseCount int64
	require.NoError(t, db.Model(&models.CloudFunctionTriggerReconciliationCase{}).Count(&caseCount).Error)
	require.EqualValues(t, 3, caseCount)
}

func TestCloudFunctionTriggerMigrationIsDefinedForAllDrivers(t *testing.T) {
	for _, driver := range []string{"sqlite", "mysql", "postgres"} {
		t.Run(driver, func(t *testing.T) {
			migrations, err := LoadVersionedMigrations(driver)
			require.NoError(t, err)
			require.Len(t, migrations, expectedMigrationCount)
			migration := migrations[21]
			require.EqualValues(t, 22, migration.Version)
			require.Equal(t, "cloud_function_trigger_contract", migration.Name)
			require.Contains(t, migration.SQL, "cloud_function_trigger_reconciliation_cases")
			require.Contains(t, migration.SQL, "unsupported_trigger_type")
			require.Contains(t, migration.SQL, "trigger_type = 'manual'")
		})
	}
}

func TestPaymentLimitReservationMigrationIsDefinedForAllDrivers(t *testing.T) {
	for _, driver := range []string{"sqlite", "mysql", "postgres"} {
		t.Run(driver, func(t *testing.T) {
			migrations, err := LoadVersionedMigrations(driver)
			require.NoError(t, err)
			require.Len(t, migrations, expectedMigrationCount)
			migration := migrations[22]
			require.EqualValues(t, 23, migration.Version)
			require.Equal(t, "payment_limit_reservations", migration.Name)
			require.Contains(t, migration.SQL, "payment_limit_buckets")
			require.Contains(t, migration.SQL, "payment_limit_reservations")
			require.Contains(t, migration.SQL, "reserved_amount")
			require.Contains(t, migration.SQL, "settled_amount")
		})
	}
}

func TestRefundReconciliationMigrationQuarantinesHistoricalStates(t *testing.T) {
	db := setupVersionedMigrationTestDB(t)
	require.NoError(t, db.AutoMigrate(&models.Order{}, &models.Refund{}, &models.RefundReconciliationCase{}))
	createLegacyVersionedMigrationTables(t, db)
	require.NoError(t, db.Create(&models.Order{
		OrderID:   "order-reconcile-migration",
		OrderNo:   "ORD-RECONCILE-MIGRATION",
		AppID:     "app-reconcile-migration",
		Status:    models.OrderStatusRefunded,
		PaymentNo: "TRADE-RECONCILE-MIGRATION",
	}).Error)

	migrations, err := LoadVersionedMigrations("sqlite")
	require.NoError(t, err)
	require.Len(t, migrations, expectedMigrationCount)
	require.EqualValues(t, 24, migrations[23].Version)
	require.Equal(t, "refund_reconciliation_cases", migrations[23].Name)
	require.Contains(t, migrations[23].SQL, "refund_reconciliation_cases")
	require.Contains(t, migrations[23].SQL, "historical refund state")
	require.NoError(t, ApplyVersionedMigrations(db, "sqlite"))

	var cases []models.RefundReconciliationCase
	require.NoError(t, db.Find(&cases).Error)
	require.Len(t, cases, 1)
	require.Equal(t, "order-reconcile-migration", cases[0].OrderID)
	require.Equal(t, models.RefundReconciliationStatusPending, cases[0].Status)
	var storedOrder models.Order
	require.NoError(t, db.First(&storedOrder, "order_id = ?", "order-reconcile-migration").Error)
	require.Equal(t, models.OrderStatusRefunded, storedOrder.Status)
	require.NoError(t, ApplyVersionedMigrations(db, "sqlite"))
	require.NoError(t, db.Model(&models.RefundReconciliationCase{}).Count(new(int64)).Error)
}

func TestRefundReconciliationMigrationAddsKeyToLegacyRefunds(t *testing.T) {
	db := setupVersionedMigrationTestDB(t)
	require.NoError(t, db.AutoMigrate(&SchemaMigration{}))
	require.NoError(t, db.Exec(`CREATE TABLE refunds (
		refund_id TEXT PRIMARY KEY,
		order_id TEXT NOT NULL,
		status TEXT NOT NULL,
		next_retry_at DATETIME
	)`).Error)
	require.NoError(t, db.Exec(`INSERT INTO refunds (refund_id, order_id, status) VALUES (?, ?, ?), (?, ?, ?), (?, ?, ?)`,
		"refund-legacy-active", "order-legacy-active", "processing",
		"refund-legacy-cancelled", "order-legacy-cancelled", "cancelled",
		"refund-legacy-success", "order-legacy-success", "success",
	).Error)

	migrations, err := LoadVersionedMigrations("sqlite")
	require.NoError(t, err)
	require.NoError(t, recordPriorMigrationsForTest(db, migrations, 23))
	require.NoError(t, applySQLiteVersionedMigrationForTest(db, migrations[23]))
	require.True(t, db.Migrator().HasColumn(&models.Refund{}, "refund_order_key"))
	require.True(t, db.Migrator().HasIndex(&models.Refund{}, "idx_refunds_active_order"))

	var active, cancelled, successful models.Refund
	require.NoError(t, db.First(&active, "refund_id = ?", "refund-legacy-active").Error)
	require.NoError(t, db.First(&cancelled, "refund_id = ?", "refund-legacy-cancelled").Error)
	require.NoError(t, db.First(&successful, "refund_id = ?", "refund-legacy-success").Error)
	require.NotNil(t, active.RefundOrderKey)
	require.Equal(t, "order-legacy-active", *active.RefundOrderKey)
	require.Nil(t, cancelled.RefundOrderKey)
	require.NotNil(t, successful.RefundOrderKey)
	require.Equal(t, "order-legacy-success", *successful.RefundOrderKey)
	require.Len(t, migrations, expectedMigrationCount)
}

func TestPaymentChannelScopeMigrationBackfillsOnlyUniqueHistoricalChannels(t *testing.T) {
	db := setupVersionedMigrationTestDB(t)
	require.NoError(t, db.AutoMigrate(&models.Order{}, &models.PaymentChannel{}, &models.PaymentChannelReconciliationCase{}))
	createLegacyVersionedMigrationTables(t, db)
	require.NoError(t, db.Exec("INSERT INTO apps (app_id, user_id, created_at) VALUES (?, ?, CURRENT_TIMESTAMP), (?, ?, CURRENT_TIMESTAMP)",
		"app-channel-a", "owner-channel-a", "app-channel-b", "owner-channel-b").Error)
	require.NoError(t, db.Create([]models.PaymentChannel{
		{ID: "channel-a-alipay", UserID: "owner-channel-a", Code: "alipay", Name: "A Alipay", Type: "online", Status: models.PaymentChannelStatusActive},
		{ID: "channel-b-alipay", UserID: "owner-channel-b", Code: "alipay", Name: "B Alipay", Type: "online", Status: models.PaymentChannelStatusActive},
		{ID: "channel-a-duplicate-1", UserID: "owner-channel-a", Code: "duplicate", Name: "A Duplicate 1", Type: "online", Status: models.PaymentChannelStatusActive},
		{ID: "channel-a-duplicate-2", UserID: "owner-channel-a", Code: "duplicate", Name: "A Duplicate 2", Type: "online", Status: models.PaymentChannelStatusActive},
	}).Error)
	require.NoError(t, db.Create([]models.Order{
		{OrderID: "order-channel-a", OrderNo: "ORDER-CHANNEL-A", AppID: "app-channel-a", PaymentMethod: "alipay", Status: models.OrderStatusPaid},
		{OrderID: "order-channel-b", OrderNo: "ORDER-CHANNEL-B", AppID: "app-channel-b", PaymentMethod: "alipay", Status: models.OrderStatusPaid},
		{OrderID: "order-channel-ambiguous", OrderNo: "ORDER-CHANNEL-AMBIGUOUS", AppID: "app-channel-a", PaymentMethod: "duplicate", Status: models.OrderStatusPaid},
		{OrderID: "order-channel-missing", OrderNo: "ORDER-CHANNEL-MISSING", AppID: "missing-app", PaymentMethod: "missing", Status: models.OrderStatusPaid},
	}).Error)
	require.NoError(t, ApplyVersionedMigrations(db, "sqlite"))

	var mapped struct{ PaymentChannelID *string }
	require.NoError(t, db.Raw("SELECT payment_channel_id FROM orders WHERE order_id = ?", "order-channel-a").Scan(&mapped).Error)
	require.NotNil(t, mapped.PaymentChannelID)
	require.Equal(t, "channel-a-alipay", *mapped.PaymentChannelID)
	require.NoError(t, db.Raw("SELECT payment_channel_id FROM orders WHERE order_id = ?", "order-channel-b").Scan(&mapped).Error)
	require.NotNil(t, mapped.PaymentChannelID)
	require.Equal(t, "channel-b-alipay", *mapped.PaymentChannelID)
	for _, orderID := range []string{"order-channel-ambiguous", "order-channel-missing"} {
		var channelID *string
		require.NoError(t, db.Raw("SELECT payment_channel_id FROM orders WHERE order_id = ?", orderID).Scan(&channelID).Error)
		require.Nil(t, channelID)
	}
	var cases []models.PaymentChannelReconciliationCase
	require.NoError(t, db.Order("order_id ASC").Find(&cases).Error)
	require.Len(t, cases, 2)
	require.NoError(t, ApplyVersionedMigrations(db, "sqlite"))
	require.NoError(t, db.Model(&models.PaymentChannelReconciliationCase{}).Count(new(int64)).Error)

	migrations, err := LoadVersionedMigrations("sqlite")
	require.NoError(t, err)
	require.Len(t, migrations, expectedMigrationCount)
	require.EqualValues(t, 25, migrations[24].Version)
	require.Equal(t, "payment_channel_tenant_scope", migrations[24].Name)
	require.Contains(t, migrations[24].SQL, "payment_channel_id")
	require.Contains(t, migrations[24].SQL, "payment_channel_reconciliation_cases")
}

func TestPaymentChannelScopeMigrationPinsOrdersToHistoricalChannelInterval(t *testing.T) {
	db := setupVersionedMigrationTestDB(t)
	require.NoError(t, db.AutoMigrate(&SchemaMigration{}, &models.Order{}, &models.PaymentChannel{}, &models.PaymentChannelReconciliationCase{}))
	require.NoError(t, db.Exec(`CREATE TABLE apps (
		app_id TEXT PRIMARY KEY,
		user_id TEXT NOT NULL,
		created_at DATETIME NOT NULL
	)`).Error)
	require.NoError(t, db.Exec("INSERT INTO apps (app_id, user_id, created_at) VALUES (?, ?, ?)", "app-channel-rotation", "owner-channel-rotation", time.Date(2026, 8, 1, 0, 0, 0, 0, time.UTC)).Error)

	oldChannelCreatedAt := time.Date(2026, 8, 2, 0, 0, 0, 0, time.UTC)
	oldChannelRetiredAt := oldChannelCreatedAt.Add(48 * time.Hour)
	newChannelCreatedAt := oldChannelRetiredAt
	require.NoError(t, db.Create([]models.PaymentChannel{
		{
			ID: "channel-rotation-old", UserID: "owner-channel-rotation", Code: "alipay", Name: "Old channel", Type: "online",
			CreatedAt: oldChannelCreatedAt, DeletedAt: gorm.DeletedAt{Time: oldChannelRetiredAt, Valid: true},
		},
		{
			ID: "channel-rotation-new", UserID: "owner-channel-rotation", Code: "alipay", Name: "New channel", Type: "online",
			CreatedAt: newChannelCreatedAt,
		},
	}).Error)

	oldOrderTime := oldChannelCreatedAt.Add(24 * time.Hour)
	newOrderTime := newChannelCreatedAt.Add(24 * time.Hour)
	require.NoError(t, db.Create([]models.Order{
		{
			OrderID: "order-channel-rotation-old", OrderNo: "ORDER-CHANNEL-ROTATION-OLD", AppID: "app-channel-rotation",
			PaymentMethod: "alipay", Status: models.OrderStatusPaid, CreatedAt: oldOrderTime, PaidAt: &oldOrderTime,
		},
		{
			OrderID: "order-channel-rotation-new", OrderNo: "ORDER-CHANNEL-ROTATION-NEW", AppID: "app-channel-rotation",
			PaymentMethod: "alipay", Status: models.OrderStatusPaid, CreatedAt: newOrderTime, PaidAt: &newOrderTime,
		},
	}).Error)

	migrations, err := LoadVersionedMigrations("sqlite")
	require.NoError(t, err)
	require.NoError(t, applySQLiteVersionedMigrationForTest(db, migrations[24]))

	for orderID, expectedChannelID := range map[string]string{
		"order-channel-rotation-old": "channel-rotation-old",
		"order-channel-rotation-new": "channel-rotation-new",
	} {
		var paymentChannelID *string
		require.NoError(t, db.Raw("SELECT payment_channel_id FROM orders WHERE order_id = ?", orderID).Scan(&paymentChannelID).Error)
		require.NotNil(t, paymentChannelID)
		require.Equal(t, expectedChannelID, *paymentChannelID)
	}
	var reconciliationCaseCount int64
	require.NoError(t, db.Model(&models.PaymentChannelReconciliationCase{}).Count(&reconciliationCaseCount).Error)
	require.Zero(t, reconciliationCaseCount)
}

func TestPaymentChannelHistoricalPinningRecoveryMigrationRepairsOnlyProvenRotation(t *testing.T) {
	db := setupVersionedMigrationTestDB(t)
	require.NoError(t, db.AutoMigrate(&SchemaMigration{}, &models.Order{}, &models.PaymentChannel{}, &models.PaymentChannelReconciliationCase{}))
	require.NoError(t, db.Exec(`CREATE TABLE apps (
		app_id TEXT PRIMARY KEY,
		user_id TEXT NOT NULL,
		created_at DATETIME NOT NULL
	)`).Error)
	require.NoError(t, db.Exec("INSERT INTO apps (app_id, user_id, created_at) VALUES (?, ?, ?)", "app-channel-recovery", "owner-channel-recovery", time.Date(2026, 8, 1, 0, 0, 0, 0, time.UTC)).Error)

	base := time.Date(2026, 8, 2, 0, 0, 0, 0, time.UTC)
	oldOrderTime := base.Add(24 * time.Hour)
	newChannelCreatedAt := base.Add(48 * time.Hour)
	newOrderTime := newChannelCreatedAt.Add(24 * time.Hour)
	oldDeletedAt := newChannelCreatedAt
	require.NoError(t, db.Create([]models.PaymentChannel{
		{ID: "channel-recovery-old", UserID: "owner-channel-recovery", Code: "alipay", Name: "Old channel", Type: "online", CreatedAt: base, DeletedAt: gorm.DeletedAt{Time: oldDeletedAt, Valid: true}},
		{ID: "channel-recovery-new", UserID: "owner-channel-recovery", Code: "alipay", Name: "New channel", Type: "online", CreatedAt: newChannelCreatedAt},
		{ID: "channel-recovery-ambiguous-a", UserID: "owner-channel-recovery", Code: "card", Name: "Ambiguous A", Type: "online", CreatedAt: base, DeletedAt: gorm.DeletedAt{Time: oldDeletedAt, Valid: true}},
		{ID: "channel-recovery-ambiguous-b", UserID: "owner-channel-recovery", Code: "card", Name: "Ambiguous B", Type: "online", CreatedAt: base.Add(time.Hour), DeletedAt: gorm.DeletedAt{Time: oldDeletedAt, Valid: true}},
		{ID: "channel-recovery-ambiguous-new", UserID: "owner-channel-recovery", Code: "card", Name: "Ambiguous new", Type: "online", CreatedAt: newChannelCreatedAt},
		{ID: "channel-recovery-missing-new", UserID: "owner-channel-recovery", Code: "wechat", Name: "Missing new", Type: "online", CreatedAt: newChannelCreatedAt},
	}).Error)

	wrongChannelID := "channel-recovery-new"
	ambiguousChannelID := "channel-recovery-ambiguous-new"
	missingChannelID := "channel-recovery-missing-new"
	require.NoError(t, db.Create([]models.Order{
		{OrderID: "order-channel-recovery-wrong", OrderNo: "ORDER-CHANNEL-RECOVERY-WRONG", AppID: "app-channel-recovery", PaymentMethod: "alipay", Status: models.OrderStatusPaid, CreatedAt: oldOrderTime, PaidAt: &oldOrderTime, PaymentChannelID: &wrongChannelID},
		{OrderID: "order-channel-recovery-ambiguous", OrderNo: "ORDER-CHANNEL-RECOVERY-AMBIGUOUS", AppID: "app-channel-recovery", PaymentMethod: "card", Status: models.OrderStatusPaid, CreatedAt: oldOrderTime, PaidAt: &oldOrderTime, PaymentChannelID: &ambiguousChannelID},
		{OrderID: "order-channel-recovery-missing", OrderNo: "ORDER-CHANNEL-RECOVERY-MISSING", AppID: "app-channel-recovery", PaymentMethod: "wechat", Status: models.OrderStatusPaid, CreatedAt: oldOrderTime, PaidAt: &oldOrderTime, PaymentChannelID: &missingChannelID},
		{OrderID: "order-channel-recovery-new", OrderNo: "ORDER-CHANNEL-RECOVERY-NEW", AppID: "app-channel-recovery", PaymentMethod: "alipay", Status: models.OrderStatusPaid, CreatedAt: newOrderTime, PaidAt: &newOrderTime, PaymentChannelID: &wrongChannelID},
	}).Error)

	migrations, err := LoadVersionedMigrations("sqlite")
	require.NoError(t, err)
	migration := migrations[43]
	require.EqualValues(t, paymentChannelHistoricalPinningRecoveryMigrationVersion, migration.Version)
	require.NoError(t, applySQLiteVersionedMigrationForTest(db, migration))

	assertPaymentChannelID := func(orderID string, expected *string) {
		var paymentChannelID *string
		require.NoError(t, db.Raw("SELECT payment_channel_id FROM orders WHERE order_id = ?", orderID).Scan(&paymentChannelID).Error)
		if expected == nil {
			require.Nil(t, paymentChannelID)
			return
		}
		require.NotNil(t, paymentChannelID)
		require.Equal(t, *expected, *paymentChannelID)
	}
	oldChannelID := "channel-recovery-old"
	assertPaymentChannelID("order-channel-recovery-wrong", &oldChannelID)
	assertPaymentChannelID("order-channel-recovery-ambiguous", nil)
	assertPaymentChannelID("order-channel-recovery-missing", nil)
	assertPaymentChannelID("order-channel-recovery-new", &wrongChannelID)

	var cases []models.PaymentChannelReconciliationCase
	require.NoError(t, db.Order("order_id ASC").Find(&cases).Error)
	require.Len(t, cases, 2)
	require.Equal(t, "order-channel-recovery-ambiguous", cases[0].OrderID)
	require.Equal(t, "order-channel-recovery-missing", cases[1].OrderID)
	for _, reconciliationCase := range cases {
		require.Equal(t, models.PaymentChannelReconciliationStatusPending, reconciliationCase.Status)
		require.Contains(t, reconciliationCase.Reason, "identity cannot be proved")
	}
	assertMigrationVersionRecorded(t, db, migration.Version)

	require.NoError(t, db.Where("version = ?", migration.Version).Delete(&SchemaMigration{}).Error)
	require.NoError(t, applySQLiteVersionedMigrationForTest(db, migration))
	var reconciliationCaseCount int64
	require.NoError(t, db.Model(&models.PaymentChannelReconciliationCase{}).Count(&reconciliationCaseCount).Error)
	require.EqualValues(t, 2, reconciliationCaseCount)
}

func TestPaymentChannelHistoricalPinningRecoveryMigrationResourcesCoverEveryDriver(t *testing.T) {
	for _, driver := range []string{"sqlite", "mysql", "postgresql"} {
		t.Run(driver, func(t *testing.T) {
			migrations, err := LoadVersionedMigrations(driver)
			require.NoError(t, err)
			require.Len(t, migrations, expectedMigrationCount)
			migration := migrations[43]
			require.EqualValues(t, paymentChannelHistoricalPinningRecoveryMigrationVersion, migration.Version)
			require.Equal(t, "payment_channel_historical_pinning_recovery", migration.Name)
			require.Contains(t, migration.SQL, "COALESCE")
			require.Contains(t, migration.SQL, "payment_channel_reconciliation_cases")
			require.Contains(t, migration.SQL, "identity cannot be proved")
		})
	}
}

func TestManualOrderFulfillmentMigrationQuarantinesMissingLedgerFacts(t *testing.T) {
	db := setupVersionedMigrationTestDB(t)
	require.NoError(t, db.AutoMigrate(&models.Order{}, &models.BalanceLog{}))
	createLegacyVersionedMigrationTables(t, db)
	require.NoError(t, db.Create([]models.Order{
		{OrderID: "order-fulfillment-missing", OrderNo: "ORDER-FULFILLMENT-MISSING", AppID: "app-fulfillment", UserID: "user-fulfillment", Status: models.OrderStatusCompleted, TimeValue: 30},
		{OrderID: "order-fulfillment-covered", OrderNo: "ORDER-FULFILLMENT-COVERED", AppID: "app-fulfillment", UserID: "user-fulfillment", Status: models.OrderStatusDelivered, TimeValue: 10},
		{OrderID: "order-fulfillment-pending", OrderNo: "ORDER-FULFILLMENT-PENDING", AppID: "app-fulfillment", UserID: "user-fulfillment", Status: models.OrderStatusPending, TimeValue: 5},
	}).Error)
	require.NoError(t, db.Create(&models.BalanceLog{
		AppID: "app-fulfillment", LicenseUserID: "user-fulfillment", UserID: "owner-fulfillment",
		Type: models.BalanceLogTypeRecharge, RelatedType: "order", RelatedID: "order-fulfillment-covered",
	}).Error)

	migrations, err := LoadVersionedMigrations("sqlite")
	require.NoError(t, err)
	require.Len(t, migrations, expectedMigrationCount)
	require.EqualValues(t, 26, migrations[25].Version)
	require.Equal(t, "manual_order_fulfillment_reconciliation", migrations[25].Name)
	require.NoError(t, ApplyVersionedMigrations(db, "sqlite"))

	var cases []struct {
		OrderID        string
		OriginalStatus string
		Reason         string
		Status         string
	}
	require.NoError(t, db.Table("order_fulfillment_reconciliation_cases").Order("order_id ASC").Find(&cases).Error)
	require.Len(t, cases, 1)
	require.Equal(t, "order-fulfillment-missing", cases[0].OrderID)
	require.Equal(t, models.OrderStatusCompleted, cases[0].OriginalStatus)
	require.Equal(t, "pending", cases[0].Status)
	require.Contains(t, cases[0].Reason, "fulfillment")

	var storedOrder models.Order
	require.NoError(t, db.First(&storedOrder, "order_id = ?", "order-fulfillment-missing").Error)
	require.Equal(t, models.OrderStatusCompleted, storedOrder.Status)
	var balanceLogCount int64
	require.NoError(t, db.Model(&models.BalanceLog{}).Where("related_id = ?", "order-fulfillment-missing").Count(&balanceLogCount).Error)
	require.Zero(t, balanceLogCount)

	require.NoError(t, ApplyVersionedMigrations(db, "sqlite"))
	require.NoError(t, db.Table("order_fulfillment_reconciliation_cases").Count(new(int64)).Error)
}

func TestManualOrderFulfillmentMigrationIsDefinedForAllDrivers(t *testing.T) {
	for _, driver := range []string{"sqlite", "mysql", "postgres"} {
		t.Run(driver, func(t *testing.T) {
			migrations, err := LoadVersionedMigrations(driver)
			require.NoError(t, err)
			require.Len(t, migrations, expectedMigrationCount)
			migration := migrations[25]
			require.EqualValues(t, 26, migration.Version)
			require.Equal(t, "manual_order_fulfillment_reconciliation", migration.Name)
			require.Contains(t, migration.SQL, "order_fulfillment_reconciliation_cases")
			require.Contains(t, migration.SQL, "balance_logs")
			require.Contains(t, migration.SQL, "order balance ledger")
		})
	}
}

func TestShopNotificationDeliveryOrderingMigrationIsDefinedForAllDrivers(t *testing.T) {
	for _, driver := range []string{"sqlite", "mysql", "postgres"} {
		t.Run(driver, func(t *testing.T) {
			migrations, err := LoadVersionedMigrations(driver)
			require.NoError(t, err)
			require.Len(t, migrations, expectedMigrationCount)
			migration := migrations[44]
			require.EqualValues(t, shopNotificationDeliveryOrderingMigrationVersion, migration.Version)
			require.Equal(t, "shop_notification_delivery_ordering", migration.Name)
			require.Contains(t, migration.SQL, "generation_sequence")
			require.Contains(t, migration.SQL, "shop_notification_delivery_sequences")
			require.Contains(t, migration.SQL, "idx_shop_notification_deliveries_generation")
		})
	}
}

func createLegacyCloudFunctionsTable(t *testing.T, db *gorm.DB) {
	t.Helper()
	require.NoError(t, db.Exec(`CREATE TABLE cloud_functions (
		id TEXT PRIMARY KEY,
		app_id TEXT NOT NULL,
		user_id TEXT NOT NULL,
		name TEXT NOT NULL,
		trigger_type TEXT,
		trigger_config TEXT,
		status TEXT NOT NULL,
		invoke_count INTEGER NOT NULL DEFAULT 0,
		avg_duration REAL NOT NULL DEFAULT 0,
		deleted_at DATETIME,
		created_at DATETIME NOT NULL,
		updated_at DATETIME NOT NULL
	)`).Error)
}

func TestRequireVersionedMigrationStatusRejectsPendingMigrations(t *testing.T) {
	db := setupVersionedMigrationTestDB(t)

	err := requireVersionedMigrationStatus(db, "sqlite")
	require.Error(t, err)
	require.Contains(t, err.Error(), "run dbmigrate before starting")
}

func TestSplitMigrationStatementsIgnoresLineComments(t *testing.T) {
	statements := splitMigrationStatements(`
-- leading comment
CREATE TABLE example (id INTEGER);
-- another comment
CREATE INDEX idx_example_id ON example(id);
`)
	require.Equal(t, []string{
		"CREATE TABLE example (id INTEGER)",
		"CREATE INDEX idx_example_id ON example(id)",
	}, statements)
}

func TestShopNotificationDeliveryOrderingMigrationBackfillsAndInitializesAllocator(t *testing.T) {
	db := setupVersionedMigrationTestDB(t)
	require.NoError(t, db.AutoMigrate(&SchemaMigration{}))
	require.NoError(t, db.Exec(`CREATE TABLE shop_notification_deliveries (
		delivery_id TEXT PRIMARY KEY,
		order_id TEXT NOT NULL,
		event_type TEXT NOT NULL,
		generation_id TEXT NOT NULL,
		created_at DATETIME NOT NULL,
		updated_at DATETIME NOT NULL
	)`).Error)
	createdAt := "2026-08-25 12:00:00"
	require.NoError(t, db.Exec(`INSERT INTO shop_notification_deliveries (delivery_id, order_id, event_type, generation_id, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?), (?, ?, ?, ?, ?, ?)`,
		"z-delivery", "order-migration", "order.delivered", "generation-z", createdAt, createdAt,
		"a-delivery", "order-migration", "order.delivered", "generation-a", createdAt, createdAt,
	).Error)

	migrations, err := LoadVersionedMigrations("sqlite")
	require.NoError(t, err)
	migration := migrations[44]
	require.EqualValues(t, shopNotificationDeliveryOrderingMigrationVersion, migration.Version)
	require.NoError(t, applySQLiteVersionedMigrationForTest(db, migration))

	var deliveries []struct {
		DeliveryID         string
		GenerationSequence int64
	}
	require.NoError(t, db.Table("shop_notification_deliveries").Order("delivery_id ASC").Find(&deliveries).Error)
	require.Equal(t, []struct {
		DeliveryID         string
		GenerationSequence int64
	}{{"a-delivery", 1}, {"z-delivery", 2}}, deliveries)

	var nextSequence int64
	require.NoError(t, db.Table("shop_notification_delivery_sequences").Where("order_id = ? AND event_type = ?", "order-migration", "order.delivered").Pluck("next_sequence", &nextSequence).Error)
	require.EqualValues(t, 3, nextSequence)
	require.NoError(t, applySQLiteVersionedMigrationForTest(db, migration))
	var deliveryCount int64
	require.NoError(t, db.Table("shop_notification_deliveries").Count(&deliveryCount).Error)
	require.EqualValues(t, 2, deliveryCount)
}

func TestLineDeviceSessionSettingsMigrationIsDefinedForAllDrivers(t *testing.T) {
	for _, driver := range []string{"sqlite", "mysql", "postgres"} {
		t.Run(driver, func(t *testing.T) {
			migrations, err := LoadVersionedMigrations(driver)
			require.NoError(t, err)
			require.Len(t, migrations, expectedMigrationCount)
			migration := migrations[45]
			require.EqualValues(t, lineDeviceSessionSettingsMigrationVersion, migration.Version)
			require.Equal(t, "line_device_session_settings", migration.Name)
			for _, column := range migration46AppColumns {
				require.Contains(t, migration.SQL, "ADD COLUMN "+column+" ")
			}
			require.Contains(t, migration.SQL, "device_quota INT")
			require.Contains(t, migration.SQL, "pin_policy VARCHAR(10) NOT NULL DEFAULT 'strict'")
		})
	}
}

func TestLineDeviceSessionSettingsMigrationAddsColumnsToLegacyApps(t *testing.T) {
	db := setupVersionedMigrationTestDB(t)
	require.NoError(t, db.AutoMigrate(&SchemaMigration{}))
	require.NoError(t, db.Exec(`CREATE TABLE apps (
		app_id TEXT PRIMARY KEY,
		user_id TEXT NOT NULL,
		login_mode TEXT
	)`).Error)
	require.NoError(t, db.Exec(`INSERT INTO apps (app_id, user_id, login_mode) VALUES (?, ?, ?)`, "legacy-line", "owner", "account").Error)

	migrations, err := LoadVersionedMigrations("sqlite")
	require.NoError(t, err)
	migration := migrations[45]
	require.EqualValues(t, lineDeviceSessionSettingsMigrationVersion, migration.Version)
	require.NoError(t, applySQLiteVersionedMigrationForTest(db, migration))
	require.NoError(t, applySQLiteVersionedMigrationForTest(db, migration))

	var row struct {
		DeviceQuota        int
		SessionQuota       *int
		ReissueTTLSeconds  *int `gorm:"column:reissue_ttl_seconds"`
		RateLimitRate      *int
		GraceWindowSeconds int
		PinPolicy          string
	}
	require.NoError(t, db.Table("apps").Where("app_id = ?", "legacy-line").Take(&row).Error)
	require.Equal(t, 1, row.DeviceQuota)
	require.Nil(t, row.SessionQuota)
	require.Nil(t, row.ReissueTTLSeconds)
	require.Nil(t, row.RateLimitRate)
	require.Zero(t, row.GraceWindowSeconds)
	require.Equal(t, "strict", row.PinPolicy)
}

func TestLineDeviceSessionSettingsMigrationSkipsAutoMigratedColumns(t *testing.T) {
	db := setupVersionedMigrationTestDB(t)
	require.NoError(t, db.AutoMigrate(&models.App{}))

	migrations, err := LoadVersionedMigrations("mysql")
	require.NoError(t, err)
	migration := migrations[45]
	for _, statement := range splitMigrationStatements(migration.SQL) {
		require.True(t, skipAlreadyAppliedMigrationStatement(db, migration, statement), statement)
	}

	emptyDB := setupVersionedMigrationTestDB(t)
	require.True(t, skipAlreadyAppliedMigrationStatement(emptyDB, migration, "ALTER TABLE apps ADD COLUMN device_quota INT NOT NULL DEFAULT 1"))
	require.False(t, skipAlreadyAppliedMigrationStatement(db, migration, "SELECT 1"))
}

func TestLineEnterpriseEnabledMigrationIsDefinedForAllDrivers(t *testing.T) {
	for _, driver := range []string{"sqlite", "mysql", "postgres"} {
		t.Run(driver, func(t *testing.T) {
			migrations, err := LoadVersionedMigrations(driver)
			require.NoError(t, err)
			require.Len(t, migrations, expectedMigrationCount)
			migration := migrations[46]
			require.EqualValues(t, lineEnterpriseEnabledMigrationVersion, migration.Version)
			require.Equal(t, "line_enterprise_enabled", migration.Name)
			require.Contains(t, migration.SQL, "ALTER TABLE apps ADD COLUMN enterprise_enabled BOOLEAN NOT NULL DEFAULT FALSE")
		})
	}
}

func TestLineEnterpriseEnabledMigrationAddsColumnToLegacyApps(t *testing.T) {
	db := setupVersionedMigrationTestDB(t)
	require.NoError(t, db.AutoMigrate(&SchemaMigration{}))
	require.NoError(t, db.Exec(`CREATE TABLE apps (
		app_id TEXT PRIMARY KEY,
		user_id TEXT NOT NULL,
		login_mode TEXT
	)`).Error)
	require.NoError(t, db.Exec(`INSERT INTO apps (app_id, user_id, login_mode) VALUES (?, ?, ?)`, "legacy-line", "owner", "account").Error)

	migrations, err := LoadVersionedMigrations("sqlite")
	require.NoError(t, err)
	migration := migrations[46]
	require.EqualValues(t, lineEnterpriseEnabledMigrationVersion, migration.Version)
	require.NoError(t, applySQLiteVersionedMigrationForTest(db, migration))
	require.NoError(t, applySQLiteVersionedMigrationForTest(db, migration))

	var row struct {
		EnterpriseEnabled bool
	}
	require.NoError(t, db.Table("apps").Where("app_id = ?", "legacy-line").Take(&row).Error)
	require.False(t, row.EnterpriseEnabled)
}

func TestLineEnterpriseEnabledMigrationSkipsAutoMigratedColumn(t *testing.T) {
	db := setupVersionedMigrationTestDB(t)
	require.NoError(t, db.AutoMigrate(&models.App{}))

	migrations, err := LoadVersionedMigrations("mysql")
	require.NoError(t, err)
	migration := migrations[46]
	for _, statement := range splitMigrationStatements(migration.SQL) {
		require.True(t, skipAlreadyAppliedMigrationStatement(db, migration, statement), statement)
	}

	emptyDB := setupVersionedMigrationTestDB(t)
	require.True(t, skipAlreadyAppliedMigrationStatement(emptyDB, migration, "ALTER TABLE apps ADD COLUMN enterprise_enabled BOOLEAN NOT NULL DEFAULT FALSE"))
	require.False(t, skipAlreadyAppliedMigrationStatement(db, migration, "SELECT 1"))
}

func TestLineRiskLevelMigrationIsDefinedForAllDrivers(t *testing.T) {
	for _, driver := range []string{"sqlite", "mysql", "postgres"} {
		t.Run(driver, func(t *testing.T) {
			migrations, err := LoadVersionedMigrations(driver)
			require.NoError(t, err)
			require.Len(t, migrations, expectedMigrationCount)
			migration := migrations[47]
			require.EqualValues(t, lineRiskLevelMigrationVersion, migration.Version)
			require.Equal(t, "line_risk_level", migration.Name)
			require.Contains(t, migration.SQL, "ALTER TABLE apps ADD COLUMN risk_level VARCHAR(16) NOT NULL DEFAULT 'standard'")
		})
	}
}

func TestLineRiskLevelMigrationAddsColumnToLegacyApps(t *testing.T) {
	db := setupVersionedMigrationTestDB(t)
	require.NoError(t, db.AutoMigrate(&SchemaMigration{}))
	require.NoError(t, db.Exec(`CREATE TABLE apps (
		app_id TEXT PRIMARY KEY,
		user_id TEXT NOT NULL,
		login_mode TEXT
	)`).Error)
	require.NoError(t, db.Exec(`INSERT INTO apps (app_id, user_id, login_mode) VALUES (?, ?, ?)`, "legacy-line", "owner", "account").Error)

	migrations, err := LoadVersionedMigrations("sqlite")
	require.NoError(t, err)
	migration := migrations[47]
	require.EqualValues(t, lineRiskLevelMigrationVersion, migration.Version)
	require.NoError(t, applySQLiteVersionedMigrationForTest(db, migration))
	require.NoError(t, applySQLiteVersionedMigrationForTest(db, migration))

	var row struct {
		RiskLevel string
	}
	require.NoError(t, db.Table("apps").Where("app_id = ?", "legacy-line").Take(&row).Error)
	require.Equal(t, "standard", row.RiskLevel)
}

func TestLineRiskLevelMigrationSkipsAutoMigratedColumn(t *testing.T) {
	db := setupVersionedMigrationTestDB(t)
	require.NoError(t, db.AutoMigrate(&models.App{}))

	migrations, err := LoadVersionedMigrations("mysql")
	require.NoError(t, err)
	migration := migrations[47]
	for _, statement := range splitMigrationStatements(migration.SQL) {
		require.True(t, skipAlreadyAppliedMigrationStatement(db, migration, statement), statement)
	}

	emptyDB := setupVersionedMigrationTestDB(t)
	require.True(t, skipAlreadyAppliedMigrationStatement(emptyDB, migration, "ALTER TABLE apps ADD COLUMN risk_level VARCHAR(16) NOT NULL DEFAULT 'standard'"))
	require.False(t, skipAlreadyAppliedMigrationStatement(db, migration, "SELECT 1"))
}

func TestLineRebindSettingsMigrationIsDefinedForAllDrivers(t *testing.T) {
	for _, driver := range []string{"sqlite", "mysql", "postgres"} {
		t.Run(driver, func(t *testing.T) {
			migrations, err := LoadVersionedMigrations(driver)
			require.NoError(t, err)
			require.Len(t, migrations, expectedMigrationCount)
			migration := migrations[48]
			require.EqualValues(t, lineRebindSettingsMigrationVersion, migration.Version)
			require.Equal(t, "line_rebind_settings", migration.Name)
			for _, column := range migration49AppColumns {
				require.Contains(t, migration.SQL, "ADD COLUMN "+column+" ")
			}
			require.Contains(t, migration.SQL, "free_rebind_quota INT")
			require.Contains(t, migration.SQL, "rebind_reset_unit VARCHAR(16) NOT NULL DEFAULT 'month'")
			require.Contains(t, migration.SQL, "rebind_overflow VARCHAR(16) NOT NULL DEFAULT 'purchase'")
			require.Contains(t, migration.SQL, "device_overflow VARCHAR(16) NOT NULL DEFAULT 'reject'")
			require.Contains(t, migration.SQL, "device_switch_unit VARCHAR(16) NOT NULL DEFAULT 'day'")
			require.Contains(t, migration.SQL, "rebind_strategy VARCHAR(16) NOT NULL DEFAULT 'mixed'")
		})
	}
}

func TestBillingModePointsMigrationIsDefinedForAllDrivers(t *testing.T) {
	for _, driver := range []string{"sqlite", "mysql", "postgres"} {
		t.Run(driver, func(t *testing.T) {
			migrations, err := LoadVersionedMigrations(driver)
			require.NoError(t, err)
			require.Len(t, migrations, expectedMigrationCount)
			migration := migrations[49]
			require.EqualValues(t, billingModePointsMigrationVersion, migration.Version)
			require.Equal(t, "billing_mode_points", migration.Name)
			require.Contains(t, migration.SQL, "UPDATE apps SET billing_mode = 'points' WHERE billing_mode = 'point'")
		})
	}
}

func TestBillingModePointsMigrationRewritesOnlyLegacyPointApps(t *testing.T) {
	db := setupVersionedMigrationTestDB(t)
	require.NoError(t, db.AutoMigrate(&SchemaMigration{}))
	require.NoError(t, db.Exec(`CREATE TABLE apps (
		app_id TEXT PRIMARY KEY,
		user_id TEXT NOT NULL,
		billing_mode TEXT
	)`).Error)
	for id, mode := range map[string]string{"legacy-point": "point", "already-points": "points", "time-app": "time"} {
		require.NoError(t, db.Exec(`INSERT INTO apps (app_id, user_id, billing_mode) VALUES (?, ?, ?)`, id, "owner", mode).Error)
	}

	migrations, err := LoadVersionedMigrations("sqlite")
	require.NoError(t, err)
	migration := migrations[49]
	require.EqualValues(t, billingModePointsMigrationVersion, migration.Version)
	require.NoError(t, applySQLiteVersionedMigrationForTest(db, migration))
	// Safe to repeat.
	require.NoError(t, applySQLiteVersionedMigrationForTest(db, migration))

	modes := map[string]string{}
	rows, err := db.Raw(`SELECT app_id, billing_mode FROM apps`).Rows()
	require.NoError(t, err)
	defer rows.Close()
	for rows.Next() {
		var id, mode string
		require.NoError(t, rows.Scan(&id, &mode))
		modes[id] = mode
	}
	require.Equal(t, map[string]string{"legacy-point": "points", "already-points": "points", "time-app": "time"}, modes)
}

func TestBillingModePointsMigrationSkipsWithoutAppsTable(t *testing.T) {
	db := setupVersionedMigrationTestDB(t)
	migrations, err := LoadVersionedMigrations("sqlite")
	require.NoError(t, err)
	migration := migrations[49]
	for _, statement := range splitMigrationStatements(migration.SQL) {
		require.True(t, skipAlreadyAppliedMigrationStatement(db, migration, statement), statement)
	}
}

func TestLineRebindSettingsMigrationAddsColumnsToLegacyApps(t *testing.T) {
	db := setupVersionedMigrationTestDB(t)
	require.NoError(t, db.AutoMigrate(&SchemaMigration{}))
	require.NoError(t, db.Exec(`CREATE TABLE apps (
		app_id TEXT PRIMARY KEY,
		user_id TEXT NOT NULL,
		login_mode TEXT
	)`).Error)
	require.NoError(t, db.Exec(`INSERT INTO apps (app_id, user_id, login_mode) VALUES (?, ?, ?)`, "legacy-line", "owner", "account").Error)

	migrations, err := LoadVersionedMigrations("sqlite")
	require.NoError(t, err)
	migration := migrations[48]
	require.EqualValues(t, lineRebindSettingsMigrationVersion, migration.Version)
	require.NoError(t, applySQLiteVersionedMigrationForTest(db, migration))
	require.NoError(t, applySQLiteVersionedMigrationForTest(db, migration))

	var row struct {
		FreeRebindQuota   int
		RebindResetCount  int
		RebindResetUnit   string
		RebindOverflow    string
		RebindCostPoints  int
		RebindCostSeconds int
		DeviceOverflow    string
		DeviceSwitchCount int
		DeviceSwitchUnit  string
		RebindStrategy    string
	}
	require.NoError(t, db.Table("apps").Where("app_id = ?", "legacy-line").Take(&row).Error)
	require.Equal(t, 2, row.FreeRebindQuota)
	require.Equal(t, 1, row.RebindResetCount)
	require.Equal(t, "month", row.RebindResetUnit)
	require.Equal(t, "purchase", row.RebindOverflow)
	require.Zero(t, row.RebindCostPoints)
	require.Equal(t, 86400, row.RebindCostSeconds)
	require.Equal(t, "reject", row.DeviceOverflow)
	require.Equal(t, 10, row.DeviceSwitchCount)
	require.Equal(t, "day", row.DeviceSwitchUnit)
	require.Equal(t, "mixed", row.RebindStrategy)
}

func TestLineRebindSettingsMigrationSkipsAutoMigratedColumns(t *testing.T) {
	db := setupVersionedMigrationTestDB(t)
	require.NoError(t, db.AutoMigrate(&models.App{}))

	migrations, err := LoadVersionedMigrations("mysql")
	require.NoError(t, err)
	migration := migrations[48]
	for _, statement := range splitMigrationStatements(migration.SQL) {
		require.True(t, skipAlreadyAppliedMigrationStatement(db, migration, statement), statement)
	}

	emptyDB := setupVersionedMigrationTestDB(t)
	require.True(t, skipAlreadyAppliedMigrationStatement(emptyDB, migration, "ALTER TABLE apps ADD COLUMN free_rebind_quota INT NOT NULL DEFAULT 2"))
	require.False(t, skipAlreadyAppliedMigrationStatement(db, migration, "SELECT 1"))
}

func TestLegacyEncryptionModesMigrationNormalizesOnlyLegacyValues(t *testing.T) {
	db := setupVersionedMigrationTestDB(t)
	require.NoError(t, db.AutoMigrate(&SchemaMigration{}))
	require.NoError(t, db.Exec(`CREATE TABLE apps (
		app_id TEXT PRIMARY KEY,
		encryption_mode TEXT NOT NULL
	)`).Error)
	require.NoError(t, db.Exec(`INSERT INTO apps (app_id, encryption_mode) VALUES
		('legacy-stone', 'stone'),
		('legacy-stoneage', 'stoneage'),
		('plain-app', 'plain'),
		('dynamic-app', 'dynamic')`).Error)

	migrations, err := LoadVersionedMigrations("sqlite")
	require.NoError(t, err)
	require.Len(t, migrations, expectedMigrationCount)
	migration := migrations[53]
	require.EqualValues(t, legacyEncryptionModesMigrationVersion, migration.Version)
	require.Equal(t, "normalize_legacy_encryption_modes", migration.Name)
	require.NoError(t, applySQLiteVersionedMigrationForTest(db, migration))

	var modes []struct {
		AppID          string
		EncryptionMode string
	}
	require.NoError(t, db.Table("apps").Order("app_id").Find(&modes).Error)
	require.Equal(t, []struct {
		AppID          string
		EncryptionMode string
	}{
		{AppID: "dynamic-app", EncryptionMode: "dynamic"},
		{AppID: "legacy-stone", EncryptionMode: "plain"},
		{AppID: "legacy-stoneage", EncryptionMode: "plain"},
		{AppID: "plain-app", EncryptionMode: "plain"},
	}, modes)

	// The data rewrite is idempotent so a repeated migration execution is safe.
	require.NoError(t, applySQLiteVersionedMigrationForTest(db, migration))
}

func TestLegacyEncryptionModesMigrationIsDefinedForAllDrivers(t *testing.T) {
	for _, driver := range []string{"sqlite", "mysql", "postgres"} {
		t.Run(driver, func(t *testing.T) {
			migrations, err := LoadVersionedMigrations(driver)
			require.NoError(t, err)
			require.Len(t, migrations, expectedMigrationCount)
			migration := migrations[53]
			require.EqualValues(t, legacyEncryptionModesMigrationVersion, migration.Version)
			require.Equal(t, "normalize_legacy_encryption_modes", migration.Name)
			require.Contains(t, migration.SQL, "UPDATE apps")
			require.Contains(t, migration.SQL, "stoneage")
		})
	}
}
