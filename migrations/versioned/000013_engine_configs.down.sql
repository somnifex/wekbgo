-- Rollback engine config columns
ALTER TABLE tenants DROP COLUMN IF EXISTS parser_engine_config;
