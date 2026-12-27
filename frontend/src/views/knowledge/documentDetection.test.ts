import test from 'node:test'
import assert from 'node:assert/strict'
import { detectionFields, hasBlockComparison } from './documentDetection.ts'
import { buildKnowledgeBaseUpdate } from './knowledgeBaseUpdate.ts'

test('仅深度检测有有效匹配时开放分块对比', () => {
  for (const mode of ['off', 'quick', 'deep']) {
    for (const has_blocks of [undefined, false, true]) {
      assert.equal(hasBlockComparison({ mode, has_blocks }), mode === 'deep' && has_blocks === true)
    }
  }
})

test('上传批次按扩展名覆盖，继承时不发送阈值', () => {
  const options = { mode: 'deep' as const, threshold: 88, extensions: { pdf: 96, txt: null } }
  const pdf = detectionFields('folder/A.PDF', 'upload', options)
  assert.equal(pdf.detection_threshold, 96)
  const txt = detectionFields('B.txt', 'upload', options)
  assert.equal(txt.detection_threshold, 88)
  assert.notEqual(txt.upload_item_id, pdf.upload_item_id)
  assert.equal(txt.detection_batch_id, pdf.detection_batch_id)
  for (const input of [
    undefined,
    { ...options, mode: 'off' as const },
    { ...options, threshold: null, extensions: {} },
  ]) {
    const fields = detectionFields('C.pdf', 'upload', input)
    assert.equal('detection_threshold' in JSON.parse(JSON.stringify(fields)), false)
  }
})

test('知识库保留未提交值，支持恢复跟随，问答库不携带文档阈值', () => {
  for (const update_threshold of [undefined, null, 1, 80, 100]) {
    for (const type of ['faq', 'document'] as const) {
      const out = buildKnowledgeBaseUpdate({ name: 'docs', type, update_threshold })
      assert.deepEqual(
        JSON.parse(JSON.stringify(out.config)),
        type === 'faq' || update_threshold === undefined ? {} : { update_threshold },
      )
    }
  }
})
