<template>
  <section class="user-management" :aria-label="t('system.globalSettings.userList.rowLabel')">
    <Teleport to="#system-users-actions">
      <div v-show="active">
        <CreateUserDialog v-model:visible="createVisible" :active="active" @created="onUserCreated" @announced="announce">
          <t-button variant="text" size="small" class="user-management__create"
            :disabled="loading || busyId !== null || resetVisibleId !== null">
            <template #icon><Plus :size="16" /></template>
            {{ t('system.globalSettings.createUser.action') }}
          </t-button>
        </CreateUserDialog>
      </div>
    </Teleport>
    <Teleport to="#system-users-toolbar">
      <div v-show="active" class="user-management__tools">
        <t-input v-model="search" :disabled="locked" class="user-management__search" clearable
          :placeholder="t('system.globalSettings.userList.searchPlaceholder')"
          :aria-label="t('system.globalSettings.userList.searchPlaceholder')"
          @enter="applySearchNow">
          <template #prefix-icon><Search :size="16" /></template>
        </t-input>
        <t-button variant="text" shape="square" :loading="loading" :disabled="locked"
          :title="t('system.globalSettings.userList.refresh')" :aria-label="t('system.globalSettings.userList.refresh')"
          @click="refreshUsers">
          <template #icon><RefreshCw :size="16" /></template>
        </t-button>
      </div>
    </Teleport>
    <t-alert v-if="loadError" theme="error" :message="loadError" />
    <div class="user-management__table">
      <div class="user-management__scroll">
        <t-table :aria-label="t('system.globalSettings.userList.title')" row-key="id" :data="users" :columns="columns" :loading="loading" size="medium" hover>
          <template #user="{ row }">
            <div class="user-management__identity">
              <span class="user-management__name">{{ row.username }}
                <span v-if="row.id === authStore.currentUserId" class="user-management__self">{{ t('common.me') }}</span>
              </span>
              <span class="user-management__email">{{ row.email }}</span>
            </div>
          </template>
          <template #status="{ row }">
            <span class="user-management__status" :class="{ 'is-active': row.is_active }">
              <span class="user-management__status-dot" aria-hidden="true" />
              {{ row.is_active ? t('system.globalSettings.userList.active') : t('system.globalSettings.userList.inactive') }}
            </span>
          </template>
          <template #role="{ row }">
            <span v-if="row.id === authStore.currentUserId" class="user-management__own-role">
              {{ t('system.globalSettings.userList.roleAdmin') }}
            </span>
            <t-popconfirm v-else :visible="active && pendingRole?.id === row.id"
              :content="row.is_system_admin
                ? t('system.globalSettings.userList.confirmRevoke', { name: row.username })
                : t('system.globalSettings.userList.confirmPromote', { name: row.username })"
              :popup-props="{ trigger: 'context-menu', overlayClassName: 'wk-popover user-management-confirm-popup' }" placement="left" theme="warning"
              :confirm-btn="{ content: t(row.is_system_admin ? 'system.globalSettings.userList.revokeBtn' : 'system.globalSettings.userList.promoteBtn'), theme: row.is_system_admin ? 'danger' : 'primary', loading: busyId === row.id }"
              :cancel-btn="t('common.cancel')" @confirm="changeRole(row)" @cancel="pendingRole = null"
              @visible-change="(v: boolean) => { if (!v && !busyId) pendingRole = null }">
              <t-select :model-value="row.is_system_admin ? 'admin' : 'user'" :options="roleOptions"
                :aria-label="`${row.username} · ${t('system.globalSettings.userList.colRole')}`" :borderless="true"
                class="user-management__role" :disabled="loading || locked"
                :popup-props="{ overlayClassName: 'wk-popover user-management-role-popup' }"
                @change="(value: unknown) => { if (value !== (row.is_system_admin ? 'admin' : 'user')) pendingRole = row }" />
            </t-popconfirm>
          </template>
          <template #created="{ row }"><span class="user-management__date">{{ formatDate(row.created_at) }}</span></template>
          <template #actions="{ row }">
            <div class="user-management__actions">
              <t-button variant="text" class="user-management__action"
                :disabled="loading || locked"
                :title="t('iam.users.manageRoles')" :aria-label="t('iam.users.manageRoles')"
                @click="openUserRoles(row)">
                {{ t('iam.users.manageRoles') }}
              </t-button>
              <ResetPasswordDialog :visible="resetVisibleId === row.id" :active="active" :email="row.email"
                @update:visible="value => { resetVisibleId = value ? row.id : null }"
                @busy-change="resetBusy = $event" @announced="announce">
                <t-button variant="text" class="user-management__action"
                  :disabled="loading || busyId !== null || resetBusy || (resetVisibleId !== null && resetVisibleId !== row.id) || createVisible || row.id === authStore.currentUserId || !row.is_active"
                  :title="t('system.globalSettings.userList.resetPassword')" :aria-label="t('system.globalSettings.userList.resetPassword')">
                  {{ t('system.globalSettings.userList.resetPassword') }}
                </t-button>
              </ResetPasswordDialog>
              <t-popconfirm :visible="active && statusVisibleId === row.id" placement="left" theme="warning"
                :popup-props="{ overlayClassName: 'wk-popover user-management-confirm-popup' }"
                :content="t(row.is_active ? 'system.globalSettings.userList.confirmDisable' : 'system.globalSettings.userList.confirmEnable', { name: row.username })"
                :confirm-btn="{ content: t(row.is_active ? 'system.globalSettings.userList.disable' : 'system.globalSettings.userList.enable'), theme: row.is_active ? 'danger' : 'primary', loading: busyId === row.id }"
                :cancel-btn="t('common.cancel')" @visible-change="(value: boolean) => { statusVisibleId = value ? row.id : null }"
                @confirm="changeStatus(row)">
                <t-button variant="text" class="user-management__action"
                  :disabled="loading || locked || row.id === authStore.currentUserId"
                  :title="t(row.is_active ? 'system.globalSettings.userList.disable' : 'system.globalSettings.userList.enable')"
                  :aria-label="t(row.is_active ? 'system.globalSettings.userList.disable' : 'system.globalSettings.userList.enable')">
                  {{ t(row.is_active ? 'system.globalSettings.userList.disable' : 'system.globalSettings.userList.enable') }}
                </t-button>
              </t-popconfirm>
            </div>
          </template>
        </t-table>
      </div>
      <div class="user-management__pager">
        <span class="user-management__count">{{ t('system.globalSettings.userList.pageCount', { total: users.length }) }}</span>
        <t-button variant="text" shape="square" size="small" :disabled="offset === 0 || loading || locked || hasPendingSearch"
          :aria-label="t('system.globalSettings.userList.prev')" :title="t('system.globalSettings.userList.prev')" @click="fetchPage(offset - limit, appliedQuery)">
          <template #icon><ChevronLeft :size="16" /></template>
        </t-button>
        <span class="user-management__page">{{ Math.floor(offset / limit) + 1 }}</span>
        <t-button variant="text" shape="square" size="small" :disabled="!hasMore || loading || locked || hasPendingSearch"
          :aria-label="t('system.globalSettings.userList.next')" :title="t('system.globalSettings.userList.next')" @click="fetchPage(offset + limit, appliedQuery)">
          <template #icon><ChevronRight :size="16" /></template>
        </t-button>
      </div>
    </div>
    <t-dialog
      :visible="!!roleDialogUser"
      attach="body"
      :z-index="3060"
      width="min(620px, calc(100vw - 32px))"
      :header="roleDialogUser ? `${t('iam.users.rolesTitle')} · ${roleDialogUser.username}` : ''"
      :footer="false"
      @close="closeUserRoles"
    >
      <div v-if="roleDialogUser" class="user-roles-dialog">
        <div class="user-roles-dialog__grant">
          <t-select
            v-model="selectedRoleId"
            class="user-roles-dialog__select"
            :options="roleCatalogOptions"
            :placeholder="t('iam.users.selectRole')"
            :popup-props="{ zIndex: 3100 }"
            clearable
          />
          <input v-model="roleExpiresAt" type="datetime-local" class="user-roles-dialog__date" :aria-label="t('kbPermissions.expires')" />
          <t-button
            theme="primary"
            size="small"
            :loading="roleBusy"
            :disabled="!selectedRoleId"
            @click="handleGrantUserRole"
          >
            {{ t('iam.users.grantRole') }}
          </t-button>
        </div>
        <t-loading :loading="roleLoading" size="small">
          <div v-if="!roleLoading && userRoleList.length === 0" class="user-roles-dialog__empty">
            {{ t('iam.users.noRoles') }}
          </div>
          <div v-else class="user-roles-dialog__list">
            <div v-for="item in userRoleList" :key="item.id" class="user-roles-dialog__item">
              <div class="user-roles-dialog__meta">
                <div class="user-roles-dialog__name">
                  <span>{{ item.role_name }}</span>
                  <code class="user-roles-dialog__code">{{ item.role_code }}</code>
                  <t-tag size="small" variant="light" :theme="isEffective(item) ? 'success' : 'default'">
                    {{ item.revoked_at ? t('iam.users.revoked') : isEffective(item) ? t('iam.users.active') : t('kbPermissions.inactive') }}
                  </t-tag>
                </div>
                <div v-if="item.expires_at" class="user-roles-dialog__sub">
                  {{ t('kbPermissions.expires') }} {{ formatDate(item.expires_at) }}
                </div>
              </div>
              <t-button
                v-if="!item.revoked_at"
                size="small"
                variant="text"
                theme="danger"
                :disabled="roleBusy"
                @click="handleRevokeUserRole(item)"
              >
                {{ t('iam.users.revokeRole') }}
              </t-button>
            </div>
          </div>
        </t-loading>
      </div>
    </t-dialog>
  </section>
</template>

<script setup lang="ts">
import { ChevronLeft, ChevronRight, Plus, RefreshCw, Search } from 'lucide-vue-next'
import { computed, onBeforeUnmount, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { MessagePlugin } from 'tdesign-vue-next'
import { listAllUsers, setUserStatus, promoteUserToSystemAdmin, revokeSystemAdmin, type SystemAdminUser } from '@/api/system'
import { grantUserRole, listRoles, listUserRoles, revokeUserRole, type RoleDetail, type UserRoleView } from '@/api/iam'
import { useAuthStore } from '@/stores/auth'
import CreateUserDialog from './CreateUserDialog.vue'
import ResetPasswordDialog from './ResetPasswordDialog.vue'

const SEARCH_DEBOUNCE_MS = 250
const props = defineProps<{ active: boolean }>()
const emit = defineEmits<{ announced: [string] }>()
const { t, locale } = useI18n()
const authStore = useAuthStore()
const users = ref<SystemAdminUser[]>([])
const loading = ref(false)
const loadError = ref('')
const offset = ref(0)
const limit = 20
const hasMore = ref(false)
const search = ref('')
const appliedQuery = ref('')
const busyId = ref<string | null>(null)
const pendingRole = ref<SystemAdminUser | null>(null)
const statusVisibleId = ref<string | null>(null)
const resetVisibleId = ref<string | null>(null)
const resetBusy = ref(false)
const createVisible = ref(false)
const roleDialogUser = ref<SystemAdminUser | null>(null)
const roleLoading = ref(false)
const roleBusy = ref(false)
const userRoleList = ref<UserRoleView[]>([])
const availableRoles = ref<RoleDetail[]>([])
const selectedRoleId = ref('')
const roleExpiresAt = ref('')
let requestSeq = 0
let inFlightQuery: string | null = null
let searchTimer: ReturnType<typeof setTimeout> | undefined
let unmounted = false

const rowActionBlocked = computed(() => busyId.value !== null || resetVisibleId.value !== null || resetBusy.value)
const locked = computed(() => busyId.value !== null || resetVisibleId.value !== null || createVisible.value)
const hasPendingSearch = computed(() => search.value.trim() !== appliedQuery.value)
const roleOptions = computed(() => [
  { value: 'user', label: t('system.globalSettings.userList.roleUser') },
  { value: 'admin', label: t('system.globalSettings.userList.roleAdmin') },
])
const columns = computed(() => [
  { colKey: 'user', title: t('system.globalSettings.userList.colUsername'), minWidth: 230 },
  { colKey: 'role', title: t('system.globalSettings.userList.colRole'), width: 160 },
  { colKey: 'status', title: t('system.globalSettings.userList.colStatus'), width: 100 },
  { colKey: 'created', title: t('system.globalSettings.userList.colCreated'), width: 130 },
  { colKey: 'actions', title: t('system.globalSettings.userList.colAction'), width: 220 },
])
function isEffective(item: UserRoleView) {
  const now = Date.now()
  return item.role_status === 'active' && !item.revoked_at &&
    (!item.starts_at || Date.parse(item.starts_at) <= now) && (!item.expires_at || Date.parse(item.expires_at) > now)
}
const roleCatalogOptions = computed(() =>
  availableRoles.value
    .filter((r) => r.status === 'active' && !userRoleList.value.some(u => u.role_id === r.id && !u.revoked_at))
    .map((r) => ({ value: r.id, label: `${r.name} (${r.code})` })),
)
function clearSearchTimer() {
  if (searchTimer !== undefined) {
    clearTimeout(searchTimer)
    searchTimer = undefined
  }
}
function formatDate(value: string) {
  const date = new Date(value)
  return Number.isNaN(date.getTime()) ? value : date.toLocaleDateString(locale.value)
}
function errorMessage(error: any, key: string): string {
  return error?.response?.data?.error || error?.message || t(key)
}
function announce(message: string) { emit('announced', message) }
async function openUserRoles(row: SystemAdminUser) {
  roleDialogUser.value = row
  selectedRoleId.value = ''
  roleExpiresAt.value = ''
  roleLoading.value = true
  try {
    const [rolesRes, catalogRes] = await Promise.all([
      listUserRoles(row.id, true),
      listRoles({ status: 'active' }),
    ])
    if (roleDialogUser.value?.id !== row.id) return
    userRoleList.value = rolesRes?.data || []
    availableRoles.value = catalogRes?.data || []
  } catch (error) {
    MessagePlugin.error(errorMessage(error, 'iam.users.loadFailed'))
  } finally {
    roleLoading.value = false
  }
}
function closeUserRoles() {
  roleDialogUser.value = null
  userRoleList.value = []
  selectedRoleId.value = ''
  roleExpiresAt.value = ''
}
async function handleGrantUserRole() {
  const target = roleDialogUser.value
  if (!target || !selectedRoleId.value || roleBusy.value) return
  roleBusy.value = true
  try {
    const parsed = roleExpiresAt.value ? Date.parse(roleExpiresAt.value) : NaN
    if (roleExpiresAt.value && !(parsed > Date.now())) {
      MessagePlugin.warning(t('iam.credentials.invalidExpiry'))
      return
    }
    await grantUserRole(target.id, {
      role_id: selectedRoleId.value,
      expires_at: Number.isNaN(parsed) ? null : new Date(parsed).toISOString(),
    })
    selectedRoleId.value = ''
    roleExpiresAt.value = ''
    MessagePlugin.success(t('iam.users.grantSuccess'))
    const res = await listUserRoles(target.id, true)
    if (roleDialogUser.value?.id === target.id) userRoleList.value = res?.data || []
  } catch (error) {
    MessagePlugin.error(errorMessage(error, 'iam.users.actionFailed'))
  } finally {
    roleBusy.value = false
  }
}
async function handleRevokeUserRole(item: UserRoleView) {
  const target = roleDialogUser.value
  if (!target || roleBusy.value) return
  roleBusy.value = true
  try {
    await revokeUserRole(target.id, item.id)
    MessagePlugin.success(t('iam.users.revokeSuccess'))
    const res = await listUserRoles(target.id, true)
    if (roleDialogUser.value?.id === target.id) userRoleList.value = res?.data || []
  } catch (error) {
    MessagePlugin.error(errorMessage(error, 'iam.users.actionFailed'))
  } finally {
    roleBusy.value = false
  }
}
async function fetchPage(nextOffset: number, query = search.value.trim()) {
  if (unmounted || rowActionBlocked.value) return
  clearSearchTimer()
  const normalizedQuery = query.trim()
  const safeOffset = Math.max(0, nextOffset)
  const seq = ++requestSeq
  inFlightQuery = normalizedQuery
  loading.value = true
  loadError.value = ''
  pendingRole.value = null
  statusVisibleId.value = null
  try {
    const response = await listAllUsers({
      offset: safeOffset,
      limit,
      q: normalizedQuery || undefined,
    })
    if (unmounted || seq !== requestSeq || rowActionBlocked.value) return
    if (safeOffset > 0 && response.users.length === 0) {
      await fetchPage(Math.max(0, safeOffset - limit), normalizedQuery)
      return
    }
    users.value = response.users
    hasMore.value = response.has_more
    offset.value = response.offset
    appliedQuery.value = normalizedQuery
  } catch (error) {
    if (unmounted || seq !== requestSeq) return
    loadError.value = errorMessage(error, 'system.globalSettings.userList.loadFailed')
  } finally {
    if (!unmounted && seq === requestSeq) {
      inFlightQuery = null
      loading.value = false
    }
  }
}
function applySearchNow() {
  void fetchPage(0, search.value.trim())
}
function refreshUsers() {
  const nextQuery = search.value.trim()
  void fetchPage(nextQuery !== appliedQuery.value ? 0 : offset.value, nextQuery)
}
function onUserCreated() {
  void fetchPage(0, search.value.trim())
}
async function changeStatus(row: SystemAdminUser) {
  if (busyId.value || row.id === authStore.currentUserId) return
  busyId.value = row.id
  try {
    const response = await setUserStatus({ user_id: row.id, is_active: !row.is_active })
    row.is_active = response.is_active
    const message = t(row.is_active ? 'system.globalSettings.userList.enabledMsg' : 'system.globalSettings.userList.disabledMsg', { name: row.username })
    MessagePlugin.success(message)
    announce(message)
  } catch (error) { MessagePlugin.error(errorMessage(error, 'system.globalSettings.userList.actionFailed')) }
  finally { busyId.value = null; statusVisibleId.value = null }
}
async function changeRole(row: SystemAdminUser) {
  if (busyId.value || row.id === authStore.currentUserId) return
  busyId.value = row.id
  try {
    const updated = row.is_system_admin ? await revokeSystemAdmin(row.id) : await promoteUserToSystemAdmin({ user_id: row.id })
    row.is_system_admin = updated.is_system_admin
    const message = t(row.is_system_admin ? 'system.globalSettings.userList.promotedMsg' : 'system.globalSettings.userList.revokedMsg', { name: row.username })
    MessagePlugin.success(message)
    announce(message)
  } catch (error) { MessagePlugin.error(errorMessage(error, 'system.globalSettings.userList.roleFailed')) }
  finally { busyId.value = null; pendingRole.value = null }
}
watch(search, value => {
  clearSearchTimer()
  const nextQuery = value.trim()
  const effectiveQuery = inFlightQuery ?? appliedQuery.value
  if (nextQuery === effectiveQuery && !loadError.value) return
  if (inFlightQuery !== null) {
    requestSeq++
    inFlightQuery = null
    loading.value = false
  }
  if (!props.active) return
  if (nextQuery === '') {
    void fetchPage(0, '')
    return
  }
  searchTimer = setTimeout(() => {
    searchTimer = undefined
    if (!props.active) return
    void fetchPage(0, search.value.trim())
  }, SEARCH_DEBOUNCE_MS)
})
watch(() => locked.value || resetBusy.value, blocked => {
  if (!blocked && props.active && hasPendingSearch.value && searchTimer === undefined && !loading.value && !loadError.value) {
    void fetchPage(0, search.value.trim())
  }
})
watch(() => props.active, active => {
  if (active && !locked.value && !resetBusy.value) refreshUsers()
  if (!active) {
    clearSearchTimer()
    pendingRole.value = null
    statusVisibleId.value = null
  }
}, { immediate: true })
onBeforeUnmount(() => {
  unmounted = true
  requestSeq++
  inFlightQuery = null
  clearSearchTimer()
})
</script>

<style scoped lang="less" src="./userManagement.less"></style>
<style lang="less">
.user-management-role-popup, .user-management-confirm-popup { z-index: 3050 !important; }
.user-roles-dialog {
  display: flex;
  flex-direction: column;
  gap: 14px;
}
.user-roles-dialog__grant {
  display: flex;
  align-items: center;
  gap: 8px;
  flex-wrap: wrap;
}
.user-roles-dialog__select {
  flex: 1;
  min-width: 200px;
}
.user-roles-dialog__date {
  height: 32px;
  padding: 0 8px;
  border: 1px solid var(--td-component-border);
  border-radius: var(--app-radius-sm);
  background: var(--td-bg-color-container);
  color: var(--td-text-color-primary);
  font: inherit;
  font-size: 13px;
}
.user-roles-dialog__empty {
  padding: 20px 0;
  text-align: center;
  font-size: 13px;
  color: var(--td-text-color-placeholder);
}
.user-roles-dialog__list {
  display: flex;
  flex-direction: column;
  border-top: 1px solid var(--td-component-stroke);
}
.user-roles-dialog__item {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  padding: 10px 0;
  border-bottom: 1px solid var(--td-component-stroke);
}
.user-roles-dialog__meta {
  display: flex;
  flex-direction: column;
  gap: 3px;
  min-width: 0;
}
.user-roles-dialog__name {
  display: flex;
  align-items: center;
  gap: 8px;
  flex-wrap: wrap;
  font-size: 14px;
  font-weight: 500;
  color: var(--td-text-color-primary);
}
.user-roles-dialog__code {
  font-family: var(--td-font-family-mono);
  font-size: 12px;
  padding: 1px 6px;
  border-radius: 4px;
  background: var(--td-bg-color-secondarycontainer);
  color: var(--td-text-color-secondary);
}
.user-roles-dialog__sub {
  font-size: 12px;
  color: var(--td-text-color-secondary);
}
</style>
