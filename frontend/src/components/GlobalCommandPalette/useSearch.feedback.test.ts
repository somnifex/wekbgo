import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import test, { type TestContext } from 'node:test'
import * as vue from 'vue'
import { fixture, flush } from '../../test-utils/vueFixture'

type Reply = { success: boolean; data?: unknown }
function deferred<T>() {
  let resolve!: (value: T) => void
  let reject!: (error: Error) => void
  const promise = new Promise<T>((done, fail) => { resolve = done; reject = fail })
  return { promise, resolve, reject }
}
const source = readFileSync(new URL('./useSearch.ts', import.meta.url), 'utf8')
const emptyKnowledge = { success: true, data: [] }
const knowledgeHit = { success: true, data: [{ id: 'chunk', knowledge_id: 'document', knowledge_base_id: 'kb', knowledge_title: 'Handbook', content: 'Passage' }] }

async function setup(t: TestContext, options: { noKbs?: boolean; discoveryFails?: boolean; scoped?: string[] } = {}) {
  const f = fixture(t)
  const scope = vue.ref(options.scoped ?? [])
  let discoveryFails = options.discoveryFails ?? false
  let discoveries = 0
  const knowledge: Array<ReturnType<typeof deferred<Reply>> & { query: string }> = []
  t.mock.method(console, 'error', () => {})
  const mod = f.evaluate(source, {
    vue,
    '@/api/knowledge-base': {
      async listKnowledgeBases() {
        discoveries++
        if (discoveryFails) throw new Error('Unavailable')
        return { success: true, data: options.noKbs ? [] : [{ id: 'kb', name: 'Library' }] }
      },
      knowledgeSemanticSearch(params: { query: string }) {
        const request = { ...deferred<Reply>(), query: params.query }
        knowledge.push(request)
        return request.promise
      },
    },
  })
  const mounted = f.mount({ setup: () => mod.useCmdkSearch({ lockedKbIds: () => scope.value }) })
  await flush()
  const start = async (query = 'question') => {
    mounted.vm.query = query
    await flush()
    t.mock.timers.tick(350)
    await flush()
  }
  const failures = () => Array.from(mounted.vm.searchFailures ?? [])
  return { ...mounted, scope, knowledge, start, failures,
    discoveries: () => discoveries,
    setDiscoveryFailure: (value: boolean) => { discoveryFails = value },
  }
}

test('a failed KB search can be retried without calling the chat API', async t => {
  const f = await setup(t)
  await f.start()
  f.knowledge[0].reject(new DOMException('Timed out', 'TimeoutError'))
  await flush()
  assert.deepEqual(f.failures(), ['knowledge'])
  assert.equal(f.vm.loading, false)
  f.vm.retrySearch()
  await flush()
  assert.equal(f.vm.loading, true)
  f.knowledge[1].resolve(knowledgeHit)
  await flush()
  assert.deepEqual(f.failures(), [])
  assert.equal(f.vm.fileGroups[0].title, 'Handbook')
  assert.equal(f.vm.loading, false)
})

for (const data of [[], null]) {
  test('empty knowledge result ' + JSON.stringify(data) + ' is successful', async t => {
    const f = await setup(t)
    await f.start()
    f.knowledge[0].resolve({ success: true, data })
    await flush()
    assert.deepEqual(f.failures(), [])
    assert.equal(f.vm.hasSearched, true)
    assert.equal(f.vm.loading, false)
    assert.equal(f.vm.fileGroups.length, 0)
  })
}

for (const reply of [{ success: false }, { success: true }, { success: true, data: {} }]) {
  test(`unsuccessful or malformed knowledge response ${JSON.stringify(reply)} is a failure`, async t => {
    const f = await setup(t)
    await f.start()
    f.knowledge[0].resolve(reply)
    await flush()
    assert.deepEqual(f.failures(), ['knowledge'])
    assert.equal(f.vm.loading, false)
  })
}

test('failed KB discovery is reported and retried instead of being treated as no accessible KBs', async t => {
  const f = await setup(t, { discoveryFails: true })
  await f.start()
  assert.equal(f.vm.scopeIssue, 'failed')
  assert.equal(f.knowledge.length, 0)
  const before = f.discoveries()
  f.setDiscoveryFailure(false)
  await f.vm.reloadScope()
  await f.start()
  assert.ok(f.discoveries() > before)
  f.knowledge[0].resolve(knowledgeHit)
  await flush()
  assert.deepEqual(f.failures(), [])
  assert.equal(f.vm.fileGroups[0].title, 'Handbook')
})

test('no accessible KBs is a successful empty branch', async t => {
  const empty = await setup(t, { noKbs: true })
  await empty.start()
  await flush()
  assert.equal(empty.knowledge.length, 0)
  assert.deepEqual(empty.failures(), [])
  assert.equal(empty.vm.scopeIssue, 'empty')
})

test('locked KBs still require server authorization', async t => {
  const scoped = await setup(t, { scoped: ['kb'], discoveryFails: true })
  await scoped.start()
  assert.equal(scoped.knowledge.length, 0)
  assert.equal(scoped.vm.scopeIssue, 'failed')
})

test('retry preserves query and scope and ignores duplicate clicks while a retry is pending', async t => {
  const f = await setup(t, { scoped: ['kb'] })
  await f.start('  question  ')
  f.knowledge[0].reject(new Error('Unavailable'))
  await flush()
  f.vm.retrySearch()
  f.vm.retrySearch()
  await flush()
  assert.equal(f.knowledge.length, 2)
  assert.equal(f.knowledge[1].query, 'question')
  assert.equal(f.vm.query, '  question  ')
  assert.deepEqual(f.scope.value, ['kb'])
  f.knowledge[1].resolve(emptyKnowledge)
  await flush()
  assert.deepEqual(f.failures(), [])
  f.vm.query = ''
  await flush()
  f.vm.retrySearch()
  await flush()
  assert.equal(f.knowledge.length, 2)
})

for (const change of ['query', 'scope', 'clear', 'unmount'] as const) {
  test(`${change} invalidates a late failure from the previous search`, async t => {
    const f = await setup(t)
    await f.start('old query')
    if (change === 'query') f.vm.query = 'new query'
    if (change === 'scope') f.scope.value = ['kb']
    if (change === 'clear') { f.vm.query = '' }
    if (change === 'unmount') f.close()
    await flush()
    f.knowledge[0].reject(new Error('Old failure'))
    await flush()
    assert.deepEqual(f.failures(), [])
    if (change !== 'unmount') assert.equal(f.vm.hasSearched, false)
  })
}
