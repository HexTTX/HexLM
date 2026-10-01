package core

import (
	"testing"
	"time"

	"hexlm/database/models"

	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

var legacyIdentityTables = []string{
	"license_users", "cards", "compensation_records", "agent_audit_records", "client_config_nonces",
	"activation_logs", "unbind_logs", "trial_records", "recharge_logs", "transfer_logs",
	"auth_query_logs", "change_password_logs", "forget_password_logs", "billing_operations",
}

func legacyIdentityDropMigrationFor(t *testing.T, driver string) VersionedMigration {
	t.Helper()
	migrations, err := LoadVersionedMigrations(driver)
	require.NoError(t, err)
	require.Len(t, migrations, expectedMigrationCount)
	migration := migrations[57]
	require.EqualValues(t, legacyIdentityTablesDropMigrationVersion, migration.Version)
	require.Equal(t, "drop_legacy_identity_tables", migration.Name)
	return migration
}

// applyLegacyIdentityDropTwice runs 000058, forgets it ran and runs it again, so every
// statement must also be safe on a schema it already changed.
func applyLegacyIdentityDropTwice(t *testing.T, db *gorm.DB) {
	t.Helper()
	migration := legacyIdentityDropMigrationFor(t, "sqlite")
	require.NoError(t, applySQLiteVersionedMigrationForTest(db, migration))
	require.NoError(t, db.Where("version = ?", migration.Version).Delete(&SchemaMigration{}).Error)
	require.NoError(t, applySQLiteVersionedMigrationForTest(db, migration))
}

func requireLegacyIdentityTablesGone(t *testing.T, db *gorm.DB) {
	t.Helper()
	migrator := db.Migrator()
	for _, table := range legacyIdentityTables {
		require.False(t, migrator.HasTable(table), table)
	}
	require.False(t, migrator.HasColumn("sessions", "last_settled_at"))
	require.False(t, migrator.HasIndex("sessions", "idx_session_settlement"))
}

// requireLegacyIdentitySchemaGone also checks the old shop tables, which only a database from
// before the commerce rebuild still has when 000058 runs.
func requireLegacyIdentitySchemaGone(t *testing.T, db *gorm.DB) {
	t.Helper()
	requireLegacyIdentityTablesGone(t, db)
	migrator := db.Migrator()
	require.False(t, migrator.HasColumn("supply_orders", "cards"))
	require.False(t, migrator.HasColumn("order_fulfillments", "card_id"))
	require.False(t, migrator.HasIndex("order_fulfillments", "idx_order_fulfillment_card"))
	require.True(t, migrator.HasColumn("order_fulfillments", "redeem_code_id"))
	require.True(t, migrator.HasIndex("order_fulfillments", "idx_order_fulfillment_redeem_code"))
}

func TestLegacyIdentityDropMigrationIsDefinedForAllDrivers(t *testing.T) {
	for _, driver := range []string{"sqlite", "mysql", "postgres"} {
		t.Run(driver, func(t *testing.T) {
			migration := legacyIdentityDropMigrationFor(t, driver)
			for _, table := range legacyIdentityTables {
				require.Contains(t, migration.SQL, "DROP TABLE IF EXISTS "+table+";", table)
			}
			require.Regexp(t, `ALTER TABLE sessions DROP COLUMN (IF EXISTS )?last_settled_at;`, migration.SQL)
			require.Regexp(t, `ALTER TABLE supply_orders DROP COLUMN (IF EXISTS )?cards;`, migration.SQL)
			require.Contains(t, migration.SQL, "UPDATE order_fulfillments SET redeem_code_id = card_id WHERE redeem_code_id IS NULL;")
			require.Regexp(t, `ALTER TABLE order_fulfillments DROP COLUMN (IF EXISTS )?card_id;`, migration.SQL)
		})
	}
}

// An existing database that only runs the versioned migrations still has the old shape.
func TestLegacyIdentityDropMigrationUpgradesAnExistingDatabase(t *testing.T) {
	db := setupVersionedMigrationTestDB(t)
	require.NoError(t, db.AutoMigrate(&SchemaMigration{}))
	for _, table := range legacyIdentityTables {
		require.NoError(t, db.Exec("CREATE TABLE "+table+" (id TEXT PRIMARY KEY)").Error)
	}
	for _, statement := range []string{
		"CREATE TABLE sessions (session_id TEXT PRIMARY KEY, status TEXT, last_settled_at DATETIME)",
		"CREATE INDEX idx_session_settlement ON sessions(status, last_settled_at)",
		"CREATE TABLE supply_orders (supply_order_id TEXT PRIMARY KEY, cards TEXT)",
		"CREATE TABLE order_fulfillments (fulfillment_id TEXT PRIMARY KEY, card_id VARCHAR(36))",
		"CREATE UNIQUE INDEX idx_order_fulfillment_card ON order_fulfillments(card_id)",
		"INSERT INTO sessions (session_id, status) VALUES ('session-kept', 'online')",
		"INSERT INTO supply_orders (supply_order_id, cards) VALUES ('supply-kept', '[\"CARD-1\"]')",
		"INSERT INTO order_fulfillments (fulfillment_id, card_id) VALUES ('delivered', 'card-1'), ('pending', NULL)",
	} {
		require.NoError(t, db.Exec(statement).Error)
	}

	applyLegacyIdentityDropTwice(t, db)

	requireLegacyIdentitySchemaGone(t, db)
	var fulfillments []struct {
		FulfillmentID string
		RedeemCodeID  *string
	}
	require.NoError(t, db.Raw("SELECT fulfillment_id, redeem_code_id FROM order_fulfillments ORDER BY fulfillment_id").Scan(&fulfillments).Error)
	require.Len(t, fulfillments, 2)
	require.Equal(t, "delivered", fulfillments[0].FulfillmentID)
	require.NotNil(t, fulfillments[0].RedeemCodeID)
	require.Equal(t, "card-1", *fulfillments[0].RedeemCodeID)
	require.Nil(t, fulfillments[1].RedeemCodeID)
	var kept int64
	require.NoError(t, db.Raw("SELECT COUNT(*) FROM sessions").Scan(&kept).Error)
	require.EqualValues(t, 1, kept)
	require.NoError(t, db.Raw("SELECT COUNT(*) FROM supply_orders").Scan(&kept).Error)
	require.EqualValues(t, 1, kept)
}

// On startup AutoMigrate used to run first, so redeem_code_id and its index could already sit next
// to card_id. The shop models are gone, so the tables are made here in the shape they had.
func TestLegacyIdentityDropMigrationUpgradesAfterAutoMigrate(t *testing.T) {
	db := setupVersionedMigrationTestDB(t)
	require.NoError(t, db.AutoMigrate(&SchemaMigration{}, &models.Session{}))
	for _, statement := range []string{
		"CREATE TABLE supply_orders (supply_order_id TEXT PRIMARY KEY)",
		"CREATE TABLE order_fulfillments (fulfillment_id TEXT PRIMARY KEY, order_id TEXT, app_id TEXT, order_no TEXT, redeem_code_id VARCHAR(36))",
		"CREATE UNIQUE INDEX idx_order_fulfillment_redeem_code ON order_fulfillments(redeem_code_id)",
		"CREATE TABLE cards (card_id TEXT PRIMARY KEY)",
		"ALTER TABLE sessions ADD COLUMN last_settled_at DATETIME",
		"CREATE INDEX idx_session_settlement ON sessions(status, last_settled_at)",
		"ALTER TABLE supply_orders ADD COLUMN cards TEXT",
		"ALTER TABLE order_fulfillments ADD COLUMN card_id VARCHAR(36)",
		"CREATE UNIQUE INDEX idx_order_fulfillment_card ON order_fulfillments(card_id)",
		"INSERT INTO order_fulfillments (fulfillment_id, order_id, app_id, order_no, card_id) VALUES ('delivered', 'order-1', 'line-1', 'ORD-1', 'card-1')",
	} {
		require.NoError(t, db.Exec(statement).Error)
	}

	applyLegacyIdentityDropTwice(t, db)

	requireLegacyIdentitySchemaGone(t, db)
	var redeemCodeID *string
	require.NoError(t, db.Raw("SELECT redeem_code_id FROM order_fulfillments WHERE fulfillment_id = 'delivered'").Scan(&redeemCodeID).Error)
	require.NotNil(t, redeemCodeID)
	require.Equal(t, "card-1", *redeemCodeID)
}

// A new install has no shop tables at all; 000058 must not bring any of them back.
func TestLegacyIdentityDropMigrationIsANoOpOnANewDatabase(t *testing.T) {
	db := setupVersionedMigrationTestDB(t)
	require.NoError(t, db.AutoMigrate(append(databaseSchemaModels(), &SchemaMigration{})...))
	require.NoError(t, db.Create(&models.Session{SessionID: "session-new", AppID: "line-1", UserID: "user-1", SessionToken: "token-new", LastHeartbeatAt: time.Now(), Status: models.SessionStatusOnline}).Error)

	applyLegacyIdentityDropTwice(t, db)

	requireLegacyIdentityTablesGone(t, db)
	require.False(t, db.Migrator().HasTable("supply_orders"))
	require.False(t, db.Migrator().HasTable("order_fulfillments"))
	var sessions int64
	require.NoError(t, db.Model(&models.Session{}).Count(&sessions).Error)
	require.EqualValues(t, 1, sessions)
}
