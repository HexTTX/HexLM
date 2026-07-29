DELETE FROM cloud_storage
WHERE id IN (
    SELECT id
    FROM (
        SELECT id,
            ROW_NUMBER() OVER (
                PARTITION BY user_id, app_id, path
                ORDER BY
                    CASE WHEN deleted_at IS NULL THEN 0 ELSE 1 END,
                    updated_at DESC,
                    created_at DESC,
                    id DESC
            ) AS duplicate_rank
        FROM cloud_storage
    ) AS ranked
    WHERE duplicate_rank > 1
);

CREATE UNIQUE INDEX idx_cloud_storage_owner_app_path
ON cloud_storage(user_id, app_id, path);
