import assert from 'node:assert/strict'
import test from 'node:test'
import { fixture } from '../test-utils/vueFixture.ts'

test('模型可选用，新增仅限允许编辑且提供入口的管理员', t => {
  const f = fixture(t)
  const onAddModel = t.mock.fn()
  const values: string[] = []
  function mount(isSystemAdmin: boolean, disabled = false, bound = true, allModels: object[] = []) {
    return f.component(new URL('./ModelSelector.vue', import.meta.url), {
      'vue-i18n': { useI18n: () => ({ t: (key: string) => key }) },
      'lucide-vue-next': {}, 'tdesign-vue-next': {}, '@/utils/contextWindow': {}, '@/utils/modelDefaults': {},
      '@/stores/auth': { useAuthStore: () => ({ isSystemAdmin }) },
      '@/stores/chatResources': { useChatResourcesStore: () => ({ allModels: [] }) },
    }, {
      disabled, modelType: 'Embedding', allModels, onAddModel: bound ? onAddModel : undefined,
      'onUpdate:selectedModelId': (id: string) => values.push(id),
    }).vm
  }
  const user = mount(false)
  assert.equal(user.placeholderText, 'knowledgeBase.contactAdmin')
  for (const vm of [user, mount(true, true), mount(true, false, false)]) {
    assert.equal(vm.canAdd, false)
    vm.handleModelChange('__add_model__')
  }
  assert.equal(onAddModel.mock.callCount(), 0)
  const admin = mount(true)
  admin.handleModelChange('__add_model__')
  assert.equal(onAddModel.mock.callCount(), 1)
  const picker = mount(false, false, true, [
    { id: 'embedding', type: 'Embedding', status: 'active' },
    { id: 'failed', type: 'Embedding', status: 'download_failed' },
  ])
  assert.equal(picker.models.length, 1)
  picker.handleModelChange('failed')
  picker.handleModelChange('embedding')
  assert.deepEqual(values, ['embedding'])
})
