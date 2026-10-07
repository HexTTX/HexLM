-- Data hosting keeps files people upload, sealed on this server's disk, instead of indexing a folder:
-- the old storage index goes with its pending cleanup tasks, with no data to carry over; each line
-- gets an optional quota per person, and each identity its files.
DROP TABLE IF EXISTS cloud_storage;
DELETE FROM app_file_cleanup_tasks WHERE resource_type IN ('cloud_storage', 'cloud_storage_file');
CREATE TABLE IF NOT EXISTS data_host_cfgs (
    app_id VARCHAR(36) PRIMARY KEY,
    per_user_bytes BIGINT NOT NULL,
    updated_at TIMESTAMP WITH TIME ZONE NOT NULL,
    updated_by VARCHAR(36) NOT NULL DEFAULT ''
);
CREATE TABLE IF NOT EXISTS data_host_objects (
    object_id VARCHAR(36) PRIMARY KEY,
    app_id VARCHAR(36) NOT NULL,
    end_user_id VARCHAR(36) NOT NULL,
    object_key VARCHAR(128) NOT NULL,
    size_bytes BIGINT NOT NULL,
    uploaded_at TIMESTAMP WITH TIME ZONE NOT NULL
);
CREATE UNIQUE INDEX IF NOT EXISTS idx_data_host_objects_owner_key ON data_host_objects(app_id, end_user_id, object_key);
