package core

import (
	"strings"
	"testing"

	"hexlm/database/models"

	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func setupVersionedMigrationTestDB(t *testing.T) *gorm.DB {
	t.Helper()

	db, err := gorm.Open(sqlite.Open("file:"+t.Name()+"?mode=memory&cache=shared"), &gorm.Config{})
	require.NoError(t, err)
	return db
}

func createLegacyWebhookDeliveriesTable(t *testing.T, db *gorm.DB) {
	t.Helper()
	require.NoError(t, db.Exec(`CREATE TABLE webhook_deliveries (
		delivery_id TEXT PRIMARY KEY,
		status TEXT NOT NULL DEFAULT 'pending'
	)`).Error)
}

func createLegacyVersionedMigrationTables(t *testing.T, db *gorm.DB) {
	t.Helper()
	createLegacyWebhookDeliveriesTable(t, db)
	require.NoError(t, db.Exec(`CREATE TABLE apps (
		app_id TEXT PRIMARY KEY,
		user_id TEXT NOT NULL,
		created_at DATETIME
	)`).Error)
	require.NoError(t, db.Exec(`CREATE TABLE announcement_tasks (
		task_id TEXT PRIMARY KEY
	)`).Error)
}

func TestApplyVersionedMigrationsCreatesBaseline(t *testing.T) {
	db := setupVersionedMigrationTestDB(t)
	require.NoError(t, db.AutoMigrate(&models.Order{}))
	createLegacyVersionedMigrationTables(t, db)

	require.NoError(t, ApplyVersionedMigrations(db, "sqlite"))

	var records []SchemaMigration
	require.NoError(t, db.Order("version ASC").Find(&records).Error)
	require.Len(t, records, 5)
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

func TestMySQLWebhookMigrationSkipsAlreadyAppliedDDLAfterPartialFailure(t *testing.T) {
	db := setupVersionedMigrationTestDB(t)
	createLegacyVersionedMigrationTables(t, db)
	require.NoError(t, db.Exec("ALTER TABLE webhook_deliveries ADD COLUMN claim_expires_at DATETIME").Error)
	require.NoError(t, db.Exec("CREATE INDEX idx_webhook_deliveries_claim_expires_at ON webhook_deliveries(claim_expires_at)").Error)

	migration := VersionedMigration{Driver: "mysql", Version: 3, Name: "webhook_delivery_claim_expires_at"}
	require.True(t, skipAlreadyAppliedMigrationStatement(db, migration, "ALTER TABLE webhook_deliveries ADD COLUMN claim_expires_at DATETIME NULL"))
	require.True(t, skipAlreadyAppliedMigrationStatement(db, migration, "CREATE INDEX idx_webhook_deliveries_claim_expires_at ON webhook_deliveries(claim_expires_at)"))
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

func TestLoadVersionedMigrationsSupportsMySQLBaseline(t *testing.T) {
	migrations, err := LoadVersionedMigrations("mysql")
	require.NoError(t, err)
	require.Len(t, migrations, 5)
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
	require.Equal(t, "mysql", migrations[2].Driver)
}

func TestLoadVersionedMigrationsSupportsPostgresBaseline(t *testing.T) {
	migrations, err := LoadVersionedMigrations("postgresql")
	require.NoError(t, err)
	require.Len(t, migrations, 5)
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
	require.Equal(t, "postgres", migrations[2].Driver)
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
