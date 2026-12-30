import { get, post } from '@/utils/request'

export interface Build {
  id: string
  mode: string
  targets: string
  state: string
  created: number
  total: number
  finished: number
  failed: number
  pages: number
  candidates: number
}
export interface BuildItem {
  id: string
  kind: string
  state: string
  reason?: string
  title?: string
}
export interface BuildStatus {
  wiki_enabled: boolean
  graph_enabled: boolean
  embedding_configured: boolean
  can_wiki: boolean
  can_graph: boolean
  can_index: boolean
  pending_files: number
  wiki_pending?: number
  graph_pending?: number
  pending_candidates?: number
  blocked_graph?: number
  missing_vectors?: number
  current?: Build
  last_completed?: number
  migration_blocked?: boolean
}
interface Proof {
  title: string
  name: string
  entity_type?: string
  snippet: string
  aliases?: string[]
}
export interface Candidate {
  id: string
  left: Proof
  right: Proof
}
export function associationAPI(kb: string) {
  const base = '/api/v1/knowledge-bases/' + encodeURIComponent(kb) + '/associations'
  const read = async <T>(path: string, cursor = ''): Promise<T> =>
    (await get(base + path + (cursor ? '?cursor=' + encodeURIComponent(cursor) : ''))).data
  const write = async (path: string, body = {}) => {
    const key = Array.from(crypto.getRandomValues(new Uint32Array(4))).join('-')
    return (await post(base + path, body, { headers: { 'Idempotency-Key': key } })).data
  }
  return {
    status: () => read<BuildStatus>('/status'),
    history: (cursor = '') => read<{ runs: Build[]; next: string }>('/builds', cursor),
    items: (id: string, cursor = '') =>
      read<{ items: BuildItem[]; next: string }>('/builds/' + encodeURIComponent(id) + '/items', cursor),
    candidates: (cursor = '') => read<{ items: Candidate[]; next: string }>('/entities/candidates', cursor),
    start: (mode: string, targets: string[]) =>
      mode.startsWith('repair_')
        ? write('/maintenance', { operation: mode })
        : write('/builds', { mode, targets }),
    change: (id: string, action: 'retry' | 'cancel') =>
      write('/builds/' + encodeURIComponent(id) + '/' + action),
    review: (id: string, action: 'confirm' | 'reject') =>
      write('/entities/candidates/' + encodeURIComponent(id) + '/' + action),
  }
}
