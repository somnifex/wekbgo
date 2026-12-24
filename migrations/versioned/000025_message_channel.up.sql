-- Migration: 000025_message_channel
-- Description: Add channel column to knowledge to track the source channel (web, api, etc.)
DO $$ BEGIN RAISE NOTICE '[Migration 000025] Adding channel column to knowledges'; END $$;

ALTER TABLE knowledges ADD COLUMN IF NOT EXISTS channel VARCHAR(50) NOT NULL DEFAULT 'web';
COMMENT ON COLUMN knowledges.channel IS 'Source channel of the knowledge: web, api, etc.';

DO $$ BEGIN RAISE NOTICE '[Migration 000025] channel column added to knowledges successfully'; END $$;
