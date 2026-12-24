import { computed, onBeforeUnmount, ref, watch } from 'vue'
import { knowledgeSemanticSearch, listKnowledgeBases } from '@/api/knowledge-base'

export interface CmdkKb {
  id: string
  name: string
  search_group?: number
}

export interface CmdkChunk {
  id: string
  chunk_index: number
  knowledge_id: string
  knowledge_base_id: string
  knowledge_title: string
  kb_name: string
  content: string
  matched_content?: string
  match_type: 'vector' | 'keyword' | string
  score: number
}

export interface CmdkFileGroup {
  knowledgeId: string
  kbId: string
  title: string
  kbName: string
  chunks: CmdkChunk[]
}

export const SEARCH_LIMIT = 32

export function selectionIssue(rows: CmdkKb[], ids: string[]) {
  const selected = new Set(ids)
  if (!selected.size) return 'choose'
  if (selected.size > SEARCH_LIMIT) return 'limit'
  const matches = rows.filter(k => selected.has(k.id))
  if (matches.length !== selected.size) return 'changed'
  const groups = new Set(matches.map(k => k.search_group).filter(Boolean))
  return groups.size > 1 ? 'incompatible' : ''
}

export function useCmdkSearch(options: {
  lockedKbIds?: () => string[]
  enabled?: () => boolean
  identity?: () => string | undefined
  debounceMs?: number
}) {
  const enabled = () => options.enabled?.() !== false
  const lockedIds = () => [...new Set(options.lockedKbIds?.() || [])].sort()
  const query = ref('')
  const loading = ref(false)
  const hasSearched = ref(false)
  const searchFailures = ref<'knowledge'[]>([])
  const fileGroups = ref<CmdkFileGroup[]>([])
  const totalChunks = ref(0)
  const knowledgeBases = ref<CmdkKb[]>([])
  const selectedIds = ref<string[]>([])
  const scopeLoading = ref(false)
  const scopeIssue = ref('')
  const scoped = computed(() => {
    const ids = new Set(selectedIds.value)
    return knowledgeBases.value.filter(k => ids.has(k.id))
  })
  const kbMatches = computed(() => {
    const q = query.value.trim().toLowerCase()
    return q ? scoped.value.filter(k => k.name.toLowerCase().includes(q)).slice(0, 4) : []
  })
  const getKbName = (id: string) => scoped.value.find(k => k.id === id)?.name || ''

  let mustConfirm = false
  let disposed = false
  let discovery: AbortController | undefined
  let request: AbortController | undefined
  let timer: ReturnType<typeof setTimeout> | undefined

  const invalidate = () => {
    request?.abort()
    clearTimeout(timer)
    loading.value = false
    searchFailures.value = []
    fileGroups.value = []
    totalChunks.value = 0
    hasSearched.value = false
  }

  const setSelection = (ids: string[]) => {
    const unique = [...new Set(ids)]
    const locked = lockedIds()
    if (locked.length && locked.join() !== [...unique].sort().join()) return
    if (selectionIssue(knowledgeBases.value, unique)) return
    mustConfirm = false
    scopeIssue.value = ''
    selectedIds.value = unique
  }

  const reloadScope = async (reconfirm = mustConfirm) => {
    mustConfirm = reconfirm
    discovery?.abort()
    selectedIds.value = []
    knowledgeBases.value = []
    scopeIssue.value = ''
    scopeLoading.value = false
    if (disposed || !enabled()) return
    discovery = new AbortController()
    const { signal } = discovery
    scopeLoading.value = true
    try {
      const res = await listKnowledgeBases({ search_scope: true, signal })
      if (signal.aborted) return
      if (!res?.success || (res.data !== null && !Array.isArray(res.data))) throw new Error('Invalid scope')
      const locked = lockedIds()
      const rows: CmdkKb[] = res.data ?? []
      knowledgeBases.value = locked.length ? rows.filter(k => locked.includes(k.id)) : rows
      const ids = locked.length ? locked : rows.map(k => k.id)
      if (locked.length && knowledgeBases.value.length !== locked.length) scopeIssue.value = 'unavailable'
      else if (!ids.length) scopeIssue.value = 'empty'
      else if (reconfirm) scopeIssue.value = 'changed'
      else {
        scopeIssue.value = selectionIssue(knowledgeBases.value, ids)
        if (!scopeIssue.value) setSelection(ids)
      }
    } catch {
      if (!signal.aborted) scopeIssue.value = 'failed'
    } finally {
      if (!signal.aborted) scopeLoading.value = false
    }
  }

  const runSearch = async () => {
    const q = query.value.trim()
    const ids = selectedIds.value.slice()
    if (disposed || !enabled() || !q || loading.value || selectionIssue(knowledgeBases.value, ids)) return
    clearTimeout(timer)
    request = new AbortController()
    const { signal } = request
    loading.value = true
    hasSearched.value = true
    searchFailures.value = []
    let chunks: any[]
    try {
      const res = await knowledgeSemanticSearch({ query: q, knowledge_base_ids: ids }, signal)
      if (signal.aborted) return
      if (!res?.success || (res.data !== null && !Array.isArray(res.data))) throw new Error('Invalid response')
      chunks = res.data ?? []
    } catch (error: any) {
      if (signal.aborted) return
      loading.value = false
      if ([400, 403, 404].includes(error?.status)) {
        await reloadScope(true)
      } else {
        searchFailures.value = ['knowledge']
      }
      return
    }
    // Group chunks by knowledge_id.
    const fmap = new Map<string, CmdkFileGroup>()
    for (const item of chunks) {
      const kid = item.knowledge_id || 'unknown'
      if (!fmap.has(kid)) {
        fmap.set(kid, {
          knowledgeId: kid,
          kbId: item.knowledge_base_id || '',
          title: item.knowledge_title || item.knowledge_filename || kid,
          kbName: getKbName(item.knowledge_base_id),
          chunks: [],
        })
      }
      fmap.get(kid)!.chunks.push({
        id: item.id,
        chunk_index: item.chunk_index,
        knowledge_id: kid,
        knowledge_base_id: item.knowledge_base_id || '',
        knowledge_title: item.knowledge_title || '',
        kb_name: getKbName(item.knowledge_base_id),
        content: item.content || '',
        matched_content: item.matched_content,
        match_type: item.match_type === 1 ? 'keyword' : item.match_type || 'vector',
        score: item.score || 0,
      })
    }
    fileGroups.value = Array.from(fmap.values())
    totalChunks.value = chunks.length

    loading.value = false
  }

  watch([query, selectedIds], () => {
    invalidate()
    if (query.value.trim() && selectedIds.value.length && enabled()) {
      timer = setTimeout(runSearch, options.debounceMs ?? 350)
    }
  }, { flush: 'sync' })

  watch([enabled, () => lockedIds().join(), () => options.identity?.()], (_, previous) => {
    if (previous.length && previous[2] !== options.identity?.()) query.value = ''
    void reloadScope(false)
  }, { immediate: true, flush: 'sync' })

  onBeforeUnmount(() => {
    disposed = true
    discovery?.abort()
    invalidate()
  })

  return {
    query, loading, hasSearched, searchFailures, retrySearch: runSearch,
    knowledgeBases, selectedIds, setSelection, scopeIssue, scopeLoading, reloadScope,
    fileGroups, kbMatches, totalChunks,
  }
}
