<template>
  <div class="channel-settings">
    <header class="section-header">
      <div><h2>{{ t('modelChannels.title') }}</h2><p>{{ t('modelChannels.description') }}</p></div>
      <t-button @click="openEditor()">{{ t('modelChannels.create') }}</t-button>
    </header>
    <t-alert v-if="loadError" theme="error" :message="loadError" />
    <t-loading :loading="store.loading">
      <p v-if="!store.channels.length && !loadError">{{ t('modelChannels.empty') }}</p>
      <article v-for="ch in store.channels" :key="ch.id" class="channel-card">
        <div>
          <h3>{{ ch.name }} <t-tag v-if="ch.status === 'disabled'" theme="warning" size="small">{{ t('modelChannels.disabled') }}</t-tag></h3>
          <p>{{ providerDisplayName(ch.provider) }} · {{ t('modelChannels.count', { count: ch.model_count }) }}</p>
          <p v-if="ch.base_url">{{ ch.base_url }}</p>
        </div>
        <div class="actions">
          <t-button variant="outline" @click="openModels(ch)">{{ t('modelChannels.models') }}</t-button>
          <t-button variant="outline" :disabled="ch.status === 'disabled'" @click="openBatch(ch)">{{ t('modelChannels.batch') }}</t-button>
          <t-button variant="text" @click="openEditor(ch)">{{ t('common.edit') }}</t-button>
          <t-button v-if="!ch.is_builtin" variant="text" theme="danger" :disabled="ch.model_count > 0" @click="confirmDelete(ch)">{{ t('common.delete') }}</t-button>
        </div>
      </article>
    </t-loading>

    <SettingDrawer v-model:visible="editing" :title="t(draftId ? 'modelChannels.edit' : 'modelChannels.create')"
      :close-on-overlay-click="!busy" :close-on-esc-keydown="!busy"
      :confirm-loading="busy" :cancel-disabled="busy" :confirm-disabled="!draft.name.trim() || !draft.provider" @confirm="save">
      <section class="setting-drawer__section fields" :inert="busy || undefined">
        <label>{{ t('modelChannels.name') }}<t-input v-model="draft.name" maxlength="255" /></label>
        <label>{{ t('model.editor.providerLabel') }}
          <t-select v-model="draft.provider" filterable @change="onProviderChange">
            <t-option value="ollama" label="Ollama" />
            <t-option v-for="p in providerOptions" :key="p.value" :value="p.value" :label="providers.labelFor(p.value)" />
          </t-select>
        </label>
        <label>{{ t('modelChannels.status') }}
          <t-select v-model="draft.status">
            <t-option value="active" :label="t('modelChannels.active')" />
            <t-option value="disabled" :label="t('modelChannels.disabled')" />
          </t-select>
        </label>
        <template v-if="draft.provider !== 'ollama'">
          <t-alert v-if="isSignedRerankProvider" theme="info" :message="t('modelChannels.signedRerankHint')" />
          <label>{{ t('model.editor.baseUrlLabel') }}<t-input v-model="draft.base_url" :placeholder="defaultURL" /></label>
          <label>{{ apiKeyLabel }}<t-input v-model="draft.api_key" type="password" autocomplete="new-password" :placeholder="credentialHint('api_key')" /></label>
          <t-checkbox v-if="!providerChanged && savedChannel?.credentials?.api_key?.configured" v-model="clearKey" :disabled="!!draft.api_key">{{ t('modelChannels.clearKey') }}</t-checkbox>
          <template v-if="secretField || (!providerChanged && savedChannel?.credentials?.app_secret?.configured)">
            <label>{{ secretField ? extraFieldLabel(secretField, locale) : 'App Secret' }}
              <t-input v-model="draft.app_secret" type="password" autocomplete="new-password" :placeholder="credentialHint('app_secret')" />
            </label>
            <t-checkbox v-if="!providerChanged && savedChannel?.credentials?.app_secret?.configured" v-model="clearSecret" :disabled="!!draft.app_secret">{{ t('modelChannels.clearSecret') }}</t-checkbox>
          </template>
          <label v-for="field in channelFields" :key="field.key" :class="{ required: field.required }">
            <span>{{ extraFieldLabel(field, locale) }}<span v-if="field.required" class="required-mark"> *</span></span>
            <t-switch v-if="field.type === 'boolean'"
              :model-value="extra[field.key] === 'true'"
              @change="(value: boolean) => { extra[field.key] = value ? 'true' : 'false' }" />
            <t-select v-else-if="field.options?.length" v-model="extra[field.key]" clearable>
              <t-option v-for="opt in field.options" :key="opt.value" :value="opt.value" :label="extraFieldOptionLabel(opt, locale)" />
            </t-select>
            <t-input-number v-else-if="field.type === 'number'"
              :model-value="extra[field.key] ? Number(extra[field.key]) : undefined"
              :placeholder="extraFieldPlaceholder(field, locale) || field.default"
              @change="(value: number | undefined) => { extra[field.key] = value == null ? '' : String(value) }" />
            <t-input v-else v-model="extra[field.key]" :placeholder="extraFieldPlaceholder(field, locale) || field.default" />
          </label>
          <div class="fields">
            <strong>{{ t('model.editor.customHeadersLabel') }}</strong>
            <p v-if="!providerChanged && savedChannel?.header_names?.length">{{ savedChannel.header_names.join(', ') }}</p>
            <t-checkbox v-if="!providerChanged && savedChannel?.header_names?.length" v-model="replaceHeaders">{{ t('modelChannels.replaceHeaders') }}</t-checkbox>
            <template v-if="replaceHeaders || providerChanged || !savedChannel?.header_names?.length">
              <div v-for="(header, i) in headers" :key="i" class="actions">
                <t-input v-model="header.name" :placeholder="t('model.editor.customHeadersKeyPlaceholder')" />
                <t-input v-model="header.value" type="password" :placeholder="t('model.editor.customHeadersValuePlaceholder')" />
                <t-button variant="text" @click="headers.splice(i, 1)">{{ t('common.delete') }}</t-button>
              </div>
              <t-button variant="outline" @click="headers.push({ name: '', value: '' })">{{ t('model.editor.customHeadersAdd') }}</t-button>
            </template>
          </div>
        </template>
        <t-alert v-if="formError" theme="error" :message="formError" />
      </section>
      <template v-if="savedChannel" #footer-left>
        <t-button variant="outline" :loading="testing" :disabled="busy" @click="test(savedChannel)">{{ t('modelChannels.testSaved') }}</t-button>
      </template>
    </SettingDrawer>

    <SettingDrawer v-model:visible="batching" :title="t('modelChannels.batch')" :description="selected?.name"
      :close-on-overlay-click="!busy" :close-on-esc-keydown="!busy"
      :confirm-loading="busy" :cancel-disabled="busy" :confirm-disabled="!rows.length || rows.some(row => !row.name.trim())" @confirm="submitBatch">
      <section class="setting-drawer__section fields" :inert="busy || undefined">
        <t-alert v-if="providerCatalogMissing" theme="warning" :message="t('modelChannels.providerCatalogMissing')" />
        <t-alert v-if="selectedIsSignedRerankProvider" theme="info" :message="t('modelChannels.signedRerankHint')" />
        <label v-if="catalogOptions.length">{{ t('modelChannels.catalog') }}
          <t-select :model-value="[]" filterable multiple :options="catalogOptions" @change="appendCatalog($event)" />
        </label>
        <p>{{ t('modelChannels.batchHint') }}</p>
        <div v-for="(row, i) in rows" :key="row.key" class="batch-row fields">
          <div class="actions">
            <t-select v-model="row.type" :options="typeOptions" />
            <t-input v-model="row.name" :placeholder="t('model.modelName')" />
            <t-button variant="text" @click="rows.splice(i, 1)">{{ t('common.delete') }}</t-button>
          </div>
          <t-input v-model="row.display_name" :placeholder="t('model.editor.displayNameLabel')" />
          <t-input-number v-if="row.type === 'Embedding'" v-model="row.dimension" :min="128" :max="4096" :placeholder="t('model.editor.dimensionLabel')" />
          <t-alert v-if="row.error" theme="error" :message="row.error" />
        </div>
        <t-button variant="outline" :disabled="rows.length >= 200 || !typeOptions.length" @click="appendRow()">{{ t('modelChannels.addRow') }}</t-button>
        <t-alert v-if="formError" theme="error" :message="formError" />
      </section>
    </SettingDrawer>

    <SettingDrawer v-model:visible="showModels" :title="t('modelChannels.models')" :description="selected?.name" hide-footer>
      <section class="setting-drawer__section fields">
        <t-alert v-if="modelsError" theme="error" :message="modelsError" />
        <t-loading :loading="modelsLoading">
          <p v-if="!members.length && !modelsError && !modelsLoading">{{ t('modelChannels.noModels') }}</p>
          <ul><li v-for="m in members" :key="m.id">{{ m.display_name || m.name }} · {{ typeLabel(m.type) }}</li></ul>
        </t-loading>
        <t-button variant="outline" @click="manageModels">{{ t('settings.modelManagement') }}</t-button>
      </section>
    </SettingDrawer>
  </div>
</template>

<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { DialogPlugin, MessagePlugin } from 'tdesign-vue-next'
import SettingDrawer from '@/components/settings/SettingDrawer.vue'
import { useModelChannelsStore } from '@/stores/modelChannels'
import { useModelProvidersStore } from '@/stores/modelProviders'
import { extraFieldLabel, extraFieldOptionLabel, extraFieldPlaceholder, pickLocalized } from '@/stores/modelProvidersState'
import { useChatResourcesStore } from '@/stores/chatResources'
import type { ModelConfig } from '@/api/model'
import { addChannelModels, createModelChannel, deleteModelChannel, listChannelModels, testModelChannel, updateModelChannel,
  type ChannelModelInput, type ModelChannel, type ModelChannelInput } from '@/api/modelChannel'

const { t, locale } = useI18n()
const store = useModelChannelsStore()
const providers = useModelProvidersStore()
const chatResources = useChatResourcesStore()
const loadError = ref('')
const formError = ref('')
const busy = ref(false)
const testing = ref(false)
const editing = ref(false)
const batching = ref(false)
const showModels = ref(false)
const selected = ref<ModelChannel>()
const savedChannel = ref<ModelChannel>()
const draftId = computed(() => savedChannel.value?.id)
const emptyDraft = (): ModelChannelInput => ({ name: '', provider: 'generic', source: 'remote', base_url: '', status: 'active', api_key: '', app_secret: '' })
const draft = ref(emptyDraft())
const extra = ref<Record<string, string>>({})
const headers = ref<{ name: string; value: string }[]>([])
const replaceHeaders = ref(false)
const clearKey = ref(false)
const clearSecret = ref(false)
const members = ref<ModelConfig[]>([])
const modelsLoading = ref(false)
const modelsError = ref('')
const providerOptions = computed(() => providers.providersFor().filter(p => p.value !== 'ollama'))
const vendor = computed(() => providers.providerById(draft.value.provider))
const providerDisplayName = (provider: string) => (provider === 'ollama' ? 'Ollama' : providers.labelFor(provider))
const providerChanged = computed(() => Boolean(savedChannel.value && draft.value.provider !== savedChannel.value.provider))
const isSignedRerankProvider = computed(() => draft.value.provider === 'lkeap' || draft.value.provider === 'volcengine')
const defaultURL = computed(() => Object.values(vendor.value?.defaultUrls ?? {})[0] || '')
const secretField = computed(() => vendor.value?.extraFields?.find(f => f.secret || f.type === 'password'))
const channelFields = computed(() => vendor.value?.extraFields?.filter(f => !f.secret && f.type !== 'password' && !modelOnlyFields.has(f.key)) || [])
const apiKeyLabel = computed(() => {
  const label = vendor.value?.credentialLabels?.find(item => !item.model_types?.length)
  return label ? pickLocalized(label.labels, locale.value, label.label) : t('model.editor.apiKeyOptional')
})
const modelOnlyFields = new Set(['score_scale', 'truncate_prompt_tokens', 'instruction'])
const credentialHint = (key: string) => t(!providerChanged.value && savedChannel.value?.credentials?.[key]?.configured ? 'modelChannels.keepCredential' : 'modelChannels.keyMissing')
function errorMessage(error: unknown) {
  if (error && typeof error === 'object' && 'message' in error && typeof error.message === 'string' && error.message) {
    return error.message
  }
  return t('modelChannels.failed')
}

async function refresh(models = false) {
  loadError.value = ''
  try { await store.load(true) } catch (error) { loadError.value = errorMessage(error) }
  if (models) void chatResources.ensureModels(true).catch(() => {})
}
onMounted(() => { void refresh(); void providers.ensureLoaded() })

function openEditor(ch?: ModelChannel) {
  savedChannel.value = ch
  draft.value = ch ? { ...emptyDraft(), name: ch.name, provider: ch.provider, status: ch.status, base_url: ch.base_url || '' } : emptyDraft()
  extra.value = { ...ch?.extra_config }
  headers.value = []
  replaceHeaders.value = false
  clearKey.value = clearSecret.value = false
  formError.value = ''
  editing.value = true
}
function onProviderChange() {
  draft.value.base_url = draft.value.api_key = draft.value.app_secret = ''
  extra.value = {}
  headers.value = []
  replaceHeaders.value = false
  clearKey.value = clearSecret.value = false
}
async function save() {
  if (busy.value) return
  busy.value = true
  formError.value = ''
  try {
    const local = draft.value.provider === 'ollama'
    if (!local) {
      for (const field of channelFields.value) {
        if (field.required && !String(extra.value[field.key] ?? '').trim()) {
          throw new Error(t('modelChannels.fieldRequired', { field: extraFieldLabel(field, locale.value) }))
        }
      }
    }
    const input: ModelChannelInput = {
      ...draft.value, name: draft.value.name.trim(), source: local ? 'local' : 'remote',
      base_url: local ? '' : draft.value.base_url?.trim(),
      extra_config: local ? {} : Object.fromEntries(Object.entries(extra.value).filter(([, value]) => value?.trim())),
      api_key: local ? '' : draft.value.api_key?.trim() || (clearKey.value ? '' : undefined),
      app_secret: local ? '' : draft.value.app_secret?.trim() || (clearSecret.value ? '' : undefined),
    }
    if (local || replaceHeaders.value || headers.value.length) {
      if (headers.value.some(h => !h.name.trim() || !h.value.trim())) throw new Error(t('modelChannels.headerRequired'))
      input.custom_headers = local ? {} : Object.fromEntries(headers.value.map(h => [h.name.trim(), h.value.trim()]))
    }
    if (draftId.value) await updateModelChannel(draftId.value, input)
    else await createModelChannel(input)
    editing.value = false
    draft.value = emptyDraft()
    headers.value = []
    await refresh(true)
  } catch (error) { formError.value = errorMessage(error) } finally { busy.value = false }
}
async function test(ch: ModelChannel) {
  testing.value = true
  formError.value = ''
  try { await testModelChannel(ch.id); MessagePlugin.success(t('model.editor.connectionSuccess')) }
  catch (error) { formError.value = errorMessage(error) }
  finally { testing.value = false }
}
function confirmDelete(ch: ModelChannel) {
  const dialog = DialogPlugin.confirm({
    header: t('common.delete'), body: t('modelChannels.confirmDelete', { name: ch.name }),
    onConfirm: async () => {
      dialog.hide()
      try { await deleteModelChannel(ch.id); await refresh() }
      catch (error) { MessagePlugin.error(errorMessage(error)) }
    },
  })
}

const types = { KnowledgeQA: 'chat', Embedding: 'embedding', Rerank: 'rerank', VLLM: 'vllm', ASR: 'asr' } as const
const typeLabel = (type: ModelConfig['type']) => t('modelSettings.typeShort.' + types[type])
const selectedIsSignedRerankProvider = computed(() => Boolean(selected.value && (selected.value.provider === 'lkeap' || selected.value.provider === 'volcengine')))
const selectedSignedRerankOnly = computed(() => Boolean(selectedIsSignedRerankProvider.value && selected.value?.credentials?.app_secret?.configured))
const providerCatalogMissing = computed(() => Boolean(selected.value && selected.value.source !== 'local' && !providers.providerById(selected.value.provider)))
const typeOptions = computed(() => {
  if (!selected.value) return []
  if (selectedSignedRerankOnly.value) {
    return [{ value: 'Rerank' as ModelConfig['type'], label: typeLabel('Rerank') }]
  }
  const supported = selected.value.source === 'local' ? ['KnowledgeQA', 'Embedding', 'VLLM']
    : providers.providerById(selected.value.provider)?.modelTypes ?? (Object.keys(types) as ModelConfig['type'][])
  return (Object.keys(types) as ModelConfig['type'][]).filter(type => supported.includes(type) || supported.includes(types[type]))
    .map(type => ({ value: type, label: typeLabel(type) }))
})
const catalog = computed(() => typeOptions.value.flatMap(({ value: type }) => {
  const vendor = providers.providersFor(types[type]).find(p => p.value === selected.value?.provider)
  return (vendor?.models || []).map(m => ({ type, name: m.id, dimension: m.dimension }))
}))
const catalogOptions = computed(() => catalog.value.flatMap((m, index) => rows.value.some(r => r.name === m.name && r.type === m.type)
  ? [] : [{ value: index, label: m.name + ' · ' + typeLabel(m.type) }]))
interface BatchRow extends ChannelModelInput { key: number; dimension?: number; error?: string }
let rowKey = 0
const rows = ref<BatchRow[]>([])
function appendRow() {
  const type = typeOptions.value[0]?.value
  if (type) rows.value.push({ key: ++rowKey, name: '', type, display_name: '' })
}
function appendCatalog(values: unknown) {
  if (!Array.isArray(values)) return
  for (const index of values) {
    const item = catalog.value[Number(index)]
    if (item && rows.value.length < 200 && !rows.value.some(r => r.name === item.name && r.type === item.type)) rows.value.push({ ...item, key: ++rowKey })
  }
}
async function openBatch(ch: ModelChannel) {
  selected.value = ch
  rows.value = []
  formError.value = ''
  batching.value = true
  await Promise.all(Object.values(types).map(type => providers.ensureLoaded(type)))
  if (batching.value && selected.value?.id === ch.id && !rows.value.length && !catalogOptions.value.length) appendRow()
}
async function submitBatch() {
  if (!selected.value || busy.value) return
  if (selectedIsSignedRerankProvider.value) {
    const hasRerank = rows.value.some(row => row.type === 'Rerank')
    const hasNonRerank = rows.value.some(row => row.type !== 'Rerank')
    if ((hasRerank && hasNonRerank) || (selectedSignedRerankOnly.value && hasNonRerank)) {
      formError.value = t('modelChannels.signedRerankMixError')
      return
    }
  }
  for (const row of rows.value) {
    if (row.type === 'Embedding') {
      const name = row.name.trim()
      const catalogDim = catalog.value.find(item => item.type === 'Embedding' && item.name === name)?.dimension
      if (!catalogDim) {
        const dim = Number(row.dimension)
        if (!Number.isInteger(dim) || dim < 128 || dim > 4096) {
          formError.value = t('modelChannels.embeddingDimensionRequired', { name })
          return
        }
      }
    }
  }
  busy.value = true
  formError.value = ''
  try {
    const results = await addChannelModels(selected.value.id, rows.value.map(row => ({
      name: row.name.trim(), type: row.type, display_name: row.display_name?.trim(),
      parameters: row.type === 'Embedding' && row.dimension ? { embedding_parameters: { dimension: row.dimension } } : undefined,
    })))
    const failed = new Map(results.filter(result => result.error).map(result => [result.index, result.error]))
    const count = results.length - failed.size
    rows.value = rows.value.flatMap((row, index) => failed.has(index) ? [{ ...row, error: failed.get(index) }] : [])
    if (count) { MessagePlugin.success(t('modelChannels.added', { count })); await refresh(true) }
    if (!rows.value.length) batching.value = false
  } catch (error) { formError.value = errorMessage(error) } finally { busy.value = false }
}
let modelRequest = 0
async function openModels(ch: ModelChannel) {
  const request = ++modelRequest
  selected.value = ch
  showModels.value = true
  members.value = []
  modelsError.value = ''
  modelsLoading.value = true
  try {
    const result = await listChannelModels(ch.id)
    if (request === modelRequest) members.value = result.models
  } catch (error) {
    if (request === modelRequest) modelsError.value = errorMessage(error)
  } finally { if (request === modelRequest) modelsLoading.value = false }
}
function manageModels() {
  showModels.value = false
  window.dispatchEvent(new CustomEvent('settings-nav', { detail: { section: 'models' } }))
}
</script>

<style scoped lang="less">
@import (reference) '@/components/css/settings-section.less';
.section-header { .settings-section-header(); display: flex; justify-content: space-between; align-items: start; gap: 16px; }
.channel-card { display: flex; flex-wrap: wrap; justify-content: space-between; gap: 16px; padding: 16px; margin-block: 12px; border: 1px solid var(--td-component-border); border-radius: 8px; }
.channel-card h3, .channel-card p { margin: 0 0 6px; overflow-wrap: anywhere; }
.actions { display: flex; flex-wrap: wrap; align-items: center; gap: 8px; }
.fields { display: grid; gap: 14px; }
.fields label { display: grid; gap: 6px; }
.required-mark { color: var(--td-error-color); }
.batch-row { padding: 12px; border: 1px solid var(--td-component-border); border-radius: 6px; }
.batch-row .t-select { width: 130px; }
.batch-row .actions .t-input__wrap { flex: 1; min-width: 120px; }
</style>
