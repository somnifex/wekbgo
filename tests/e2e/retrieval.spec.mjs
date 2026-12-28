import { test, expect } from '@playwright/test'
import { readFileSync, writeFileSync } from 'node:fs'
import { blockWrites, channel, checkIndex, login, mockOrigin, origin, unique, user } from './client.mjs'

test('检索实例能力与知识库绑定保持一致', async () => {
  const api = await login()
  const { data: types } = await api('GET', '/vector-stores/types')
  expect(types.map(row => row.type).sort()).toEqual([
    'doris', 'elasticsearch', 'milvus', 'opensearch', 'qdrant', 'tencent_vectordb', 'weaviate',
  ])
  const { data: stores } = await api('GET', '/vector-stores')
  const active = stores.filter(row => row.source === 'env' && row.available)
  expect(active.length).toBeGreaterThan(0)
  if (process.env.E2E_SEARCH_ENGINE) {
    const drivers = [process.env.E2E_SEARCH_ENGINE, process.env.E2E_MIXED].filter(Boolean)
    expect(active.map(row => row.id).sort()).toEqual(drivers.map(name => '__env_' + name + '__').sort())
    for (const store of active) {
      expect(store.capabilities.keyword).toBe(true)
      expect(store.capabilities.vector).toBe(store.id !== '__env_elasticsearch_v7__')
    }
  }
  for (const store of active) {
    expect(store.readonly).toBe(true)
    expect((await api('GET', '/vector-stores/' + store.id)).data.capabilities).toEqual(store.capabilities)
  }
  const { data: kb } = await api('POST', '/knowledge-bases', { name: unique('retrieval') }, 201)
  const path = '/knowledge-bases/' + kb.id
  try {
    expect(kb.indexing_strategy.vector_enabled).toBe(active.some(s => s.capabilities.vector))
    expect(kb.indexing_strategy.keyword_enabled).toBe(active.some(s => s.capabilities.keyword))
    await api('PUT', path, { name: unique('renamed'), vector_store_id: active[0].id }, [200, 400])
    const saved = (await api('GET', path)).data
    expect(saved.vector_store_id ?? null).toBe(kb.vector_store_id ?? null)

  } finally {
    await api('DELETE', path, undefined, [200, 202])
  }
})

test('数据源配置编辑保留版本冲突保护', async () => {
  const api = await login()
  const { data: kb } = await api('POST', '/knowledge-bases', { name: unique('source-scope') }, 201)
  try {
    const input = pausedDrive(kb.id)
    await api('POST', '/datasource', { ...input, status: 'active' }, 400)
    const drive = await api('POST', '/datasource', input, 201)
    expect(drive.id).toBeTruthy()
    const stored = await api('GET', '/datasource/' + drive.id)
    expect(stored.sync_deletions).toBe(false)
    expect(stored.config?.credentials).toBeUndefined()
    await checkDriveEdits(api, drive, stored)
    const keys = '/system/admin/api-keys'
    const { data: key } = await api('POST', keys, { name: unique('scope'), capabilities: ['manage_models'] }, 201)
    try {
      const response = await fetch(origin + '/api/v1/datasource/' + drive.id + '/resources?page_size=5', {
        headers: { 'X-API-Key': key.token }, redirect: 'error',
      })
      expect(response.status).toBe(403)
    } finally {
      await api('DELETE', keys + '/' + key.id)
    }
  } finally {
    await api('DELETE', '/knowledge-bases/' + kb.id, undefined, [200, 202])
  }
})

test('同一检索实例的两个知识库分别召回，删除后只保留另一个库的文档', async () => {
  test.setTimeout(120000)
  const api = await login()
  const { E2E_RECALL_PHASE: phase, E2E_RECALL_FILE: fileName } = process.env
  const { paths, docs } = phase === 'read'
    ? JSON.parse(readFileSync(fileName, 'utf8'))
    : { paths: [], docs: [] }
  const checkDocuments = (ids, immediate) => checkIndex(paths.map(path => path.split('/').at(-1)),
    ids.map(knowledge_id => ({ knowledge_id })), ['knowledge_id'], immediate)
  const text = '松林项目年度检索验收'
  const search = async (i, flags = {}) => {
    const { data } = await api('POST', paths[i] + '/hybrid-search', {
      query_text: text, match_count: 4, vector_threshold: 0.1, ...flags,
    })
    return (data || []).map(hit => hit.knowledge_id)
  }
  const route = unique('rebuild')
  const upload = async () => {
    const source = await channel(api, 'retrieval', route + '/v1')
    const { data: embedding } = await api('POST', '/models', {
      name: 'native', type: 'Embedding', channel_id: source.id,
      parameters: { embedding_parameters: { dimension: 768 } },
    }, 201)
    for (let i = 0; i < 2; i++) {
      const { data: kb } = await api('POST', '/knowledge-bases', {
        name: unique('isolation'), embedding_model_id: embedding.id,
      }, 201)
      paths.push('/knowledge-bases/' + kb.id)
      const file = new FormData()
      file.append('file', new File([text + ' rebuild-source'], unique('isolation') + '.txt', { type: 'text/plain' }))
      file.append('process_config', JSON.stringify({ summary_enabled: false }))
      const { data: doc } = await api('POST', paths[i] + '/knowledge/file', file)
      docs.push(doc.id)
      await expect.poll(async () => (await api('GET', '/knowledge/' + doc.id)).data.parse_status,
        { timeout: 30000 }).toBe('completed')
    }
    await api('PUT', '/models/' + embedding.id, {
      parameters: { embedding_parameters: { dimension: 384 } },
    }, 409)
    await api('PUT', '/models/' + embedding.id, { display_name: unique('same-dimension') })
  }
  try {
    if (phase !== 'read') await upload()
    expect(new Set(docs).size).toBe(2)
    const modes = [{ disable_vector_match: true }]
    if (process.env.E2E_MIXED || process.env.E2E_SEARCH_ENGINE !== 'elasticsearch_v7') modes.push({ disable_keywords_match: true }, {})
    for (const flags of modes) {
      for (const i of [0, 1]) {
        await expect.poll(() => search(i, flags), { timeout: 10000 }).toEqual([docs[i]])
      }
    }
    await checkDocuments(docs)
    if (process.env.E2E_RESTORE) {
      const versions = paths[0] + '/knowledge/' + docs[0] + '/versions'
      const history = async () => (await api('GET', versions)).data
      if (phase === 'write') {
        const replacement = new FormData()
        replacement.append('file', new File([text + ' 第二版'], '第二版.txt', { type: 'text/plain' }))
        replacement.append('target_revision', (await history()).revision)
        await api('POST', versions, replacement)
        await expect.poll(async () => (await history()).total, { timeout: 30000 }).toBe(2)
      } else {
        const saved = await history()
        expect(saved.total).toBe(2)
        await api('POST', versions + '/1/restore', { target_revision: saved.revision })
        await expect.poll(async () => (await history()).total, { timeout: 30000 }).toBe(3)
        await expect.poll(() => search(0), { timeout: 10000 }).toEqual([docs[0]])
      }
    }
    if (phase === 'read') await checkReaderRevocation(api, paths[0].split('/').at(-1), docs[0])
    if (phase === 'write') {
      writeFileSync(fileName, JSON.stringify({ paths, docs }), { flag: 'wx' })
      return
    }
    if (!phase && process.env.E2E_SEARCH_ENGINE === 'elasticsearch_v8') {
      await checkWrongDimension(api)
      for (const flags of modes) expect(await search(0, flags)).toEqual([docs[0]])
      await checkDocuments(docs)
    }
    if (!phase && process.env.E2E_SEARCH_ENGINE && !['postgres', 'sqlite'].includes(process.env.E2E_SEARCH_ENGINE)) {
      await api('POST', paths[0] + '/rebuild-index', { mode: 'reembed' }, 409)
      for (const flags of modes) expect(await search(0, flags)).toEqual([docs[0]])
    } else if (!phase && modes.length > 1) {
      const gate = (process.env.E2E_LOCAL_PORT ? mockOrigin : 'http://127.0.0.1:' + Number(process.env.E2E_MOCK_PORT || 28082)) + '/' + route + '/gate'
      const control = async method => (await fetch(gate, { method })).json()
      const original = (await api('GET', paths[0])).data
      await control('POST')
      try {
        const { data } = await api('POST', paths[0] + '/rebuild-index', { mode: 'reembed' })
        expect(data).toMatchObject({ document_count: 1, mode: 'reembed' })
        await expect.poll(async () => (await control('GET')).failed, { timeout: 25000 }).toBeGreaterThan(0)
        for (const flags of modes) expect(await search(0, flags)).toEqual([docs[0]])
        await checkDocuments(docs)
        // A distinct vector proves the worker has published the rebuilt index.
        const marker = { query_text: '新索引标记', disable_keywords_match: true, vector_threshold: 0.99 }
        expect(await search(0, marker)).toEqual([])
        await control('PUT')
        await api('POST', paths[0] + '/rebuild-index', { mode: 'reembed' })
        await expect.poll(() => search(0, marker), { timeout: 25000 }).toEqual([docs[0]])
        expect(await search(1, marker)).toEqual([])
        await checkDocuments(docs)
        expect((await api('GET', paths[0])).data.vector_store_id).toEqual(original.vector_store_id)
      } finally {
        await control('DELETE')
      }
    }
    const docPath = '/knowledge/' + docs[0]
    const { data: deletion } = await api('DELETE', docPath)
    expect(deletion.task_id).toBeTruthy()
    // The worker removes the document row after the index cleanup succeeds.
    await expect.poll(async () => (await api('GET', docPath, undefined, [200, 404])).httpStatus,
      { timeout: 20000 }).toBe(404)
    await checkDocuments([docs[1]], true)
    await expect.poll(() => search(0), { timeout: 20000 }).toEqual([])
    expect(await search(1)).toEqual([docs[1]])
  } finally {
    if (phase !== 'write') {
      for (const path of paths) await api('DELETE', path, undefined, [200, 202])
    }
  }
  await checkDocuments([])
})

async function checkDriveEdits(api, created, initial) {
  const path = '/datasource/' + created.id
  expect(Date.parse(created.updated_at)).toBe(Date.parse(initial.updated_at))
  const sync_schedule = '0 0 12 * * *'
  const saved = await api('PATCH', path + '/sync-settings', { updated_at: created.updated_at, sync_schedule })
  expect(saved.sync_schedule).toBe(sync_schedule)
  expect(saved.updated_at).not.toBe(initial.updated_at)
  const stale = { updated_at: initial.updated_at }
  await api('PUT', path, { ...stale, name: '过期编辑' }, 409)
  await api('PATCH', path + '/sync-settings', { ...stale, sync_schedule: '' }, 409)
  await api('PUT', path + '/credentials', { ...stale, credentials: { bot_id: 'stale' } }, 409)
  await api('DELETE', path + '/credentials/credentials?updated_at=' + encodeURIComponent(initial.updated_at), undefined, 409)
  const current = await api('GET', path)
  expect(current).toMatchObject({ name: initial.name, status: 'paused', sync_schedule, updated_at: saved.updated_at })
  const manual = await api('PATCH', path + '/sync-settings', { sync_schedule: '' })
  expect(manual.sync_schedule).toBe('')
  expect(manual.status).toBe('paused')
}

function pausedDrive(id) {
  return {
    knowledge_base_id: id, name: unique('drive'), type: 'wecom_drive',
    config: { settings: {}, resource_ids: [] }, status: 'paused', sync_deletions: true,
  }
}

if (process.env.E2E_SEARCH_ENGINE === 'milvus') {
  test('Milvus 两个数据库中的同名集合分别写入和删除', async () => {
    test.setTimeout(120000)
    const api = await login()
    const call = async (endpoint, payload) => {
      const url = 'http://127.0.0.1:' + Number(process.env.E2E_GRPC_PORT) + '/v2/vectordb/' + endpoint
      const res = await fetch(url, { method: 'POST', redirect: 'error', signal: AbortSignal.timeout(10000),
        headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(payload) })
      expect(res.ok).toBe(true)
      const body = await res.json()
      expect(body.code, body.message).toBe(0)
      return body.data
    }
    const channelInfo = await channel(api, 'multiple')
    const { data: model } = await api('POST', '/models', {
      name: 'native', type: 'Embedding', channel_id: channelInfo.id,
      parameters: { embedding_parameters: { dimension: 768 } },
    }, 201)
    const rows = []
    const ids = async dbName => (await call('entities/query', {
      dbName, collectionName: 'shared_768', filter: 'knowledge_id != ""', limit: 10,
      outputFields: ['knowledge_id'], consistencyLevel: 'Strong',
    })).map(row => row.knowledge_id)
    for (const database of ['east', 'west']) {
      await call('databases/create', { dbName: database })
      const config = { name: unique(database), engine_type: 'milvus',
        connection_config: { addr: '127.0.0.1:' + process.env.E2E_GRPC_PORT, database },
        index_config: { collection_name: 'shared' } }
      const { data: store } = await api('POST', '/vector-stores', config, 201)
      await api('POST', '/vector-stores', { ...config, name: unique('duplicate') }, 409)
      const { data: kb } = await api('POST', '/knowledge-bases', {
        name: unique(database), embedding_model_id: model.id, vector_store_id: store.id,
      }, 201)
      expect(kb.vector_store_id).toBe(store.id)
      const path = '/knowledge-bases/' + kb.id
      const file = new FormData()
      file.append('file', new File(['松林项目年度检索验收'], database + '.txt', { type: 'text/plain' }))
      file.append('process_config', JSON.stringify({ summary_enabled: false }))
      const { data: doc } = await api('POST', path + '/knowledge/file', file)
      await expect.poll(async () => (await api('GET', '/knowledge/' + doc.id)).data.parse_status,
        { timeout: 30000 }).toBe('completed')
      rows.push({ database, path, id: doc.id })
    }
    for (const { database, id } of rows) await expect.poll(() => ids(database)).toEqual([id])
    await api('DELETE', '/knowledge/' + rows[0].id)
    await expect.poll(() => ids('east'), { timeout: 20000 }).toEqual([])
    expect(await ids('west')).toEqual([rows[1].id])
    for (const mode of [{ disable_vector_match: true }, { disable_keywords_match: true }]) {
      const { data } = await api('POST', rows[1].path + '/hybrid-search', {
        query_text: '松林项目年度检索验收', match_count: 3, ...mode,
      })
      expect(data.map(row => row.knowledge_id)).toEqual([rows[1].id])
    }
    for (const row of rows) await api('DELETE', row.path, undefined, [200, 202])
  })
}

test('浏览器检查 Milvus 配置和微盘凭据表单', async ({ page }) => {
  test.setTimeout(90000)
  page.setDefaultTimeout(9000)
  page.setDefaultNavigationTimeout(30000)
  const api = await login()
  const { data: kb } = await api('POST', '/knowledge-bases', { name: unique('drive-ui') }, 201)
  try {
    const input = pausedDrive(kb.id)
    const drive = await api('POST', '/datasource', input, 201)
    await page.goto(origin + '/login')
    await page.getByPlaceholder('输入邮箱地址').fill(user.email)
    await page.getByPlaceholder('输入密码').fill(user.password)
    await page.locator('input[type=password]').press('Enter')
    await page.waitForURL('**/platform/**')
    const skip = page.locator('.guide:visible').getByRole('button', { name: /^跳过(引导)?$/ }).first()
    await page.addLocatorHandler(skip, async () => skip.click())
    await page.goto(origin + '/platform/settings?section=vectorstore')
    await page.locator('.store-card--add').click()
    const drawer = page.locator('.setting-drawer__body:visible').last()
    await drawer.locator('.t-select').first().click()
    await page.locator('.t-select-option:visible').filter({ hasText: 'Milvus' }).click()
    await drawer.locator('.advanced-toggle').click()
    await expect(drawer.getByText('距离度量', { exact: true })).toBeVisible()
    await expect(drawer.getByText('分词器', { exact: true })).toBeVisible()
    const analyzer = drawer.locator('.form-item').filter({ hasText: '分词器' }).locator('.t-select')
    await analyzer.click()
    await page.locator('.t-select-option:visible').filter({ hasText: '多语言' }).click()
    await expect(analyzer.locator('input').first()).toHaveValue('多语言')
    await page.goto(origin + '/platform/knowledge-bases/' + kb.id)
    await page.locator('.kb-settings-button:visible').first().click({ timeout: 30000 })
    await page.getByRole('dialog', { name: '知识库设置' }).getByText('数据源', { exact: true }).click()
    await page.locator('.ds-card').filter({ hasText: input.name }).click()
    await page.getByRole('button', { name: '配置', exact: true }).click()
    await expect(drawer.getByText('机器人 ID')).toBeVisible()
    await expect(drawer.getByText('机器人密钥')).toBeVisible()
    await expect(drawer.locator('input[type=password]').first()).toHaveValue('')
    await checkDrivePicker(page, drawer, drive.id)
    const path = '/datasource/' + drive.id
    const footer = page.locator('.setting-drawer__footer-right:visible').last()
    const next = footer.getByRole('button', { name: '下一步' })
    const save = footer.getByRole('button', { name: '保存', exact: true })
    await next.click()
    await save.click()
    await expect(save).toBeHidden()
    await expect(page.locator('.ds-card').filter({ hasText: input.name })).toBeVisible()
    const saved = await api('GET', path)
    expect(saved.config.resource_ids).toEqual(['file:a', 'folder:a'])
    expect(saved.config.settings.wecom_names['folder:a'].name).toBe('观测报告')
    expect(saved.status).toBe('paused')
    expect(saved.config.settings.wecom_names['file:a'].name).toBe('观测报告')
    await page.locator('.ds-card').filter({ hasText: input.name }).click()
    await page.getByRole('button', { name: '配置', exact: true }).click()
    await drawer.locator('.form-item').filter({ hasText: '机器人 ID' }).locator('input').first().fill('demo')
    await drawer.locator('input[type=password]').first().fill('fixture')
    await next.click()
    await expect(drawer.locator('.drive-tags .t-tag')).toHaveText(['观测报告', '观测报告'])
    await next.click()
    const sync_schedule = '0 0 15 * * *'
    await api('PATCH', path + '/sync-settings', { sync_schedule })
    await save.click()
    await expect(page.getByText('数据源已更新，请刷新后重试')).toBeVisible()
    expect((await api('GET', path)).sync_schedule).toBe(sync_schedule)
  } finally {
    await api('DELETE', '/knowledge-bases/' + kb.id, undefined, [200, 202])
  }
})

async function checkDrivePicker(page, drawer, id) {
  const path = '**/api/v1/datasource/' + id
  await page.route(path + '/credentials', route => route.fulfill({ json: { success: true } }))
  const file = { external_id: 'file:a', name: '观测报告' }
  const sameName = { external_id: 'folder:a', name: file.name, has_children: true }
  const folder = { external_id: 'folder:one', name: '观测站', has_children: true }
  let repeats = 0
  await page.route(path + '/resources?*', route => {
    const params = new URL(route.request().url()).searchParams
    if (!params.get('parent_id')) return route.fulfill({ json: { resources: [folder] } })
    switch (params.get('cursor')) {
      case null: return route.fulfill({ json: { resources: [], next_cursor: 'second' } })
      case 'second': return route.fulfill({ json: { resources: [file], next_cursor: 'third' } })
      case 'third': return route.fulfill({ json: { resources: [file, sameName], next_cursor: 'end' } })
      default: return route.fulfill({ json: { resources: [], next_cursor: repeats++ ? '' : 'end' } })
    }
  })
  await drawer.locator('.form-item').filter({ hasText: '机器人 ID' }).locator('input').first().fill('demo')
  await drawer.locator('input[type=password]').first().fill('fixture')
  await page.locator('.setting-drawer__footer-right:visible').last().getByRole('button', { name: '下一步' }).click()
  const picker = page.locator('.drive-picker:visible')
  await picker.getByTitle('观测站').click()
  await picker.getByTitle('观测报告').click()
  await expect(picker.locator('.drive-tags')).toContainText('观测报告')
  const more = picker.locator('.drive-status button')
  await more.click()
  const rows = picker.locator('.drive-row')
  await expect(rows.getByTitle('观测报告')).toHaveCount(2)
  await expect(rows.first().getByRole('checkbox')).toBeChecked()
  const folderCheck = rows.last().getByRole('checkbox')
  await expect(folderCheck).not.toBeChecked()
  await rows.last().locator('.t-checkbox').click()
  await expect(folderCheck).toBeChecked()
  await expect(picker.locator('.drive-tags .t-tag')).toHaveText(['观测报告', '观测报告'])
  await more.click()
  await expect(more).toContainText('重试')
  await more.click()
  await expect(more).toHaveCount(0)
  expect(repeats).toBe(2)
  await picker.locator('nav button').first().click()
  await expect(picker.getByTitle('观测站')).toBeVisible()
  await expect(picker.locator('.drive-tags')).toContainText('观测报告')
}

test('问答检索遵守库的检索能力、标签、推荐与停用状态', async () => {
  const api = await login()
  const source = await channel(api, 'faq-recall')
  const { data: embedding } = await api('POST', '/models', {
    name: 'native', type: 'Embedding', channel_id: source.id,
    parameters: { embedding_parameters: { dimension: 768 } },
  }, 201)
  const input = { name: unique('faq-recall'), type: 'faq', embedding_model_id: embedding.id }
  const keywordOnly = !process.env.E2E_MIXED && process.env.E2E_SEARCH_ENGINE === 'elasticsearch_v7'
  if (keywordOnly) {
    await api('POST', '/knowledge-bases', { ...input, indexing_strategy: { vector_enabled: true } }, 400)
  }
  const { data: kb } = await api('POST', '/knowledge-bases', input, 201)
  const base = '/knowledge-bases/' + kb.id
  const path = base + '/faq'
  try {
    expect(kb.indexing_strategy.vector_enabled).toBe(!keywordOnly)
    if (process.env.E2E_SEARCH_ENGINE === 'weaviate') {
      const check = grpc => api('POST', '/vector-stores/test', {
        engine_type: 'weaviate', connection_config: { scheme: 'http',
          host: '127.0.0.1:' + process.env.E2E_INDEX_PORT, grpc_address: '127.0.0.1:' + grpc },
      })
      const failed = await check(process.env.E2E_INDEX_PORT)
      expect(failed.success).toBe(false)
      expect(failed.error).toContain('gRPC')
      expect((await check(process.env.E2E_GRPC_PORT)).success).toBe(true)
    }
    const tag = async name => (await api('POST', base + '/tags', { name })).data.seq_id
    const east = await tag('东站')
    const west = await tag('西站')
    const create = async (question, tag_id, is_recommended) => (await api('POST', path + '/entry', {
      standard_question: question, tag_id, is_recommended, answers: ['每小时一次'],
    })).data
    const a = await create('东站潮汐观测频率', east, false)
    const b = await create('西站潮汐观测频率', west, true)
    const search = async (options = {}) => {
      const { data } = await api('POST', path + '/search', {
        query_text: '潮汐观测频率', vector_threshold: 0.01, ...options,
      })
      return data.map(row => row.standard_question)
    }
    const polling = { timeout: 20000 }
    await expect.poll(() => search({ first_priority_tag_ids: [west], second_priority_tag_ids: [east] }), polling)
      .toEqual([b.standard_question, a.standard_question])
    expect(await search({ first_priority_tag_ids: [east] })).toEqual([a.standard_question])
    expect(await search({ first_priority_tag_ids: [-1] })).toEqual([])
    expect(await search({ only_recommended: true, match_count: 1 })).toEqual([b.standard_question])
    await api('PUT', path + '/entries/fields', { by_id: { [b.id]: { is_enabled: false } } })
    await expect.poll(() => search(), polling).toEqual([a.standard_question])
    expect(await search({ only_recommended: true })).toEqual([])
    const patch = async fields => {
      const update = status => api('PUT', path + '/entries/fields', { by_id: { [b.id]: fields } }, status)
      if (process.env.E2E_FAULT_DB) {
        try {
          await blockWrites(true)
          await update(500)
        } finally {
          await blockWrites(false)
        }
      }
      await update(200)
    }
    await patch({ is_enabled: true })
    await expect.poll(() => search({ only_recommended: true }), polling).toEqual([b.standard_question])
    await patch({ tag_id: east })
    await expect.poll(() => search({ first_priority_tag_ids: [east], only_recommended: true }), polling)
      .toEqual([b.standard_question])
    expect(await search({ first_priority_tag_ids: [west] })).toEqual([])
  } finally {
    await api('DELETE', base, undefined, [200, 202])
  }
})

// Run after an application restart against the exact index and files written in the first phase.
async function checkReaderRevocation(api, id, doc) {
  const name = unique('reader')
  const email = name + '@example.test'
  const account = await api('POST', '/system/admin/users/create', { username: name, email }, 201)
  const { data: role } = await api('POST', '/iam/roles', {
    code: name.replaceAll('-', '_'), name, kind: 'business',
    permissions: ['kb.view', 'asset.view', 'asset.download', 'search.execute'].map(action => ({ action, allowed: true })),
  }, 201)
  const roles = '/iam/users/' + account.user.id + '/roles'
  const grants = '/iam/knowledge-bases/' + id + '/role-grants'
  const base = '/knowledge-bases/' + id
  const assignment = (await api('POST', roles, { role_id: role.id }, 201)).data
  await api('PUT', grants, { role_id: role.id, mode: 'inherit' })
  const { settings } = (await api('GET', base + '/permissions')).data
  await api('PUT', base + '/permissions', { ...settings, published: true })
  const { token } = await api('POST', '/auth/login', { email, password: account.generated_password })
  const headers = { Authorization: 'Bearer ' + token, 'Content-Type': 'application/json' }
  const download = () => fetch(origin + '/api/v1/knowledge/' + doc + '/download', { headers })
  const search = () => fetch(origin + '/api/v1' + base + '/hybrid-search', {
    method: 'POST', headers, body: JSON.stringify({ query_text: '松林项目年度检索验收', match_count: 4 }),
  })
  expect(await (await download()).text()).toBe('松林项目年度检索验收 rebuild-source')
  expect((await (await search()).json()).data.map(row => row.knowledge_id)).toEqual([doc])
  await api('DELETE', grants + '/' + role.id)
  expect((await download()).status).toBe(404)
  expect([403, 404]).toContain((await search()).status)
  await api('DELETE', roles + '/' + assignment.id)
  await api('DELETE', '/iam/roles/' + role.id)
}

async function checkWrongDimension(api) {
  const source = await channel(api, 'dimension')
  const { data: model } = await api('POST', '/models', {
    name: 'short', type: 'Embedding', channel_id: source.id,
    parameters: { embedding_parameters: { dimension: 384, supports_dimension_override: true } },
  }, 201)
  const probe = await api('POST', '/initialization/embedding/test', { modelId: model.id })
  expect(probe.data).toMatchObject({ available: true, dimension: 384 })
  const { data: kb } = await api('POST', '/knowledge-bases', {
    name: unique('dimension'), embedding_model_id: model.id,
  }, 201)
  const base = '/knowledge-bases/' + kb.id
  try {
    const form = new FormData()
    form.append('file', new File(['错误维度不得入库'], '维度检查.txt', { type: 'text/plain' }))
    form.append('process_config', JSON.stringify({ summary_enabled: false }))
    const { data: doc } = await api('POST', base + '/knowledge/file', form)
    const detail = async () => (await api('GET', '/knowledge/' + doc.id)).data
    await expect.poll(async () => (await detail()).parse_status, { timeout: 30000 }).toBe('failed')
    await checkIndex([kb.id], [], ['knowledge_id'], true)
  } finally {
    await api('DELETE', base, undefined, [200, 202])
  }
}
