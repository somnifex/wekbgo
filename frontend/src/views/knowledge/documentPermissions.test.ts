import assert from 'node:assert/strict'
import test from 'node:test'
import { documentPermissions } from './documentPermissions'

test('未加载、缺失或空授权都不能开启操作', () => {
  assert.deepEqual(documentPermissions(undefined, true), documentPermissions([], true))
  assert.equal(documentPermissions([], true)?.menu, false)
})

test('独立的预览、下载、编辑、上传与删除权限', () => {
  const read = documentPermissions(['asset.preview', 'asset.download'], true)!
  assert.equal(read.download, true)
  assert.equal(read.menu, true)
  assert.equal(read.remove || read.edit || read.convert || read.move || read.upload, false)
  const edit = documentPermissions(['content.edit', 'asset.upload', 'asset.convert'], true)!
  assert.ok(edit.edit && edit.convert && edit.upload)
  assert.equal(edit.remove || edit.move || edit.cancel || edit.download, false)
  assert.equal(documentPermissions(['content.delete'], true)?.move, false)
  assert.equal(documentPermissions(['content.delete', 'asset.download', 'content.edit'], true)?.move, true)
})

test('租户查看者仍受原始角色下限约束', () => {
  const viewer = documentPermissions(['asset.download', 'asset.upload', 'content.delete', 'task.view'], false)!
  assert.ok(viewer.task)
  assert.equal(viewer.upload || viewer.remove || viewer.download, false)
})
