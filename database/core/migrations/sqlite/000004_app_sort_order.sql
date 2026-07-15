ALTER TABLE apps
ADD COLUMN sort_order INTEGER NOT NULL DEFAULT 0;

CREATE INDEX idx_apps_user_sort_order
ON apps(user_id, sort_order, created_at);
