-- Migration: 000064_principal_model
-- Description: Tenant API principal configuration.

DO $$ BEGIN RAISE NOTICE '[Migration 000064] Adding tenant API principal config...'; END $$;

ALTER TABLE tenants
    ADD COLUMN IF NOT EXISTS api_principal_config JSONB;

DO $$ BEGIN RAISE NOTICE '[Migration 000064] tenant API principal config ready'; END $$;
