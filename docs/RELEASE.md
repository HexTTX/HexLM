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

`TestReleaseFactsStayInSync` verifies the runtime version, frontend version, bundled changelog, public changelog, and single `latest` tag invariant.

## Recommended Release Order

1. Run version cruise from the current release anchor.
2. Ask the release owner to approve the version and changelog contents.
3. Update release facts and changelog files.
4. Run `make release-preflight`.
5. Commit the release changes.
6. Create the explicit tag with `git tag vX.Y.Z`.
7. Push the commit and tag.
8. Confirm the GitHub release workflow completes and publishes assets.

## Manual Gates

Some release checks depend on the operator environment and cannot be treated as passed by local preflight alone.

| Gate | Required evidence |
| --- | --- |
| Docker image build | Docker-capable machine builds the image successfully |
| SQLite Compose startup | `deploy/compose/docker-compose.sqlite.yml` starts and health check responds |
| MySQL Compose startup | `deploy/compose/docker-compose.yml` starts with valid MySQL configuration |
| Deployment secrets | `.env` values are generated for the target environment and are not committed |
| Backup and rollback | Release owner confirms backup location and rollback plan |
| External payment channels | Release owner confirms sandbox or production channel credentials as appropriate |

If a manual gate cannot be completed on the current machine, record the blocker and complete it on a suitable environment before treating the release as fully cleared.
