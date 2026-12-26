import { test, expect } from '@playwright/test'
import { login, unique } from './client.mjs'

// Opt in with a preconfigured, disposable stack. No provider credentials in the runner.
test('真实模型：探测、流式回答、中文文档入库、向量检索及重排', async () => {
  test.skip(process.env.E2E_LIVE !== '1', '需要配置隔离环境的默认模型')
  test.setTimeout(240000)
  const api = await login()
  const { data: defaults } = await api('GET', '/system/model-defaults')
  const chat = defaults.chat_model_id
  const embedding = process.env.E2E_EMBEDDING_ID || defaults.embedding_model_id
  const rank = defaults.rerank_model_id
  for (const [path, modelId] of [['remote/check', chat], ['embedding/test', embedding], ['rerank/check', rank]]) {
    expect(modelId).toBeTruthy()
    const { data } = await api('POST', '/initialization/' + path, { modelId })
    expect(data.available, path).toBe(true)
    if (modelId === embedding) expect(data.dimension).toBe(Number(process.env.E2E_DIMENSION || 4096))
    const model = (await api('GET', '/models/' + modelId)).data
    await api('POST', '/model-channels/' + model.channel_id + '/test')
  }
  const { data: kb } = await api('POST', '/knowledge-bases', {
    name: unique('live'), embedding_model_id: embedding, summary_model_id: chat,
  }, 201)
  const path = '/knowledge-bases/' + kb.id
  const docs = []
  for (const text of ['青岚项目的测试通行代号为 QL-7319。演练日期定于六月十二日。', '蓝图会议改到周三下午三点，地点为二号会议室。']) {
    const file = new FormData()
    file.append('file', new File([text], unique('document') + '.txt', { type: 'text/plain' }))
    docs.push((await api('POST', path + '/knowledge/file', file)).data.id)
  }
  for (const id of docs) {
    await expect.poll(async () => (await api('GET', '/knowledge/' + id)).data.parse_status,
      { timeout: 90000, intervals: [1000, 2000, 3000] }).toBe('completed')
  }
  await api('DELETE', '/models/' + embedding, undefined, 400)
  const query = '青岚项目的通行代号是什么？'
  for (const disable_keywords_match of [true, false]) {
    const { data, meta } = await api('POST', path + '/hybrid-search', {
      query_text: query, disable_keywords_match, match_count: 3,
      rerank: { enabled: true, model_id: rank, threshold: 0 },
    })
    expect(meta.rerank).toMatchObject({ applied: true, outcome: 'ok', model_id: rank })
    expect(data[0].knowledge_id).toBe(docs[0])
    expect(data[0].content).toContain('QL-7319')
    if (disable_keywords_match) continue
    const debug = new FormData()
    debug.append('input', '请从以下文本提取青岚项目的测试通行代号，仅输出代号。文本：' + data[0].content)
    debug.append('options', JSON.stringify({ thinking: false, temperature: 0, max_tokens: 128 }))
    const result = (await api('POST', '/models/' + chat + '/debug', debug)).data
    expect(result.ok).toBe(true)
    expect(result.observations.stream).toBe(true)
    expect(result.raw_response.content).toContain('QL-7319')
  }
})
