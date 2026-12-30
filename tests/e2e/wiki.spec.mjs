import { test, expect } from '@playwright/test'
import { randomUUID } from 'node:crypto'
import { mockOrigin } from './client.mjs'
import { signIn, wikiFixture } from './wiki-fixture.mjs'

test('Wiki 来源、关联页面、搜索、图谱和版本冲突', async () => {
  const { api, path, doc, source, target } = await wikiFixture()
  const linked = await api('GET', path + '/pages?source_ref=' + doc.id)
  expect(linked.pages.map(item => item.slug)).toEqual([source.slug])
  const search = await api('GET', path + '/search?q=' + encodeURIComponent('验潮站'))
  expect(search.pages.map(item => item.slug)).toContain(source.slug)
  const filter = async query => (await api('GET', path + '/pages?query=' + encodeURIComponent(query))).pages.map(p => p.slug)
  await api('PUT', path + '/pages/' + target.slug, {
    title: target.title, content: target.content, version: target.version, aliases: ['水位_%'],
  })
  expect(await filter('潮汐 水位')).toEqual([target.slug])
  expect(await filter('潮汐 水位 海拔')).toEqual([])
  for (const query of ['%', '_']) expect(await filter(query)).toEqual([target.slug])
  const graph = await api('GET', path + '/graph?mode=ego&center=' + source.slug)
  expect(graph.nodes.map(item => item.slug)).toEqual(expect.arrayContaining([source.slug, target.slug]))
  expect(graph.edges.length).toBeGreaterThan(0)
  const page = path + '/pages/' + source.slug
  const update = { title: source.title, content: source.content + '新版本', version: source.version }
  await api('PUT', page, update)
  await api('PUT', page, update, 409)
  expect((await api('GET', page)).content).toBe(update.content)
  const targetPage = await api('GET', path + '/pages/' + target.slug)
  expect(targetPage.in_links).toEqual([source.slug])
  const { data } = await api('GET', path + '/documents')
  expect(data.documents).toEqual(expect.arrayContaining([expect.objectContaining({
    knowledge_id: doc.id, wiki_status: 'not_started', can_retry: false,
  })]))
  await api('POST', path + '/documents/retry', { knowledge_ids: [doc.id] }, 409)
})

test('Wiki 连续搜索和切页保留最新结果，返回索引跳过未完成的页面', async ({ page }) => {
  test.setTimeout(90000)
  const { browser, path, source, target } = await wikiFixture()
  await signIn(page)
  await page.goto(browser)
  const index = page.locator('.wiki-index-body')
  await expect(index).toBeVisible()
  const search = page.locator('.wiki-sidebar-header input').first()
  const titles = page.locator('.wiki-sidebar .wiki-page-item-title:visible')
  const submit = async value => {
    await search.fill(value)
    await search.press('Enter')
  }
  const delayResponse = async pattern => {
    const ready = Promise.withResolvers()
    const release = Promise.withResolvers()
    await page.route(pattern, async route => {
      const response = await route.fetch()
      ready.resolve()
      await release.promise
      await route.fulfill({ response })
    }, { times: 1 })
    return {
      ready: ready.promise,
      finish: async () => {
        const finished = page.waitForEvent('requestfinished', req => pattern(new URL(req.url())))
        release.resolve()
        await finished
      },
    }
  }
  const slowSearch = await delayResponse(url => url.pathname.endsWith(path + '/search') && url.searchParams.get('q') === source.title)
  await submit(source.title)
  await slowSearch.ready
  await submit('观察记录')
  await expect(titles).toHaveText([target.title])
  await slowSearch.finish()
  await expect(titles).toHaveText([target.title])
  await submit('潮')
  await expect(titles).toHaveCount(2)
  const slowPage = await delayResponse(url => url.pathname.endsWith(path + '/pages/' + source.slug))
  await titles.filter({ hasText: source.title }).click()
  await slowPage.ready
  await titles.filter({ hasText: target.title }).click()
  const reader = page.locator('.wiki-reader-body:visible').first()
  await expect(reader).toContainText('观察记录')
  await slowPage.finish()
  await expect(reader).toContainText('观察记录')
  await page.locator('.wiki-nav-back').click()
  await expect(index).toBeVisible()
})

test('Wiki 浏览器阅读、冲突保留草稿、覆盖保存和图谱定位', async ({ page }, info) => {
  test.setTimeout(120000)
  const { api, browser, path, source, target, doc } = await wikiFixture()
  await signIn(page)
  await page.goto(browser)
  const search = page.locator('.wiki-sidebar-header input').first()
  await search.fill(source.title)
  await page.locator('.wiki-page-item-title').filter({ hasText: source.title }).first().click()
  const reader = page.locator('.wiki-reader-body:visible').first()
  await expect(reader).toContainText('沿岸站点')
  await expect(page.locator('.wiki-reader-footer-value')).toContainText([doc.title.replace(/\.md$/, '')])
  await reader.getByText(target.title).first().click()
  await expect(reader).toContainText('观察记录')
  await page.locator('.wiki-sidebar .wiki-page-item-title').filter({ hasText: source.title }).first().click()
  await expect(reader).toContainText('沿岸站点')
  const actions = page.locator('.wiki-reader-actions')
  await actions.locator('button').first().click()
  const body = page.locator('.wiki-edit-field--content textarea')
  const draft = source.content + '本地草稿。'
  await body.fill(draft)
  const pathToPage = path + '/pages/' + source.slug
  await api('PUT', pathToPage, { title: source.title, content: source.content + '另一版本。', version: source.version })
  await actions.locator('button').first().click()
  await expect(page.locator('.wiki-page-editor-conflict')).toBeVisible()
  await expect(body).toHaveValue(draft)
  await page.locator('.wiki-page-editor-conflict-actions .t-link').last().click()
  await expect(reader).toContainText('本地草稿。')
  expect((await api('GET', pathToPage)).content).toBe(draft)
  await page.screenshot({ path: info.outputPath('wiki-reader.png') })
  await actions.locator('button').nth(2).click()
  await expect(page.locator('.wiki-graph-canvas svg').first()).toBeVisible()
  await expect(page.locator('.wiki-graph-canvas')).toContainText(target.title)
  const graphInput = page.locator('.graph-search-select input:visible').first()
  const options = page.locator('.t-select-option:visible')
  await graphInput.click()
  await expect(options.filter({ hasText: source.title })).toBeVisible()
  for (const keyword of ['观察记录', '不存在的站点编号']) {
    const response = page.waitForResponse(r => r.url().includes(path + '/search?') && new URL(r.url()).searchParams.get('q') === keyword, { timeout: 10000 })
    await graphInput.fill(keyword)
    expect((await response).ok()).toBeTruthy()
    if (keyword === '观察记录') await expect(options).toHaveText([target.title])
    else await expect(options).toHaveCount(0)
    await graphInput.fill('')
    await expect(options.filter({ hasText: source.title })).toBeVisible()
  }
  await graphInput.press('Escape')
  await page.locator('.graph-legend-toggle').last().click()
  await expect(page.locator('.wiki-graph-legend.expanded')).toBeVisible()
  await page.locator('.graph-legend-toggle').last().click()
  const node = slug => page.locator(`[data-graph-node="${slug}"]`)
  for (const { slug } of [source, target]) await expect(node(slug)).toBeInViewport({ ratio: 1 })
  await node(target.slug).locator('.node-circle').click()
  await expect(page.locator('.t-drawer:visible .wiki-reader-body')).toContainText('观察记录')
  await page.screenshot({ path: info.outputPath('wiki-graph.png') })
})

test('Wiki 拖动或单击时离开图谱，重新进入只打开一次，切库和撤权时清除草稿', async ({ page }) => {
  test.setTimeout(100000)
  const first = await wikiFixture()
  const next = await wikiFixture()
  await signIn(page)
  await page.goto(first.browser)
  const wiki = page.locator('.kb-view-tab').getByText('Wiki', { exact: true })
  const graph = page.locator('.kb-view-tab').getByText('图谱', { exact: true })
  const point = page.locator('[data-graph-node="' + first.target.slug + '"] .node-circle')
  const requests = []
  page.on('request', request => {
    if (decodeURIComponent(new URL(request.url()).pathname).endsWith(first.path + '/pages/' + first.target.slug)) requests.push(request.method())
  })
  await graph.click()
  await point.hover()
  const old = await point.locator('..').elementHandle()
  await page.mouse.down()
  try {
    const box = await point.boundingBox()
    await page.mouse.move(box.x + 35, box.y + 25, { steps: 3 })
    await wiki.evaluate(el => el.closest('button').click())
    await expect(point).toHaveCount(0)
    const last = await old.getAttribute('transform')
    await page.mouse.move(120, 100)
    expect(await old.getAttribute('transform')).toBe(last)
  } finally {
    await page.mouse.up()
    await old.dispose()
  }
  await graph.click()
  await expect(point).toBeVisible()
  // Both clicks in the same event loop turn, before the node double-click delay.
  await point.evaluate(el => {
    el.dispatchEvent(new MouseEvent('click', { bubbles: true }))
    Array.from(document.querySelectorAll('.kb-view-tab')).find(tab => tab.textContent.trim() === 'Wiki').click()
  })
  await expect(point).toHaveCount(0)
  await graph.click()
  await point.click()
  await expect(page.locator('.wiki-graph-drawer .wiki-reader-body:visible')).toContainText('观察记录')
  expect(requests).toEqual(['GET'])
  await page.keyboard.press('Escape')
  await expect(page.locator('.wiki-graph-drawer .wiki-reader-body:visible')).toHaveCount(0)
  await wiki.click()
  const open = async title => {
    await page.locator('.wiki-sidebar-header input').first().fill(title)
    await page.locator('.wiki-sidebar .wiki-page-item-title:visible').filter({ hasText: title }).first().click()
  }
  const edit = page.locator('.wiki-reader-actions [aria-label="编辑"]')
  const body = page.locator('.wiki-edit-field--content textarea')
  await open(first.source.title)
  await edit.click()
  await body.fill('原库未提交的内容')
  // Navigate to another library with the same slugs, as with back/forward navigation.
  await page.evaluate(url => {
    history.pushState(history.state, '', url)
    window.dispatchEvent(new PopStateEvent('popstate', { state: history.state }))
  }, next.browser)
  await expect(body).toHaveCount(0)
  await open(next.target.title)
  await edit.click()
  await expect(body).toHaveValue(next.target.content)
  await body.fill('权限撤销时尚未提交')
  await page.route('**/api/v1/knowledge-bases/' + next.kb.id, async route => {
    const response = await route.fetch()
    const json = await response.json()
    json.data.allowed_actions = json.data.allowed_actions.filter(action => action !== 'content.edit')
    await route.fulfill({ response, json })
  }, { times: 1 })
  await page.evaluate(kbId => window.dispatchEvent(new CustomEvent('wekbgo:kb-saved', { detail: { kbId } })), next.kb.id)
  await expect(body).toHaveCount(0)
  await expect(edit).toHaveCount(0)
  await expect(page.locator('.wiki-reader-body:visible')).toContainText('观察记录')
  for (const [fixture, doc] of [[first, first.source], [next, next.target]]) {
    expect((await fixture.api('GET', fixture.path + '/pages/' + doc.slug)).content).toBe(doc.content)
  }
})

async function expectDocumentSummary(api, doc) {
  await expect.poll(async () => (await api('GET', '/knowledge/' + doc.id)).data,
    { timeout: 40000 }).toMatchObject({ summary_status: 'completed', description: '验潮站记录潮位变化。' })
}

async function buildWiki(api, path, ids, expected = 'succeeded') {
  const base = path.slice(0, -5) + '/associations/builds'
  await expect.poll(async () => {
    const rows = (await api('GET', path + '/documents')).data.documents
    return ids.every(id => rows.some(row => row.knowledge_id === id && row.parse_status === 'completed'))
  }, { timeout: 60000 }).toBe(true)
  const { data } = await api('POST', base, { mode: 'incremental', targets: ['wiki'] }, 202, { 'Idempotency-Key': randomUUID() })
  const url = base + '/' + data.id
  await expect.poll(async () => (await api('GET', url)).data.state, { timeout: 90000 }).not.toMatch(/^(pending|running|canceling)$/)
  const { data: run } = await api('GET', url)
  const detail = (await api('GET', url + '/items')).data.items
  expect(run.state, JSON.stringify(detail.map(i => [i.kind, i.state, i.reason]))).toBe(expected)
  expect(detail.some(item => item.kind === 'wiki' && item.title)).toBe(true)
}

test('Wiki 手动构建独立于文档解析，文档结果可展开关联页面', async ({ page }, info) => {
  test.setTimeout(180000)
  const { api, browser, path, source, doc, provider } = await wikiFixture(true)
  const current = async () => (await api('GET', path + '/documents')).data.documents.find(row => row.knowledge_id === doc.id)
  await expect.poll(async () => (await current())?.parse_status, { timeout: 45000 }).toMatch(/^(finalizing|completed)$/)
  await signIn(page)
  await page.goto(browser)
  await page.locator('.wiki-sidebar .wiki-document-button').click()
  const row = page.locator('.t-drawer:visible article').filter({ hasText: doc.title.replace(/\.md$/, '') })
  await expect(row).toBeVisible()
  await row.locator('.t-link').first().click()
  await expect(row.locator('section')).toContainText(source.title)
  await page.screenshot({ path: info.outputPath('wiki-documents.png') })
  await row.locator('section .t-link').filter({ hasText: source.title }).click()
  await expect(page.locator('.wiki-reader-body:visible').first()).toContainText('沿岸站点')
  expect((await current()).wiki_status).toBe('not_started')
  await buildWiki(api, path, [doc.id], 'partial')
  // The default fixture returns plain text for JSON extraction. The document
  // must remain readable once the Wiki's bounded generation budget runs out.
  const polling = { timeout: 90000, intervals: [1000, 2000, 4000] }
  await expect.poll(async () => (await current())?.can_retry, polling).toBe(true)
  await expectDocumentSummary(api, doc)
  const latest = await current()
  expect(latest).toMatchObject({ attempts: 1, parse_status: 'completed', wiki_status: 'failed', reported_calls: 0 })
  expect(latest.model_calls).toBeGreaterThan(0)
  await api('POST', path + '/documents/retry', { knowledge_ids: [doc.id, 'zz-missing'] }, 409)
  expect(await current()).toMatchObject({ can_retry: true, attempts: 1, wiki_status: 'failed' })
  await api('PUT', provider.path, { base_url: mockOrigin + '/wiki/v1' })
  await page.locator('.wiki-sidebar .wiki-document-button').click()
  await expect(row.locator('dd.failed')).toBeVisible()
  await expect(row.locator('dl dd').nth(5)).toHaveText('—')
  const retryResponse = () => page.waitForResponse(r => r.url().endsWith('/documents/retry') && r.request().method() === 'POST')
  await page.route('**/documents/retry', route => route.fulfill({ status: 503, json: { error: 'Wiki retry saved, please retry scheduling' } }), { times: 1 })
  const unavailable = retryResponse()
  await row.locator('header button').click()
  expect((await unavailable).status()).toBe(503)
  await expect(row.locator('header button')).toBeEnabled()
  const retry = retryResponse()
  await row.locator('header button').click()
  expect((await retry).status()).toBe(202)
  await expect.poll(async () => (await current())?.wiki_status, polling).toBe('completed')
  const recovered = await current()
  expect(recovered.model_calls).toBeGreaterThan(0)
  expect(recovered.reported_calls).toBeGreaterThan(0)
  expect(recovered.tokens).toBe(recovered.reported_calls * 15)
  expect(recovered.pages_done).toBeGreaterThan(0)
  const pages = await api('GET', path + '/pages?source_ref=' + doc.id)
  expect(pages.pages.some(item => item.page_type === 'summary')).toBe(true)
})

test('Wiki 渠道明确返回零令牌时，文档显示零且按实际用量结算', async ({ page }) => {
  test.setTimeout(120000)
  const text = '潮汐记录。'.repeat(7000) + '\n末行潮位为三米。'
  const { api, browser, path, doc, provider, source } = await wikiFixture(false, 'wiki-zero/v1', text)
  await buildWiki(api, path, [doc.id])
  const current = async () => (await api('GET', path + '/documents')).data.documents.find(row => row.knowledge_id === doc.id)
  await expect.poll(async () => (await current())?.wiki_status, { timeout: 90000 }).toBe('completed')
  await expectDocumentSummary(api, doc)
  const result = await current()
  expect(result.model_calls).toBeGreaterThan(0)
  expect(result).toMatchObject({ reported_calls: result.model_calls, tokens: 0 })
  const pages = await api('GET', path + '/pages?source_ref=' + doc.id)
  const summary = pages.pages.find(item => item.page_type === 'summary')
  expect(summary).toBeDefined()
  expect((await api('GET', path + '/pages/' + summary.slug)).content).toContain('末段记录为三米')
  const { data } = await api('GET', '/model-governance/usage')
  const calls = data.recent.filter(row => row.channel_id === provider.id && row.model_name === 'chat')
  expect(calls.length).toBeGreaterThan(0)
  for (const call of calls) expect(call).toMatchObject({ status: 'settled', tokens: 0 })
  await signIn(page)
  await page.goto(browser)
  await page.locator('.wiki-sidebar .wiki-document-button').click()
  const row = page.locator('.t-drawer:visible article').filter({ hasText: doc.title.replace(/\.md$/, '') })
  await expect(row.locator('dl dd').nth(5)).toHaveText('0')
  const stats = await row.locator('dl dd').allTextContents()
  await row.locator('.t-link').first().click()
  await row.locator('section .t-link').filter({ hasText: source.title }).click()
  await page.locator('.wiki-reader-actions button').nth(2).click()
  await page.getByRole('button', { name: '文档处理结果', exact: true }).first().click()
  await expect(row.locator('dl dd')).toHaveText(stats)
  await expect.poll(async () => (await api('GET', path + '/index?types=__intro_only__')).intro,
    { timeout: 50000, intervals: [1000, 2000, 4000] }).toContain('潮位由沿岸验潮站记录')
})

test('Wiki 目录失败可重试，删除回包不打断其他页面阅读', async ({ page }) => {
  test.setTimeout(90000)
  const { browser, path, source, target } = await wikiFixture()
  await signIn(page)
  await page.route(url => url.pathname.endsWith(path + '/index') && url.searchParams.get('types') === '__intro_only__',
    route => route.fulfill({ status: 503, json: { message: 'unavailable' } }), { times: 1 })
  let attempts = 0
  await page.route(url => url.pathname.endsWith(path + '/index') && url.searchParams.get('types') === 'synthesis',
    route => ++attempts === 1 ? route.fulfill({ status: 503, json: { message: 'unavailable' } }) : route.continue())
  await page.goto(browser)
  const retry = page.getByText('目录加载失败，重试', { exact: true }).first()
  await retry.click()
  const directory = page.locator('.wiki-index-body')
  await expect(directory).toContainText(source.title)
  await expect(retry).toBeVisible()
  expect(attempts).toBe(1)
  await expect(directory).toContainText(target.title)
  await retry.click()
  await expect.poll(() => attempts).toBe(2)
  await expect(retry).toBeHidden()
  await expect(directory.getByText(source.title, { exact: true })).toHaveCount(1)
  const search = page.locator('.wiki-sidebar-header input').first()
  await search.fill('潮')
  await search.press('Enter')
  const titles = page.locator('.wiki-sidebar .wiki-page-item-title:visible')
  await expect(titles).toHaveCount(2)
  await titles.filter({ hasText: source.title }).click()
  const reader = page.locator('.wiki-reader-body:visible').first()
  await expect(reader).toContainText('沿岸站点')
  const received = Promise.withResolvers()
  const release = Promise.withResolvers()
  const url = path + '/pages/' + source.slug
  await page.route(u => u.pathname.endsWith(url), async route => {
    if (route.request().method() !== 'DELETE') return route.continue()
    const response = await route.fetch()
    received.resolve(response.ok())
    await release.promise
    await route.fulfill({ response })
  })
  try {
    await page.locator('.wiki-reader-actions .wiki-action-btn--danger').click()
    await page.locator('.t-popconfirm:visible').getByRole('button', { name: /确认|确定/ }).click()
    expect(await received.promise).toBe(true)
    await titles.filter({ hasText: target.title }).click()
    await expect(reader).toContainText('观察记录')
  } finally {
    release.resolve()
  }
  await expect(titles.filter({ hasText: source.title })).toHaveCount(0)
  await expect(reader).toContainText('观察记录')
  await page.locator('.wiki-nav-back').click()
  await expect(page.locator('.wiki-index-body')).toBeVisible()
})

test('Wiki 同库两篇文档各自限制页数，缩小上限后撤回失效贡献', async () => {
  test.setTimeout(210000)
  const { api, kb, path } = await wikiFixture(false, 'wiki-limit/v1')
  const base = '/knowledge-bases/' + kb.id
  const limit = async max_pages_per_ingest => {
    await api('PATCH', base, { wiki_config: { auto_generate: true, max_pages_per_ingest } })
    expect((await api('GET', base)).data.wiki_config).toMatchObject({ auto_generate: true, max_pages_per_ingest })
  }
  const body = (i, round) => ({ title: '海湾观测' + i, status: 'publish',
    content: ('第' + round + '期，北港海湾第' + i + '号观测点的潮差为三米。').repeat(10) })
  await limit(0)
  const ids = await Promise.all([1, 2].map(async i =>
    (await api('POST', base + '/knowledge/manual', body(i, 1))).data.id))
  const check = async expected => {
    await buildWiki(api, path, ids)
    await expect.poll(async () => {
      const rows = (await api('GET', path + '/documents')).data.documents
      return ids.map(id => {
        const row = rows.find(item => item.knowledge_id === id)
        return [row?.parse_status, row?.wiki_status, row?.pages_done, row?.pages_total]
      })
    }, { timeout: 60000 }).toEqual(ids.map(() => ['completed', 'completed', expected, expected]))
    for (const id of ids) {
      const { pages } = await api('GET', path + '/pages?source_ref=' + id)
      expect(pages.filter(page => page.page_type === 'summary')).toHaveLength(1)
      expect(pages.filter(page => page.page_type !== 'summary').map(page => page.slug).sort())
        .toEqual(['concept/range', 'entity/bay', 'entity/north'].slice(0, expected - 1))
    }
  }
  await check(4)
  for (const max of [2, 1, 4]) {
    await limit(max)
    await Promise.all(ids.map((id, i) => api('PUT', '/knowledge/manual/' + id, body(i + 1, 4 - max))))
    await check(max)
  }
})
