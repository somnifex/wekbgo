-- Add chat_history_config JSONB column to tenants table
ALTER TABLE tenants ADD COLUMN IF NOT EXISTS chat_history_config JSONB;

-- Add retrieval_config JSONB column to tenants table
ALTER TABLE tenants ADD COLUMN IF NOT EXISTS retrieval_config JSONB;
