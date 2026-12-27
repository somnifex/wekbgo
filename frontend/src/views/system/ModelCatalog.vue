<template>
  <div class="model-catalog">
    <header class="section-header">
      <div class="section-header__top">
        <div class="section-header__main">
          <div class="section-header__titlewrap">
            <h2>{{ t('modelCatalog.title') }}</h2>
          </div>
        </div>
        <div class="section-header__actions">
          <t-button theme="primary" variant="text" class="header-action" :disabled="!state" @click="openAdd">
            <template #icon><AppIcon name="add" /></template>
            {{ t('modelCatalog.add') }}
          </t-button>
          <t-button v-if="allRows.length" class="header-action" variant="text" @click="fileInput?.click()">
            <template #icon><AppIcon name="upload" /></template>
            {{ t('modelCatalog.import') }}
          </t-button>
          <t-dropdown :options="moreOptions" placement="bottom-right" attach="body" trigger="click" :disabled="!state"
            @click="onMore">
            <t-button variant="text" class="header-action header-action--muted" :disabled="!state">
              {{ t('modelCatalog.more') }}
              <template #suffix><AppIcon name="chevron-down" /></template>
            </t-button>
          </t-dropdown>
          <input ref="fileInput" type="file" accept=".json,application/json" hidden @change="importOverlay" />
        </div>
      </div>
    </header>
    <t-alert v-if="state?.deployment_error" theme="warning" class="catalog-alert"
      :message="t('modelCatalog.deploymentError', { error: state.deployment_error })" />
    <t-alert v-if="state?.sync_error" theme="warning" class="catalog-alert"
      :message="t('modelCatalog.syncError', { error: state.sync_error })" />
    <div v-if="loadError && !state" class="catalog-state">
      <t-alert theme="error" :message="loadError">
        <template #operation>
          <t-button size="small" @click="load">{{ t('common.retry') }}</t-button>
        </template>
      </t-alert>
    </div>
    <div v-else-if="!state" class="catalog-state catalog-state--loading">
      <t-loading size="small" />
    </div>
    <div v-else-if="!allRows.length" class="catalog-empty">
      <div class="catalog-empty__meta">
        <span>{{ t('modelCatalog.summary', { count: 0, version: state.version }) }}</span>
        <button type="button" class="catalog-refresh" :disabled="loading" :aria-label="t('common.refresh')" @click="load">
          <AppIcon :name="loading ? 'loading' : 'refresh'" />
        </button>
      </div>
      <AppIcon name="layers" size="36px" />
      <h3>{{ t('modelCatalog.emptyCatalog') }}</h3>
      <div class="catalog-empty__actions">
        <t-button variant="outline" :loading="downloading" @click="downloadTemplate">
          <template #icon><AppIcon name="download" /></template>{{ t('modelCatalog.template') }}
        </t-button>
        <t-button theme="primary" @click="fileInput?.click()">
          <template #icon><AppIcon name="upload" /></template>{{ t('modelCatalog.import') }}
        </t-button>
      </div>
    </div>
    <template v-else>
      <div class="catalog-toolbar">
        <t-input v-model="search" clearable class="catalog-toolbar__search" :placeholder="t('modelCatalog.search')">
          <template #prefix-icon><AppIcon name="search" /></template>
        </t-input>
        <t-select v-model="providerFilter" clearable filterable class="catalog-toolbar__select"
          :placeholder="t('modelCatalog.allProviders')" :options="providerOptions" />
        <t-select v-model="typeFilter" clearable class="catalog-toolbar__select catalog-toolbar__select--type"
          :placeholder="t('modelCatalog.allTypes')" :options="typeOptions" />
        <div class="catalog-toolbar__meta">
          <span>{{ t('modelCatalog.summary', { count: filteredRows.length, version: state.version }) }}</span>
          <button type="button" class="catalog-refresh" :disabled="loading" :title="t('common.refresh')"
            :aria-label="t('common.refresh')" @click="load">
            <AppIcon :name="loading ? 'loading' : 'refresh'" :class="{ 'catalog-refresh--spin': loading }" />
          </button>
        </div>
      </div>
      <div class="data-table-shell catalog-table-shell"
        :class="{ 'catalog-table-shell--single-page': filteredRows.length <= PAGE_SIZE }">
        <t-table row-key="key" :data="pageRows" :columns="columns" :pagination="pagination" disable-data-page
          size="medium" hover
          :row-class-name="rowClassName" @row-click="({ row }: { row: CatalogRow }) => openEdit(row)"
          @page-change="(info: { current: number }) => { page = info.current }">
          <template #model="{ row }">
            <div class="catalog-model">
              <div class="catalog-model__id">
                <code>{{ row.model.id }}</code>
                <t-tag v-if="row.model.deprecated" size="small" variant="light">{{ t('modelCatalog.hidden') }}</t-tag>
              </div>
              <span class="catalog-model__name">
                {{ providerLabel(row.provider) }}<template v-if="row.model.name && row.model.name !== row.model.id"> · {{ row.model.name }}</template>
              </span>
            </div>
          </template>
          <template #type="{ row }">
            <span class="catalog-cell-text">{{ typeLabel(row.model.type) }}</span>
          </template>
          <template #tokens="{ row }">
            <span class="catalog-num"
              :title="`${row.model.context_window?.toLocaleString() || '—'} / ${row.model.max_output_tokens?.toLocaleString() || '—'}`">
              {{ formatTokens(row.model.context_window) || '—' }}<span class="catalog-muted"> / </span>{{ formatTokens(row.model.max_output_tokens) || '—' }}
            </span>
          </template>
          <template #capabilities="{ row }">
            <div class="catalog-caps">
              <span v-for="cap in capabilities(row.model)" :key="cap" class="catalog-cap">
                {{ t(`modelCatalog.capability.${cap}`) }}
              </span>
              <span v-if="capabilities(row.model).length === 0" class="catalog-muted">—</span>
            </div>
          </template>
          <template #actions="{ row }">
            <t-button variant="text" theme="primary" size="small" @click.stop="openEdit(row)">
              {{ t('modelCatalog.edit') }}
            </t-button>
          </template>
          <template #empty>
            <t-empty :description="t('modelCatalog.empty')" />
          </template>
        </t-table>
      </div>
    </template>

    <!-- 编辑单个模型：保存即发布 -->
    <SettingDrawer :visible="editVisible" :title="selected?.model.id || ''"
      :description="selected ? t('modelCatalog.editDescription', { provider: providerLabel(selected.provider), type: typeLabel(selected.model.type) }) : ''"
      icon="layers" width="560px" storage-key="setting-drawer:width:model-catalog-edit"
      :confirm-text="t('modelCatalog.save')" :confirm-loading="saving"
      :confirm-disabled="!editDirty" @update:visible="editVisible = $event" @confirm="saveEdit">
      <template v-if="selected">
        <section class="setting-drawer__section">
          <h4 class="setting-drawer__section-title">{{ t('modelCatalog.fieldsSection') }}</h4>
          <p v-if="/^https?:/.test(String(selected.model.source))" class="drawer-hint">
            <a :href="String(selected.model.source)" target="_blank" rel="noopener noreferrer"
              class="drawer-link">{{ t('modelCatalog.sourceLink') }}<AppIcon name="jump" /></a>
          </p>
          <div v-for="field in editFields" :key="field.key" class="drawer-row"
            :class="{ 'drawer-row--stacked': field.kind === 'levels' }">
            <div class="drawer-row__info">
              <div class="drawer-row__label">
                {{ field.label }}
              </div>
            </div>
            <div class="drawer-row__control">
              <template v-if="field.kind === 'levels'">
                <p v-if="!form.reasoning" class="drawer-row__status">{{ t('modelCatalog.levelsNeedReasoning') }}</p>
                <p v-else-if="!levelsAvailable" class="drawer-row__status">{{ t('modelCatalog.levelsUnsupported') }}</p>
                <template v-else>
                  <t-checkbox-group v-model="form.thinking_levels" :options="levelOptions" class="drawer-levels" />
                </template>
              </template>
              <FieldControl v-else :kind="field.kind" :model-value="form[field.key]"
                :placeholder="t('modelCatalog.notSet')" @update:model-value="form[field.key] = $event" />
            </div>
          </div>
        </section>
      </template>
      <template #footer-left>
        <t-popconfirm v-if="selected"
          :content="t('modelCatalog.removeConfirm')"
          :confirm-btn="{ content: t('common.delete'), theme: 'danger' }"
          :cancel-btn="{ content: t('common.cancel') }" placement="top-left" @confirm="deleteSelected">
          <t-button variant="text" theme="danger" :disabled="saving">
            {{ t('modelCatalog.remove') }}
          </t-button>
        </t-popconfirm>
      </template>
    </SettingDrawer>

    <!-- 添加目录模型 -->
    <SettingDrawer :visible="addVisible" :title="t('modelCatalog.add')"
      icon="add" width="520px" storage-key="setting-drawer:width:model-catalog-add" :close-on-overlay-click="false"
      :confirm-text="t('modelCatalog.save')" :confirm-loading="saving" @update:visible="addVisible = $event"
      @confirm="saveAdd">
      <section class="setting-drawer__section">
        <div class="drawer-field">
          <label>{{ t('modelCatalog.columns.provider') }}</label>
          <t-select v-model="addForm.provider" filterable :options="providerOptions" />
        </div>
        <div class="drawer-field">
          <label>{{ t('modelCatalog.columns.type') }}</label>
          <t-select v-model="addForm.type" :options="addTypeOptions" />
        </div>
        <div class="drawer-field">
          <label>{{ t('modelCatalog.modelId') }}</label>
          <t-input v-model="addForm.id" :placeholder="t('modelCatalog.modelIdPlaceholder')" />
        </div>
      </section>
      <section class="setting-drawer__section">
        <h4 class="setting-drawer__section-title">{{ t('modelCatalog.fieldsSection') }}</h4>
        <div v-for="field in addFields" :key="field.key" class="drawer-row">
          <div class="drawer-row__info">
            <div class="drawer-row__label">{{ field.label }}</div>
          </div>
          <div class="drawer-row__control">
            <FieldControl :kind="field.kind" :model-value="addForm[field.key]" :placeholder="t('modelCatalog.optional')"
              @update:model-value="addForm[field.key] = $event" />
          </div>
        </div>
      </section>
    </SettingDrawer>

    <!-- 高级：直接编辑模型目录（models.json 格式） -->
    <SettingDrawer :visible="jsonVisible" :title="t('modelCatalog.jsonEditor')"
      icon="code" width="720px" :max-width="1200" maximizable
      storage-key="setting-drawer:width:model-catalog-json" :close-on-overlay-click="false"
      :confirm-text="jsonPreview ? t('modelCatalog.jsonPublish', { count: jsonChanges.length }) : t('modelCatalog.jsonCheck')"
      :confirm-loading="saving" :confirm-disabled="!!jsonPreview && jsonChanges.length === 0"
      @update:visible="jsonVisible = $event" @confirm="confirmJson">
      <section class="setting-drawer__section">
        <t-textarea v-model="draft" class="json-editor" :autosize="{ minRows: 8, maxRows: jsonPreview ? 8 : 24 }" spellcheck="false"
          :status="jsonError ? 'error' : 'default'" :tips="jsonError" />
      </section>
      <section v-if="jsonPreview" class="setting-drawer__section catalog-preview">
        <t-alert v-if="jsonChanges.length" theme="warning" :message="t('modelCatalog.replaceConfirm')" />
        <h4 class="setting-drawer__section-title">
          {{ t('modelCatalog.changesTitle') }}
          <span class="catalog-muted">{{ jsonChanges.length }}</span>
        </h4>
        <p v-if="jsonChanges.length === 0" class="drawer-hint">{{ t('modelCatalog.jsonUnchanged') }}</p>
        <template v-else>
          <div class="change-counts" role="status">
            <span v-for="kind in changeKinds" :key="kind">
              {{ t('modelCatalog.change.' + kind) }} {{ jsonChanges.filter(change => change.kind === kind).length }}
            </span>
          </div>
          <ul class="change-list">
            <li v-for="change in jsonChanges" :key="change.key" class="change-list__item">
              <t-tag size="small" variant="light" :theme="changeTheme(change.kind)">
                {{ t(`modelCatalog.change.${change.kind}`) }}
              </t-tag>
              <span class="change-list__target">
                <span class="catalog-muted">{{ providerLabel(change.provider) }}</span>
                <code v-if="change.kind !== 'provider'">{{ change.target }}</code>
              </span>
              <span v-if="change.fields.length" class="change-list__fields">
                {{ [...new Set(change.fields.map(fieldLabel))].join('、') }}
              </span>
            </li>
          </ul>
        </template>
      </section>
      <template #footer-left>
        <t-button variant="text" :disabled="saving" @click="fileInput?.click()">{{ t('modelCatalog.import') }}</t-button>
        <t-button variant="text" :disabled="saving" @click="draft = emptyOverlay">{{ t('modelCatalog.jsonClear') }}</t-button>
      </template>
    </SettingDrawer>

    <!-- 版本历史：恢复即发布 -->
    <SettingDrawer :visible="historyVisible" :title="t('modelCatalog.history')"
      icon="history" width="560px"
      storage-key="setting-drawer:width:model-catalog-history" hide-footer @update:visible="historyVisible = $event">
      <section v-if="state" class="setting-drawer__section">
        <div class="history-row">
          <div class="history-row__main">
            <span class="history-row__version">{{ t('modelCatalog.historyVersion', { version: state.version }) }}</span>
            <t-tag size="small" theme="success" variant="light">{{ t('modelCatalog.historyCurrent') }}</t-tag>
            <span class="history-row__meta">{{ catalogSummary(state.overlay) }}</span>
          </div>
        </div>
        <div v-for="revision in state.history" :key="revision.version" class="history-row">
          <div class="history-row__main">
            <span class="history-row__version">{{ t('modelCatalog.historyVersion', { version: revision.version }) }}</span>
            <span class="history-row__meta">{{ catalogSummary(revision.overlay) }}</span>
          </div>
          <div class="history-row__side">
            <span class="history-row__meta">{{ revision.updated_by || '—' }} · {{ formatDate(revision.updated_at) }}</span>
            <t-popconfirm :content="t('modelCatalog.historyRestoreConfirm', { version: revision.version })"
              :confirm-btn="{ content: t('modelCatalog.historyRestore'), theme: 'primary' }"
              :cancel-btn="{ content: t('common.cancel') }" placement="bottom-right"
              @confirm="restoreRevision(revision.overlay)">
              <t-button variant="text" theme="primary" size="small" :disabled="saving">
                {{ t('modelCatalog.historyRestore') }}
              </t-button>
            </t-popconfirm>
          </div>
        </div>
        <p v-if="state.history.length === 0" class="drawer-hint">{{ t('modelCatalog.historyEmpty') }}</p>
      </section>
    </SettingDrawer>
  </div>
</template>

<script setup lang="ts">
import { computed, onMounted, reactive, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { MessagePlugin, type TableProps } from 'tdesign-vue-next'
import SettingDrawer from '@/components/settings/SettingDrawer.vue'
import { levelLabelKey } from '@/utils/reasoningEffort'
import FieldControl from './ModelCatalogFieldControl.vue'
import { downloadModelCatalogTemplate, getModelCatalog, previewModelCatalog, publishModelCatalog, type CatalogModel, type CatalogOverlay, type CatalogPreview, type CatalogState } from '@/api/system/modelCatalog'
import { useModelProvidersStore } from '@/stores/modelProviders'
import { useChatResourcesStore } from '@/stores/chatResources'
import {
  EDITABLE_INPUTS, THINKING_LEVELS, catalogChanges, catalogRows, composeInput, formatTokens,
  patchCatalogModel, removeCatalogModel, sameMembers, stableJSON, summarizeChanges,
  thinkingLevelsPatch, type CatalogChangeSummary, type CatalogRow, type FieldKind,
} from './modelCatalogState'

type FieldKey = 'name' | 'context_window' | 'max_output_tokens' | 'dimension' | 'input' | 'reasoning' | 'thinking_levels' | 'deprecated'
// `types` limits a field to the model types that use it; omitted means all.
interface FieldDef { key: FieldKey; kind: FieldKind; label: string; types?: string[] }

const PAGE_SIZE = 20
const TYPE_LABEL_KEYS: Record<string, string> = {
  KnowledgeQA: 'chat', Embedding: 'embedding', Rerank: 'rerank', VLLM: 'vllm', ASR: 'asr',
}

const { t, locale } = useI18n()
const providersStore = useModelProvidersStore()
const chatResources = useChatResourcesStore()
const emptyOverlay = '{\n  "providers": {}\n}'

const state = ref<CatalogState>()
const loading = ref(false)
const loadError = ref('')
const saving = ref(false)
const fileInput = ref<HTMLInputElement>()

const search = ref('')
const providerFilter = ref<string>()
const typeFilter = ref<string>()

const page = ref(1)

// ---------- 目录列表 ----------

const allRows = computed(() => catalogRows(state.value?.effective || []))

const filteredRows = computed(() => {
  const keyword = search.value.trim().toLowerCase()
  return allRows.value.filter(row => (!providerFilter.value || row.provider === providerFilter.value)
    && (!typeFilter.value || (row.model.type || 'KnowledgeQA') === typeFilter.value)
    && (!keyword || `${row.model.id} ${row.model.match || ''} ${row.model.name || ''}`.toLowerCase().includes(keyword)))
})
watch([search, providerFilter, typeFilter, allRows], () => { page.value = 1 })
// Slice pages here instead of relying on t-table's local paging, which keeps
// showing stale rows when the pagination prop toggles off after filtering.
const pageRows = computed(() => filteredRows.value.slice((page.value - 1) * PAGE_SIZE, page.value * PAGE_SIZE))
const pagination = computed(() => ({ current: page.value, pageSize: PAGE_SIZE, total: filteredRows.value.length, showPageSize: false }))

const providerLabel = (id: string) => {
  const provider = state.value?.effective.find(p => p.id === id)
  const names = provider?.settings?.names as Record<string, string> | undefined
  return names?.[String(locale.value)] || provider?.name || id
}
const typeLabel = (type?: string) => {
  const key = TYPE_LABEL_KEYS[type || 'KnowledgeQA']
  return key ? t(`modelSettings.typeShort.${key}`) : type || ''
}
const providerOptions = computed(() => (state.value?.effective || []).map(p => ({ label: providerLabel(p.id), value: p.id })))
const typeOptions = computed(() => [...new Set(allRows.value.map(row => row.model.type || 'KnowledgeQA'))]
  .map(type => ({ label: typeLabel(type), value: type })))

const capabilities = (model: CatalogModel) => [
  ...(model.reasoning ? ['reasoning'] : []),
  ...((model.input as string[] | undefined) || []).filter(kind => ['image', 'audio', 'video'].includes(kind)),
]
const rowClassName = ({ row }: { row: CatalogRow }) => (row.model.deprecated ? 'catalog-row--hidden' : '')

const columns = computed<TableProps['columns']>(() => [
  { colKey: 'model', title: t('modelCatalog.columns.model'), minWidth: 240 },
  { colKey: 'type', title: t('modelCatalog.columns.type'), width: 100 },
  { colKey: 'tokens', title: t('modelCatalog.columns.tokens'), width: 124, align: 'right' },
  { colKey: 'capabilities', title: t('modelCatalog.columns.capabilities'), width: 148 },
  { colKey: 'actions', title: '', width: 64, align: 'right' },
])

// ---------- 加载与发布 ----------

async function load() {
  loading.value = true
  try {
    state.value = await getModelCatalog()
    loadError.value = ''
  } catch (e: any) {
    loadError.value = e?.message || t('modelCatalog.loadFailed')
    if (state.value) MessagePlugin.error(loadError.value)
  } finally {
    loading.value = false
  }
}

async function handleError(e: any) {
  if (e?.status === 409) {
    MessagePlugin.warning(t('modelCatalog.conflict'))
    editVisible.value = historyVisible.value = addVisible.value = false
    jsonPreview.value = undefined
    await load()
    return
  }
  MessagePlugin.error(e?.message || String(e))
}

// Every edit publishes a whole overlay against the version it was based on;
// a concurrent publish returns 409 and the page reloads instead of merging.
async function commit(overlay: CatalogOverlay, message = t('modelCatalog.published')) {
  if (!state.value) return false
  saving.value = true
  try {
    state.value = await publishModelCatalog({ version: state.value.version, baseline: state.value.baseline, overlay })
    providersStore.reset()
    // Model responses contain resolved catalog capabilities as well. The
    // chat input only loads models on mount, so refetch the snapshot now.
    void chatResources.ensureModels(true).catch(() => {})
    MessagePlugin.success(message)
    return true
  } catch (e: any) {
    await handleError(e)
    return false
  } finally {
    saving.value = false
  }
}

// ---------- 编辑单个模型 ----------

const CHAT = ['KnowledgeQA']
const fieldDefs = computed<FieldDef[]>(() => [
  { key: 'name', kind: 'text', label: t('modelCatalog.displayName') },
  { key: 'context_window', kind: 'tokens', label: t('modelCatalog.context') },
  { key: 'max_output_tokens', kind: 'tokens', label: t('modelCatalog.output'), types: CHAT },
  { key: 'dimension', kind: 'number', label: t('modelCatalog.dimension'), types: ['Embedding'] },
  { key: 'input', kind: 'modalities', label: t('modelCatalog.inputModes'), types: CHAT },
  { key: 'reasoning', kind: 'bool', label: t('modelCatalog.reasoning'), types: CHAT },
  { key: 'thinking_levels', kind: 'levels', label: t('modelCatalog.thinkingLevels'), types: CHAT },
  { key: 'deprecated', kind: 'bool', label: t('modelCatalog.hide') },
])
const fieldsFor = (type?: string) => fieldDefs.value.filter(field => !field.types || field.types.includes(type || 'KnowledgeQA'))
const editFields = computed(() => fieldsFor(selected.value?.model.type))
const levelOptions = computed(() => THINKING_LEVELS.map(level => ({ label: t(levelLabelKey(level)), value: level })))

const editVisible = ref(false)
const selected = ref<CatalogRow>()
const form = reactive<Record<FieldKey, any>>({
  name: '', context_window: undefined, max_output_tokens: undefined, dimension: undefined,
  input: [], reasoning: false, thinking_levels: [], deprecated: false,
})

const providerIn = (id: string) => state.value?.effective.find(p => p.id === id)
const kindOf = (key: FieldKey) => fieldDefs.value.find(f => f.key === key)!.kind
function normalize(kind: FieldKind, value: unknown) {
  if (kind === 'bool') return !!value
  if (kind === 'text') return String(value ?? '').trim() || undefined
  if (kind === 'modalities' || kind === 'levels') return [...(value as string[] | undefined || [])]
  return value || undefined
}
const sameValue = (kind: FieldKind, a: unknown, b: unknown) => (kind === 'modalities' || kind === 'levels')
  ? sameMembers(a as string[], b as string[]) : a === b

function fieldValue(row: CatalogRow, key: FieldKey) {
  const model = row.model
  if (key === 'thinking_levels') return [...(providerIn(row.provider)?.model_thinking_levels?.[row.model.id] || [])]
  if (key === 'input') return ((model.input as string[] | undefined) || []).filter(m => (EDITABLE_INPUTS as readonly string[]).includes(m))
  return normalize(kindOf(key), model[key])
}

const levelsAvailable = computed(() => {
  const row = selected.value
  if (!row) return false
  return ((fieldValue(row, 'thinking_levels') as string[] | undefined)?.length || 0) > 0
    || (providerIn(row.provider)?.vendor_thinking_levels?.length || 0) > 0
})

const editDirty = computed(() => {
  const row = selected.value
  return !!row && editFields.value.some(({ key, kind }) =>
    !sameValue(kind, normalize(kind, form[key]), fieldValue(row, key)))
})

function openEdit(row: CatalogRow) {
  selected.value = row
  for (const { key, kind } of fieldDefs.value) form[key] = fieldValue(row, key) ?? normalize(kind, undefined)
  form.name = form.name || ''
  editVisible.value = true
}

async function saveEdit() {
  const row = selected.value
  if (!row || !state.value || !editDirty.value) return

  const vendor = providerIn(row.provider)
  const patch: Record<string, unknown> = {}
  for (const { key, kind } of editFields.value) {
    const value = normalize(kind, form[key])
    if (sameValue(kind, value, fieldValue(row, key))) continue
    if (key === 'thinking_levels') {
      // Levels only matter while reasoning is on; leave them alone otherwise.
      if (!form.reasoning) continue
      const base = vendor?.vendor_thinking_levels || []
      patch[key] = thinkingLevelsPatch(value as string[], base,
        row.model.thinking_levels as Record<string, string | null> | undefined,
        vendor?.settings?.thinking_levels as Record<string, string | null> | undefined)
      continue
    }

    patch[key] = key === 'input' ? composeInput(row.model.input as string[] | undefined, value as string[]) : value
  }
  if (await commit(patchCatalogModel(state.value.overlay, row.provider, row.model, patch))) editVisible.value = false
}

async function deleteSelected() {
  const row = selected.value
  if (!row || !state.value) return
  const message = t('modelCatalog.removed')
  if (await commit(removeCatalogModel(state.value.overlay, row.provider, row.model), message)) editVisible.value = false
}

// ---------- 添加模型 ----------

const addVisible = ref(false)
const emptyAddForm = () => ({
  provider: providerFilter.value || '', type: typeFilter.value || 'KnowledgeQA', id: '', name: '',
  context_window: undefined, max_output_tokens: undefined, dimension: undefined, input: [] as string[], reasoning: false,
})
const addForm = reactive<Record<string, any>>(emptyAddForm())
// Levels start from the vendor defaults and are tuned after the model exists.
const addFields = computed(() => fieldsFor(addForm.type).filter(field => field.key !== 'deprecated' && field.key !== 'thinking_levels'))
// VLM eligibility is derived from a chat model's input modalities, so the
// catalog has no separate VLLM entries to add.
const addTypeOptions = computed(() => {
  const provider = state.value?.effective.find(p => p.id === addForm.provider)
  if (!provider) return typeOptions.value
  return provider.model_types.filter(kind => kind !== 'VLLM').map(kind => ({ label: typeLabel(kind), value: kind }))
})
watch(() => addForm.provider, () => {
  if (!addTypeOptions.value.some(option => option.value === addForm.type)) addForm.type = addTypeOptions.value[0]?.value || 'KnowledgeQA'
})

function openAdd() {
  Object.assign(addForm, emptyAddForm())
  addVisible.value = true
}

async function saveAdd() {
  const id = addForm.id.trim()
  if (!state.value || !addForm.provider || !id) {
    MessagePlugin.warning(t('modelCatalog.required'))
    return
  }
  const key = `${addForm.provider}:${addForm.type}:`
  if (allRows.value.some(row => row.key.toLowerCase() === (key + id).toLowerCase())) {
    MessagePlugin.warning(t('modelCatalog.exists'))
    return
  }
  const fields: Record<string, unknown> = { deprecated: false }
  for (const { key, kind } of addFields.value) {
    const value = normalize(kind, addForm[key])
    fields[key] = key === 'input' ? ((value as string[]).length ? composeInput(undefined, value as string[]) : undefined) : value
  }
  const overlay = patchCatalogModel(state.value.overlay, addForm.provider, { id, type: addForm.type }, fields)
  if (await commit(overlay)) {
    addVisible.value = false
    typeFilter.value = addForm.type
    providerFilter.value = addForm.provider
    search.value = id
  }
}

// ---------- JSON 编辑 ----------

const jsonVisible = ref(false)
const draft = ref(emptyOverlay)
const jsonError = ref('')
const jsonPreview = ref<CatalogPreview>()
const jsonChanges = computed<CatalogChangeSummary[]>(() => jsonPreview.value
  ? summarizeChanges(catalogChanges(state.value?.effective || [], jsonPreview.value.effective)) : [])
const changeKinds = ['added', 'updated', 'removed', 'provider'] as const
watch([draft, state], () => { jsonPreview.value = undefined; jsonError.value = '' }, { flush: 'sync' })

function openJson(text?: string) {
  jsonPreview.value = undefined
  jsonError.value = ''
  draft.value = text ?? stableJSON(state.value?.overlay || { providers: {} })
  jsonVisible.value = true
}

function validateDraft() {
  const value = JSON.parse(draft.value)
  if (!value || typeof value !== 'object' || !value.providers || typeof value.providers !== 'object' || Array.isArray(value.providers)) {
    throw new Error(t('modelCatalog.invalid'))
  }
}

// File imports preview immediately. Publishing uses the server-validated document.
async function confirmJson() {
  if (!state.value) return
  if (jsonPreview.value) {
    if (await commit(jsonPreview.value.overlay)) {
      jsonVisible.value = false
      search.value = ''
      typeFilter.value = providerFilter.value = undefined
    }
    return
  }

  try {
    validateDraft()
  } catch (e: any) {
    jsonError.value = e?.message || String(e)
    return
  }
  const text = draft.value
  const current = state.value
  saving.value = true
  try {
    const candidate = await previewModelCatalog(state.value.version, state.value.baseline, text)
    if (draft.value === text && current === state.value) jsonPreview.value = candidate
  } catch (e: any) {
    if (e?.status === 409) await handleError(e)
    else jsonError.value = e?.message || String(e)
  } finally {
    saving.value = false
  }
}

const changeTheme = (kind: CatalogChangeSummary['kind']) => (
  { added: 'success', removed: 'danger', updated: 'primary', provider: 'warning' } as const)[kind]
const fieldLabel = (field: string) => {
  const def = fieldDefs.value.find(f => f.key === field)
  return def?.label || t('modelCatalog.advanced')
}

async function importOverlay(event: Event) {
  const input = event.target as HTMLInputElement
  const file = input.files?.[0]
  input.value = ''
  if (!file) return
  if (file.size > 1024 * 1024) {
    MessagePlugin.warning(t('modelCatalog.tooLarge'))
    return
  }
  try {
    openJson(await file.text())
    await confirmJson()
  } catch (e: any) {
    MessagePlugin.error(e?.message || String(e))
  }
}

const downloading = ref(false)
async function downloadTemplate() {
  if (downloading.value) return
  downloading.value = true
  try {
    saveFile(await downloadModelCatalogTemplate(), 'models.json')
  } catch {
    MessagePlugin.error(t('modelCatalog.downloadFailed'))
  } finally {
    downloading.value = false
  }
}

function exportOverlay() {
  if (!state.value) return
  const json = JSON.stringify(state.value.overlay)
  saveFile(new Blob([json], { type: 'application/json' }), 'models-v' + state.value.version + '.json')
}

function saveFile(file: Blob, filename: string) {
  const url = URL.createObjectURL(file)
  const a = document.createElement('a')
  a.href = url
  a.download = filename
  a.click()
  setTimeout(() => URL.revokeObjectURL(url), 1000)
}

// ---------- 版本历史 ----------

const historyVisible = ref(false)

const catalogSummary = (overlay: CatalogOverlay) => {
  const count = Object.values(overlay.providers).reduce((sum, p) => sum + (p.models?.length || 0), 0)
  return count ? t('modelCatalog.historyModels', { count }) : t('modelCatalog.emptyCatalog')
}

function formatDate(value?: string) {
  if (!value) return '—'
  const date = new Date(value)
  const pad = (part: number) => String(part).padStart(2, '0')
  return `${date.getFullYear()}-${pad(date.getMonth() + 1)}-${pad(date.getDate())} ${pad(date.getHours())}:${pad(date.getMinutes())}`
}

async function restoreRevision(overlay: CatalogOverlay) {
  if (await commit(overlay, t('modelCatalog.restored'))) historyVisible.value = false
}

// ---------- 更多菜单 ----------

const moreOptions = computed(() => [
  { content: t('modelCatalog.jsonEditor'), value: 'json' },
  { content: t('modelCatalog.history'), value: 'history', divider: true },
  { content: t('modelCatalog.template'), value: 'template' },
  { content: t('modelCatalog.export'), value: 'export' },
])

function onMore(data: { value?: string | number }) {
  if (data.value === 'json') openJson()
  else if (data.value === 'history') historyVisible.value = true
  else if (data.value === 'template') void downloadTemplate()
  else if (data.value === 'export') exportOverlay()
}

onMounted(load)
</script>

<style lang="less" scoped>
@import (reference) '@/components/css/settings-section.less';
@import (reference) '@/components/css/settings-table.less';

.model-catalog {
  .settings-list-page();
}

.section-header {
  .settings-section-header();
  flex-shrink: 0;
  margin-bottom: 12px;
  padding-right: 32px;
}

.section-header__top {
  flex-wrap: wrap;
  margin-bottom: 8px;
}

.section-header__main {
  min-width: 0;
}

.section-header__titlewrap {
  display: flex;
  align-items: center;
  gap: 6px;

  h2 {
    margin-bottom: 0;
  }
}

.section-header__actions {
  display: flex;
  align-items: center;
  gap: 8px;
  flex-wrap: wrap;
}

.header-action.t-button {
  .settings-list-action();
}

.catalog-empty {
  position: relative;
  flex: 1;
  min-height: 230px;
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  gap: 16px;
  color: var(--td-text-color-secondary);

  h3 { margin: 0; font-size: var(--app-text-md); font-weight: 500; }
}

.catalog-empty__actions,
.change-counts {
  display: flex;
  flex-wrap: wrap;
  gap: 12px;
}

.catalog-empty__actions { justify-content: center; }
.catalog-preview :deep(.t-alert) { margin-bottom: 16px; }
.change-counts { margin-bottom: 12px; color: var(--td-text-color-secondary); }

.catalog-alert {
  margin-bottom: 16px;
}

.catalog-state {
  min-height: 160px;
}

.catalog-state--loading {
  display: flex;
  align-items: center;
  justify-content: center;
}

.catalog-toolbar {
  flex-shrink: 0;
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 12px;
  padding-bottom: 12px;
  margin-bottom: 16px;
  border-bottom: 1px solid var(--td-component-stroke);

  :deep(.t-input), :deep(.t-select) { border-radius: var(--app-radius-sm); }
}

.catalog-toolbar__search {
  width: 240px;
}

.catalog-toolbar__select {
  width: 160px;
}

.catalog-toolbar__select--type {
  width: 116px;
}

.catalog-empty__meta { position: absolute; right: 0; top: 0; }

.catalog-empty__meta,
.catalog-toolbar__meta {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  margin-left: auto;
  color: var(--td-text-color-secondary);
  font-size: var(--app-text-sm);
  white-space: nowrap;
}

.catalog-refresh {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 32px;
  height: 32px;
  padding: 0;
  border: none;
  border-radius: var(--app-radius-sm);
  background: transparent;
  color: var(--td-text-color-placeholder);
  cursor: pointer;
  transition: color var(--app-motion-base) ease, background var(--app-motion-base) ease;

  &:hover:not(:disabled) {
    color: var(--td-brand-color);
    background: var(--td-bg-color-secondarycontainer);
  }

  &:disabled {
    cursor: default;
    opacity: 0.7;
  }
}

.catalog-refresh--spin {
  animation: wk-spin 0.8s linear infinite;
}

.data-table-shell {
  .settings-data-table();
  min-height: 0;
  overflow: auto;
  margin-bottom: 32px;

  :deep(thead th) {
    background: var(--td-bg-color-secondarycontainer);
    color: var(--td-text-color-secondary);
    font-weight: 500;
  }

  :deep(.t-table td), :deep(.t-table th) { vertical-align: middle; }
  :deep(.t-table tbody tr:last-child td) { border-bottom: 0; }
  :deep(.t-table__pagination) {
    padding: 10px 16px;
    border-top: 1px solid var(--td-component-stroke);
  }
}

.catalog-table-shell {
  :deep(.t-table__content > table) { min-width: 840px; }

  &:deep(.t-table tbody tr) {
    cursor: pointer;
  }

  &--single-page :deep(.t-table__pagination) {
    display: none;
  }

  &:deep(.catalog-row--hidden td) {
    color: var(--td-text-color-placeholder);
  }
}

.catalog-model {
  display: flex;
  flex-direction: column;
  gap: 2px;
  min-width: 0;
}

.catalog-model__id {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 6px;
  min-width: 0;

  code {
    color: var(--td-text-color-primary);
    font-family: var(--app-font-family-mono);
    font-size: var(--app-text-md);
    font-weight: 500;
    overflow-wrap: anywhere;
  }
}

.catalog-row--hidden .catalog-model__id code {
  color: var(--td-text-color-placeholder);
}

.catalog-model__name {
  color: var(--td-text-color-placeholder);
  font-size: var(--app-text-sm);
  line-height: 1.4;
}

.catalog-cell-text {
  color: var(--td-text-color-secondary);
  font-size: var(--app-text-md);
}

.catalog-num {
  color: var(--td-text-color-secondary);
  font-size: var(--app-text-md);
  font-variant-numeric: tabular-nums;
}

.catalog-caps {
  display: flex;
  flex-wrap: wrap;
  gap: 4px;
}

.catalog-cap {
  display: inline-flex;
  align-items: center;
  height: 20px;
  padding: 0 6px;
  border-radius: var(--app-radius-xs);
  background: var(--td-bg-color-secondarycontainer);
  color: var(--td-text-color-secondary);
  font-size: var(--app-text-xs);
  line-height: 20px;
  white-space: nowrap;
}

.catalog-muted {
  color: var(--td-text-color-placeholder);
  font-size: var(--app-text-sm);
  font-weight: 400;
}

// ---------- 抽屉内容 ----------

.drawer-hint {
  margin: 0;
  color: var(--td-text-color-placeholder);
  font-size: var(--app-text-sm);
  line-height: 1.5;
}

.drawer-row {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: 16px;
  padding: 12px 0;
  border-top: 1px solid var(--td-component-stroke);
}

.drawer-row__info {
  flex: 1;
  min-width: 0;
}

.drawer-row__label {
  display: flex;
  align-items: center;
  gap: 6px;
  color: var(--td-text-color-primary);
  font-size: var(--app-text-base);
  font-weight: 500;
  line-height: 1.4;
}

.drawer-row__status {
  margin: 2px 0 0;
  color: var(--td-text-color-secondary);
  font-size: var(--app-text-sm);
  line-height: 1.5;
}

.drawer-row__control {
  display: flex;
  align-items: center;
  justify-content: flex-end;
  flex-shrink: 0;
  min-height: 32px;
}

.drawer-row--stacked {
  flex-direction: column;
  gap: 10px;

  .drawer-row__control {
    justify-content: flex-start;
    flex-direction: column;
    align-items: flex-start;
    gap: 6px;
  }
}

.drawer-levels {
  flex-wrap: wrap;
  row-gap: 8px;
}

.drawer-link {
  display: inline-flex;
  align-items: center;
  gap: 2px;
  margin-left: 4px;
  color: var(--td-brand-color);
  text-decoration: none;

  &:hover {
    color: var(--td-brand-color-hover);
  }
}

.drawer-field {
  display: flex;
  flex-direction: column;
  gap: 8px;

  label {
    color: var(--td-text-color-primary);
    font-size: var(--app-text-base);
    font-weight: 500;
  }
}

.json-editor :deep(textarea) {
  font-family: var(--app-font-family-mono);
  font-size: var(--app-text-sm);
  line-height: 1.6;
}

.change-list {
  display: flex;
  flex-direction: column;
  margin: 0;
  padding: 0;
  list-style: none;
  border: 1px solid var(--td-component-stroke);
  border-radius: var(--app-radius-md);
}

.change-list__item {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 8px;
  padding: 8px 12px;
  font-size: var(--app-text-sm);

  & + & {
    border-top: 1px solid var(--td-component-stroke);
  }
}

.change-list__target {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  min-width: 0;

  code {
    color: var(--td-text-color-primary);
    font-family: var(--app-font-family-mono);
    overflow-wrap: anywhere;
  }
}

.change-list__fields {
  color: var(--td-text-color-secondary);
}

.history-row {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  padding: 10px 0;
  border-top: 1px solid var(--td-component-stroke);

  &:first-child {
    border-top: none;
    padding-top: 0;
  }
}

.history-row__main,
.history-row__side {
  display: flex;
  align-items: center;
  gap: 8px;
  min-width: 0;
}

.history-row__main {
  flex-wrap: wrap;
}

.history-row__version {
  color: var(--td-text-color-primary);
  font-size: var(--app-text-md);
  font-weight: 500;
}

.history-row__meta {
  color: var(--td-text-color-placeholder);
  font-size: var(--app-text-sm);
}
</style>
