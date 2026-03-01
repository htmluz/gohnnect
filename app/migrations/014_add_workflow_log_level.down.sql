-- 014: add log_level column to workflow tables (down)
ALTER TABLE workflow          DROP COLUMN IF EXISTS log_level;
ALTER TABLE workflow_staging  DROP COLUMN IF EXISTS log_level;
ALTER TABLE workflow_historic DROP COLUMN IF EXISTS log_level;
