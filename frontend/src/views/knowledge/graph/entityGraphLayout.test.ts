import assert from 'node:assert/strict'
import test from 'node:test'
import { layout, routeEdges, fit } from './entityGraphLayout.ts'

test('同名实体、多关系、反向边、自环和孤立节点', () => {
  const entities = ['a', 'b', 'c'].map(id => ({ id, name: '站点', knowledge_id: 'doc', attributes: [], source_chunk_ids: [] }))
  const relationships = ['ab', 'ab', 'ba', 'bb'].map(([a, b], i) => ({ id: String(i), source_id: a!, target_id: b!, type: String(i), source_chunk_ids: [] }))
  const points = layout({ knowledge_base_id: 'kb', entities, relationships, source_chunks: [], meta: { truncated: false, truncation_reasons: [] } }, 800, 500)
  assert.equal(points.length, 3)
  const edges = routeEdges(relationships, new Map(points.map(n => [n.id, n])))
  assert.equal(new Set(edges.map(e => e.path)).size, 4)
  assert.ok(edges.every(e => !/NaN|Infinity/.test(e.path)))
  assert.equal(edges[2]?.source_id, 'b')
  const v = fit(points, 800, 500)
  assert.ok(points.every(n => n.x * v.scale + v.x > 0 && n.y * v.scale + v.y > 0))
})
