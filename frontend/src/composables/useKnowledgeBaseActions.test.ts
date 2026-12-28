import assert from 'node:assert/strict'
import test from 'node:test'
import {
  canManageKb,
  isKbInitialized,
  splitSidebarKnowledgeBases,
} from './knowledgeBaseSidebarHelpers.ts'

test('侧栏只显示可见收藏，按收藏顺序去重并保持普通库顺序', () => {
  const input = ['1', '2', '3', '4'].map(id => ({ id }))
  const entries = ['3', 'deleted', '1', '3'].map(id => ({ type: 'kb', id }))
  const result = splitSidebarKnowledgeBases(input, [...entries, { type: 'agent', id: '2' }])
  assert.deepEqual(result.favorites.map(kb => kb.id), ['3', '1'])
  assert.deepEqual(result.regular.map(kb => kb.id), ['2', '4'])
  assert.deepEqual(splitSidebarKnowledgeBases(input, []).regular, input)
  assert.deepEqual(splitSidebarKnowledgeBases(input, input.map(kb => ({ ...kb, type: 'kb' }))).regular, [])
})

test('isKbInitialized checks summary model and embedding requirement', () => {
  assert.equal(isKbInitialized({ id: '1', name: 'No summary' }), false)
  assert.equal(
    isKbInitialized({ id: '2', name: 'Missing embedding', summary_model_id: 'm1' }),
    false,
  )
  assert.equal(
    isKbInitialized({
      id: '3',
      name: 'Ready default',
      summary_model_id: 'm1',
      embedding_model_id: 'e1',
    }),
    true,
  )
  assert.equal(
    isKbInitialized({
      id: '4',
      name: 'Wiki only no embedding',
      summary_model_id: 'm1',
      indexing_strategy: { vector_enabled: false, keyword_enabled: false, wiki_enabled: true },
    }),
    true,
  )
})

test('canManageKb checks kb.configure action', () => {
  assert.equal(canManageKb({ id: '1', name: 'A', allowed_actions: ['kb.read'] }), false)
  assert.equal(canManageKb({ id: '3', name: 'C', allowed_actions: ['kb.key.manage'] }), false)
  assert.equal(canManageKb({ id: '2', name: 'B', allowed_actions: ['kb.configure'] }), true)
})
