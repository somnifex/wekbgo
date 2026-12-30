<script setup lang="ts">
import { computed, nextTick, ref } from 'vue'
import { get, post } from '@/utils/request'
import { MessagePlugin } from 'tdesign-vue-next'
import {
  Search,
  Database,
  Link2,
  ArrowRight,
  ArrowLeft,
  SlidersHorizontal,
  ClipboardCheck,
  FileText,
  Network,
  BookOpen,
} from 'lucide-vue-next'
import EmptyState from '@/components/EmptyState.vue'
import { batchQueryKnowledge } from '@/api/knowledge-base'
import RetrievalOptions from './RetrievalOptions.vue'
import RetrievalDocuments from './RetrievalDocuments.vue'
import RetrievalMetrics from './RetrievalMetrics.vue'
import RetrievalAnswer from './RetrievalAnswer.vue'
import { splitValues, stateLabel, sourceLabel, taskTheme, type Metrics } from './retrievalDisplay'
const advanced = ref(false),
  assess = ref(false),
  indexOpen = ref(false),
  mappingOpen = ref(false)
const titles = ref<Record<string, string>>({})
const emit = defineEmits<{ associations: [] }>()
const props = defineProps<{ kbId: string; actions: string[] }>()
interface Mapping {
  id: string
  left_doc: string
  left_name: string
  right_doc: string
  right_name: string
}
const mapping = ref({ left_doc: '', right_doc: '', left_name: '', right_name: '' })
const mappings = ref<Mapping[]>([])
async function align(op: 'confirm' | 'split' | 'list', id?: string) {
  const url = '/api/v1/knowledge-bases/' + encodeURIComponent(props.kbId) + '/graph/entities/'
  try {
    if (op !== 'list') await post(url + op, id ? { id } : mapping.value)
    if (op !== 'list') result.value = undefined
    mappings.value = (await get(url + 'mappings')).data
    const ids = Array.from(new Set(mappings.value.flatMap((m) => [m.left_doc, m.right_doc])))
    for (let i = 0; i < ids.length; i += 50) {
      const params = new URLSearchParams()
      ids.slice(i, i + 50).forEach((id) => params.append('ids', id))
      const { data } = await batchQueryKnowledge(params.toString(), props.kbId)
      for (const doc of data || []) titles.value[doc.id] = doc.title || doc.file_name
    }
  } catch {
    MessagePlugin.error('无法更新映射，请核对文档、实体名称及图谱状态')
  }
}
const indexURL = '/api/v1/knowledge-bases/' + encodeURIComponent(props.kbId) + '/retrieval/indexes'
const indexInfo = ref<{
  pages: number
  cached: number
  expected: number
  finished: number
  state?: string
}>()
const updating = ref(false)
async function indexes() {
  if (updating.value) return
  updating.value = true
  try {
    indexInfo.value = (await get(indexURL)).data
  } catch {
    MessagePlugin.error('操作失败，请检查模型和索引权限')
  } finally {
    updating.value = false
  }
}
const highlighted = ref<string[]>([])
const starts = ref('')
const relations = ref('')
const docs = ref<string[]>([])
const intersection = ref(false)
const query = ref('')
const mode = ref('auto')
const topK = ref(10)
const hops = ref(2)
const target = ref('')
const direction = ref('both')
const diagnostics = ref(false)
const rerank = ref(false)
const busy = ref(false)
const expected = ref<string[]>([])
const noAnswer = ref(false)
const kind = ref('document')
interface Result {
  results: {
    id: string
    knowledge_id: string
    knowledge_title: string
    score?: number
    sources: string[]
    content: string
    ranks?: Record<string, number>
  }[]
  wiki_pages: { id: string; title: string; snippet: string; section: string; depth: number }[]
  graph_paths: {
    id: string
    edges: {
      reverse: boolean
      knowledge_id: string
      source: string
      target: string
      relation: string
      chunk_ids: string[]
    }[]
  }[]
  sources: Record<string, string>
  partial: boolean
  truncated: boolean
  diagnostics?: {
    candidate_count: number
    result_count: number
    top_score: number
    effective_threshold: number
  }
}
const result = ref<Result>()
const scoredNoAnswer = ref(false)
function wikiSnippet(text: string) {
  return text.replace(/\[\[([^\]\n|]+)(?:\|([^\]\n]+))?\]\]/g, (_, page, title) => title || page)
}
const scores = ref<Record<string, Metrics>>()
const graphMode = computed(() => ['combined', 'graph', 'auto'].includes(mode.value))
const evidence = ref<HTMLElement>()
function showEvidence(chunks: string[]) {
  highlighted.value = chunks
  nextTick(() => {
    const match = evidence.value?.querySelector('.active')
    if (match) match.scrollIntoView({ block: 'nearest' })
    else MessagePlugin.info('当前结果中没有对应原文')
  })
}
function openIndexes() {
  indexOpen.value = true
  void indexes()
}
function openMappings() {
  mappingOpen.value = true
  void align('list')
}
async function run() {
  if (busy.value || !query.value.trim()) return
  if (assess.value && !noAnswer.value && !expected.value.length) {
    MessagePlugin.warning('请选择或填写标准答案')
    return
  }
  if (graphMode.value && intersection.value && splitValues(starts.value).length < 2) {
    MessagePlugin.warning('共同终点至少需要两个起点')
    return
  }
  busy.value = true
  highlighted.value = []
  scores.value = undefined
  result.value = undefined
  const search = {
    query: query.value.trim(),
    knowledge_base_ids: [props.kbId],
    mode: mode.value,
    top_k: topK.value,
    knowledge_ids: docs.value,
    graph: graphMode.value
      ? {
          starts: splitValues(starts.value),
          relations: splitValues(relations.value),
          intersection: intersection.value,
          max_hops: hops.value,
          direction: direction.value,
          target: target.value.trim(),
        }
      : undefined,
    rerank: { enabled: rerank.value },
    include_diagnostics: diagnostics.value,
  }
  try {
    if (assess.value && props.actions.includes('evaluation.run')) {
      scoredNoAnswer.value = noAnswer.value
      const res = await post('/api/v1/knowledge-bases/' + props.kbId + '/evaluations/test', {
        search,
        kind: kind.value,
        expected: noAnswer.value ? [] : expected.value,
        no_answer: noAnswer.value,
      })
      scores.value = res.data.metrics
      result.value = res.data.retrieval
    } else {
      result.value = (await post('/api/v1/retrieval/search', search)).data
    }
  } catch {
    MessagePlugin.error('检索失败，请检查范围、权限及索引状态')
  } finally {
    busy.value = false
  }
}
</script>
<template>
  <section class="workbench retrieval-panel">
    <header class="retrieval-header">
      <h3 class="retrieval-title">检索测试</h3>
      <div class="retrieval-actions">
        <t-button
          v-if="actions.includes('search.diagnostics.view')"
          theme="default"
          variant="text"
          @click="openIndexes"
          ><Database :size="16" />检索索引</t-button
        >
        <t-button
          v-if="actions.includes('graph.entity.manage')"
          theme="default"
          variant="text"
          @click="openMappings"
          ><Link2 :size="16" />实体对齐</t-button
        >
      </div>
    </header>
    <form class="retrieval-stack" @submit.prevent="run">
      <div class="search-row">
        <t-input
          v-model="query"
          size="large"
          clearable
          placeholder="输入问题、关键词或实体名称"
          :maxlength="2048"
          ><template #prefix-icon><Search :size="18" /></template
        ></t-input>
        <t-button size="large" type="submit" :loading="busy" :disabled="!query.trim()">检索</t-button>
      </div>
      <RetrievalOptions v-model:mode="mode" v-model:rerank="rerank" v-model:hops="hops">
        <div class="retrieval-actions filters">
          <t-button
            variant="text"
            :theme="advanced ? 'primary' : 'default'"
            :aria-expanded="advanced"
            @click="advanced = !advanced"
            ><SlidersHorizontal :size="16" />筛选条件</t-button
          >
          <t-button
            v-if="actions.includes('evaluation.run')"
            variant="text"
            :theme="assess ? 'primary' : 'default'"
            :aria-pressed="assess"
            @click="assess = !assess"
            ><ClipboardCheck :size="16" />单题评测</t-button
          >
        </div>
      </RetrievalOptions>
      <div v-if="advanced" class="retrieval-fields">
        <label
          >文档范围<RetrievalDocuments v-model="docs" multiple :kb-id="kbId" placeholder="全部文档"
        /></label>
        <label
          >返回条数<t-input-number v-model="topK" :min="1" :max="100" :decimal-places="0" style="width: 100%"
        /></label>
        <template v-if="graphMode">
          <label>起点实体<t-input v-model="starts" clearable placeholder="多个实体用逗号分隔" /></label>
          <label>目标实体<t-input v-model="target" clearable placeholder="输入目标实体" /></label>
          <label>关系类型<t-input v-model="relations" clearable placeholder="多个关系用逗号分隔" /></label>
          <label
            >遍历方向<t-select v-model="direction"
              ><t-option value="both" label="双向" /><t-option value="out" label="正向" /><t-option
                value="in"
                label="反向" /></t-select
          ></label>
          <t-checkbox v-model="intersection">共同终点</t-checkbox>
        </template>
        <t-checkbox v-if="actions.includes('search.diagnostics.view')" v-model="diagnostics"
          >检索诊断</t-checkbox
        >
      </div>
      <RetrievalAnswer
        v-if="assess"
        :kb-id="kbId"
        v-model:kind="kind"
        v-model:expected="expected"
        v-model:no-answer="noAnswer"
      />
    </form>
    <section class="retrieval-section">
      <div class="retrieval-header">
        <h3 class="retrieval-title">检索结果</h3>
        <div v-if="result" class="retrieval-line retrieval-muted">
          <span
            v-for="(state, key) in result.sources"
            :key="key"
            :class="{ warning: !['ok', 'disabled'].includes(state) }"
            >{{ sourceLabel(key) }} · {{ stateLabel(state) }}</span
          >
        </div>
      </div>
      <t-loading v-if="busy" class="loading" text="检索中" />
      <EmptyState v-else-if="!result" title="暂无检索结果"
        ><template #icon><Search :size="26" /></template
      ></EmptyState>
      <div v-else class="retrieval-stack">
        <t-alert
          v-if="result.partial || result.truncated"
          theme="warning"
          :message="
            [result.partial ? '部分检索来源不可用' : '', result.truncated ? '结果已截断' : '']
              .filter(Boolean)
              .join('，')
          "
        />
        <div v-if="result.diagnostics" class="retrieval-line retrieval-muted">
          候选数 {{ result.diagnostics.candidate_count }}　返回数
          {{ result.diagnostics.result_count }}　最高分
          {{ result.diagnostics.top_score.toFixed(3) }}　实际阈值 {{ result.diagnostics.effective_threshold }}
        </div>
        <RetrievalMetrics v-if="scores" :metrics="scores" :no-answer="scoredNoAnswer" />
        <EmptyState
          v-if="!result.results.length && !result.graph_paths.length && !result.wiki_pages.length"
          title="未找到匹配结果"
          ><template #icon><Search :size="26" /></template
        ></EmptyState>
        <div v-if="result.graph_paths.length">
          <h4><Network :size="16" />图谱路径 · {{ result.graph_paths.length }}</h4>
          <div class="path" v-for="path in result.graph_paths" :key="path.id">
            <button
              type="button"
              v-for="(edge, i) in path.edges"
              :key="i"
              class="edge"
              :class="{ selected: highlighted === edge.chunk_ids }"
              @click="showEvidence(edge.chunk_ids)"
            >
              <strong>{{ edge.reverse ? edge.target : edge.source }}</strong><component
                :is="edge.reverse ? ArrowLeft : ArrowRight"
                :size="15"
              />{{ edge.relation
              }}<component :is="edge.reverse ? ArrowLeft : ArrowRight" :size="15" /><strong>{{
                edge.reverse ? edge.source : edge.target
              }}</strong>
            </button>
          </div>
        </div>
        <div v-if="result.wiki_pages.length">
          <h4><BookOpen :size="16" />Wiki 页面 · {{ result.wiki_pages.length }}</h4>
          <article v-for="p in result.wiki_pages" :key="p.id" data-testid="wiki-hit">
            <strong>{{ p.title }}</strong><span
              v-if="p.section && p.section !== p.title"
              class="retrieval-muted"
            >
              · {{ p.section }}</span
            >
            <p>{{ wikiSnippet(p.snippet) }}</p>
          </article>
        </div>
        <div ref="evidence" v-if="result.results.length">
          <h4><FileText :size="16" />原文 · {{ result.results.length }}</h4>
          <article
            v-for="(h, i) in result.results"
            :key="h.id"
            :class="{ active: highlighted.includes(h.id) }"
          >
            <div class="retrieval-line">
              <strong>{{ i + 1 }}　{{ h.knowledge_title || '未命名文档' }}</strong>
              <span class="retrieval-muted">{{ h.sources.map(sourceLabel).join(' · ') }}</span><span
                v-if="h.score != null"
                class="rank"
                >{{ h.score.toFixed(4) }}</span
              >
            </div>
            <p>{{ h.content }}</p>
            <span v-if="h.ranks" class="retrieval-muted" v-for="(n, k) in h.ranks" :key="k"
              >{{ sourceLabel(k) }} 第 {{ n }} 名　</span
            >
          </article>
        </div>
      </div>
    </section>
    <t-dialog
      attach="body"
      v-model:visible="indexOpen"
      dialog-class-name="retrieval-detail-dialog"
      placement="center"
      header="检索索引"
      :footer="false"
      width="min(460px, 94vw)"
    >
      <div class="retrieval-stack">
        <dl v-if="indexInfo" class="index-details">
          <div><dt>Wiki 已发布</dt><dd>{{ indexInfo.pages }} 页</dd></div>
          <div><dt>Wiki 已缓存</dt><dd>{{ indexInfo.cached }} 页</dd></div>
          <div><dt>图谱分块</dt><dd>{{ indexInfo.finished }} / {{ indexInfo.expected }}</dd></div>
          <div v-if="indexInfo.state"><dt>Wiki 向量</dt><dd>
            <t-tag variant="light" :theme="taskTheme(indexInfo.state)">{{ stateLabel(indexInfo.state) }}</t-tag>
          </dd></div>
        </dl>
        <t-button v-if="actions.includes('task.view') && actions.includes('content.view')" @click="emit('associations')">跨文件关联</t-button>
      </div></t-dialog
    >
    <t-dialog
      attach="body"
      v-model:visible="mappingOpen"
      dialog-class-name="retrieval-detail-dialog"
      placement="center"
      header="跨文档实体对齐"
      :footer="false"
      width="min(640px, 94vw)"
    >
      <div class="retrieval-stack">
        <div class="retrieval-fields">
          <label
            >来源文档<RetrievalDocuments
              v-model="mapping.left_doc"
              :kb-id="kbId"
              placeholder="选择来源文档" /></label
          ><label>来源实体<t-input v-model="mapping.left_name" placeholder="输入来源实体" /></label>
          <label
            >目标文档<RetrievalDocuments
              v-model="mapping.right_doc"
              :kb-id="kbId"
              placeholder="选择目标文档" /></label
          ><label>对应实体<t-input v-model="mapping.right_name" placeholder="输入对应实体" /></label>
        </div>
        <t-button
          :disabled="
            !Object.values(mapping).every((v) => v?.trim()) || mapping.left_doc === mapping.right_doc
          "
          @click="align('confirm')"
          >确认关联</t-button
        >
        <div v-if="mappings.length" class="mapping-list">
          <div v-for="m in mappings" :key="m.id" class="mapping" :data-testid="'mapping-' + m.id">
            <div><strong>{{ m.left_name }}</strong><div>{{ titles[m.left_doc] || '来源文档' }}</div></div>
            <Link2 :size="15" aria-hidden="true" />
            <div><strong>{{ m.right_name }}</strong><div>{{ titles[m.right_doc] || '目标文档' }}</div></div>
            <t-button variant="text" @click="align('split', m.id)">拆分</t-button>
          </div>
        </div>
      </div></t-dialog
    >
  </section>
</template>
<style scoped lang="less">
@import './retrieval.less';
.search-row {
  display: flex;
  align-items: center;
  gap: 12px;
}
.search-row :deep(.t-input__wrap) {
  min-width: 0;
  flex: 1;
}
.search-row :deep(.t-button) {
  padding-inline: 26px;
}
.filters,
.rank {
  margin-left: auto;
}
.index-details {
  margin: 0;
  > div {
    display: flex;
    justify-content: space-between;
    align-items: center;
    padding-block: var(--app-space-3);
    border-bottom: 1px solid var(--td-component-stroke);
  }
  dd { margin: 0; font-variant-numeric: tabular-nums; color: var(--td-text-color-primary); }
}
.mapping-list { max-height: 36dvh; overflow: auto; }
.mapping {
  display: grid;
  grid-template-columns: minmax(0, 1fr) auto minmax(0, 1fr) auto;
  gap: var(--app-space-3);
  padding-block: var(--app-space-3);
  border-top: 1px solid var(--td-component-stroke);
  align-items: center;
  overflow-wrap: anywhere;
  > div > div { margin-top: var(--app-space-1); font-size: var(--app-text-md); }
}
@media (max-width: 600px) {
  .mapping {
    grid-template-columns: auto minmax(0, 1fr) auto;
    > div { grid-column: 2; }
    > svg { grid-area: 1 / 1 / 3; }
    > :deep(.t-button) { grid-area: 1 / 3 / 3; }
  }
}
.loading {
  display: flex;
  justify-content: center;
  padding: 56px;
}
h4,
.path,
.edge {
  display: flex;
  align-items: center;
  gap: 8px;
  flex-wrap: wrap;
}
h4 {
  margin: 0 0 8px;
  font-size: var(--app-text-base);
  font-weight: 500;
  color: var(--td-text-color-secondary);
}
.edge {
  border: none;
  cursor: pointer;
  background: var(--td-bg-color-secondarycontainer);
  font: inherit;
  color: var(--td-text-color-secondary);
  padding: 8px 12px;
  border-radius: var(--app-radius-md);
  max-width: 100%;
  overflow-wrap: anywhere;
}
.edge strong,
strong {
  font-weight: 500;
  color: var(--td-text-color-primary);
}
.path {
  padding: 6px 0;
}
.edge:hover,
.edge.selected,
article.active {
  background: var(--td-brand-color-light);
  color: var(--td-brand-color);
}
.warning {
  color: var(--td-warning-color);
}
article {
  padding: 14px 12px;
  line-height: 1.65;
  border-left: 3px solid transparent;
}
article + article {
  border-top: 1px solid var(--td-component-stroke);
}
article.active {
  border-left-color: var(--td-brand-color);
}
p {
  white-space: pre-wrap;
  margin: 6px 0 0;
  color: var(--td-text-color-secondary);
}
.rank {
  font-variant-numeric: tabular-nums;
  color: var(--td-brand-color);
}
@container (max-width:750px) {
  .filters {
    margin-left: 0;
  }
}
</style>
