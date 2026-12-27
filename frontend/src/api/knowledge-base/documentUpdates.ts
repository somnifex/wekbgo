import { get, getDown, post, postUpload } from '@/utils/request'

export type ReviewAction = 'versions' | 'uploadVersion' | 'detect' | 'merge'
export interface UpdateRow {
  id: string
  revision: number
  knowledge_id: string
  file_name: string
  target_id?: string
  target_name?: string
  status: string
  error_message?: string
  mode: string
  actor: string
  processor?: string
  match_type?: string
  has_blocks?: boolean
  batch_id: string
  similarity?: number | null
  threshold: number
  created_at: string
  detected_at?: string
  processed_at?: string
  source_revision?: string
}
export interface Comparison {
  has_history: boolean
  blocks?: { source_number: number; target_number: number; source: string; target: string; similarity: number }[]
  source_name: string
  source_revision: string
  source_edited: boolean
  target_name?: string
  target_revision?: string
  target_edited?: boolean
  candidates: {
    id: string
    file_name: string
    similarity: number
    revision: string
    source_coverage: number | null
    target_coverage: number | null
  }[]
}
export interface History {
  current_name: string
  total: number
  versions: { version_number: number; file_name: string; note: string; created_at: string }[]
  revision: string
  text?: string
  current?: string
}
const root = (kb: string) => `/api/v1/knowledge-bases/${kb}/document-updates`
const versions = (kb: string, id: string) => `/api/v1/knowledge-bases/${kb}/knowledge/${id}/versions`
export const updatesApi = {
  list: (kb: string, params: Record<string, unknown>) => get(root(kb), { params }),
  compare: (kb: string, source: string, target?: string) =>
    get(root(kb) + '/compare', { params: { source, target } }),
  detect: (kb: string, data: object) => post(root(kb) + '/detect', data),
  resolve: (kb: string, action: string, items: object[]) =>
    post(root(kb) + '/batch', { action, items }, { timeout: 300000 }),
  history: (kb: string, id: string, number?: number, page = 1) =>
    get(versions(kb, id), { params: { number, page } }),
  download: (kb: string, id: string, number: number) => getDown(versions(kb, id) + '/' + number + '/download'),
  restore: (kb: string, id: string, number: number, target_revision: string) =>
    post(versions(kb, id) + '/' + number + '/restore', { target_revision }, { timeout: 300000 }),
  upload(kb: string, id: string, file: File, target: string, note: string, token: string) {
    const data = new FormData()
    data.append('file', file)
    data.append('target_revision', target)
    data.append('note', note)
    data.append('detection_batch_id', token)
    data.append('upload_item_id', token)
    return postUpload(versions(kb, id), data)
  },
}
