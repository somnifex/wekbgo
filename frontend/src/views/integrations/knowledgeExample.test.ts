import assert from 'node:assert/strict'
import { spawnSync } from 'node:child_process'
import test from 'node:test'
import { buildKnowledgeExample } from './knowledgeExample.ts'
import { DEFAULT_TENANT_API_KEY_CAPABILITIES, TENANT_API_KEY_CAPABILITY_GROUPS, TENANT_API_KEY_CAPABILITIES } from '../../config/apiKeyCapabilities.ts'

test('知识库示例适配三种身份模式，使用调用者提供的环境变量', () => {
  for (const mode of ['tenant', 'direct_header', 'signed_token'] as const) {
    const script = buildKnowledgeExample('https://kb.example/api/v1', mode)
    assert.equal(script.match(/X-API-Key: \$WEKBGO_API_KEY/g)?.length, 5)
    assert.equal(script.includes('X-External-User-Token'), mode === 'signed_token')
    assert.equal(script.includes('X-External-User-ID'), mode === 'direct_header')
    for (const path of ['/knowledge-bases"', '/knowledge-search', '/knowledge/file', '/faq/entries', '/wiki/pages']) assert.ok(script.includes(path), path)
    assert.ok(script.includes('knowledge_base_ids'))
    assert.ok(script.includes('\n'))
    assert.ok(!script.includes('\\n'))
    assert.doesNotMatch(script, /agent-chat|sessions/)
  }
})

test('API Key 默认仅检索，授权列表与界面一致并保留 MCP 端点管理', () => {
  assert.deepEqual([...DEFAULT_TENANT_API_KEY_CAPABILITIES], ['retrieve'])
  assert.ok(TENANT_API_KEY_CAPABILITIES.includes('manage_channels'))
  assert.deepEqual(TENANT_API_KEY_CAPABILITY_GROUPS.flatMap(g => g.capabilities.map(c => c.value)).sort(), [...TENANT_API_KEY_CAPABILITIES].sort())
})

test('示例可以在 Bash 中执行且保留 URL、身份标头和 JSON 请求体', { skip: process.platform === 'win32' }, () => {
  const bases = [
    'https://kb.example/api/v1',
    "https://kb.example/a'b/$literal/`printf altered`/$(printf altered)/api/v1",
  ]
  for (const base of bases) {
    for (const mode of ['tenant', 'direct_header', 'signed_token'] as const) {
      const result = spawnSync('bash', ['--noprofile', '--norc', '-c', [
        'set -eu',
        // 用 Bash 函数捕获参数，验证复制出的命令时不发送网络请求。
        String.raw`curl() { printf '%s\0' "$@"; printf '\0'; }`,
        buildKnowledgeExample(base, mode),
      ].join('\n')], {
        encoding: 'utf8',
        env: {
          PATH: process.env.PATH,
          BASH_ENV: '/dev/null',
          WEKBGO_API_KEY: 'example api key',
          EXTERNAL_USER_ID: 'external user',
          EXTERNAL_USER_TOKEN: 'example.signed.token',
          KB_ID: 'document-kb',
          FAQ_ID: 'faq-kb',
          WIKI_ID: 'wiki-kb',
          FILE: '/tmp/document with spaces.pdf',
        },
      })
      assert.ifError(result.error)
      assert.equal(result.status, 0, result.stderr)
      const calls = result.stdout.split('\0\0').filter(Boolean).map(call => call.split('\0'))
      assert.equal(calls.length, 5)
      const paths = [
        '/knowledge-bases',
        '/knowledge-search',
        '/knowledge-bases/faq-kb/faq/entries',
        '/knowledgebase/wiki-kb/wiki/pages',
        '/knowledge-bases/document-kb/knowledge/file',
      ]
      for (const [index, args] of calls.entries()) {
        assert.ok(args.includes(base + paths[index]), args.join(' '))
        assert.ok(args.includes('X-API-Key: example api key'))
        assert.equal(args.includes('X-External-User-ID: external user'), mode === 'direct_header')
        assert.equal(args.includes('X-External-User-Token: example.signed.token'), mode === 'signed_token')
      }
      const search = calls[1]!
      assert.deepEqual(JSON.parse(search[search.indexOf('-d') + 1]!), {
        query: 'example', knowledge_base_ids: ['document-kb'],
      })
      const upload = calls[4]!
      assert.equal(upload[upload.indexOf('-F') + 1], 'file=@/tmp/document with spaces.pdf')
    }
  }
})
