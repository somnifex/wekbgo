import { test } from 'node:test'
import assert from 'node:assert/strict'
import { documentDiff } from './documentDiff'

test('对比保留两侧独立行号，增删后的相同行重新对齐', () => {
  const rows = documentDiff('甲\n乙\n丙\n丁', '甲\n新\n丁\n戊')
  assert.deepEqual(
    rows.map((r) => [r.left?.number, r.right?.number, r.changed]),
    [
      [1, 1, false],
      [2, 2, true],
      [3, undefined, true],
      [4, 3, false],
      [undefined, 4, true],
    ],
  )
  assert.equal(rows[3].left?.text, '丁')
  assert.equal(rows[3].right?.text, '丁')
})

test('空文档和跨页长文档不补造正文', () => {
  assert.deepEqual(documentDiff('', ''), [])
  const rows = documentDiff('', '行\n'.repeat(1600) + '尾行')
  assert.equal(rows.length, 1601)
  assert.equal(rows[300].right?.number, 301)
  assert.equal(rows[1600].left, undefined)
  assert.equal(rows[1600].right?.text, '尾行')
})
