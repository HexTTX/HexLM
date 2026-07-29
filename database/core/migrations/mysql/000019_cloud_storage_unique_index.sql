DELETE duplicate
FROM cloud_storage AS duplicate
INNER JOIN cloud_storage AS retained
    ON duplicate.user_id = retained.user_id
    AND duplicate.app_id = retained.app_id
    AND duplicate.path = retained.path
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

CREATE UNIQUE INDEX idx_cloud_storage_owner_app_path
ON cloud_storage(user_id, app_id, path);
