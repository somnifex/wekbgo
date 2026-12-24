import assert from 'node:assert/strict'
import test, { type TestContext } from 'node:test'
import { fixture, flush } from '../../../test-utils/vueFixture.ts'

async function mount(t: TestContext, visibility = 'restricted', allow = false) {
  const f = fixture(t)
  const confirm = t.mock.fn((_key: string) => false)
  Object.assign(f.window, { confirm })
  const candidates = ['active', 'disabled', 'expired', 'revoked', 'removed'].map(status => ({
    status, id: status, kind: 'api_key', name: 'key',
  }))
  const snapshot = {
    revision: 1, visibility, published: false, roles: [], members: [{ user_id: 'owner', role: 'owner', roles: [] }],
    integrations: candidates.slice(1).map(({ id, kind }) => ({ id, kind, level: 'read' })),
  }
  const get = t.mock.fn(async () => ({ data: { allow_all_users: allow, settings: structuredClone(snapshot), candidates } }))
  const put = t.mock.fn(async () => {})
  const { vm } = f.component(new URL('./KBPermissions.vue', import.meta.url), {
    'vue-i18n': { useI18n: () => ({ t: (key: string) => key }) },
    'lucide-vue-next': {},
    'tdesign-vue-next': { MessagePlugin: { success() {}, error() {} } },
    '@/utils/request': { get, put },
  }, { id: 'kb', name: 'name' })
  await flush()
  return { vm, put, confirm, get, snapshot }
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

test('停用、过期、撤销、移除的授权可保留或移除，不能改级别或重新添加', async t => {
  const { vm, put } = await mount(t)
  for (const binding of vm.settings.integrations) {
    assert.equal(vm.canChangeLevel(binding), false)
    assert.equal(vm.label(binding.id, binding.kind).toLowerCase(), 'key · knowledgebase.credential' + binding.id)
  }
  vm.settings.integrations.splice(1, 1)
  vm.machine = 'api_key:expired'
  vm.addIntegration()
  assert.equal(vm.settings.integrations.length, 3)
  assert.equal(vm.integrations.length, 1)
  vm.machine = 'api_key:active'
  vm.addIntegration()
  assert.equal(vm.canChangeLevel(vm.settings.integrations.at(-1)), true)
  await vm.save()
  assert.equal(put.mock.callCount(), 1)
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
