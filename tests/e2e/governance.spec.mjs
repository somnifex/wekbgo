import { test, expect } from '@playwright/test'
import { readFile } from 'node:fs/promises'
import { channel, login, mockOrigin, origin, unique, user } from './client.mjs'
import { signIn } from './wiki-fixture.mjs'

test('管理员更新模型策略，旧版本写入返回冲突', async () => {
  const api = await login()
  const path = '/model-governance/policy'
  const { data: original } = await api('GET', path)
  const change = { ...original, cooldown_seconds: original.cooldown_seconds === 60 ? 61 : 60 }
  const { data: saved } = await api('PUT', path, change)
  try {
    expect(saved.revision).toBe(original.revision + 1)
    await api('PUT', path, original, 409)
    expect((await api('GET', path)).data).toMatchObject(saved)
  } finally {
    await api('PUT', path, { ...original, revision: saved.revision })
  }
})

test('模型连接测试按实际渠道和请求记录用量', async () => {
  const api = await login()
  const target = await channel(api, 'governance')
  try {
    const { data } = await api('POST', '/initialization/remote/check', {
      channelId: target.id, modelName: 'compat',
    })
    expect(data.available).toBe(true)
    const path = '/model-governance/usage'
    const { data: report } = await api('GET', path)
    const attempts = report.recent.filter(row => row.channel_id === target.id)
    expect(attempts.length).toBeGreaterThan(0)
    expect(new Set(attempts.map(row => row.id)).size).toBe(attempts.length)
    for (const row of attempts) {
      expect(row).toMatchObject({ model_name: 'compat', source: 'probe' })
      expect(row.status).not.toBe('pending')
    }
    await api('PUT', target.path, { base_url: mockOrigin + '/wiki-zero/v1' })
    for (const [url, modelName] of [['embedding/test', 'native'], ['rerank/check', 'rank']]) {
      const response = await api('POST', '/initialization/' + url, { channelId: target.id, modelName })
      expect(response.data.available).toBe(true)
      const recent = (await api('GET', path)).data.recent
      const probe = recent.find(row => row.channel_id === target.id && row.model_name === modelName)
      expect(probe, modelName).toMatchObject({ status: 'settled', tokens: 0 })
    }
    await api('GET', path + '?limit=101', undefined, 400)
    await api('GET', path + '?start=2026-01-01&end=2026-04-03')
    await api('GET', path + '?start=2026-01-01&end=2026-04-04', undefined, 400)
  } finally {
    await api('DELETE', target.path)
  }
})

test('浏览器查看用量、近期请求和策略，版本冲突后刷新', async ({ page }, info) => {
  const api = await login()
  const path = '/model-governance/policy'
  await signIn(page)
  await page.goto(origin + '/platform/settings?section=models')
  await page.locator('.model-header-actions .model-header-action').first().click()
  const drawer = page.locator('.setting-drawer__body:visible').last()
  await expect(drawer.locator('.report table').first()).toBeVisible()
  const tabs = drawer.locator('.t-tabs__nav-item')
  await tabs.nth(1).click()
  await expect(drawer.locator('.report tbody tr').first()).toBeVisible()
  await tabs.nth(2).click()
  const cooldown = drawer.locator('.fallbacks input').last()
  await expect(cooldown).toBeVisible()
  const { data: initial } = await api('GET', path)
  const next = initial.cooldown_seconds === 62 ? 63 : 62
  await cooldown.fill(String(next))
  await cooldown.blur()
  const { data: saved } = await api('PUT', path, initial)
  const save = page.locator('.setting-drawer__footer-right:visible button').last()
  await save.click()
  await expect(drawer.locator('.controls [role=alert]')).toBeVisible()
  await expect(cooldown).toHaveValue(String(next))
  await expect(save).toBeDisabled()
  await drawer.locator('.controls button').click()
  await expect(cooldown).toHaveValue(String(saved.cooldown_seconds))
  await page.screenshot({ path: info.outputPath('model-policy.png') })
  await page.route('**/model-governance/policy', route => route.fulfill({ status: 403, json: {} }))
  await drawer.locator('.controls button').click()
  await expect(page.locator('.fallbacks')).toHaveCount(0)
})

test('普通用户只能下载已授权原件，撤权后无法下载或访问治理功能', async ({ page }) => {
  test.setTimeout(90000)
  const api = await login()
  const source = await channel(api, 'access')
  const { data: model } = await api('POST', '/models', {
    name: 'native', type: 'Embedding', channel_id: source.id,
    parameters: { embedding_parameters: { dimension: 768 } },
  }, 201)
  const { data: kb } = await api('POST', '/knowledge-bases', {
    name: unique('access'), embedding_model_id: model.id,
  }, 201)
  const path = '/knowledge-bases/' + kb.id
  const permissions = path + '/permissions'
  const username = unique('reader')
  const email = username + '@example.test'
  const account = await api('POST', '/system/admin/users/create', { username, email }, 201)
  const credentials = { email, password: account.generated_password }
  const assignment = '/iam/users/' + account.user.id + '/roles'
  const grants = '/iam/knowledge-bases/' + kb.id + '/role-grants'
  const code = username.replaceAll('-', '_')
  const { data: role } = await api('POST', '/iam/roles', {
    code, name: username, kind: 'business',
    permissions: ['kb.view', 'asset.view', 'asset.download'].map(action => ({ action, allowed: true })),
  }, 201)
  let binding, grant
  try {
    binding = (await api('POST', assignment, { role_id: role.id }, 201)).data
    grant = await api('PUT', grants, { role_id: role.id, mode: 'inherit' })
    const { settings } = (await api('GET', permissions)).data
    await api('PUT', permissions, { ...settings, published: true })
    const bytes = Buffer.from('43656e744f53b3a3d3c3c3fcc1ee0d0a', 'hex')
    const form = new FormData()
    form.append('file', new File([bytes], '操作清单.TXT', { type: 'text/plain' }))
    const { data: doc } = await api('POST', path + '/knowledge/file', form)
    const item = '/knowledge/' + doc.id
    await expect.poll(async () => (await api('GET', item)).data.parse_status, { timeout: 30000 }).toBe('completed')
    const { token } = await api('POST', '/auth/login', credentials)
    const request = async (url, method = 'GET') => fetch(origin + '/api/v1' + url, {
      method, redirect: 'error', headers: { Authorization: 'Bearer ' + token },
    })
    const inUse = await api('DELETE', '/models/' + model.id, undefined, 400)
    expect(inUse.error).toMatchObject({ code: 2300, details: {
      knowledge_base_total: 1, knowledge_bases: [{ id: kb.id, bindings: ['embedding_model'] }],
    } })
    const readerKB = await request(path)
    expect(readerKB.status).toBe(200)
    const actions = (await readerKB.json()).data.allowed_actions
    expect(actions).toContain('asset.download')
    for (const action of ['asset.preview', 'content.edit', 'content.delete']) expect(actions).not.toContain(action)
    const { token: adminToken } = await api('POST', '/auth/login', user)
    const preview = await fetch(origin + '/api/v1' + item + '/preview', {
      headers: { Authorization: 'Bearer ' + adminToken }, redirect: 'error',
    })
    expect(preview.status).toBe(200)
    expect(await preview.text()).toContain('常用命令')
    expect((await request(item + '/preview')).status).toBe(404)
    for (const url of ['/model-governance/usage', '/model-governance/policy']) {
      expect((await request(url)).status).toBe(403)
    }
    expect((await request('/model-governance/policy', 'PUT')).status).toBe(403)
    await page.addInitScript(() => {
      localStorage.setItem('wekbgo:new-user-guide-done:v1', '1')
      localStorage.setItem('wekbgo:contextual-guide-kb-detail:v1', '1')
    })
    await signIn(page, credentials)
    await page.goto(origin + '/platform' + path)
    await page.locator('.doc-view-toggle-btn').first().click()
    const card = page.locator('.knowledge-card').filter({ hasText: '操作清单' })
    await card.hover()
    await card.locator('.more-wrap').click()
    const menu = page.locator('.card-menu:visible')
    await expect(menu).toBeVisible()
    await expect(menu).not.toContainText(/删除文档|编辑文档|重建知识/)
    const [download] = await Promise.all([
      page.waitForEvent('download'), menu.getByText('下载', { exact: true }).click(),
    ])
    expect(await readFile(await download.path())).toEqual(bytes)
    const { data: copy } = await api('POST', '/knowledge-bases/copy', { source_id: kb.id })
    const target = '/knowledge-bases/' + copy.target_id
    try {
      const progress = '/knowledge-bases/copy/progress/' + copy.task_id
      await expect.poll(async () => (await api('GET', progress, undefined, [200, 404])).data?.status,
        { timeout: 30000 }).toBe('completed')
      const { data: copies } = await api('GET', target + '/knowledge')
      expect(copies).toHaveLength(1)
      expect((await request(target)).status).toBe(404)
      expect((await request('/knowledge/' + copies[0].id + '/download')).status).toBe(404)
      expect((await request(item + '/download')).status).toBe(200)
    } finally {
      await api('DELETE', target, undefined, [200, 202])
    }
    await api('DELETE', grants + '/' + role.id)
    grant = null
    expect((await request(item + '/download')).status).toBe(404)
    await page.goto(origin + '/platform/settings?section=models')
    await expect(page.locator('.general-settings')).toBeVisible()
    await expect(page.locator('.model-settings')).toHaveCount(0)
    await expect(page.locator('.model-card__action-btn')).toHaveCount(0)
    await expect(page.locator('.model-header-actions .model-header-action')).toHaveCount(0)
  } finally {
    if (grant) await api('DELETE', grants + '/' + role.id)
    if (binding) await api('DELETE', assignment + '/' + binding.id)
    await api('DELETE', '/iam/roles/' + role.id)
    await api('DELETE', path, undefined, [200, 202])
  }
})

test('模型管理平台密钥可读模型列表，不能读取用量或修改策略', async () => {
  const api = await login()
  const path = '/system/admin/api-keys'
  const { data: key } = await api('POST', path, { name: unique('models'), capabilities: ['manage_models'] }, 201)
  try {
    const request = async (url, method = 'GET') => fetch(origin + '/api/v1' + url, {
      method, headers: { 'X-API-Key': key.token }, redirect: 'error',
    })
    expect((await request('/models')).status).toBe(200)
    for (const url of ['/model-governance/usage', '/model-governance/policy']) {
      expect((await request(url)).status).toBe(403)
    }
    expect((await request('/model-governance/policy', 'PUT')).status).toBe(403)
  } finally {
    await api('DELETE', path + '/' + key.id)
  }
})

test('模型费用区分零价与未知价格，撤权后清除报表', async ({ page }) => {
  await login()
  await signIn(page)
  await page.goto(origin + '/platform/settings?section=models')
  let revoked = false
  await page.route('**/model-governance/usage?*', route => {
    if (revoked) return route.fulfill({ status: 403, json: {} })
    const records = ['USD', ''].map((currency, i) => ({
      id: String(i), model_name: 'charge-' + i, currency, status: 'settled', started_at: '2026-01-02T12:00:00Z',
      calls: 1, estimated_calls: 0, unknown_calls: 0, tokens: 5, reserved_tokens: 0, cost: 0, reserved_cost: 0, audio_seconds: 0,
    }))
    return route.fulfill({ json: { data: {
      start: '2026-01-01', end: '2026-01-02', totals: [], models: records, recent: records,
    } } })
  })
  await page.locator('.model-header-actions .model-header-action').first().click()
  const drawer = page.locator('.setting-drawer__body:visible').last()
  for (const tab of [0, 1]) {
    if (tab) await drawer.locator('.t-tabs__nav-item').nth(tab).click()
    for (const [name, value] of [['charge-0', '0'], ['charge-1', '—']]) {
      const cells = drawer.locator('.report tbody tr').filter({ hasText: name }).locator('td')
      await expect(cells.nth(-3)).toHaveText(value)
      await expect(cells.nth(-2)).toHaveText(value)
    }
  }
  revoked = true
  await drawer.locator('.controls button').click()
  await expect(page.locator('.report')).toHaveCount(0)
  await expect(page.getByText('charge-1')).toHaveCount(0)
})
