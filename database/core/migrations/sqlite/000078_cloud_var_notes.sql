-- Owners keep a note on each line cloud variable; terminals never receive it.
-- AutoMigrate may already have added the column; the statement is skipped then.
ALTER TABLE cloud_var_entries ADD COLUMN note VARCHAR(255) NOT NULL DEFAULT '';
