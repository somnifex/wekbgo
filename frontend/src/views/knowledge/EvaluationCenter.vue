<script setup lang="ts">
import { computed, watch, onMounted, onUnmounted, ref } from 'vue'
import { del, get, patch, post, postUpload } from '@/utils/request'
import { MessagePlugin } from 'tdesign-vue-next'
import {
  Plus,
  Upload,
  Play,
  RefreshCw,
  Archive,
  ChartNoAxesCombined,
  GitCompareArrows,
  ListPlus,
} from 'lucide-vue-next'
import EmptyState from '@/components/EmptyState.vue'
import RetrievalOptions from './RetrievalOptions.vue'
import RetrievalAnswer from './RetrievalAnswer.vue'
import RetrievalMetrics from './RetrievalMetrics.vue'
import { kinds, stateLabel, modes, taskTheme, type Metrics } from './retrievalDisplay'
const modal = ref('')
const picker = ref<HTMLInputElement>()
const file = ref<File>()
const noAnswer = ref(false)
const version = ref(0)
const versions = ref<Dataset[]>([])
const count = ref(0)
const strategy = ref('')
const props = defineProps<{ kbId: string; actions: string[] }>()
const root = '/api/v1/knowledge-bases/' + encodeURIComponent(props.kbId) + '/evaluations'
interface Dataset {
  id: string
  name: string
  version: number
}
interface Run {
  id: string
  dataset_id: string
  corpus: string
  version: number
  state: string
  total: number
  finished: number
  created: number
}
interface Summary {
  coverage: number
  metrics: Record<string, Metrics>
  stats: Record<string, number>
}
const sets = ref<Dataset[]>([])
const runs = ref<Run[]>([])
const selected = ref('')
const current = computed(() => sets.value.find((d) => d.id === selected.value))
const chosen = ref<string[]>([])
const mode = ref('auto')
const rerank = ref(false)
const hops = ref(2)
const name = ref('')
const query = ref('')
const kind = ref('document')
const expected = ref<string[]>([])
const pending = ref(false)
const summaries = ref<Record<string, Summary>>({})
const comparison = ref('')
const answers = ref<
  {
    position: number
    kind: string
    state: string
    ms: number
    ids?: string[]
    metrics?: Record<string, Metrics>
    no_answer: boolean
    degraded: boolean
    truncated: boolean
  }[]
>([])
const manage = computed(() => props.actions.includes('evaluation.dataset.manage'))
const base = () => root + '/datasets/' + selected.value
const taskName = (r: Run) =>
  (sets.value.find((s) => s.id === r.dataset_id)?.name || '已归档评测集') + ' · v' + r.version
function reportName(id: string) {
  const r = runs.value.find((row) => row.id === id)
  return r ? taskName(r) + ' · ' + new Date(r.created).toLocaleString() : ''
}
function selectable(row: Run) {
  const first = runs.value.find((r) => r.id === chosen.value[0])
  return (
    row.state === 'completed' &&
    (!first ||
      chosen.value.includes(row.id) ||
      (chosen.value.length < 2 &&
        first.dataset_id === row.dataset_id &&
        first.version === row.version &&
        first.corpus === row.corpus))
  )
}
function selectRun(id: string) {
  chosen.value = chosen.value.includes(id) ? chosen.value.filter((key) => key !== id) : [...chosen.value, id]
}
watch([() => current.value?.id, () => current.value?.version], async (_, __, cleanup) => {
  let stale = false
  cleanup(() => {
    stale = true
  })
  versions.value = []
  version.value = current.value?.version || 0
  if (!current.value) return
  try {
    const { data } = await get(base() + '/versions')
    if (!stale) versions.value = data
  } catch {
    MessagePlugin.error('加载评测集版本失败')
  }
})
watch([selected, version], async (_, __, cleanup) => {
  let stale = false
  cleanup(() => {
    stale = true
  })
  count.value = 0
  if (!version.value || !selected.value) return
  try {
    const { data } = await get(base() + '?version=' + version.value)
    if (!stale) count.value = data.items?.length || 0
  } catch {
    MessagePlugin.error('加载题目失败')
  }
})
async function refresh() {
  const [ds, rs] = await Promise.all([get(root + '/datasets'), get(root + '/runs')])
  sets.value = ds.data
  runs.value = rs.data
  chosen.value = chosen.value.filter((id) => runs.value.some((r) => r.id === id))
  if (!current.value) selected.value = sets.value[0]?.id || ''
}
async function submit(fn: () => Promise<void>) {
  if (pending.value) return
  pending.value = true
  try {
    await fn()
    await refresh()
  } catch {
    MessagePlugin.error('操作失败，请核对评测版本、标注及权限')
  } finally {
    pending.value = false
  }
}
function create() {
  return submit(async () => {
    const res = await post(root + '/datasets', { name: name.value.trim(), items: [] })
    selected.value = res.data.id
    name.value = ''
    modal.value = ''
  })
}
function upload(event: Event) {
  const input = event.target as HTMLInputElement
  file.value = input.files?.[0]
  input.value = ''
  if (file.value) modal.value = 'import'
}
function importFile() {
  if (!file.value) return
  const data = new FormData()
  data.append('file', file.value)
  return submit(async () => {
    await postUpload(base() + '/import', data)
    modal.value = ''
  })
}
function add() {
  return submit(async () => {
    const url = base()
    const { data } = await get(url)
    const ids = noAnswer.value ? [] : expected.value
    const item = {
      search: { query: query.value.trim() },
      kind: kind.value,
      expected: ids,
      no_answer: ids.length === 0,
    }
    await patch(url, { version: data.version, items: [...(data.items || []), item] })
    query.value = ''
    expected.value = []
    noAnswer.value = false
    modal.value = ''
  })
}
function run() {
  return submit(async () => {
    await post(root + '/runs', {
      dataset_id: selected.value,
      version: version.value,
      search: { mode: mode.value, rerank: { enabled: rerank.value }, graph: { max_hops: hops.value } },
    })
  })
}
function report(id: string) {
  return submit(async () => {
    const { data } = await get(root + '/runs/' + id)
    summaries.value = { [id]: data.summary }
    answers.value = data.items || []
    comparison.value = ''
    strategy.value = modes[data.search.mode]
    modal.value = 'report'
  })
}
function compare() {
  return submit(async () => {
    const { data } = await post(root + '/compare', { run_ids: chosen.value })
    summaries.value = data.reports
    answers.value = []
    comparison.value = '共同有效题 ' + data.included + ' · 排除 ' + data.excluded
    strategy.value = ''
    modal.value = 'report'
  })
}
function download(id: string) {
  return submit(async () => {
    const { data } = await get(root + '/runs/' + id + '/export')
    const href = URL.createObjectURL(new Blob([JSON.stringify(data, null, 2)], { type: 'application/json' }))
    const link = document.createElement('a')
    link.href = href
    link.download = 'evaluation-' + id + '.json'
    link.click()
    setTimeout(() => URL.revokeObjectURL(href), 1000)
  })
}
let timer: ReturnType<typeof setInterval>
onMounted(() => {
  void submit(async () => {})
  timer = setInterval(() => {
    if (!pending.value && runs.value.some((r) => ['pending', 'running'].includes(r.state)))
      void submit(async () => {})
  }, 3000)
})
onUnmounted(() => clearInterval(timer))
</script>
<template>
  <section class="evaluation retrieval-panel">
    <header class="retrieval-header">
      <h3 class="retrieval-title">检索评测</h3>
      <t-button v-if="manage" variant="outline" @click="modal = 'create'"
        ><Plus :size="16" />新建评测集</t-button
      >
    </header>
    <div v-if="current" class="retrieval-stack">
      <div class="retrieval-line">
        <t-select
          v-model="selected"
          filterable
          class="dataset"
          aria-label="选择评测集"
          :disabled="pending"
          data-testid="dataset"
          ><t-option v-for="s in sets" :key="s.id" :label="s.name" :value="s.id"
        /></t-select>
        <t-select v-model="version" style="width: 100px" aria-label="评测集版本" data-testid="version"
          ><t-option v-for="v in versions" :key="v.version" :label="'v' + v.version" :value="v.version"
        /></t-select>
        <span class="retrieval-muted">{{ count }} 题</span>
        <div v-if="manage" class="retrieval-actions">
          <template v-if="version === current.version">
            <t-button variant="text" theme="default" @click="modal = 'add'"
              ><ListPlus :size="16" />添加题目</t-button
            >
            <t-button theme="default" variant="text" @click="picker?.click()"
              ><Upload :size="16" />导入新版本</t-button
            >
            <input type="file" hidden ref="picker" accept=".csv,.xlsx,.jsonl" @change="upload" />
          </template>
          <t-popconfirm
            content="归档整个评测集并保留报告？"
            @confirm="
              submit(async () => {
                await del(base())
              })
            "
            ><t-button theme="default" variant="text"><Archive :size="16" />归档</t-button></t-popconfirm
          >
        </div>
      </div>
      <RetrievalOptions
        v-if="actions.includes('evaluation.run')"
        v-model:mode="mode"
        v-model:rerank="rerank"
        v-model:hops="hops"
      >
        <t-button :disabled="pending || !count" @click="run" class="run"
          ><Play :size="16" />执行评测</t-button
        >
      </RetrievalOptions>
    </div>
    <section v-if="current || runs.length" class="retrieval-section">
      <div class="retrieval-header">
        <h3 class="retrieval-title">评测任务</h3>
        <div class="retrieval-actions">
          <t-button variant="text" theme="default" :loading="pending" @click="submit(async () => {})"
            ><RefreshCw :size="15" />刷新</t-button
          >
          <t-button variant="outline" :disabled="chosen.length !== 2 || pending" @click="compare"
            ><GitCompareArrows :size="16" />对比任务{{
              chosen.length ? ' (' + chosen.length + '/2)' : ''
            }}</t-button
          >
        </div>
      </div>
      <div v-if="runs.length" class="task-list">
        <div class="task-head">
          <span>评测集</span><span>运行时间</span><span>状态</span><span>进度</span><span>操作</span>
        </div>
        <div
          v-for="r in runs"
          :key="r.id"
          class="task"
          :data-testid="'task-' + r.id"
          :class="{ selected: chosen.includes(r.id) }"
        >
          <div class="task-name">
            <t-checkbox
              :checked="chosen.includes(r.id)"
              :disabled="!selectable(r)"
              :aria-label="'选择 ' + taskName(r)"
              @change="selectRun(r.id)"
            /><strong>{{ taskName(r) }}</strong>
          </div>
          <time>{{ new Date(r.created).toLocaleString() }}</time>
          <t-tag variant="light" :theme="taskTheme(r.state)">{{ stateLabel(r.state) }}</t-tag><span
            >{{ r.finished }} / {{ r.total }}</span
          >
          <div class="retrieval-actions">
            <t-button theme="primary" variant="text" size="small" @click="report(r.id)">查看报告</t-button>
            <t-button
              v-if="actions.includes('evaluation.export')"
              theme="default"
              variant="text"
              size="small"
              @click="download(r.id)"
              >导出</t-button
            >
            <t-button
              v-if="actions.includes('evaluation.manage') && ['pending', 'running'].includes(r.state)"
              theme="danger"
              variant="text"
              size="small"
              @click="
                submit(async () => {
                  await post(root + '/runs/' + r.id + '/cancel')
                })
              "
              >取消</t-button
            >
          </div>
        </div>
      </div>
    </section>
    <EmptyState v-if="!runs.length && !pending" :title="current ? '暂无评测任务' : '暂无评测集'"
      ><template #icon><ChartNoAxesCombined :size="26" /></template
    ></EmptyState>
    <t-dialog
      attach="body"
      :visible="modal === 'create'"
      header="新建评测集"
      width="min(440px,94vw)"
      :confirm-btn="{ content: '创建', disabled: !name.trim() || pending }"
      @close="modal = ''"
      @confirm="create"
      ><label class="retrieval-field"
        >评测集名称<t-input
          v-model="name"
          placeholder="输入评测集名称"
          @enter="name.trim() && create()" /></label
    ></t-dialog>
    <t-dialog
      attach="body"
      :visible="modal === 'add'"
      header="添加题目"
      width="min(580px,94vw)"
      :confirm-btn="{
        content: '添加',
        disabled: pending || !query.trim() || (!noAnswer && !expected.length),
      }"
      @close="modal = ''"
      @confirm="add"
      ><div class="retrieval-stack">
        <label class="retrieval-field">测试问题<t-input v-model="query" placeholder="输入测试问题" /></label
        ><RetrievalAnswer
          v-model:kind="kind"
          v-model:expected="expected"
          v-model:no-answer="noAnswer"
          :kb-id="kbId"
        /></div
    ></t-dialog>
    <t-dialog
      attach="body"
      :visible="modal === 'import'"
      header="导入新版本"
      width="min(440px,94vw)"
      :confirm-btn="{ content: '导入', disabled: pending }"
      @close="modal = ''"
      @confirm="importFile"
      >使用 {{ file?.name }} 替换新版本中的全部题目？</t-dialog
    >
    <t-dialog
      attach="body"
      :visible="modal === 'report'"
      dialog-class-name="retrieval-detail-dialog"
      placement="center"
      :header="comparison ? '任务对比' : '评测报告'"
      width="min(900px,94vw)"
      :footer="false"
      @close="modal = ''"
    >
      <div class="retrieval-stack report" data-testid="report">
        <div v-if="comparison">{{ comparison }}</div>
        <article v-for="(summary, id) in summaries" :key="id" class="retrieval-stack">
          <div class="retrieval-header">
            <strong>{{ reportName(String(id)) }}　{{ strategy }}</strong
            ><strong>有效覆盖率 {{ (summary.coverage * 100).toFixed(1) }}%</strong>
          </div>
          <div class="retrieval-line retrieval-muted">
            <span v-for="(n, key) in summary.stats" :key="key"
              >{{ stateLabel(String(key)) }} {{ n }}{{ String(key).endsWith('_ms') ? ' ms' : '' }}</span
            >
          </div>
          <RetrievalMetrics v-if="Object.keys(summary.metrics).length" :metrics="summary.metrics" />
        </article>
        <details v-if="answers.length">
          <summary>逐题结果</summary>
          <details v-for="a in answers" :key="a.position">
            <summary>
              <span class="answer-row">
                <span>第 {{ a.position + 1 }} 题</span>
                <span>{{ a.no_answer ? '无答案' : kinds[a.kind] || '其他' }}</span>
                <span class="answer-status">
                  <t-tag variant="light" :theme="taskTheme(a.state)">{{ stateLabel(a.state) }}</t-tag>
                  <t-tag v-if="a.degraded" theme="warning" variant="light">已降级</t-tag>
                  <t-tag v-if="a.truncated" theme="warning" variant="light">已截断</t-tag>
                </span>
                <span>{{ a.ms }} ms</span><span>召回 {{ a.ids?.length || 0 }} 条</span>
              </span>
            </summary>
            <RetrievalMetrics v-if="a.metrics" :metrics="a.metrics" :no-answer="a.no_answer" />
          </details>
        </details>
      </div>
    </t-dialog>
  </section>
</template>
<style scoped lang="less">
@import './retrieval.less';
.dataset {
  flex: 1 1 205px;
  max-width: 360px;
  min-width: 0;
}
.run {
  margin-left: auto;
}
.task,
.task-head {
  display: grid;
  grid-template-columns: minmax(150px, 1fr) 175px 86px 78px 172px;
  align-items: center;
  gap: 12px;
  padding: 14px 12px;
  border-bottom: 1px solid var(--td-component-stroke);
  font-variant-numeric: tabular-nums;
}
.task-head {
  padding-block: 10px;
  background: var(--td-bg-color-secondarycontainer);
  border-radius: var(--app-radius-md) var(--app-radius-md) 0 0;
}
.task-head,
time {
  color: var(--td-text-color-secondary);
}
.task-head :last-child {
  padding-left: 8px;
}
.task .retrieval-actions {
  justify-content: flex-start;
  gap: 0;
}
.task:hover {
  background: var(--td-bg-color-container-hover);
}
.task.selected {
  background: var(--td-brand-color-light);
}
.task-name {
  display: flex;
  align-items: center;
  gap: 8px;
}
.task-name strong {
  font-weight: 500;
}
.task > :deep(.t-tag) { justify-self: start; }
.answer-row {
  display: inline-grid;
  vertical-align: middle;
  width: calc(100% - 24px);
  grid-template-columns: 84px 100px minmax(0, 1fr) auto 110px;
  align-items: center;
  gap: var(--app-space-2);
  font-variant-numeric: tabular-nums;
  > :first-child { color: var(--td-text-color-primary); }
  > :last-child { text-align: end; }
}
.answer-status { display: flex; gap: var(--app-space-1); flex-wrap: wrap; }
.report details details { border-top: 1px solid var(--td-component-stroke); }
@media (max-width: 720px) {
  .answer-row {
    grid-template-columns: auto 1fr auto;
    .answer-status { grid-column: 1 / 3; grid-row: 2; }
    > :nth-child(4) { grid-column: 3; grid-row: 1; text-align: end; }
    > :last-child { grid-row: 2; grid-column: 3; }
  }
}
.report {
  max-height: min(65dvh, 100dvh - 144px);
  overflow: auto;
}
.report .retrieval-header {
  margin-bottom: 0;
}
.report strong {
  color: var(--td-text-color-primary);
}
summary {
  cursor: pointer;
  padding-block: 8px;
}
@container (max-width:760px) {
  .task-head {
    display: none;
  }
  .task {
    grid-template-columns: minmax(0, 1fr) 78px 70px;
    padding: 12px 0;
    gap: 10px;
  }
  .task-name {
    grid-row: 1;
    grid-column: 1/-1;
  }
  .task .retrieval-actions {
    grid-column: 1/-1;
  }
  .run {
    margin-left: 0;
  }
}
@container (max-width: 350px) {
  .task { grid-template-columns: 90px minmax(0, 1fr); }
  .task time { grid-column: 1 / -1; }
}
</style>
