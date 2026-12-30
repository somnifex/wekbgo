import { test, expect } from '@playwright/test'
import { channel, login, origin, unique, user } from './client.mjs'

test('空标签和空示例的图谱预览、后台抽取和批量标签输入', async ({ page }) => {
  test.skip(process.env.E2E_GRAPH !== '1', 'Requires an isolated Neo4j instance')
  test.setTimeout(120000)
  const api = await login()
  const source = await channel(api, 'graph')
  const { data: chat } = await api('POST', '/models', { name: 'graph-compatible', type: 'KnowledgeQA', channel_id: source.id }, 201)
  const { data: model } = await api('POST', '/models', { name: 'native', type: 'Embedding', channel_id: source.id,
    parameters: { embedding_parameters: { dimension: 768 } } }, 201)
  const custom_instructions = '保留30%浓度'
  const text = '松林站位于东港'
  const { data: preview } = await api('POST', '/initialization/extract/text-relation', {
    model_id: chat.id, tags: [], text, custom_instructions,
  })
  expect(preview.relations).toEqual([expect.objectContaining({ node1: '松林站', node2: '东港', type: '位于' })])
  const { data: kb } = await api('POST', '/knowledge-bases', {
    name: unique('graph'), summary_model_id: chat.id, embedding_model_id: model.id,
    indexing_strategy: { graph_enabled: true, vector_enabled: true, keyword_enabled: true },
    extract_config: { enabled: true, custom_instructions },
  }, 201)
  const base = '/knowledge-bases/' + kb.id
  const form = new FormData()
  form.append('file', new File([text], 'station.txt', { type: 'text/plain' }))
  form.append('process_config', JSON.stringify({ summary_enabled: false }))
  const { data: doc } = await api('POST', base + '/knowledge/file', form)
  await expect.poll(async () => (await api('GET', '/knowledge/' + doc.id)).data, { timeout: 45000 })
    .toMatchObject({ parse_status: 'completed', pending_subtasks_count: 0 })
  const { data: graph } = await api('POST', base + '/graph/search', { query: '松林' })
  expect(graph.relationships).toHaveLength(1)
  const paths = (await api('POST', base + '/graph/paths', { query: '松林站', graph: { direction: 'out', max_hops: 2 } })).data
  expect(paths.graph_paths[0].edges[0]).toMatchObject({ source: '松林站', target: '东港', relation: '位于', knowledge_id: doc.id })
  expect(paths.results[0].id).toBe(paths.graph_paths[0].edges[0].chunk_ids[0])
  expect(graph.relationships[0].type).toBe('位于')
  expect(graph.entities.find(n => n.name === '松林站').attributes).toContain('类型：车站')
  expect(graph.source_chunks[0].knowledge_id).toBe(doc.id)

  await page.addInitScript(() => localStorage.setItem('wekbgo:new-user-guide-done:v1', '1'))
  await page.goto(origin + '/login')
  await page.getByPlaceholder('输入邮箱地址').fill(user.email)
  await page.getByPlaceholder('输入密码').fill(user.password)
  await page.locator('input[type=password]').press('Enter')
  await page.waitForURL('**/platform/**')
  await page.goto(origin + '/platform' + base)
  const overview = (await api('GET', base + '/graph/overview')).data
  expect(overview.meta.mode).toBe('overview')
  expect(overview.relationships).toEqual(graph.relationships)
  expect((await api('POST', base + '/graph-search', { query: '松林' })).data).toEqual(graph)
  await page.locator('.kb-view-tab').getByText('图谱', { exact: true }).click()
  const canvas = page.locator('.entity-graph')
  await expect(canvas.locator('.entity')).toHaveCount(2)
  await expect(canvas.locator('.graph-switch')).toHaveCount(0)
  const kind = canvas.locator('.kinds .t-checkbox').first()
  await kind.click()
  await expect(kind.locator('input')).not.toBeChecked()
  await expect(canvas.locator('.relation')).toHaveCount(0)
  await kind.click()
  await expect(kind.locator('input')).toBeChecked()
  await expect(canvas.locator('.relation')).toHaveCount(1)
  const searched = page.waitForResponse(r => r.url().endsWith('/graph/search'))
  await canvas.getByPlaceholder('搜索实体名称…').fill('松林')
  await searched
  await canvas.locator('.entity[aria-label="松林站"] circle').click()
  await expect(page.locator('.entity-drawer .details')).toContainText('类型：车站')
  await expect(page.locator('.entity-drawer .details')).toContainText('松林站位于东港')
  await page.keyboard.press('Escape')
  await page.goto(origin + '/platform' + base)
  await page.locator('.kb-settings-button:visible').first().click({ timeout: 30000 })
  const dialog = page.getByRole('dialog', { name: '知识库设置' })
  await dialog.getByText('知识图谱', { exact: true }).first().click()
  const tags = dialog.locator('.relation-tags')
  const input = tags.locator('input').first()
  await input.fill('位于')
  await input.press('Enter')
  await input.fill('位于, 促成、触发；触发')
  await tags.getByText('拆分为 2 个关系').click()
  await expect(tags.locator('.t-tag')).toHaveText(['位于', '促成', '触发'])
  await input.fill('甲,乙')
  await input.press('Enter')
  await expect(tags.locator('.t-tag').last()).toHaveText('甲,乙')
  await input.focus()
  await input.evaluate(el => {
    const clipboardData = new DataTransfer()
    clipboardData.setData('text/plain', '保护\n控制\t检测')
    el.dispatchEvent(new ClipboardEvent('paste', { clipboardData, bubbles: true, cancelable: true }))
  })
  await input.press('ArrowDown')
  await input.press('Enter')
  await expect(tags.locator('.t-tag')).toHaveText(['位于', '促成', '触发', '甲,乙', '保护', '控制', '检测'])
  await input.fill('泄漏,释放')
  await input.press('Escape')
  await expect(input).toHaveValue('泄漏,释放')
  await input.fill('')
  await dialog.getByRole('button', { name: '保存并关闭' }).click()
  await expect(dialog).not.toBeVisible()
  await expect.poll(async () => (await api('GET', base)).data.extract_config.tags)
    .toEqual(['位于', '促成', '触发', '甲,乙', '保护', '控制', '检测'])
  await page.locator('.kb-settings-button:visible').first().click()
  await dialog.getByText('知识图谱', { exact: true }).first().click()
  await tags.locator('.existing').getByText('拆分为 2 个关系').click()
  await expect(tags.locator('.t-tag')).toHaveText(['位于', '促成', '触发', '甲', '乙', '保护', '控制', '检测'])
})

test('双图谱切换、旧 Wiki 链接和概览故障恢复', async ({ page }) => {
  test.skip(process.env.E2E_GRAPH !== '1', 'Requires an isolated Neo4j instance')
  const api = await login()
  const source = await channel(api, 'graph')
  const { data: chat } = await api('POST', '/models', { name: 'graph-compatible', type: 'KnowledgeQA', channel_id: source.id }, 201)
  const { data: model } = await api('POST', '/models', { name: 'native', type: 'Embedding', channel_id: source.id,
    parameters: { embedding_parameters: { dimension: 768 } } }, 201)
  const { data: kb } = await api('POST', '/knowledge-bases', {
    name: unique('dual'), summary_model_id: chat.id, embedding_model_id: model.id,
    indexing_strategy: { graph_enabled: true, wiki_enabled: true, vector_enabled: true, keyword_enabled: true },
    extract_config: { enabled: true }, wiki_config: { auto_generate: false },
  }, 201)
  const base = '/knowledge-bases/' + kb.id
  const slug = 'concept/station'
  await api('POST', base + '/wiki/pages', { slug, title: '松林站', content: '东港', page_type: 'concept', status: 'published' }, 201)
  const suffix = '/wiki/pages/' + slug
  expect((await api('GET', '/knowledgebase/' + kb.id + suffix)).slug).toBe(slug)
  await page.addInitScript(() => localStorage.setItem('wekbgo:new-user-guide-done:v1', '1'))
  await page.goto(origin + '/login')
  await page.getByPlaceholder('输入邮箱地址').fill(user.email)
  await page.getByPlaceholder('输入密码').fill(user.password)
  await page.locator('input[type=password]').press('Enter')
  await page.waitForURL('**/platform/**')
  const url = origin + '/platform' + base + '?tab=graph'
  await page.goto(url)
  const option = name => page.locator(`.graph-switch [data-source="${name}"]:visible`)
  await expect(option('wiki').locator('input')).toBeChecked()
  await option('entity').click()
  await expect(page.locator('.entity-graph .empty')).toContainText('概览暂无')
  await page.route('**/graph/overview', r => r.fulfill({ status: 503, json: {} }))
  await page.goto(url)
  await expect(page.locator('.entity-graph .empty')).toContainText('暂时无法加载')
  await page.setViewportSize({width: 790, height: 720})
  await option('wiki').click()
  await expect(option('wiki').locator('input')).toBeChecked()
  await option('entity').click()
  await expect(option('entity').locator('input')).toBeChecked()
  await page.unroute('**/graph/overview')
  await page.locator('.entity-graph .empty .t-link').click()
  await expect(page.locator('.entity-graph .empty')).toContainText('概览暂无')
  await page.goto(url + '&slug=' + slug)
  await expect(option('wiki').locator('input')).toBeChecked()
  const drawer = page.locator('.wiki-graph-drawer')
  await expect(drawer).toContainText('松林站')
  // At this width the page drawer uses all remaining graph space.
  await page.keyboard.press('Escape')
  await expect(drawer).not.toBeVisible()
  await option('entity').click()
  await expect(page).not.toHaveURL(/slug=/)
})
