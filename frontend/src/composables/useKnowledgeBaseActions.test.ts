import assert from 'node:assert/strict'
import test from 'node:test'
import {
  canManageKb,
  isKbInitialized,
  splitSidebarKnowledgeBases,
} from './knowledgeBaseSidebarHelpers.ts'

test('splitSidebarKnowledgeBases separates pinned and regular items preserving order', () => {
  const input = [
    { id: '1', name: 'Pinned A', is_pinned: true },
    { id: '2', name: 'Pinned B', is_pinned: true },
    { id: '3', name: 'Regular A', is_pinned: false },
    { id: '4', name: 'Regular B' },
  ]
  const result = splitSidebarKnowledgeBases(input)
  assert.deepEqual(result.pinned.map((x) => x.id), ['1', '2'])
  assert.deepEqual(result.regular.map((x) => x.id), ['3', '4'])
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
