import { expect, test } from '@playwright/test'
import { readFileSync, writeFileSync } from 'node:fs'
import { channel, login } from './client.mjs'

const { E2E_PEER_PORT: peer, E2E_GRPC_PORT: primary, E2E_RECALL_PHASE: phase, E2E_RECALL_FILE: file } = process.env
const text = '松林项目年度检索验收'

async function seed(api) {
  const source = await channel(api, 'fanout')
  const { data: model } = await api('POST', '/models', { name: 'native', type: 'Embedding', channel_id: source.id,
    parameters: { embedding_parameters: { dimension: 768 } } }, 201)
  const rows = []
  for (const port of [primary, peer]) {
    const name = 'station-' + port
    const { data: store } = await api('POST', '/vector-stores', {
      name, engine_type: 'qdrant', connection_config: { host: '127.0.0.1', port: Number(port) },
      index_config: { collection_prefix: 'stations' },
    }, 201)
    const { data: kb } = await api('POST', '/knowledge-bases', {
      name, embedding_model_id: model.id, vector_store_id: store.id,
    }, 201)
    expect(kb.vector_store_id).toBe(store.id)
    const form = new FormData()
    form.append('file', new File([text + ' ' + name], name + '.txt', { type: 'text/plain' }))
    form.append('process_config', JSON.stringify({ summary_enabled: false }))
    const { data: doc } = await api('POST', '/knowledge-bases/' + kb.id + '/knowledge/file', form)
    await expect.poll(async () => (await api('GET', '/knowledge/' + doc.id)).data.parse_status,
      { timeout: 30000 }).toBe('completed')
    rows.push({ kb: kb.id, doc: doc.id })
  }
  writeFileSync(file, JSON.stringify(rows), { flag: 'wx' })
  return rows
}

if (peer) test('两个 Qdrant 实例并行召回与超时恢复 ' + phase, async () => {
  const api = await login()
  const rows = phase === 'both' ? await seed(api) : JSON.parse(readFileSync(file, 'utf8'))
  const search = (query, status = 200) => api('POST', '/knowledge-bases/' + rows[0].kb + '/hybrid-search', {
    knowledge_base_ids: rows.map(row => row.kb), query_text: query, match_count: 4, disable_vector_match: true,
  }, status)
  const start = Date.now()
  const result = await search(text, phase === 'unavailable' ? 400 : 200)
  if (phase === 'partial' || phase === 'unavailable') {
    expect(Date.now() - start).toBeGreaterThanOrEqual(1900)
    expect(Date.now() - start).toBeLessThan(10000)
  }
  if (phase === 'unavailable') {
    expect(result.error.code).toBe(2201)
    return
  }
  const expected = phase === 'partial' ? [rows[0].doc] : rows.map(row => row.doc)
  expect(result.data.map(hit => hit.knowledge_id).sort()).toEqual(expected.sort())
  const empty = await search('深海沉积物')
  expect(empty.data ?? []).toEqual([])
  for (const response of [result, empty]) {
    if (phase === 'partial') {
      expect(response.meta).toEqual({ partial: true, failed_store_count: 1, incomplete_reason: 'store_failure' })
    } else {
      expect(response.meta).toBeUndefined()
    }
  }
})
