import assert from 'node:assert/strict'
import test from 'node:test'
import { reactive, ref } from 'vue'
import { fixture, flush } from '../test-utils/vueFixture.ts'
import * as helpers from '../composables/knowledgeBaseSidebarHelpers.ts'

test('收藏变更只重算侧栏，折叠列表同步，不触发全量刷新', async t => {
  const favorites = ref([{ type: 'kb', id: 'b' }])
  const resources = reactive({
    rawKnowledgeBases: ['a', 'b'].map(id => ({ id, name: id })),
    ensureKnowledgeBases: t.mock.fn(async () => {}),
  })
  const { vm } = fixture(t).component(new URL('./KnowledgeBaseSidebar.vue', import.meta.url), {
    'vue-router': { useRoute: () => ({}) },
    'vue-i18n': { useI18n: () => ({ t: (key: string) => key }) },
    '@/stores/ui': { useUIStore: () => ({}) },
    '@/stores/chatResources': { useChatResourcesStore: () => resources },
    '@/composables/useKnowledgeBaseActions': {
      ...helpers,
      useKnowledgeBaseActions: () => ({
        favorites, favoriteLoadState: ref('ready'), isFavoritePending: () => false,
        toggleFavoriteKb(id: string) { favorites.value.unshift({ type: 'kb', id }) },
      }),
    },
  }, { collapsed: false })
  await flush()
  assert.equal(vm.switcherKnowledgeBases[0].id, 'b')
  await vm.handleToggleFavorite('a')
  assert.equal(vm.sections[0].items.length, 2)
  assert.equal(vm.sections[1].key, 'regular')
  assert.equal(vm.sections[1].items.length, 0)
  assert.equal(vm.switcherKnowledgeBases[0].id, 'a')
  resources.rawKnowledgeBases = resources.rawKnowledgeBases.slice(1)
  assert.equal(vm.sections[0].items.length, 1)
  favorites.value = []
  assert.equal(vm.sections.length, 1)
  assert.equal(vm.sections[0].key, 'regular')
  assert.equal(resources.ensureKnowledgeBases.mock.callCount(), 1)
})
