import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { test } from 'node:test'
import type { ActionDefinition } from '@/api/iam'
import { changeKind, collectPermissions, diffGrants, editable, groupCatalog, modules, normalizeScopes,
  pendingActions, permissionState, summary, templates, type Grants } from './rolePermissionMeta.ts'

const policy = (name: string) => readFileSync(new URL('../../../../internal/application/access/policy/' + name + '.go', import.meta.url), 'utf8')
const codes = new Map(Array.from(policy('actions').matchAll(/(\w+)\s+Action\s*=\s*"([\w.]+)"/g), m => [m[1], m[2]]))
const catalog = Array.from(policy('catalog').matchAll(/\{Action:\s*(\w+),[^}]*Category:\s*"(\w+)",\s*Assignable:\s*(\w+),\s*Delegable:\s*(\w+)/g), m => ({
  action: codes.get(m[1])!, category: m[2], assignable: m[3] === 'true', delegable: m[4] === 'true',
} as ActionDefinition))
const [reader, writer, admin, sync, custom] = templates

test('12 modules cover all 63 assignable policy actions exactly once', () => {
  const actions = Object.values(modules).flat()
  const assigned = catalog.filter(d => d.assignable).map(d => d.action)
  assert.equal(assigned.length, 63)
  assert.equal(new Set(actions).size, actions.length)
  assert.deepEqual(actions.sort(), assigned.sort())
  assert.equal(groupCatalog(catalog, 'hybrid').length, 12)
  assert.equal(groupCatalog(catalog, 'business').length, 7)
  assert.equal(groupCatalog(catalog, 'iam').slice(0, 5).flatMap(g => g.items).every(d => d.category === 'iam'), true)
  assert.deepEqual([...pendingActions].sort(), assigned.filter(a => a.startsWith('iam.user.')))
  assert.equal(pendingActions.size, 5)
  const future = { ...catalog[0], action: 'future.action' }
  assert.deepEqual(groupCatalog([...catalog, future], 'business').at(-1), { id: 'other', items: [future] })
})

test('presets match policy, risk counts and delegation limits', () => {
  assert.deepEqual(templates.map(p => {
    assert.ok(p.assignable_to_key)
    assert.deepEqual(collectPermissions(permissionState(p.permissions)), p.permissions)
    for (const permission of p.permissions) {
      const def = catalog.find(d => d.action === permission.action)!
      assert.ok(editable(def, permission.allowed ? 'allowed' : 'delegable', p.kind, null))
      assert.ok(!pendingActions.has(permission.action))
    }
    const s = summary(p)
    return [s.allowed, s.delegable, s.high, s.sensitive, s.global]
  }), [[8, 0, 0, 0, false], [14, 0, 0, 0, false], [40, 0, 4, 8, false], [6, 40, 6, 8, true], [0, 0, 0, 0, false]])
  assert.deepEqual(sync.scopes, [{ resource_type: 'all', resource_id: '' }])
  assert.equal(summary(sync).missingGrant, false)
  assert.equal(summary({ permissions: sync.permissions.filter(p => p.delegable), scopes: [] }).missingGrant, true)
  const kb = catalog.find(d => d.action === 'kb.view')!
  assert.equal(editable(kb, 'allowed', 'iam', null), false)
  assert.equal(editable(kb, 'delegable', 'iam', new Set(['kb.view'])), true)
  assert.equal(editable(kb, 'allowed', 'hybrid', new Set()), false)
  assert.equal(editable(kb, 'delegable', 'business', null), false)
  assert.equal(editable({ ...kb, delegable: false }, 'delegable', 'hybrid', null), false)
})

test('kind changes prune only incompatible flags and scopes, with column-level diffs', () => {
  const mixed: Grants = { ...sync, kind: 'hybrid', permissions: sync.permissions.map(p => ({ ...p, allowed: true })) }
  assert.deepEqual(changeKind(mixed, 'iam', catalog).permissions, sync.permissions)
  const business = changeKind(mixed, 'business', catalog)
  assert.deepEqual(business.permissions, admin.permissions)
  assert.deepEqual(business.scopes, [])
  const diff = diffGrants(mixed, business)
  assert.ok(diff.kind)
  assert.equal(diff.allowed.removed.length, 6)
  assert.equal(diff.delegable.removed.length, 40)
  assert.deepEqual(diff.scopes.removed, sync.scopes)
  assert.equal(diffGrants(reader, writer).allowed.added.length, 6)
  assert.equal(diffGrants(custom, custom).changed, false)
})

test('scope normalization preserves resource type and reports global-to-specific changes', () => {
  const scopes = normalizeScopes([{ resource_type: 'user', resource_id: ' x ' }, { resource_type: 'user', resource_id: 'x' }, { resource_type: 'role', resource_id: 'x' }])
  assert.equal(scopes.length, 2)
  const diff = diffGrants(sync, { ...sync, scopes })
  assert.ok(diff.changed && !diff.allowed.changed && !diff.delegable.changed)
  assert.deepEqual(diff.scopes.added, scopes)
  assert.deepEqual(diff.scopes.removed, sync.scopes)
  assert.equal(diffGrants(sync, { ...sync, permissions: [...sync.permissions].reverse(), scopes: [{ resource_type: 'all', resource_id: '*' }] }).changed, false)
})
