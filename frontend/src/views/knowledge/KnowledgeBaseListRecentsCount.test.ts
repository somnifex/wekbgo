import assert from 'node:assert/strict'
import test, { type TestContext } from 'node:test'
import * as vue from 'vue'
import * as sorting from '../../utils/resourceSorting.ts'
import * as helpers from '../../composables/knowledgeBaseSidebarHelpers.ts'
import { fixture, flush } from '../../test-utils/vueFixture.ts'

function makePins(ids: Array<[string, string]>) {
  return ids.map(([type, id], i) => ({ type, id, ts: 1_700_000_000_000 + i }))
}

async function setup(t: TestContext, kbsByCall: any[][], query: Record<string, string> = {}) {
  const f = fixture(t)
  const route = vue.reactive({ params: {}, query })

  let call = 0
  const resources = vue.reactive({
    rawKnowledgeBases: [] as any[],
    async ensureKnowledgeBases() {
      resources.rawKnowledgeBases = [
        ...kbsByCall[Math.min(call++, kbsByCall.length - 1)],
        { id: 'kb-direct-live', name: '直接授权库', directly_granted: true, creator_id: 'user-b' },
      ]
    },
  })

  const pins = {
    favorites: vue.ref(makePins([
      ['kb', 'kb-live'],          // resolves
      ['kb', 'kb-deleted'],       // stale: KB was deleted
      ['agent', 'agent-live'],    // different resource type, not counted here
    ])),
    recents: vue.ref(makePins([
      ['kb', 'kb-live'],          // resolves
      ['kb', 'kb-second'],        // resolves until its deletion snapshot
      ['kb', 'kb-deleted-1'],     // stale
      ['kb', 'kb-direct-live'],   // resolves via direct access
      ['kb', 'kb-revoked'],       // stale: access revoked
    ])),
  }

  const creator = vue.ref('all')
  const page = f.component(new URL('./KnowledgeBaseList.vue', import.meta.url), {
    'lucide-vue-next': {},
    'vue-router': { useRoute: () => route, useRouter: () => ({ replace(next: { query: Record<string, string> }) { route.query = next.query } }) },
    'vue-i18n': { useI18n: () => ({ t: (key: string) => key }) },
    'tdesign-vue-next': { MessagePlugin: { warning() {} } },
    '@/utils/assistantDataChange': { useAssistantDataChange() {} },
    '@/components/settings/useConfirmDelete': { useConfirmDelete: () => ({}) },
    '@/api/knowledge-base': {
      deleteKnowledgeBase: async () => ({}),
      duplicateKnowledgeBase: async () => ({}),
    },
    '@/stores/chatResources': { useChatResourcesStore: () => resources },
    '@/composables/knowledgeBaseSidebarHelpers': helpers,
    '@/stores/ui': { useUIStore: () => vue.reactive({
      showKBEditorModal: false, kbEditorMode: 'create', currentKBId: '', kbEditorType: 'document',
      closeKBEditor() {}, openKBSettings() {}, openCreateKB() {},
    }) },
    '@/stores/auth': { useAuthStore: () => ({
      isSystemAdmin: false, isLiteMode: false, user: { id: 'user-a' },
    }) },
    '@/utils/resourceListSearch': { matchesResourceQuery: () => true },
    '@/utils/resourceSorting': sorting,

    '@/config/contextualGuides': { isContextualGuideDone: () => true },
    '@/composables/useListUrlState': { useListUrlState: () => ({
      scope: vue.ref('all'), creator, query: vue.ref(''),
    }) },
    '@/composables/useKnowledgeBaseActions': {
      KB_SAVED_EVENT: 'wekbgo:kb-saved',
      useKnowledgeBaseActions: () => ({
        openKnowledgeBase() {},
        openCreateKnowledgeBase() {},
        ...pins, favoriteLoadState: vue.ref('ready'),
      }),
    },
  })
  await flush()
  await flush()
  return { ...f, ...page, pins, creator, route, resources }
}

test('recent and favorite counts match the resolved lists, not the raw pins', async t => {
  const f = await setup(t, [
    [{ id: 'kb-live', name: '存活知识库', updated_at: '2026-11-01T00:00:00Z' }],
  ])

  // The recents view renders the resolved list: one own KB + one directly granted KB.
  assert.equal(f.vm.recentsList.length, 2)
  assert.equal(f.vm.kbRecentsCount, 2)
  // The raw pin store still holds 5 kb entries — counting those was the bug.
  assert.equal(f.pins.recents.value.filter((e: any) => e.type === 'kb').length, 5)

  // Favorites resolve to exactly one own KB; the deleted one is dropped.
  assert.equal(f.vm.favoritesList.length, 1)
  assert.equal(f.vm.kbFavoritesCount, 1)
})

test('a later deletion moves the list and the count together', async t => {
  // Second refetch snapshot: one of the two own KBs was deleted meanwhile.
  const f = await setup(t, [
    [{ id: 'kb-live', name: '存活知识库', updated_at: '2026-11-01T00:00:00Z' },
     { id: 'kb-second', name: '稍后删除的库', updated_at: '2026-11-03T00:00:00Z' }],
    [{ id: 'kb-live', name: '存活知识库', updated_at: '2026-11-01T00:00:00Z' }],
  ])
  assert.equal(f.vm.recentsList.length, 3)
  assert.equal(f.vm.kbRecentsCount, 3)

  await f.resources.ensureKnowledgeBases()
  await flush()
  await flush()

  assert.equal(f.vm.recentsList.length, 2)
  assert.equal(f.vm.kbRecentsCount, 2)
})

test('交接深链加载后打开对应库权限面板并保留其他参数', async t => {
  const f = await setup(t, [[{ id: 'kb', name: '资料库', allowed_actions: ['member.manage'] }]],
    { permissions: 'kb', q: '文档' })
  assert.equal(f.vm.permissionKB.id, 'kb')
  assert.equal(f.vm.permissionKB.name, '资料库')
  assert.equal(f.route.query.permissions, undefined)
  assert.equal(f.route.query.q, '文档')
})

test('交接深链不提供已撤权的库或无管理权的面板', async t => {
  const f = await setup(t, [[{ id: 'kb', name: '资料库', allowed_actions: ['asset.preview'] }]])
  for (const id of ['kb', 'removed']) {
    f.route.query.permissions = id
    await flush()
    assert.equal(f.vm.permissionKB, null)
    assert.equal(f.route.query.permissions, undefined)
  }
})

test('缺少模型的提示只针对当前分组可管理的库，撤权后关闭权限面板', async t => {
  const kb = { id: 'kb', name: '示例', allowed_actions: ['kb.configure', 'member.manage'] }
  const { vm, resources } = await setup(t, [[kb]])
  assert.equal(vm.hasUninitializedKbs, true)
  vm.listScope = 'favorites'
  assert.equal(vm.hasUninitializedKbs, false)
  vm.listScope = 'all'
  vm.openPermissions(kb)
  assert.equal(vm.permissionKB.id, 'kb')
  resources.rawKnowledgeBases = [{ ...kb, allowed_actions: ['asset.upload'] }]
  await flush()
  assert.equal(vm.hasUninitializedKbs, false)
  assert.equal(vm.permissionKB, null)
})

test('侧栏收藏变更同步统计并保持归属分组，创建者筛选不改变侧栏数据', async t => {
  const kb = { id: 'kb-live', name: '文档', creator_id: 'user-a' }
  const { vm, creator, resources, pins } = await setup(t, [[kb]])
  creator.value = 'mine'
  assert.equal(vm.kbs.length, 1)
  assert.equal(vm.kbs[0].id, kb.id)
  assert.equal(vm.sectionCounts.mine, 1)
  assert.equal(vm.kbFavoritesCount, 1)
  pins.favorites.value = []
  assert.equal(vm.kbFavoritesCount, 0)
  assert.equal(vm.sectionCounts.mine, 1)
  assert.equal(vm.hasKBCardActions(kb), false)
  for (const action of ['asset.download', 'member.manage', 'kb.configure', 'kb.delete']) {
    assert.equal(vm.hasKBCardActions({ ...kb, allowed_actions: [action] }), true)
  }
  creator.value = 'others'
  assert.equal(vm.kbs[0].id, 'kb-direct-live')
  assert.equal(resources.rawKnowledgeBases.length, 2)
  creator.value = 'all'
  assert.equal(vm.kbs.length, 2)
})

test('最近收藏和最近更新分别排序，收藏页不改变全部页的选择', async t => {
  const { vm, pins } = await setup(t, [[
    { id: 'kb-live', name: 'A', updated_at: '2026-01-01T08:00:00Z' },
    { id: 'kb-second', name: 'B', updated_at: '2026-01-01T09:00:00Z' },
  ]])
  pins.favorites.value = makePins([['kb', 'kb-live'], ['kb', 'kb-second']])
  vm.activeSort = 'name_asc'
  vm.listScope = 'favorites'
  assert.equal(vm.activeSort, null)
  assert.equal(vm.filteredKnowledgeBases[0].id, 'kb-live')
  vm.activeSort = 'updated_desc'
  assert.equal(vm.filteredKnowledgeBases[0].id, 'kb-second')
  vm.listScope = 'all'
  assert.equal(vm.activeSort, 'name_asc')
})
