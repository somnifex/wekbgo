import assert from 'node:assert/strict'
import { test } from 'node:test'
import type { GalleryResolvedAttr } from '@/api/image-gallery'
import { readGalleryPolicy, setGallerySource, setGalleryUsage } from './galleryPolicy.ts'

test('gallery changes preserve independent overrides and restore inherited defaults', () => {
  const attr = { id: 'system:contain.text', usage: { in_filter: true, in_searchfield: false } } as GalleryResolvedAttr
  const start = readGalleryPolicy('')!
  const first = readGalleryPolicy(setGalleryUsage(start, attr, 'in_searchfield', true))!
  const disabled = readGalleryPolicy(setGallerySource(first, 'system', false))!
  assert.deepEqual(disabled, { sources: { system: false }, overrides: { [attr.id]: { in_searchfield: true } } })
  assert.deepEqual(readGalleryPolicy(setGallerySource(disabled, 'system', true)), first)
  assert.deepEqual(readGalleryPolicy(setGalleryUsage(first, attr, 'in_searchfield', false)), {})
  assert.deepEqual(start, {})
  assert.equal(readGalleryPolicy('{'), null)
  assert.equal(readGalleryPolicy('[]'), null)
})
