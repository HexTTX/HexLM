-- Drops the per-line status code mapping. Terminal statuses are one byte from a single
-- shared table now, so a line cannot renumber them. No data is kept.
DROP TABLE IF EXISTS error_code_mappings;
