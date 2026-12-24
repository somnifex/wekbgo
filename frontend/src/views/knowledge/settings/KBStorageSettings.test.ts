import assert from 'node:assert/strict'
import test, { type TestContext } from 'node:test'
import { fixture, flush } from '../../../test-utils/vueFixture.ts'

async function mount(f: ReturnType<typeof fixture>, defaultID: string | null, storageBackendId = '', hasFiles = false) {
  const events: string[] = []
  const page = f.component(new URL('./KBStorageSettings.vue', import.meta.url), {
    'lucide-vue-next': {},
    '@/stores/auth': { useAuthStore: () => ({ isSystemAdmin: false }) },
    '@/stores/ui': { useUIStore: () => ({}) },
    '@/api/storage-backend': { listStorageBackendOptions: async () => ({
      data: [
        { id: 'one', provider: 'local', status: 'active' },
        { id: 'two', provider: 'local', status: 'active' },
        { id: 'off', provider: 'local', status: 'disabled' },
      ],
      default_storage_backend_id: defaultID,
    }) },
  }, { storageBackendId, hasFiles, 'onUpdate:storageBackendId': (id: string) => events.push(id) })
  await flush()
  assert.deepEqual(events, [])
  return { vm: page.vm, events }
}

test('同提供商多实例使用默认 ID 且优先显示已绑定实例', async t => {
  const f = fixture(t)
  const { vm, events } = await mount(f, 'two')
  assert.equal(vm.selected.id, 'two')
  vm.handleChange('off')
  vm.handleChange('one')
  assert.deepEqual(events, ['one'])
  const { vm: existing, events: locked } = await mount(f, 'two', 'one', true)
  assert.equal(existing.selected.id, 'one')
  existing.handleChange('two')
  assert.deepEqual(locked, [])
  assert.equal(existing.selected.id, 'one')
})

test('缺失或禁用默认实例时不自动选中首项', async t => {
  const f = fixture(t)
  for (const id of [null, 'off', 'missing']) {
    const { vm } = await mount(f, id)
    assert.equal(vm.localID, '')
    assert.equal(vm.selected, undefined)
  }
})
