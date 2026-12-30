import { get, post, put, del } from '@/utils/request'

export type APIKeyCapability = 'retrieve' | 'run_evaluations' | 'ingest' | 'manage_kbs' | 'manage_datasources'
  | 'system_settings_read' | 'system_settings_manage' | 'system_runtime_read' | 'system_runtime_manage'
  | 'system_audit_read' | 'manage_models' | 'manage_vector_stores' | 'manage_storage_backends' | 'manage_iam'

export interface APIKey {
  id: number
  scope_type?: 'application' | 'platform'
  holder_type?: 'user' | 'service_account' | 'platform'
  holder_user_id?: string
  holder_id?: string
  user_role_ids?: string[]
  action_mode?: 'inherit' | 'restricted'
  allowed_actions?: string[]
  authorization_status?: 'role_bound' | 'pending_assignment' | 'revoked'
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

export interface PersonalAPIKeyInput {
  name: string
  user_role_ids: string[]
  action_mode: 'inherit' | 'restricted'
  allowed_actions?: string[]
  knowledge_base_ids?: string[]
  capabilities?: APIKeyCapability[]
  expires_at_unix?: number
}

const base = '/api/v1/api-keys'
const myBase = '/api/v1/me/api-keys'
export const listKeys = () => get<{data: APIKey[]}>(base)
export const createKey = (input: ApplicationKeyInput) => post<{data: CreatedAPIKey}>(base, input)
export const editKey = (id: number, input: ApplicationKeyInput) => put(base + '/' + id, input)
export const revokeKey = (id: number) => del(base + '/' + id)
export const readMapping = (id: number) => get<{data: {users: Record<string,string> | null; configured: boolean}}>(base + '/' + id + '/identity')
export const writeMapping = (id: number, users: Record<string, string>, secret: string) => put(base + '/' + id + '/identity', { users, secret })

export const listMyKeys = () => get<{ data: APIKey[] }>(myBase)
export const createMyKey = (input: PersonalAPIKeyInput) => post<{ data: CreatedAPIKey }>(myBase, input)
export const editMyKey = (id: number, input: PersonalAPIKeyInput) => put<{ data: APIKey }>(`${myBase}/${id}`, input)
export const revokeMyKey = (id: number) => del(`${myBase}/${id}`)
