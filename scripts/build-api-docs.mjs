import { readFileSync, writeFileSync } from 'node:fs'
import { createRequire } from 'node:module'
import { pathToFileURL } from 'node:url'

const root = new URL('../', import.meta.url)
const read = path => readFileSync(new URL(path, root), 'utf8').replaceAll('\r\n', '\n')
const spec = JSON.parse(read('docs/swagger.json'))
const groups = new Map()
const operations = []
const legacy = []

function credentials(path, op) {
  if (path === '/files/presigned') return '签名链接'
  if (path === '/auth/auto-setup') return '桌面端令牌'
  if (path === '/auth/refresh') return '刷新令牌'
  if (path === '/auth/oidc/callback') return 'OIDC 回调'
  if (!op.security?.length) return '无需登录'
  const key = op['x-api-key']
  if (!key) return '用户令牌'
  return '用户令牌或' + (key.scope === 'platform' ? '平台密钥' : '应用密钥')
}

for (const [path, verbs] of Object.entries(spec.paths)) {
  for (const [verb, op] of Object.entries(verbs)) {
    const group = op.tags[0]
    const method = verb.toUpperCase()
    const auth = credentials(path, op)
    const ability = op['x-api-key']?.allOf?.join(' 且 ') || op['x-api-key']?.anyOf?.join(' 或 ') || ''
    const row = ['`' + method + '`', '`' + path + '`', op.summary, auth, ability || '—']
    if (op.deprecated) {
      legacy.push('| ' + row.join(' | ') + ' |')
      continue
    }
    if (!groups.has(group)) groups.set(group, [])
    groups.get(group).push('| ' + row.join(' | ') + ' |')
    operations.push({ ...op, group, method, path, auth, ability })
  }
}

if (legacy.length) groups.set('已弃用的兼容接口', legacy)
const stats = groups.size + ' 组、' + operations.length + ' 个推荐操作、' + legacy.length + ' 个兼容操作'
const index = [
  '# REST 接口索引', '',
  '[API 手册](api.md) · [接入示例](integrations.md) · [Swagger JSON](swagger.json) · [Swagger YAML](swagger.yaml)', '',
  '共 ' + stats + '。以下路径均以 `' + spec.basePath + '` 开头。密钥能力仅约束 API Key，满足任一列出的能力后仍需通过[权限检查](api.md#选择凭据)。', '',
  [...groups].map(([name, rows], i) => '[' + name + '（' + rows.length + '）](#group-' + (i + 1) + ')').join(' · '), '',
]
let i = 0
for (const [name, rows] of groups) {
  index.push('<a id="group-' + (++i) + '"></a>', '', '## ' + name, '',
    '| 方法 | 路径 | 操作 | 凭据 | 密钥能力 |', '| --- | --- | --- | --- | --- |', ...rows, '')
}

const [flag, output] = process.argv.slice(2)
const target = 'docs/api-index.md'
if (!flag) {
  writeFileSync(new URL(target, root), index.join('\n'))
} else if (flag === '--check') {
  if (read(target) !== index.join('\n')) throw Error('请执行 node scripts/build-api-docs.mjs 更新接口索引')
} else if (flag === '--html' && output) {
  const resolve = createRequire(new URL('frontend/package.json', root)).resolve
  const { marked } = await import(pathToFileURL(resolve('marked')))
  // 合并仓库中的两份指南，移除单文件中无法访问的相对链接。
  function chapter(path, start) {
    const md = read(path)
    return marked.parse(md.slice(md.indexOf(start)).replace(/\[([^\]]+)\]\([^)]+\)/g, '$1'))
  }
  const data = { operations, definitions: spec.definitions, base: spec.basePath }
  const slots = {
    THEME: read('frontend/public/brand/theme.css'),
    VERSION: read('VERSION').trim(),
    GUIDE: chapter('docs/api.md', '## 选择凭据'),
    EXAMPLES: chapter('docs/integrations.md', '## 使用个人'),
    SPEC: JSON.stringify(data, (key, value) => key.startsWith('x-agent') ? undefined : value).replaceAll('<', '\\u003c'),
  }
  const html = read('scripts/api-reference.html').replace(/@@(\w+)@@/g, (_, key) => slots[key])
  writeFileSync(output, html)
} else {
  throw Error('用法 node scripts/build-api-docs.mjs [--check | --html 文件名]')
}
console.log(stats + '、' + Object.keys(spec.definitions).length + ' 个模型')
