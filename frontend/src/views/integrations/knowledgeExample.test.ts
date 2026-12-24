import assert from 'node:assert/strict'
import test from 'node:test'
import { buildKnowledgeExample } from './knowledgeExample'
import { SYSTEM_API_KEY_CAPABILITIES, APPLICATION_CAPABILITIES, PLATFORM_API_KEY_CAPABILITY_GROUPS } from '../../config/apiKeyCapabilities'

test('应用与平台能力不重叠', () => {
  const platform = PLATFORM_API_KEY_CAPABILITY_GROUPS.flatMap(group => group.capabilities.map(c => c.value))
  assert.deepEqual(new Set(platform), new Set(SYSTEM_API_KEY_CAPABILITIES))
  for (const cap of APPLICATION_CAPABILITIES) assert.ok(!platform.includes(cap.value))
})
test('只在代用户请求中发送签名凭据', () => {
  for (const signed of [false,true]) {
    const example = buildKnowledgeExample('https://example.com/api/v1', signed)
    assert.equal(example.includes('X-External-User-Token'), signed)
    assert.ok(example.includes('X-API-Key'))
    assert.ok(example.includes('$KB_ID'))
  }
})
