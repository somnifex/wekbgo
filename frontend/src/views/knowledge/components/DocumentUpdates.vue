<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { MessagePlugin } from 'tdesign-vue-next'
import { ChevronDown, FileDiff, ListFilter, RefreshCw } from 'lucide-vue-next'
import { updatesApi, type UpdateRow } from '@/api/knowledge-base/documentUpdates'
import { hasBlockComparison } from '../documentDetection'
import DocumentReview from './DocumentReview.vue'

const props = defineProps<{
  kbId: string
  kb: any
  showTasks?: boolean
  folders: { path: string; name: string }[]
}>()
const emit = defineEmits<{ changed: [] }>()
const { t } = useI18n()
const label = (key: string) => t('updates.' + key)
const allowed = (key: string) => props.kb?.allowed_actions?.includes(key)
const editable = computed(() => allowed('content.edit'))
const tabs = computed(() => {
  if (!editable.value) return ['tasks']
  return allowed('task.view') ? ['pending', 'tasks', 'history'] : ['pending', 'history']
})
const tab = ref((props.showTasks && allowed('task.view')) || !editable.value ? 'tasks' : 'pending')
const expanded = ref(false)
const page = ref(1)
const filters = ref<Record<string, string>>({})
const rows = ref<UpdateRow[]>([])
const total = ref(0)
const selected = ref(new Map<string, UpdateRow>())
const loading = ref(false)
const busy = ref(false)
const review = ref<InstanceType<typeof DocumentReview>>()
const tasks = computed(() => tab.value === 'tasks')
const history = computed(() => tab.value === 'history')
const states = computed(() =>
  tasks.value
    ? ['waiting', 'running', 'completed', 'duplicate', 'failed', 'cancelled']
    : ['independent', 'ignored', 'merged', 'superseded'],
)
function taskStatus(row: UpdateRow) {
  const detail = row.error_message
  if (detail === 'partial_semantic') return label('partialSemantic')
  if (detail === 'text_only') return label('completed') + ' · ' + label('textOnly')
  if (detail === 'parse_failed') return label('parseFailed')
  if (detail === 'publish_failed') return label('publishFailed')
  return label(row.status)
}
const choices = computed(() => {
  const entries = [...selected.value.values()]
  if (!entries.length || history.value) return []
  if (tasks.value) {
    if (allowed('task.retry') && entries.every(canRetry)) return ['retry']
    if (allowed('task.cancel') && entries.every((r) => ['waiting', 'running'].includes(r.status)))
      return ['cancel']
    return []
  }
  const result = allowed('asset.upload') || entries.every((r) => r.match_type !== 'file') ? ['keep'] : []
  if (entries.every((r) => r.match_type === 'file' && !r.target_id)) result.push('ignore')
  if (entries.every((r) => r.match_type !== 'file')) result.push('redetect')
  return result
})
function canRetry(row: UpdateRow) {
  if (row.status !== 'failed') return false
  if (row.target_id) return editable.value && allowed('asset.upload')
  return row.error_message !== 'parse_failed' || allowed('asset.convert')
}
function eligible(r: UpdateRow) {
  return (
    !tasks.value ||
    (canRetry(r) && allowed('task.retry')) ||
    (['waiting', 'running'].includes(r.status) && allowed('task.cancel'))
  )
}
const selectable = computed(
  () => !history.value && (!tasks.value || allowed('task.retry') || allowed('task.cancel')),
)
const detail = ref('')
function rowDetails(r: UpdateRow) {
  return [
    ['document', r.file_name],
    ...(!tasks.value && r.target_name ? [['targetDocument', r.target_name]] : []),
    [tasks.value ? 'status' : 'kind', tasks.value ? taskStatus(r) : label(r.match_type!)],
    ['mode', label(r.mode)],
    [tasks.value ? 'threshold' : 'score', score(r)],
    [history.value ? 'processor' : 'actor', (history.value ? r.processor : r.actor) || '—'],
    [history.value ? 'processed' : 'created', new Date(r.processed_at || r.created_at).toLocaleString()],
  ]
}
function score(r: UpdateRow) {
  if (tasks.value) return r.mode === 'off' ? '—' : r.threshold + '%'
  return r.similarity == null ? '—' : Math.round(r.similarity) + '%'
}
const pageRows = computed(() => rows.value.filter(eligible))
const all = computed(() => pageRows.value.length > 0 && pageRows.value.every((r) => selected.value.has(r.id)))
function filterBatch(id: string) {
  filters.value.batch_id = id
  expanded.value = true
}
function selectRow(row: UpdateRow) {
  if (busy.value) return
  selected.value.clear()
  toggle(row, true)
}
function toggle(row: UpdateRow, value: boolean) {
  if (!value) selected.value.delete(row.id)
  else if (selected.value.size < 100) selected.value.set(row.id, row)
}
let seq = 0
async function load(silent = false) {
  const ticket = ++seq
  loading.value = true
  try {
    const params: Record<string, unknown> = { tab: tab.value, page: page.value }
    for (const [key, value] of Object.entries(filters.value)) {
      if (!value) continue
      if (key.endsWith('from') || key.endsWith('to')) {
        const date = new Date(value + 'T00:00:00')
        if (key.endsWith('to')) date.setDate(date.getDate() + 1)
        params[key] = date.toISOString()
      } else params[key] = value
    }
    const { data } = await updatesApi.list(props.kbId, params)
    if (seq !== ticket) return
    rows.value = data.items
    total.value = data.total
    if (!rows.value.length && page.value > 1) page.value--
  } catch {
    if (ticket === seq && !silent) {
      rows.value = []
      total.value = 0
      MessagePlugin.error(label('failed'))
    }
  } finally {
    if (seq === ticket) loading.value = false
  }
}
let delay: ReturnType<typeof setTimeout>
watch(
  filters,
  () => {
    selected.value.clear()
    seq++
    clearTimeout(delay)
    delay = setTimeout(() => {
      if (page.value === 1) void load()
      else page.value = 1
    }, 240)
  },
  { deep: true },
)
watch(tab, () => {
  rows.value = []
  filters.value = {}
})
watch(page, () => load())
watch(
  [page, tab, filters],
  () => {
    detail.value = ''
  },
  { deep: true },
)
let timer: ReturnType<typeof setInterval>
onMounted(() => {
  void load()
  timer = setInterval(() => {
    if (!document.hidden && !busy.value && !loading.value && !selected.value.size && !history.value)
      void load(true)
  }, 10000)
})
onUnmounted(() => {
  seq++
  clearTimeout(delay)
  clearInterval(timer)
})
function changed() {
  selected.value.clear()
  void load()
  emit('changed')
}
async function decide(action: string) {
  busy.value = true
  try {
    const items = [...selected.value.values()].map(({ id, revision }) => ({ id, revision }))
    const { data } = await updatesApi.resolve(props.kbId, action, items)
    for (const result of data) if (result.success) selected.value.delete(result.id)
    const failure = data.find((result: { success: boolean }) => !result.success)
    if (items.length === 1 && failure) MessagePlugin.warning(label(failure.error))
    else if (selected.value.size) MessagePlugin.warning(t('updates.partial', { count: selected.value.size }))
    else MessagePlugin.success(label('done'))
    await load()
    emit('changed')
  } catch {
    MessagePlugin.error(label('failed'))
  } finally {
    busy.value = false
  }
}
</script>

<template>
  <section class="updates" :aria-label="label('title')">
    <div class="tools">
      <t-radio-group v-if="tabs.length > 1" class="tabs" v-model="tab" :aria-label="label('title')" :disabled="busy" variant="default-filled">
        <t-radio-button v-for="key in tabs" :key="key" :value="key">{{ label(key) }}</t-radio-button>
      </t-radio-group>
      <strong v-else>{{ label('tasks') }}</strong>
      <span class="spacer" />
      <t-input v-model="filters.q" clearable :placeholder="label('search')" class="search" :disabled="busy" />
      <t-button :variant="expanded ? 'base' : 'outline'" theme="default" :aria-expanded="expanded" @click="expanded = !expanded"
        ><ListFilter :size="16" />{{ label('filter') }}</t-button
      >
      <t-button theme="default" variant="text" shape="square" :aria-label="label('refresh')" @click="load()"
        ><RefreshCw :size="16"
      /></t-button>
      <t-button v-if="editable" @click="review?.open('detect', [])"
        ><FileDiff :size="16" />{{ label('detect') }}</t-button
      >
    </div>
    <div v-if="expanded" class="filters">
      <t-select
        v-for="key in ['mode', ...(tasks ? [] : ['kind']), ...(tab === 'pending' ? [] : ['status'])]"
        :key="key"
        v-model="filters[key]"
        clearable
        :placeholder="label(key)"
      >
        <t-option
          v-for="v in key === 'mode'
            ? ['off', 'quick', 'deep']
            : key === 'kind'
              ? ['file', 'text', 'similar', ...(history ? ['manual'] : [])]
              : states"
          :key="v"
          :value="v"
          :label="label(v)"
        />
      </t-select>
      <t-select v-if="folders.length" v-model="filters.folder" clearable filterable :placeholder="label('folder')">
        <t-option v-for="f in folders" :key="f.path" :value="f.path" :label="f.path || f.name" />
      </t-select>
      <t-input
        v-for="key in ['extension', 'actor', 'batch_id', ...(history ? ['processor'] : [])]"
        :key="key"
        v-model="filters[key]"
        clearable
        :placeholder="label(key)"
      />
      <template v-if="!tasks"
        ><t-input
          v-for="key in ['min', 'max']"
          :key="key"
          v-model="filters[key]"
          type="number"
          :placeholder="label(key)"
      /></template>
      <t-date-picker
        v-for="key in ['from', 'to', 'detected_from', 'detected_to']"
        :key="key"
        v-model="filters[key]"
        clearable
        :placeholder="label(key)"
      />
      <t-button theme="default" variant="text" @click="filters = {}">{{ label('reset') }}</t-button>
    </div>
    <div v-if="selected.size" class="selection">
      <span>{{ selected.size }} / 100</span>
      <t-button v-for="action in choices" :key="action" :loading="busy" size="small"
        :theme="action === 'cancel' ? 'danger' : 'default'" variant="outline" @click="decide(action)">{{
        label(action)
      }}</t-button>
      <t-button variant="text" theme="default" size="small" :disabled="busy" @click="selected.clear()">{{
        label('clear')
      }}</t-button>
    </div>
    <div class="results" :aria-busy="loading">
      <table>
        <thead>
          <tr>
            <th class="check" v-if="selectable">
              <t-checkbox
                :checked="all"
                :disabled="busy || !pageRows.length"
                :aria-label="label('page')"
                @change="(v: unknown) => pageRows.forEach((r) => toggle(r, Boolean(v)))"
              />
            </th>
            <th>{{ label('document') }}</th>
            <th class="extra" v-if="!tasks">{{ label('targetDocument') }}</th>
            <th class="result">{{ label(tasks ? 'status' : 'kind') }}</th>
            <th class="extra">{{ label('mode') }}</th>
            <th class="extra">{{ label(tasks ? 'threshold' : 'score') }}</th>
            <th class="extra">{{ label(history ? 'processor' : 'actor') }}</th>
            <th class="extra">{{ label(history ? 'processed' : 'created') }}</th>
            <th>{{ label(history ? 'status' : 'action') }}</th>
          </tr>
        </thead>
        <tbody>
          <template v-for="r in rows" :key="r.id"
            ><tr>
              <td v-if="selectable" class="check">
                <t-checkbox
                  :aria-label="r.file_name"
                  :checked="selected.has(r.id)"
                  :disabled="busy || !eligible(r) || (!selected.has(r.id) && selected.size >= 100)"
                  @change="(v: unknown) => toggle(r, Boolean(v))"
                />
              </td>
              <td class="name">
                <button
                  type="button"
                  :aria-expanded="detail === r.id"
                  :title="r.file_name"
                  @click="detail = detail === r.id ? '' : r.id"
                >
                  <ChevronDown :size="14" aria-hidden="true" /><span>{{ r.file_name }}</span>
                </button>
              </td>
              <td v-if="!tasks" class="extra target">
                <span :title="r.target_name">{{ r.target_name || '—' }}</span>
              </td>
              <td class="result">{{ tasks ? taskStatus(r) : label(r.match_type!) }}</td>
              <td class="extra">{{ label(r.mode) }}</td>
              <td class="extra">{{ score(r) }}</td>
              <td class="extra actor">
                <span :title="history ? r.processor : r.actor">{{
                  (history ? r.processor : r.actor) || '—'
                }}</span>
              </td>
              <td class="extra">{{ new Date(r.processed_at || r.created_at).toLocaleString() }}</td>
              <td v-if="history">{{ label(r.status) }}</td>
              <td v-else-if="tasks">
                <t-link theme="primary" :title="r.batch_id" @click="filterBatch(r.batch_id)">{{
                  label('batch_id')
                }}</t-link>
              </td>
              <td
                v-else-if="
                  r.match_type !== 'file' &&
                  allowed('content.view') &&
                  (hasBlockComparison(r) || allowed('content.delete'))
                "
              >
                <t-link theme="primary" @click="review?.open('merge', [r.knowledge_id], r, rows)">{{
                  label(hasBlockComparison(r) ? 'compareBlocks' : 'mergeAction')
                }}</t-link>
              </td>
              <td v-else>
                <t-link theme="primary" @click="selectRow(r)">{{ label('select') }}</t-link>
              </td>
            </tr>
            <tr v-if="detail === r.id">
              <td :colspan="(tasks ? 7 : 8) + Number(selectable)">
                <dl :aria-label="label('details')">
                  <template v-for="[key, value] in rowDetails(r)" :key="key">
                    <dt>{{ label(key) }}</dt>
                    <dd>{{ value }}</dd>
                  </template>
                </dl>
              </td>
            </tr>
          </template>
        </tbody>
      </table>
      <t-empty v-if="!rows.length && !loading" :title="label('empty')" />
    </div>
    <t-pagination
      v-model:current="page"
      :show-jumper="false"
      :total="total"
      :page-size="20"
      :show-page-size="false"
    />
    <DocumentReview
      ref="review"
      :kb-id="kbId"
      :kb="kb"
      :folders="folders"
      @changed="changed"
      @tasks="tab = tabs.includes('tasks') ? 'tasks' : 'pending'"
    />
  </section>
</template>

<style scoped>
.updates {
  container-type: inline-size;
  overflow: auto;
  display: flex;
  flex-direction: column;
  gap: 16px;
  min-height: 0;
  flex: 1;
  min-width: 0;
  padding: 16px 24px 22px;
  color: var(--td-text-color-primary);
}
.tools,
.selection {
  display: flex;
  flex-wrap: wrap;
  gap: 10px;
  align-items: center;
}
.spacer {
  flex: 1;
}
.filters {
  display: grid;
  max-height: 32vh;
  overflow: auto;
  gap: 10px;
  grid-template-columns: repeat(auto-fit, minmax(155px, 1fr));
}
.filters :deep(.t-date-picker) {
  width: 100%;
}
.results {
  overflow: auto;
  flex: 1;
  min-height: 150px;
}
table {
  width: 100%;
  border-collapse: collapse;
  font-size: var(--app-text-base);
  white-space: nowrap;
  text-align: left;
  font-variant-numeric: tabular-nums;
}
th,
td {
  padding: 14px 10px;
  border-bottom: 1px solid var(--td-component-stroke);
}
th {
  position: sticky;
  top: 0;
  z-index: 1;
  background: var(--td-bg-color-container);
  color: var(--td-text-color-secondary);
  font-weight: 500;
}
tbody tr:hover {
  background: var(--td-bg-color-container-hover);
}
.name,
.target {
  width: 23%;
  max-width: 0;
}
.check + th,
th:first-child:not(.check) {
  padding-left: 30px;
}
.actor {
  max-width: 100px;
}
.name button {
  display: flex;
  width: 100%;
  align-items: center;
  gap: 6px;
  padding: 0;
  border: 0;
  background: none;
  cursor: pointer;
  text-align: start;
  color: inherit;
  font: inherit;
}
.name svg {
  flex: none;
  color: var(--td-text-color-secondary);
  transform: rotate(-90deg);
}
.name [aria-expanded='true'] svg {
  transform: none;
}
.name span,
.extra span {
  display: block;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
strong,
.name {
  font-weight: 500;
}
.target,
.actor,
dt {
  color: var(--td-text-color-secondary);
}
dl {
  margin: 0;
  display: grid;
  gap: 10px 20px;
  grid-template-columns: minmax(0, max-content) minmax(50%, 1fr);
  white-space: normal;
  overflow-wrap: anywhere;
  line-height: 1.6;
}
dd {
  margin: 0;
}
.check {
  width: 20px;
}
.search {
  width: 190px;
}
.tabs {
  max-width: 100%;
  overflow-x: auto;
  flex: none;
}
@container (max-width: 1000px) {
  .extra {
    display: none;
  }
  .name {
    width: 60%;
  }
  .tabs {
    width: fit-content;
  }
  .tools {
    gap: 8px;
  }
  .tools :deep(.t-radio-button) {
    flex: none;
  }
}
@container (max-width: 740px) {
  .tools {
    display: grid;
    grid-template-columns: minmax(0, 1fr) auto auto;
  }
  .tabs,
  .tools > strong {
    grid-column: 1/-1;
    justify-self: start;
  }
  .spacer {
    display: none;
  }
  .search {
    width: 100%;
    min-width: 0;
  }
  .tools > :deep(.t-button--theme-primary) {
    grid-column: 1/-1;
  }
  th,
  td {
    padding: 12px 6px;
  }
  .name {
    width: 42%;
  }
  .result,
  td:last-child {
    white-space: normal;
    overflow-wrap: anywhere;
    line-height: 1.55;
  }
  .result {
    width: 25%;
  }
  .check + th,
  th:first-child:not(.check) {
    padding-left: 26px;
  }
}
@container (max-width: 410px) {
  .tools .tabs {
    width: 100%;
    display: grid;
    grid-auto-flow: column;
    grid-auto-columns: minmax(max-content, 1fr);
    :deep(.t-radio-button) { padding-inline: var(--app-space-2); text-align: center; }
  }
  .result {
    display: none;
  }
  .name {
    width: 62%;
  }
  td:last-child {
    text-align: end;
    overflow-wrap: normal;
  }
  th:last-child {
    text-align: end;
  }
}
@media (max-width: 720px) {
  .updates {
    padding: 12px;
  }
}
</style>
