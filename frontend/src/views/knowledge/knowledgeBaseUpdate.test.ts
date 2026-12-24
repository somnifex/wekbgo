import test from 'node:test'
import assert from 'node:assert/strict'
import { buildKnowledgeBaseUpdate } from './knowledgeBaseUpdate.ts'

const data = {
  name: '资料库', description: '', summary_model_id: 'm', vector_store_id: 'immutable',
  chunking_config: { chunk_overlap: 0, parser_engine_rules: [], table_metadata_instructions: '' },
  image_processing_config: { image_vector_enabled: false },
  vlm_config: { enabled: false }, storage_backend_id: 'store',
  asr_config: { enabled: false }, wiki_config: { auto_generate: false },
}

test('编辑文档库保留显式清空，单个请求包含模型、分块、存储和多模态配置', () => {
  const input = JSON.parse(JSON.stringify(buildKnowledgeBaseUpdate(data)))
  assert.deepEqual(input, {
    name: data.name, description: '', vlm_config: data.vlm_config,
    config: { summary_model_id: 'm', chunking_config: data.chunking_config, storage_backend_id: 'store',
      image_processing_config: data.image_processing_config, wiki_config: data.wiki_config, asr_config: data.asr_config },
  })
})

test('FAQ 保存不改写隐藏配置及不可变的向量库绑定', () => {
  const faq = { index_mode: 'question_only', question_index_mode: 'separate' }
  const input = buildKnowledgeBaseUpdate({ ...data, type: 'faq', faq_config: faq, embedding_model_id: 'e' })
  assert.deepEqual(input.config, { summary_model_id: 'm', embedding_model_id: 'e', faq_config: faq })
  assert.equal(input.vlm_config, undefined)
})
