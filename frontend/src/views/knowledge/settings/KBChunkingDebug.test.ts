import assert from 'node:assert/strict'
import test, { type TestContext } from 'node:test'
import { reactive } from 'vue'
import { fixture } from '../../../test-utils/vueFixture.ts'
import type { PreviewChunkingRequest, PreviewChunkingResponse } from '../../../types/chunker.ts'

const output: PreviewChunkingResponse = {
  selected_tier: 'heading', tier_chain: ['heading'], rejected: [],
  profile: {
    total_chars: 12, total_lines: 2, avg_line_len: 6, std_line_len: 0,
    md_heading_counts: { '1': 1 }, md_heading_total: 1, numbered_section_count: 0,
    all_caps_short_line_count: 0, blank_paragraph_breaks: 0, form_feed_count: 0,
    visual_sep_count: 0, german_chapter_count: 0, english_chapter_count: 0,
    chinese_chapter_count: 0, repeated_footer_count: 0, has_tables: false,
    has_code: false, code_ratio: 0, detected_langs: ['en'],
  },
  chunks: [{ seq: 0, start: 0, end: 12, size_chars: 12, size_tokens_approx: 3, content: '# Title\nText' }],
  stats: { count: 1, avg_chars: 12, min_chars: 12, max_chars: 12, stddev_chars: 0 },
}

function mount(t: TestContext, previewChunking: (input: PreviewChunkingRequest) => Promise<unknown>) {
  const config = reactive({
    chunkSize: 512, chunkOverlap: 50, separators: ['\n\n'], enableParentChild: false,
    parentChunkSize: 1024, childChunkSize: 256, strategy: 'auto', tokenLimit: 256,
    languages: ['en'],
  })
  const errors = t.mock.fn()
  const { vm } = fixture(t).component(new URL('./KBChunkingDebug.vue', import.meta.url), {
    'vue-i18n': { useI18n: () => ({ t: (key: string) => key }) },
    'tdesign-vue-next': { MessagePlugin: { error: errors } },
    'tdesign-icons-vue-next': {},
    '@/api/chunker': { previewChunking },
    './chunkingSamples': { CHUNKING_SAMPLES: [{ id: 'preset', text: 'Preset text' }], DEFAULT_SAMPLE_ID: 'preset' },
  }, { config })
  return { vm, config, errors }
}

test('分块预览提交当时的文本和参数，编辑草稿不影响请求', async t => {
  let complete!: (value: unknown) => void
  const previewChunking = t.mock.fn((_input: PreviewChunkingRequest) => new Promise(resolve => { complete = resolve }))
  const { vm, config } = mount(t, previewChunking)
  vm.sample = '# Title\nText'
  const pending = vm.runPreview()
  assert.equal(vm.result, null)

  // The form remains editable while the request is pending and after it finishes.
  vm.sample = 'Unpreviewed draft'
  config.chunkSize = 2048
  config.separators.push('.')
  config.languages.push('zh')
  const submitted = previewChunking.mock.calls[0].arguments[0]
  assert.equal(submitted.text, '# Title\nText')
  assert.equal(submitted.chunking_config.chunk_size, 512)
  assert.deepEqual(Array.from(submitted.chunking_config.separators), ['\n\n'])
  assert.deepEqual(Array.from(submitted.chunking_config.languages!), ['en'])

  complete({ success: true, data: output })
  await pending
  assert.equal(vm.result.chunks[0].content, output.chunks[0].content)
  assert.equal(vm.assistantPreviewSelection, undefined)
})

test('重新预览、请求失败或切换样例时清除旧结果', async t => {
  let complete!: (value: unknown) => void
  let fail!: (reason: Error) => void
  const { vm, errors } = mount(t, () => new Promise((resolve, reject) => { complete = resolve; fail = reject }))
  t.mock.method(console, 'error', () => {})
  vm.sample = 'First document'
  let pending = vm.runPreview()
  complete({ success: true, data: output })
  await pending
  assert.ok(vm.result)

  pending = vm.runPreview()
  assert.equal(vm.result, null)
  fail(new Error('Preview unavailable'))
  await pending
  assert.equal(vm.result, null)
  assert.equal(vm.error, 'Preview unavailable')
  assert.equal(errors.mock.callCount(), 1)

  pending = vm.runPreview()
  complete({ success: true, data: output })
  await pending
  vm.loadSample('preset')
  assert.equal(vm.sample, 'Preset text')
  assert.equal(vm.result, null)
})

test('大型预览保留返回的全部分块', async t => {
  const chunks = Array.from({ length: 10 }, (_, seq) => ({
    seq, start: seq * 2000, end: (seq + 1) * 2000, size_chars: 2000, size_tokens_approx: 500,
    content: `Chunk ${seq} content ` + '文'.repeat(2000),
  }))
  const { vm } = mount(t, async () => ({ success: true, data: { ...output, chunks } }))
  vm.sample = 'Original text ' + '原'.repeat(10000)
  await vm.runPreview()
  assert.equal(vm.result.chunks.length, 10)
  assert.equal(vm.result.chunks[9].content, chunks[9].content)
  assert.equal(vm.assistantPreviewSelection, undefined)
})
