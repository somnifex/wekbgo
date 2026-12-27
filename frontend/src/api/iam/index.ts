import { get, post, put, patch, del } from '@/utils/request'
import type { APIKey } from '@/api/keys'
import type { AuditLog, ListAuditLogParams, ListAuditLogResponse } from '@/api/system'

export type RoleKind = 'business' | 'iam' | 'hybrid'
export type RoleStatus = 'active' | 'disabled'
export type GrantMode = 'inherit' | 'restricted'
export type CredentialActionMode = 'inherit' | 'restricted'
export type CredentialAuthorizationStatus = 'role_bound' | 'pending_assignment' | 'revoked'
export type ServiceAccountStatus = 'active' | 'disabled'

export interface ActionDefinition {
  action: string
  resource: string
  category: string
  assignable: boolean
  delegable: boolean
  api_key_allowed: boolean
  mcp_allowed: boolean
  read_only: boolean
}

export interface IAMSummary {
  is_system_admin: boolean
  allowed_actions: string[]
  delegable_actions: string[]
  has_all_scope: boolean
  can_access_iam: boolean
}

export interface RolePermission {
  role_id?: string
  action: string
  allowed: boolean
  delegable: boolean
  created_at?: string
}

export interface RoleManagementScope {
  id?: string
  role_id?: string
  resource_type: 'all' | 'user' | 'knowledge_base' | 'role'
  resource_id: string
  created_by?: string
  created_at?: string
}

export interface RoleDetail {
  id: string
  code: string
  name: string
  description: string
  kind: RoleKind
  status: RoleStatus
  assignable_to_key: boolean
  revision: number
  created_by?: string
  created_at: string
  updated_at: string
  permissions: RolePermission[]
  scopes: RoleManagementScope[]
  user_count: number
  kb_grant_count: number
  service_account_count: number
}

export interface CreateRolePayload {
  code: string
  name: string
  description: string
  kind: RoleKind
  assignable_to_key: boolean
  permissions: Array<{ action: string; allowed: boolean; delegable: boolean }>
  scopes: Array<{ resource_type: string; resource_id: string }>
}

export interface UpdateRolePayload {
  permissions?: CreateRolePayload['permissions']
  scopes?: CreateRolePayload['scopes']
  name?: string
  description?: string
  kind?: RoleKind
  assignable_to_key?: boolean
  revision: number
}

export interface RoleImpactPreview {
  role_id: string
  affected_users: number
  affected_service_accounts: number
  affected_api_keys: number
  affected_mcp_endpoints: number
  affected_knowledge_bases: number
}

export interface UserRoleView {
  id: string
  user_id: string
  role_id: string
  starts_at?: string | null
  expires_at?: string | null
  granted_by?: string
  revoked_at?: string | null
  revoked_by?: string
  revision: number
  created_at: string
  role_code: string
  role_name: string
  role_kind: RoleKind
  role_status: RoleStatus
  assignable_to_key: boolean
  username?: string
  email?: string
}

export interface GrantUserRolePayload {
  role_id: string
  starts_at?: string | null
  expires_at?: string | null
}

export interface KBOwnerView {
  kb_id: string
  user_id: string
  username: string
  email: string
  granted_by?: string
  created_at: string
}

export interface KBRoleGrantView {
  id: string
  kb_id: string
  role_id: string
  mode: GrantMode
  permissions?: string[]
  starts_at?: string | null
  expires_at?: string | null
  granted_by?: string
  revision: number
  created_at: string
  updated_at: string
  role_code: string
  role_name: string
  role_status: RoleStatus
  role_permissions: string[]
}

export interface KBUserGrantView {
  id: string
  kb_id: string
  user_id: string
  permissions: string[]
  reason: string
  starts_at?: string | null
  expires_at?: string | null
  granted_by?: string
  revision: number
  created_at: string
  updated_at: string
  username: string
  email: string
}

export interface KBGrantsOverview {
  kb_id: string
  visibility: string
  published: boolean
  revision: number
  owners: KBOwnerView[]
  role_grants: KBRoleGrantView[]
  user_grants: KBUserGrantView[]
}

export interface UpsertKBRoleGrantPayload {
  role_id: string
  mode: GrantMode
  permissions?: string[]
  starts_at?: string | null
  expires_at?: string | null
}

export interface UpsertKBUserGrantPayload {
  user_id: string
  permissions: string[]
  reason?: string
  starts_at?: string | null
  expires_at?: string | null
}

export interface CredentialScopePreviewRequest {
  credential_type: 'api_key' | 'mcp'
  user_role_ids: string[]
  knowledge_base_ids?: string[]
  action_mode?: CredentialActionMode
  allowed_actions?: string[]
}

export interface CredentialKBPreview {
  kb_id: string
  kb_name: string
  role_actions: string[]
  effective_actions: string[]
}

export interface CredentialScopePreview {
  available_knowledge_bases: CredentialKBPreview[]
  effective_knowledge_bases: CredentialKBPreview[]
  available_actions: string[]
  effective_actions: string[]
  read_only_actions: string[]
}

export interface ServiceAccountRoleView {
  id: string
  service_account_id: string
  role_id: string
  granted_by?: string
  revoked_at?: string | null
  revoked_by?: string
  created_at: string
  role_code: string
  role_name: string
  role_kind: RoleKind
  role_status: RoleStatus
  assignable_to_key: boolean
}

export interface ServiceAccountDetail {
  id: string
  name: string
  description: string
  status: ServiceAccountStatus
  revision: number
  created_by?: string
  created_at: string
  updated_at: string
  roles: ServiceAccountRoleView[]
  key_count: number
}

export interface IssueServiceAccountKeyPayload {
  name: string
  service_account_role_ids: string[]
  knowledge_base_ids?: string[]
  capabilities?: string[]
  action_mode?: CredentialActionMode
  allowed_actions?: string[]
  expires_at?: string | null
}

interface Envelope<T> {
  success: boolean
  data: T
}

export function getPermissionCatalog() {
  return get<Envelope<ActionDefinition[]>>('/api/v1/iam/permissions')
}

export function getMyIAMSummary() {
  return get<Envelope<IAMSummary>>('/api/v1/iam/me/summary')
}

export function listRoles(params?: { kind?: string; status?: string; keyword?: string }) {
  return get<Envelope<RoleDetail[]>>('/api/v1/iam/roles', { params })
}

export function getRole(roleId: string) {
  return get<Envelope<RoleDetail>>(`/api/v1/iam/roles/${encodeURIComponent(roleId)}`)
}

export function createRole(payload: CreateRolePayload) {
  return post<Envelope<RoleDetail>>('/api/v1/iam/roles', payload)
}

export function updateRole(roleId: string, payload: UpdateRolePayload) {
  return put<Envelope<RoleDetail>>(`/api/v1/iam/roles/${encodeURIComponent(roleId)}`, payload)
}

export function setRoleStatus(roleId: string, status: RoleStatus) {
  return patch<Envelope<RoleDetail>>(`/api/v1/iam/roles/${encodeURIComponent(roleId)}/status`, { status })
}

export function deleteRole(roleId: string) {
  return del<Envelope<unknown>>(`/api/v1/iam/roles/${encodeURIComponent(roleId)}`)
}

export function setRolePermissions(roleId: string, permissions: Array<{ action: string; allowed: boolean; delegable: boolean }>) {
  return put<Envelope<RoleDetail>>(`/api/v1/iam/roles/${encodeURIComponent(roleId)}/permissions`, { permissions })
}

export function setRoleScopes(roleId: string, scopes: Array<{ resource_type: string; resource_id: string }>) {
  return put<Envelope<RoleDetail>>(`/api/v1/iam/roles/${encodeURIComponent(roleId)}/scopes`, { scopes })
}

export function previewRoleImpact(roleId: string) {
  return get<Envelope<RoleImpactPreview>>(`/api/v1/iam/roles/${encodeURIComponent(roleId)}/impact`)
}

export function listUserRoles(userId: string, includeRevoked = false) {
  return get<Envelope<UserRoleView[]>>(`/api/v1/iam/users/${encodeURIComponent(userId)}/roles`, {
    params: includeRevoked ? { include_revoked: 'true' } : undefined,
  })
}

export function grantUserRole(userId: string, payload: GrantUserRolePayload) {
  return post<Envelope<UserRoleView>>(`/api/v1/iam/users/${encodeURIComponent(userId)}/roles`, payload)
}

export function revokeUserRole(userId: string, userRoleId: string) {
  return del<Envelope<unknown>>(`/api/v1/iam/users/${encodeURIComponent(userId)}/roles/${encodeURIComponent(userRoleId)}`)
}

export type MyAccessLevel = 'read' | 'write' | 'manage' | 'full' | 'custom'
export type MyAccessOrigin = 'role' | 'direct' | 'owner' | 'all_users' | 'system_admin'
export interface MyRole {
  role_id: string
  role_code: string
  role_name: string
  role_kind: RoleKind
  status: 'active' | 'pending' | 'disabled' | 'expired'
  starts_at: string | null
  expires_at: string | null
  knowledge_base_count: number
}
export interface MyAccessSummary {
  evaluated_at: string
  is_system_admin: boolean
  roles: MyRole[]
  knowledge_base_stats: Record<MyAccessLevel | 'total', number>
}
export interface MyKBSource {
  type: MyAccessOrigin
  role_id?: string
  actions: string[]
  expires_at: string | null
}
export interface MyKBAccess {
  kb_id: string
  kb_name: string
  is_owner: boolean
  level: MyAccessLevel
  limited: boolean
  allowed_actions: string[]
  sources: MyKBSource[]
}
export interface MyKBPage extends MyAccessSummary {
  total: number
  page: number
  page_size: number
  all_actions: string[]
  items: MyKBAccess[]
}
export interface MyKBFilter {
  page: number
  page_size: number
  keyword: string
  level: MyAccessLevel | ''
  source: MyAccessOrigin | 'assigned' | ''
  role_id: string
}

export function getMyAccessSummary() {
  return get<Envelope<MyAccessSummary>>('/api/v1/me/access-summary')
}

export function listMyKBPermissions(params: MyKBFilter) {
  return get<Envelope<MyKBPage>>('/api/v1/me/knowledge-base-permissions', { params })
}

export function listMyRoles() {
  return get<Envelope<UserRoleView[]>>('/api/v1/me/roles')
}

export function previewMyCredentialScope(payload: CredentialScopePreviewRequest) {
  return post<Envelope<CredentialScopePreview>>('/api/v1/me/credential-scope/preview', payload)
}

export function listKBGrants(kbId: string) {
  return get<Envelope<KBGrantsOverview>>(`/api/v1/iam/knowledge-bases/${encodeURIComponent(kbId)}/grants`)
}

export function addKBOwner(kbId: string, userId: string) {
  return post<Envelope<KBOwnerView[]>>(`/api/v1/iam/knowledge-bases/${encodeURIComponent(kbId)}/owners`, { user_id: userId })
}

export function removeKBOwner(kbId: string, userId: string) {
  return del<Envelope<KBOwnerView[]>>(`/api/v1/iam/knowledge-bases/${encodeURIComponent(kbId)}/owners/${encodeURIComponent(userId)}`)
}

export function upsertKBRoleGrant(kbId: string, payload: UpsertKBRoleGrantPayload) {
  return put<Envelope<KBRoleGrantView>>(`/api/v1/iam/knowledge-bases/${encodeURIComponent(kbId)}/role-grants`, payload)
}

export function revokeKBRoleGrant(kbId: string, roleId: string) {
  return del<Envelope<unknown>>(`/api/v1/iam/knowledge-bases/${encodeURIComponent(kbId)}/role-grants/${encodeURIComponent(roleId)}`)
}

export function upsertKBUserGrant(kbId: string, payload: UpsertKBUserGrantPayload) {
  return put<Envelope<KBUserGrantView>>(`/api/v1/iam/knowledge-bases/${encodeURIComponent(kbId)}/user-grants`, payload)
}

export function revokeKBUserGrant(kbId: string, userId: string) {
  return del<Envelope<unknown>>(`/api/v1/iam/knowledge-bases/${encodeURIComponent(kbId)}/user-grants/${encodeURIComponent(userId)}`)
}

export function listIAMAuditLog(params?: ListAuditLogParams & { scope_type?: string; scope_id?: string }) {
  return get<ListAuditLogResponse>('/api/v1/iam/audit-log', { params })
}

export function listServiceAccounts() {
  return get<Envelope<ServiceAccountDetail[]>>('/api/v1/system/admin/service-accounts')
}

export function getServiceAccount(id: string) {
  return get<Envelope<ServiceAccountDetail>>(`/api/v1/system/admin/service-accounts/${encodeURIComponent(id)}`)
}

export function createServiceAccount(payload: { name: string; description?: string }) {
  return post<Envelope<ServiceAccountDetail>>('/api/v1/system/admin/service-accounts', payload)
}

export function updateServiceAccount(id: string, payload: { name?: string; description?: string; status?: ServiceAccountStatus }) {
  return put<Envelope<ServiceAccountDetail>>(`/api/v1/system/admin/service-accounts/${encodeURIComponent(id)}`, payload)
}

export function deleteServiceAccount(id: string) {
  return del<Envelope<unknown>>(`/api/v1/system/admin/service-accounts/${encodeURIComponent(id)}`)
}

export function grantServiceAccountRole(saId: string, roleId: string) {
  return post<Envelope<ServiceAccountRoleView>>(`/api/v1/system/admin/service-accounts/${encodeURIComponent(saId)}/roles`, { role_id: roleId })
}

export function revokeServiceAccountRole(saId: string, saRoleId: string) {
  return del<Envelope<unknown>>(`/api/v1/system/admin/service-accounts/${encodeURIComponent(saId)}/roles/${encodeURIComponent(saRoleId)}`)
}

export function listServiceAccountKeys(saId: string) {
  return get<Envelope<APIKey[]>>(`/api/v1/system/admin/service-accounts/${encodeURIComponent(saId)}/api-keys`)
}

export function previewServiceAccountKey(id: string, roleIds: string[]) {
  return post<Envelope<CredentialScopePreview>>(
    `/api/v1/system/admin/service-accounts/${encodeURIComponent(id)}/credential-scope/preview`,
    { service_account_role_ids: roleIds },
  )
}

export function issueServiceAccountKey(saId: string, payload: IssueServiceAccountKeyPayload) {
  return post<Envelope<APIKey & { token: string }>>(`/api/v1/system/admin/service-accounts/${encodeURIComponent(saId)}/api-keys`, payload)
}

export function revokeServiceAccountKey(saId: string, keyId: number) {
  return del<Envelope<unknown>>(`/api/v1/system/admin/service-accounts/${encodeURIComponent(saId)}/api-keys/${keyId}`)
}

export type { AuditLog }
