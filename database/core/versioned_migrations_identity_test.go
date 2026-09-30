package core

import (
	"strings"
	"testing"
	"time"

	"hexlm/database/models"

	"github.com/stretchr/testify/require"
)

var identityTables = []string{"end_users", "credentials", "entitlements", "enforcement_records", "redeem_codes", "coin_spends"}

var identityUniqueIndexes = []string{
	"idx_credentials_end_user", "idx_credentials_app_user_name", "idx_credentials_app_card", "idx_credentials_app_dog",
	"idx_credentials_app_email", "idx_credentials_app_phone", "idx_entitlements_end_user", "idx_redeem_codes_code_hash",
	"idx_coin_spends_op",
}

var identityModels = []any{
	&models.EndUser{}, &models.Credential{}, &models.OAuthBinding{}, &models.Entitlement{}, &models.EnforcementRecord{}, &models.RedeemCode{}, &models.CoinSpend{},
}

func identityMigrationFor(t *testing.T, driver string) VersionedMigration {
	t.Helper()
	migrations, err := LoadVersionedMigrations(driver)
	require.NoError(t, err)
	require.Len(t, migrations, expectedMigrationCount)
	migration := migrations[54]
	require.EqualValues(t, 55, migration.Version)
	require.Equal(t, "identity_tables", migration.Name)
	return migration
}

func TestIdentityMigrationIsDefinedForAllDrivers(t *testing.T) {
	for _, driver := range []string{"sqlite", "mysql", "postgres"} {
		t.Run(driver, func(t *testing.T) {
			migration := identityMigrationFor(t, driver)
			for _, table := range identityTables {
				require.Contains(t, migration.SQL, "CREATE TABLE IF NOT EXISTS "+table+" (")
			}
			for _, index := range identityUniqueIndexes {
				if driver == "mysql" {
					// MySQL has no CREATE INDEX IF NOT EXISTS, so the index sits inside CREATE TABLE.
					require.Contains(t, migration.SQL, "UNIQUE INDEX "+index+" (", index)
				} else {
					require.Contains(t, migration.SQL, "CREATE UNIQUE INDEX IF NOT EXISTS "+index+" ON ", index)
				}
			}
			require.False(t, strings.Contains(migration.SQL, "card_code"), "no column may hold a plaintext card number")
		})
	}
}

func TestIdentityMigrationCreatesTablesTheModelsCanUse(t *testing.T) {
	db := setupVersionedMigrationTestDB(t)
	require.NoError(t, db.AutoMigrate(&SchemaMigration{}))
	require.NoError(t, applySQLiteVersionedMigrationForTest(db, identityMigrationFor(t, "sqlite")))
	// A later AutoMigrate on the migrated tables must not fail.
	require.NoError(t, db.AutoMigrate(identityModels...))

	now := time.Now()
	for _, id := range []string{"user-1", "user-2"} {
		require.NoError(t, db.Create(&models.EndUser{EndUserID: id, AppID: "line-1", Mode: models.EndUserModeOneCard, CreatedAt: now}).Error)
	}
	card1, card2 := "hash-1", "hash-2"
	first := models.Credential{CredentialID: "cred-1", AppID: "line-1", EndUserID: "user-1", CreatedAt: now, UpdatedAt: now, CardNumber: &card1}
	require.NoError(t, db.Create(&first).Error)
	// Absent user names, emails and phones are NULL and never collide with each other.
	second := models.Credential{CredentialID: "cred-2", AppID: "line-1", EndUserID: "user-2", CreatedAt: now, UpdatedAt: now, CardNumber: &card2}
	require.NoError(t, db.Create(&second).Error)
	clash := models.Credential{CredentialID: "cred-3", AppID: "line-1", EndUserID: "user-3", CreatedAt: now, UpdatedAt: now, CardNumber: &card1}
	require.Error(t, db.Create(&clash).Error, "a card binds one identity per line")
	clash.AppID, clash.CredentialID = "line-2", "cred-4"
	require.NoError(t, db.Create(&clash).Error, "another line may hold the same card hash")

	require.NoError(t, db.Create(&models.RedeemCode{
		RedeemCodeID: "rc-1", PurchaseID: "p-1", AppID: "line-1", CodeHash: "h", Kind: models.RedeemCodeKindPaid, CreatedAt: now, ExpiresAt: now.Add(time.Hour),
	}).Error)
	require.Error(t, db.Create(&models.RedeemCode{
		RedeemCodeID: "rc-2", PurchaseID: "p-1", AppID: "line-1", CodeHash: "h", Kind: models.RedeemCodeKindPaid, CreatedAt: now, ExpiresAt: now.Add(time.Hour),
	}).Error, "code hashes are unique")

	spender := "user-1"
	spend := models.CoinSpend{SpendID: "s-1", EndUserID: &spender, AppID: "line-1", OpID: "op-1", Amount: 5, CreatedAt: now}
	require.NoError(t, db.Create(&spend).Error)
	spend.SpendID = "s-2"
	require.Error(t, db.Create(&spend).Error, "one spend per identity, line and operation")
}

func TestIdentityMigrationIsANoOpAfterAutoMigrate(t *testing.T) {
	db := setupVersionedMigrationTestDB(t)
	require.NoError(t, db.AutoMigrate(&SchemaMigration{}))
	require.NoError(t, db.AutoMigrate(identityModels...))
	require.NoError(t, db.Create(&models.EndUser{EndUserID: "user-1", AppID: "line-1", Mode: models.EndUserModeAccount, CreatedAt: time.Now()}).Error)

	require.NoError(t, applySQLiteVersionedMigrationForTest(db, identityMigrationFor(t, "sqlite")))
	var count int64
	require.NoError(t, db.Model(&models.EndUser{}).Count(&count).Error)
	require.EqualValues(t, 1, count)
	for _, index := range identityUniqueIndexes {
		table := strings.SplitN(strings.TrimPrefix(index, "idx_"), "_", 2)[0]
		switch table {
		case "redeem":
			table = "redeem_codes"
		case "coin":
			table = "coin_spends"
		}
		require.True(t, db.Migrator().HasIndex(table, index), index)
	}
}
