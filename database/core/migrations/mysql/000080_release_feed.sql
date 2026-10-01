-- Signed manifests reach terminals. Lines keep the owner's code signing key; versions remember the
-- key they were published under and the lowest version code their package installs over, and
-- version numbers are unique per platform instead of per line.
-- AutoMigrate may already have made the columns and the new index; those statements are skipped
-- then. MySQL cannot say IF EXISTS for either index, so they are checked first as well.
ALTER TABLE apps ADD COLUMN code_sign_key VARCHAR(64) NOT NULL DEFAULT '';
ALTER TABLE versions ADD COLUMN code_sign_fp VARCHAR(32) NOT NULL DEFAULT '';
ALTER TABLE versions ADD COLUMN min_version_code BIGINT NOT NULL DEFAULT 0;
ALTER TABLE versions DROP COLUMN min_version;
DROP INDEX idx_versions_app_number ON versions;
CREATE UNIQUE INDEX idx_versions_app_platform_number ON versions (app_id, platform, version_number);
