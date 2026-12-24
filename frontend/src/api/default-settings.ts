import { get, put } from '@/utils/request'

// ID leaves the slot to the deployment default.
export interface DefaultSettings {
  chat_model_id: string
  utility_model_id: string
  embedding_model_id: string
  rerank_model_id: string
  vlm_model_id: string
  asr_model_id: string
}

export function getModelDefaults() {
  return get<{ success: boolean; data: DefaultSettings }>('/api/v1/system/model-defaults')
}

export function updateModelDefaults(settings: DefaultSettings) {
  return put<{ success: boolean; data: DefaultSettings }>('/api/v1/system/admin/model-defaults', settings)
}
