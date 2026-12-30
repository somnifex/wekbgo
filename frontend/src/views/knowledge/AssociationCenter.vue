<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref } from 'vue'
import { MessagePlugin } from 'tdesign-vue-next'
import { Check, ChevronDown, ChevronLeft, ChevronRight, History, Network, RefreshCw, Workflow, X } from 'lucide-vue-next'
import EmptyState from '@/components/EmptyState.vue'
import { taskTheme } from './retrievalDisplay'
import {
  associationAPI,
  type Build,
  type BuildItem,
  type BuildStatus,
  type Candidate,
} from '@/api/associations'
const props = defineProps<{ kbId: string; actions: string[] }>()
const api = associationAPI(props.kbId)
const status = ref<BuildStatus>()
const runs = ref<Build[]>([]),
  candidates = ref<Candidate[]>([]),
  items = ref<BuildItem[]>([])
const selected = ref<string[]>([]),
  tab = ref('history'),
  busy = ref(false),
  failed = ref(false)
const nextRun = ref(''),
  nextCandidate = ref(''),
  nextItem = ref(''),
  detail = ref<Build>(),
  confirm = ref('')
const labels: Record<string, string> = {
  wiki: 'Wiki',
  graph: '知识图谱',
  incremental: '更新关联',
  full: '全部重建',
  repair_links: '重建 Wiki 链接',
  repair_structure: '修复 Wiki 目录',
  index: '重建 Wiki 检索索引',
  pending: '等待中',
  running: '进行中',
  canceling: '取消中',
  canceled: '已取消',
  permission_revoked: '权限已变更',
  succeeded: '已完成',
  partial: '部分完成',
  failed: '失败',
  blocked: '待处理',
  conflict: '需复核',
  mapped: '等待发布',
  publish: '发布页面',
  match: '实体匹配',
  vector: '页面向量',
  input_changed: '来源已变更',
  manual_page: '保留人工编辑',
  page_failed: '页面发布失败',
  source_limit: '来源数量超限',
  source_unavailable: '来源不可用',
  graph_not_ready: '图谱尚未就绪',
  document_not_ready: '文档尚未就绪',
  embedding_failed: '向量生成失败',
  dimension_mismatch: '向量维度不匹配',
  wiki_extraction_failed: '内容提取失败',
  wiki_generation_failed: '页面生成失败',
  wiki_model_unavailable: '模型不可用',
  empty_page: '页面为空',
  graph_unavailable: '图谱不可用',
  graph_read_failed: '图谱读取失败',
  candidate_limit: '候选数量已达上限',
  invalid_embedding: '向量格式错误',
}
const formatTime = (ms: number) =>
  new Date(ms).toLocaleString(undefined, { dateStyle: 'short', timeStyle: 'short' })
const wiki = computed(() => status.value?.can_wiki && status.value.wiki_enabled)
const graph = computed(() => status.value?.can_graph && status.value.graph_enabled)
const locked = computed(() => busy.value || !!status.value?.current || status.value?.migration_blocked)
const options = computed(() => [
  { content: labels.full, value: 'full', disabled: !selected.value.length },
  ...(status.value?.can_index && status.value.wiki_enabled
    ? [{ content: labels.index, value: 'index', disabled: !status.value.embedding_configured }]
    : []),
  ...(wiki.value
    ? ['repair_links', 'repair_structure'].map((value) => ({ content: labels[value], value }))
    : []),
])
let timer: ReturnType<typeof setTimeout> | undefined,
  disposed = false,
  epoch = 0
async function refresh() {
  clearTimeout(timer)
  const current = ++epoch
  try {
    const [data, history] = await Promise.all([api.status(), api.history()])
    if (disposed || current !== epoch) return
    const first = !status.value
    status.value = data
    const available = [...(wiki.value ? ['wiki'] : []), ...(graph.value ? ['graph'] : [])]
    selected.value = first ? available : selected.value.filter((target) => available.includes(target))
    runs.value = history.runs
    nextRun.value = history.next
    if (!data.graph_enabled || data.pending_candidates === undefined) {
      candidates.value = []
      tab.value = 'history'
    }
    if (tab.value === 'review') await loadCandidates()
    if (detail.value) {
      detail.value = history.runs.find(run => run.id === detail.value?.id) ?? detail.value
      if (!detailBusy.value) await readPage(cursors.value, true)
    }
    failed.value = false
  } catch {
    failed.value = true
  } finally {
    if (!disposed && current === epoch && (status.value?.current || failed.value))
      timer = setTimeout(refresh, failed.value ? 10000 : 2500)
  }
}
async function loadCandidates(cursor = '') {
  const data = await api.candidates(cursor)
  candidates.value = cursor ? [...candidates.value, ...data.items] : data.items
  nextCandidate.value = data.next
}
async function loadHistory() {
  const data = await api.history(nextRun.value)
  runs.value.push(...data.runs)
  nextRun.value = data.next
}
// 接口按游标返回一页。轮询只更新当前页，翻页成功后再切换游标和滚动位置。
const cursors = ref<string[]>([''])
const detailBusy = ref(false)
const detailFailed = ref(false)
const compact = ref(false)
const narrow = window.matchMedia('(max-width: 600px)')
function resizeDetails() { compact.value = narrow.matches }
const columns = computed(() => [
  { colKey: 'title', title: '名称' },
  ...(compact.value ? [] : [{ colKey: 'kind', title: '任务类型', width: 150 }]),
  { colKey: 'state', title: '状态', width: compact.value ? 102 : 120, align: 'center' as const },
])
let detailRequest = 0
function openDetails(run: Build) {
  detail.value = run
  resizeDetails()
  narrow.addEventListener('change', resizeDetails)
  void readPage([''])
}
function closeDetails() {
  ++detailRequest
  narrow.removeEventListener('change', resizeDetails)
  detail.value = undefined
  items.value = []
  cursors.value = ['']
  nextItem.value = ''
  detailFailed.value = false
  detailBusy.value = false
}
async function readPage(target: string[], silent = false) {
  if (!detail.value) return
  const request = ++detailRequest
  if (!silent) detailBusy.value = true
  try {
    const data = await api.items(detail.value.id, target[target.length - 1])
    if (request !== detailRequest) return
    items.value = data.items
    nextItem.value = data.next
    cursors.value = target
    detailFailed.value = false
  } catch {
    if (request !== detailRequest) return
    detailFailed.value = true
    items.value = []
    nextItem.value = ''
    cursors.value = target
  } finally {
    if (request === detailRequest) detailBusy.value = false
  }
}
async function action(fn: () => Promise<unknown>, reload = true) {
  if (busy.value) return
  busy.value = true
  try {
    await fn()
    confirm.value = ''
  } catch {
    MessagePlugin.error('操作失败，请检查权限和任务状态')
  } finally {
    busy.value = false
    if (reload) await refresh()
  }
}
function start(mode: string) {
  void action(() => api.start(mode, mode === 'incremental' || mode === 'full' ? selected.value : ['wiki']))
}
function switchTab(value: string) {
  tab.value = value
  if (value === 'review') void action(() => loadCandidates(), false)
}
onMounted(refresh)
onUnmounted(() => {
  disposed = true
  closeDetails()
  clearTimeout(timer)
})
</script>
<template>
  <section class="retrieval-panel" data-testid="association-center">
    <header class="retrieval-header">
      <h2 class="retrieval-title"><Workflow :size="20" />跨文件关联</h2>
      <div class="retrieval-actions">
        <t-button variant="text" shape="square" aria-label="刷新" @click="refresh"
          ><RefreshCw :size="16"
        /></t-button>
        <template v-if="status && (status.can_wiki || status.can_graph || status.can_index)">
          <t-button theme="primary" :disabled="locked || !selected.length" @click="start('incremental')"
            >更新关联</t-button
          >
          <t-dropdown
            max-column-width="100%"
            :options="options"
            placement="bottom-right"
            trigger="click"
            :disabled="locked"
            @click="(item: any) => (confirm = String(item.value))"
            ><t-button variant="outline" :disabled="locked" aria-label="更多构建操作"
              >更多<ChevronDown :size="14" /></t-button
          ></t-dropdown>
        </template>
      </div>
    </header>
    <t-alert v-if="failed" theme="error" message="加载失败，请刷新" />
    <template v-if="status">
      <t-alert v-if="status.migration_blocked" theme="warning" message="历史任务待核对" />
      <div class="retrieval-line scope">
        <t-checkbox-group v-model="selected">
          <t-checkbox value="wiki" :disabled="!wiki"
            >Wiki {{ status.wiki_enabled ? status.wiki_pending : '未启用' }}</t-checkbox
          >
          <t-checkbox value="graph" :disabled="!graph"
            >知识图谱 {{ status.graph_enabled ? status.graph_pending : '未启用' }}</t-checkbox
          >
        </t-checkbox-group>
        <span>待处理 {{ status.pending_files }} 份文件</span>
        <span v-if="status.graph_enabled && status.blocked_graph">待抽取 {{ status.blocked_graph }} 份</span>
        <span v-if="status.wiki_enabled && status.missing_vectors !== undefined">{{
          status.embedding_configured ? '待索引 ' + status.missing_vectors + ' 页' : '未配置嵌入模型'
        }}</span>
        <span v-if="status.last_completed">最近完成 {{ formatTime(status.last_completed) }}</span>
      </div>
      <t-radio-group v-if="status.pending_candidates !== undefined && status.graph_enabled"
        :value="tab" variant="default-filled" aria-label="跨文档关联" @change="(value: unknown) => switchTab(String(value))">
        <t-radio-button value="history">构建记录</t-radio-button>
        <t-radio-button value="review">待确认实体 {{ status.pending_candidates }}</t-radio-button>
      </t-radio-group>
      <strong v-else>构建记录</strong>
      <div v-if="tab === 'history'" aria-live="polite">
        <article v-for="run in runs" :key="run.id" class="build-run">
          <div>
            <strong>{{ labels[run.mode] }}</strong> ·
            {{
              run.targets
                .split(',')
                .map((t) => labels[t])
                .join('、')
            }}
            <div class="muted">{{ formatTime(run.created) }}</div>
          </div>
          <div>
            <div class="run-progress">
              <t-tag size="small" variant="light" :theme="taskTheme(run.state)">{{ labels[run.state] || '未知状态' }}</t-tag>
              <span>{{ run.finished + run.failed }} / {{ run.total }}</span>
            </div>
            <div class="muted">
              <span :class="{ error: run.failed }">失败 {{ run.failed }}</span> · 更新 {{ run.pages }} 页 · 候选 {{ run.candidates }}
            </div>
          </div>
          <div class="retrieval-actions">
            <t-button variant="text" @click="openDetails(run)">明细</t-button>
            <t-button
              v-if="['pending', 'running'].includes(run.state) && actions.includes('task.cancel')"
              :disabled="busy"
              theme="danger"
              variant="text"
              @click="action(() => api.change(run.id, 'cancel'))"
              >取消</t-button
            >
            <t-button
              v-if="
                ['partial', 'failed', 'permission_revoked'].includes(run.state) &&
                actions.includes('task.retry')
              "
              :disabled="locked"
              variant="outline"
              @click="action(() => api.change(run.id, 'retry'))"
              >重试失败项</t-button
            >
          </div>
        </article>
        <EmptyState v-if="!runs.length" title="暂无构建记录"
          ><template #icon><History :size="26" /></template
        ></EmptyState>
        <t-button v-if="nextRun" variant="text" @click="action(loadHistory, false)">加载更多</t-button>
      </div>
      <div v-else>
        <article v-for="pair in candidates" :key="pair.id">
          <div v-for="proof in [pair.left, pair.right]" :key="proof.title + proof.name">
            <strong>{{ proof.name }}</strong> {{ proof.entity_type }}
            <div class="muted">{{ proof.title }}</div>
            {{ proof.snippet }}
          </div>
          <div class="retrieval-actions">
            <t-button variant="outline" :disabled="busy" @click="action(() => api.review(pair.id, 'reject'))"
              ><X :size="16" />拒绝</t-button
            ><t-button :disabled="busy" @click="action(() => api.review(pair.id, 'confirm'))"
              ><Check :size="16" />确认关联</t-button
            >
          </div>
        </article>
        <EmptyState v-if="!busy && !candidates.length" title="暂无待确认实体"
          ><template #icon><Network :size="26" /></template
        ></EmptyState>
        <t-button
          v-if="nextCandidate"
          variant="text"
          @click="action(() => loadCandidates(nextCandidate), false)"
          >加载更多</t-button
        >
      </div>
    </template>
    <t-loading v-else-if="!failed" />
    <t-dialog
      attach="body"
      :visible="!!confirm"
      :header="labels[confirm]"
      width="min(420px,94vw)"
      :confirm-btn="{ content: '确认', loading: busy }"
      @confirm="start(confirm)"
      @close="confirm = ''"
      >{{
        confirm === 'full'
          ? '重新处理所选范围的全部可用文件，保留人工编辑和已确认的关联。'
          : '确认' + labels[confirm] + '？'
      }}</t-dialog
    >
    <t-dialog
      attach="body"
      :visible="!!detail"
      header="构建明细"
      dialog-class-name="retrieval-detail-dialog"
      placement="center"
      width="min(800px, 94vw)"
      :footer="false"
      @close="closeDetails"
    >
      <div v-if="detail" class="build-details" data-testid="build-details">
        <div class="detail-summary">
          <t-tag variant="light" :theme="taskTheme(detail.state)">{{ labels[detail.state] || '未知状态' }}</t-tag>
          <span>进度 {{ detail.finished + detail.failed }} / {{ detail.total }}</span>
          <span :class="{ error: detail.failed }">失败 {{ detail.failed }}</span>
        </div>
        <div v-if="detailFailed" class="detail-feedback" role="alert">
          加载失败<t-button variant="text" :loading="detailBusy" @click="readPage(cursors)">重试</t-button>
        </div>
        <t-table v-else-if="items.length" :key="cursors.length" row-key="id" :data="items" :columns="columns"
          hover :size="compact ? 'small' : 'medium'" :loading="detailBusy" max-height="clamp(140px, 100dvh - 224px, 520px)">
          <template #title="{ row }">
            <div class="item-title">{{ row.title || '—' }}</div>
            <div v-if="compact" class="item-kind">{{ labels[row.kind] || '其他' }}</div>
            <div v-if="row.reason" class="item-reason" :class="{ error: row.state === 'failed' }">
              {{ labels[row.reason] || '处理失败' }}
            </div>
          </template>
          <template #kind="{ row }"><span class="item-kind">{{ labels[row.kind] || '其他' }}</span></template>
          <template #state="{ row }">
            <t-tag variant="light" :theme="taskTheme(row.state)">{{ labels[row.state] || '未知状态' }}</t-tag>
          </template>
        </t-table>
        <div v-else-if="detailBusy" class="detail-feedback"><t-loading /></div>
        <t-empty v-else title="无待处理项" />
        <nav v-if="nextItem || cursors.length > 1" class="detail-pages" aria-label="构建明细分页">
          <t-button variant="outline" theme="default" shape="square" aria-label="上一页"
            :disabled="detailBusy || cursors.length === 1" @click="readPage(cursors.slice(0, -1))">
            <ChevronLeft :size="16" />
          </t-button>
          <span aria-live="polite">第 {{ cursors.length }} 页</span>
          <t-button variant="outline" theme="default" shape="square" aria-label="下一页"
            :disabled="detailBusy || !nextItem" @click="readPage([...cursors, nextItem])">
            <ChevronRight :size="16" />
          </t-button>
        </nav>
      </div>
    </t-dialog>
  </section>
</template>
<style scoped lang="less">
@import './retrieval.less';
.scope {
  padding-bottom: 20px;
  gap: 16px;
  color: var(--td-text-color-secondary);
}
article {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr)) auto;
  gap: 20px;
  align-items: center;
  padding: 18px 0;
  border-bottom: 1px solid var(--td-component-stroke);
  line-height: 1.6;
}
.muted {
  color: var(--td-text-color-secondary);
  font-size: var(--app-text-sm);
}
.error {
  color: var(--td-error-color);
}
.build-run {
  grid-template-columns: repeat(2, minmax(0, 1fr)) 176px;
  font-variant-numeric: tabular-nums;
}
.run-progress {
  display: grid;
  grid-template-columns: 80px minmax(0, 1fr);
  justify-items: start;
  align-items: center;
}
.detail-summary, .detail-pages, .detail-feedback {
  display: flex;
  align-items: center;
  gap: var(--app-space-3);
  font-variant-numeric: tabular-nums;
}
.build-details {
  min-width: 0;
  :deep(.t-table) { --td-component-border: var(--td-component-stroke); }
  :deep(.t-table__content) { overscroll-behavior: contain; }
}
.detail-summary {
  flex-wrap: wrap;
  margin-bottom: var(--app-space-4);
  > span { white-space: nowrap; }
}
.detail-feedback { justify-content: center; min-height: 120px; }
.detail-pages { justify-content: flex-end; margin-top: var(--app-space-4); }
.item-title { color: var(--td-text-color-primary); overflow-wrap: anywhere; word-break: normal; }
.item-kind { color: var(--td-text-color-secondary); }
.item-reason { margin-top: var(--app-space-1); font-size: var(--app-text-md); }
@media (max-width: 600px) {
  .item-kind { margin-top: var(--app-space-1); font-size: var(--app-text-sm); }
  .detail-pages { justify-content: center; }
  .detail-summary { gap: var(--app-space-2); font-size: var(--app-text-md); }
}
@container (max-width:680px) {
  .build-run, article {
    grid-template-columns: minmax(0, 1fr);
    gap: 8px;
  }
  .scope {
    gap: 10px;
  }
}
</style>
