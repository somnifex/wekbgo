-- 知识库只保存提供商选择，凭据由租户的存储实例管理。
ALTER TABLE knowledge_bases ADD COLUMN IF NOT EXISTS storage_provider_config JSONB DEFAULT NULL;
COMMENT ON COLUMN knowledge_bases.storage_provider_config IS 'Storage provider selection; credentials are managed by tenant storage backends';
