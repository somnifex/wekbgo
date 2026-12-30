<template>
  <div class="iam-roles-page">
    <header class="section-header">
      <div class="section-header__top">
        <div>
          <h2>{{ t('iam.roles.title') }}</h2>
        </div>
        <div class="header-actions">
          <t-button size="small" variant="outline" :loading="loading" @click="loadRoles">
            <template #icon><RefreshCw :size="14" /></template>
            {{ t('common.refresh') }}
          </t-button>
          <t-button v-if="can('iam.role.create')" size="small" theme="primary" :disabled="!catalog.length" @click="open(null)">
            <template #icon><Plus :size="14" /></template>
            {{ t('iam.roles.create') }}
          </t-button>
        </div>
      </div>
      <div class="filters-bar">
        <t-input
          v-model="filters.keyword"
          clearable
          size="small"
          class="filter-input"
          :placeholder="t('iam.roles.searchPlaceholder')"
          @enter="loadRoles"
          @clear="loadRoles"
        />
        <t-select
          v-model="filters.kind"
          size="small"
          class="filter-select"
          :options="kindFilterOptions"
          @change="loadRoles"
        />
        <t-select
          v-model="filters.status"
          size="small"
          class="filter-select"
          :options="statusFilterOptions"
          @change="loadRoles"
        />
      </div>
    </header>

    <div class="roles-body">
      <t-alert v-if="error" theme="error" :message="error" class="mb-12" />
      <t-loading :loading="loading" size="small">
        <t-empty v-if="!loading && roles.length === 0" :title="t('iam.roles.empty')" />
        <div v-else class="table-shell">
          <t-table row-key="id" :data="rows" :columns="columns" size="small" hover>
            <template #name="{ row }">
              <div class="role-identity">
                <div class="role-identity__title">
                  <span class="role-name">{{ row.name }}</span>
                  <code v-if="row.code !== row.name" class="role-code">{{ row.code }}</code>
                </div>
                <div class="badges">
                  <t-tag size="small">{{ t('iam.roles.allowedCount', { n: row.stats.allowed }) }}</t-tag>
                  <t-tag v-if="row.kind !== 'business'" size="small">{{ t('iam.roles.delegateCount', { n: row.stats.delegable }) }}</t-tag>
                  <t-tag v-if="row.stats.global" size="small" theme="warning">{{ t('iam.roles.scopeTypes.all') }}</t-tag>
                  <t-tag v-if="row.stats.risky" size="small" theme="danger">{{ t('iam.roles.hasRisk') }}</t-tag>
                </div>
                <span class="usage-summary">{{ t('iam.roles.usageSummary', { users: row.user_count, kbs: row.kb_grant_count, sas: row.service_account_count }) }}</span>
                <span v-if="row.description" class="role-desc">{{ row.description }}</span>
              </div>
            </template>
            <template #kind="{ row }">
              <t-tag size="small" variant="light" :theme="kindTheme(row.kind)">
                {{ t(`iam.roles.kinds.${row.kind}`) }}
              </t-tag>
              <div class="role-desc">{{ t('iam.roles.colKeyBind') }} · {{ row.assignable_to_key ? t('iam.roles.keyBindable') : t('iam.roles.keyNotBindable') }}</div>
            </template>
            <template #status="{ row }">
              <t-tag size="small" variant="light" :theme="row.status === 'active' ? 'success' : 'warning'">
                {{ t(`iam.roles.statuses.${row.status}`) }}
              </t-tag>
            </template>
            <template #actions="{ row }">
              <div class="row-actions">
                <t-button v-if="can('iam.role.update') || can('iam.role.permission.manage')" size="small" variant="text" @click="open(row)">
                  {{ t('common.edit') }}
                </t-button>
                <t-button size="small" variant="text" @click="review('impact', row)">
                  {{ t('iam.roles.impact') }}
                </t-button>
                <t-dropdown max-column-width="100%" v-if="canStatus(row) || can('iam.role.delete')" trigger="click" :popup-props="{ zIndex: 3100 }">
                  <t-button size="small" variant="text" shape="square" :aria-label="t('iam.roles.more')" :title="t('iam.roles.more')"><Ellipsis :size="17" /></t-button>
                  <t-dropdown-menu>
                    <t-dropdown-item v-if="canStatus(row)" @click="review(row.status === 'active' ? 'disable' : 'enable', row)">
                      {{ row.status === 'active' ? t('iam.roles.disable') : t('iam.roles.enable') }}
                    </t-dropdown-item>
                    <t-dropdown-item v-if="can('iam.role.delete')" theme="error" @click="review('delete', row)">{{ t('common.delete') }}</t-dropdown-item>
                  </t-dropdown-menu>
                </t-dropdown>
              </div>
            </template>
          </t-table>
        </div>
      </t-loading>
    </div>

    <SettingDrawer :visible="drawerVisible" width="920px" maximizable storage-key="setting-drawer:iam-role:v2"
      :title="editingRole ? t('iam.roles.editTitle') : t('iam.roles.createTitle')"
      :confirm-loading="saving" :cancel-disabled="saving" :confirm-disabled="!!editingRole && !dirty"
      :confirm-text="editingRole ? t('common.save') : t('iam.roles.create')"
      :close-on-esc-keydown="!dialog && !prompt" @confirm="submit" @update:visible="closeDrawer">
      <template #headerIcon><Shield :size="18" /></template>
      <template v-if="editingRole && editBasic && editPermissions" #header-actions>
        <t-dropdown max-column-width="100%" trigger="click" :popup-props="{ zIndex: 3100 }">
          <t-button variant="outline" size="small">{{ t('iam.roles.apply') }}<ChevronDown :size="14" /></t-button>
          <t-dropdown-menu>
            <t-dropdown-item v-for="p in presetCards" :key="p.id" :disabled="!p.available" @click="apply(p)">{{ t('iam.roles.templates.' + p.id) }}</t-dropdown-item>
          </t-dropdown-menu>
        </t-dropdown>
      </template>
      <div class="editor" :inert="saving">
        <section v-if="!editingRole" class="setting-drawer__section">
          <h4 class="setting-drawer__section-title">{{ t('iam.roles.apply') }}</h4>
          <div class="presets">
            <button v-for="p in presetCards" :key="p.id" class="choice" :disabled="!p.available" :aria-pressed="presetId === p.id"
              :title="p.available ? undefined : t('iam.roles.ceiling')" @click="apply(p)">
              <strong>{{ t('iam.roles.templates.' + p.id) }}</strong>
              <span>{{ t('iam.roles.allowedCount', { n: p.stats.allowed }) }}<template v-if="p.stats.delegable"> · {{ t('iam.roles.delegateCount', { n: p.stats.delegable }) }}</template></span>
              <TriangleAlert v-if="p.stats.risky" :size="14" :aria-label="t('iam.roles.hasRisk')" />
            </button>
          </div>
        </section>
        <section v-if="editBasic" class="setting-drawer__section">
          <div class="form-grid">
            <label><span class="form-label required">{{ t('iam.roles.codeLabel') }}</span>
              <t-input v-model="form.code" :disabled="!!editingRole" :maxlength="64" :placeholder="t('iam.roles.codePlaceholder')" />
            </label>
            <label><span class="form-label required">{{ t('iam.roles.nameLabel') }}</span>
              <t-input v-model="form.name" :maxlength="128" :placeholder="t('iam.roles.namePlaceholder')" />
            </label>
            <label><span class="form-label">{{ t('iam.roles.descriptionLabel') }}</span>
              <t-textarea v-model="form.description" :autosize="{ minRows: 1, maxRows: 3 }" :placeholder="t('iam.roles.descriptionPlaceholder')" />
            </label>
          </div>
          <div class="kind-line">
            <strong>{{ t('iam.roles.kindLabel') }}</strong>
            <label>{{ t('iam.roles.assignableToKeyLabel') }} <t-switch v-model="form.assignable_to_key" /></label>
          </div>
          <div class="kinds">
            <button v-for="item in kindOptions" :key="item.value" class="choice" :aria-pressed="form.kind === item.value" :disabled="!editPermissions" @click="switchKind(item.value)">
              <strong>{{ item.label }}</strong><span>{{ t('iam.roles.hints.' + item.value) }}</span>
            </button>
          </div>
        </section>
        <template v-if="editPermissions">
          <RolePermissionMatrix :key="matrixKey" v-model="permState" :catalog="catalog" :kind="form.kind" :ceiling="ceiling" :stats="stats" :initial="initial" />
          <RoleScopeSection v-model="form.scopes" :kind="form.kind" :can-all="canAll" :submitted="submitted" />
        </template>
      </div>
      <template #footer-left>
        <div class="summary" aria-live="polite">
          <span v-if="saveError" role="alert">{{ saveError }}</span>
          <template v-else>
            <b>{{ t('iam.roles.allowedCount', { n: stats.allowed }) }}</b>
            <span v-if="form.kind !== 'business'">{{ t('iam.roles.delegateCount', { n: stats.delegable }) }}</span>
            <span v-if="stats.high" class="red">{{ t('iam.roles.high') }} {{ stats.high }}</span>
            <span v-if="stats.global" class="red">{{ t('iam.roles.scopeTypes.all') }}</span>
          </template>
        </div>
      </template>
    </SettingDrawer>
    <RoleSaveConfirmDialog v-if="dialog" :mode="dialog.mode" :role="dialog.role" :name="dialog.mode === 'save' ? form.name : dialog.role?.name || ''"
      :grants="grants" :diff="diff" :saving="saving" @confirm="commit" @close="dismiss" />
    <t-dialog :visible="!!prompt" attach="body" :z-index="3300" :header="t('common.confirm')" width="min(440px, 94vw)"
      :confirm-btn="t('common.confirm')" :cancel-btn="t('common.cancel')" @confirm="accept" @close="prompt = null">
      {{ prompt?.message }}
    </t-dialog>
  </div>
</template>

<script setup lang="ts">
import { Plus, RefreshCw, Shield, ChevronDown, Ellipsis, TriangleAlert } from 'lucide-vue-next'
import { computed, onMounted, reactive, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { MessagePlugin } from 'tdesign-vue-next'
import SettingDrawer from '@/components/settings/SettingDrawer.vue'
import {
  createRole,
  deleteRole,
  getPermissionCatalog,
  listRoles,
  setRoleStatus,
  updateRole,
  type ActionDefinition,
  type RoleDetail,
  type RoleKind,
} from '@/api/iam'
import { useAuthStore } from '@/stores/auth'

import RolePermissionMatrix from './components/RolePermissionMatrix.vue'
import RoleScopeSection from './components/RoleScopeSection.vue'
import RoleSaveConfirmDialog from './components/RoleSaveConfirmDialog.vue'
import { changeKind, collectPermissions, diffGrants, editable, normalizeScopes, permissionState, summary, templates,
  type Grants, type PermState, type Preset, type Scope } from './rolePermissionMeta'

const { t } = useI18n()
const authStore = useAuthStore()

const loading = ref(false)
const saving = ref(false)
const error = ref('')
const roles = ref<RoleDetail[]>([])
const catalog = ref<ActionDefinition[]>([])

const filters = reactive({
  keyword: '',
  kind: '',
  status: '',
})

const drawerVisible = ref(false)
const editingRole = ref<RoleDetail | null>(null)
const form = reactive({
  code: '',
  name: '',
  description: '',
  kind: 'business' as RoleKind,
  assignable_to_key: true,
  scopes: [] as Scope[],
})
const permState = ref<PermState>({})
const submitted = ref(false)
const saveError = ref('')
const matrixKey = ref(0)
const rows = computed(() => roles.value.map(role => ({ ...role, stats: summary(role) })))
const can = (action: string) => authStore.isSystemAdmin || !!authStore.iamSummary?.allowed_actions?.includes(action)
const canStatus = (role: RoleDetail) => can(role.status === 'active' ? 'iam.role.disable' : 'iam.role.enable')
const editBasic = computed(() => !editingRole.value || can('iam.role.update'))
const editPermissions = computed(() => catalog.value.length > 0 && (!editingRole.value || can('iam.role.permission.manage')))
const ceiling = computed(() => authStore.isSystemAdmin ? null : new Set(authStore.iamSummary?.delegable_actions ?? []))
const canAll = computed(() => authStore.isSystemAdmin || !!authStore.iamSummary?.has_all_scope)
const baseline = computed<Grants>(() => ({
  kind: editingRole.value?.kind ?? 'business', permissions: editingRole.value?.permissions ?? [], scopes: editingRole.value?.scopes ?? [],
}))
const initial = computed(() => permissionState(baseline.value.permissions))
const grants = computed<Grants>(() => ({ kind: form.kind, permissions: collectPermissions(permState.value), scopes: normalizeScopes(form.scopes) }))
const stats = computed(() => summary(grants.value))
const diff = computed(() => diffGrants(baseline.value, grants.value))
const basicChanged = computed(() => {
  const role = editingRole.value
  return form.name.trim() !== (role?.name ?? '') || form.description.trim() !== (role?.description ?? '') ||
    form.assignable_to_key !== (role?.assignable_to_key ?? true) || diff.value.kind
})
const dirty = computed(() => basicChanged.value || diff.value.changed || (!editingRole.value && !!form.code.trim()))
const catalogByAction = computed(() => new Map(catalog.value.map(def => [def.action, def])))
const presetCards = computed(() => templates.map(p => ({ ...p, stats: summary(p), available: available(p) })))
const presetId = computed(() => {
  if (!form.assignable_to_key) return
  if (!grants.value.permissions.length && !grants.value.scopes.length) return 'custom'
  return templates.find(p => !diffGrants(p, grants.value).changed)?.id
})
const prompt = ref<{ message: string; proceed: () => void } | null>(null)
type Mode = 'save' | 'impact' | 'delete' | 'disable' | 'enable'
const dialog = ref<{ mode: Mode; role: RoleDetail | null } | null>(null)

const kindOptions = computed<Array<{ value: RoleKind; label: string }>>(() => [
  { value: 'business', label: t('iam.roles.kinds.business') },
  { value: 'iam', label: t('iam.roles.kinds.iam') },
  { value: 'hybrid', label: t('iam.roles.kinds.hybrid') },
])

const kindFilterOptions = computed(() => [{ value: '', label: t('iam.roles.allKinds') }, ...kindOptions.value])
const statusFilterOptions = computed(() => [
  { value: '', label: t('iam.roles.allStatuses') },
  { value: 'active', label: t('iam.roles.statuses.active') },
  { value: 'disabled', label: t('iam.roles.statuses.disabled') },
])

const columns = computed(() => [
  { colKey: 'name', title: t('iam.roles.colName'), minWidth: 150 },
  { colKey: 'kind', title: t('iam.roles.colKind'), width: 104 },
  { colKey: 'status', title: t('iam.roles.colStatus'), width: 80 },
  { colKey: 'actions', title: t('iam.roles.colActions'), width: 184, fixed: 'right' as const },
])

function kindTheme(kind: RoleKind): 'primary' | 'warning' | 'success' {
  if (kind === 'iam') return 'warning'
  if (kind === 'hybrid') return 'success'
  return 'primary'
}

function errMsg(err: any, fallbackKey: string): string {
  return err?.response?.data?.error?.message || err?.response?.data?.error || err?.message || t(fallbackKey)
}

async function loadRoles() {
  loading.value = true
  error.value = ''
  try {
    const res = await listRoles({
      kind: filters.kind || undefined,
      status: filters.status || undefined,
      keyword: filters.keyword.trim() || undefined,
    })
    roles.value = res?.data || []
  } catch (err: any) {
    error.value = errMsg(err, 'iam.roles.loadFailed')
  } finally {
    loading.value = false
  }
}

async function loadCatalog() {
  try {
    const res = await getPermissionCatalog()
    catalog.value = res?.data || []
  } catch {
    MessagePlugin.error(t('iam.roles.loadFailed'))
  }
}

function resetGrants(next: Grants) {
  form.kind = next.kind
  form.scopes = next.scopes.map(({ resource_type, resource_id }) => ({ resource_type, resource_id: resource_id ?? '' }))
  permState.value = permissionState(next.permissions)
  matrixKey.value++
}

function open(role: RoleDetail | null) {
  editingRole.value = role
  form.code = role?.code ?? ''
  form.name = role?.name ?? ''
  form.description = role?.description ?? ''
  form.assignable_to_key = role?.assignable_to_key ?? true
  resetGrants(baseline.value)
  submitted.value = false
  saveError.value = ''
  drawerVisible.value = true
}

function accept() {
  const pending = prompt.value
  prompt.value = null
  pending?.proceed()
}
function closeDrawer(visible: boolean) {
  if (visible || saving.value || prompt.value || dialog.value) return
  const proceed = () => { drawerVisible.value = false }
  if (dirty.value) prompt.value = { message: t('iam.roles.discard'), proceed }
  else proceed()
}

function available(preset: Preset) {
  if (!canAll.value && preset.scopes.some(s => s.resource_type === 'all')) return false
  return preset.permissions.every(p => {
    const def = catalogByAction.value.get(p.action)
    return def && (!p.allowed || editable(def, 'allowed', preset.kind, ceiling.value)) &&
      (!p.delegable || editable(def, 'delegable', preset.kind, ceiling.value))
  })
}
function apply(preset: Preset) {
  if (!available(preset) || presetId.value === preset.id) return
  const proceed = () => {
    resetGrants(preset.id === 'custom' ? { ...preset, kind: form.kind } : preset)
    form.assignable_to_key = preset.assignable_to_key
  }
  if (editingRole.value || diff.value.changed || !form.assignable_to_key) {
    prompt.value = { message: t('iam.roles.overwrite', { name: t('iam.roles.templates.' + preset.id) }), proceed }
  } else proceed()
}
function switchKind(kind: RoleKind) {
  if (kind === form.kind) return
  const next = changeKind(grants.value, kind, catalog.value)
  const { allowed, delegable, scopes } = diffGrants(grants.value, next)
  const proceed = () => resetGrants(next)
  if (allowed.changed || delegable.changed || scopes.changed) {
    prompt.value = { message: t('iam.roles.trim', { allowed: allowed.removed.length, delegable: delegable.removed.length, scopes: scopes.removed.length }), proceed }
  } else proceed()
}
function review(mode: Mode, role: RoleDetail | null) {
  dialog.value = { mode, role }
}
function dismiss() {
  if (!saving.value) dialog.value = null
}
function submit() {
  if (saving.value || dialog.value) return
  submitted.value = true
  saveError.value = ''
  if (!form.code.trim() || !form.name.trim()) return MessagePlugin.warning(t('iam.roles.requiredFields'))
  if (grants.value.scopes.some(s => s.resource_type !== 'all' && !s.resource_id)) return MessagePlugin.warning(t('iam.roles.scopeRequired'))
  if (editingRole.value ? diff.value.changed : stats.value.risky) review('save', editingRole.value)
  else void commit()
}

async function saveRole() {
  const role = editingRole.value
  const basic = { name: form.name.trim(), description: form.description.trim(), kind: form.kind, assignable_to_key: form.assignable_to_key }
  const { permissions, scopes } = grants.value
  if (role) {
    const changes = diff.value
    await updateRole(role.id, {
      revision: role.revision,
      ...(editBasic.value && basicChanged.value && basic),
      ...(editPermissions.value && (changes.kind || changes.allowed.changed || changes.delegable.changed) && { permissions }),
      ...(editPermissions.value && (changes.kind || changes.scopes.changed) && { scopes }),
    })
    MessagePlugin.success(t('iam.roles.updated'))
  } else {
    await createRole({ ...basic, code: form.code.trim(), permissions, scopes })
    MessagePlugin.success(t('iam.roles.created'))
  }
  drawerVisible.value = false
}

async function commit() {
  if (saving.value) return
  const { mode, role } = dialog.value ?? { mode: 'save', role: editingRole.value }
  saving.value = true
  try {
    if (mode === 'save') await saveRole()
    else if (role && mode === 'delete') {
      await deleteRole(role.id)
      MessagePlugin.success(t('iam.roles.deleted'))
    } else if (role && (mode === 'disable' || mode === 'enable')) {
      await setRoleStatus(role.id, mode === 'disable' ? 'disabled' : 'active')
      MessagePlugin.success(t('iam.roles.statusUpdated'))
    }
    await loadRoles()
  } catch (err: any) {
    const status = err?.$httpStatus ?? err?.status
    if (mode === 'save' && (status === 403 || (status === 409 && role))) {
      saveError.value = status === 409 ? t('iam.roles.conflict') : t('iam.roles.denied')
    } else MessagePlugin.error(errMsg(err, mode === 'delete' ? 'iam.roles.deleteFailed' : 'iam.roles.saveFailed'))
  } finally {
    saving.value = false
    dialog.value = null
  }
}

onMounted(async () => {
  await authStore.ensureIAMSummary()
  await Promise.all([loadCatalog(), loadRoles()])
})
</script>

<style scoped lang="less">
.iam-roles-page {
  display: flex;
  flex-direction: column;
  height: 100%;
  min-height: 0;
}
.section-header__top {
  padding-inline-end: 40px;
  flex-wrap: wrap;
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: 16px;
  margin-bottom: 12px;
  h2 {
    margin: 0 0 4px;
    font-size: var(--app-text-3xl);
    font-weight: 600;
    color: var(--td-text-color-primary);
  }
}
.header-actions {
  display: flex;
  gap: 8px;
  flex-shrink: 0;
}
.filters-bar {
  display: flex;
  flex-wrap: wrap;
  gap: 8px;
  margin-bottom: 14px;
}
.filter-input { width: 220px; }
.filter-select { width: 140px; }
.roles-body {
  flex: 1;
  min-height: 0;
  overflow: auto;
  padding-bottom: 24px;
}
.mb-12 { margin-bottom: 12px; }
.table-shell {
  border: 1px solid var(--td-component-stroke);
  border-radius: var(--app-radius-lg);
  overflow: hidden;
  background: var(--td-bg-color-container);
}
.role-identity {
  overflow-wrap: anywhere;
  display: flex;
  flex-direction: column;
  gap: 2px;
}
.role-identity__title {
  display: flex;
  align-items: center;
  gap: 8px;
  flex-wrap: wrap;
}
.role-name {
  font-weight: 500;
  color: var(--td-text-color-primary);
}
.role-code {
  font-size: var(--app-text-xs);
  padding: 1px 6px;
  border-radius: var(--app-radius-xs);
  background: var(--td-bg-color-secondarycontainer);
  color: var(--td-text-color-secondary);
}
.role-desc, .usage-summary {
  font-size: var(--app-text-sm);
  color: var(--td-text-color-secondary);
}
.row-actions {
  display: flex;
  flex-wrap: wrap;
  gap: 4px;
}
.badges, .summary, .kind-line, .kind-line label { display: flex; gap: 6px; align-items: center; flex-wrap: wrap; }
.badges { margin: 4px 0; }
.editor { container-type: inline-size; }
.kind-line { justify-content: space-between; }
.form-grid, .presets, .kinds { display: grid; gap: 8px; grid-template-columns: repeat(3, minmax(0, 1fr)); }
.presets { grid-template-columns: 1fr 1fr 1.1fr 1.4fr 1fr; }
.editor :deep(.setting-drawer__section) { gap: 10px; padding-bottom: 12px; }
.choice {
  position: relative;
  display: flex;
  flex-direction: column;
  align-items: flex-start;
  justify-content: center;
  gap: 4px;
  border: 1px solid var(--td-component-stroke);
  border-radius: 6px;
  background: var(--td-bg-color-container);
  padding: 8px 10px;
  font: inherit;
  text-align: left;
  color: var(--td-text-color-primary);
  cursor: pointer;
  overflow-wrap: anywhere;
  span { color: var(--td-text-color-secondary); font-size: 12px; }
  svg { position: absolute; right: 7px; top: 10px; color: var(--td-warning-color); }
  &:has(svg) strong { padding-right: 14px; }
  &:disabled { opacity: .6; cursor: not-allowed; }
  &:hover:not(:disabled), &[aria-pressed=true] { border-color: var(--td-brand-color); }
  &[aria-pressed=true] { color: var(--td-brand-color); background: var(--td-brand-color-light); }
}
.summary { font-size: 13px; text-align: left; overflow-wrap: anywhere; }
.red, [role=alert] { color: var(--td-error-color); }
.form-label {
  display: block;
  margin-bottom: 6px;
  font-size: var(--app-text-md);
  font-weight: 500;
  color: var(--td-text-color-primary);
  &.required::after {
    content: ' *';
    color: var(--td-error-color);
  }
}
@container (max-width: 710px) {
  .presets, .form-grid { grid-template-columns: repeat(2, minmax(0, 1fr)); }
  .form-grid label:last-child { grid-column: 1 / -1; }
  .choice { padding: 8px; }
}
@container (max-width: 460px) {
  .kinds { grid-template-columns: 1fr; }
  .kinds .choice { flex-direction: row; justify-content: flex-start; align-items: center; gap: 10px; }
}
</style>
