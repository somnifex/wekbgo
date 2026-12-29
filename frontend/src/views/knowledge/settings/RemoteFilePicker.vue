<script setup lang="ts">
import { computed, reactive, ref, watch } from 'vue'
import { ChevronDown, ChevronRight, FileText, Folder } from 'lucide-vue-next'
import { useI18n } from 'vue-i18n'
import { listResourcePage, type Resource } from '@/api/datasource'

const props = defineProps<{ id: string, recursive: boolean }>()
const selected = defineModel<string[]>({ required: true })
const { t } = useI18n()
interface Page { rows: Resource[], cursor: string, busy: boolean, failed: boolean, loaded: boolean }
const pages = reactive(new Map<string, Page>())
const expanded = ref(new Set<string>())
const root: Resource = { name: '/', external_id: '/', has_children: true, type: 'directory' } as Resource
function label(id: string) {
  if (id.startsWith('/')) return id
  try {
    const raw = atob(id.split(':')[1].replaceAll('-', '+').replaceAll('_', '/'))
    return '/' + new TextDecoder().decode(Uint8Array.from(raw, ch => ch.charCodeAt(0)))
  } catch { return id }
}
function covers(id: string, child: string) {
  if (id === child) return true
  if (!props.recursive) return false
  if (id === '/') return true
  if (id.startsWith('object:')) return false
  const parent = label(id)
  return label(child).startsWith(parent.endsWith('/') ? parent : parent + '/')
}
function toggle(id: string) {
  if (selected.value.includes(id)) selected.value = selected.value.filter(x => x !== id)
  else selected.value = [...selected.value.filter(x => !covers(id, x)), id]
}
async function load(parent: string) {
  if (!pages.has(parent)) pages.set(parent, { rows: [], cursor: '', busy: false, loaded: false, failed: false })
  const page = pages.get(parent)!
  if (page.busy || (page.loaded && !page.cursor)) return
  page.busy = true
  page.failed = false
  try {
    const result = await listResourcePage(props.id, parent, page.cursor, '')
    if (result.next_cursor && result.next_cursor === page.cursor) throw new Error()
    page.rows.push(...result.resources)
    page.cursor = result.next_cursor || ''
    page.loaded = true
  } catch { page.failed = true } finally { page.busy = false }
}
function expand(id: string) {
  if (expanded.value.delete(id)) return
  expanded.value.add(id)
  if (!pages.get(id)?.loaded) void load(id)
}
watch(() => props.id, () => { pages.clear(); expanded.value.clear(); expand('/') }, { immediate: true })
const rows = computed(() => {
  const result: { row: Resource, depth: number, status?: Page }[] = []
  function visit(row: Resource, depth: number) {
    result.push({ row, depth })
    const page = pages.get(row.external_id)
    if (!page || !expanded.value.has(row.external_id)) return
    for (const child of page.rows) visit(child, depth + 1)
    if (page.busy || page.failed || page.cursor || !page.rows.length) result.push({ row, depth: depth + 1, status: page })
  }
  visit(root, 0)
  return result
})
</script>
<template>
  <div class="remote-tree">
    <div v-for="{row, depth, status} in rows" :key="(status ? 'status-' : '') + row.external_id" class="remote-row" :style="{ paddingLeft: depth * 18 + 'px' }">
      <template v-if="status">
        <t-loading v-if="status.busy" size="small" />
        <span v-else-if="status.failed">{{ t('datasource.resourceLoadFailed') }} <t-button variant="text" @click="load(row.external_id)">{{ t('common.retry') }}</t-button></span>
        <t-button v-else-if="status.cursor" variant="text" @click="load(row.external_id)">{{ t('common.loadMore') }}</t-button>
        <span v-else>{{ t('common.noData') }}</span>
      </template>
      <template v-else>
        <t-checkbox :aria-label="row.name" :checked="selected.some(x => covers(x, row.external_id))" :disabled="selected.some(x => x !== row.external_id && covers(x, row.external_id))" @change="toggle(row.external_id)" />
        <button type="button" @click="row.has_children ? expand(row.external_id) : !selected.some(x => x !== row.external_id && covers(x, row.external_id)) && toggle(row.external_id)">
          <component v-if="row.has_children" :is="expanded.has(row.external_id) ? ChevronDown : ChevronRight" :size="14" />
          <component :is="row.has_children ? Folder : FileText" :size="16" />
          <span :title="row.name">{{ row.name }}</span>
        </button>
      </template>
    </div>
  </div>
  <div class="remote-tags"><t-tag v-for="id in selected" :key="id" closable @close="toggle(id)">{{ label(id) }}</t-tag></div>
</template>
<style scoped>
.remote-tree { min-height: 150px; flex: 1; overflow: auto; border-block: 1px solid var(--td-component-border); }
.remote-row, button, .remote-tags { display: flex; align-items: center; gap: 8px; }
.remote-row { min-height: 36px; }
button { border: none; cursor: pointer; background: transparent; color: inherit; font: inherit; min-width: 0; }
button:hover { color: var(--td-brand-color); }
button span { white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
.remote-tags { flex-wrap: wrap; max-height: 100px; overflow: auto; }
</style>
