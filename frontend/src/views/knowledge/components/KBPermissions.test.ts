import assert from 'node:assert/strict'
import test, { type TestContext } from 'node:test'
import { fixture, flush } from '../../../test-utils/vueFixture.ts'

async function mount(t: TestContext, visibility = 'restricted', allow = false) {
  const f = fixture(t)
  const confirm = t.mock.fn((_key: string) => false)
  Object.assign(f.window, { confirm })
  const snapshot = {
    revision: 1,
    visibility,
    published: false,
  }
  const overview = {
    kb_id: 'kb',
    visibility,
    published: false,
    revision: 1,
    owners: [{ kb_id: 'kb', user_id: 'owner-1', username: 'alice', email: 'alice@example.com', created_at: '2026-01-01T00:00:00Z' }],
    role_grants: [],
    user_grants: [],
  }
  const get = t.mock.fn(async () => ({ data: { allow_all_users: allow, settings: structuredClone(snapshot), candidates: [] } }))
  const put = t.mock.fn(async () => {})
  const addKBOwner = t.mock.fn(async () => ({ data: overview.owners }))
  const removeKBOwner = t.mock.fn(async () => ({ data: overview.owners }))
  const upsertKBRoleGrant = t.mock.fn(async () => ({ data: {} }))
  const revokeKBRoleGrant = t.mock.fn(async () => ({ data: {} }))
  const upsertKBUserGrant = t.mock.fn(async () => ({ data: {} }))
  const revokeKBUserGrant = t.mock.fn(async () => ({ data: {} }))
  const listKBGrants = t.mock.fn(async () => ({ data: structuredClone(overview) }))
  const listRoles = t.mock.fn(async () => ({
    data: [
      { id: 'role-biz', code: 'kb_reader', name: 'KB Reader', kind: 'business', status: 'active', permissions: [{ action: 'kb.view', allowed: true, delegable: false }] },
      { id: 'role-iam', code: 'iam_admin', name: 'IAM Admin', kind: 'iam', status: 'active', permissions: [] },
    ],
  }))
  const getPermissionCatalog = t.mock.fn(async () => ({
    data: [
      { action: 'kb.view', resource: 'knowledge_base', category: 'kb', assignable: true },
      { action: 'asset.view', resource: 'knowledge_base', category: 'asset', assignable: true },
      { action: 'iam.role.read', resource: 'platform', category: 'iam', assignable: true },
    ],
  }))
  const { vm } = f.component(new URL('./KBPermissions.vue', import.meta.url), {
    'vue-i18n': { useI18n: () => ({ t: (key: string) => key }) },
    'lucide-vue-next': {},
    '@/components/LocalDateTime.vue': {},
    'tdesign-vue-next': { MessagePlugin: { success() {}, error() {}, warning() {} } },
    '@/utils/request': { get, put },
    '@/api/iam': {
      addKBOwner,
      removeKBOwner,
      upsertKBRoleGrant,
      revokeKBRoleGrant,
      upsertKBUserGrant,
      revokeKBUserGrant,
      listKBGrants,
      listRoles,
      getPermissionCatalog,
    },
  }, { id: 'kb', name: 'name' })
  await flush()
  return {
    vm, put, confirm, get, snapshot,
    addKBOwner, removeKBOwner, upsertKBRoleGrant, revokeKBRoleGrant, upsertKBUserGrant, revokeKBUserGrant,
  }
}

test('暂停全员查看可保留原值或改受限', async t => {
  const { vm, put, confirm } = await mount(t, 'all_users')
  vm.settings.published = true
  await vm.save()
  vm.settings.visibility = 'restricted'
  await vm.save()
  assert.equal(put.mock.callCount(), 2)
  assert.equal(confirm.mock.callCount(), 0)
})

test('暂停期间禁止将受限改为全员', async t => {
  const { vm, put, confirm } = await mount(t)
  vm.settings.visibility = 'all_users'
  await vm.save()
  assert.equal(put.mock.callCount(), 0)
  assert.equal(confirm.mock.callCount(), 0)
})

test('启用全员查看只在确认后提交', async t => {
  const { vm, put, confirm } = await mount(t, 'restricted', true)
  vm.settings.visibility = 'all_users'
  await vm.save()
  assert.equal(confirm.mock.calls[0].arguments[0], 'knowledgeBase.confirmAllUsers')
  assert.equal(put.mock.callCount(), 0)
  confirm.mock.mockImplementation(() => true)
  await vm.save()
  assert.equal(put.mock.callCount(), 1)
})

test('角色授权过滤纯 IAM 角色并调用 IAM 授权接口', async t => {
  const { vm, upsertKBRoleGrant, upsertKBUserGrant, removeKBOwner } = await mount(t)
  assert.deepEqual(vm.assignableRoles.map((r: any) => r.id), ['role-biz'])
  await vm.handleRemoveOwner('owner-1')
  assert.equal(removeKBOwner.mock.callCount(), 0, '最后一位所有者不可移除')

  vm.roleForm.role_id = 'role-biz'
  vm.roleForm.mode = 'inherit'
  await vm.handleSaveRoleGrant()
  assert.equal(upsertKBRoleGrant.mock.callCount(), 1)

  vm.userForm.user_id = 'u-2'
  vm.userForm.permissions = ['kb.view']
  await vm.handleSaveUserGrant()
  assert.equal(upsertKBUserGrant.mock.callCount(), 1)
})

test('冲突保留本地修改与最新变更摘要，刷新失败禁止覆盖', async t => {
  const { vm, put, get, snapshot } = await mount(t)
  vm.settings.published = true
  snapshot.visibility = 'all_users'
  snapshot.revision++
  put.mock.mockImplementationOnce(async () => { throw { status: 409 } })
  await vm.save()
  assert.equal(vm.changedSections(vm.settings), 'kbPermissions.publish')
  assert.equal(vm.changedSections(vm.latest), 'kbPermissions.scope')
  get.mock.mockImplementationOnce(async () => { throw new Error('offline') })
  await vm.load()
  await vm.save()
  assert.equal(vm.conflict, true)
  assert.equal(put.mock.callCount(), 1)
  assert.equal(vm.settings.published, true)
  await vm.load()
  assert.equal(vm.settings.revision, 2)
  assert.equal(vm.conflict, false)
})
