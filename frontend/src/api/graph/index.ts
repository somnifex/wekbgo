import { get, post } from '../../utils/request'
import { graphBase } from '../knowledge-base/paths'

export interface Entity {
  id: string
  name: string
  knowledge_id: string
  attributes: string[]
  source_chunk_ids: string[]
}
export interface Relation {
  id: string
  source_id: string
  target_id: string
  type: string
  source_chunk_ids: string[]
}
export interface EntityGraph {
  knowledge_base_id: string
  entities: Entity[]
  relationships: Relation[]
  source_chunks: {
    id: string
    knowledge_id: string
    title: string
    content: string
    chunk_index: number
    content_truncated: boolean
  }[]
  meta: { truncated: boolean; truncation_reasons: string[] }
}

export async function loadEntityGraph(kbId: string, query: string, signal: AbortSignal): Promise<EntityGraph> {
  const base = graphBase(kbId)
  const response = query
    ? await post(`${base}/search`, { query }, { signal })
    : await get(`${base}/overview`, { signal })
  return response.data
}
