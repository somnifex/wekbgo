import { once } from 'node:events'
import { createServer } from 'node:http'

// Keep MinerU layout failures separate from the lifecycle test that interrupts the first table embedding.
let pageFaults
const paused = new Set()
const indexed = new Map()
const rebuilds = new Map()
const associationProbes = new Map()
const wikiFormats = new Set()
const wikiThrottled = new Set()
const waiting = new Map()
const released = new Set()
const vector = (width, text, unit = false) => {
  const values = Array(width).fill(0)
  for (const ch of String(text)) values[ch.codePointAt(0) % width]++
  // The rebuild probe compares the same threshold across cosine and inner-product engines.
  if (!unit) return values
  const norm = Math.hypot(...values)
  return norm ? values.map(value => value / norm) : values
}
createServer(async (req, res) => {
  const reply = (status, data) => {
    res.writeHead(status, { 'content-type': 'application/json' })
    res.end(JSON.stringify(data))
  }
  const path = req.url
  const probeKey = path.match(/^\/wiki-probe-[a-z0-9-]+/)?.[0]
  if (probeKey && path.endsWith('/gate')) {
    if (req.method === 'DELETE') associationProbes.delete(probeKey)
    if (req.method === 'POST') associationProbes.set(probeKey, { paused: true, wiki: 0, document: 0, page: 0, question: 0 })
    const probe = associationProbes.get(probeKey)
    if (probe && req.method === 'PUT') probe.paused = false
    return reply(200, probe || {})
  }
  if (path === '/mineru/page-faults') {
    if (req.method === 'POST') pageFaults = { layouts: 0, tables: 0, budgets: [] }
    if (req.method === 'DELETE') pageFaults = undefined
    return reply(200, pageFaults || {})
  }
  if (path.startsWith('/rebuild-') && path.endsWith('/gate')) {
    const id = path.slice(0, -5)
    if (req.method === 'POST' || req.method === 'PUT') rebuilds.set(id, { failed: 0, reject: req.method === 'POST' })
    if (req.method === 'DELETE') rebuilds.delete(id)
    return reply(200, rebuilds.get(id) ?? {})
  }
  if (path === '/station.txt') {
    res.writeHead(200, { 'Content-Type': 'text/plain; charset=utf-8' })
    return res.end('沿海验潮站每小时记录一次潮位。'.repeat(10))
  }
  if (path.startsWith('/pause-') && path.endsWith('/gate')) {
    const key = path.replace('/gate', '')
    const pending = waiting.get(key)
    if (req.method === 'POST') {
      // A batch may send more requests after the first workers resume.
      released.add(key)
      setTimeout(() => released.delete(key), 90000).unref()
      pending?.forEach(release => release())
    }
    return reply(200, { waiting: Boolean(pending?.size) })
  }
  if (process.send && path === '/source.xml') {
    res.writeHead(200, { 'Content-Type': 'application/rss+xml' })
    return res.end('<rss version="2.0"><channel><title>Observatory</title><description>Tests</description><link>https://example.test</link></channel></rss>')
  }
  if (process.send && path === '/offline/list-engines') return reply(503, { error: 'private-error' })
  if (process.send && ['/initial/list-engines', '/new-reader/list-engines'].includes(path)) {
    return reply(200, { engines: [] })
  }
  if (!['Bearer fixture-a', 'Bearer fixture-b'].includes(req.headers.authorization)) return reply(401, {error:{message:'Invalid token'}})
  if (path.startsWith('/rotated/') && (req.headers.authorization !== 'Bearer fixture-b' || req.headers['x-fixture'] !== 'verified')) return reply(403, {})
  if (path === '/rank/models') return reply(404, {})
  if (path === '/denied/models') return reply(401, {})
  if (path.endsWith('/models')) return reply(200, { object:'list', data:[{id:'chat'}] })
  req.setEncoding('utf8')
  let raw = ''
  for await (const chunk of req) raw += chunk
  if (path === '/unavailable/audio/transcriptions') return reply(503, {error:{message:'unavailable'}})
  if (path.endsWith('/audio/transcriptions')) return reply(200, {text:'OK'})
  const body = JSON.parse(raw || '{}')
  const model = body.model || ''
  if (path === '/mineru/v1/chat/completions' || path === '/mineru-check/chat/completions') {
    const parts = body.messages?.[1]?.content
    const url = parts?.[0]?.image_url?.url || ''
    if (model !== 'MinerU-4.0' || body.temperature !== 0 || body.skip_special_tokens !== false ||
        parts?.[0]?.type !== 'image_url' || !url.startsWith('data:image/png;base64,') || parts?.[1]?.type !== 'text') {
      return reply(400, { error: 'unexpected MinerU request' })
    }
    const png = Buffer.from(url.split(',')[1], 'base64')
    const width = png.readUInt32BE(16)
    if (pageFaults && path.startsWith('/mineru/')) {
      if (parts[1].text.includes('Table Recognition')) pageFaults.tables++
      if (parts[1].text.includes('Layout Detection')) {
        pageFaults.budgets.push(body.max_tokens)
        const count = ++pageFaults.layouts
        if (count === 2 || count === 3) return reply(200, { choices: [{
          finish_reason: count === 2 ? 'length' : 'stop', message: { content: 'incomplete layout' },
        }] })
      }
    }
    const content = {
      '\nLayout Detection:': path.startsWith('/mineru-check/')
        ? '70 245 500 330text'
        : '<|box_start|>50 90 950 900<|box_end|><|ref_start|>table<|ref_end|>',
      '\nText Recognition:': 'Document 6729',
      '\nFormula Recognition:': 'x + 23 = 49',
      '\nImage Analysis:': 'FIG 8723',
      '\nTable Recognition:': width === 1036 ? '<fcel>A<fcel>B<fcel>C<nl><fcel>17<ecel><fcel>89<nl>' :
        (width >= 1800 ? '序号\t说明\n1\t北岸站事故调查' : '序号\t说明\n2\t南岸站安全整改'),
    }[parts[1].text]
    if (!content) return reply(400, { error: 'unexpected MinerU instruction' })
    return reply(200, { choices: [{ index: 0, message: { role: 'assistant', content }, finish_reason: 'stop' }],
      usage: { prompt_tokens: 90, completion_tokens: 25, total_tokens: 115 } })
  }
  const key = path.split('/v1/')[0]
  if (key.startsWith('/pause-') && !released.has(key) && (path.endsWith('/embeddings') || path.endsWith('/chat/completions'))) {
    const pending = waiting.get(key) ?? new Set()
    waiting.set(key, pending)
    await new Promise(resolve => {
      const release = () => {
        clearTimeout(timer)
        pending.delete(release)
        if (!pending.size) waiting.delete(key)
        resolve()
      }
      const timer = setTimeout(release, 90000)
      pending.add(release)
    })
  }
  if (model === 'graph-paths' && path.endsWith('/chat/completions')) {
    const pair = ['青松系统/白云服务','白云服务/东港数据','东港数据/海洋团队'].find(v => JSON.stringify(body.messages).includes(v))
    if (!pair) return reply(400, { error: 'missing graph fixture' })
    const [a,b] = pair.split('/')
    const content = JSON.stringify({ nodes: [{ id:'n1', name:a }, { id:'n2', name:b }], edges:[{source:'n1',target:'n2',type:'依赖'}] })
    return reply(200, { choices: [{message:{role:'assistant',content},finish_reason:'stop'}] })
  }
  if (model === 'graph-compatible' && path.endsWith('/chat/completions')) {
    const prompt = body.messages[0].content
    if (!['entity1', 'entity2', 'entity_attributes', '保留30%浓度'].every(key => prompt.includes(key)) ||
        prompt.includes('%s') || prompt.includes('{{relation_types}}')) return reply(400, { error: 'invalid graph instructions' })
    const content = JSON.stringify({ nodes: [{ id: 'n1', name: '松林站', properties: { 类型: '车站' } },
      { id: 'n2', name: '东港' }], edges: [{ source: 'n1', target: 'n2', type: '位于' }] })
    return reply(200, { choices: [{ message: { role: 'assistant', content }, finish_reason: 'stop' }] })
  }
  if (model === 'graph-restore' && path.endsWith('/chat/completions')) {
    // Deliberately malformed inner quotes in both a scalar and an array value.
    const content = `[{"entity":"松林站","entity_attributes":"第"6"站"},
      {"entity":"松林站","entity_attributes":["编号"600"","第\\"6\\"站"]},
      {"entity":"东港"},{"entity1":"松林站","relation":"位于","entity2":"东港"}]`
    return reply(200, { choices: [{ index: 0, message: { role: 'assistant', content }, finish_reason: 'stop' }] })
  }
  if (model === 'auto-tag' && path.endsWith('/chat/completions')) {
    const content = JSON.stringify({ matches: [{ index: 1 }] })
    return reply(200, { choices: [{ index: 0, message: { role: 'assistant', content }, finish_reason: 'stop' }] })
  }
  if (model === 'document-image' && path.endsWith('/chat/completions')) {
    const image = body.messages.flatMap(m => m.content).find(part => part.type === 'image_url')
    if (!image?.image_url?.url?.startsWith('data:image/')) return reply(400, { error: { message: 'image required' } })
    const message = { role: 'assistant', content: '潮位观测图记录了北岸测站的潮位变化。' }
    return reply(200, { choices: [{ index: 0, message, finish_reason: 'stop' }] })
  }
  if (model.startsWith('probe-image-') && path.endsWith('/chat/completions')) {
    const image = body.messages.flatMap(m => m.content).find(part => part.type === 'image_url')
    const png = Buffer.from(image?.image_url?.url?.split(',')[1] || '', 'base64')
    if (png.length < 24 || png.toString('hex', 0, 8) !== '89504e470d0a1a0a' ||
        png.readUInt32BE(16) !== 64 || png.readUInt32BE(20) !== 64 || model === 'probe-image-reject') {
      return reply(400, { error: { message: 'image required' } })
    }
    const mode = model.slice('probe-image-'.length)
    if (mode === 'timeout') return
    if (mode === 'slow') await new Promise(resolve => setTimeout(resolve, 45000))
    const message = { role: 'assistant', content: mode === 'blank' ? ' ' : 'red' }
    if (mode === 'reasoning') Object.assign(message, { content: '', reasoning_content: 'red' })
    const finish_reason = ['length', 'incomplete'].includes(mode) ? mode : 'stop'
    return reply(200, { choices: [{ index: 0, message, finish_reason }] })
  }
  if (model === 'timeout') return setTimeout(() => reply(504, {}), 35000)
  if (model === 'compat' && 'max_tokens' in body) return reply(400, {error:{message:'unsupported max_tokens'}})
  if (model === 'malformed') return reply(200, {})
  if (/^error-[0-9]{3}$/.test(model)) return reply(Number(model.slice(6)), {error:{message:'model not found',code:'model_not_found'}})
  if (process.send && path.startsWith('/restart-')) {
    if (path.endsWith('/chat/completions')) {
      return reply(200, { choices: [{ index: 0, message: { role: 'assistant', content: '恢复后的表格索引' }, finish_reason: 'stop' }] })
    }
    if (path.endsWith('/embeddings') && raw.includes('恢复后的表格索引') && !paused.has(path)) {
      paused.add(path)
      process.send(path)
      return
    }
  }
  if (path.startsWith('/table/') && path.endsWith('/chat/completions')) {
    const prompt = body.messages.at(-1).content
    const schema = prompt.includes('Columns (1): 水位记录') && prompt.includes('Total rows: 2')
    const sample = prompt.match(/Sample data \(first 10 rows\):\n.*\n/u)?.[0] || ''
    const valid = schema && !prompt.includes('末行标记') && (model === 'exact'
      ? [...sample].length === 24000 && sample.includes('边界行') && !sample.includes('\uFFFD')
      : !sample && !prompt.includes('边界行'))
    const content = valid ? '样本符合预期' : JSON.stringify({ model, schema, sampleLength: [...sample].length,
      hasRow: prompt.includes('边界行'), hasTail: prompt.includes('末行标记'), length: [...prompt].length })
    return reply(200, { choices: [{ index: 0, message: { role: 'assistant', content }, finish_reason: 'stop' }] })
  }
  if (path.startsWith('/interrupted/') && path.endsWith('/chat/completions')) {
    return reply(200, { choices: [{ index: 0, message: { role: 'assistant', content: '{"summary":"不应发布的摘要"}' },
      finish_reason: model === 'budget' ? 'length' : 'INCOMPLETE' }] })
  }
  if (process.send && path === '/conflict/v1/chat/completions') {
    const first = !paused.has(model)
    if (first) {
      paused.add(model)
      const release = once(process, 'message', { signal: AbortSignal.timeout(30000) })
      process.send(model)
      if ((await release.catch(() => []))[0] !== model) return reply(504, {})
    }
    const content = JSON.stringify(model === 'late-questions'
      ? { questions: ['旧版记录来自哪个站点？'] }
      : { summary: first ? '旧版摘要' : '重新解析后的摘要' })
    return reply(200, { choices: [{ index: 0, message: { role: 'assistant', content }, finish_reason: 'stop' }] })
  }
  if (path.startsWith('/document/') && path.endsWith('/chat/completions')) {
    const content = JSON.stringify(model === 'questions'
      ? { questions: ['潮汐在哪里记录？', '测量周期多长？', '记录哪些数据？', '超出数量的问题？'] }
      : { summary: '验潮站记录每日水位变化。' })
    return reply(200, { choices: [{ index: 0, message: { role: 'assistant', content }, finish_reason: 'stop' }] })
  }
  const probe = associationProbes.get(probeKey)
  if (probe && path.endsWith('/chat/completions')) {
    if (body.messages.some(m => m.role === 'system' && m.content.includes('"typical_question"'))) probe.document++
    else {
      probe.wiki++
      for (let i = 0; i < 900 && probe.paused && !res.destroyed; i++) await new Promise(resolve => setTimeout(resolve, 100))
    }
  }
  if (probe && path.endsWith('/embeddings')) {
    const inputs = [body.input].flat()
    if (inputs.includes('独立问题')) probe.question++
    else if (inputs.some(t => /观察记录以潮位|沿岸站点用于|潮位随时间变化/.test(t))) probe.page++
  }
  const limits = path.startsWith('/wiki-limit/')
  const zero = !!probe || limits || path.startsWith('/wiki-zero/')
  if ((zero || path.startsWith('/wiki-default/')) && path.endsWith('/chat/completions') &&
      body.messages.some(message => message.role === 'system' && message.content.includes('"typical_question"'))) {
    const content = JSON.stringify({ summary: '验潮站记录潮位变化。' })
    return reply(200, { choices: [{ index: 0, message: { role: 'assistant', content }, finish_reason: 'stop' }],
      usage: zero ? { total_tokens: 0 } : undefined })
  }
  if ((zero || path.startsWith('/wiki/')) && path.endsWith('/chat/completions')) {
    // The OpenAI adapter appends its schema to the last message only in JSON mode.
    const prompt = body.messages.at(-1).content
    if (zero && prompt.startsWith('Summarize this section')) {
      const content = prompt.includes('末行潮位为三米') ? '末段记录为三米' : '首段潮汐记录'
      return reply(200, { choices: [{ index: 0, message: { role: 'assistant', content }, finish_reason: 'stop' }],
        usage: { total_tokens: 0 } })
    }
    if (!zero && body.response_format) {
      const suffix = '\nUse this JSON schema: {"type":"json_object"}'
      if (!prompt.endsWith(suffix)) return reply(400, { error: { message: 'unexpected JSON schema' } })
      wikiFormats.add(prompt.slice(0, -suffix.length))
      return reply(400, { error: { message: 'response_format not supported' } })
    }
    if (!zero && wikiFormats.has(prompt) && !wikiThrottled.has(prompt)) {
      wikiThrottled.add(prompt)
      return reply(403, { error: { message: '调用频率（QPM）超限' } })
    }
    wikiThrottled.delete(prompt)
    if (limits && body.response_format) {
      const north = { name: '北港', slug: 'entity/north', description: '北港潮位观测' }
      const bay = { name: '海湾', slug: 'entity/bay', description: '海湾潮汐记录' }
      const content = JSON.stringify({ entities: [north, bay, north], concepts: [], citations: {},
        new_slugs: [{ type: 'concept', name: '潮差', slug: 'concept/range', description: '潮位差值' }], assignments: [] })
      return reply(200, { choices: [{ index: 0, message: { role: 'assistant', content }, finish_reason: 'stop' }],
        usage: { total_tokens: 0 } })
    }
    const content = (zero ? body.response_format : wikiFormats.delete(prompt))
      ? JSON.stringify({ entities: [], concepts: [], citations: {}, new_slugs: [], assignments: [] })
      : 'SUMMARY: 潮位由沿岸验潮站记录。\n\n## 观测记录\n\n' +
        (prompt.includes('末段记录为三米') ? '末段记录为三米。' : '潮位随时间变化。')
    return reply(200, { choices: [{ index: 0, message: { role: 'assistant', content }, finish_reason: 'stop' }],
      usage: zero ? { total_tokens: 0 } : { prompt_tokens: 9, completion_tokens: 6, total_tokens: 15 } })
  }
  if (path.endsWith('/chat/completions')) return reply(200, {choices:[{index:0,message:{role:'assistant',content:'OK'},finish_reason:'stop'}]})
  if (path.endsWith('/embeddings')) {
    const state = rebuilds.get(key)
    if (state?.reject && raw.includes('rebuild-source')) {
      state.failed++
      return reply(400, { error: { message: 'rebuild refused' } })
    }
    if (raw.includes('E2E_REJECT_VECTOR')) return reply(400, { error: { message: 'invalid embedding input' } })
    if (model === 'native' && 'dimensions' in body) return reply(400, {})
    const width = model === 'empty' ? 0 : model === 'fixed' ? 768 : body.dimensions || 768
    const items = Array.isArray(body.input) ? body.input : [body.input]
    if (path.startsWith('/reject-window-')) {
      const count = indexed.get(path) || 0
      if (count >= 200) {
        indexed.delete(path)
        return reply(400, { error: { message: 'second window rejected' } })
      }
      indexed.set(path, count + items.length)
    }
    return reply(200, { object: 'list', usage: zero ? { prompt_tokens: 0 } : undefined,
      data: items.map((s, index) => ({ index, object: 'embedding', embedding: vector(width, state && !state.reject && s.includes('rebuild-source') ? '新索引标记' : s, path.startsWith('/rebuild-')) })) })
  }
  if (path.endsWith('/multimodal-embedding')) return reply(200, {output:{embeddings:[{index:0,embedding:vector(1024,'test')}]}})
  if (path.endsWith('/rerank')) return reply(200, {
    usage: zero ? { input_tokens: 0 } : undefined,
    results: body.documents.map((_, index) => ({ index, relevance_score: 1 / (index + 1) })),
  })
  reply(404, {})
}).listen(Number(process.env.E2E_MOCK_PORT || 8080), process.env.E2E_MOCK_PORT ? '127.0.0.1' : undefined)
