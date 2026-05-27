package core

import (
	"testing"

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

func TestApplyVersionedMigrationsCreatesBaseline(t *testing.T) {
	db := setupVersionedMigrationTestDB(t)

	require.NoError(t, ApplyVersionedMigrations(db, "sqlite"))

	var records []SchemaMigration
	require.NoError(t, db.Order("version ASC").Find(&records).Error)
	require.Len(t, records, 1)
	require.EqualValues(t, 1, records[0].Version)
	require.Equal(t, "baseline", records[0].Name)
	require.NotEmpty(t, records[0].Checksum)
	require.False(t, records[0].AppliedAt.IsZero())
}

func TestApplyVersionedMigrationsIsIdempotent(t *testing.T) {
	db := setupVersionedMigrationTestDB(t)

	require.NoError(t, ApplyVersionedMigrations(db, "sqlite"))
	require.NoError(t, ApplyVersionedMigrations(db, "sqlite"))

	var count int64
	require.NoError(t, db.Model(&SchemaMigration{}).Where("version = ?", 1).Count(&count).Error)
	require.EqualValues(t, 1, count)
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
	require.Len(t, migrations, 1)
	require.EqualValues(t, 1, migrations[0].Version)
	require.Equal(t, "baseline", migrations[0].Name)
	require.Equal(t, "mysql", migrations[0].Driver)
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
