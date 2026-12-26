export interface KnowledgeBaseSummary {
  id: string
  name: string
  type?: string
  is_pinned?: boolean
  pinned_at?: string | null
  summary_model_id?: string
  embedding_model_id?: string
  indexing_strategy?: {
    vector_enabled?: boolean
    keyword_enabled?: boolean
    wiki_enabled?: boolean
  }
  allowed_actions?: string[]
  isProcessing?: boolean
}

export const KB_SAVED_EVENT = 'wekbgo:kb-saved'

export interface KbSavedDetail {
  kbId: string
  mode: 'create' | 'edit'
}

export function dispatchKbSaved(detail: KbSavedDetail): void {
  if (typeof window === 'undefined') return
  window.dispatchEvent(new CustomEvent<KbSavedDetail>(KB_SAVED_EVENT, { detail }))
}

export function isKbInitialized(kb: KnowledgeBaseSummary): boolean {
  if (!kb.summary_model_id) return false
  const strategy = kb.indexing_strategy
  const needsEmbedding = !strategy || strategy.vector_enabled || strategy.keyword_enabled
  if (needsEmbedding && !kb.embedding_model_id) return false
  return true
}

export function canManageKb(kb: KnowledgeBaseSummary): boolean {
  return !!kb.allowed_actions?.includes('kb.key.manage')
}

export function splitSidebarKnowledgeBases<T extends Pick<KnowledgeBaseSummary, 'is_pinned'>>(
  list: readonly T[],
): { pinned: T[]; regular: T[] } {
  const pinned: T[] = []
  const regular: T[] = []
  for (const kb of list) {
    if (kb.is_pinned) pinned.push(kb)
    else regular.push(kb)
  }
  return { pinned, regular }
}
