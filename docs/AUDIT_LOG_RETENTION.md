# Authentication Audit Log & Retention Maintenance

HexLM stores terminal login audit entries in `login_logs` (indexed on `created_at` via `idx_login_logs_created_at`). The `login_log_retention` scheduler runs daily to prune expired rows and keep SQLite storage bounded.

```yaml
audit_log:
    retention_days: 90
    cleanup_interval: 86400
```

- `retention_days`: positive values define the `login_logs` retention window. `0` uses the default of 90 days; a negative value disables `login_logs` deletion.
- `cleanup_interval`: seconds between cleanup passes. Non-positive values use 24 hours.
- Environment overrides: `AUDIT_LOG_RETENTION_DAYS` and `AUDIT_LOG_CLEANUP_INTERVAL`.

## What each retention pass executes

1. **Boot nonce cleanup**: drops `boot_nonces` older than `terminal_auth.boot_window_hours` (default 48h), independent of `retention_days`.
2. **Stale device-chain cleanup**: removes expired or revoked `reissue_credentials` older than 90 days (indexed on `expires_at`), preventing unbounded chain growth across monthly renewals.
3. **Chunked `login_logs` deletion**: deletes rows older than the configured cutoff in **2,000-row chunks**, acquiring and releasing the SQLite write admission gate between chunks so live traffic is not starved. If live traffic claims the gate after partial progress, the pass yields cleanly and resumes on the next run.
4. **SQLite incremental storage maintenance**: on SQLite deployments, runs `PRAGMA incremental_vacuum(500)` and a non-blocking `PRAGMA wal_checkpoint(PASSIVE)` so freed pages and WAL frames are reclaimed gradually without blocking online requests.

Choose a retention window that satisfies your deployment's audit and compliance requirements before shortening `retention_days`.
