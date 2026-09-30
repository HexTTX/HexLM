/******************************************************************************
 *  File: database/core/versioned_migrations_coverage_test.go
 *  Description: Supplementary coverage tests for versioned_migrations
 *
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-08-24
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
	"strings"
	"testing"

	"hexlm/database/models"

	"github.com/stretchr/testify/require"
)

func TestVersionedMigrationParsingAndDriverNormalization(t *testing.T) {
	version, name, err := parseMigrationFilename("000042_add_example.sql")
	require.NoError(t, err)
	require.EqualValues(t, 42, version)
	require.Equal(t, "add_example", name)
	for _, filename := range []string{"missing-extension", "bad_version_name.sql"} {
		_, _, err = parseMigrationFilename(filename)
		require.Error(t, err)
	}
	require.Equal(t, "mysql", normalizeMigrationDriver("MYSQL"))
	require.Equal(t, "postgres", normalizeMigrationDriver("postgresql"))
	require.Equal(t, "sqlite", normalizeMigrationDriver("unknown"))
	require.Equal(t, []string{"CREATE TABLE example (id INTEGER)", "CREATE INDEX idx_example_id ON example(id)"}, splitMigrationStatements("-- comment\nCREATE TABLE example (id INTEGER);\n-- comment\nCREATE INDEX idx_example_id ON example(id);"))
}

func TestApplyPendingVersionedMigrationsHandlesExistingRecords(t *testing.T) {
	db := setupVersionedMigrationTestDB(t)
	require.NoError(t, db.AutoMigrate(&SchemaMigration{}))

	migration := VersionedMigration{Version: 900, Name: "test", Driver: "sqlite", SQL: ""}
	migration.Checksum = migrationChecksum(migration.SQL)
	require.NoError(t, db.Create(&SchemaMigration{Version: migration.Version, Name: migration.Name, Checksum: migration.Checksum}).Error)
	require.NoError(t, applyPendingVersionedMigrations(db, []VersionedMigration{migration}, "sqlite"))

	migration.Checksum = "changed"
	require.ErrorContains(t, applyPendingVersionedMigrations(db, []VersionedMigration{migration}, "sqlite"), "checksum mismatch")

	newMigration := VersionedMigration{Version: 901, Name: "empty", Driver: "sqlite"}
	require.NoError(t, applyPendingVersionedMigrations(db, []VersionedMigration{newMigration}, "sqlite"))
	var applied SchemaMigration
	require.NoError(t, db.First(&applied, "version = ?", newMigration.Version).Error)
	require.Equal(t, newMigration.Name, applied.Name)
}

func TestRecentMigrationSkippersHandleAutoMigratedAndMissingSchemas(t *testing.T) {
	db := setupVersionedMigrationTestDB(t)
	require.NoError(t, db.AutoMigrate(&models.AppFileCleanupTask{}, &models.MCPToken{}))
	require.NoError(t, db.Exec("CREATE TABLE verification_code_delivery_locks (app_id TEXT, type TEXT, target TEXT)").Error)

	tests := []struct {
		name      string
		migration VersionedMigration
		statement string
		wantSkip  bool
	}{
		{name: "cleanup resource key", migration: VersionedMigration{Version: 40}, statement: "ALTER TABLE app_file_cleanup_tasks ADD COLUMN resource_key TEXT", wantSkip: true},
		{name: "verification lock table", migration: VersionedMigration{Version: 38}, statement: "CREATE TABLE verification_code_delivery_locks (id INTEGER)", wantSkip: true},
		{name: "dropped verification codes", migration: VersionedMigration{Version: 38}, statement: "ALTER TABLE verification_codes ADD COLUMN status TEXT", wantSkip: true},
		{name: "stale settings without system configs", migration: VersionedMigration{Version: 72}, statement: "DELETE FROM system_configs WHERE key IN ('challenge_scenes')", wantSkip: true},
		{name: "app version cleanup", migration: VersionedMigration{Version: 39}, statement: "DELETE FROM app_versions WHERE version_code = 0", wantSkip: true},
		{name: "mcp token owner", migration: VersionedMigration{Version: 35}, statement: "ALTER TABLE mcp_tokens ADD COLUMN owner_type TEXT", wantSkip: true},
		{name: "mcp token table", migration: VersionedMigration{Version: 34}, statement: "CREATE TABLE mcp_tokens (id TEXT)", wantSkip: true},
		{name: "promotion code column", migration: VersionedMigration{Version: 33}, statement: "ALTER TABLE promotions ADD COLUMN code TEXT", wantSkip: true},
		{name: "promotion code index", migration: VersionedMigration{Version: 33}, statement: "CREATE UNIQUE INDEX idx_promotions_app_code ON promotions(app_id, code)", wantSkip: true},
		{name: "legacy product quantity", migration: VersionedMigration{Version: 32}, statement: "ALTER TABLE products ADD COLUMN max_quantity_per_order INTEGER", wantSkip: true},
		{name: "unsupported statement", migration: VersionedMigration{Version: 40}, statement: "SELECT 1", wantSkip: false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			normalized := strings.ToLower(strings.Join(strings.Fields(tt.statement), " "))
			require.Equal(t, tt.wantSkip, skipAlreadyAppliedMigrationStatement(db, tt.migration, tt.statement))
			require.Equal(t, tt.wantSkip, skipMigrationStatementByVersion(db, tt.migration, normalized))
		})
	}

	require.False(t, skipMigration8Statement(db, VersionedMigration{Version: 8, Driver: "sqlite"}, "CREATE INDEX idx_app_file_cleanup_tasks_due ON app_file_cleanup_tasks(due_at)"))
	require.False(t, skipMigrationStatementByVersion(db, VersionedMigration{Version: 999}, "SELECT 1"))
}
