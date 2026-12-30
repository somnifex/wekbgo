import { expect } from '@playwright/test'
import { channel, login, origin, unique, user } from './client.mjs'

export async function signIn(page, credentials = user) {
  page.setDefaultTimeout(15000)
  await page.addInitScript(() => {
    localStorage.setItem('wekbgo:new-user-guide-done:v1', '1')
    localStorage.setItem('wekbgo:contextual-guide-kb-detail:v1', '1')
  })
  await page.route('**/*', route => {
    const url = new URL(route.request().url())
    return url.origin === origin || ['blob:', 'data:'].includes(url.protocol) ? route.continue() : route.abort()
  })
  await page.goto(origin + '/login')
  await page.getByPlaceholder('输入邮箱地址').fill(credentials.email)
  await page.getByPlaceholder('输入密码').fill(credentials.password)
  await page.locator('input[type=password]').press('Enter')
  await page.waitForURL('**/platform/**')
}

export async function wikiFixture(auto = false, base = 'wiki-default/v1', content) {
  const api = await login()
  const provider = await channel(api, 'wiki', base)
  const { data: embedding } = await api('POST', '/models', {
    name: 'native', type: 'Embedding', channel_id: provider.id,
    parameters: { embedding_parameters: { dimension: 768 } },
  }, 201)
  const { data: chat } = await api('POST', '/models', {
    name: 'chat', type: 'KnowledgeQA', channel_id: provider.id,
  }, 201)
  const { data: kb } = await api('POST', '/knowledge-bases', {
    name: unique('Wiki'), embedding_model_id: embedding.id, summary_model_id: chat.id,
    indexing_strategy: { vector_enabled: true, keyword_enabled: true, wiki_enabled: true },
    wiki_config: { auto_generate: auto, max_pages_per_ingest: 4 },
  }, 201)
  const path = '/knowledge-bases/' + kb.id + '/wiki'
  const browser = origin + '/platform/knowledge-bases/' + kb.id + '?tab=wiki'
  const { data: doc } = await api('POST', '/knowledge-bases/' + kb.id + '/knowledge/manual', {
    title: unique('潮汐记录'), status: 'publish', content: content ?? '潮汐是海水周期性涨落的现象。潮位由潮汐观测站记录。'.repeat(10),
  })
  await expect.poll(async () => (await api('GET','/knowledge/'+doc.id)).data.parse_status,{timeout:30000}).toBe('completed')
  const create = (slug, title, content, refs = []) => api('POST', path + '/pages', {
    slug, title, content, source_refs: refs, page_type: 'concept', status: 'published',
  }, 201)
  const target = await create('concept/tide', '潮汐观察', '观察记录以潮位和时间为准。')
  const source = await create('concept/station', '验潮站', '沿岸站点用于记录[[concept/tide|潮汐观察]]。', [doc.id])
  expect(source.out_links).toContain(target.slug)
  return { api, kb, path, browser, doc, source, target, provider }
}
