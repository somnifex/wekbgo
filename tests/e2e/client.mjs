import { loadEnvFile } from 'node:process'
import { randomUUID } from 'node:crypto'
import { expect } from '@playwright/test'

loadEnvFile(new URL('.env.e2e', import.meta.url))
export const origin = 'http://127.0.0.1:28080'
export const user = { email: 'admin@example.test', password: process.env.E2E_PASSWORD.slice(0, 18) + 'Aa1!' }
export const unique = prefix => prefix + '-' + randomUUID().slice(0, 8)

export async function login() {
  let token
  async function request(method, path, data, status = 200) {
    const multipart = data instanceof FormData
    const response = await fetch(origin + '/api/v1' + path, {
      method, redirect: 'error',
      headers: {
        ...(!multipart && { 'Content-Type': 'application/json' }),
        ...(token && { Authorization: 'Bearer ' + token }),
      },
      body: multipart ? data : JSON.stringify(data),
    })
    const text = await response.text()
    expect([status].flat(), method + ' ' + path).toContain(response.status)
    expect(/fixture-[ab]|x-fixture-secret/.test(text)).toBe(false)
    const body = JSON.parse(text)
    return { ...body, status: response.status }
  }
  let result = await request('POST', '/auth/login', user, [200, 401])
  if (result.status === 401 && process.env.E2E_REGISTER === '1') {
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
    name, provider: 'generic', base_url: 'http://mock-model:8080/' + base, api_key: 'fixture-a',
  })
  return { name, id: data.id, path: '/model-channels/' + data.id }
}
