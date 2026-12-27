import type { KnowledgeBaseInput, KnowledgeBaseUpdate } from '@/api/knowledge-base'

// 编辑时只提交当前类型可编辑的配置。向量库绑定只能在创建时指定。
export function buildKnowledgeBaseUpdate(data: KnowledgeBaseInput): KnowledgeBaseUpdate {
  const config: NonNullable<KnowledgeBaseUpdate['config']> = {
    summary_model_id: data.summary_model_id,
    embedding_model_id: data.embedding_model_id || undefined,
  }
  const update: KnowledgeBaseUpdate = { name: data.name, description: data.description, config }
  if (data.type === 'faq') {
    config.faq_config = data.faq_config
    return update
  }
  update.vlm_config = data.vlm_config
  config.asr_config = data.asr_config
  config.chunking_config = data.chunking_config
  config.image_processing_config = data.image_processing_config
  config.storage_backend_id = data.storage_backend_id || undefined
  config.indexing_strategy = data.indexing_strategy
  config.extract_config = data.extract_config
  config.question_generation_config = data.question_generation_config
  config.wiki_config = data.wiki_config
  config.auto_tag_config = data.auto_tag_config
  if (data.update_threshold !== undefined) config.update_threshold = data.update_threshold
  config.profile_config = data.profile_config
  return update
}
