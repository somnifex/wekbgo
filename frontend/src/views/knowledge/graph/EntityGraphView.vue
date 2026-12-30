<script setup lang="ts">
import { computed, onMounted, onBeforeUnmount, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { loadEntityGraph, type EntityGraph } from '@/api/graph'
import { visibleGraphLabels } from '../wiki/wikiGraphLayout'
import { fit, layout, routeEdges, type EntityPoint, type EntitySession } from './entityGraphLayout'
import EntityGraphDrawer from './EntityGraphDrawer.vue'

const props = defineProps<{ kbId: string; session: EntitySession; canOpen: boolean }>()
const emit = defineEmits<{ refresh: []; 'open-source-doc': [id: string] }>()
const { t } = useI18n()
const w = 'knowledgeEditor.wikiBrowser.'
const tr = (key: string) => t(w + 'dual.' + key)
const root = ref<HTMLElement>()
const input = ref(props.session.query ?? '')
const query = ref(input.value)
const loading = ref(true)
const problem = ref('')
const data = ref<EntityGraph>()
const points = ref<EntityPoint[]>([])
const viewport = ref({ scale: 1, x: 0, y: 0 })
const hovered = ref('')
const selected = ref('')
const focus = computed(() => hovered.value || selected.value)
const hidden = ref(new Set<string>())
const arrows = ref(props.session.arrows ?? true)
const labels = ref(props.session.labels ?? true)
const panel = ref(false)
// Keep the same screen-space hit targets and arrow endpoints at overview zoom.
const displayPoints = computed(() => points.value.map(n => ({ ...n,
  radius: Math.max(n.radius, Math.min(10, 4 + n.radius / 5) / viewport.value.scale),
})))
const byId = computed(() => new Map(displayPoints.value.map(n => [n.id, n])))
const kinds = computed(() => [...new Set(data.value?.relationships.map(e => e.type))].sort())
const edges = computed(() => routeEdges((data.value?.relationships ?? []).filter(e => !hidden.value.has(e.type)), byId.value))
const connected = computed(() => {
  const id = focus.value
  const ids = new Set([id])
  for (const e of edges.value) {
    if (e.source_id === id || e.target_id === id || e.id === id) {
      ids.add(e.id); ids.add(e.source_id); ids.add(e.target_id)
    }
  }
  return ids
})
const muted = (id: string) => !!focus.value && !connected.value.has(id)
const short = (s: string) => s.length > 18 ? s.slice(0, 17) + '…' : s
const font = computed(() => Math.max(10, 12 / viewport.value.scale))
const visible = computed(() => {
  const nameBox = (id: string, name: string, x: number, y: number, priority: number) => {
    const half = font.value * short(name).length / 2
    return { slug: id, priority, required: focus.value === id, left: x - half, right: x + half, top: y - font.value, bottom: y + 3 }
  }
  return visibleGraphLabels([
    ...displayPoints.value.map(n => nameBox(n.id, n.name, n.x, n.y + n.radius + font.value + 3, connected.value.has(n.id) ? 100 : n.radius)),
    ...edges.value.filter(e => labels.value && (viewport.value.scale >= 0.54 || connected.value.has(e.id)))
      .map(e => nameBox(e.id, e.type, e.x, e.y, connected.value.has(e.id) ? 90 : 1)),
  ])
})
function size() {
  const width = root.value!.clientWidth, height = root.value!.clientHeight
  return { width: width > 623 && height > 300 ? width - 252 : width, height }
}
function fitAll() {
  const { width, height } = size()
  viewport.value = fit(points.value, width, height)
  panel.value = false
}
function select(id: string) {
  selected.value = id
  if (!id) return
  panel.value = false
  const n = byId.value.get(id) ?? edges.value.find(e => e.id === id)
  if (!n) return
  const { clientWidth: width, clientHeight: height } = root.value!
  const scale = Math.max(0.9, viewport.value.scale)
  viewport.value = { scale, x: (width > 700 ? width - 420 : width) / 2 - n.x * scale, y: height / 2 - n.y * scale }
}
let controller: AbortController | undefined
let timer: ReturnType<typeof setTimeout> | undefined
async function load(value: string, restore = false) {
  clearTimeout(timer)
  controller?.abort()
  controller = new AbortController()
  const { signal } = controller
  const key = value.trim()
  loading.value = true
  problem.value = selected.value = hovered.value = ''
  data.value = undefined
  points.value = []
  query.value = key
  hidden.value = new Set(restore ? props.session.hidden : [])
  try {
    const result = await loadEntityGraph(props.kbId, key, signal)
    if (signal.aborted || result.knowledge_base_id !== props.kbId) return
    data.value = result
    const { width, height } = size()
    if (!result.entities.length) return
    points.value = layout(result, width, height, restore ? props.session.positions : undefined)
    fitAll()
    if (restore && props.session.viewport) {
      viewport.value = props.session.viewport
      const id = props.session.selected
      if (id && (byId.value.has(id) || edges.value.some(e => e.id === id))) selected.value = id
    } else if (key) {
      const match = points.value.find(n => n.name === key) ?? points.value.find(n => n.name.includes(key))
      if (match) {
        const scale = Math.max(0.85, viewport.value.scale)
        viewport.value = { scale, x: width / 2 - scale * match.x, y: height / 2 - scale * match.y }
      }
    }
  } catch (err: any) {
    if (signal.aborted) return
    const status = err?.$httpStatus ?? err?.status
    problem.value = status === 403 || status === 404 ? 'denied' : status === 409 ? 'disabled' : 'failed'
    if ([403, 404, 409].includes(status)) emit('refresh')
  } finally {
    if (!signal.aborted) loading.value = false
  }
}
watch(input, value => {
  clearTimeout(timer)
  if (query.value !== value.trim()) timer = setTimeout(() => load(value), 300)
})
function reset() {
  input.value = ''
  void load('')
}
function toggle(type: string) {
  if (hidden.value.has(type)) hidden.value.delete(type)
  else hidden.value.add(type)
  selected.value = ''
}
function wheel(event: WheelEvent) {
  const rect = root.value!.getBoundingClientRect()
  const x = event.clientX - rect.left, y = event.clientY - rect.top, v = viewport.value
  const scale = Math.max(0.08, Math.min(5, v.scale * Math.exp(-event.deltaY * 0.0015)))
  viewport.value = { scale, x: x - (x - v.x) * scale / v.scale, y: y - (y - v.y) * scale / v.scale }
}
let drag: { id: string; pointer: number; x: number; y: number; moved: boolean } | undefined
function start(e: PointerEvent) {
  if (e.button !== 0) return
  const id = (e.target as Element).closest('[data-id]')?.getAttribute('data-id') ?? ''
  drag = { id, pointer: e.pointerId, x: e.clientX, y: e.clientY, moved: false }
  ;(e.currentTarget as SVGElement).setPointerCapture(e.pointerId)
}
function move(e: PointerEvent) {
  if (!drag || drag.pointer !== e.pointerId) return
  const dx = e.clientX - drag.x, dy = e.clientY - drag.y
  if (!drag.moved && Math.hypot(dx, dy) < 3) return
  drag.moved = true
  const { id } = drag
  const node = points.value.find(n => n.id === id)
  const dest = node ?? viewport.value, scale = node ? viewport.value.scale : 1
  dest.x += dx / scale; dest.y += dy / scale
  drag.x = e.clientX; drag.y = e.clientY
}
function finish(e: PointerEvent) {
  if (drag?.pointer === e.pointerId && !drag.moved) select(drag.id)
  drag = undefined
  hovered.value = ''
}
let observer: ResizeObserver
onMounted(() => {
  let previous = size()
  observer = new ResizeObserver(() => {
    const next = size()
    viewport.value.x += (next.width - previous.width) / 2
    viewport.value.y += (next.height - previous.height) / 2
    previous = next
  })
  observer.observe(root.value!)
  void load(input.value, true)
})
onBeforeUnmount(() => {
  clearTimeout(timer)
  controller?.abort()
  observer.disconnect()
  Object.assign(props.session, { query: input.value, selected: selected.value, hidden: [...hidden.value],
    arrows: arrows.value, labels: labels.value, viewport: data.value && points.value.length ? viewport.value : undefined,
    positions: new Map(points.value.map(n => [n.id, { x: n.x, y: n.y }])) })
})
</script>

<template>
  <section ref="root" class="entity-graph" @keydown.esc="selected = ''; panel = false">
    <svg class="canvas" @wheel.prevent="wheel" @pointerdown="start" @pointermove="move" @pointerup="finish"
      @pointercancel="drag = undefined" @pointerleave="hovered = ''" :aria-label="tr('entityTip')">
      <defs>
        <marker id="entity-arrow" viewBox="0 0 10 10" refX="9" refY="5" markerUnits="userSpaceOnUse"
          :markerWidth="Math.max(9, 6 / viewport.scale)" :markerHeight="Math.max(9, 6 / viewport.scale)" orient="auto"><path d="M 0 0 L 10 5 L 0 10 Z" fill="var(--td-brand-color)" /></marker>
      </defs>
      <g :transform="`translate(${viewport.x} ${viewport.y}) scale(${viewport.scale})`" :font-size="font">
        <g v-for="e in edges" :key="e.id" :data-id="e.id" class="relation" tabindex="0" role="button"
          :class="{ muted: muted(e.id), active: connected.has(e.id) }" @pointerenter="hovered = e.id" @pointerleave="hovered = ''"
          @keydown.enter="select(e.id)" @keydown.space.prevent="select(e.id)" :aria-label="e.type">
          <title>{{ byId.get(e.source_id)?.name }} → {{ e.type }} → {{ byId.get(e.target_id)?.name }}</title>
          <path :d="e.path" class="hit" />
          <path :d="e.path" class="line" :marker-end="arrows ? 'url(#entity-arrow)' : undefined" />
          <text v-if="visible.has(e.id)" :x="e.x" :y="e.y">{{ short(e.type) }}</text>
        </g>
        <g v-for="n in displayPoints" :key="n.id" :data-id="n.id" class="entity" tabindex="0" role="button"
          :transform="`translate(${n.x} ${n.y})`" :class="{ muted: muted(n.id), active: focus === n.id, match: query && n.name.includes(query) }"
          @pointerenter="hovered = n.id" @pointerleave="hovered = ''" @keydown.enter="select(n.id)" @keydown.space.prevent="select(n.id)" :aria-label="n.name">
          <title>{{ n.name }}</title>
          <circle :r="n.radius" />
          <text v-if="visible.has(n.id)" :y="n.radius + font + 3">{{ short(n.name) }}</text>
        </g>
      </g>
    </svg>
    <div class="controls" :class="{ drawer: selected }">
      <div class="toolbar">
        <slot name="switch" />
        <div class="search">
          <t-input v-model="input" clearable :maxlength="512" :placeholder="tr('search')" @enter="load(input)">
            <template #prefix-icon><AppIcon name="search" /></template>
          </t-input>
          <t-tooltip :content="tr('entityTip')" trigger="click">
            <t-button variant="text" shape="square" :aria-label="t(w + 'helpButtonTitle')">
              <template #icon><AppIcon name="help-circle" size="16px" /></template>
            </t-button>
          </t-tooltip>
          <t-button variant="outline" shape="square" class="toggle" :aria-label="t(w + 'graphDisplayOptions')" :aria-expanded="panel" @click="panel = !panel"><AppIcon name="filter" /></t-button>
        </div>
      </div>
      <aside v-if="points.length && !selected" :class="{ expanded: panel }">
        <strong v-if="kinds.length">{{ tr('types') }}</strong>
        <div v-if="kinds.length" class="kinds">
          <t-checkbox v-for="kind in kinds" :key="kind" :checked="!hidden.has(kind)" @change="toggle(kind)">{{ kind }}</t-checkbox>
        </div>
        <t-checkbox v-model="labels">{{ tr('labels') }}</t-checkbox>
        <t-checkbox v-model="arrows">{{ t(w + 'showArrows') }}</t-checkbox>
        <t-button variant="text" size="small" @click="fitAll"><AppIcon name="focus" />{{ t(w + 'fitView') }}</t-button>
        <t-button variant="text" size="small" v-if="query || hidden.size" @click="reset"><AppIcon name="rollback" />{{ t(w + 'backToOverview') }}</t-button>
      </aside>
      <div v-if="loading || problem || !points.length" class="empty">
        <t-loading v-if="loading" />
        <template v-else>
          <AppIcon name="chart-bubble" size="40px" />
          <span>{{ tr(problem || (query ? 'noMatch' : 'empty')) }}</span>
          <t-link v-if="problem" theme="primary" @click="load(input)">{{ t('common.retry') }}</t-link>
          <t-link v-if="query" theme="primary" @click="reset">{{ t(w + 'backToOverview') }}</t-link>
        </template>
      </div>
      <footer v-else>
        <span>{{ t(w + 'graphNavigationHint') }}</span>
        <span>{{ t(w + 'dual.count', { nodes: points.length, edges: edges.length }) }}
          <template v-if="data?.meta.truncated"> · {{ tr('partial') }}</template>
        </span>
      </footer>
    </div>
    <EntityGraphDrawer v-if="selected && data" :id="selected" :data="data" :can-open="canOpen"
      @select="select" @open="id => { select(''); emit('open-source-doc', id) }" />
  </section>
</template>

<style scoped lang="less">
.entity-graph {
  position: relative;
  height: 100%;
  overflow: hidden;
  background: var(--td-bg-color-container);
  color: var(--td-text-color-primary);
  font-size: var(--app-text-base);
}
.canvas { width: 100%; height: 100%; touch-action: none; cursor: grab; user-select: none; }
.canvas:active { cursor: grabbing; }
.entity, .relation { cursor: pointer; transition: opacity var(--app-motion-fast); }
.muted { opacity: .16; }
text { text-anchor: middle; fill: var(--td-text-color-primary); stroke: var(--td-bg-color-container); stroke-width: 4; paint-order: stroke; }
.entity:focus-visible circle, .relation:focus-visible .line { stroke: var(--app-focus-border); stroke-width: 4; }
.entity circle { fill: var(--td-brand-color); stroke: var(--td-bg-color-container); stroke-width: 2; }
.entity.active circle, .entity.match circle { stroke: var(--td-brand-color-hover); stroke-width: 6; }
.relation path { fill: none; }
.relation path, .entity circle, text { vector-effect: non-scaling-stroke; }
.hit { stroke: transparent; stroke-width: 16; }
.line { stroke: var(--td-brand-color); stroke-opacity: .48; stroke-width: 1.3; }
.active .line { stroke-opacity: 1; stroke-width: 2.5; }
.relation text { fill: var(--td-brand-color); }
.controls { position: absolute; inset: 0; pointer-events: none; container: entity / size; }
.controls.drawer { right: min(420px, 100%); }
.toolbar, aside, footer, .empty { position: absolute; }
.toolbar, aside, .empty { pointer-events: auto; }
.toolbar { left: 16px; top: 16px; display: flex; flex-wrap: wrap; gap: 12px; max-width: calc(100% - 284px); z-index: 1; }
.search { display: flex; align-items: center; gap: 8px; width: 320px; max-width: 100%; }
.search :deep(.t-input__wrap) { min-width: 0; flex: 1; box-shadow: var(--td-shadow-1); }
aside {
  background: var(--td-bg-color-container);
  border: 1px solid var(--td-component-stroke);
  border-radius: var(--app-radius-md);
  box-shadow: var(--td-shadow-1);
}
aside { top: 16px; right: 16px; width: 208px; max-width: calc(100% - 32px); padding: 16px; display: grid; gap: 12px; max-height: calc(100% - 86px); overflow: auto; }
aside .t-button { justify-content: flex-start; padding-inline: 0; }
.kinds { display: grid; gap: 10px; max-height: 34vh; overflow: auto; padding-bottom: 12px; border-bottom: 1px solid var(--td-component-stroke); }
.toggle { display: none; }
footer { inset: auto 20px 16px; display: flex; justify-content: space-between; font-size: var(--app-text-sm); color: var(--td-text-color-secondary); }
footer span { padding: 3px 6px; background: var(--td-bg-color-container); }
.empty { top: 50%; left: 50%; transform: translate(-50%, -50%); display: grid; justify-items: center; gap: 12px; color: var(--td-text-color-secondary); text-align: center; }
@container entity (max-width: 827px) { .toolbar { flex-direction: column; } }
@container entity (max-width: 623px) or (max-height: 300px) {
  .toolbar { max-width: calc(100% - 32px); }
  .toggle { display: flex; }
  aside { display: none; top: 102px; max-height: calc(100% - 116px); }
  aside.expanded { display: grid; }
  footer span:first-child { display: none; }
}
@container entity (max-width: 230px) { .toolbar, footer { display: none; } }
</style>
