import { test, expect } from '@playwright/test'
import { origin, unique } from './client.mjs'
import { wikiFixture } from './wiki-fixture.mjs'

// Use the same public protocol as an external client. Keep the generated
// endpoint token inside this closure and out of response diagnostics.
function connection(endpoint) {
  let id = 0
  return async (method, params, expectedError) => {
    const response = await fetch(origin + '/mcp/' + endpoint.id, {
      method: 'POST', redirect: 'error',
      headers: {
        Accept: 'application/json, text/event-stream', 'Content-Type': 'application/json',
        Authorization: 'Bearer ' + endpoint.token, 'MCP-Protocol-Version': '2025-03-26',
      },
      body: JSON.stringify({ jsonrpc: '2.0', id: ++id, method, params }),
    })
    expect(response.status, method).toBe(200)
    const text = await response.text()
    const body = JSON.parse(text.startsWith('{') ? text : text.split('\n').find(s => s.startsWith('data:')).slice(5))
    expect(body.error?.code, method).toBe(expectedError)
    return body.result
  }
}

test('MCP 客户端在单库和多库授权下读取 Wiki、列出和写入文档', async () => {
  const { api, kb, source, doc } = await wikiFixture()
  const userID = (await api('GET', '/auth/me')).data.user.id
  const userRoles = '/iam/users/' + userID + '/roles'
  const grants = '/iam/knowledge-bases/' + kb.id + '/role-grants'
  const code = unique('wiki_reader').replaceAll('-', '_')
  const { data: role } = await api('POST', '/iam/roles', {
    code, name: code, kind: 'business', assignable_to_key: true,
    permissions: ['kb.view', 'asset.view', 'asset.upload', 'search.execute'].map(action => ({ action, allowed: true })),
  }, 201)
  let assignment, endpoint, grant
  try {
    assignment = (await api('POST', userRoles, { role_id: role.id }, 201)).data
    grant = await api('PUT', grants, { role_id: role.id, mode: 'inherit' })
    const tools = ['retrieval_search', 'wiki_search', 'wiki_read_page', 'wiki_index', 'list_documents', 'add_document']
    endpoint = (await api('POST', '/mcp-endpoints', {
      name: unique('wiki'), tools, knowledge_base_ids: [kb.id], user_role_ids: [assignment.id],
    }, 201)).data
    const rpc = connection(endpoint)
    const init = await rpc('initialize', { protocolVersion: '2025-03-26', capabilities: {}, clientInfo: { name: 'wiki-e2e', version: '1' } })
    expect(init.capabilities.tools).toBeDefined()
    const permissions = '/knowledge-bases/' + kb.id + '/permissions'
    const { settings } = (await api('GET', permissions)).data
    expect(settings.published).toBe(false)
    expect((await rpc('tools/list', {})).tools).toEqual([])
    await api('PUT', permissions, { ...settings, published: true })
    expect((await rpc('tools/list', {})).tools.map(t => t.name).sort()).toEqual(tools.sort())
    const call = async (name, args) => {
      const result = await rpc('tools/call', { name, arguments: args })
      expect(result.isError, name).not.toBe(true)
      return result.content.map(c => c.text).join('\n')
    }
    await expect.poll(async()=> (await api('GET','/knowledge/'+doc.id)).data.parse_status,{timeout:30000}).toBe('completed')
    const scoped={query:'验潮站',mode:'wiki',knowledge_base_ids:[kb.id]}
    expect(JSON.parse(await call('retrieval_search',scoped)).wiki_pages[0].id).toBe(source.id)
    for (const extra of [{knowledge_base_ids:['outside']},{knowledge_ids:['outside']},{include_diagnostics:true,knowledge_ids:[]}]) {
      const denied=await rpc('tools/call',{name:'retrieval_search',arguments:{...scoped,...extra}})
      expect(denied.isError).toBe(true)
    }
    const scope = { knowledge_base_id: kb.id }
    for (const id of ['', '   ', unique('outside')]) {
      const result = await rpc('tools/call', { name: 'wiki_index', arguments: { knowledge_base_id: id } })
      expect(result.isError).toBe(true)
      expect(JSON.stringify(result.content)).not.toContain(doc.id)
    }
    expect(await call('list_documents', { knowledge_base_id: kb.name })).toContain(doc.id)
    expect(await call('wiki_index', scope)).toContain(source.title)
    expect(await call('wiki_search', { query: source.title, knowledge_base_ids: [kb.id] })).toContain(source.slug)
    expect(await call('wiki_read_page', { ...scope, slug: source.slug })).toContain('沿岸站点')
    expect(await call('list_documents', scope)).toContain(doc.id)
    async function checkWrites(client, target, another) {
      const path = base => '/knowledge-bases/' + base.id + '/knowledge'
      const total = async base => (await api('GET', path(base))).total
      const before = await total(target)
      const otherBefore = another && await total(another)
      const invoke = (name, id) => client('tools/call', {
        name, arguments: name === 'add_document'
          ? { knowledge_base_id: id, title: unique('draft'), content: '潮汐记录', publish: false }
          : { knowledge_base_id: id },
      })
      for (const id of ['', '   ', unique('outside')]) {
        for (const name of ['add_document', 'list_documents']) {
          const result = await invoke(name, id)
          expect(result.isError, name).toBe(true)
          expect(JSON.stringify(result.content)).not.toContain(doc.id)
        }
      }
      expect(await total(target)).toBe(before)
      for (const id of [target.name, target.id]) {
        const result = await invoke('add_document', id)
        expect(result.isError, result.content[0].text).not.toBe(true)
        const created = JSON.parse(result.content[0].text)
        expect(created.knowledge_base_id).toBe(target.id)
        const list = await invoke('list_documents', id)
        expect(list.content[0].text).toContain(created.document.id)
      }
      expect(await total(target)).toBe(before + 2)
      if (another) expect(await total(another)).toBe(otherBefore)
    }
    await checkWrites(rpc, kb)
    const { data: other } = await api('POST', '/knowledge-bases', {
      name: unique('search'), embedding_model_id: kb.embedding_model_id,
    }, 201)
    const otherGrants = '/iam/knowledge-bases/' + other.id + '/role-grants'
    await api('PUT', otherGrants, { role_id: role.id, mode: 'inherit' })
    const mixed = (await api('POST', '/mcp-endpoints', {
      name: unique('mixed'), tools: [...tools, 'search_knowledge'],
      knowledge_base_ids: [kb.id, other.id], user_role_ids: [assignment.id],
    }, 201)).data
    try {
      const otherPermissions = '/knowledge-bases/' + other.id + '/permissions'
      const otherSettings = (await api('GET', otherPermissions)).data.settings
      await api('PUT', otherPermissions, { ...otherSettings, published: true })
      const client = connection(mixed)
      const first = await client('tools/call', { name: 'list_documents', arguments: scope })
      expect(first.content[0].text).toContain(doc.id)
      const { data: second } = await api('POST', '/knowledge-bases/' + other.id + '/knowledge/manual', {
        title: unique('第二站'), status: 'publish', content: '潮汐观测资料，北岸测量记录。',
      })
      for (const file of [doc, second]) {
        await expect.poll(async () => (await api('GET', '/knowledge/' + file.id)).data.parse_status, { timeout: 30000 }).toBe('completed')
      }
      const attempts = async () => (await api('GET', '/model-governance/usage')).data.recent
        .filter(row => row.model_id === kb.embedding_model_id)
      const before = new Set((await attempts()).map(row => row.id))
      const matches = await client('tools/call', {
        name: 'search_knowledge', arguments: { query: '潮汐', knowledge_base_ids: [kb.id, other.id] },
      })
      expect(matches.isError).toBeFalsy()
      const text = JSON.stringify(matches.content)
      expect(text).toContain('海水周期性涨落')
      expect(text).toContain('北岸测量记录')
      const added = (await attempts()).filter(row => !before.has(row.id))
      expect(added).toHaveLength(1)
      expect(added[0].status).not.toBe('pending')
      await checkWrites(client, other, kb)
      await api('PUT', '/knowledge/manual/' + doc.id, {
        title: '改版记录', status: 'publish', content: '新版观察材料。'.repeat(40),
      })
      await expect.poll(async () => (await api('GET', '/knowledge/' + doc.id)).data.parse_status, { timeout: 30000 }).toBe('completed')
      expect(await call('wiki_index', scope)).not.toContain(source.title)
      expect(await call('wiki_search', { query: source.title, knowledge_base_ids: [kb.id] })).not.toContain(source.slug)
      const stale = await rpc('tools/call', { name: 'wiki_read_page', arguments: { ...scope, slug: source.slug } })
      expect(JSON.stringify(stale)).not.toContain('沿岸站点')
      expect(JSON.parse(await call('retrieval_search', scoped)).wiki_pages).toHaveLength(0)
      await api('DELETE', otherGrants + '/' + role.id)
      const catalog = async () => (await client('tools/list', {})).tools.map(t => t.name).sort()
      expect(await catalog()).toContain('search_knowledge')
      await api('PUT', '/knowledge-bases/' + kb.id, {
        name: kb.name, config: { indexing_strategy: { wiki_enabled: true, vector_enabled: false, keyword_enabled: false } },
      })
      expect(await catalog()).toEqual(tools)
      await client('tools/call', { name: 'search_knowledge', arguments: { query: '潮汐' } }, -32602)
      expect(await call('list_documents', scope)).toContain(doc.id)
    } finally {
      await api('DELETE', '/mcp-endpoints/' + mixed.id)
      await api('DELETE', '/knowledge-bases/' + other.id, undefined, [200, 202])
    }
    await api('DELETE', grants + '/' + role.id)
    grant = null
    expect((await rpc('tools/list', {})).tools).toEqual([])
    // mcp-go rejects tools absent from the filtered catalog as invalid params.
    await rpc('tools/call', { name: 'wiki_index', arguments: scope }, -32602)
  } finally {
    if (endpoint) await api('DELETE', '/mcp-endpoints/' + endpoint.id)
    if (grant) await api('DELETE', grants + '/' + role.id)
    if (assignment) await api('DELETE', userRoles + '/' + assignment.id)
    await api('DELETE', '/iam/roles/' + role.id)
  }
})
