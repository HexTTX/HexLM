-- Store notices replace the shop announcements under the data model's name. Uploaded contact
-- pictures now have addresses without the line in them, so nothing is carried over.
-- AutoMigrate may already have created store_notices; the CREATE statement is a no-op then.
DROP TABLE IF EXISTS shop_announcements;
CREATE TABLE IF NOT EXISTS store_notices (
    app_id VARCHAR(36) PRIMARY KEY,
    created_at TIMESTAMP WITH TIME ZONE,
    updated_at TIMESTAMP WITH TIME ZONE,
    enabled BOOLEAN NOT NULL DEFAULT false,
    title VARCHAR(200) NOT NULL DEFAULT '',
    content TEXT,
    contact_enabled BOOLEAN NOT NULL DEFAULT false,
    contact_mode VARCHAR(16) NOT NULL DEFAULT 'link',
    contact_label VARCHAR(50) NOT NULL DEFAULT '',
    contact_value VARCHAR(500) NOT NULL DEFAULT '',
    updated_by VARCHAR(36) NOT NULL DEFAULT ''
);
