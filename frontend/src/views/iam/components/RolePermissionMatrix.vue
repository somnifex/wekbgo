<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { LockKeyhole, Search, TriangleAlert } from 'lucide-vue-next'
import type { ActionDefinition, RoleKind } from '@/api/iam'
import { actionKey, editable, groupCatalog, pendingActions, risk, type Column, type PermState, type summary } from '../rolePermissionMeta'

const props = defineProps<{
  catalog: ActionDefinition[]
  kind: RoleKind
  initial: PermState
  ceiling: Set<string> | null
  stats: ReturnType<typeof summary>
}>()
const state = defineModel<PermState>({ required: true })
const { t } = useI18n()
const query = ref('')
const filter = ref('all')
const active = ref('')
const columns = computed<Column[]>(() => props.kind === 'business' ? ['allowed'] : ['allowed', 'delegable'])
const filters = ['all', 'selected', 'unselected', 'risk', 'changed']
const groups = computed(() => groupCatalog(props.catalog, props.kind))
const selected = (action: string) => !!(state.value[action]?.allowed || state.value[action]?.delegable)
const changed = (action: string) => (['allowed', 'delegable'] as const).some(c => !!state.value[action]?.[c] !== !!props.initial[action]?.[c])
const label = (action: string) => t(actionKey(action), action)
const visible = computed(() => {
  const term = query.value.trim().toLowerCase()
  return groups.value.map(({ id, items }) => ({
    id, count: items.filter(d => selected(d.action)).length, total: items.length,
    items: items.filter(({ action }) => {
      if (term && ![action, label(action), t('iam.roles.modules.' + id)].some(s => s.toLowerCase().includes(term))) return false
      switch (filter.value) {
        case 'selected': return selected(action)
        case 'unselected': return !selected(action)
        case 'risk': return !!risk(action)
        case 'changed': return changed(action)
        default: return true
      }
    }),
  })).filter(g => g.items.length)
})
const current = computed(() => visible.value.find(g => g.id === active.value) ?? visible.value[0])
const table = ref<HTMLElement>()
watch([query, filter, () => current.value?.id], () => table.value?.scrollTo(0, 0))
const canEdit = (def: ActionDefinition, col: Column) => editable(def, col, props.kind, props.ceiling)
function setColumn(items: ActionDefinition[], col: Column, value: boolean) {
  const next = { ...state.value }
  for (const def of items) {
    if (!canEdit(def, col)) continue
    const previous = next[def.action] ?? { allowed: false, delegable: false }
    next[def.action] = { ...previous, [col]: value }
  }
  state.value = next
}
const header = (col: Column) => col === 'allowed' ? t('iam.roles.colAllowed') : t('iam.roles.colDelegable')
</script>

<template>
  <section class="setting-drawer__section matrix">
    <div class="tools">
      <h4 class="setting-drawer__section-title">{{ t('iam.roles.sectionPermissions') }}</h4>
      <t-input v-model="query" clearable :placeholder="t('iam.roles.find')" :aria-label="t('iam.roles.find')">
        <template #prefix-icon><Search :size="15" /></template>
      </t-input>
      <div class="filters">
        <button v-for="key in filters" :key="key" :aria-pressed="filter === key" @click="filter = key">
          {{ t('iam.roles.filters.' + key) }}
        </button>
      </div>
    </div>
    <div v-if="stats.high || stats.sensitive || stats.global" class="warning" :class="{ danger: stats.risky }">
      <TriangleAlert :size="16" />
      <span>{{ t('iam.roles.riskCount', stats) }}</span>
      <strong v-if="stats.global">{{ t('iam.roles.scopeTypes.all') }}</strong>
      <button @click="filter = 'risk'; query = ''">{{ t('iam.roles.onlyRisk') }}</button>
    </div>
    <t-alert v-if="stats.missingGrant" theme="warning" :message="t('iam.roles.missingGrant')" />
    <div v-if="current" class="matrix-body">
      <nav :aria-label="t('iam.roles.sectionPermissions')">
        <button v-for="group in visible" :key="group.id" :aria-pressed="group.id === current.id" @click="active = group.id">
          {{ t('iam.roles.modules.' + group.id) }} <span>{{ group.count }}/{{ group.total }}</span>
        </button>
      </nav>
      <div ref="table" class="matrix-table">
        <table>
          <thead><tr>
            <th>{{ t('iam.roles.colAction') }} · {{ t('iam.roles.modules.' + current.id) }}</th>
            <th v-for="col in columns" :key="col" scope="col">
              {{ header(col) }}
              <div v-if="current.items.some(d => canEdit(d, col))" class="batch">
                <button v-for="value in [true, false]" :key="String(value)"
                  :aria-label="header(col) + ' ' + t(value ? 'iam.roles.selectAll' : 'iam.roles.clear')"
                  @click="setColumn(current.items, col, value)">{{ t(value ? 'iam.roles.selectAll' : 'iam.roles.clear') }}</button>
              </div>
            </th>
          </tr></thead>
          <tbody>
            <tr v-for="def in current.items" :key="def.action" :class="{ risky: risk(def.action) === 'high' }">
              <td>
                <div class="action">
                  <span :title="def.action">{{ label(def.action) }}</span>
                  <t-tag v-if="risk(def.action)" size="small" :theme="risk(def.action) === 'high' ? 'danger' : 'warning'">{{ t('iam.roles.' + risk(def.action)) }}</t-tag>
                  <span v-if="pendingActions.has(def.action)" class="pending">{{ t('iam.roles.pending') }}</span>
                </div>
              </td>
              <td v-for="col in columns" :key="col">
                <t-tooltip v-if="kind === 'iam' && def.category !== 'iam' && col === 'allowed'" :content="t('iam.roles.locked')" :z-index="3100">
                  <LockKeyhole :size="14" :aria-label="t('iam.roles.locked')" />
                </t-tooltip>
                <label v-else :title="canEdit(def, col) ? def.action : t('iam.roles.ceiling')">
                  <input type="checkbox" :checked="!!state[def.action]?.[col]" :disabled="!canEdit(def, col)"
                    :aria-label="label(def.action) + ' · ' + header(col)"
                    @change="setColumn([def], col, ($event.target as HTMLInputElement).checked)" />
                </label>
              </td>
            </tr>
          </tbody>
        </table>
      </div>
    </div>
    <t-empty v-else :description="t('iam.roles.noMatch')" />
  </section>
</template>

<style scoped lang="less">
.matrix { container-type: inline-size; font-size: 14px; }
.tools, .filters, .action, .warning, .batch { display: flex; align-items: center; flex-wrap: wrap; gap: 8px; }
.tools :deep(.t-input__wrap) { flex: 1; min-width: 150px; }
button { background: none; color: inherit; border: 0; border-radius: 5px; font: inherit; padding: 4px 9px; cursor: pointer; min-height: 28px; }
button:hover { background: var(--td-bg-color-container-hover); }
button[aria-pressed=true] { background: var(--td-brand-color-light); color: var(--td-brand-color); font-weight: 600; }
.filters { gap: 2px; font-size: 13px; }
.warning { padding: 6px 12px; background: var(--td-warning-color-light); border-radius: 6px; }
.warning button { margin-left: auto; color: var(--td-brand-color); }
.danger, .risky { background: var(--td-error-color-light); }
.danger svg { color: var(--td-error-color); }
.matrix-body { display: grid; grid-template-columns: minmax(155px, 22%) minmax(0, 1fr); border: 1px solid var(--td-component-stroke); border-radius: 6px; overflow: hidden; }
nav { display: flex; flex-direction: column; gap: 2px; padding: 6px; overflow: auto; border-right: 1px solid var(--td-component-stroke); }
nav, .matrix-table { max-height: clamp(300px, 49vh, 470px); }
nav button { display: flex; align-items: center; justify-content: space-between; text-align: left; gap: 8px; min-height: 34px; flex-shrink: 0; overflow-wrap: anywhere; }
nav span { font-size: 12px; font-variant-numeric: tabular-nums; }
.matrix-table { overflow: auto; scroll-padding-top: 85px; }
table { width: 100%; table-layout: fixed; border-spacing: 0; overflow-wrap: anywhere; }
thead { position: sticky; top: 0; z-index: 2; background: var(--td-bg-color-secondarycontainer); }
th, td { text-align: center; padding: 5px; }
th { font-size: 13px; font-weight: 600; }
th:not(:first-child) { width: min(26%, 140px); }
th:first-child, td:first-child { text-align: left; padding-left: 14px; }
td { border-top: 1px solid var(--td-component-stroke); }
.batch { justify-content: center; gap: 0; color: var(--td-brand-color); font-weight: 400; }
.batch button { padding: 2px 5px; font-size: 12px; }
.pending { color: var(--td-text-color-secondary); font-size: 12px; background: var(--td-bg-color-secondarycontainer); padding: 1px 5px; }
label { display: grid; place-items: center; min-height: 32px; cursor: pointer; }
input { width: 16px; height: 16px; accent-color: var(--td-brand-color); cursor: inherit; }
input:disabled { cursor: not-allowed; }
td svg { color: var(--td-text-color-secondary); }
@container (max-width: 640px) {
  .matrix-body { grid-template-columns: 100%; }
  nav { flex-direction: row; border: 0; }
  .matrix-table { min-height: 240px; }
  .filters button { padding: 4px; }
  th:first-child, td:first-child { padding-left: 6px; }
}
</style>
