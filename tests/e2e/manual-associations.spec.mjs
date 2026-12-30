import { test, expect } from '@playwright/test'
import { randomUUID } from 'node:crypto'
import { wikiFixture, signIn } from './wiki-fixture.mjs'

async function waitBuild(api, root, id) {
  const path = root + '/associations/builds/' + id
  await expect
    .poll(async () => (await api('GET', path)).data.state, { timeout: 90000 })
    .not.toMatch(/^(pending|running|canceling)$/)
  const { data: run } = await api('GET', path)
  const { data: detail } = await api('GET', path + '/items')
  expect(run.state, JSON.stringify(detail.items.map((i) => [i.kind, i.state, i.reason]))).toBe('succeeded')
  return run
}
test('跨文件关联只由用户启动，按范围执行并保留人工页面', async ({ page }) => {
  test.setTimeout(200000)
  const { api, kb, doc, path, source, browser } = await wikiFixture(true, 'wiki-zero/v1')
  const root = '/knowledge-bases/' + kb.id
  const base = root + '/associations'
  const headers = { 'Idempotency-Key': randomUUID() }
  const body = { mode: 'incremental', targets: ['wiki'] }
  try {
    await expect
      .poll(async () => (await api('GET', '/knowledge/' + doc.id)).data.parse_status, { timeout: 30000 })
      .toBe('completed')
    const status = async () => (await api('GET', base + '/status')).data
    expect((await status()).wiki_pending).toBe(1)
    expect((await api('GET', base + '/builds')).data.runs).toHaveLength(0)
    expect((await api('GET', root + '/retrieval/indexes')).data.cached).toBe(0)
    await api('POST', base + '/builds', body, 400)
    await api('POST', base + '/builds', { ...body, targets: ['graph'] }, 400, {
      'Idempotency-Key': randomUUID(),
    })
    await api('POST', path + '/documents/retry', { knowledge_ids: [doc.id] }, 409)
    const { data: build } = await api('POST', base + '/builds', body, 202, headers)
    expect((await api('POST', base + '/builds', body, 202, headers)).data.id).toBe(build.id)
    await api('POST', base + '/builds', { ...body, mode: 'full' }, 409, headers)
    const done = await waitBuild(api, root, build.id)
    const documents = (await api('GET', path + '/documents')).data.documents
    expect(documents[0].wiki_status).toBe('completed')
    expect(documents[0].pages_done).toBeGreaterThan(0)
    await api('GET', path + '/index?types=summary')
    await api('GET', path + '/pages?page_type=summary&category_depth=0')
    expect(done.pages).toBeGreaterThan(0)
    expect((await status()).wiki_pending).toBe(0)
    expect((await api('GET', path + '/pages/' + source.slug)).content).toBe(source.content)
    const empty = await api('POST', base + '/builds', body, 202, { 'Idempotency-Key': randomUUID() })
    expect((await waitBuild(api, root, empty.data.id)).total).toBe(0)
    for (const prefix of [root, '/knowledgebase/' + kb.id]) {
      const repair = await api('POST', prefix + '/wiki/rebuild-links', {}, 202)
      await waitBuild(api, root, repair.data.id)
    }
    await signIn(page)
    await page.setViewportSize({ width: 390, height: 844 })
    await page.goto(browser)
    const more = page.getByTestId('kb-more')
    await more.press('ArrowDown')
    await expect(page.getByTestId('kb-retrieval')).toBeFocused()
    await page.keyboard.press('ArrowUp')
    await expect(page.getByTestId('kb-associations')).toBeFocused()
    await page.keyboard.press('Enter')
    const center = page.getByTestId('association-center')
    await expect(center.getByText('构建记录')).toBeVisible()
    await expect.poll(() => center.evaluate(el => el.clientWidth >= 280 && el.scrollWidth <= el.clientWidth + 1)).toBe(true)
    await expect(center.getByRole('button', { name: '更新关联' })).toBeEnabled()
    await center.getByRole('button', { name: '更多构建操作' }).click()
    await page.getByText('全部重建', { exact: true }).last().click()
    await expect(page.getByText(/保留人工编辑/)).toBeVisible()
    await page.keyboard.press('Escape')
    await expect(page.getByText(/保留人工编辑/)).not.toBeVisible()
  } finally {
    await api('DELETE', root, undefined, [200, 202])
  }
})

test('手动构建期间的取消、并发提交与文档改版不发布迟到结果', async () => {
  test.setTimeout(180000)
  const prefix = 'wiki-probe-' + randomUUID()
  const url = 'http://127.0.0.1:' + (process.env.E2E_MOCK_PORT || 28082) + '/' + prefix + '/gate'
  const gate = async (method = 'GET') => (await fetch(url, { method })).json()
  await gate('POST')
  const { api, kb, doc, path } = await wikiFixture(false, prefix + '/v1')
  const root = '/knowledge-bases/' + kb.id
  const base = root + '/associations/builds'
  const start = () =>
    api('POST', base, { mode: 'incremental', targets: ['wiki'] }, [202, 409], {
      'Idempotency-Key': randomUUID(),
    })
  const state = async (id) => (await api('GET', base + '/' + id)).data.state
  const summary = async () => (await api('GET', path + '/pages?page_type=summary')).pages
  try {
    expect(await gate()).toMatchObject({ wiki: 0, page: 0, question: 0 })
    await api('POST', '/retrieval/search', { mode: 'wiki', query: '独立问题', knowledge_base_ids: [kb.id] })
    expect(await gate()).toMatchObject({ wiki: 0, page: 0 })
    const attempts = await Promise.all([start(), start()])
    expect(attempts.map((a) => a.httpStatus).sort()).toEqual([202, 409])
    const id = attempts.find((a) => a.httpStatus === 202).data.id
    await expect.poll(async () => (await gate()).wiki, { timeout: 30000 }).toBeGreaterThan(0)
    await api('POST', base + '/' + id + '/cancel', {})
    await gate('PUT')
    await expect.poll(() => state(id), { timeout: 30000 }).toBe('canceled')
    expect(await summary()).toHaveLength(0)
    await gate('POST')
    const next = (await start()).data.id
    await expect.poll(async () => (await gate()).wiki, { timeout: 30000 }).toBeGreaterThan(0)
    await api('PUT', '/knowledge/manual/' + doc.id, {
      title: '新版潮汐记录',
      status: 'publish',
      content: '新版海湾记录。'.repeat(60),
    })
    await gate('PUT')
    await expect.poll(() => state(next), { timeout: 45000 }).toMatch(/^(partial|failed)$/)
    expect(await summary()).toHaveLength(0)
    expect((await api('GET', root + '/associations/status')).data.wiki_pending).toBe(1)
    expect((await api('GET', base)).data.runs).toHaveLength(2)
    expect((await api('GET', path + '/search?q=' + encodeURIComponent('验潮站'))).pages).toHaveLength(0)
    const hits = await api('POST', '/retrieval/search', {
      mode: 'wiki',
      query: '验潮站',
      knowledge_base_ids: [kb.id],
    })
    expect(hits.data.wiki_pages).toHaveLength(0)
  } finally {
    await gate('PUT')
    await api('DELETE', root, undefined, [200, 202])
    await gate('DELETE')
  }
})

if (process.env.E2E_ASSOCIATION_FAULT_PROJECT) {
  test('隔离环境中断应用后恢复同一个手动构建', async () => {
    test.setTimeout(300000)
    const { recoverAssociation } = await import('./association-recovery.mjs')
    await recoverAssociation()
  })
}
