import type { ActionDefinition, RoleKind, RoleManagementScope, RolePermission } from '@/api/iam'

export type Column = 'allowed' | 'delegable'
export type PermState = Record<string, Pick<RolePermission, Column>>
export type Scope = Pick<RoleManagementScope, 'resource_type' | 'resource_id'>
export interface Grants {
  kind: RoleKind
  permissions: RolePermission[]
  scopes: Scope[]
}

const business = {
  library: ['kb.view', 'kb.describe', 'kb.create', 'kb.rename', 'kb.configure', 'kb.delete', 'kb.copy', 'kb.publish'],
  security: ['kb.key.manage', 'kb.audit.view', 'kb.datasource.manage'],
  members: ['member.view', 'member.manage'],
  documents: ['asset.view', 'asset.preview', 'asset.download', 'asset.upload', 'asset.metadata', 'asset.enable', 'asset.convert', 'asset.export', 'asset.move'],
  content: ['content.view', 'content.edit', 'content.delete', 'content.tag.manage'],
  search: ['search.execute', 'search.citation.view', 'search.answer.use'],
  tasks: ['evaluation.view', 'evaluation.run', 'evaluation.manage', 'evaluation.export', 'evaluation.dataset.manage', 'graph.entity.manage', 'search.diagnostics.view', 'index.rebuild', 'task.view', 'task.cancel', 'task.retry'],
}
const management = {
  roles: ['iam.role.read', 'iam.role.create', 'iam.role.update', 'iam.role.delete', 'iam.role.disable', 'iam.role.enable', 'iam.role.permission.read', 'iam.role.permission.manage'],
  assignments: ['iam.role.assignment.read', 'iam.role.assignment.grant', 'iam.role.assignment.revoke'],
  grants: ['iam.kb.read', 'iam.kb.grant.read', 'iam.kb.grant.role', 'iam.kb.grant.user', 'iam.kb.grant.revoke'],
  audit: ['iam.permission.read', 'iam.audit.read'],
  users: ['iam.user.read', 'iam.user.create', 'iam.user.update', 'iam.user.disable', 'iam.user.enable'],
}
export const modules = { ...business, ...management }
export const pendingActions = new Set(management.users)
const high = new Set(['kb.delete', 'kb.key.manage', 'member.manage', 'content.delete', 'iam.role.delete',
  'iam.role.permission.manage', 'iam.role.assignment.grant', 'iam.role.assignment.revoke',
  'iam.kb.grant.role', 'iam.kb.grant.user', 'iam.kb.grant.revoke', 'iam.user.disable'])
const sensitive = new Set(['evaluation.export', 'graph.entity.manage', 'search.diagnostics.view', 'kb.publish', 'kb.datasource.manage', 'asset.download', 'asset.export', 'index.rebuild',
  'iam.role.create', 'iam.role.update', 'iam.role.disable', 'iam.role.enable', 'iam.user.create', 'iam.user.update', 'iam.user.enable'])
export const risk = (action: string) => high.has(action) ? 'high' : sensitive.has(action) ? 'sensitive' : ''
export const actionKey = (action: string) => 'iam.actions.' + action.replaceAll('.', '_')
export const allScope = (): Scope => ({ resource_type: 'all', resource_id: '' })
const read = ['kb.view', 'kb.describe', 'asset.view', 'asset.preview', 'content.view', ...business.search]
const write = [...read, 'asset.upload', 'asset.metadata', 'asset.convert', 'content.edit', 'content.tag.manage', 'task.view']
const kb = Object.values(business).flat()
const sync = ['iam.role.read', 'iam.role.permission.read', ...management.assignments, 'iam.audit.read']

export interface Preset extends Grants {
  id: string
  assignable_to_key: boolean
}

function preset(id: string, kind: RoleKind, allowed: string[], delegable: string[] = [], scopes: Scope[] = []): Preset {
  return {
    id, kind, scopes, assignable_to_key: true,
    permissions: [
      ...allowed.map(action => ({ action, allowed: true, delegable: false })),
      ...delegable.map(action => ({ action, allowed: false, delegable: true })),
    ],
  }
}
export const templates = [
  preset('reader', 'business', read),
  preset('writer', 'business', write),
  preset('admin', 'business', kb),
  preset('sync', 'iam', sync, kb, [allScope()]),
  preset('custom', 'business', []),
]

export function groupCatalog(catalog: ActionDefinition[], kind: RoleKind) {
  const groups = kind === 'iam' ? { ...management, ...business } : modules
  const available = new Map(catalog.filter(d => d.assignable && (kind !== 'business' || d.category !== 'iam')).map(d => [d.action, d]))
  const result = Object.entries(groups).map(([id, actions]) => {
    const items: ActionDefinition[] = []
    for (const action of actions) {
      const def = available.get(action)
      if (def) items.push(def)
      available.delete(action)
    }
    return { id, items }
  })
  result.push({ id: 'other', items: [...available.values()] })
  return result.filter(group => group.items.length)
}

export function editable(def: ActionDefinition, column: Column, kind: RoleKind, ceiling: ReadonlySet<string> | null) {
  if (!def.assignable || (ceiling && !ceiling.has(def.action))) return false
  if (kind === 'business' && def.category === 'iam') return false
  return column === 'delegable' ? kind !== 'business' && def.delegable : kind !== 'iam' || def.category === 'iam'
}

export function permissionState(permissions: RolePermission[]): PermState {
  return Object.fromEntries(permissions.map(({ action, allowed, delegable }) => [action, { allowed, delegable }]))
}
export function collectPermissions(state: PermState) {
  return Object.entries(state).filter(([, p]) => p.allowed || p.delegable).map(([action, p]) => ({ action, ...p }))
}

export function changeKind(grants: Grants, kind: RoleKind, catalog: ActionDefinition[]): Grants {
  const defs = new Map(catalog.map(d => [d.action, d]))
  const permissions = grants.permissions.map(({ action, allowed, delegable }) => {
    const def = defs.get(action)
    return { action, allowed: allowed && !!def && editable(def, 'allowed', kind, null),
      delegable: delegable && !!def && editable(def, 'delegable', kind, null) }
  }).filter(p => p.allowed || p.delegable)
  return { kind, permissions, scopes: kind === 'business' ? [] : grants.scopes }
}

const scopeKey = (s: Scope) => s.resource_type + ':' + s.resource_id
export function normalizeScopes(scopes: Scope[]) {
  const unique = new Map<string, Scope>()
  for (const { resource_type, resource_id } of scopes) {
    const item = resource_type === 'all' ? allScope() : { resource_type, resource_id: resource_id.trim() }
    unique.set(scopeKey(item), item)
  }
  return [...unique.values()]
}

function difference<T>(before: T[], after: T[], key: (item: T) => string) {
  const from = new Set(before.map(key))
  const to = new Set(after.map(key))
  const added = after.filter(v => !from.has(key(v)))
  const removed = before.filter(v => !to.has(key(v)))
  return { added, removed, changed: !!(added.length || removed.length) }
}
export function diffGrants(before: Grants, after: Grants) {
  const actions = (g: Grants, col: Column) => g.permissions.filter(p => p[col]).map(p => p.action)
  const compare = (col: Column) => difference(actions(before, col), actions(after, col), a => a)
  const allowed = compare('allowed')
  const delegable = compare('delegable')
  const scopes = difference(normalizeScopes(before.scopes), normalizeScopes(after.scopes), scopeKey)
  const kind = before.kind !== after.kind
  return { allowed, delegable, scopes, kind, changed: kind || allowed.changed || delegable.changed || scopes.changed }
}
export type GrantDiff = ReturnType<typeof diffGrants>

export function summary(grants: Pick<Grants, 'permissions' | 'scopes'>) {
  const items = (grants.permissions || []).filter(p => p.allowed || p.delegable)
  const global = grants.scopes?.some(s => s.resource_type === 'all') || false
  const highCount = items.filter(p => high.has(p.action)).length
  return {
    allowed: items.filter(p => p.allowed).length,
    delegable: items.filter(p => p.delegable).length,
    high: highCount, sensitive: items.filter(p => sensitive.has(p.action)).length,
    global, risky: global || highCount > 0,
    missingGrant: items.some(p => p.delegable) && !items.some(p => p.allowed && [
      'iam.role.assignment.grant', 'iam.role.permission.manage', 'iam.role.create', 'iam.kb.grant.role', 'iam.kb.grant.user',
    ].includes(p.action)),
  }
}
