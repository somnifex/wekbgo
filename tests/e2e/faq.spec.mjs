import { test, expect } from '@playwright/test'
import { channel, checkIndex, embeddingGate, login, mockOrigin, unique } from './client.mjs'

const checkFAQIndex = (id, rows) => checkIndex([id], rows, ['chunk_id', 'is_enabled', 'is_recommended'])

async function faqLibrary() {
  const api = await login()
  const source = await channel(api, 'faq')
  const { data: embedding } = await api('POST', '/models', {
    name: 'native', type: 'Embedding', channel_id: source.id,
    parameters: { embedding_parameters: { dimension: 768 } },
  }, 201)
  const { data: kb } = await api('POST', '/knowledge-bases', {
    name: unique('faq'), type: 'faq', embedding_model_id: embedding.id,
  }, 201)
  const path = '/knowledge-bases/' + kb.id + '/faq'
  return { api, path, source, kb }
}

for (const scenario of ['追加不同题', '追加同题', '替换']) {
  test('问答并发写入保留用户新增答案 ' + scenario, async () => {
    test.setTimeout(75000)
    const { api, path, source } = await faqLibrary()
    const { name, gate } = embeddingGate()
    const existing = { standard_question: '原站点在哪里？', answers: ['东岸'] }
    const incoming = { standard_question: '新站点在哪里？', answers: ['西岸'] }
    const manual = { standard_question: scenario === '追加同题' ? incoming.standard_question : '几点开放？', answers: ['九点'] }
    await api('POST', path + '/entry', existing)
    await api('PUT', source.path, { base_url: mockOrigin + '/' + name + '/v1' })
    const mode = scenario === '替换' ? 'replace' : 'append'
    const { data } = await api('POST', path + '/entries', { entries: [incoming], mode })
    const poll = { timeout: 25000 }
    try {
      await expect.poll(async () => (await gate('GET')).waiting, poll).toBe(true)
      await api('PUT', source.path, { base_url: mockOrigin + '/v1' })
      await api('POST', path + '/entry', manual)
    } finally {
      await gate('POST')
    }
    let result
    await expect.poll(async () => {
      result = (await api('GET', '/faq/import/progress/' + data.task_id)).data
      return result.status
    }, poll).toMatch(/^(completed|failed)$/)
    const appended = scenario === '追加不同题'
    const expected = appended ? [existing, manual, incoming] : [existing, manual]
    const rows = (await api('GET', path + '/entries?page=1&page_size=20')).data
    expect(rows.total).toBe(expected.length)
    expect(rows.data).toEqual(expect.arrayContaining(expected.map(row => expect.objectContaining(row))))
    expect(result.status).toBe(appended ? 'completed' : 'failed')
    expect(result.success_count ?? 0).toBe(appended ? 1 : 0)
  })
}

test('问答库第二批向量被拒后保留首批，替换失败不删除已有条目', async () => {
  test.setTimeout(100000)
  const { api, path, kb } = await faqLibrary()
  const submit = async (entries, mode, expected) => {
    const { data } = await api('POST', path + '/entries', { entries, mode })
    let result
    await expect.poll(async () => {
      result = (await api('GET', '/faq/import/progress/' + data.task_id)).data
      return result.status
    }, { timeout: 25000 }).toMatch(/^(completed|failed)$/)
    expect(result.status).toBe(expected)
    return result
  }
  const questions = async () => {
    const { data } = await api('GET', path + '/entries?page=1&page_size=100')
    expect(data.data.length).toBe(data.total)
    await checkFAQIndex(kb.id, data.data)
    return data.data.map(row => row.standard_question).sort()
  }
  const first = Array.from({ length: 50 }, (_, i) => ({ standard_question: '观测站编号' + i + '在哪里？', answers: ['河岸' + i] }))
  const rejected = { standard_question: 'E2E_REJECT_VECTOR 观测站？', answers: ['待核对'] }
  const initial = first.map(row => row.standard_question).sort()
  const failed = await submit([...first, rejected], 'append', 'failed')
  expect(failed).toMatchObject({ total: 51, processed: 50, success_count: 50, added_count: 50 })
  expect(await questions()).toEqual(initial)
  const replacement = first.map(row => ({ ...row, standard_question: '新' + row.standard_question }))
  const rolledBack = await submit([...replacement, rejected], 'replace', 'failed')
  expect(rolledBack.success_count ?? 0).toBe(0)
  expect(await questions()).toEqual(initial)
  expect((await submit([replacement[0]], 'append', 'completed')).success_count).toBe(1)
  expect(await questions()).toEqual([...initial, replacement[0].standard_question].sort())
})

test('问答库单条创建、追加、仅校验与替换保留推荐及启用状态', async () => {
  const { api, path, kb } = await faqLibrary()
  const list = async () => (await api('GET', path + '/entries?page=1&page_size=20')).data.data
  const upload = async (entries, mode = 'append', dry_run = false) => {
    const { data } = await api('POST', path + '/entries', { entries, mode, dry_run })
    let status
    await expect.poll(async () => {
      status = (await api('GET', '/faq/import/progress/' + data.task_id)).data
      return status.status
    }, { timeout: 25000 }).toMatch(/^(completed|failed)$/)
    expect(status.status, status.message).toBe('completed')
    expect(status.processed).toBe(entries.length)
    return status
  }
  const one = { standard_question: '周末可以预约吗？', answers: ['可以'], is_recommended: false }
  const two = { standard_question: '开放时间？', answers: ['上午九点'], is_enabled: false, is_recommended: false }
  const three = { standard_question: '折扣为 10% 的地点在哪里？', answers: ['东门_1'], similar_questions: [] }
  await api('POST', path + '/entry', one)
  expect(await list()).toEqual([expect.objectContaining(one)])
  const four = { standard_question: '预约入口？', answers: ['官网'], is_enabled: false, is_recommended: true }
  const initial = await upload([two, three, four])
  expect(initial.success_count).toBe(3)
  const rows = await list()
  expect(rows).toHaveLength(4)
  await checkFAQIndex(kb.id, rows)
  expect(rows).toEqual(expect.arrayContaining([expect.objectContaining(two), expect.objectContaining(four),
    expect.objectContaining({ standard_question: three.standard_question, answers: three.answers, is_recommended: true })]))
  for (const [field, keyword] of [['standard_question', '%'], ['answers', '_'], ['similar_questions', '%']]) {
    const { data } = await api('GET', path + '/entries?search_field=' + field + '&keyword=' + encodeURIComponent(keyword))
    expect(data.data.map(row => row.standard_question)).toEqual(field === 'similar_questions' ? [] : [three.standard_question])
  }
  const merged = await upload([{ standard_question: two.standard_question, answers: ['上午十点'] }])
  expect(merged.merged_count).toBe(1)
  expect((await list()).find(row => row.standard_question === two.standard_question)).toMatchObject({
    is_enabled: false, is_recommended: false,
  })
  const preview = await upload([one], 'replace', true)
  expect(preview.dry_run).toBe(true)
  expect(await list()).toHaveLength(4)
  await upload([two], 'replace')
  expect(await list()).toEqual([expect.objectContaining(two)])
  await checkFAQIndex(kb.id, await list())
  const repeated = await upload([two], 'replace')
  expect(repeated).toMatchObject({ success_count: 0, skipped_count: 1 })
  const progress = async task => (await api('GET', '/faq/import/progress/' + task.task_id)).data
  const previous = await progress(initial)
  expect(previous).toMatchObject({ success_count: 3, processed: 3 })
  const display = path + '/import/last-result/display'
  await api('PUT', display, { display_status: 'close', task_id: initial.task_id }, 409)
  expect((await progress(repeated)).display_status).toBe('open')
  await api('PUT', display, { display_status: 'close', task_id: repeated.task_id })
  expect(await progress(repeated)).toMatchObject({ display_status: 'close', success_count: 0, skipped_count: 1 })
  expect(await progress(initial)).toEqual(previous)
  await api('PUT', display, { display_status: 'open' })
  expect((await progress(repeated)).display_status).toBe('open')
  const more = Array.from({ length: 201 }, (_, i) => ({ standard_question: '站点' + i + '的编号？', answers: [String(i)] }))
  expect((await upload(more)).success_count).toBe(201)
  expect((await api('GET', path + '/entries?page=1&page_size=20')).data.total).toBe(202)
})

test('删除并同名重建问答库后旧导入不写新库', async () => {
  test.setTimeout(90000)
  const { api, kb, source, path } = await faqLibrary()
  const { name, gate } = embeddingGate()
  await api('PUT', source.path, { base_url: mockOrigin + '/' + name + '/v1' })
  const entries = Array.from({ length: 51 }, (_, i) => ({ standard_question: '旧题' + i, answers: ['旧答案'] }))
  const { data } = await api('POST', path + '/entries', { entries, mode: 'append' })
  let fresh
  try {
    await expect.poll(async () => (await gate('GET')).waiting, { timeout: 25000 }).toBe(true)
    await api('PUT', source.path, { base_url: mockOrigin + '/v1' })
    await api('DELETE', '/knowledge-bases/' + kb.id, undefined, [200, 202])
    fresh = (await api('POST', '/knowledge-bases', {
      name: kb.name, type: 'faq', embedding_model_id: kb.embedding_model_id,
    }, 201)).data
    expect(fresh.id).not.toBe(kb.id)
  } finally {
    await gate('POST')
  }
  const base = '/knowledge-bases/' + fresh.id + '/faq'
  await api('POST', base + '/entry', { standard_question: '新题', answers: ['新答案'] })
  await expect.poll(async () => {
    const result = await api('GET', '/faq/import/progress/' + data.task_id, undefined, [200, 403, 404])
    return result.httpStatus === 200 ? result.data.status : 'unavailable'
  }, { timeout: 25000 }).toMatch(/^(failed|cancelled|unavailable)$/)
  const result = (await api('GET', base + '/entries?page=1&page_size=100')).data
  expect(result.total).toBe(1)
  expect(result.data[0].standard_question).toBe('新题')
  await checkFAQIndex(fresh.id, result.data)
  await checkFAQIndex(kb.id, [])
})
