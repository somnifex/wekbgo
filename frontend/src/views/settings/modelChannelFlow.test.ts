import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { fileURLToPath } from 'node:url'
import { runInNewContext } from 'node:vm'
import test from 'node:test'
import { compileScript, parse } from '@vue/compiler-sfc'
import ts from 'typescript'
import * as vue from 'vue'
import type { ChannelBatchResult, ChannelModelInput, ModelChannel } from '@/api/modelChannel'

const filename = fileURLToPath(new URL('./ModelChannelSettings.vue', import.meta.url))
const { descriptor } = parse(readFileSync(filename, 'utf8'), { filename })
const script = compileScript(descriptor, { id: 'model-channel-flow' }).content
  .replace('__expose();', '')
  .replace('return __returned__', '__expose(__returned__); return __returned__')
const compiled = ts.transpileModule(script, {
  compilerOptions: { module: ts.ModuleKind.CommonJS, target: ts.ScriptTarget.ES2022 },
}).outputText

test('渠道批量添加混合类型，保留失败行并重试', async () => {
  const channel: ModelChannel = { id: 'shared', name: 'Shared', source: 'remote', provider: 'generic', status: 'active', model_count: 0 }
  const requests: Array<{ id: string; models: ChannelModelInput[] }> = []
  const provider = { modelTypes: ['chat', 'embedding'] }
  let refreshes = 0
  const modules: Record<string, unknown> = {
    vue,
    'vue-i18n': { useI18n: () => ({ t: (key: string) => key, locale: vue.ref('zh-CN') }) },
    'tdesign-vue-next': { MessagePlugin: { success() {} } },
    '@/stores/modelChannels': { useModelChannelsStore: () => ({ load: async () => {} }) },
    '@/stores/modelProviders': { useModelProvidersStore: () => ({
      ensureLoaded: async () => {}, providerById: () => provider, providersFor: () => [],
    }) },
    '@/stores/chatResources': { useChatResourcesStore: () => ({ ensureModels: async () => { refreshes++ } }) },
    '@/api/modelChannel': { addChannelModels: async (id: string, models: ChannelModelInput[]): Promise<ChannelBatchResult[]> => {
      requests.push({ id, models })
      return requests.length === 1 ? [{ index: 0 }, { index: 1, error: 'duplicate model' }] : [{ index: 0 }]
    } },
  }
  const exports: { default?: vue.Component } = {}
  runInNewContext(compiled, { exports, require: (name: string) => modules[name] ?? {} })
  const component = { ...exports.default, render: () => null }
  const renderer = vue.createRenderer({
    createElement: () => ({}), createText: () => ({}), createComment: () => ({}),
    insert() {}, remove() {}, setElementText() {}, setText() {}, patchProp() {},
    parentNode: () => null, nextSibling: () => null,
  })
  const app = renderer.createApp(component)
  const vm = app.mount({}) as unknown as {
    openBatch(channel: ModelChannel): Promise<void>
    appendRow(): void
    submitBatch(): Promise<void>
    batching: boolean
    rows: Array<ChannelModelInput & { dimension?: number; error?: string }>
  }
  try {
    await vm.openBatch(channel)
    assert.equal(vm.rows.length, 1)
    vm.rows[0].name = 'chat-model'
    vm.appendRow()
    Object.assign(vm.rows[1], { type: 'Embedding', name: 'embed-model', dimension: 768 })
    await vm.submitBatch()

    assert.equal(requests[0].id, 'shared')
    assert.deepEqual(Array.from(requests[0].models, model => model.type), ['KnowledgeQA', 'Embedding'])
    assert.equal(requests[0].models[1].parameters?.embedding_parameters?.dimension, 768)
    assert.equal(vm.rows.length, 1)
    assert.equal(vm.rows[0].name, 'embed-model')
    assert.equal(vm.rows[0].error, 'duplicate model')
    assert.equal(vm.batching, true)

    vm.rows[0].name = 'new-embed-model'
    await vm.submitBatch()
    assert.equal(requests[1].models.length, 1)
    assert.equal(requests[1].models[0].name, 'new-embed-model')
    assert.equal(vm.batching, false)
    assert.equal(refreshes, 2)
  } finally {
    app.unmount()
  }
})

function mountChannelSettings(opts: {
  providerMap?: Record<string, any>
  providersFor?: (type?: string) => any[]
  createModelChannel?: (input: any) => Promise<any>
  updateModelChannel?: (id: string, input: any) => Promise<any>
  addChannelModels?: (id: string, models: ChannelModelInput[]) => Promise<ChannelBatchResult[]>
} = {}) {
  const modules: Record<string, unknown> = {
    vue,
    'vue-i18n': { useI18n: () => ({ t: (key: string) => key, locale: vue.ref('zh-CN') }) },
    'tdesign-vue-next': { MessagePlugin: { success() {}, error() {} }, DialogPlugin: { confirm() { return { hide() {} } } } },
    '@/stores/modelChannels': { useModelChannelsStore: () => ({ channels: [], loading: false, load: async () => {} }) },
    '@/stores/modelProviders': {
      useModelProvidersStore: () => ({
        ensureLoaded: async () => {},
        providerById: (id: string) => opts.providerMap?.[id],
        providersFor: (type?: string) => opts.providersFor?.(type) ?? [],
        labelFor: (id: string) => opts.providerMap?.[id]?.label || id,
      }),
    },
    '@/stores/modelProvidersState': {
      extraFieldLabel: (f: any) => f.label || f.key,
      extraFieldOptionLabel: (o: any) => o.label || o.value,
      extraFieldPlaceholder: (f: any) => f.placeholder || '',
      pickLocalized: (_labels: any, _locale: string, fallback: string) => fallback,
    },
    '@/stores/chatResources': { useChatResourcesStore: () => ({ ensureModels: async () => {} }) },
    '@/api/modelChannel': {
      createModelChannel: opts.createModelChannel ?? (async () => ({})),
      updateModelChannel: opts.updateModelChannel ?? (async () => ({})),
      addChannelModels: opts.addChannelModels ?? (async () => []),
    },
  }
  const exports: { default?: vue.Component } = {}
  runInNewContext(compiled, { exports, require: (name: string) => modules[name] ?? {} })
  const component = { ...exports.default, render: () => null }
  const renderer = vue.createRenderer({
    createElement: () => ({}), createText: () => ({}), createComment: () => ({}),
    insert() {}, remove() {}, setElementText() {}, setText() {}, patchProp() {},
    parentNode: () => null, nextSibling: () => null,
  })
  const app = renderer.createApp(component)
  const vm = app.mount({}) as any
  return { vm, close: () => app.unmount() }
}

test('渠道编辑器展示 Ollama、过滤通用 apiKeyLabel、切换厂商重置凭据提示并校验必填扩展字段', async () => {
  let created = 0
  const { vm, close } = mountChannelSettings({
    providerMap: {
      lkeap: {
        value: 'lkeap', label: 'LKEAP',
        credentialLabels: [
          { model_types: ['rerank'], label: 'SecretId' },
          { label: 'API Key' },
        ],
        extraFields: [{ key: 'region', label: 'Region', type: 'string', required: true }],
      },
      openai: { value: 'openai', label: 'OpenAI', extraFields: [] },
    },
    createModelChannel: async () => { created++; return {} },
  })
  try {
    assert.equal(vm.providerDisplayName('ollama'), 'Ollama')
    vm.openEditor({
      id: 'ch-1', name: 'LKEAP', provider: 'lkeap', source: 'remote', status: 'active', model_count: 0,
      credentials: { api_key: { configured: true } }, header_names: ['X-A'],
    })
    assert.equal(vm.apiKeyLabel, 'API Key')
    assert.equal(vm.providerChanged, false)
    assert.equal(vm.credentialHint('api_key'), 'modelChannels.keepCredential')

    await vm.save()
    assert.equal(created, 0)
    assert.equal(vm.formError, 'modelChannels.fieldRequired')

    vm.draft.provider = 'openai'
    vm.onProviderChange()
    assert.equal(vm.providerChanged, true)
    assert.equal(vm.credentialHint('api_key'), 'modelChannels.keyMissing')
  } finally { close() }
})

test('批量添加校验签名 Rerank 混配、未知厂商目录兜底以及手动 Embedding 维度范围', async () => {
  let submitted = 0
  const { vm, close } = mountChannelSettings({
    providerMap: {
      lkeap: { value: 'lkeap', label: 'LKEAP', modelTypes: ['chat', 'rerank'] },
    },
    addChannelModels: async () => { submitted++; return [] },
  })
  try {
    await vm.openBatch({
      id: 'ch-sign', name: 'Signed', provider: 'lkeap', source: 'remote', status: 'active', model_count: 0,
      credentials: { app_secret: { configured: true } },
    })
    assert.deepEqual(Array.from(vm.typeOptions, (item: any) => item.value), ['Rerank'])

    await vm.openBatch({
      id: 'ch-lkeap', name: 'LKEAP', provider: 'lkeap', source: 'remote', status: 'active', model_count: 0,
    })
    vm.rows = [
      { key: 1, type: 'KnowledgeQA', name: 'deepseek-v3', display_name: '' },
      { key: 2, type: 'Rerank', name: 'bge-reranker', display_name: '' },
    ]
    await vm.submitBatch()
    assert.equal(submitted, 0)
    assert.equal(vm.formError, 'modelChannels.signedRerankMixError')

    await vm.openBatch({
      id: 'ch-unknown', name: 'Custom', provider: 'unknown-vendor', source: 'remote', status: 'active', model_count: 0,
    })
    assert.equal(vm.providerCatalogMissing, true)
    assert.ok(vm.typeOptions.length >= 5)
    vm.rows = [{ key: 3, type: 'Embedding', name: 'custom-embed', display_name: '', dimension: 64 }]
    await vm.submitBatch()
    assert.equal(submitted, 0)
    assert.equal(vm.formError, 'modelChannels.embeddingDimensionRequired')
  } finally { close() }
})
