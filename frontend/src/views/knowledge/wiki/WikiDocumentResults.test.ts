import assert from 'node:assert/strict'
import test from 'node:test'
import { fixture, flush } from '../../../test-utils/vueFixture.ts'

for (const canEdit of [true, false]) {
  test('Wiki document results respect permissions and missing token reports, canEdit=' + canEdit, async t => {
    let retries = 0
    const f = fixture(t)
    const { vm } = f.component(new URL('./WikiDocumentResults.vue', import.meta.url), {
      'vue-i18n': { useI18n: () => ({ t: (key: string) => key }) },
      'tdesign-vue-next': { MessagePlugin: { success() {}, error() {} } },
      '@/api/wiki': {
        listWikiDocuments: async () => ({ data: { documents: [{
          can_retry: true, knowledge_id: 'd1', model_calls: 2, reported_calls: 1, tokens: 51,
        }], total: 1 } }),
        retryWikiDocuments: async () => { ++retries; return { data: { requeued: 1 } } },
      },
    }, { kbId: 'kb-a', canEdit })
    await flush()
    const doc = vm.documents[0]
    assert.equal(vm.tokens(doc), '—')
    assert.equal(vm.tokens({ ...doc, reported_calls: 2 }), '51')
    assert.equal(vm.tokens({ ...doc, reported_calls: 2, tokens: 0 }), '0')
    assert.equal(vm.reason('https://internal.invalid/'), 'common.operationFailed')
    await vm.retry(doc)
    assert.equal(retries, Number(canEdit))
  })
}

test('切库重建文档抽屉后，旧库的关联页和重试响应均失效', async t => {
  const f = fixture(t)
  let finishRetry!: (value: unknown) => void
  let finishPages!: (value: unknown) => void
  const retry = new Promise(resolve => { finishRetry = resolve })
  const related = new Promise(resolve => { finishPages = resolve })
  const loaded: string[] = []
  const notices: string[] = []
  const mount = (kbId: string) => f.component(new URL('./WikiDocumentResults.vue', import.meta.url), {
    'vue-i18n': { useI18n: () => ({ t: (key: string) => key }) },
    'tdesign-vue-next': { MessagePlugin: { success: (value: string) => notices.push(value) } },
    '@/api/wiki': {
      listWikiDocuments: async (id: string) => {
        loaded.push(id)
        return { documents: [{ knowledge_id: id, can_retry: true }], total: 1 }
      },
      listWikiPages: () => related,
      retryWikiDocuments: () => retry,
    },
  }, { kbId, canEdit: kbId === 'a' })
  const a = mount('a')
  await flush()
  const pages = a.vm.showRelated('a')
  const save = a.vm.retry(a.vm.documents[0])
  a.close()
  const b = mount('b')
  await flush()
  finishPages({ pages: [{ slug: 'old' }], total: 1 })
  finishRetry({ requeued: 1 })
  await Promise.all([pages, save])
  assert.deepEqual(loaded, ['a', 'b'])
  assert.deepEqual(notices, [])
  assert.equal(a.vm.related.length, 0)
  assert.equal(b.vm.documents[0].knowledge_id, 'b')
  assert.equal(b.vm.related.length, 0)
})
