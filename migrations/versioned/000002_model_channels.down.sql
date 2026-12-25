UPDATE models m
SET parameters = jsonb_strip_nulls(
    m.parameters
    || jsonb_build_object(
        'provider', NULLIF(c.provider, ''),
        'base_url', NULLIF(c.base_url, ''),
        'interface_type', NULLIF(c.interface_type, '')
    )
    || CASE
        WHEN c.extra_config IS NOT NULL THEN
            jsonb_build_object('extra_config', c.extra_config || COALESCE(m.parameters->'extra_config', '{}'::jsonb))
        ELSE '{}'::jsonb
    END
)
FROM model_channels c
WHERE m.channel_id = c.id;

DROP INDEX IF EXISTS idx_models_channel_type_name;
DROP INDEX IF EXISTS idx_models_channel;
ALTER TABLE models DROP CONSTRAINT IF EXISTS fk_models_channel_id;
ALTER TABLE models DROP COLUMN IF EXISTS channel_id;
DROP INDEX IF EXISTS idx_model_channels_name;
DROP TABLE IF EXISTS model_channels;
