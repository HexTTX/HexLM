# HexLM Release Checklist

This document defines the release preflight flow for HexLM. It is intentionally non-destructive: the preflight command never commits, tags, pushes, publishes releases, or changes runtime data.

## Preflight Command

Run from the repository root:

```bash
make release-preflight
```

The target runs:

1. `npm run build` in `frontend`
2. `go test ./...` and `(cd sdk/go && go test ./...)`
3. `npm run test -- --run --maxWorkers=1 --no-file-parallelism` in `frontend`
4. `go test ./api -run TestReleaseFactsStayInSync -count=1`
5. `golangci-lint run --enable-only depguard ./api/...` (`make lint-api-boundaries`)
6. `git diff --check`

If `make` is unavailable on the current machine, run the same commands manually in the listed order.

## Release Fact Sources

Keep these files synchronized before release owner review:

| Fact | Source |
| --- | --- |
| Runtime version | `api/system_about.go` |
| Runtime build date | `api/system_about.go` |
| Runtime build number | `api/system_about.go` |
| Frontend version | `frontend/package.json` |
| Example app version | `deploy/config/config.example.yaml` (`app.version`) |
| Asset helper reference | `assets/README.md` (`deploy/deploy.sh` reference check) |
| Bundled user changelog | `assets/changelogs.json` |
| Public repository changelog | `docs/CHANGELOG.md` |
| Release tag | `vX.Y.Z` |
| Compose & env release pins | `deploy/compose/docker-compose*.yml`, `deploy/env/.env*.example`, `deploy/deploy.sh` fallback tag |
| Release workflow | `.github/workflows/release.yml`, `.gitea/workflows/release.yml` |
| SDK version | `sdk/go/hexlm/config.go`, `sdk/cpp/src/session/client.h`, `sdk/cpp/CMakeLists.txt`, `sdk/csharp/src/HexLM.Sdk/HexLM.Sdk.csproj`, `sdk/python/src/hexlm/__init__.py`, `sdk/python/pyproject.toml`, `api/system_docs_sdk.go` |

`TestReleaseFactsStayInSync` verifies the runtime version, frontend version, example app version, assets helper reference, bundled changelog, public changelog, and single `latest` tag invariant. `TestSDKVersionsAgree` verifies all six SDK source declarations match, `TestSDKPageVersionIsTheVersionTheSDKsShip` verifies `api/system_docs_sdk.go`, and `TestDeploymentAssetsPinReleaseImageInsteadOfLatest` verifies all deployment templates.

## SDK Archives

Every GitHub release also publishes the four client SDKs. The release workflow first runs
`.github/workflows/sdk.yml` on Windows: it builds and tests the C++ core in both bitnesses, the
C# wrapper on .NET 8 (x64) and .NET Framework (x86), and the Python wrapper on Python 3.10
(x86 and x64) and 3.13 against the real terminal test server, then `sdk/package.py` packs
`hexlm-sdk-<language>-<version>.zip` for `go`, `cpp`, `csharp` and `python`. The release job
adds them to `SHA256SUMS.txt` and to the download table. The same workflow runs on pull
requests that touch the SDKs, the protocol, or the terminal server packages.

The SDK version is independent of the server version. When it changes:

1. Update all seven declarations listed above (the six SDK files plus `api/system_docs_sdk.go`);
   `TestSDKVersionsAgree`, `TestSDKPageVersionIsTheVersionTheSDKsShip`, and `sdk/package.py`
   refuse a partial bump.
2. After the release commit is on `main`, tag the Go module so `go get` can resolve it:
   `git tag sdk/go/vA.B.C` and push the tag.

Gitea runners have no Windows, so releases published from Gitea carry the server archives only.

To build the SDK archives locally on Windows, run `sdk\cpp\build.cmd x64 release`,
`sdk\cpp\build.cmd x86 release`, then `sdk\csharp\build.cmd` and `sdk\python\build.cmd` with
`SKIP_NATIVE=1`, and finally `py -3 sdk\package.py --out dist`.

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
4. **Start the new binary.** On installed production deployments (`DB_AUTO_MIGRATE=false` by default), startup:
   - blocks `auto_migrate: true` unless security preflight bypass is explicitly configured,
   - runs idempotent startup data migrations where applicable,
   - checks versioned migration status and **fails startup** if any versioned migration is pending or has a checksum mismatch.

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
