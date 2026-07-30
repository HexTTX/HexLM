ALTER TABLE cloud_pushes ADD COLUMN failure_reason VARCHAR(64) NOT NULL DEFAULT '';

UPDATE cloud_pushes
SET status = 'failed', failure_reason = 'unsupported_target_type', updated_at = CURRENT_TIMESTAMP
WHERE target_type = 'tag'
    AND deleted_at IS NULL
    AND status <> 'cancelled'
    AND (status <> 'failed' OR failure_reason <> 'unsupported_target_type');
