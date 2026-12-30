<template>
  <div class="service-accounts-page">
    <header class="section-header">
      <div class="section-header__top">
        <div>
          <h2>{{ t('serviceAccounts.title') }}</h2>
        </div>
        <div class="header-actions">
          <t-button size="small" variant="outline" :loading="loading" @click="loadAccounts">
            <template #icon><RefreshCw :size="14" /></template>
            {{ t('common.refresh') }}
          </t-button>
          <t-button size="small" theme="primary" @click="openCreate">
            <template #icon><Plus :size="14" /></template>
            {{ t('serviceAccounts.create') }}
          </t-button>
        </div>
      </div>
    </header>

    <div class="sa-body">
      <t-alert v-if="error" theme="error" :message="error" class="mb-12" />
      <t-loading :loading="loading" size="small">
        <t-empty v-if="!loading && accounts.length === 0" :description="t('serviceAccounts.empty')" />
        <div v-else class="table-shell">
          <t-table row-key="id" :data="accounts" :columns="columns" size="small" hover>
            <template #name="{ row }">
              <div class="sa-identity">
                <span class="sa-name">{{ row.name }}</span>
                <span v-if="row.description" class="sa-desc">{{ row.description }}</span>
              </div>
            </template>
            <template #status="{ row }">
              <t-tag size="small" variant="light" :theme="row.status === 'active' ? 'success' : 'warning'">
                {{ t(`serviceAccounts.statuses.${row.status}`) }}
              </t-tag>
            </template>
            <template #roles="{ row }">
              <div class="tag-list">
                <t-tag
                  v-for="r in activeRoles(row)"
                  :key="r.id"
                  size="small"
                  variant="light"
                  theme="primary"
                >
                  {{ r.role_name || r.role_code }}
                </t-tag>
                <span v-if="activeRoles(row).length === 0" class="muted">—</span>
              </div>
            </template>
            <template #keys="{ row }">
              <span>{{ row.key_count }}</span>
            </template>
            <template #actions="{ row }">
              <div class="row-actions">
                <t-button size="small" variant="text" @click="openManage(row)">
                  {{ t('serviceAccounts.manage') }}
                </t-button>
                <t-button size="small" variant="text" @click="openEdit(row)">
                  {{ t('common.edit') }}
                </t-button>
                <t-popconfirm
                  :content="t('serviceAccounts.deleteConfirm', { name: row.name })"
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

    <t-dialog
      v-model:visible="editDialogVisible"
      attach="body"
      :z-index="3100"
      :header="editingAccount ? t('serviceAccounts.editTitle') : t('serviceAccounts.createTitle')"
      :confirm-btn="{ content: editingAccount ? t('common.save') : t('serviceAccounts.create'), loading: savingAccount }"
      :cancel-btn="t('common.cancel')"
      @confirm="saveAccount"
    >
      <div class="dialog-form">
        <div class="form-item">
          <label class="form-label required">{{ t('serviceAccounts.nameLabel') }}</label>
          <t-input v-model="accountForm.name" :maxlength="128" :placeholder="t('serviceAccounts.namePlaceholder')" />
        </div>
        <div class="form-item">
          <label class="form-label">{{ t('serviceAccounts.descriptionLabel') }}</label>
          <t-textarea v-model="accountForm.description" :autosize="{ minRows: 2, maxRows: 3 }" />
        </div>
        <div v-if="editingAccount" class="form-item">
          <label class="form-label">{{ t('serviceAccounts.statusLabel') }}</label>
          <t-select v-model="accountForm.status" :options="statusOptions" :popup-props="{ zIndex: 3150 }" />
        </div>
      </div>
    </t-dialog>

    <SettingDrawer
      v-model:visible="manageVisible"
      :title="activeAccount?.name || t('serviceAccounts.manage')"
      :description="activeAccount?.description"
      width="680px"
      storage-key="setting-drawer:service-account"
      hide-footer
    >
      <template #headerIcon><Bot :size="18" /></template>
      <template v-if="activeAccount">
        <section class="setting-drawer__section">
          <h4 class="setting-drawer__section-title">{{ t('serviceAccounts.sectionRoles') }}</h4>
          <div class="inline-picker">
            <t-select
              v-model="selectedRoleId"
              filterable
              clearable
              class="picker-select"
              :options="availableRoleOptions"
              :popup-props="{ zIndex: 3150 }"
              :placeholder="t('serviceAccounts.selectRolePlaceholder')"
            />
            <t-button size="small" theme="primary" :disabled="!selectedRoleId" :loading="roleBusy" @click="handleGrantRole">
              {{ t('serviceAccounts.grantRole') }}
            </t-button>
          </div>
          <div v-if="activeRoles(activeAccount).length === 0" class="muted-block">
            {{ t('serviceAccounts.noRoles') }}
          </div>
          <div v-for="r in activeRoles(activeAccount)" :key="r.id" class="list-row">
            <div>
              <span class="row-title">{{ r.role_name }}</span>
              <code class="row-code">{{ r.role_code }}</code>
              <t-tag size="small" variant="light" theme="warning">{{ t(`iam.roles.kinds.${r.role_kind}`) }}</t-tag>
            </div>
            <t-popconfirm
              :content="t('serviceAccounts.revokeRoleConfirm', { name: r.role_name })"
              @confirm="handleRevokeRole(r)"
            >
              <t-button size="small" variant="text" theme="danger">{{ t('serviceAccounts.revoke') }}</t-button>
            </t-popconfirm>
          </div>
        </section>

        <section class="setting-drawer__section">
          <div class="section-title-row">
            <h4 class="setting-drawer__section-title">{{ t('serviceAccounts.sectionKeys') }}</h4>
            <t-button size="small" theme="primary" :disabled="!saRoleOptions.length || activeAccount.status !== 'active'" @click="openIssueKey">
              <template #icon><Plus :size="14" /></template>
              {{ t('serviceAccounts.issueKey') }}
            </t-button>
          </div>
          <t-loading :loading="keysLoading" size="small">
            <div v-if="!keysLoading && saKeys.length === 0" class="muted-block">
              {{ t('serviceAccounts.noKeys') }}
            </div>
            <div v-for="k in saKeys" :key="k.id" class="list-row">
              <div class="key-meta">
                <div class="key-meta__top">
                  <span class="row-title">{{ k.name }}</span>
                  <code class="row-code">{{ k.api_key }}</code>
                  <t-tag v-if="k.authorization_status" size="small" variant="light" :theme="k.authorization_status === 'role_bound' ? 'success' : 'warning'">
                    {{ t(`iam.credentials.status.${k.authorization_status}`) }}
                  </t-tag>
                </div>
                <div class="key-meta__sub">
                  <span>{{ (k.capabilities || []).map(capabilityLabel).join(' · ') || '—' }}</span>
                  <span v-if="k.expires_at"> · {{ t('applicationKeys.expiry') }} {{ new Date(k.expires_at).toLocaleString() }}</span>
                </div>
              </div>
              <t-popconfirm
                :content="t('serviceAccounts.revokeKeyConfirm', { name: k.name })"
                @confirm="handleRevokeKey(k)"
              >
                <t-button size="small" variant="text" theme="danger">{{ t('serviceAccounts.revoke') }}</t-button>
              </t-popconfirm>
            </div>
          </t-loading>
        </section>
      </template>
    </SettingDrawer>

    <t-dialog
      v-model:visible="issueKeyVisible"
      attach="body"
      :z-index="3150"
      :header="t('serviceAccounts.issueKeyTitle')"
      :confirm-btn="{ content: t('serviceAccounts.issueKey'), loading: issuingKey, disabled: !keyFormValid }"
      :cancel-btn="t('common.cancel')"
      width="520px"
      @confirm="submitIssueKey"
    >
      <div class="dialog-form">
        <div class="form-item">
          <label class="form-label required">{{ t('serviceAccounts.keyNameLabel') }}</label>
          <t-input v-model="keyForm.name" :maxlength="128" :placeholder="t('serviceAccounts.keyNamePlaceholder')" />
        </div>
        <div class="form-item">
          <label class="form-label required">{{ t('serviceAccounts.keyRolesLabel') }}</label>
          <t-select
            v-model="keyForm.service_account_role_ids"
            multiple
            :options="saRoleOptions"
            :popup-props="{ zIndex: 3200 }"
          />
        </div>
        <div class="form-item">
          <label class="form-label required">{{ t('serviceAccounts.keyCapabilitiesLabel') }}</label>
          <t-checkbox-group v-model="keyForm.capabilities">
            <t-checkbox v-for="cap in saCapabilityOptions" :key="cap.value" :value="cap.value">
              {{ cap.label }}
            </t-checkbox>
          </t-checkbox-group>
        </div>
        <div v-if="needsKB" class="form-item">
          <label class="form-label required">{{ t('integrations.api.apiKeyKnowledgeScope') }}</label>
          <t-select v-model="keyForm.knowledge_base_ids" multiple filterable :options="kbOptions"
            :loading="scopeLoading" :popup-props="{ zIndex: 3200 }" />
        </div>
        <div class="form-item">
          <label class="form-label">{{ t('applicationKeys.expiry') }}</label>
          <input v-model="keyForm.expires" type="datetime-local" step="1" class="native-date" />
        </div>
      </div>
    </t-dialog>

    <t-dialog
      :visible="!!freshToken"
      attach="body"
      :z-index="3200"
      :header="t('serviceAccounts.keyCreatedTitle')"
      :cancel-btn="null"
      :close-on-overlay-click="false"
      @close="freshToken = ''"
      @confirm="freshToken = ''"
    >
      <p class="form-hint">{{ t('platformApiKeys.createdDescription') }}</p>
      <div class="token-box">
        <code class="token-text">{{ freshToken }}</code>
        <t-button size="small" variant="outline" @click="copyToken">
          <template #icon><Copy :size="14" /></template>
          {{ t('common.copy') }}
        </t-button>
      </div>
    </t-dialog>
  </div>
</template>

<script setup lang="ts">
import { Bot, Copy, Plus, RefreshCw } from 'lucide-vue-next'
import { computed, onMounted, reactive, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { MessagePlugin } from 'tdesign-vue-next'
import SettingDrawer from '@/components/settings/SettingDrawer.vue'
import type { APIKey } from '@/api/keys'
import {
  createServiceAccount,
  deleteServiceAccount,
  grantServiceAccountRole,
  issueServiceAccountKey,
  previewServiceAccountKey,
  listRoles,
  listServiceAccountKeys,
  listServiceAccounts,
  revokeServiceAccountKey,
  revokeServiceAccountRole,
  updateServiceAccount,
  type RoleDetail,
  type ServiceAccountDetail,
  type ServiceAccountRoleView,
  type ServiceAccountStatus,
} from '@/api/iam'
import { copyWithToast } from '@/utils/clipboard'

const { t } = useI18n()

const loading = ref(false)
const error = ref('')
const accounts = ref<ServiceAccountDetail[]>([])
const iamRoles = ref<RoleDetail[]>([])

const editDialogVisible = ref(false)
const editingAccount = ref<ServiceAccountDetail | null>(null)
const savingAccount = ref(false)
const accountForm = reactive({
  name: '',
  description: '',
  status: 'active' as ServiceAccountStatus,
})

const manageVisible = ref(false)
const activeAccountId = ref('')
const activeAccount = computed(() => accounts.value.find((a) => a.id === activeAccountId.value) || null)
const selectedRoleId = ref('')
const roleBusy = ref(false)

const keysLoading = ref(false)
const saKeys = ref<APIKey[]>([])
const issueKeyVisible = ref(false)
const issuingKey = ref(false)
const freshToken = ref('')
const keyForm = reactive({
  name: '',
  service_account_role_ids: [] as string[],
  capabilities: ['manage_iam'] as string[],
  knowledge_base_ids: [] as string[],
  expires: '',
})

const statusOptions = computed(() => [
  { value: 'active', label: t('serviceAccounts.statuses.active') },
  { value: 'disabled', label: t('serviceAccounts.statuses.disabled') },
])

function capabilityLabel(value: string) {
  return saCapabilityOptions.value.find(option => option.value === value)?.label || t('system.globalSettings.audit.objects.other')
}

const saCapabilityOptions = computed(() => [
  { value: 'manage_iam', label: t('serviceAccounts.capabilities.manage_iam') },
  { value: 'retrieve', label: t('integrations.api.capabilityRetrieve') },
  { value: 'run_evaluations', label: t('integrations.api.evaluation') },
  { value: 'ingest', label: t('integrations.api.capabilityIngest') },
  { value: 'manage_kbs', label: t('integrations.api.capabilityManageKbs') },
  { value: 'manage_datasources', label: t('integrations.api.capabilityManageDatasources') },
])

const columns = computed(() => [
  { colKey: 'name', title: t('serviceAccounts.colName'), minWidth: 136 },
  { colKey: 'status', title: t('serviceAccounts.colStatus'), width: 80 },
  { colKey: 'roles', title: t('serviceAccounts.colRoles'), minWidth: 106 },
  { colKey: 'keys', title: t('serviceAccounts.colKeys'), width: 80 },
  { colKey: 'actions', title: t('serviceAccounts.colActions'), width: 162, fixed: 'right' as const },
])

function activeRoles(sa: ServiceAccountDetail): ServiceAccountRoleView[] {
  return (sa.roles || []).filter((r) => !r.revoked_at)
}

const availableRoleOptions = computed(() => {
  const bound = new Set(activeAccount.value ? activeRoles(activeAccount.value).map((r) => r.role_id) : [])
  return iamRoles.value
    .filter((r) => r.status === 'active' && (r.kind === 'iam' || r.kind === 'hybrid') && !bound.has(r.id))
    .map((r) => ({ value: r.id, label: `${r.name} (${r.code})` }))
})

const saRoleOptions = computed(() => {
  if (!activeAccount.value) return []
  return activeRoles(activeAccount.value).filter(r => r.assignable_to_key && r.role_status === 'active').map((r) => ({
    value: r.id,
    label: `${r.role_name} (${r.role_code})`,
  }))
})

const needsKB = computed(() => keyForm.capabilities.some(c => c !== 'manage_iam'))
const kbOptions = ref<Array<{ value: string; label: string }>>([])
const scopeLoading = ref(false)
watch(() => [issueKeyVisible.value, needsKB.value, ...keyForm.service_account_role_ids], async (_, __, onCleanup) => {
  let current = true
  onCleanup(() => { current = false })
  scopeLoading.value = false
  kbOptions.value = []
  keyForm.knowledge_base_ids = []
  if (!issueKeyVisible.value || !needsKB.value || !activeAccount.value || !keyForm.service_account_role_ids.length) return
  scopeLoading.value = true
  try {
    const { data } = await previewServiceAccountKey(activeAccount.value.id, [...keyForm.service_account_role_ids])
    if (current) kbOptions.value = data.available_knowledge_bases.map(kb => ({ value: kb.kb_id, label: kb.kb_name }))
  } catch (err) {
    if (current) MessagePlugin.error(errMsg(err, 'serviceAccounts.loadFailed'))
  } finally {
    if (current) scopeLoading.value = false
  }
})

const keyFormValid = computed(() =>
  (!needsKB.value || (!scopeLoading.value && keyForm.knowledge_base_ids.length > 0)) &&
  keyForm.name.trim().length > 0 && keyForm.service_account_role_ids.length > 0 && keyForm.capabilities.length > 0,
)

function errMsg(err: any, fallbackKey: string): string {
  return err?.response?.data?.error?.message || err?.response?.data?.error || err?.message || t(fallbackKey)
}

async function loadAccounts() {
  loading.value = true
  error.value = ''
  try {
    const [saRes, roleRes] = await Promise.all([listServiceAccounts(), listRoles()])
    accounts.value = saRes?.data || []
    iamRoles.value = roleRes?.data || []
  } catch (err: any) {
    error.value = errMsg(err, 'serviceAccounts.loadFailed')
  } finally {
    loading.value = false
  }
}

async function loadKeys(saId: string) {
  keysLoading.value = true
  try {
    const res = await listServiceAccountKeys(saId)
    saKeys.value = res?.data || []
  } catch (err: any) {
    MessagePlugin.error(errMsg(err, 'serviceAccounts.loadFailed'))
  } finally {
    keysLoading.value = false
  }
}

function openCreate() {
  editingAccount.value = null
  accountForm.name = ''
  accountForm.description = ''
  accountForm.status = 'active'
  editDialogVisible.value = true
}

function openEdit(sa: ServiceAccountDetail) {
  editingAccount.value = sa
  accountForm.name = sa.name
  accountForm.description = sa.description
  accountForm.status = sa.status
  editDialogVisible.value = true
}

async function saveAccount() {
  if (savingAccount.value || !accountForm.name.trim()) return
  savingAccount.value = true
  try {
    if (editingAccount.value) {
      await updateServiceAccount(editingAccount.value.id, {
        name: accountForm.name.trim(),
        description: accountForm.description.trim(),
        status: accountForm.status,
      })
      MessagePlugin.success(t('serviceAccounts.updated'))
    } else {
      await createServiceAccount({
        name: accountForm.name.trim(),
        description: accountForm.description.trim(),
      })
      MessagePlugin.success(t('serviceAccounts.created'))
    }
    editDialogVisible.value = false
    await loadAccounts()
  } catch (err: any) {
    MessagePlugin.error(errMsg(err, 'serviceAccounts.saveFailed'))
  } finally {
    savingAccount.value = false
  }
}

async function handleDelete(sa: ServiceAccountDetail) {
  try {
    await deleteServiceAccount(sa.id)
    MessagePlugin.success(t('serviceAccounts.deleted'))
    await loadAccounts()
  } catch (err: any) {
    MessagePlugin.error(errMsg(err, 'serviceAccounts.deleteFailed'))
  }
}

function openManage(sa: ServiceAccountDetail) {
  activeAccountId.value = sa.id
  selectedRoleId.value = ''
  manageVisible.value = true
  void loadKeys(sa.id)
}

async function handleGrantRole() {
  if (!activeAccount.value || !selectedRoleId.value || roleBusy.value) return
  roleBusy.value = true
  try {
    await grantServiceAccountRole(activeAccount.value.id, selectedRoleId.value)
    selectedRoleId.value = ''
    MessagePlugin.success(t('serviceAccounts.roleGranted'))
    await loadAccounts()
  } catch (err: any) {
    MessagePlugin.error(errMsg(err, 'serviceAccounts.saveFailed'))
  } finally {
    roleBusy.value = false
  }
}

async function handleRevokeRole(role: ServiceAccountRoleView) {
  if (!activeAccount.value) return
  try {
    await revokeServiceAccountRole(activeAccount.value.id, role.id)
    MessagePlugin.success(t('serviceAccounts.roleRevoked'))
    await Promise.all([loadAccounts(), loadKeys(activeAccount.value.id)])
  } catch (err: any) {
    MessagePlugin.error(errMsg(err, 'serviceAccounts.saveFailed'))
  }
}

function openIssueKey() {
  if (!activeAccount.value) return
  keyForm.name = ''
  keyForm.service_account_role_ids = saRoleOptions.value.map(r => r.value)
  keyForm.capabilities = ['manage_iam']
  keyForm.expires = ''
  issueKeyVisible.value = true
}

async function submitIssueKey() {
  if (!activeAccount.value || !keyFormValid.value || issuingKey.value) return
  if (keyForm.expires && !(Date.parse(keyForm.expires) > Date.now())) {
    MessagePlugin.warning(t('iam.credentials.invalidExpiry'))
    return
  }
  issuingKey.value = true
  try {
    const expiresAt = keyForm.expires ? new Date(keyForm.expires).toISOString() : undefined
    const res = await issueServiceAccountKey(activeAccount.value.id, {
      name: keyForm.name.trim(),
      service_account_role_ids: [...keyForm.service_account_role_ids],
      capabilities: [...keyForm.capabilities],
      knowledge_base_ids: needsKB.value ? [...keyForm.knowledge_base_ids] : [],
      action_mode: 'inherit',
      expires_at: expiresAt,
    })
    const token = res.data.token
    issueKeyVisible.value = false
    freshToken.value = token
    await Promise.all([loadAccounts(), loadKeys(activeAccount.value.id)])
  } catch (err: any) {
    MessagePlugin.error(errMsg(err, 'serviceAccounts.saveFailed'))
  } finally {
    issuingKey.value = false
  }
}

async function handleRevokeKey(key: APIKey) {
  if (!activeAccount.value) return
  try {
    await revokeServiceAccountKey(activeAccount.value.id, key.id)
    MessagePlugin.success(t('serviceAccounts.keyRevoked'))
    await Promise.all([loadAccounts(), loadKeys(activeAccount.value.id)])
  } catch (err: any) {
    MessagePlugin.error(errMsg(err, 'serviceAccounts.deleteFailed'))
  }
}

const copyToken = () => copyWithToast(freshToken.value, 'common.copied')

onMounted(() => {
  void loadAccounts()
})
</script>

<style scoped lang="less">
.service-accounts-page {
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
  margin-bottom: 14px;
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
}
.sa-body {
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
.sa-identity { display: flex; flex-direction: column; gap: 2px; }
.sa-name { font-weight: 500; color: var(--td-text-color-primary); }
.sa-desc, .muted { font-size: var(--app-text-sm); color: var(--td-text-color-secondary); }
.tag-list, .row-actions { display: flex; flex-wrap: wrap; gap: 4px; }
.dialog-form { display: flex; flex-direction: column; gap: 12px; }
.form-item { display: flex; flex-direction: column; gap: 6px; }
.form-label {
  font-size: var(--app-text-md);
  font-weight: 500;
  color: var(--td-text-color-primary);
  &.required::after { content: ' *'; color: var(--td-error-color); }
}
.form-hint { margin: 0 0 10px; font-size: var(--app-text-sm); color: var(--td-text-color-secondary); }
.inline-picker { display: flex; gap: 8px; margin-bottom: 12px; }
.picker-select { flex: 1; min-width: 0; }
.muted-block { font-size: var(--app-text-sm); color: var(--td-text-color-placeholder); padding: 8px 0; }
.list-row {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 10px;
  padding: 10px 0;
  border-top: 1px solid var(--td-component-stroke);
}
.row-title { font-weight: 500; margin-right: 6px; }
.row-code {
  font-size: var(--app-text-xs);
  padding: 1px 6px;
  border-radius: var(--app-radius-xs);
  background: var(--td-bg-color-secondarycontainer);
  margin-right: 6px;
}
.section-title-row { display: flex; align-items: center; justify-content: space-between; margin-bottom: 6px; }
.key-meta { display: flex; flex-direction: column; gap: 4px; min-width: 0; }
.key-meta__top { display: flex; align-items: center; flex-wrap: wrap; gap: 4px; }
.key-meta__sub { font-size: var(--app-text-sm); color: var(--td-text-color-secondary); }
.native-date {
  padding: 6px 10px;
  border: 1px solid var(--td-component-border);
  border-radius: 6px;
  background: var(--td-bg-color-container);
  color: inherit;
}
.token-box {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
  padding: 10px 12px;
  border: 1px solid var(--td-component-stroke);
  border-radius: var(--app-radius-md);
  background: var(--td-bg-color-secondarycontainer);
}
.token-text {
  word-break: break-all;
  user-select: all;
  font-family: var(--td-font-family-mono);
}
</style>
