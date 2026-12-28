import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import test from 'node:test'
import { compileScript, parse } from '@vue/compiler-sfc'
import * as vue from 'vue'
import { fixture, flush } from '../test-utils/vueFixture.ts'
import * as filePreview from '../utils/filePreview.ts'

test('重复打开同一 DOCX 只渲染一次，关闭外部 HTML 嵌入且保留原件', async t => {
  const f = fixture(t)
  const { descriptor } = parse(readFileSync(new URL('./document-preview.vue', import.meta.url), 'utf8'))
  const script = compileScript(descriptor, { id: 'docx-preview' }).content
    .replace('__expose();', '')
    .replace('return __returned__', '__expose(__returned__); return __returned__')
  const renderAsync = t.mock.fn(async (_blob: Blob, _element: unknown, _style: unknown, _options: { renderAltChunks: boolean }) => {})
  const compiled = f.evaluate(script, {
    vue, 'vue-i18n': { useI18n: () => ({ t: (key: string) => key }) },
    '@/utils/filePreview': filePreview,
    '@/utils/sourceImage': { indexEmbeddedSourceImages: async () => {} },
    '@/composables/useTheme': { effectiveTheme: vue.ref('light') },
    'docx-preview': { renderAsync },
  }, () => ({}))
  const fileType = filePreview.getPreviewMimeType('docx')
  const sourceBlob = new Blob(['docx'], { type: fileType })
  const { vm } = f.mount(compiled.default, { active: true, fileName: '表格.docx', fileType, sourceBlob })
  vm.docxContainer = { innerHTML: '' }
  await flush()
  await vm.loadPreview()
  assert.equal(vm.error, '')
  assert.equal(renderAsync.mock.callCount(), 1)
  const [original, , , options] = renderAsync.mock.calls[0].arguments
  assert.equal(original, sourceBlob)
  assert.equal(options.renderAltChunks, false)
})
