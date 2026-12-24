-- Migration 000084: tenant memory_config column placeholder.
ALTER TABLE tenants ADD COLUMN IF NOT EXISTS memory_config JSONB;
