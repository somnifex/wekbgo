export interface KnowledgeBaseSummary {
  id: string
  name: string
  type?: string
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
  return !!kb.allowed_actions?.includes('kb.configure')
}

export function splitSidebarKnowledgeBases<T extends { id: string }>(
  list: readonly T[],
  entries: readonly { id: string; type: string }[],
): { favorites: T[]; regular: T[] } {
  const remaining = new Map(list.map(kb => [kb.id, kb]))
  const favorites: T[] = []
  for (const entry of entries) {
    if (entry.type !== 'kb') continue
    const kb = remaining.get(entry.id)
    if (!kb) continue
    favorites.push(kb)
    remaining.delete(entry.id)
  }
  return { favorites, regular: [...remaining.values()] }
}
