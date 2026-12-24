import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import test, { type TestContext } from 'node:test'
import * as vue from 'vue'
import { fixture, flush } from '../../test-utils/vueFixture'

const source = readFileSync(new URL('./useSearch.ts', import.meta.url), 'utf8')

async function setup(t: TestContext, n: number, locked?: string, incompatible = false) {
  const f = fixture(t)
  const rows = Array.from({ length: n }, (_, i) => ({
    id: String(i + 1), name: 'Library ' + (i + 1), search_group: incompatible && i === 1 ? 2 : 1,
  }))
  const identity = vue.ref('first')
  const enabled = vue.ref(true)
  const calls: string[][] = []
  const scopes: AbortSignal[] = []
  let denied = false
  const mod = f.evaluate(source, {
    vue,
    '@/api/knowledge-base': {
      async listKnowledgeBases(params: { search_scope: boolean; signal: AbortSignal }) {
        assert.equal(params.search_scope, true)
        scopes.push(params.signal)
        return { success: true, data: rows.slice() }
      },
      async knowledgeSemanticSearch(params: { knowledge_base_ids: string[] }) {
        const ids = Array.from(params.knowledge_base_ids)
        calls.push(ids)
        if (denied) throw { status: 403 }
        return { success: true, data: [{ knowledge_base_id: ids[0], knowledge_id: 'doc', match_type: 1 }] }
      },
    },
  })
  const { vm } = f.mount({ setup: () => mod.useCmdkSearch({
    enabled: () => enabled.value, identity: () => identity.value,
    lockedKbIds: () => locked ? [locked] : [],
  }) })
  await flush()
  const advance = async () => { await flush(); t.mock.timers.tick(350); await flush() }
  vm.query = 'phrase'
  await advance()
  return { vm, rows, enabled, identity, scopes, advance, calls, deny() { denied = true } }
}

for (const n of [0, 1, 32, 33, 65]) {
  test('searches only a complete scope at library count ' + n, async t => {
    const f = await setup(t, n)
    if (n === 0) {
      assert.equal(f.vm.scopeIssue, 'empty')
      assert.deepEqual(f.calls, [])
    } else if (n <= 32) {
      assert.deepEqual(f.calls, [f.rows.map(r => r.id)])
      assert.equal(f.vm.fileGroups[0].chunks[0].match_type, 'keyword')
    } else {
      assert.equal(f.vm.scopeIssue, 'limit')
      f.vm.setSelection(f.rows.map(r => r.id))
      await f.advance()
      assert.deepEqual(f.calls, [])
      f.vm.setSelection(['33'])
      await f.advance()
      f.vm.setSelection(['1', '33', String(n)])
      await f.advance()
      assert.deepEqual(f.calls, [['33'], n === 33 ? ['1', '33'] : ['1', '33', '65']])
    }
  })
}

test('incompatible groups require an explicit compatible selection', async t => {
  const f = await setup(t, 3, undefined, true)
  assert.equal(f.vm.scopeIssue, 'incompatible')
  f.vm.setSelection(['1', '2'])
  await f.advance()
  assert.deepEqual(f.calls, [])
  f.vm.setSelection(['1', '3'])
  await f.advance()
  assert.deepEqual(f.calls, [['1', '3']])
})

test('locked library cannot be cleared, broadened or replaced', async t => {
  const f = await setup(t, 65, '33')
  f.vm.setSelection([])
  f.vm.setSelection(['1'])
  f.vm.setSelection(['1', '33'])
  await f.advance()
  assert.deepEqual(f.calls, [['33']])
  f.rows.splice(32, 1)
  await f.vm.reloadScope()
  assert.equal(f.vm.scopeIssue, 'unavailable')
  assert.equal(f.vm.totalChunks, 0)
})

test('revocation invalidates results and refreshes once without resubmitting', async t => {
  const f = await setup(t, 2)
  assert.equal(f.vm.totalChunks, 1)
  f.rows.shift()
  f.deny()
  f.vm.query = 'next'
  assert.equal(f.vm.totalChunks, 0)
  await f.advance()
  await f.advance()
  f.vm.retrySearch()
  assert.equal(f.scopes.length, 2)
  assert.equal(f.vm.scopeIssue, 'changed')
  assert.equal(f.vm.knowledgeBases.length, 1)
  assert.equal(f.calls.length, 2)
})

test('account switch removes the old query and each opening loads a fresh scope', async t => {
  const f = await setup(t, 1)
  f.identity.value = 'second'
  assert.equal(f.vm.totalChunks, 0)
  assert.equal(f.vm.query, '')
  assert.ok(f.scopes[0].aborted)
  await f.advance()
  f.enabled.value = false
  f.enabled.value = true
  await f.advance()
  assert.equal(f.scopes.length, 3)
  assert.equal(f.calls.length, 1)
})

test('scope picker keeps draft selections across name filters and supports a single result with Enter', async t => {
  const f = fixture(t)
  const mod = f.evaluate(source, { vue, '@/api/knowledge-base': {} })
  const rows = Array.from({ length: 65 }, (_, i) => ({ id: String(i + 1), name: 'Library ' + (i + 1) }))
  const applied: string[][] = []
  const { vm } = f.component(new URL('./SearchScope.vue', import.meta.url), {
    'vue-i18n': { useI18n: () => ({ t: (key: string) => key }) },
    'lucide-vue-next': {}, './useSearch': mod,
  }, {
    rows, locked: false, loading: false, issue: 'limit', selected: [], editing: true,
    onApply: (ids: string[]) => applied.push(Array.from(ids)),
  })
  vm.filterText = 'library 33'
  assert.equal(vm.matches.length, 1)
  vm.draft = [vm.matches[0].id]
  vm.filterText = 'library 65'
  vm.draft.push(vm.matches[0].id)
  vm.apply()
  assert.deepEqual(applied, [['33', '65']])
  vm.selectOnlyMatch({ isComposing: true })
  assert.equal(applied.length, 1)
  vm.selectOnlyMatch({ isComposing: false })
  assert.deepEqual(applied[1], ['65'])
})
