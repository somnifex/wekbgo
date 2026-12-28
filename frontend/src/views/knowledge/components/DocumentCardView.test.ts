import assert from 'node:assert/strict'
import test from 'node:test'
import { reactive } from 'vue'
import { fixture, flush } from '../../../test-utils/vueFixture.ts'

test('文档卡片原地刷新后菜单操作使用最新修订，换位后旧回调不再生效', async t => {
  const items = reactive([{ id: 'a', revision: 1 }, { id: 'b', revision: 1 }])
  const actions: number[] = []
  const { vm } = fixture(t).component(new URL('./DocumentCardView.vue', import.meta.url), {
    'vue-i18n': { useI18n: () => ({ t: (key: string) => key }) },
    '@/utils/zoom': {}, '@/utils/files': {}, '@/utils/referenceSources': {}, '@/utils/knowledgeProcessingStall': {},
  }, {
    items, kbId: 'kb', selectedIds: new Set(), batchMode: false, canEdit: true, canDownload: true,
    canMutateKnowledge: true, traceAvailableById: {}, moveMenuMode: 'normal', moveTargetKbs: [],
    moveTargetsLoading: false, moveSelectedTargetName: '', moveMode: 'reparse', moveSubmitting: false,
    onAction: (_: string, item: typeof items[number]) => actions.push(item.revision),
  })
  const original = items[0]
  vm.onMenuVisibleChange(true, original, 0)
  items[0] = { id: 'a', revision: 2 }
  await flush()
  vm.handleAction('download', original)
  assert.deepEqual(actions, [2])
  vm.onMenuVisibleChange(true, items[0], 0)
  items.reverse()
  await flush()
  vm.handleAction('download', original)
  vm.handleAction('download', items[0])
  assert.deepEqual(actions, [2])
})
