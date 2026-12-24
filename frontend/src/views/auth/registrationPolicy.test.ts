import test from 'node:test'
import assert from 'node:assert/strict'
import { canRegister } from './registrationPolicy'

test('only explicit open registration enables the form', () => {
  assert.equal(canRegister('self_serve'), true)
  for (const mode of ['', 'closed', 'unknown']) assert.equal(canRegister(mode), false)
})
