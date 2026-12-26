import assert from 'node:assert/strict'
import test from 'node:test'
import { fitDrawerWidth, rectToCssPx, toCssPx } from './zoom.ts'

test('floating rectangles and drag distances use the same root zoom', () => {
  for (const zoom of [0.875, 1, 1.125]) {
    const box = rectToCssPx({ left: 80 * zoom, top: 40 * zoom, right: 200 * zoom, bottom: 120 * zoom, width: 120 * zoom, height: 80 * zoom }, zoom)
    assert.deepEqual(box, { left: 80, top: 40, right: 200, bottom: 120, width: 120, height: 80 })
    assert.equal(toCssPx(-40 * zoom, zoom), -40)
  }
})

test('drawer limits prioritise available width even below the minimum', () => {
  assert.equal(fitDrawerWidth(480, 400, 960, 0.9, 360), 324)
  assert.equal(fitDrawerWidth(280, 400, 960, 1, 1200), 400)
  assert.equal(fitDrawerWidth(1100, 400, 960, 1, 1200), 960)
})
