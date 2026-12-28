import { test, expect } from '@playwright/test'
import { channel, login, unique, origin, user } from './client.mjs'

// 两张非空页面，使用不同宽度让模拟网关可无状态地区分表格裁剪图。
function samplePDF() {
  const stream = '20 20 80 100 re f\n'
  const objects = ['<< /Type /Catalog /Pages 2 0 R >>', '<< /Type /Pages /Kids [3 0 R 4 0 R] /Count 2 >>',
    ...[200, 160].map(w => '<< /Type /Page /Parent 2 0 R /MediaBox [0 0 ' + w + ' 200] /Resources << >> /Contents 5 0 R >>'),
    '<< /Length ' + stream.length + ' >>\nstream\n' + stream + 'endstream']
  let file = '%PDF-1.4\n'
  const offsets = objects.map((object, i) => {
    const offset = file.length
    file += (i + 1) + ' 0 obj\n' + object + '\nendobj\n'
    return String(offset).padStart(10, '0') + ' 00000 n \n'
  })
  return file + 'xref\n0 6\n0000000000 65535 f \n' + offsets.join('') +
    'trailer\n<< /Size 6 /Root 1 0 R >>\nstartxref\n' + file.length + '\n%%EOF\n'
}

test('MinerU Compatible 分项检测、跨页表格、来源定位、检索与重新解析', async () => {
  test.setTimeout(120000)
  const api = await login()
  const source = await channel(api, 'mineru', 'mineru/v1')
  const add = async (type, name, parameters = {}) => (await api('POST', '/models', {
    channel_id: source.id, type, name, parameters,
  }, 201)).data.id
  const model_id = await add('VLLM', 'MinerU-4.0')
  const standard = await channel(api, 'mc-index')
  const { data: embedding } = await api('POST', '/models', {
    channel_id: standard.id, type: 'Embedding', name: 'native', parameters: { embedding_parameters: { dimension: 768 } },
  }, 201)
  const embedding_model_id = embedding.id
  const settings = '/system/admin/parser-config'
  const previous = (await api('GET', settings)).data || {}
  const faults = async method => (await fetch('http://127.0.0.1:' + Number(process.env.E2E_MOCK_PORT || 28082) + '/mineru/page-faults', { method })).json()
  const config = { mineru_compatible: { model_id } }
  const check = await api('POST', '/system/parser-engines/check', config)
  expect(check.data.find(e => e.Name === 'mineru_compatible').Available).toBe(true)
  const probe = '/system/parser-engines/check?probe=mineru_compatible&mode='
  await api('PUT', settings, { ...previous, mineru_compatible: { model_id: embedding_model_id } }, 400)
  expect((await api('POST', probe + 'full', config)).data).toEqual({ calls: 5, capabilities: {
    // 该模拟服务对文字样张也只返回表格，不能判定版面检测通过。
    layout: 'mismatch', text: 'passed', table: 'passed', formula: 'passed', image: 'passed',
  } })
  expect((await api('POST', probe + 'basic', config)).data.calls).toBe(2)
  expect((await api('POST', probe + 'table', config)).data.calls).toBe(1)
  try {
    await api('PUT', settings, config)
    const engine = (await api('GET', '/system/parser-engines')).data.filter(e => e.Name === 'mineru_compatible')
    expect(engine).toHaveLength(1)
    expect(engine[0].Available, engine[0].UnavailableReason).toBe(true)
    expect(engine[0].FileTypes).toEqual(expect.arrayContaining(['pdf', 'png', 'jpeg', 'jpg', 'tiff', 'gif', 'webp', 'bmp']))
    const { data: kb } = await api('POST', '/knowledge-bases', { name: unique('mc'), embedding_model_id }, 201)
    const base = '/knowledge-bases/' + kb.id
    await api('PATCH', base, { parser_file_types: ['pdf'], parser_engine: 'mineru_compatible' })
    const file = new FormData()
    file.append('file', new File([samplePDF()], unique('mc') + '.pdf', { type: 'application/pdf' }))
    file.append('process_config', JSON.stringify({ summary_enabled: false }))
    await faults('POST')
    const { data: doc } = await api('POST', base + '/knowledge/file', file)
    const path = '/knowledge/' + doc.id
    const verify = async () => {
      let result
      await expect.poll(async () => {
        result = (await api('GET', path)).data
        return result.parse_status
      }, { timeout: 40000 }).toMatch(/^(completed|failed)$/)
      expect(result.parse_status, result.error_message).toBe('completed')
      const chunks = (await api('GET', '/chunks/' + doc.id)).data
      const body = chunks.map(c => c.content).join('')
      expect(body).toContain('北岸站事故调查')
      expect(body).toContain('南岸站安全整改')
      expect(body.match(/序号/g)).toHaveLength(1)
      const locators = chunks.flatMap(c => c.source_locators || [])
      expect([...new Set(locators.map(l => l.page))]).toEqual([1, 2])
      expect(locators.every(l => l.source_hash && l.bbox?.length === 4)).toBe(true)
      const { data } = await api('POST', base + '/hybrid-search', {
        query_text: '南岸站安全整改', match_count: 5, vector_threshold: 0.1,
      })
      expect(chunks.map(c => c.id)).toContain(data[0]?.id)
    }
    await verify()
    expect(await faults('GET')).toEqual({ layouts: 4, tables: 2, budgets: [4096, 4096, 8192, 8192] })
    await faults('DELETE')
    await api('POST', path + '/reparse', {})
    await verify()
    const chunks = async () => (await api('GET', '/chunks/' + doc.id)).data.map(c => c.id).sort()
    const before = await chunks()
    await api('PUT', source.path, { status: 'disabled' })
    const engines = (await api('GET', '/system/parser-engines')).data
    expect(engines.find(e => e.Name === 'mineru_compatible').Available).toBe(false)
    await api('POST', path + '/reparse', {}, 400)
    expect(await chunks()).toEqual(before)
    await verify()
  } finally {
    await faults('DELETE')
    await api('PUT', settings, { ...previous, mineru_compatible: previous.mineru_compatible || { model_id: '' } })
  }
})

test('系统设置复用视觉模型选择器，主动检测并保存识别开关', async ({ page }) => {
  const api = await login()
  const source = await channel(api, 'mineru-ui', 'mineru-check')
  const { data: model } = await api('POST', '/models', {
    channel_id: source.id, name: 'MinerU-4.0', type: 'VLLM',
  }, 201)
  const settings = '/system/admin/parser-config'
  const previous = (await api('GET', settings)).data || {}
  try {
    await api('PUT', settings, { ...previous, mineru_cloud_language: 'en', mineru_compatible: { model_id: model.id } })
    let probes = 0
    page.on('request', r => { if (r.url().includes('probe=mineru_compatible')) probes++ })
    await page.addInitScript(() => {
      localStorage.setItem('wekbgo:new-user-guide-done:v1', '1')
      localStorage.setItem('wekbgo:contextual-guide-model-setup:v1', '1')
    })
    await page.goto(origin + '/login')
    await page.getByPlaceholder('输入邮箱地址').fill(user.email)
    await page.getByPlaceholder('输入密码').fill(user.password)
    await page.locator('input[type=password]').press('Enter')
    await page.waitForURL('**/platform/**')
    await page.goto(origin + '/platform/settings?section=parser')
    await page.locator('.engine-card--mineru_compatible').click()
    const drawer = page.locator('.parser-engine-drawer--mineru_compatible')
    await expect(drawer.locator('.model-selector')).toBeVisible()
    expect(probes).toBe(0)
    await drawer.getByRole('button', { name: '测试连接' }).click()
    await expect(drawer.getByText('请求次数 2')).toBeVisible()
    await expect(drawer.getByText('版面 · 通过')).toBeVisible()
    await api('PUT', settings, { ...previous, mineru_cloud_language: 'fr', mineru_compatible: { model_id: model.id } })
    await drawer.getByText('合并跨页续表', { exact: true }).click()
    await drawer.getByRole('button', { name: '保存' }).click()
    await expect.poll(async () => (await api('GET', settings)).data.mineru_compatible).toMatchObject({
      model_id: model.id, merge_tables: false, enable_formula: true, enable_table: true,
    })
    expect(probes).toBe(1)
    expect((await api('GET', settings)).data.mineru_cloud_language).toBe('fr')
  } finally {
    await api('PUT', settings, { ...previous, mineru_compatible: previous.mineru_compatible || { model_id: '' } })
  }
})
