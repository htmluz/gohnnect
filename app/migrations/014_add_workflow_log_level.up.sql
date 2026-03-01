-- 014: add log_level column to workflow tables
-- Default is empty string (INHERIT = use DEBUG, i.e. log everything).
ALTER TABLE workflow         ADD COLUMN IF NOT EXISTS log_level VARCHAR NOT NULL DEFAULT '';
ALTER TABLE workflow_staging ADD COLUMN IF NOT EXISTS log_level VARCHAR NOT NULL DEFAULT '';
ALTER TABLE workflow_historic ADD COLUMN IF NOT EXISTS log_level VARCHAR NOT NULL DEFAULT '';
