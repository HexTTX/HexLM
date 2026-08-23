DELETE duplicate
FROM app_versions AS duplicate
INNER JOIN app_versions AS retained
    ON duplicate.app_id = retained.app_id
    AND duplicate.version = retained.version
    AND (
        (duplicate.deleted_at IS NOT NULL AND retained.deleted_at IS NULL)
        OR (
            (
                (duplicate.deleted_at IS NULL AND retained.deleted_at IS NULL)
                OR (duplicate.deleted_at IS NOT NULL AND retained.deleted_at IS NOT NULL)
            )
            AND (
                duplicate.updated_at < retained.updated_at
                OR (duplicate.updated_at = retained.updated_at AND duplicate.created_at < retained.created_at)
                OR (duplicate.updated_at = retained.updated_at AND duplicate.created_at = retained.created_at AND duplicate.id < retained.id)
            )
        )
    );

CREATE UNIQUE INDEX idx_app_versions_app_version
ON app_versions(app_id, version);
