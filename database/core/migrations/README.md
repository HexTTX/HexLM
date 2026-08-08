# Database Migrations

HexLM uses two complementary schema-change mechanisms. This document defines
**who does what**, so schema changes go through the right path and do not
silently lose data.

## The two mechanisms

| Mechanism | Where | When it runs | Safe for |
| --- | --- | --- | --- |
| **GORM AutoMigrate** | `database/core/database.go` (`InitDatabase`) | Every startup, unless `auto_migrate: false` | Adding tables, adding columns, adding indexes |
| **Versioned SQL migrations** | `migrations/<driver>/NNNNNN_name.sql` + `internal/tools/dbmigrate` | Manually via `dbmigrate` (production); status checked (not applied) at startup | Removing columns, changing column types, renaming, constraints, data backfill |

The split exists because GORM `AutoMigrate` is intentionally additive-only.
Operations that drop or rewrite columns are **not safe** to run unconditionally
on every startup — they need a versioned, checksummed, one-shot migration that
runs once and is recorded in `schema_migrations`.

## Rules for schema changes

### Adding a table or column

1. Add the field to the model in `database/models/`.
2. GORM `AutoMigrate` picks it up on the next startup. No migration file needed.

### Removing a column, changing a type, renaming, adding a constraint

1. **Do not** rely on `AutoMigrate` — it will not perform the change, or worse,
   it may add the new column without removing the old one, leaving stale state.
2. Create a versioned SQL migration:
   - File: `migrations/<sqlite|mysql|postgres>/NNNNNN_short_name.sql`
   - `NNNNNN` is a zero-padded version, strictly higher than the last one.
   - Keep statements `;`-separated. Line comments (`--`) are stripped.
3. The checksum is computed from the file content; editing an already-applied
   migration triggers a checksum mismatch error at startup.
4. Production applies migrations with `go run ./internal/tools/dbmigrate`
   **before** starting the new binary. Startup only checks (does not apply)
   versioned migrations and warns if any are pending.

Local tests validate embedded migration resources and SQLite behavior. Running
the equivalent `dbmigrate` flow against real MySQL and PostgreSQL remains a
deployment-environment gate before release.

### Data backfill or one-shot transform

Use a versioned SQL migration for the data change, or a startup migration in
`internal/bootstrap/migrations.go` (which is idempotent and safe to repeat).
Prefer the SQL migration if the transform is driver-specific.

## Pre-migration backup

Before `AutoMigrate` runs, `BackupDatabaseBeforeMigration` snapshots the SQLite
file to `data/backups/pre-migration-<timestamp>.db`. MySQL and PostgreSQL rely on
an external dump strategy (`mysqldump` or `pg_dump`; see `docs/RELEASE.md`,
Upgrade Flow). Backups are best-effort and never block startup.

## Migration history

`migrations/<driver>/000001_baseline.sql` captures the initial schema.
`000002_unique_order_payment_no.sql` is the first incremental migration and is
present for SQLite, MySQL, and PostgreSQL. The current latest migration is
`000030_product_card_fulfillment_contract.sql`. Migrations `000019` through
`000027` cover cloud-storage uniqueness, cloud-config key integrity, cloud-push
target contracts, cloud-function trigger contracts, payment-limit reservations,
refund reconciliation, payment-channel tenant scope, manual fulfillment
reconciliation, and canonical paid-at timestamps. Migrations `000028` through
`000030` add permanent and unlimited entitlement storage, then freeze the
product-to-card contract and reconcile legacy supply-order snapshots. Keep the
sequence and checksums aligned across supported drivers when adding the next
migration.
