import assert from 'node:assert/strict'
import test from 'node:test'
import { resolveGraphSource as resolve } from './graphSource.ts'
import { graphBase, wikiBase } from '../../../api/knowledge-base/paths.ts'

test('图谱开关、旧定位和偏好', () => {
  assert.equal(resolve(false, false, {}), undefined)
  assert.equal(resolve(false, true, { slug: 'x' }), 'entity')
  assert.equal(resolve(true, false, { graphSource: 'entity' }), 'wiki')
  assert.equal(resolve(true, true, {}), 'wiki')
  assert.equal(resolve(true, true, {}, 'entity'), 'entity')
  assert.equal(resolve(true, true, { slug: 'concept/tide' }, 'entity'), 'wiki')
  assert.equal(resolve(true, true, { graphSource: 'wiki' }, 'entity'), 'wiki')
  assert.equal(wikiBase('a b'), '/api/v1/knowledge-bases/a%20b/wiki')
  assert.equal(graphBase('a b'), '/api/v1/knowledge-bases/a%20b/graph')
})
