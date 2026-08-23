DELETE FROM app_versions
WHERE id IN (
    SELECT id
    FROM (
        SELECT id,
            ROW_NUMBER() OVER (
                PARTITION BY app_id, version
                ORDER BY
                    CASE WHEN deleted_at IS NULL THEN 0 ELSE 1 END,
                    updated_at DESC,
                    created_at DESC,
                    id DESC
            ) AS duplicate_rank
        FROM app_versions
    ) AS ranked
    WHERE duplicate_rank > 1
);

CREATE UNIQUE INDEX idx_app_versions_app_version
ON app_versions(app_id, version);
