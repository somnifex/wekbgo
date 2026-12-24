import { get, post, put, del } from '@/utils/request'

export type APIKeyCapability = 'retrieve' | 'ingest' | 'manage_kbs' | 'manage_datasources'
  | 'system_settings_read' | 'system_settings_manage' | 'system_runtime_read' | 'system_runtime_manage'
  | 'system_audit_read' | 'manage_models' | 'manage_vector_stores' | 'manage_storage_backends'

export interface APIKey {
  id: number
  scope_type?: 'application' | 'platform'
  name: string
  owner_id?: string
  api_key: string
  knowledge_base_ids: string[] | null
  capabilities?: APIKeyCapability[]
  last_used_at?: string
  expires_at?: string
  created_at: string
}

export interface CreatedAPIKey extends APIKey {
  token?: string
}

export interface ApplicationKeyInput {
  name: string
  owner_id: string
  capabilities: APIKeyCapability[]
  knowledge_base_ids: string[]
  expires_at_unix?: number
}
const base = '/api/v1/api-keys'
export const listKeys = () => get<{data: APIKey[]}>(base)
export const createKey = (input: ApplicationKeyInput) => post<{data: CreatedAPIKey}>(base, input)
export const editKey = (id: number, input: ApplicationKeyInput) => put(base + '/' + id, input)
export const revokeKey = (id: number) => del(base + '/' + id)
export const readMapping = (id: number) => get<{data: {users: Record<string,string> | null; configured: boolean}}>(base + '/' + id + '/identity')
export const writeMapping = (id: number, users: Record<string, string>, secret: string) => put(base + '/' + id + '/identity', { users, secret })
