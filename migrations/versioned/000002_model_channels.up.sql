CREATE TABLE IF NOT EXISTS model_channels (
    id varchar(64) PRIMARY KEY,
    name varchar(255) NOT NULL,
    provider varchar(100) NOT NULL,
    source varchar(16) NOT NULL CHECK (source IN ('remote','local')),
    base_url text NOT NULL DEFAULT '',
    interface_type text NOT NULL DEFAULT '',
    extra_config jsonb,
    secrets text NOT NULL DEFAULT '',
    status varchar(16) NOT NULL CHECK (status IN ('active','disabled')),
    is_builtin boolean NOT NULL DEFAULT false,
    managed_by varchar(32) NOT NULL DEFAULT '',
    created_at timestamptz DEFAULT now(),
    updated_at timestamptz DEFAULT now(),
    deleted_at timestamptz
);
CREATE UNIQUE INDEX IF NOT EXISTS idx_model_channels_name ON model_channels (lower(name)) WHERE deleted_at IS NULL;

ALTER TABLE models ADD COLUMN IF NOT EXISTS channel_id varchar(64);

WITH model_extracted AS (
    SELECT
        m.id AS model_id,
        m.type AS model_type,
        m.name AS model_name,
        m.is_builtin,
        m.managed_by,
        m.created_at,
        m.updated_at,
        m.deleted_at,
        CASE WHEN m.source = 'local' THEN 'local' ELSE 'remote' END AS ch_source,
        CASE
            WHEN m.source = 'local' THEN 'ollama'
            ELSE COALESCE(NULLIF(btrim(m.parameters->>'provider'), ''), 'generic')
        END AS ch_provider,
        CASE
            WHEN m.source = 'local' THEN ''
            ELSE COALESCE(btrim(m.parameters->>'base_url'), '')
        END AS ch_base_url,
        CASE
            WHEN m.source = 'local' THEN 'ollama'
            ELSE COALESCE(btrim(m.parameters->>'interface_type'), '')
        END AS ch_interface_type,
        CASE
            WHEN m.source = 'local' THEN NULL::jsonb
            ELSE NULLIF(
                COALESCE(m.parameters->'extra_config', '{}'::jsonb)
                - 'api'
                - 'remote_model_name'
                - 'thinking_control'
                - 'keep_alive'
                - 'score_scale'
                - 'truncate_prompt_tokens'
                - 'instruction',
                '{}'::jsonb
            )
        END AS ch_extra_config,
        CASE
            WHEN m.source = 'local' THEN ''
            WHEN COALESCE(m.parameters->>'api_key', '') = ''
                 AND COALESCE(m.parameters->>'app_secret', '') = ''
                 AND (m.parameters->'custom_headers' IS NULL OR m.parameters->'custom_headers' = '{}'::jsonb OR jsonb_typeof(m.parameters->'custom_headers') <> 'object')
            THEN ''
            ELSE jsonb_strip_nulls(jsonb_build_object(
                'api_key', COALESCE(m.parameters->>'api_key', ''),
                'app_secret', COALESCE(m.parameters->>'app_secret', ''),
                'custom_headers', CASE WHEN jsonb_typeof(m.parameters->'custom_headers') = 'object' AND m.parameters->'custom_headers' <> '{}'::jsonb THEN m.parameters->'custom_headers' ELSE NULL END
            ))::text
        END AS ch_secrets
    FROM models m
    WHERE m.channel_id IS NULL
),
model_slotted AS (
    SELECT
        e.*,
        CASE
            WHEN e.deleted_at IS NULL THEN
                row_number() OVER (
                    PARTITION BY
                        e.ch_source, e.ch_provider, e.ch_base_url, e.ch_interface_type,
                        COALESCE(e.ch_extra_config::text, ''), e.ch_secrets, e.is_builtin, e.managed_by,
                        e.model_type, e.model_name
                    ORDER BY e.created_at, e.model_id
                )
            ELSE 1
        END AS dup_slot
    FROM model_extracted e
),
channel_groups AS (
    SELECT
        s.ch_source,
        s.ch_provider,
        s.ch_base_url,
        s.ch_interface_type,
        s.ch_extra_config,
        s.ch_secrets,
        s.is_builtin,
        s.managed_by,
        s.dup_slot,
        'ch-' || md5(
            s.ch_source || '|' || s.ch_provider || '|' || s.ch_base_url || '|' ||
            s.ch_interface_type || '|' || COALESCE(s.ch_extra_config::text, '') || '|' ||
            s.ch_secrets || '|' || s.is_builtin::text || '|' || s.managed_by || '|' ||
            s.dup_slot::text
        ) AS channel_id,
        MIN(s.created_at) AS created_at,
        MAX(s.updated_at) AS updated_at,
        CASE WHEN bool_and(s.deleted_at IS NOT NULL) THEN MAX(s.deleted_at) ELSE NULL END AS deleted_at,
        row_number() OVER (
            PARTITION BY lower(CASE WHEN s.ch_source = 'local' THEN 'Ollama' ELSE s.ch_provider END)
            ORDER BY MIN(s.created_at), MIN(s.model_id)
        ) AS name_seq
    FROM model_slotted s
    GROUP BY
        s.ch_source, s.ch_provider, s.ch_base_url, s.ch_interface_type,
        s.ch_extra_config, s.ch_secrets, s.is_builtin, s.managed_by, s.dup_slot
),
inserted_channels AS (
    INSERT INTO model_channels (
        id, name, provider, source, base_url, interface_type,
        extra_config, secrets, status, is_builtin, managed_by,
        created_at, updated_at, deleted_at
    )
    SELECT
        g.channel_id,
        CASE
            WHEN g.name_seq = 1 THEN (CASE WHEN g.ch_source = 'local' THEN 'Ollama' ELSE g.ch_provider END)
            ELSE (CASE WHEN g.ch_source = 'local' THEN 'Ollama' ELSE g.ch_provider END) || '-' || g.name_seq::text
        END,
        g.ch_provider,
        g.ch_source,
        g.ch_base_url,
        g.ch_interface_type,
        g.ch_extra_config,
        g.ch_secrets,
        'active',
        g.is_builtin,
        g.managed_by,
        g.created_at,
        g.updated_at,
        g.deleted_at
    FROM channel_groups g
    ON CONFLICT (id) DO NOTHING
    RETURNING id
)
UPDATE models m
SET
    channel_id = g.channel_id,
    source = g.ch_source,
    parameters = jsonb_strip_nulls(
        (m.parameters - 'api_key' - 'app_secret' - 'base_url' - 'provider' - 'interface_type' - 'custom_headers' - 'extra_config')
        || CASE
            WHEN jsonb_typeof(m.parameters->'extra_config') = 'object' THEN
                COALESCE(
                    (
                        SELECT jsonb_build_object('extra_config', jsonb_object_agg(kv.key, kv.value))
                        FROM jsonb_each(m.parameters->'extra_config') AS kv(key, value)
                        WHERE kv.key IN (
                            'api', 'remote_model_name', 'thinking_control', 'keep_alive',
                            'score_scale', 'truncate_prompt_tokens', 'instruction'
                        )
                    ),
                    '{}'::jsonb
                )
            ELSE '{}'::jsonb
        END
    )
FROM model_slotted s
JOIN channel_groups g
  ON s.ch_source = g.ch_source
 AND s.ch_provider = g.ch_provider
 AND s.ch_base_url = g.ch_base_url
 AND s.ch_interface_type = g.ch_interface_type
 AND COALESCE(s.ch_extra_config::text, '') = COALESCE(g.ch_extra_config::text, '')
 AND s.ch_secrets = g.ch_secrets
 AND s.is_builtin = g.is_builtin
 AND s.managed_by = g.managed_by
 AND s.dup_slot = g.dup_slot
WHERE m.id = s.model_id
  AND m.channel_id IS NULL;

ALTER TABLE models ALTER COLUMN channel_id SET NOT NULL;

DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint
        WHERE conname = 'fk_models_channel_id'
          AND conrelid = 'models'::regclass
    ) THEN
        ALTER TABLE models
            ADD CONSTRAINT fk_models_channel_id
            FOREIGN KEY (channel_id) REFERENCES model_channels(id) ON DELETE RESTRICT;
    END IF;
END$$;

CREATE INDEX IF NOT EXISTS idx_models_channel ON models (channel_id);
CREATE UNIQUE INDEX IF NOT EXISTS idx_models_channel_type_name ON models (channel_id, type, name) WHERE deleted_at IS NULL;
