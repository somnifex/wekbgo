import assert from 'node:assert/strict'
import test from 'node:test'
import { createI18n } from 'vue-i18n'
import zhCN from '../../i18n/locales/zh-CN.ts'
import { runtimeResourceLabel } from './runtimeResourceLabel.ts'

const { t, te } = createI18n({ legacy: false, locale: 'zh-CN', messages: { 'zh-CN': zhCN } }).global
const label = (model_id: string, name = '') => runtimeResourceLabel({ model_id, name }, t, te)

test('解析服务使用引擎名称，兼容带端点摘要和不带摘要的限流标识', () => {
  for (const [id, displayName] of [
    ['mineru_compatible', 'MinerU Compatible'],
    ['mineru', 'MinerU'],
    ['mineru_cloud', 'MinerU Cloud'],
    ['paddleocr_vl', 'PaddleOCR-VL'],
    ['paddleocr_vl_cloud', 'PaddleOCR-VL Cloud'],
    ['custom_parser', 'custom parser'],
  ]) {
    const expected = { displayName, detail: '解析引擎' }
    assert.deepEqual(label('docparse:' + id), expected)
    assert.deepEqual(label('docparse:' + id + ':' + 'a'.repeat(64)), expected)
  }
})

test('模型保留名称和 ID，未命名的模型沿用原有说明', () => {
  assert.deepEqual(label('model-1', 'MinerU-4.0'), { displayName: 'MinerU-4.0', detail: 'model-1' })
  assert.deepEqual(label('other:mineru'), {
    displayName: 'other:mineru', detail: t('system.globalSettings.runtime.models.backgroundOnly'),
  })
})
