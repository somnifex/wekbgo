CREATE INDEX IF NOT EXISTS idx_knowledge_source_file ON knowledges (knowledge_base_id, (coalesce(source_file_hash,file_hash)), lower(file_type)) WHERE deleted_at IS NULL AND type='file' AND NOT version_stage;
CREATE INDEX IF NOT EXISTS idx_knowledge_scan ON knowledges (knowledge_base_id,id) WHERE deleted_at IS NULL AND type='file' AND NOT version_stage;
CREATE INDEX IF NOT EXISTS idx_knowledge_filename ON knowledges USING gin (lower(file_name) gin_trgm_ops) WHERE deleted_at IS NULL AND type='file' AND NOT version_stage;
