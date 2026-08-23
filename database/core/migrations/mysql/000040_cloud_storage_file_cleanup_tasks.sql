ALTER TABLE app_file_cleanup_tasks ADD COLUMN resource_key VARCHAR(128) NOT NULL DEFAULT '';
ALTER TABLE app_file_cleanup_tasks ADD COLUMN resource_path VARCHAR(500) NOT NULL DEFAULT '';
ALTER TABLE cloud_storage ADD COLUMN delete_pending BOOLEAN NOT NULL DEFAULT FALSE;

DROP INDEX idx_app_file_cleanup_tasks_app_resource ON app_file_cleanup_tasks;
CREATE UNIQUE INDEX idx_app_file_cleanup_tasks_app_resource
ON app_file_cleanup_tasks(app_id, resource_type, resource_key);
