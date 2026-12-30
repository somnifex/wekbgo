<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { MessagePlugin } from 'tdesign-vue-next'
import { ArrowLeft, ChevronLeft, ChevronRight, Download, FileText, History as HistoryIcon } from 'lucide-vue-next'
import UpdateThreshold from '@/components/UpdateThreshold.vue'
import { newUploadBatch, hasBlockComparison } from '../documentDetection'
import { listKnowledgeFiles } from '@/api/knowledge-base'
import {
  updatesApi,
  type ReviewAction,
  type UpdateRow,
  type History,
  type Comparison,
} from '@/api/knowledge-base/documentUpdates'
import { documentDiff } from '../documentDiff'

const props = defineProps<{ kbId: string; kb: any; folders: { path: string; name: string }[] }>()
const emit = defineEmits<{ changed: []; tasks: [] }>()
const { t } = useI18n()
const label = (key: string) => t('updates.' + key)
const allowed = (action: string) => props.kb?.allowed_actions?.includes(action)
const visible = ref(false)
const action = ref<ReviewAction>('detect')
const source = ref('')
const ids = ref<string[]>([])
const item = ref<UpdateRow>()
const group = ref<UpdateRow[]>([])
const index = computed(() => group.value.findIndex((r) => r.id === item.value?.id))
const target = ref('')
const compare = ref<Comparison>()
const history = ref<History>()
const selected = ref<number>()
const mode = ref('quick')
const threshold = ref<number | null>(null)
const folder = ref('')
const from = ref('')
const to = ref('')
const file = ref<File>()
const note = ref('')
const busy = ref(false)
const loading = ref(false)
const page = ref(1)
const diffPage = ref(1)
const token = ref('')
const diffPanel = ref<HTMLElement>()
const comparingVersions = computed(() => action.value === 'versions' && !!selected.value)
const extraVersions = ref<History['versions']>([])
const versionPage = ref(1)
const loadingVersions = ref(false)
const versionOptions = computed(() => {
  const current = history.value?.versions ?? []
  const options = new Map([...current, ...extraVersions.value].map((v) => [v.version_number, v]))
  return [...options.values()]
    .filter((v) => v.version_number !== history.value?.total)
    .sort((a, b) => b.version_number - a.version_number)
})
async function loadMoreVersions() {
  if (loadingVersions.value || !history.value) return
  const ticket = request
  loadingVersions.value = true
  try {
    const next = versionPage.value + 1
    const { data } = await updatesApi.history(props.kbId, source.value, undefined, next)
    if (ticket !== request) return
    if (history.value.revision !== data.revision) {
      MessagePlugin.warning(label('conflict'))
      return
    }
    extraVersions.value.push(...data.versions)
    versionPage.value = next
  } catch {
    if (ticket === request) MessagePlugin.error(label('failed'))
  } finally {
    loadingVersions.value = false
  }
}
const selectedVersion = computed(() => versionOptions.value.find((v) => v.version_number === selected.value))
function selectVersion(n?: number) {
  if (busy.value || loading.value) return
  if (n && history.value) {
    extraVersions.value = versionOptions.value
    page.value = Math.floor((history.value.total - n) / 20) + 1
  }
  selected.value = n
  if (n) void load()
}
function changeVersionPage(n: number) {
  if (busy.value || loading.value) return
  page.value = n
  extraVersions.value = []
  versionPage.value = 0
  selected.value = undefined
  void load()
}

watch(file, () => {
  token.value = newUploadBatch()
})
watch(diffPage, () => {
  if (diffPanel.value) diffPanel.value.scrollTop = 0
})
const blockIndex = ref(0)
const blocks = computed(() => (item.value && item.value.mode !== 'deep' ? [] : (compare.value?.blocks ?? [])))
const block = computed(() => blocks.value[blockIndex.value])
const blockSides = computed(() => {
  if (!block.value || !compare.value) return []
  return [
    {
      label: 'targetDocument',
      name: compare.value.target_name,
      number: block.value.target_number,
      text: block.value.target,
      coverage: picked.value?.target_coverage,
    },
    {
      label: 'sourceDocument',
      name: compare.value.source_name,
      number: block.value.source_number,
      text: block.value.source,
      coverage: picked.value?.source_coverage,
    },
  ]
})
const options = ref<{ id: string; file_name: string }[]>([])
const picked = computed(() => compare.value?.candidates.find((c) => c.id === target.value))
const lines = computed(() => documentDiff(history.value?.text || '', history.value?.current || ''))
const wide = computed(
  () => action.value === 'versions' || !!block.value || (loading.value && hasBlockComparison(item.value)),
)
const title = computed(() => (comparingVersions.value ? 'compare' : block.value ? 'compareBlocks' : action.value))
const visibleLines = computed(() => lines.value.slice((diffPage.value - 1) * 300, diffPage.value * 300))
let request = 0
let searchToken = 0
watch(visible, (value) => {
  if (!value) {
    request++
    searchToken++
    loading.value = false
  }
})
async function search(keyword = '') {
  const ticket = ++searchToken
  try {
    const res = await listKnowledgeFiles(props.kbId, {
      page: 1,
      page_size: 40,
      keyword,
      parse_status: 'completed',
    })
    if (ticket === searchToken)
      options.value = res.data.filter(
        (k: any) => k.type === 'file' && k.id !== source.value && !k.metadata?.datasource_id,
      )
  } catch {
    if (ticket === searchToken) options.value = []
  }
}
async function load() {
  diffPage.value = 1
  if (diffPanel.value) diffPanel.value.scrollTop = 0
  const ticket = ++request
  loading.value = true
  blockIndex.value = 0
  if (action.value === 'merge') compare.value = undefined
  if (history.value) history.value = { ...history.value, text: undefined, current: undefined }
  try {
    if (action.value === 'merge') {
      const response = await updatesApi.compare(props.kbId, source.value, target.value)
      if (ticket === request) compare.value = response.data
    } else {
      const response = await updatesApi.history(props.kbId, source.value, selected.value, page.value)
      if (ticket === request) {
        if (history.value && history.value.revision !== response.data.revision) {
          extraVersions.value = []
          versionPage.value = page.value === 1 ? 1 : 0
        }
        history.value = response.data
      }
    }
  } catch {
    if (ticket === request) {
      compare.value = undefined
      selected.value = undefined
      history.value = undefined
      MessagePlugin.error(label('unavailable'))
    }
  } finally {
    if (ticket === request) loading.value = false
  }
}
function open(key: ReviewAction, selection: string[], row?: UpdateRow, rows: UpdateRow[] = []) {
  request++
  searchToken++
  loading.value = false
  blockIndex.value = 0
  options.value = []
  page.value = 1
  extraVersions.value = []
  versionPage.value = 1
  ids.value = selection
  source.value = selection[0] || ''
  item.value = row
  group.value = rows.filter(hasBlockComparison)
  action.value = key
  visible.value = true
  note.value = ''
  target.value = row?.target_id || ''
  file.value = undefined
  selected.value = undefined
  history.value = undefined
  compare.value = undefined
  threshold.value = null
  mode.value = 'quick'
  folder.value = ''
  from.value = ''
  to.value = ''
  if (key === 'merge') void search()
  if (key !== 'detect') void load()
}
function navigate(delta: number) {
  const next = group.value[index.value + delta]
  if (next) open('merge', [next.knowledge_id], next, group.value)
}
async function download(number: number, name: string) {
  try {
    const blob = await updatesApi.download(props.kbId, source.value, number)
    const link = document.createElement('a')
    link.href = URL.createObjectURL(blob)
    link.download = name
    link.click()
    setTimeout(() => URL.revokeObjectURL(link.href), 1000)
  } catch {
    MessagePlugin.error(label('failed'))
  }
}
async function submit(number?: number) {
  if (busy.value || loading.value) return
  busy.value = true
  try {
    switch (action.value) {
      case 'detect': {
        const end = new Date(to.value + 'T00:00:00')
        end.setDate(end.getDate() + 1)
        const res = await updatesApi.detect(props.kbId, {
          mode: mode.value,
          threshold: threshold.value ?? undefined,
          knowledge_ids: ids.value,
          folder: folder.value || undefined,
          from: from.value ? new Date(from.value + 'T00:00:00').toISOString() : undefined,
          to: to.value ? end.toISOString() : undefined,
        })
        if (!res.data) {
          MessagePlugin.info(label('empty'))
          return
        }
        emit('tasks')
        break
      }
      case 'merge': {
        if (compare.value?.has_history || !compare.value?.target_revision || !target.value) return
        const res = await updatesApi.resolve(props.kbId, 'merge', [
          {
            id: item.value?.id,
            revision: item.value?.revision,
            source_id: source.value,
            source_revision: compare.value.source_revision,
            target_id: target.value,
            target_revision: compare.value.target_revision,
            note: note.value,
          },
        ])
        if (!res.data[0]?.success) {
          MessagePlugin.warning(label(res.data[0]?.error || 'changed'))
          return
        }
        break
      }
      case 'uploadVersion':
        if (!file.value || !history.value) return
        await updatesApi.upload(
          props.kbId,
          source.value,
          file.value,
          history.value.revision,
          note.value,
          token.value,
        )
        emit('tasks')
        break
      case 'versions':
        if (!number || !history.value) return
        await updatesApi.restore(props.kbId, source.value, number, history.value.revision)
        break
    }
    visible.value = false
    emit('changed')
    MessagePlugin.success(label('done'))
  } catch {
    MessagePlugin.error(label('failed'))
  } finally {
    busy.value = false
  }
}
defineExpose({ open })
</script>

<template>
  <t-drawer
    v-model:visible="visible"
    :header="label(title)"
    :footer="false"
    :close-on-overlay-click="!busy"
    :close-on-esc-keydown="!busy"
    :close-btn="!busy"
    destroy-on-close
    :size="wide ? 'min(1060px, 96vw)' : 'min(480px, 96vw)'"
  >
    <div v-if="visible" class="review">
      <template v-if="action === 'detect'">
        <div class="row">
          <label>{{ label('scope') }}</label>
          <span v-if="ids.length">{{ t('updates.selected', { count: ids.length }) }}</span>
          <t-select v-else v-model="folder" clearable filterable :placeholder="label('all')">
            <t-option v-for="f in folders" :key="f.path" :label="f.path || f.name" :value="f.path" />
          </t-select>
        </div>
        <div class="row">
          <t-date-picker v-model="from" clearable :placeholder="label('from')" /><t-date-picker
            v-model="to"
            clearable
            :placeholder="label('to')"
          />
        </div>
        <div class="row">
          <label>{{ label('mode') }}</label>
          <t-radio-group v-model="mode" :aria-label="label('mode')" variant="default-filled"
            ><t-radio-button value="quick">{{ label('quick') }}</t-radio-button
            ><t-radio-button value="deep">{{ label('deep') }}</t-radio-button></t-radio-group
          >
        </div>
        <div class="row threshold-row">
          <label>{{ label('threshold') }}</label><UpdateThreshold
            v-model="threshold"
            :follow="label('kb')"
            :inherited="kb?.effective_update_threshold"
          />
        </div>
        <t-button :loading="busy" @click="submit()">{{ label('detect') }}</t-button>
      </template>
      <template v-else-if="action === 'uploadVersion'">
        <strong class="truncate" :title="history?.versions[0]?.file_name">{{
          history?.versions[0]?.file_name
        }}</strong>
        <input
          class="file-input"
          type="file"
          :aria-label="label('uploadVersion')"
          @change="file = ($event.target as HTMLInputElement).files?.[0]"
        />
        <t-input v-model="note" :maxlength="500" :placeholder="label('note')" />
        <t-button :loading="busy" :disabled="!file || !history" @click="submit()">{{
          label('uploadVersion')
        }}</t-button>
      </template>
      <template v-else-if="action === 'versions' && !comparingVersions">
        <div class="versions">
          <div v-for="(v, i) in history?.versions" :key="v.version_number" class="version">
            <strong>V{{ v.version_number }}</strong
            ><span class="truncate" :title="v.file_name">{{ v.file_name }}</span
            ><span class="truncate note" :title="v.note">{{ v.note }}</span>
            <time>{{ new Date(v.created_at).toLocaleString() }}</time>
            <div class="actions">
              <t-link
                v-if="(page > 1 || i) && allowed('content.view')"
                theme="primary"
                :disabled="loading || busy"
                @click="selectVersion(v.version_number)"
                >{{ label('compare') }}</t-link
              >
              <t-popconfirm
                v-if="(page > 1 || i) && allowed('content.edit') && allowed('content.view')"
                :content="label('restoreConfirm')"
                @confirm="submit(v.version_number)"
              >
                <t-link theme="primary" :disabled="busy">{{ label('restore') }}</t-link>
              </t-popconfirm>
              <t-button
                v-if="allowed('asset.download')"
                variant="text"
                theme="default"
                :aria-label="label('download')"
                @click="download(v.version_number, v.file_name)"
                ><Download :size="16"
              /></t-button>
            </div>
          </div>
        </div>
        <t-pagination
          v-if="history && history.total > 20"
          :current="page"
          :total="history.total"
          :page-size="20"
          :show-page-size="false"
          @current-change="changeVersionPage"
        />
      </template>
      <template v-else-if="action === 'merge'">
        <div v-if="!block" class="field">
          <span>{{ label('sourceDocument') }}</span>
          <strong class="truncate" :title="compare?.source_name">{{
            compare?.source_name || item?.file_name
          }}</strong>
        </div>
        <div class="merge-tools" :class="{ compact: !block }">
          <div class="field">
            <span>{{ label('mergeInto') }}</span>
            <t-select
              v-model="target"
              :aria-label="label('target')"
              :disabled="busy || loading"
              filterable
              :placeholder="label('target')"
              @search="search"
              @change="load()"
            >
              <t-option
                v-for="c in compare?.candidates"
                :key="c.id"
                :label="c.file_name + ' · ' + Math.round(c.similarity) + '%'"
                :value="c.id"
              />
              <t-option
                v-if="target && compare?.target_name && !picked && !options.some((o) => o.id === target)"
                :label="compare.target_name"
                :value="target"
              />
              <t-option
                v-for="o in options.filter((o) => !compare?.candidates.some((c) => c.id === o.id))"
                :key="o.id"
                :label="o.file_name"
                :value="o.id"
              />
            </t-select>
          </div>
          <div v-if="block" class="field">
            <span>{{ label('matches') }}</span>
            <t-select v-model="blockIndex" :aria-label="label('matches')" :disabled="busy">
              <t-option
                v-for="(pair, i) in blocks"
                :key="i"
                :value="i"
                :label="
                  t('updates.pair', { index: i + 1, count: blocks.length, score: Math.round(pair.similarity) })
                "
              />
            </t-select>
          </div>
        </div>
        <div v-if="compare?.has_history || compare?.source_edited || compare?.target_edited" class="row warnings">
          <t-tag v-if="compare?.has_history" theme="warning" variant="light">{{ label('has_history') }}</t-tag>
          <t-tag v-if="compare?.source_edited || compare?.target_edited" theme="warning" variant="light">{{
            label('edited')
          }}</t-tag>
        </div>
        <div v-if="block" :key="blockIndex" class="block-pair">
          <article v-for="side in blockSides" :key="side.label">
            <header>
              <div class="caption" :title="label(side.label)"><FileText :size="15" />{{ label(side.label) }}</div>
              <strong class="truncate title" :title="side.name">{{ side.name }}</strong>
            </header>
            <div class="block-meta">
              <span>{{ t('updates.blockNumber', { number: side.number }) }}</span>
              <span v-if="side.coverage != null">{{ label('coverage') }} {{ Math.round(side.coverage) }}%</span>
            </div>
            <p>{{ side.text }}</p>
          </article>
        </div>
        <div v-if="!compare?.has_history && allowed('content.delete') && allowed('content.edit')" class="field">
          <span>{{ label('note') }}</span>
          <t-input v-model="note" :aria-label="label('note')" :placeholder="label('optional')" :maxlength="500" />
        </div>
        <div class="row merge-actions">
          <div v-if="index >= 0 && group.length > 1" class="pager">
            <t-button
              variant="text"
              theme="default"
              :aria-label="label('prev')"
              :disabled="busy || index < 1"
              @click="navigate(-1)"
              ><ChevronLeft :size="16"
            /></t-button>
            <span>{{ label('pending') }} {{ index + 1 }} / {{ group.length }}</span>
            <t-button
              variant="text"
              theme="default"
              :aria-label="label('next')"
              :disabled="busy || index + 1 >= group.length"
              @click="navigate(1)"
              ><ChevronRight :size="16"
            /></t-button>
          </div>
          <div class="actions push">
            <t-button theme="default" variant="outline" :disabled="busy" @click="visible = false">{{
              label('close')
            }}</t-button>
            <t-popconfirm
              v-if="!compare?.has_history && allowed('content.delete') && allowed('content.edit')"
              :content="t('updates.confirm', { source: compare?.source_name, target: compare?.target_name })"
              @confirm="submit()"
            >
              <t-button :loading="busy" :disabled="loading || !compare?.target_revision">{{
                label('confirmMerge')
              }}</t-button>
            </t-popconfirm>
          </div>
        </div>
      </template>
      <template v-else>
        <div class="row">
          <t-button theme="default" variant="text" :disabled="loading || busy" @click="selectVersion()"
            ><ArrowLeft :size="16" />{{ label('versions') }}</t-button
          >
          <t-popconfirm
            v-if="allowed('content.edit') && allowed('content.view')"
            :content="label('restoreConfirm')"
            @confirm="submit(selected)"
          >
            <t-button class="push" :loading="busy" :disabled="loading"
              >{{ label('restore') }} V{{ selected }}</t-button
            >
          </t-popconfirm>
        </div>
        <div class="comparison" ref="diffPanel" :aria-busy="loading">
          <div class="panels">
            <header class="panel-head">
              <div class="caption">
                <HistoryIcon :size="16" />{{ label('previousVersion') }}
                <t-button
                  v-if="selectedVersion && allowed('asset.download')"
                  class="push"
                  size="small"
                  variant="text"
                  theme="default"
                  :aria-label="label('download')"
                  @click="download(selectedVersion.version_number, selectedVersion.file_name)"
                  ><Download :size="15"
                /></t-button>
              </div>
              <t-select
                :value="selected"
                :disabled="busy || loading"
                :aria-label="label('previousVersion')"
                @change="(n: unknown) => selectVersion(Number(n))"
              >
                <t-option
                  v-for="v in versionOptions"
                  :key="v.version_number"
                  :value="v.version_number"
                  :label="'V' + v.version_number + ' · ' + v.file_name"
                />
                <template v-if="history && versionPage * 20 < history.total" #panelBottomContent>
                  <t-button
                    block
                    variant="text"
                    theme="default"
                    :loading="loadingVersions"
                    @click.stop="loadMoreVersions"
                    >{{ label('loadMore') }}</t-button
                  >
                </template>
              </t-select>
            </header>
            <header class="panel-head">
              <div class="caption">
                <FileText :size="16" />{{ label('currentVersion') }}
                <t-button
                  v-if="history && allowed('asset.download')"
                  class="push"
                  size="small"
                  theme="default"
                  variant="text"
                  :aria-label="label('download')"
                  @click="download(history.total, history.current_name)"
                  ><Download :size="15"
                /></t-button>
              </div>
              <strong class="truncate title" :title="history?.current_name">{{
                'V' + history?.total + ' · ' + history?.current_name
              }}</strong>
            </header>
            <template v-if="!loading">
              <template v-for="(line, i) in visibleLines" :key="i">
                <div class="line" :class="{ del: line.changed && line.left }">
                  <span>{{ line.left?.number }}</span>{{ line.left?.text }}
                </div>
                <div class="line" :class="{ add: line.changed && line.right }">
                  <span>{{ line.right?.number }}</span>{{ line.right?.text }}
                </div>
              </template>
              <template v-if="!lines.length"
                ><div class="blank">{{ label('emptyText') }}</div>
                <div class="blank">{{ label('emptyText') }}</div></template
              >
            </template>
            <div class="foot" />
            <div class="foot" />
          </div>
        </div>
        <t-pagination
          v-if="lines.length > 300"
          v-model:current="diffPage"
          :total="lines.length"
          :page-size="300"
          :show-total="false"
          :show-page-size="false"
          :show-jumper="false"
        />
      </template>
      <t-loading v-if="loading" />
    </div>
  </t-drawer>
</template>

<style scoped>
.review {
  display: flex;
  flex-direction: column;
  gap: 18px;
  height: 100%;
  overflow: auto;
  color: var(--td-text-color-primary);
}
.row {
  display: flex;
  align-items: center;
  gap: 12px;
  flex-wrap: wrap;
}
.row label,
.row strong {
  font-weight: 500;
  flex-shrink: 0;
  overflow-wrap: anywhere;
  max-width: 100%;
}
.row > :deep(.t-select__wrap),
.row > :deep(.t-input__wrap),
.row > :deep(.t-date-picker) {
  flex: 1;
  min-width: 144px;
}
.versions {
  overflow: auto;
  flex: 1;
  min-height: 180px;
}
.version {
  display: grid;
  align-items: center;
  grid-template-columns: 46px minmax(0, 1.35fr) minmax(0, 1fr) 168px 220px;
  padding: 10px 8px;
  gap: 12px;
  border-bottom: 1px solid var(--td-component-stroke);
}
.version:hover {
  background: var(--td-bg-color-container-hover);
}
.version strong {
  font-weight: 500;
}
.version time,
.note {
  color: var(--td-text-color-secondary);
  font-variant-numeric: tabular-nums;
}
.truncate {
  display: block;
  min-width: 0;
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}

.actions {
  display: flex;
  align-items: center;
  justify-content: flex-end;
  gap: 14px;
  flex-wrap: wrap;
}
.file-input {
  min-width: 0;
  max-width: 100%;
}
.file-input::file-selector-button {
  cursor: pointer;
  border: 1px solid var(--td-component-border);
  border-radius: var(--td-radius-default);
  background: var(--td-bg-color-container);
  color: inherit;
  padding: 7px 12px;
  margin-inline-end: 12px;
}
.review :deep(.t-pagination) {
  overflow-x: auto;
  flex-shrink: 0;
}
@media (max-width: 900px) {
  .version {
    grid-template-columns: 42px minmax(0, 1fr) auto;
    gap: 10px;
  }
  .version .note {
    grid-column: 2/4;
    grid-row: 2;
  }
  .note:empty {
    display: none;
  }
  .version time {
    grid-column: 3;
    grid-row: 1;
  }
  .actions {
    grid-column: 1/-1;
  }
  .actions:empty {
    display: none;
  }
}
@media (max-width: 560px) {
  .version {
    grid-template-columns: 36px minmax(0, 1fr);
    padding-inline: 4px;
  }
  .version .note {
    grid-column: 1/-1;
  }
  .version time {
    grid-column: 1/-1;
    grid-row: auto;
    font-size: var(--app-text-sm);
  }
  .actions {
    grid-column: 1/-1;
    justify-content: start;
  }
  .threshold-row :deep(.threshold) {
    width: 100%;
  }
  .row :deep(.t-radio-group) {
    max-width: 100%;
    overflow-x: auto;
  }
}
.row :deep(.t-button svg:first-child:not(:only-child)) {
  margin-inline-end: 6px;
}
.push {
  margin-inline-start: auto;
}
.pager,
.caption {
  display: flex;
  align-items: center;
  gap: 8px;
  color: var(--td-text-color-secondary);
  font-variant-numeric: tabular-nums;
}
.field {
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  gap: 8px;
  min-width: 0;
}
.field > span,
.block-meta {
  color: var(--td-text-color-secondary);
  font-size: var(--app-text-md);
}
.field :deep(.t-input__inner),
.panel-head :deep(.t-input__inner) {
  text-overflow: ellipsis;
}
.merge-tools,
.block-pair {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 16px;
}
.merge-tools.compact {
  grid-template-columns: minmax(0, 1fr);
}
.block-pair {
  overflow: auto;
  min-height: min(160px, 38dvh);
  align-content: start;
}
.block-pair article {
  min-width: 0;
  border: 1px solid var(--td-component-stroke);
  border-radius: var(--td-radius-large);
}
.block-pair header,
.panel-head {
  background: color-mix(in srgb, var(--td-brand-color) 5%, var(--td-bg-color-container));
}
.block-pair header {
  padding: 14px 18px 10px;
  border-bottom: 1px solid var(--td-component-stroke);
  border-radius: var(--td-radius-large) var(--td-radius-large) 0 0;
}
.block-pair .caption {
  margin-bottom: 0;
}
.block-meta {
  display: flex;
  flex-wrap: wrap;
  gap: 4px 14px;
  justify-content: space-between;
  padding: 16px 18px 0;
  font-variant-numeric: tabular-nums;
}
.block-pair p {
  margin: 10px 18px 22px;
  white-space: pre-wrap;
  overflow-wrap: anywhere;
  line-height: 1.85;
  font-size: var(--app-text-base);
}
.merge-actions {
  padding-top: 16px;
  border-top: 1px solid var(--td-component-stroke);
}
.warnings :deep(.t-tag) {
  height: auto;
  white-space: normal;
  overflow-wrap: anywhere;
}
.comparison {
  overflow: auto;
  min-height: 265px;
  flex: 1;
  overscroll-behavior: contain;
}
.panels {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  column-gap: 16px;
  min-width: 0;
  min-height: 100%;
  grid-auto-rows: max-content;
  align-content: start;
  position: relative;
  isolation: isolate;
}
.panels::before,
.panels::after {
  content: '';
  position: absolute;
  inset-block: 0;
  width: calc(50% - 8px);
  border: 1px solid var(--td-component-stroke);
  border-radius: var(--td-radius-large);
  box-sizing: border-box;
  z-index: -1;
}
.panels::before {
  left: 0;
}
.panels::after {
  right: 0;
}
.panel-head {
  position: sticky;
  top: 0;
  border: 1px solid var(--td-component-stroke);
  border-radius: var(--td-radius-large) var(--td-radius-large) 0 0;
  padding: 14px 18px;
  min-width: 0;
  margin-bottom: 14px;
  z-index: 1;
}
.caption {
  font-size: var(--app-text-md);
  min-height: 24px;
  margin-bottom: 8px;
}
.title {
  line-height: 32px;
  font-weight: 500;
  font-size: var(--app-text-lg);
}
.line {
  margin: 0 1px;
  display: grid;
  grid-template-columns: 32px minmax(0, 1fr);
  gap: 14px;
  padding: 5px 18px 5px 8px;
  white-space: pre-wrap;
  overflow-wrap: anywhere;
  line-height: 1.8;
  min-height: 25px;
}
.line span {
  text-align: right;
  color: var(--td-text-color-placeholder);
  font-size: var(--app-text-sm);
  line-height: 25px;
  user-select: none;
  font-variant-numeric: tabular-nums;
}
.add {
  background: color-mix(in srgb, var(--td-success-color) 8%, var(--td-bg-color-container));
  box-shadow: inset 2px 0 color-mix(in srgb, var(--td-success-color) 65%, transparent);
}
.del {
  background: color-mix(in srgb, var(--td-error-color) 8%, var(--td-bg-color-container));
  box-shadow: inset 2px 0 color-mix(in srgb, var(--td-error-color) 65%, transparent);
}
.blank {
  padding: 30px;
  text-align: center;
  color: var(--td-text-color-secondary);
}
.foot {
  height: 14px;
}
@media (max-width: 650px) {
  .panels,
  .block-pair {
    column-gap: 10px;
  }
  .merge-tools {
    grid-template-columns: minmax(0, 1fr);
    gap: 12px;
  }
  .block-pair header {
    padding: 8px;
  }
  .block-meta {
    padding: 10px 8px 0;
    font-size: var(--app-text-sm);
  }
  .block-pair p {
    margin: 8px 8px 14px;
    font-size: var(--app-text-md);
  }
  .caption {
    font-size: var(--app-text-sm);
    gap: 4px;
  }
  .title {
    font-size: var(--app-text-md);
  }
  .panel-head :deep(.t-input) {
    font-size: var(--app-text-md);
  }
  .panel-head :deep(.t-select__wrap) {
    min-width: 0;
  }

  .panels::before,
  .panels::after {
    width: calc(50% - 5px);
  }
  .panel-head {
    padding: 10px 12px;
  }
  .line {
    grid-template-columns: 16px minmax(0, 1fr);
    gap: 6px;
    padding-inline: 4px 8px;
    font-size: var(--app-text-md);
  }
  .line span {
    font-size: var(--app-text-xs);
  }
}
@media (max-width: 480px) {
  .caption > svg,
  .line span {
    display: none;
  }
  .line {
    display: block;
    padding-inline: 10px;
  }
  .panel-head {
    padding: 8px;
  }
  .panel-head :deep(.t-input) {
    padding-inline: 6px;
  }
  .caption,
  .block-meta {
    overflow-wrap: anywhere;
  }
  .block-pair {
    min-height: 200px;
  }
  .block-pair .caption {
    white-space: nowrap;
    overflow: hidden;
    display: block;
    text-overflow: ellipsis;
  }
  .review {
    gap: 12px;
  }
}
</style>
