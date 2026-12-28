import { expect, test } from '@playwright/test'
import { readFileSync, writeFileSync } from 'node:fs'
import { channel, login, origin, user } from './client.mjs'

const { E2E_RECALL_PHASE: phase, E2E_RECALL_FILE: file } = process.env
const reader = { email: 'reader@example.test', password: user.password }
const station = '松林站位于东港'
const waiting = '南山调度年度报告'

async function setup(api) {
  const source = await channel(api, 'restore')
  const { data: chat } = await api('POST', '/models', { name: 'graph-restore', type: 'KnowledgeQA', channel_id: source.id }, 201)
  const { data: model } = await api('POST', '/models', { name: 'native', type: 'Embedding', channel_id: source.id,
    parameters: { embedding_parameters: { dimension: 768 } } }, 201)
  const { data: kb } = await api('POST', '/knowledge-bases', {
    name: '车站资料', summary_model_id: chat.id, embedding_model_id: model.id,
    indexing_strategy: { graph_enabled: true, vector_enabled: true, keyword_enabled: true },
    extract_config: { enabled: true, text: '提取车站及其位置', tags: ['位于'],
      nodes: [{ name: '车站' }, { name: '城市' }], relations: [{ node1: '车站', type: '位于', node2: '城市' }] },
  }, 201)
  const { data: other } = await api('POST', '/knowledge-bases', { name: '调度资料', embedding_model_id: model.id }, 201)
  const account = await api('POST', '/auth/register', { username: 'ReaderTest', ...reader }, 201)
  const { data: role } = await api('POST', '/iam/roles', { code: 'station_reader', name: '车站读者', kind: 'business',
    permissions: ['kb.view', 'asset.view', 'asset.download', 'search.execute'].map(action => ({ action, allowed: true })),
  }, 201)
  await api('POST', '/iam/users/' + account.user.id + '/roles', { role_id: role.id }, 201)
  await api('PUT', '/iam/knowledge-bases/' + kb.id + '/role-grants', { role_id: role.id, mode: 'inherit' })
  const permissions = '/knowledge-bases/' + kb.id + '/permissions'
  const { settings } = (await api('GET', permissions)).data
  await api('PUT', permissions, { ...settings, published: true })
  return { kb: kb.id, other: other.id, role: role.id }
}

async function upload(api, id, text) {
  const form = new FormData()
  form.append('file', new File([text], text + '.txt', { type: 'text/plain' }))
  form.append('process_config', JSON.stringify({ summary_enabled: false }))
  return (await api('POST', '/knowledge-bases/' + id + '/knowledge/file', form)).data.id
}

async function verifySearch(api, kb, doc, text) {
  await expect.poll(async () => (await api('GET', '/knowledge/' + doc)).data, { timeout: 45000 })
    .toMatchObject({ parse_status: 'completed', pending_subtasks_count: 0 })
  for (const flags of [{ disable_vector_match: true }, { disable_keywords_match: true }, {}]) {
    const { data } = await api('POST', '/knowledge-bases/' + kb + '/hybrid-search', {
      query_text: text, match_count: 4, vector_threshold: 0.1, ...flags,
    })
    expect(data.map(hit => hit.knowledge_id)).toEqual([doc])
  }
}

if (process.env.E2E_RESTORE_STACK) test('主库、原件、检索、图谱、读者权限和排队任务联合恢复 ' + phase, async () => {
  test.setTimeout(120000)
  const api = await login()
  const state = phase === 'write' ? await setup(api) : JSON.parse(readFileSync(file, 'utf8'))
  const { kb, other, role } = state
  if (phase === 'queue') {
    state.queued = await upload(api, other, waiting)
    expect((await api('GET', '/knowledge/' + state.queued)).data.parse_status).toBe('pending')
    writeFileSync(file, JSON.stringify(state))
    return
  }
  const base = '/knowledge-bases/' + kb
  if (phase === 'write') state.doc = await upload(api, kb, station)
  const { doc } = state
  await verifySearch(api, kb, doc, station)
  const graph = async () => (await api('POST', base + '/graph-search', { query: '松林' })).data
  const verifyGraph = async (id, text) => {
    const result = await graph()
    expect(result.entities.map(row => row.name).sort()).toEqual(['东港', '松林站'])
    const from = result.entities.find(row => row.name === '松林站')
    const to = result.entities.find(row => row.name === '东港')
    expect([...from.attributes].sort()).toEqual(['第"6"站', '编号"600"'].sort())
    expect(result.source_chunks).toHaveLength(1)
    const [source] = result.source_chunks
    expect(source).toMatchObject({ knowledge_id: id, content: text })
    for (const entity of result.entities) expect(entity).toMatchObject({ knowledge_id: id, source_chunk_ids: [source.id] })
    expect(result.relationships).toEqual([expect.objectContaining({
      source_id: from.id, target_id: to.id, type: '位于', source_chunk_ids: [source.id],
    })])
    return source
  }
  const chunk = await verifyGraph(doc, station)
  const { token } = await api('POST', '/auth/login', reader)
  const headers = { Authorization: 'Bearer ' + token, 'Content-Type': 'application/json' }
  const download = id => fetch(origin + '/api/v1/knowledge/' + id + '/download', { headers })
  const search = () => fetch(origin + '/api/v1' + base + '/hybrid-search', {
    method: 'POST', headers, body: JSON.stringify({ query_text: station, match_count: 4 }),
  })
  expect(await (await download(doc)).text()).toBe(station)
  expect((await (await search()).json()).data.map(row => row.knowledge_id)).toEqual([doc])
  if (phase === 'write') {
    writeFileSync(file, JSON.stringify({ ...state, chunk: chunk.id }), { flag: 'wx' })
    return
  }
  expect(chunk.id).toBe(state.chunk)
  await verifySearch(api, other, state.queued, waiting)
  expect((await download(state.queued)).status).toBe(404)
  await api('DELETE', '/iam/knowledge-bases/' + kb + '/role-grants/' + role)
  expect((await download(doc)).status).toBe(404)
  expect([403, 404]).toContain((await search()).status)
  const updates = base + '/document-updates'
  const batch = 'before-delete'
  const selection = { mode: 'quick', threshold: 60, batch_id: batch, knowledge_ids: [doc] }
  expect((await api('POST', updates + '/detect', selection)).data).toBe(1)
  await api('DELETE', '/knowledge/' + doc)
  await expect.poll(async () => (await api('GET', '/knowledge/' + doc, undefined, [200, 404])).httpStatus,
    { timeout: 30000 }).toBe(404)
  await expect.poll(async () => {
    const { items } = (await api('GET', updates + '?tab=tasks')).data
    const jobs = items.filter(item => item.knowledge_id === doc)
    return jobs.some(item => item.mode === 'quick') && jobs.every(item =>
      ['completed', 'cancelled'].includes(item.status) && !item.error_message)
  }, { timeout: 45000 }).toBe(true)
  expect(await graph()).toMatchObject({ entities: [], relationships: [], source_chunks: [] })
  const hits = await api('POST', base + '/hybrid-search', { query_text: station, match_count: 4 })
  expect(hits.data ?? []).toEqual([])
  await verifySearch(api, other, state.queued, waiting)

  // Exercise a new extraction, not just reads from the restored Neo4j volume.
  const revised = station + '，站点编号为600'
  const replacement = await upload(api, kb, revised)
  expect(replacement).not.toBe(doc)
  await verifySearch(api, kb, replacement, revised)
  const fresh = await verifyGraph(replacement, revised)
  expect(fresh.id).not.toBe(chunk.id)
})
