import { createServer } from 'node:http'

const vector = (width, text) => {
  const values = Array(width).fill(0)
  for (const ch of String(text)) values[ch.codePointAt(0) % width]++
  return values
}
createServer(async (req, res) => {
  const reply = (status, data) => {
    res.writeHead(status, { 'content-type': 'application/json' })
    res.end(JSON.stringify(data))
  }
  const path = req.url
  if (!['Bearer fixture-a', 'Bearer fixture-b'].includes(req.headers.authorization)) return reply(401, {error:{message:'Invalid token'}})
  if (path.startsWith('/rotated/') && (req.headers.authorization !== 'Bearer fixture-b' || req.headers['x-fixture'] !== 'verified')) return reply(403, {})
  if (path === '/rank/models') return reply(404, {})
  if (path === '/denied/models') return reply(401, {})
  if (path.endsWith('/models')) return reply(200, { object:'list', data:[{id:'chat'}] })
  let raw = ''
  for await (const chunk of req) raw += chunk
  if (path === '/unavailable/audio/transcriptions') return reply(503, {error:{message:'unavailable'}})
  if (path.endsWith('/audio/transcriptions')) return reply(200, {text:'OK'})
  const body = JSON.parse(raw || '{}')
  const model = body.model || ''
  if (model === 'timeout') return setTimeout(() => reply(504, {}), 35000)
  if (model === 'compat' && 'max_tokens' in body) return reply(400, {error:{message:'unsupported max_tokens'}})
  if (model === 'malformed') return reply(200, {})
  if (/^error-[0-9]{3}$/.test(model)) return reply(Number(model.slice(6)), {error:{message:'model not found',code:'model_not_found'}})
  if (path.endsWith('/chat/completions')) return reply(200, {choices:[{index:0,message:{role:'assistant',content:'OK'},finish_reason:'stop'}]})
  if (path.endsWith('/embeddings')) {
    if (model === 'native' && 'dimensions' in body) return reply(400, {})
    const width = model === 'empty' ? 0 : model === 'fixed' ? 768 : body.dimensions || 768
    const items = Array.isArray(body.input) ? body.input : [body.input]
    return reply(200, {object:'list', data:items.map((s,index)=>({index,object:'embedding',embedding:vector(width,s)}))})
  }
  if (path.endsWith('/multimodal-embedding')) return reply(200, {output:{embeddings:[{index:0,embedding:vector(1024,'test')}]}})
  if (path.endsWith('/rerank')) return reply(200, {results:body.documents.map((_,index)=>({index,relevance_score:1/(index+1)}))})
  reply(404, {})
}).listen(8080)
