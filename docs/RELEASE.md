# HexLM Release Checklist

This document defines the release preflight flow for HexLM. It is intentionally non-destructive: the preflight command never commits, tags, pushes, publishes releases, or changes runtime data.

## Preflight Command

Run from the repository root:

```bash
make release-preflight
```

The target runs:

1. `npm run build` in `frontend`
2. `go test ./...`
3. `npm run test -- --run` in `frontend`
4. `go test ./api -run TestReleaseFactsStayInSync -count=1`
5. `git diff --check`

If `make` is unavailable on the current machine, run the same commands manually in the listed order.

## Release Fact Sources

Keep these files synchronized before release owner review:

| Fact | Source |
| --- | --- |
| Runtime version | `api/system_about.go` |
| Runtime build date | `api/system_about.go` |
| Runtime build number | `api/system_about.go` |
| Frontend version | `frontend/package.json` |
| Bundled user changelog | `assets/changelogs.json` |
| Public repository changelog | `docs/CHANGELOG.md` |
| Release tag | `vX.Y.Z` |
| Release workflow | `.github/workflows/release.yml` |

`TestReleaseFactsStayInSync` verifies the runtime version, frontend version, bundled changelog, public changelog, OpenSpec anchor, and single `latest` tag invariant.

## Recommended Release Order

1. Run version cruise from the current release anchor.
2. Ask the release owner to approve the version and changelog contents.
3. Update release facts and changelog files.
4. Run `make release-preflight`.
5. Commit the release changes.
6. Create the explicit annotated tag with `git tag -a vX.Y.Z -m "HexLM X.Y.Z"`.
7. Push the commit and tag.
8. Confirm the GitHub release workflow completes and publishes assets.

Use annotated tags for official releases so the tag has a stable tagger,
message, and release audit trail. If the repository owner wants GitHub to show
`Verified` on release tags, configure GPG or SSH signing locally and create the
tag with `git tag -s` or Git's SSH signing mode. Avoid moving a published tag
after release assets have been generated.

## Manual Gates

Some release checks depend on the operator environment and cannot be treated as passed by local preflight alone.

| Gate | Required evidence |
| --- | --- |
| Docker image build | Docker-capable machine builds the image successfully |
| SQLite Compose startup | `deploy/compose/docker-compose.sqlite.yml` starts and health check responds |
| MySQL Compose startup | `deploy/compose/docker-compose.yml` starts with valid MySQL configuration |
| PostgreSQL Compose startup | `deploy/compose/docker-compose.postgres.yml` starts with valid PostgreSQL and Redis configuration |
| Deployment secrets | `.env` values are generated for the target environment and are not committed |
| Backup and rollback | Release owner confirms backup location and rollback plan |
| External payment channels | Release owner confirms sandbox or production channel credentials as appropriate |

If a manual gate cannot be completed on the current machine, record the blocker and complete it on a suitable environment before treating the release as fully cleared.

## Upgrade Flow

Releasing a new HexLM version and upgrading an existing deployment are
different operations. Release is about cutting a version; upgrade is about
moving a live database from an old schema to a new one without losing data.

### Before upgrading a deployment

1. **Back up the database.** HexLM creates an automatic pre-migration snapshot
   for SQLite (see `database/core/migrations/README.md`), but do not rely on it
   as the only copy. For SQLite, copy the `.db` file. For MySQL, run `mysqldump`;
   for PostgreSQL, run `pg_dump`.
2. **Stop the running instance** before replacing the binary.
3. **Review schema changes** in the target version's changelog. If a versioned
   SQL migration is required, apply it with `go run ./internal/tools/dbmigrate`
   against the target database **before** starting the new binary.
   Use `go run ./internal/tools/dbmigrate -check` to confirm the target
   database is already up to date.
4. **Start the new binary.** On startup it will:
   - run `AutoMigrate` (additive schema changes only),
   - run startup data migrations (idempotent),
   - check versioned migration status and warn if any are pending.

### Payment number uniqueness migration

`000002_unique_order_payment_no.sql` adds a uniqueness guard for non-empty
`orders.payment_no` values. This prevents one provider trade number from being
attached to multiple HexLM orders.

Before applying this migration, check for historical duplicates:

```sql
SELECT payment_no, COUNT(*)
FROM orders
WHERE payment_no IS NOT NULL AND payment_no != ''
GROUP BY payment_no
HAVING COUNT(*) > 1;
```

If the query returns rows, resolve the duplicated provider trade numbers before
running `go run ./internal/tools/dbmigrate`; otherwise the migration should fail
rather than silently choose a winner. Empty `payment_no` values for pending
orders remain allowed.

### If the upgrade fails

- The pre-migration backup is at `data/backups/pre-migration-<timestamp>.db`
  (SQLite). Restore it, restart the previous binary, and verify.
- For MySQL, restore from the dump taken before the upgrade.
- For PostgreSQL, restore from the `pg_dump` taken before the upgrade.
- Do **not** attempt to "fix" a half-migrated database by hand without a backup.

### Server database note

`AutoMigrate` runs with `DisableForeignKeyConstraintWhenMigrating: true`. This
keeps additive migrations safe but means destructive changes must go through a
versioned migration file, not rely on GORM.

## Migration responsibility split

See `database/core/migrations/README.md` for the authoritative rule on which
schema changes use `AutoMigrate` versus versioned SQL migrations.
