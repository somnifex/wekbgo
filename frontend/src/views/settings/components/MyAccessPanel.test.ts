import assert from 'node:assert/strict'
import { test, type TestContext } from 'node:test'
import { readFileSync } from 'node:fs'
import { fixture, flush } from '../../../test-utils/vueFixture.ts'
import { accessMatrix } from './accessMatrix.ts'
import { actionKey, templates } from '../../iam/rolePermissionMeta.ts'
import type { MyKBAccess, MyKBFilter } from '@/api/iam'

const sample: MyKBAccess = {
  kb_id: 'kb', kb_name: 'Library', level: 'write', is_owner: false, limited: true,
  allowed_actions: ['kb.view', 'content.view', 'content.edit', 'asset.download'],
  sources: [
    { type: 'role', role_id: 'a', actions: ['kb.view', 'content.view'], expires_at: null },
    { type: 'role', role_id: 'b', actions: ['kb.view', 'content.edit'], expires_at: null },
    { type: 'direct', actions: ['asset.download'], expires_at: null },
  ],
}
const summary = {
  is_system_admin: false,
  roles: ['a', 'b', 'c'].map(id => ({ role_id: id, role_name: 'Same', role_code: id, status: id === 'c' ? 'expired' : 'active' })),
  knowledge_base_stats: { total: 1, write: 1 },
}
function mount(t: TestContext, pane: 'profile' | 'libraries', listMyKBPermissions: (q: MyKBFilter) => Promise<unknown>) {
  return fixture(t).component(new URL('./MyAccessPanel.vue', import.meta.url), {
    '@/api/iam': { listMyKBPermissions, getMyAccessSummary: async () => ({ success: true, data: summary }) },
    'vue-i18n': { useI18n: () => ({ t: (key: string) => key, te: () => true }) },
    '@/views/iam/rolePermissionMeta': { actionKey }, './accessMatrix': { accessMatrix },
  }, { pane, admin: false })
}

test('matrix retains overlapping grants, ownership and new catalog actions', () => {
  const catalog = [...templates[2].permissions.map(p => p.action), 'kb.owner.transfer']
  const matrix = accessMatrix(sample, catalog, true).flatMap(g => g.rows)
  assert.equal(matrix.length, 41)
  assert.deepEqual(matrix.find(r => r.action === 'kb.view')?.hits, [true, true, false])
  assert.deepEqual(matrix.find(r => r.action === 'asset.download')?.hits, [false, false, true])
  assert.equal(matrix.find(r => r.action === 'kb.owner.transfer')?.allowed, false)
  assert.equal(accessMatrix(sample, catalog, false).flatMap(g => g.rows).length, 4)
  const owner = { ...sample, allowed_actions: catalog, sources: [{ type: 'owner' as const, actions: catalog, expires_at: null }] }
  assert.equal(accessMatrix(owner, catalog, false).flatMap(g => g.rows).length, 41)
  assert.equal(accessMatrix(sample, [...catalog, 'new.action'], true).at(-1)?.group, 'other')
})

test('reader and writer badges follow the exact role templates', () => {
  const read = (file: string) => readFileSync(new URL('../../../../../internal/application/access/' + file + '.go', import.meta.url), 'utf8')
  const names = new Map([...read('policy/actions').matchAll(/(\w+)\s+Action\s*=\s*"([\w.]+)"/g)].map(m => [m[1], m[2]]))
  const source = read('my_access')
  const baseline: string[] = []
  for (const template of templates.slice(0, 2)) {
    const line = source.split('\n').find(l => l.startsWith('var ' + template.id + 'Baseline ='))!
    for (const [, name] of line.matchAll(/policy\.(\w+)/g)) if (names.has(name)) baseline.push(names.get(name)!)
    assert.deepEqual(baseline.sort(), template.permissions.map(p => p.action).sort())
  }
})

test('active roles link to a complete filtered view and other assignments stay separate', async t => {
  const calls: MyKBFilter[] = []
  const { vm } = mount(t, 'profile', async q => {
    calls.push(q)
    return { success: true, data: { ...summary, items: [sample] } }
  })
  await flush()
  assert.equal(vm.active.length, 2)
  assert.equal(vm.sections[1].roles[0].status, 'expired')
  assert.equal(vm.sourceLabel(sample.sources[1]), 'Same (b)')
  vm.openLibraries('b')
  await flush()
  assert.equal(calls.at(-1)?.role_id, 'b')
  assert.equal(vm.list.items[0].sources.length, 3)
  vm.filter({ source: 'direct' })
  await flush()
  assert.equal(calls.at(-1)?.role_id, '')
})

test('stale responses and unmount cannot restore previous permissions', async t => {
  const requests: Array<{ resolve: (value: unknown) => void; reject: (reason: Error) => void }> = []
  const { vm, close } = mount(t, 'libraries', async () => {
    return new Promise((resolve, reject) => requests.push({ resolve, reject }))
  })
  vm.filter({ level: 'write' })
  await flush()
  const response = { success: true, data: { ...summary, items: [sample] } }
  requests[1].resolve(response)
  await flush()
  requests[0].reject(new Error('late'))
  await flush()
  assert.equal(vm.list.items.length, 1)
  vm.refresh++
  await flush()
  requests[2].reject(new Error('offline'))
  await flush()
  assert.equal(vm.failed, true)
  assert.equal(vm.list, undefined)
  assert.equal(vm.summary, undefined)
  vm.refresh++
  await flush()
  close()
  requests[3].resolve(response)
  await flush()
  assert.equal(vm.list, undefined)
})


test('returning to the profile cancels pending searches', async t => {
  let requests = 0
  const { vm } = mount(t, 'libraries', async () => {
    requests++
    return { success: true, data: { ...summary, items: [sample] } }
  })
  await flush()
  vm.search = 'Library'
  await flush()
  vm.pane = 'profile'
  await flush()
  t.mock.timers.tick(300)
  await flush()
  assert.equal(requests, 1)
  assert.equal(vm.filters.keyword, '')
})


test('profile administrator label follows the latest successful permission query', async t => {
  let admin = true
  const { vm } = mount(t, 'libraries', async () => ({
    success: true, data: { ...summary, is_system_admin: admin, items: [] },
  }))
  await flush()
  assert.equal(vm.admin, true)
  admin = false
  vm.refresh++
  await flush()
  assert.equal(vm.admin, false)
})
