-- Grants an owner hands to an agent (JSON array of capability names); NULL reads as none.
ALTER TABLE agents ADD COLUMN granted_cfg TEXT;
