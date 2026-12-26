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
          <t-button v-if="can('iam.role.create')" size="small" theme="primary" :disabled="!catalog.length" @click="openCreate">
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
        <t-empty v-if="!loading && roles.length === 0" :description="t('iam.roles.empty')" />
        <div v-else class="table-shell">
          <t-table row-key="id" :data="roles" :columns="columns" size="small" hover>
            <template #name="{ row }">
              <div class="role-identity">
                <div class="role-identity__title">
                  <span class="role-name">{{ row.name }}</span>
                  <code class="role-code">{{ row.code }}</code>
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
                <t-button v-if="can('iam.role.update') || can('iam.role.permission.manage')" size="small" variant="text" @click="openEdit(row)">
                  {{ t('common.edit') }}
                </t-button>
                <t-button size="small" variant="text" @click="openImpact(row)">
                  {{ t('iam.roles.impact') }}
                </t-button>
                <t-button v-if="can(row.status === 'active' ? 'iam.role.disable' : 'iam.role.enable')" size="small" variant="text" @click="toggleStatus(row)">
                  {{ row.status === 'active' ? t('iam.roles.disable') : t('iam.roles.enable') }}
                </t-button>
                <t-popconfirm v-if="can('iam.role.delete')"
                  :content="t('iam.roles.deleteConfirm', { name: row.name })"
                  :confirm-btn="{ content: t('common.delete'), theme: 'danger' }"
                  :cancel-btn="{ content: t('common.cancel') }"
                  @confirm="handleDelete(row)"
                >
                  <t-button size="small" variant="text" theme="danger">
                    {{ t('common.delete') }}
                  </t-button>
                </t-popconfirm>
              </div>
            </template>
          </t-table>
        </div>
      </t-loading>
    </div>

    <SettingDrawer
      v-model:visible="drawerVisible"
      :title="editingRole ? t('iam.roles.editTitle') : t('iam.roles.createTitle')"
      width="680px"
      :confirm-loading="saving"
      :confirm-text="editingRole ? t('common.save') : t('iam.roles.create')"
      storage-key="setting-drawer:iam-role"
      @confirm="saveRole"
      @cancel="drawerVisible = false"
    >
      <template #headerIcon><Shield :size="18" /></template>

      <section v-if="editBasic" class="setting-drawer__section">
        <h4 class="setting-drawer__section-title">{{ t('iam.roles.sectionBasic') }}</h4>
        <div class="form-grid">
          <div class="form-item">
            <label class="form-label required">{{ t('iam.roles.codeLabel') }}</label>
            <t-input
              v-model="form.code"
              :disabled="!!editingRole"
              :maxlength="64"
              :placeholder="t('iam.roles.codePlaceholder')"
            />
          </div>
          <div class="form-item">
            <label class="form-label required">{{ t('iam.roles.nameLabel') }}</label>
            <t-input
              v-model="form.name"
              :maxlength="128"
              :placeholder="t('iam.roles.namePlaceholder')"
            />
          </div>
        </div>
        <div class="form-item">
          <label class="form-label">{{ t('iam.roles.descriptionLabel') }}</label>
          <t-textarea
            v-model="form.description"
            :autosize="{ minRows: 2, maxRows: 3 }"
            :placeholder="t('iam.roles.descriptionPlaceholder')"
          />
        </div>
        <div class="form-grid">
          <div class="form-item">
            <label class="form-label required">{{ t('iam.roles.kindLabel') }}</label>
            <t-select v-model="form.kind" :disabled="!!editingRole && !editPermissions" :options="kindOptions" :popup-props="{ zIndex: 3100 }" />
          </div>
          <div class="form-item switch-item">
            <label class="form-label">{{ t('iam.roles.assignableToKeyLabel') }}</label>
            <t-switch v-model="form.assignable_to_key" />
          </div>
        </div>
      </section>

      <section v-if="editPermissions" class="setting-drawer__section">
        <h4 class="setting-drawer__section-title">{{ t('iam.roles.sectionPermissions') }}</h4>
        <div v-for="group in groupedCatalog" :key="group.resource" class="perm-group">
          <div class="perm-group__header">
            <span class="perm-group__title">{{ t(group.resource === 'knowledge_base' ? 'iam.roles.impactKnowledgeBases' : 'settings.navGroups.iam') }}</span>
          </div>
          <div class="perm-matrix" :class="{ 'perm-matrix--simple': !showDelegableColumn }">
            <div class="perm-row perm-row--head">
              <span>{{ t('iam.roles.colAction') }}</span>
              <span class="perm-col-check">{{ t('iam.roles.colAllowed') }}</span>
              <span v-if="showDelegableColumn" class="perm-col-check">{{ t('iam.roles.colDelegable') }}</span>
            </div>
            <div v-for="def in group.items" :key="def.action" class="perm-row">
              <div class="perm-action-meta">
                <span>{{ t('iam.actions.' + def.action.replaceAll('.', '_'), t('system.globalSettings.audit.objects.other')) }}</span>
              </div>
              <div class="perm-col-check">
                <t-checkbox
                  :model-value="permState[def.action]?.allowed === true"
                  :disabled="!canAssignAction(def)"
                  @change="(val: boolean) => setPermAllowed(def.action, val)"
                />
              </div>
              <div v-if="showDelegableColumn" class="perm-col-check">
                <t-checkbox
                  :model-value="permState[def.action]?.delegable === true"
                  :disabled="!def.delegable || !canDelegateAction(def)"
                  @change="(val: boolean) => setPermDelegable(def.action, val)"
                />
              </div>
            </div>
          </div>
        </div>
      </section>

      <section v-if="editPermissions && showScopesSection" class="setting-drawer__section">
        <div class="section-title-row">
          <h4 class="setting-drawer__section-title">{{ t('iam.roles.sectionScopes') }}</h4>
          <t-button size="small" variant="outline" @click="addScopeRow">
            <template #icon><Plus :size="14" /></template>
            {{ t('iam.roles.addScope') }}
          </t-button>
        </div>
        <div v-if="form.scopes.length === 0" class="scope-empty">
          {{ t('iam.roles.scopesEmpty') }}
        </div>
        <div v-for="(scope, idx) in form.scopes" :key="idx" class="scope-row">
          <t-select
            v-model="scope.resource_type"
            class="scope-type"
            :options="scopeTypeOptions"
            :popup-props="{ zIndex: 3100 }"
            @change="() => { if (scope.resource_type === 'all') scope.resource_id = '*' }"
          />
          <t-input
            v-model="scope.resource_id"
            class="scope-id"
            :disabled="scope.resource_type === 'all'"
            :placeholder="scope.resource_type === 'all' ? '*' : t('iam.roles.scopeIdPlaceholder')"
          />
          <t-button size="small" variant="text" theme="danger" @click="form.scopes.splice(idx, 1)">
            {{ t('common.delete') }}
          </t-button>
        </div>
      </section>
    </SettingDrawer>

    <t-dialog
      v-model:visible="impactVisible"
      attach="body"
      :z-index="3100"
      :header="t('iam.roles.impactTitle', { name: impactRoleName })"
      :footer="false"
      width="460px"
    >
      <t-loading :loading="impactLoading" size="small">
        <dl v-if="impactData" class="impact-list">
          <div class="impact-item">
            <dt>{{ t('iam.roles.impactUsers') }}</dt>
            <dd>{{ impactData.affected_users }}</dd>
          </div>
          <div class="impact-item">
            <dt>{{ t('iam.roles.impactServiceAccounts') }}</dt>
            <dd>{{ impactData.affected_service_accounts }}</dd>
          </div>
          <div class="impact-item">
            <dt>{{ t('iam.roles.impactApiKeys') }}</dt>
            <dd>{{ impactData.affected_api_keys }}</dd>
          </div>
          <div class="impact-item">
            <dt>{{ t('iam.roles.impactMcpEndpoints') }}</dt>
            <dd>{{ impactData.affected_mcp_endpoints }}</dd>
          </div>
          <div class="impact-item">
            <dt>{{ t('iam.roles.impactKnowledgeBases') }}</dt>
            <dd>{{ impactData.affected_knowledge_bases }}</dd>
          </div>
        </dl>
      </t-loading>
    </t-dialog>
  </div>
</template>

<script setup lang="ts">
import { Plus, RefreshCw, Shield } from 'lucide-vue-next'
import { computed, onMounted, reactive, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { MessagePlugin } from 'tdesign-vue-next'
import SettingDrawer from '@/components/settings/SettingDrawer.vue'
import {
  createRole,
  deleteRole,
  getPermissionCatalog,
  listRoles,
  previewRoleImpact,
  setRoleStatus,
  updateRole,
  type ActionDefinition,
  type RoleDetail,
  type RoleImpactPreview,
  type RoleKind,
} from '@/api/iam'
import { useAuthStore } from '@/stores/auth'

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
  scopes: [] as Array<{ resource_type: 'all' | 'user' | 'knowledge_base' | 'role'; resource_id: string }>,
})
const permState = reactive<Record<string, { allowed: boolean; delegable: boolean }>>({})

const impactVisible = ref(false)
const impactLoading = ref(false)
const impactRoleName = ref('')
const impactData = ref<RoleImpactPreview | null>(null)

const kindFilterOptions = computed(() => [
  { value: '', label: t('iam.roles.allKinds') },
  { value: 'business', label: t('iam.roles.kinds.business') },
  { value: 'iam', label: t('iam.roles.kinds.iam') },
  { value: 'hybrid', label: t('iam.roles.kinds.hybrid') },
])

const statusFilterOptions = computed(() => [
  { value: '', label: t('iam.roles.allStatuses') },
  { value: 'active', label: t('iam.roles.statuses.active') },
  { value: 'disabled', label: t('iam.roles.statuses.disabled') },
])

const kindOptions = computed(() => [
  { value: 'business', label: t('iam.roles.kinds.business') },
  { value: 'iam', label: t('iam.roles.kinds.iam') },
  { value: 'hybrid', label: t('iam.roles.kinds.hybrid') },
])

const scopeTypeOptions = computed(() => [
  { value: 'all', label: t('iam.roles.scopeTypes.all') },
  { value: 'user', label: t('iam.roles.scopeTypes.user') },
  { value: 'knowledge_base', label: t('iam.roles.scopeTypes.kb') },
  { value: 'role', label: t('iam.roles.scopeTypes.role') },
])

const columns = computed(() => [
  { colKey: 'name', title: t('iam.roles.colName'), minWidth: 150 },
  { colKey: 'kind', title: t('iam.roles.colKind'), width: 104 },
  { colKey: 'status', title: t('iam.roles.colStatus'), width: 80 },
  { colKey: 'actions', title: t('iam.roles.colActions'), width: 226, fixed: 'right' as const },
])

const can = (action: string) => authStore.isSystemAdmin || authStore.iamSummary?.allowed_actions.includes(action)
const editBasic = computed(() => !editingRole.value || can('iam.role.update'))
const editPermissions = computed(() => !editingRole.value || (can('iam.role.permission.manage') && catalog.value.length > 0))
const showDelegableColumn = computed(() => form.kind === 'iam' || form.kind === 'hybrid')
const showScopesSection = computed(() => form.kind === 'iam' || form.kind === 'hybrid')

const groupedCatalog = computed(() => {
  const map = new Map<string, ActionDefinition[]>()
  for (const item of catalog.value) {
    if (!item.assignable) continue
    if (form.kind === 'business' && item.category === 'iam') continue
    const list = map.get(item.resource) || []
    list.push(item)
    map.set(item.resource, list)
  }
  return Array.from(map.entries()).map(([resource, items]) => ({ resource, items }))
})

function kindTheme(kind: RoleKind): 'primary' | 'warning' | 'success' {
  if (kind === 'iam') return 'warning'
  if (kind === 'hybrid') return 'success'
  return 'primary'
}

function canAssignAction(def: ActionDefinition): boolean {
  if (form.kind === 'iam' && def.category !== 'iam') return false
  if (authStore.isSystemAdmin) return true
  const delegable = authStore.iamSummary?.delegable_actions || []
  return delegable.includes(def.action)
}

function canDelegateAction(def: ActionDefinition): boolean {
  if (!def.delegable) return false
  if (authStore.isSystemAdmin) return true
  const delegable = authStore.iamSummary?.delegable_actions || []
  return delegable.includes(def.action)
}

function setPermAllowed(action: string, allowed: boolean) {
  if (!permState[action]) permState[action] = { allowed: false, delegable: false }
  permState[action].allowed = allowed
}

function setPermDelegable(action: string, delegable: boolean) {
  if (!permState[action]) permState[action] = { allowed: false, delegable: false }
  permState[action].delegable = delegable
}

function resetForm(role: RoleDetail | null) {
  form.code = role?.code || ''
  form.name = role?.name || ''
  form.description = role?.description || ''
  form.kind = role?.kind || 'business'
  form.assignable_to_key = role ? role.assignable_to_key : true
  form.scopes = (role?.scopes || []).map((s) => ({
    resource_type: s.resource_type,
    resource_id: s.resource_id || (s.resource_type === 'all' ? '*' : ''),
  }))
  for (const key of Object.keys(permState)) delete permState[key]
  for (const def of catalog.value) {
    permState[def.action] = { allowed: false, delegable: false }
  }
  for (const p of role?.permissions || []) {
    permState[p.action] = { allowed: p.allowed, delegable: p.delegable }
  }
}

function addScopeRow() {
  form.scopes.push({ resource_type: 'knowledge_base', resource_id: '' })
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

function openCreate() {
  editingRole.value = null
  resetForm(null)
  drawerVisible.value = true
}

function openEdit(role: RoleDetail) {
  editingRole.value = role
  resetForm(role)
  drawerVisible.value = true
}

function collectPermissions() {
  const out: Array<{ action: string; allowed: boolean; delegable: boolean }> = []
  for (const def of catalog.value) {
    const st = permState[def.action]
    if (!st || (form.kind === 'business' && def.category === 'iam')) continue
    const allowed = form.kind === 'iam' && def.category !== 'iam' ? false : st.allowed
    const delegable = showDelegableColumn.value && def.delegable ? st.delegable : false
    if (allowed || delegable) {
      out.push({ action: def.action, allowed, delegable })
    }
  }
  return out
}

function collectScopes() {
  if (!showScopesSection.value) return []
  return form.scopes
    .map((s) => ({
      resource_type: s.resource_type,
      resource_id: s.resource_type === 'all' ? '*' : s.resource_id.trim(),
    }))
    .filter((s) => s.resource_type === 'all' || s.resource_id.length > 0)
}

async function saveRole() {
  if (saving.value) return
  if (!form.code.trim() || !form.name.trim()) {
    MessagePlugin.warning(t('iam.roles.requiredFields'))
    return
  }
  saving.value = true
  try {
    const permissions = collectPermissions()
    const scopes = collectScopes()
    if (editingRole.value) {
      await updateRole(editingRole.value.id, {
        revision: editingRole.value.revision,
        ...(editBasic.value && {
          name: form.name.trim(),
          description: form.description.trim(),
          kind: form.kind,
          assignable_to_key: form.assignable_to_key,
        }),
        ...(editPermissions.value && { permissions, scopes }),
      })
      MessagePlugin.success(t('iam.roles.updated'))
    } else {
      await createRole({
        code: form.code.trim(),
        name: form.name.trim(),
        description: form.description.trim(),
        kind: form.kind,
        assignable_to_key: form.assignable_to_key,
        permissions,
        scopes,
      })
      MessagePlugin.success(t('iam.roles.created'))
    }
    drawerVisible.value = false
    await loadRoles()
  } catch (err: any) {
    MessagePlugin.error(errMsg(err, 'iam.roles.saveFailed'))
  } finally {
    saving.value = false
  }
}

async function toggleStatus(role: RoleDetail) {
  const nextStatus = role.status === 'active' ? 'disabled' : 'active'
  try {
    await setRoleStatus(role.id, nextStatus)
    MessagePlugin.success(t('iam.roles.statusUpdated'))
    await loadRoles()
  } catch (err: any) {
    MessagePlugin.error(errMsg(err, 'iam.roles.saveFailed'))
  }
}

async function handleDelete(role: RoleDetail) {
  try {
    await deleteRole(role.id)
    MessagePlugin.success(t('iam.roles.deleted'))
    await loadRoles()
  } catch (err: any) {
    MessagePlugin.error(errMsg(err, 'iam.roles.deleteFailed'))
  }
}

async function openImpact(role: RoleDetail) {
  impactRoleName.value = role.name
  impactData.value = null
  impactVisible.value = true
  impactLoading.value = true
  try {
    const res = await previewRoleImpact(role.id)
    impactData.value = res?.data || null
  } catch (err: any) {
    MessagePlugin.error(errMsg(err, 'iam.roles.loadFailed'))
    impactVisible.value = false
  } finally {
    impactLoading.value = false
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
.form-grid {
  display: grid;
  grid-template-columns: 1fr 1fr;
  gap: 12px;
}
.form-item {
  margin-bottom: 12px;
}
.switch-item {
  display: flex;
  flex-direction: column;
  align-items: flex-start;
}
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
.perm-group {
  border: 1px solid var(--td-component-stroke);
  border-radius: var(--app-radius-md);
  margin-bottom: 12px;
  overflow: hidden;
}
.perm-group__header {
  padding: 8px 12px;
  background: var(--td-bg-color-secondarycontainer);
  font-weight: 600;
  font-size: var(--app-text-sm);
  text-transform: uppercase;
}
.perm-matrix {
  display: flex;
  flex-direction: column;
}
.perm-matrix--simple .perm-row { grid-template-columns: 1fr 76px; }
.perm-row {
  display: grid;
  grid-template-columns: 1fr 76px 76px;
  align-items: center;
  padding: 7px 12px;
  border-top: 1px solid var(--td-component-stroke);
  gap: 8px;
  &--head {
    border-top: 0;
    font-size: var(--app-text-xs);
    color: var(--td-text-color-secondary);
  }
}
.perm-col-check {
  display: flex;
  justify-content: center;
}
.perm-action-meta {
  display: flex;
  align-items: center;
  gap: 8px;
  min-width: 0;
}
.section-title-row {
  display: flex;
  align-items: center;
  justify-content: space-between;
  margin-bottom: 6px;
}
.scope-row {
  display: flex;
  gap: 8px;
  align-items: center;
  margin-bottom: 8px;
}
.scope-type { width: 140px; flex-shrink: 0; }
.scope-id { flex: 1; min-width: 0; }
.scope-empty {
  font-size: var(--app-text-sm);
  color: var(--td-text-color-placeholder);
  padding: 8px 0;
}
.impact-list {
  margin: 0;
  display: flex;
  flex-direction: column;
  gap: 10px;
}
.impact-item {
  display: flex;
  justify-content: space-between;
  padding: 6px 0;
  border-bottom: 1px solid var(--td-component-stroke);
  dt { margin: 0; color: var(--td-text-color-secondary); }
  dd { margin: 0; font-weight: 600; color: var(--td-text-color-primary); }
}
</style>
