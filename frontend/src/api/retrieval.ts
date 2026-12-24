import { get, put } from '@/utils/request'

// System-wide knowledge search settings.
export interface RetrievalConfig {
  embedding_top_k: number
  vector_threshold: number
  keyword_threshold: number
  rerank_top_k: number
  rerank_threshold: number
  rerank_model_id: string
  rrf_k?: number
  rrf_vector_weight?: number
  rrf_keyword_weight?: number
}

export function getRetrievalConfig() {
  return get('/api/v1/system/admin/retrieval-config')
}

export function updateRetrievalConfig(config: RetrievalConfig) {
  return put('/api/v1/system/admin/retrieval-config', config)
}
