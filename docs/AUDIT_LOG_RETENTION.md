# Authentication Audit Log Retention

HexLM stores client login and registration audit entries in `login_logs` and `register_logs`. The application periodically removes rows older than the configured window.

```yaml
audit_log:
    retention_days: 90
    cleanup_interval: 86400
```

- `retention_days`: positive values define the retention window. `0` uses the default of 90 days; a negative value disables cleanup.
- `cleanup_interval`: seconds between cleanup passes. Non-positive values use 24 hours.
- Environment overrides: `AUDIT_LOG_RETENTION_DAYS` and `AUDIT_LOG_CLEANUP_INTERVAL`.

The cleanup uses a transaction and only removes rows older than the cutoff. Choose a window that satisfies the deployment's audit and compliance requirements before enabling a shorter policy.
