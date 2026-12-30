import { test, expect } from '@playwright/test'
import { login, unique } from './client.mjs'

test('统一检索校验范围和图谱上限，区分空命中和不可用', async () => {
  const api = await login()
  const { data: kb } = await api('POST', '/knowledge-bases', { name: unique('unified'), indexing_strategy: { keyword_enabled: true, vector_enabled: false } }, 201)
  try {
    const query = { query: 'station', mode: 'hybrid', knowledge_base_ids: [kb.id] }
    for (const invalid of [{ query: ' ' }, { top_k: -1 }, { mode: 'invalid' }, { graph: { max_hops: 5 } }]) {
      await api('POST', '/retrieval/search', { ...query, ...invalid }, 400)
    }
    await api('POST', '/retrieval/search', { ...query, knowledge_ids: ['missing'] }, 403)
    await api('POST', '/retrieval/search', { ...query, mode: 'graph' }, 503)
    const { data } = await api('POST', '/retrieval/search', query)
    expect(data.results).toEqual([])
    expect(data.partial).toBe(false)
    const mixed = await api('POST', '/retrieval/search', { ...query, mode: 'combined', sources: ['hybrid', 'graph'] })
    expect(mixed.data.partial).toBe(true)
  } finally {
    await api('DELETE', '/knowledge-bases/' + kb.id, undefined, [200, 202])
  }
})
