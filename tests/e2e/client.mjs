import { loadEnvFile } from 'node:process'
import { randomUUID } from 'node:crypto'
import { expect } from '@playwright/test'

const localPort = process.env.E2E_LOCAL_PORT
if (!localPort) loadEnvFile(new URL('.env.e2e', import.meta.url))
export const origin = 'http://127.0.0.1:' + (localPort ? Number(localPort) : Number(process.env.E2E_UI_PORT || 28080))
export const mockOrigin = localPort ? 'http://127.0.0.1:' + Number(process.env.E2E_MOCK_PORT) : 'http://mock-model:8080'
export const user = { email: 'admin@example.test', password: process.env.E2E_PASSWORD.slice(0, 18) + 'Aa1!' }
export const unique = prefix => prefix + '-' + randomUUID().slice(0, 8)

// Only query the disposable search service started by external-search.mjs.
export async function checkIndex(kbIDs, expected, fields, immediate = false) {
  const driver = process.env.E2E_SEARCH_ENGINE
  if (!['elasticsearch_v7', 'elasticsearch_v8', 'opensearch'].includes(driver)) return
  const index = driver === 'opensearch' ? 'test_library_768' : 'test_library'
  const url = 'http://127.0.0.1:' + Number(process.env.E2E_INDEX_PORT) + '/' + index + '/_search'
  const field = driver === 'elasticsearch_v7' ? 'knowledge_base_id.keyword' : 'knowledge_base_id'
  const read = async () => {
    const res = await fetch(url, {
      method: 'POST', redirect: 'error', headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ _source: fields, size: 1000, track_total_hits: true,
        query: { terms: { [field]: kbIDs } } }),
    })
    expect(res.ok).toBe(true)
    const { hits } = await res.json()
    expect(hits.hits.length).toBe(hits.total.value)
    return hits.hits.map(hit => fields.map(key => hit._source[key])).sort()
  }
  const rows = expected.map(row => fields.map(key => row[key])).sort()
  if (immediate) expect(await read()).toEqual(rows)
  else await expect.poll(read, { timeout: 15000 }).toEqual(rows)
}

export function embeddingGate() {
  const name = unique('pause')
  const url = (localPort ? mockOrigin : 'http://127.0.0.1:' + Number(process.env.E2E_MOCK_PORT || 28082)) + '/' + name + '/gate'
  const gate = async method => (await fetch(url, { method })).json()
  return { name, gate }
}

export async function login() {
  let token
  async function request(method, path, data, status = 200, headers = {}) {
    const multipart = data instanceof FormData
    const response = await fetch(origin + '/api/v1' + path, {
      method, redirect: 'error',
      headers: {
        ...(!multipart && { 'Content-Type': 'application/json' }),
        ...(token && { Authorization: 'Bearer ' + token }),
        ...headers,
      },
      body: multipart ? data : JSON.stringify(data),
    })
    const text = await response.text()
    expect([status].flat(), method + ' ' + path).toContain(response.status)
    expect(/fixture-[ab]|x-fixture-secret/.test(text)).toBe(false)
    const body = text ? JSON.parse(text) : {}
    return { ...body, httpStatus: response.status }
  }
  let result = await request('POST', '/auth/login', user, [200, 401])
  if (result.httpStatus === 401 && process.env.E2E_REGISTER === '1') {
    await request('POST', '/auth/register', { username: 'ModelReview', ...user }, [200, 201])
    result = await request('POST', '/auth/login', user)
  }
  token = result.token
  expect(Boolean(token)).toBe(true)
  return request
}

export async function channel(api, prefix, base = 'v1') {
  const name = unique(prefix)
  const { data } = await api('POST', '/model-channels', {
    name, provider: 'generic', base_url: mockOrigin + '/' + base, api_key: 'fixture-a',
  })
  return { name, id: data.id, path: '/model-channels/' + data.id }
}

// Block writes only on the ephemeral index provisioned by external-search.mjs.
export async function blockWrites(blocked) {
  expect(process.env.E2E_FAULT_DB).toBeTruthy()
  expect(process.env.E2E_SEARCH_ENGINE).toBe('elasticsearch_v8')
  const url = 'http://127.0.0.1:' + Number(process.env.E2E_INDEX_PORT) + '/test_library/_settings'
  const res = await fetch(url, { method: 'PUT', redirect: 'error', headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ 'index.blocks.write': blocked }) })
  expect(res.ok).toBe(true)
  expect((await res.json()).acknowledged).toBe(true)
}
