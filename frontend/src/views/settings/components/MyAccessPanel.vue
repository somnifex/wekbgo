<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { ArrowLeft, Check, ChevronDown, ChevronRight, Minus, RefreshCw } from 'lucide-vue-next'
import {
  getMyAccessSummary, listMyKBPermissions, type MyAccessSummary, type MyKBFilter,
  type MyKBPage, type MyKBSource, type MyKBAccess, type MyRole,
} from '@/api/iam'
import { actionKey } from '@/views/iam/rolePermissionMeta'
import { accessMatrix } from './accessMatrix'

const pane = defineModel<'profile' | 'roles' | 'libraries'>('pane', { required: true })
const admin = defineModel<boolean>('admin', { required: true })
const { t, te, locale } = useI18n()
const levels = ['read', 'write', 'manage', 'full', 'custom'] as const
const origins = ['role', 'direct', 'owner', 'all_users', 'system_admin', 'assigned'] as const
const initialFilters = (): MyKBFilter => ({ keyword: '', level: '', role_id: '', source: '', page: 1, page_size: 20 })
const filters = ref(initialFilters())
const search = ref('')
const summary = ref<MyAccessSummary>()
const list = ref<MyKBPage>()
const loading = ref(false)
const failed = ref(false)
const refresh = ref(0)
const expanded = ref('')
const showAll = ref(false)
const heading = ref<HTMLElement>()
const active = computed(() => summary.value?.roles.filter(r => r.status === 'active') ?? [])
const roles = computed(() => new Map(active.value.map(r => [r.role_id, r])))
const sections = computed(() => [
  { title: t('myAccess.active'), roles: active.value },
  { title: t('myAccess.other'), roles: summary.value?.roles.filter(r => r.status !== 'active') ?? [] },
])
const inList = computed(() => pane.value === 'libraries')
const levelOptions = computed(() => levels.filter(level => level !== 'custom' || summary.value?.knowledge_base_stats.custom || filters.value.level === level))
const actionLabel = (action: string) => te(actionKey(action)) ? t(actionKey(action)) : t('iam.roles.modules.other')
const date = (stamp: string) => new Date(stamp).toLocaleString(locale.value, { dateStyle: 'medium', timeStyle: 'short' })
const roleLabel = (role: MyRole) => summary.value?.roles.some(r => r.role_name === role.role_name && r.role_id !== role.role_id)
  ? role.role_name + ' (' + role.role_code + ')' : role.role_name
function sourceLabel(source: MyKBSource) {
  const role = source.role_id && roles.value.get(source.role_id)
  return role ? roleLabel(role) : t('myAccess.' + source.type)
}
function originText(kb: MyKBAccess, fromRole: boolean) {
  return kb.sources.filter(s => (s.type === 'role') === fromRole).map(sourceLabel).join(' · ')
}
function openLibraries(role = '') {
  search.value = ''
  filters.value = { ...initialFilters(), role_id: role }
  pane.value = 'libraries'
}
function filter(change: Partial<MyKBFilter>) {
  const next = { ...filters.value, ...change, page: 1 }
  if (next.role_id && next.source && !['role', 'assigned'].includes(next.source)) {
    if ('role_id' in change) next.source = ''
    else next.role_id = ''
  }
  filters.value = next
}
watch([search, inList], ([value, visible], _, cleanup) => {
  if (!visible || value.trim() === filters.value.keyword) return
  const timer = setTimeout(() => filter({ keyword: value.trim() }), 250)
  cleanup(() => clearTimeout(timer))
})
watch(pane, () => {
  heading.value?.focus?.({ preventScroll: true })
  heading.value?.closest('.user-profile')?.scrollIntoView?.({ block: 'start' })
}, { flush: 'post' })
watch([inList, filters, refresh], async ([detail, query], _, cleanup) => {
  let current = true
  cleanup(() => { current = false })
  expanded.value = ''
  list.value = undefined
  loading.value = true
  failed.value = false
  try {
    const response = detail ? await listMyKBPermissions(query) : await getMyAccessSummary()
    if (!current) return
    if (!response.success || !response.data) throw new Error()
    const data = response.data
    summary.value = data
    admin.value = data.is_system_admin
    if ('items' in data) {
      const page = data as MyKBPage
      if (query.page > 1 && !page.items.length) {
        filter({})
        return
      }
      list.value = page
    }
  } catch {
    if (current) {
      summary.value = undefined
      failed.value = true
    }
  } finally {
    if (current) loading.value = false
  }
}, { immediate: true })
</script>

<template>
  <section ref="heading" tabindex="-1" class="my-access" :aria-busy="loading">
    <header v-if="pane !== 'profile'" class="toolbar">
      <t-button variant="text" size="small" @click="pane = 'profile'">
        <template #icon><ArrowLeft :size="15" /></template>{{ t('userProfile.title') }}
      </t-button>
      <t-button variant="outline" size="small" :loading="loading" @click="refresh++">
        <template #icon><RefreshCw :size="14" /></template>{{ t('common.refresh') }}
      </t-button>
    </header>
    <template v-if="pane === 'profile' && summary && !loading">
      <div class="overview">
        <div class="toolbar">
          <h3>{{ t('myAccess.roles') }} · {{ active.length }}</h3>
          <t-button variant="text" theme="primary" size="small" @click="pane = 'roles'">
            {{ t('myAccess.details') }}<ChevronRight :size="14" />
          </t-button>
        </div>
        <div class="chips">
          <span v-for="role in active" :key="role.role_id" class="chip">{{ roleLabel(role) }}</span>
          <span v-if="!active.length" class="hint">{{ t('myAccess.noRoles') }}</span>
        </div>
      </div>
      <div class="overview">
        <div class="toolbar">
          <h3>{{ t('myAccess.libraries') }} · {{ summary.knowledge_base_stats.total }}</h3>
          <t-button variant="text" theme="primary" size="small" @click="openLibraries()">
            {{ t('myAccess.details') }}<ChevronRight :size="14" />
          </t-button>
        </div>
        <div class="chips">
          <span v-for="level in levelOptions" :key="level" class="badge" :class="level">
            {{ t('myAccess.' + level) }} <b>{{ summary.knowledge_base_stats[level] }}</b>
          </span>
        </div>
      </div>
    </template>
    <template v-if="pane === 'roles' && summary && !loading">
      <h2>{{ t('myAccess.roles') }}</h2>
      <template v-for="section in sections" :key="section.title">
        <h3 v-if="section.roles.length" class="role-heading">{{ section.title }} · {{ section.roles.length }}</h3>
        <article v-for="role in section.roles" :key="role.role_id" class="role-row">
          <strong>{{ roleLabel(role) }}<small>{{ t('iam.roles.kinds.' + role.role_kind) }}</small></strong>
          <div>
            <span :class="{ current: role.status === 'active' }">{{ t('myAccess.' + role.status) }}</span>
            <small>{{ role.starts_at ? date(role.starts_at) : t('myAccess.immediate') }} – {{ role.expires_at ? date(role.expires_at) : t('myAccess.forever') }}</small>
          </div>
          <t-button v-if="role.status === 'active' && role.knowledge_base_count" size="small" variant="text" theme="primary"
            @click="openLibraries(role.role_id)">
            {{ t('myAccess.count', { n: role.knowledge_base_count }) }}<ChevronRight :size="14" />
          </t-button>
          <span v-else-if="role.status === 'active'" class="hint">{{ t('myAccess.count', { n: 0 }) }}</span>
        </article>
      </template>
      <p v-if="!summary.roles.length" class="hint">{{ t('myAccess.noRoles') }}</p>
    </template>
    <template v-if="inList">
      <h2>{{ t('myAccess.libraries') }}</h2>
      <div class="chips levels">
        <button type="button" :aria-pressed="!filters.level" @click="filter({ level: '' })">{{ t('common.all') }} {{ summary?.knowledge_base_stats.total }}</button>
        <button type="button" v-for="level in levelOptions" :key="level" :aria-pressed="filters.level === level" @click="filter({ level })">
          {{ t('myAccess.' + level) }} {{ summary?.knowledge_base_stats[level] }}
        </button>
      </div>
      <div class="filters">
        <t-input v-model="search" clearable :placeholder="t('myAccess.search')" :aria-label="t('myAccess.search')" />
        <label class="select">
          <select :value="filters.source" :aria-label="t('myAccess.sources')" @change="filter({ source: ($event.target as HTMLSelectElement).value as MyKBFilter['source'] })">
            <option value="">{{ t('myAccess.sources') }}</option>
            <option v-for="source in origins" :key="source" :value="source">{{ t('myAccess.' + source) }}</option>
          </select>
          <ChevronDown :size="14" aria-hidden="true" />
        </label>
        <label class="select">
          <select :value="filters.role_id" :aria-label="t('myAccess.allRoles')" @change="filter({ role_id: ($event.target as HTMLSelectElement).value })">
            <option value="">{{ t('myAccess.allRoles') }}</option>
            <option v-if="filters.role_id && !roles.has(filters.role_id)" :value="filters.role_id">{{ t('myAccess.inactive') }}</option>
            <option v-for="role in active" :key="role.role_id" :value="role.role_id">{{ roleLabel(role) }}</option>
          </select>
          <ChevronDown :size="14" aria-hidden="true" />
        </label>
      </div>
      <template v-if="list">
        <div class="toolbar hint" aria-live="polite">
          <span>{{ t('myAccess.count', { n: list.total }) }}</span>
          <span>{{ t('myAccess.asOf', { time: date(list.evaluated_at) }) }}</span>
        </div>
        <p v-if="!list.items.length" class="empty">{{ t('myAccess.empty') }}</p>
        <div v-else class="libraries">
          <div class="grid labels">
            <span>{{ t('common.knowledgeBase') }}</span><span>{{ t('myAccess.effective') }}</span>
            <span>{{ t('myAccess.role') }}</span><span>{{ t('myAccess.personal') }}</span>
          </div>
          <article v-for="kb in list.items" :key="kb.kb_id">
            <button type="button" class="grid entry" :aria-expanded="expanded === kb.kb_id" @click="expanded = expanded === kb.kb_id ? '' : kb.kb_id">
              <strong>{{ kb.kb_name }}</strong>
              <span><span class="badge" :class="kb.level">{{ t('myAccess.' + kb.level) }}</span>
                <small v-if="kb.limited">{{ t('myAccess.limited') }}</small>
              </span>
              <span v-for="fromRole in [true, false]" :key="String(fromRole)" class="origin">
                <small>{{ t(fromRole ? 'myAccess.role' : 'myAccess.personal') }}</small>
                {{ originText(kb, fromRole) || '—' }}
              </span>
              <ChevronDown :size="16" class="chevron" />
            </button>
            <div v-if="expanded === kb.kb_id" class="detail">
              <div class="toolbar">
                <strong>{{ t('myAccess.matrix') }}</strong>
                <t-checkbox v-model="showAll">{{ t('myAccess.showAll') }}</t-checkbox>
              </div>
              <div class="scroll" tabindex="0">
                <table :aria-label="kb.kb_name">
                  <thead><tr>
                    <th scope="col">{{ t('iam.roles.colAction') }}</th>
                    <th v-for="src in kb.sources" :key="src.role_id || src.type" scope="col">
                      {{ sourceLabel(src) }}
                      <small v-if="src.expires_at">{{ t('myAccess.until', { time: date(src.expires_at) }) }}</small>
                      <small v-else-if="src.type === 'role' || src.type === 'direct'">{{ t('myAccess.forever') }}</small>
                    </th>
                    <th scope="col">{{ t('myAccess.effective') }}</th>
                  </tr></thead>
                  <tbody v-for="group in accessMatrix(kb, list.all_actions, showAll)" :key="group.group">
                    <tr><th scope="rowgroup" :colspan="kb.sources.length + 2" class="module">{{ t('iam.roles.modules.' + group.group) }}</th></tr>
                    <tr v-for="row in group.rows" :key="row.action">
                      <th scope="row">{{ actionLabel(row.action) }}</th>
                      <td v-for="(hit, i) in [...row.hits, row.allowed]" :key="i" :class="{ hit }" :aria-label="t(hit ? 'common.yes' : 'common.no')">
                        <Check v-if="hit" :size="16" aria-hidden="true" />
                        <Minus v-else :size="14" aria-hidden="true" />
                      </td>
                    </tr>
                  </tbody>
                </table>
              </div>
            </div>
          </article>
        </div>
        <t-pagination v-if="list.total > list.page_size" size="small" :total="list.total" :current="list.page" :page-size="list.page_size"
          :show-page-size="false" :show-total="false" @current-change="(page: number) => filters = { ...filters, page }" />
      </template>
    </template>
    <div v-if="loading" class="empty" role="status"><t-loading size="small" /> {{ t('common.loading') }}</div>
    <div v-else-if="failed" class="toolbar overview" role="alert">
      {{ t('myAccess.failed') }}<t-button variant="outline" size="small" @click="refresh++">{{ t('common.retry') }}</t-button>
    </div>
  </section>
</template>

<style scoped lang="less">
.my-access {
  min-width: 0;
  color: var(--td-text-color-primary);
  font-size: var(--app-text-base);
  overflow-wrap: anywhere;
  container-type: inline-size;
  h2 { margin: 16px 0; font-size: var(--app-text-3xl); }
  h3 { margin: 0; font-size: var(--app-text-lg); font-weight: 500; }
  small, .hint { color: var(--td-text-color-secondary); font-size: var(--app-text-md); }
  small { display: block; margin-top: 4px; font-weight: 400; }
  p { line-height: 1.65; margin: 8px 0 16px; }
  &:focus { outline: none; }
  strong { font-weight: 500; }
  :focus-visible { outline: 2px solid var(--td-brand-color); outline-offset: 2px; }
  .levels button, .entry { color: inherit; font: inherit; cursor: pointer; background: none; border: none; }
  :deep(.t-button svg) { flex-shrink: 0; margin-inline: 3px; }
}
.overview { padding: 18px 0; border-bottom: 1px solid var(--td-component-stroke); }
.toolbar, .chips { display: flex; flex-wrap: wrap; align-items: center; gap: 8px; }
.toolbar { justify-content: space-between; }
.chips { margin-top: 10px; }
.chip, .badge, .levels button {
  border-radius: var(--td-radius-medium);
  padding: 4px 9px;
  background: var(--td-bg-color-secondarycontainer);
  font-size: var(--app-text-md);
}
.badge {
  display: inline-flex;
  gap: 7px;
  &.read { background: var(--td-success-color-1); color: var(--td-success-color-7); }
  &.write { background: var(--td-brand-color-1); color: var(--td-brand-color-7); }
  &.manage { background: var(--td-warning-color-1); color: var(--td-warning-color-8); }
  &.full { color: #7440be; background: #f0e8ff; }
}
:global(:root[theme-mode='dark'] .my-access .badge.full) { color: #d5b9ff; background: #402969; }
.my-access .role-heading { margin: 24px 0 0; color: var(--td-text-color-secondary); }
.role-row {
  display: grid;
  grid-template-columns: 1fr 1.6fr 1fr;
  align-items: center;
  gap: 12px;
  padding: 16px 0;
  border-bottom: 1px solid var(--td-component-stroke);
  > :nth-child(3) { justify-self: end; }
  .current { color: var(--td-success-color-7); }
}
.my-access .levels button {
  padding: 6px 10px;
  background: var(--td-bg-color-secondarycontainer);
  &:hover { background: var(--td-bg-color-container-hover); }
  &[aria-pressed='true'] { background: var(--td-brand-color); color: var(--td-bg-color-container); }
}
.filters { display: grid; grid-template-columns: 1.35fr 1fr 1fr; gap: 8px; margin: 16px 0; }
.select {
  position: relative;
  min-width: 0;
  svg { position: absolute; right: 8px; top: 50%; transform: translateY(-50%); pointer-events: none; }
  select {
    appearance: none;
    width: 100%;
    height: 32px;
    padding: 0 26px 0 8px;
    color: inherit;
    background: var(--td-bg-color-container);
    border: 1px solid var(--td-border-level-2-color);
    border-radius: var(--td-radius-default);
    font: inherit;
    text-overflow: ellipsis;
    cursor: pointer;
    &:hover { border-color: var(--td-brand-color); }
  }
}
.libraries { margin: 12px 0 18px; border-bottom: 1px solid var(--td-component-stroke); }
.empty { padding: 24px 0; text-align: center; color: var(--td-text-color-secondary); }
.grid { display: grid; grid-template-columns: 1.2fr 1fr 1.2fr 1fr 16px; gap: 10px; padding: 13px; align-items: center; text-align: left; width: 100%; box-sizing: border-box; }
.labels, .module { color: var(--td-text-color-secondary); background: var(--td-bg-color-secondarycontainer); font-size: var(--app-text-md); }
.my-access .libraries .entry { border-top: 1px solid var(--td-component-stroke); &:hover { background: var(--td-bg-color-container-hover); } }
.entry[aria-expanded='true'] .chevron { transform: rotate(180deg); }
.origin small { display: none; }
.detail { padding: 12px; }
.scroll { overflow: auto; max-height: 46vh; margin-top: 12px; }
table { width: 100%; border-spacing: 0; text-align: center; font-size: var(--app-text-md); }
th, td { min-width: 92px; max-width: 180px; padding: 8px; border-bottom: 1px solid var(--td-component-stroke); }
th { font-weight: 500; &:first-child { text-align: left; } }
thead th, th[scope='row'] { position: sticky; background: var(--td-bg-color-container); }
thead th { top: 0; z-index: 2; }
th[scope='row'], thead th:first-child { left: 0; }
thead th:first-child { z-index: 3; }
td svg { vertical-align: middle; color: var(--td-text-color-placeholder); }
.hit svg { color: var(--td-success-color-7); }
@container (max-width: 540px) {
  .role-row {
    grid-template-columns: minmax(0, 1fr) fit-content(55%);
    :deep(.t-button__text) { white-space: normal; }
    gap: 8px;
    > div { grid-column: 1 / -1; display: flex; gap: 8px; align-items: baseline; }
    > div span { flex-shrink: 0; }
    > :nth-child(3) { grid-area: 1 / 2; }
  }
  .filters { grid-template-columns: 1fr 1fr; > :first-child { grid-column: 1 / -1; } }
  .labels { display: none; }
  .entry { grid-template-columns: 1fr 1fr 16px; padding: 14px 0; .chevron { grid-area: 1 / 3; } }
  .origin { align-self: start; }
  .origin small { display: block; margin: 0 0 4px; }
  .detail { padding: 8px 0 16px; }
  th, td { min-width: 102px; padding: 8px 6px; }
  .my-access :deep(.t-button), .my-access .levels button { min-height: 36px; }
  .my-access .levels { gap: 6px; button { padding-inline: 7px; } }
  .my-access :deep(.t-pagination) { overflow-x: auto; }
}
</style>
