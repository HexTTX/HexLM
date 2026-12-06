# Database Migrations

HexLM uses two complementary schema-change mechanisms. This document defines
**who does what**, so schema changes go through the right path and do not
silently lose data.

## The two mechanisms

| Mechanism | Where | When it runs | Safe for |
| --- | --- | --- | --- |
| **GORM AutoMigrate** | `database/core/database.go` (`InitDatabase`) | Initial install, or development/explicit opt-in (`auto_migrate: true`; defaults to `false`, and blocked on installed production deployments unless security preflight bypass is explicitly set) | Adding tables, adding columns, adding indexes |
| **Versioned SQL migrations** | `migrations/<driver>/NNNNNN_name.sql` + `internal/tools/dbmigrate` | Applied via `dbmigrate` (which runs SQLite pre-migration backup, schema initialization, and SQL migrations); startup fatally refuses to boot when `auto_migrate: false` and any versioned migration is pending or checksum-mismatched | Removing columns, changing column types, renaming, constraints, indexes, data backfill |

The split exists because GORM `AutoMigrate` is intentionally additive-only.
Operations that drop or rewrite columns are **not safe** to run unconditionally
on every startup — they need a versioned, checksummed, one-shot migration that
runs once and is recorded in `schema_migrations`.

## Rules for schema changes

### Adding a table or column

1. Add the field to the model in `database/models/`.
2. Add a corresponding versioned SQL migration across `sqlite`, `mysql`, and `postgres` so production deployments (`auto_migrate: false`) apply the change cleanly through `dbmigrate`.

### Removing a column, changing a type, renaming, adding a constraint

1. **Do not** rely on `AutoMigrate` — it will not perform the change, or worse,
   it may add the new column without removing the old one, leaving stale state.
2. Create a versioned SQL migration:
   - File: `migrations/<sqlite|mysql|postgres>/NNNNNN_short_name.sql`
   - `NNNNNN` is a zero-padded version, strictly higher than the last one.
   - Keep statements `;`-separated. Line comments (`--`) are stripped.
3. The checksum is computed from the file content; editing an already-applied
   migration triggers a checksum mismatch error at startup.
4. Production applies migrations with `go run ./internal/tools/dbmigrate` (or the
   Compose `--profile migration run --rm dbmigrate` job) **before** starting the
   new binary. With `auto_migrate: false` (the default), startup verifies all
   versioned migrations and **refuses to start** if any are pending or have
   mismatched checksums. On installed production deployments, setting
   `auto_migrate: true` is also blocked by `validateProductionAutoMigrateGate`
   unless security preflight bypass is explicitly configured.

Local tests validate embedded migration resources and SQLite behavior. Running
the equivalent `dbmigrate` flow against real MySQL and PostgreSQL remains a
deployment-environment gate before release.

### Data backfill or one-shot transform

Use a versioned SQL migration for the data change, or a startup migration in
`internal/bootstrap/migrations.go` (which is idempotent and safe to repeat).
Prefer the SQL migration if the transform is driver-specific.

## Pre-migration backup

Before migrations run, `BackupDatabaseBeforeMigration` /
`BackupDatabaseBeforeMigrationForDB` snapshots the SQLite file to
`data/backups/pre-migration-<timestamp>.db`. MySQL and PostgreSQL rely on an
external dump strategy (`mysqldump` or `pg_dump`; see `docs/RELEASE.md`,
Upgrade Flow). Backups are best-effort and never block startup.

## Migration history

`migrations/<driver>/000001_baseline.sql` captures the initial schema.
`000002_unique_order_payment_no.sql` is the first incremental migration and is
present for SQLite, MySQL, and PostgreSQL. The current latest migration is
`000107_invite_reward_trigger_purchase.sql` (107 versioned migrations aligned across SQLite,
MySQL, and PostgreSQL). Major milestones include the unified identity,
entitlement, device-chain, and binary terminal protocol tables (`000058`–`000080`),
commerce/payment/storefront/promotion/alert/level/appeal/enterprise-org schemas
(`000081`–`000102`), JWT keyrings (`000103`), console Passkey/TOTP MFA
credentials (`000104_console_mfa.sql`), hot-query retention/dashboard indexes
(`000105_hot_query_indexes.sql`), the `reissue_credentials(app_id, device_id, end_user_id)`
covering index (`000106_reissue_credentials_app_device_index.sql`), and
`invite_rewards.trigger_purchase_id` for refund clawback (`000107_invite_reward_trigger_purchase.sql`). Keep the sequence, `expectedMigrationCount`
in `versioned_migrations_test.go`, and driver parity aligned whenever adding a
new migration.
