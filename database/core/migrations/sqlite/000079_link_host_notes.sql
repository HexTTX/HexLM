-- Owners keep a note on each hosted link; terminals never receive it.
-- AutoMigrate may already have added the column; the statement is skipped then.
ALTER TABLE link_host_entries ADD COLUMN note VARCHAR(255) NOT NULL DEFAULT '';
