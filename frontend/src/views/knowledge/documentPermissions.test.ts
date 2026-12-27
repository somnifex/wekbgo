import assert from 'node:assert/strict'
import test from 'node:test'
import { documentPermissions } from './documentPermissions'

test('未加载、缺失或空授权都不能开启操作', () => {
  assert.deepEqual(documentPermissions(undefined), documentPermissions([]))
  assert.equal(documentPermissions([])?.menu, false)
})

test('独立的预览、下载、编辑、上传与删除权限', () => {
  const read = documentPermissions(['asset.preview', 'asset.download'])!
  assert.ok(read.download)
  assert.ok(read.menu)
  assert.equal(read.remove || read.edit || read.convert || read.move || read.upload, false)
  const edit = documentPermissions(['content.edit', 'asset.upload', 'asset.convert'])!
  assert.ok(edit.edit && edit.convert && edit.upload)
  assert.equal(edit.remove || edit.move || edit.cancel || edit.download, false)
  assert.equal(documentPermissions(['content.delete'])?.move, false)
  assert.equal(documentPermissions(['content.delete', 'asset.download', 'content.edit'])?.move, true)
})

test('下载与修改权限互相独立', () => {
  const p = documentPermissions(['asset.download'])
  assert.ok(p.download)
  assert.equal(p.upload || p.remove || p.edit, false)
})

test('仅有元数据授权可批量修改标签，不能移动、下载或查看进度', () => {
  const p = documentPermissions(['asset.metadata'])
  assert.ok(p.metadata && p.batch && p.menu)
  assert.equal(p.move || p.download || p.edit || p.task || p.remove, false)
})

test('预览、下载和进度各自独立', () => {
  const preview = documentPermissions(['asset.preview'])
  assert.ok(preview.preview && !preview.download && !preview.task)
  const download = documentPermissions(['asset.download'])
  assert.ok(!download.preview && download.download && !download.task)
  const progress = documentPermissions(['task.view'])
  assert.ok(!progress.preview && !progress.download && progress.task)
})

test('版本列表、正文对比与任务权限可以独立授予', () => {
  const viewer = documentPermissions(['asset.view'])
  assert.ok(viewer.view && !viewer.content && !viewer.edit)
  const operator = documentPermissions(['asset.view', 'task.view', 'task.cancel'])
  assert.ok(operator.view && operator.task && operator.cancel && !operator.edit)
  const editor = documentPermissions(['content.edit', 'content.delete'])
  assert.ok(!editor.content && !editor.view)
})
