<script setup lang="ts">
import { computed, onMounted, reactive, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { MessagePlugin } from 'tdesign-vue-next'
import { Folder, Plus, Trash2 } from 'lucide-vue-next'
import LocalDateTime from '@/components/LocalDateTime.vue'
import { get, put } from '@/utils/request'
import {
  addKBOwner,
  getPermissionCatalog,
  listKBGrants,
  listRoles,
  removeKBOwner,
  revokeKBRoleGrant,
  revokeKBUserGrant,
  upsertKBRoleGrant,
  upsertKBUserGrant,
  type ActionDefinition,
  type GrantMode,
  type KBGrantsOverview,
  type KBRoleGrantView,
  type KBUserGrantView,
  type RoleDetail,
} from '@/api/iam'

type Candidate = {
  id: string
  name: string
  kind: 'user' | 'api_key' | 'application'
  status?: string
}

type Settings = {
  revision: number
  visibility: string
  published: boolean
}

type BasicSettingsResponse = {
  data: {
    settings: Settings
    allow_all_users: boolean
    candidates?: Candidate[]
  }
}

const FALLBACK_KB_ACTIONS = [
  'kb.view',
  'kb.describe',
  'kb.rename',
  'kb.configure',
  'kb.copy',
  'kb.publish',
  'kb.datasource.manage',
  'kb.audit.view',
  'member.view',
  'member.manage',
  'asset.view',
  'asset.preview',
  'asset.download',
  'asset.upload',
  'asset.metadata',
  'asset.enable',
  'asset.convert',
  'asset.export',
  'asset.move',
  'search.execute',
  'search.citation.view',
  'search.answer.use',
  'content.view',
  'content.edit',
  'content.delete',
  'content.tag.manage',
  'index.rebuild',
  'task.view',
  'task.cancel',
  'task.retry',
]

const props = defineProps<{ id: string; name: string }>()
const emit = defineEmits(['close', 'saved'])
const { t } = useI18n()

const url = '/api/v1/knowledge-bases/' + encodeURIComponent(props.id) + '/permissions'
const tab = ref<'basic' | 'owners' | 'roles' | 'users'>('basic')
const loading = ref(false)
const saving = ref(false)
const busy = ref(false)
const error = ref('')
const conflict = ref(false)

const settings = ref<Settings>()
const original = ref<Settings>()
const latest = ref<Settings>()
const allowAllUsers = ref(false)

const overview = ref<KBGrantsOverview | null>(null)
const availableRoles = ref<RoleDetail[]>([])
const kbActionCatalog = ref<string[]>([...FALLBACK_KB_ACTIONS])

const ownerQuery = ref('')
const ownerMatches = ref<Candidate[]>([])
const selectedOwnerId = ref('')

const roleForm = reactive({
  role_id: '',
  mode: 'inherit' as GrantMode,
  permissions: [] as string[],
  starts_at: '',
  expires_at: '',
})

const userQuery = ref('')
const userMatches = ref<Candidate[]>([])
const userForm = reactive({
  user_id: '',
  permissions: ['kb.view', 'asset.view', 'search.execute'] as string[],
  reason: '',
  starts_at: '',
  expires_at: '',
})

function extractError(e: any, fallbackKey: string): string {
  return e?.response?.data?.error?.message || e?.response?.data?.error || e?.error || e?.message || t(fallbackKey)
}

function toISOOrNull(localDateTime: string): string | null {
  const trimmed = localDateTime.trim()
  if (!trimmed) return null
  const parsed = Date.parse(trimmed)
  if (Number.isNaN(parsed)) return null
  return new Date(parsed).toISOString()
}

function toLocalInput(iso?: string | null): string {
  if (!iso) return ''
  const date = new Date(iso)
  if (Number.isNaN(date.getTime())) return ''
  return new Date(date.getTime() - date.getTimezoneOffset() * 60000).toISOString().slice(0, 16)
}

function formatTime(iso?: string | null): string {
  if (!iso) return ''
  const d = new Date(iso)
  return Number.isNaN(d.getTime()) ? iso : d.toLocaleString()
}

watch(ownerQuery, (value, _, cleanup) => {
  ownerMatches.value = []
  selectedOwnerId.value = ''
  if (!value.trim()) return
  let active = true
  const timer = setTimeout(async () => {
    try {
      const { data } = await get<{ data: Candidate[] }>(url + '/users?q=' + encodeURIComponent(value.trim()))
      if (active) ownerMatches.value = (data || []).filter((c) => c.kind === 'user')
    } catch {
      if (active) MessagePlugin.error(t('kbPermissions.loadFailed'))
    }
  }, 250)
  cleanup(() => {
    active = false
    clearTimeout(timer)
  })
})

watch(userQuery, (value, _, cleanup) => {
  userMatches.value = []
  userForm.user_id = ''
  if (!value.trim()) return
  let active = true
  const timer = setTimeout(async () => {
    try {
      const { data } = await get<{ data: Candidate[] }>(url + '/users?q=' + encodeURIComponent(value.trim()))
      if (active) userMatches.value = (data || []).filter((c) => c.kind === 'user')
    } catch {
      if (active) MessagePlugin.error(t('kbPermissions.loadFailed'))
    }
  }, 250)
  cleanup(() => {
    active = false
    clearTimeout(timer)
  })
})

const owners = computed(() => overview.value?.owners ?? [])
const roleGrants = computed(() => overview.value?.role_grants ?? [])
const userGrants = computed(() => overview.value?.user_grants ?? [])

const ownerCandidates = computed(() =>
  ownerMatches.value.filter((c) => !owners.value.some((o) => o.user_id === c.id)),
)

const assignableRoles = computed(() =>
  availableRoles.value.filter((r) => r.status === 'active' && r.kind !== 'iam'),
)

const selectedRoleDetail = computed(() =>
  assignableRoles.value.find((r) => r.id === roleForm.role_id) || null,
)

const roleRestrictableActions = computed(() => {
  const detail = selectedRoleDetail.value
  if (!detail) return kbActionCatalog.value
  const kbSet = new Set(kbActionCatalog.value)
  const actions = (detail.permissions || [])
    .filter((p) => p.allowed && kbSet.has(p.action))
    .map((p) => p.action)
  return actions.length ? actions : kbActionCatalog.value
})

function changedSections(snapshot?: Settings) {
  const before = original.value
  if (!before || !snapshot) return ''
  const fields = { visibility: 'scope', published: 'publish' } as const
  return (Object.keys(fields) as (keyof typeof fields)[])
    .filter((field) => before[field] !== snapshot[field])
    .map((field) => t('kbPermissions.' + fields[field]))
    .join(' · ')
}

async function loadGrants() {
  try {
    const res = await listKBGrants(props.id)
    overview.value = res?.data ?? null
    const next = overview.value
    if (next && settings.value && original.value && next.visibility === original.value.visibility && next.published === original.value.published) {
      settings.value.revision = next.revision
      original.value.revision = next.revision
    }
  } catch {
    error.value = t('kbPermissions.loadFailed')
  }
}

async function loadSupportingData() {
  try {
    const [rolesRes, catalogRes] = await Promise.allSettled([
      listRoles({ status: 'active' }),
      getPermissionCatalog(),
    ])
    if (rolesRes.status === 'fulfilled') {
      availableRoles.value = rolesRes.value?.data || []
    }
    if (catalogRes.status === 'fulfilled' && Array.isArray(catalogRes.value?.data)) {
      const kbActions = (catalogRes.value.data as ActionDefinition[])
        .filter((def) => def.resource === 'knowledge_base' && def.assignable)
        .map((def) => def.action)
      if (kbActions.length) kbActionCatalog.value = kbActions
    }
  } catch {
    // keep fallbacks
  }
}

async function load() {
  if (loading.value || saving.value) return
  loading.value = true
  error.value = ''
  try {
    const { data } = await get<BasicSettingsResponse>(url)
    conflict.value = false
    latest.value = undefined
    allowAllUsers.value = data.allow_all_users
    const s: Settings = {
      revision: data.settings.revision,
      visibility: data.settings.visibility,
      published: data.settings.published,
    }
    original.value = { ...s }
    settings.value = s
    await Promise.all([loadGrants(), loadSupportingData()])
  } catch (e: any) {
    error.value = extractError(e, 'kbPermissions.loadFailed')
  } finally {
    loading.value = false
  }
}

// TDesign 在 visible 切换时注册 Esc 并锁定背景滚动。
const dialogVisible = ref(false)
onMounted(() => {
  dialogVisible.value = true
  void load()
})

async function save() {
  const s = settings.value
  if (!s || saving.value || conflict.value || loading.value) return
  const before = original.value
  if (
    s.visibility === 'all_users' &&
    before?.visibility !== 'all_users' &&
    (!allowAllUsers.value || !window.confirm(t('knowledgeBase.confirmAllUsers')))
  ) {
    return
  }
  error.value = ''
  saving.value = true
  try {
    await put<BasicSettingsResponse>(url, {
      revision: s.revision,
      visibility: s.visibility,
      published: s.published,
    })
    MessagePlugin.success(t('kbPermissions.saved'))
    emit('saved')
  } catch (e: any) {
    conflict.value = e?.status === 409 || e?.response?.status === 409
    error.value = conflict.value
      ? t('kbPermissions.changed')
      : extractError(e, 'kbPermissions.saveFailed')
    if (conflict.value) {
      try {
        const { data } = await get<BasicSettingsResponse>(url)
        latest.value = {
          revision: data.settings.revision,
          visibility: data.settings.visibility,
          published: data.settings.published,
        }
      } catch {
        MessagePlugin.error(t('kbPermissions.loadFailed'))
      }
    }
  } finally {
    saving.value = false
  }
}

async function handleAddOwner() {
  if (!selectedOwnerId.value || busy.value) return
  busy.value = true
  try {
    await addKBOwner(props.id, selectedOwnerId.value)
    ownerQuery.value = ''
    selectedOwnerId.value = ''
    ownerMatches.value = []
    MessagePlugin.success(t('kbPermissions.saved'))
    await loadGrants()
  } catch (e: any) {
    MessagePlugin.error(extractError(e, 'kbPermissions.saveFailed'))
  } finally {
    busy.value = false
  }
}

async function handleRemoveOwner(userId: string) {
  if (busy.value || owners.value.length <= 1) return
  busy.value = true
  try {
    await removeKBOwner(props.id, userId)
    MessagePlugin.success(t('kbPermissions.saved'))
    await loadGrants()
  } catch (e: any) {
    MessagePlugin.error(extractError(e, 'kbPermissions.saveFailed'))
  } finally {
    busy.value = false
  }
}

function editRoleGrant(grant: KBRoleGrantView) {
  roleForm.role_id = grant.role_id
  roleForm.mode = grant.mode
  roleForm.permissions = [...(grant.permissions || [])]
  roleForm.starts_at = toLocalInput(grant.starts_at)
  roleForm.expires_at = toLocalInput(grant.expires_at)
}

function resetRoleForm() {
  roleForm.role_id = ''
  roleForm.mode = 'inherit'
  roleForm.permissions = []
  roleForm.starts_at = ''
  roleForm.expires_at = ''
}

async function handleSaveRoleGrant() {
  if (!roleForm.role_id || busy.value) return
  if (roleForm.mode === 'restricted' && roleForm.permissions.length === 0) {
    MessagePlugin.warning(t('kbPermissions.chooseActions'))
    return
  }
  busy.value = true
  try {
    await upsertKBRoleGrant(props.id, {
      role_id: roleForm.role_id,
      mode: roleForm.mode,
      permissions: roleForm.mode === 'restricted' ? [...roleForm.permissions] : undefined,
      starts_at: toISOOrNull(roleForm.starts_at),
      expires_at: toISOOrNull(roleForm.expires_at),
    })
    resetRoleForm()
    MessagePlugin.success(t('kbPermissions.saved'))
    await loadGrants()
  } catch (e: any) {
    MessagePlugin.error(extractError(e, 'kbPermissions.saveFailed'))
  } finally {
    busy.value = false
  }
}

async function handleRevokeRoleGrant(roleId: string) {
  if (busy.value) return
  busy.value = true
  try {
    await revokeKBRoleGrant(props.id, roleId)
    MessagePlugin.success(t('kbPermissions.saved'))
    await loadGrants()
  } catch (e: any) {
    MessagePlugin.error(extractError(e, 'kbPermissions.saveFailed'))
  } finally {
    busy.value = false
  }
}

function editUserGrant(grant: KBUserGrantView) {
  userMatches.value = [{ id: grant.user_id, name: grant.username || grant.email, kind: 'user' }]
  userForm.user_id = grant.user_id
  userForm.permissions = [...(grant.permissions || [])]
  userForm.reason = grant.reason || ''
  userForm.starts_at = toLocalInput(grant.starts_at)
  userForm.expires_at = toLocalInput(grant.expires_at)
}

function resetUserForm() {
  userForm.user_id = ''
  userForm.permissions = ['kb.view', 'asset.view', 'search.execute']
  userForm.reason = ''
  userForm.starts_at = ''
  userForm.expires_at = ''
  userQuery.value = ''
  userMatches.value = []
}

async function handleSaveUserGrant() {
  if (!userForm.user_id || busy.value) return
  if (userForm.permissions.length === 0) {
    MessagePlugin.warning(t('kbPermissions.chooseActions'))
    return
  }
  busy.value = true
  try {
    await upsertKBUserGrant(props.id, {
      user_id: userForm.user_id,
      permissions: [...userForm.permissions],
      reason: userForm.reason.trim() || undefined,
      starts_at: toISOOrNull(userForm.starts_at),
      expires_at: toISOOrNull(userForm.expires_at),
    })
    resetUserForm()
    MessagePlugin.success(t('kbPermissions.saved'))
    await loadGrants()
  } catch (e: any) {
    MessagePlugin.error(extractError(e, 'kbPermissions.saveFailed'))
  } finally {
    busy.value = false
  }
}

async function handleRevokeUserGrant(userId: string) {
  if (busy.value) return
  busy.value = true
  try {
    await revokeKBUserGrant(props.id, userId)
    MessagePlugin.success(t('kbPermissions.saved'))
    await loadGrants()
  } catch (e: any) {
    MessagePlugin.error(extractError(e, 'kbPermissions.saveFailed'))
  } finally {
    busy.value = false
  }
}
</script>

<template>
  <t-dialog
    :visible="dialogVisible"
    attach="body"
    placement="center"
    :header="t('kbPermissions.title')"
    width="min(760px, 96vw)"
    :close-on-overlay-click="false"
    :footer="false"
    @close="!saving && emit('close')"
  >
    <div class="permissions">
      <div class="subtitle">
        <Folder :size="16" />
        <span>{{ name }}</span>
        <small v-if="settings">{{ t('kbPermissions.revision') }} {{ settings.revision }}</small>
      </div>

      <fieldset v-if="settings" :disabled="saving || busy">
        <t-radio-group v-model="tab" variant="default-filled" class="permission-tabs" :disabled="saving || busy"
          :aria-label="t('kbPermissions.title')">
          <t-radio-button value="basic">{{ t('kbPermissions.tabBasic') }}</t-radio-button>
          <t-radio-button value="owners">{{ t('kbPermissions.tabOwners') }} ({{ owners.length }})</t-radio-button>
          <t-radio-button value="roles">{{ t('kbPermissions.tabRoleGrants') }} ({{ roleGrants.length }})</t-radio-button>
          <t-radio-button value="users">{{ t('kbPermissions.tabUserGrants') }} ({{ userGrants.length }})</t-radio-button>
        </t-radio-group>

        <div v-if="tab === 'basic'" class="pane">
          <div class="line">
            <strong>{{ t('kbPermissions.scope') }}</strong>
            <t-select class="grant-input" :disabled="saving || busy" v-model="settings.visibility"
              :aria-label="t('kbPermissions.visibility')">
              <t-option value="restricted" :label="t('kbPermissions.selected')" />
              <t-option value="all_users" :disabled="!allowAllUsers" :label="t('kbPermissions.allUsers')" />
            </t-select>
          </div>
          <p v-if="settings.visibility === 'all_users' && !allowAllUsers" role="status">
            {{ t('knowledgeBase.allUsersPaused') }}
          </p>
          <div class="line mt-16">
            <strong>{{ t('kbPermissions.publish') }}</strong>
            <t-switch :aria-label="t('kbPermissions.publish')" :disabled="saving || busy" v-model="settings.published" />
          </div>
        </div>

        <div v-else-if="tab === 'owners'" class="pane">
          <div class="line picker">
            <t-input class="grant-input" clearable :disabled="saving || busy"
              v-model="ownerQuery"
              type="text"
              :maxlength="50"
              :placeholder="t('menu.search') + ' · ' + t('userProfile.usernameLabel')"
              :aria-label="t('menu.search')"
            />
            <t-select class="grant-input" :disabled="saving || busy" v-model="selectedOwnerId"
              :placeholder="t('kbPermissions.selectAccount')" :aria-label="t('kbPermissions.selectAccount')">
              <t-option v-for="c in ownerCandidates" :key="c.id" :value="c.id" :label="c.name" />
            </t-select>
            <t-button size="small" :disabled="saving || busy || !selectedOwnerId" @click="handleAddOwner">
              <template #icon><Plus :size="14" /></template>
              {{ t('kbPermissions.addOwner') }}
            </t-button>
          </div>
          <t-empty v-if="owners.length === 0" size="small" :title="t('kbPermissions.emptyOwners')" />
          <div v-for="owner in owners" :key="owner.user_id" class="row">
            <div class="line">
              <div class="identity">
                <span class="avatar">{{ (owner.username || owner.user_id).slice(0, 1).toUpperCase() }}</span>
                <div>
                  <b>{{ owner.username || owner.user_id }}</b>
                  <div v-if="owner.email" class="meta">{{ owner.email }}</div>
                </div>
              </div>
              <t-button
                size="small"
                variant="text"
                theme="danger"
                :disabled="saving || busy || owners.length <= 1"
                @click="handleRemoveOwner(owner.user_id)"
              >
                <template #icon><Trash2 :size="14" /></template>
                {{ t('kbPermissions.remove') }}
              </t-button>
            </div>
          </div>
        </div>

        <div v-else-if="tab === 'roles'" class="pane">
          <div class="grant-editor">
            <div class="line">
              <t-select class="grant-input" :disabled="saving || busy" v-model="roleForm.role_id"
                :placeholder="t('kbPermissions.selectRole')" @change="roleForm.permissions = []" :aria-label="t('kbPermissions.selectRole')">
                <t-option v-for="r in assignableRoles" :key="r.id" :value="r.id" :label="r.name" />
              </t-select>
              <t-select class="grant-input" :disabled="saving || busy" v-model="roleForm.mode"
                :aria-label="t('kbPermissions.grantMode')">
                <t-option value="inherit" :label="t('kbPermissions.modeInherit')" />
                <t-option value="restricted" :label="t('kbPermissions.modeRestricted')" />
              </t-select>
            </div>
            <div class="time-row">
              <label>
                {{ t('kbPermissions.startsAt') }}
                <LocalDateTime v-model="roleForm.starts_at" :aria-label="t('kbPermissions.startsAt')" :disabled="saving || busy" />
              </label>
              <label>
                {{ t('kbPermissions.expires') }}
                <LocalDateTime v-model="roleForm.expires_at" :aria-label="t('kbPermissions.expires')" :disabled="saving || busy" />
              </label>
            </div>
            <t-checkbox-group v-if="roleForm.mode === 'restricted'" class="checks grid" v-model="roleForm.permissions" :disabled="saving || busy">
              <t-checkbox v-for="act in roleRestrictableActions" :key="act" :value="act">
                {{ t('iam.actions.' + act.replaceAll('.', '_'), t('system.globalSettings.audit.objects.other')) }}
              </t-checkbox>
            </t-checkbox-group>
            <div class="editor-actions">
              <t-button v-if="roleForm.role_id" size="small" variant="outline" @click="resetRoleForm">
                {{ t('common.cancel') }}
              </t-button>
              <t-button size="small" theme="primary" :disabled="saving || busy || !roleForm.role_id" @click="handleSaveRoleGrant">
                {{ t('kbPermissions.grant') }}
              </t-button>
            </div>
          </div>

          <t-empty v-if="roleGrants.length === 0" size="small" :title="t('kbPermissions.emptyRoleGrants')" />
          <div v-for="g in roleGrants" :key="g.id" class="row">
            <div class="line">
              <div class="identity">
                <b>{{ g.role_name }}</b>
                <t-tag size="small" variant="light" :theme="g.mode === 'inherit' ? 'primary' : 'warning'">
                  {{ g.mode === 'inherit' ? t('kbPermissions.modeInherit') : t('kbPermissions.modeRestricted') }}
                </t-tag>
              </div>
              <div class="row-actions">
                <t-button size="small" :disabled="saving || busy" variant="text" @click="editRoleGrant(g)">{{ t('common.edit') }}</t-button>
                <t-button size="small" :disabled="saving || busy" variant="text" theme="danger" @click="handleRevokeRoleGrant(g.role_id)">
                  {{ t('kbPermissions.remove') }}
                </t-button>
              </div>
            </div>
            <div v-if="g.starts_at || g.expires_at" class="meta mt-6">
              <span v-if="g.starts_at">{{ t('kbPermissions.startsAt') }} {{ formatTime(g.starts_at) }}</span>
              <span v-if="g.expires_at">{{ t('kbPermissions.expires') }} {{ formatTime(g.expires_at) }}</span>
            </div>
            <div v-if="g.mode === 'restricted' && g.permissions?.length" class="chip-list mt-6">
              <code v-for="act in g.permissions" :key="act" class="code-chip">{{ t('iam.actions.' + act.replaceAll('.', '_'), t('system.globalSettings.audit.objects.other')) }}</code>
            </div>
          </div>
        </div>

        <div v-else class="pane">
          <div class="grant-editor">
            <div class="line">
              <t-input class="grant-input" clearable :disabled="saving || busy"
                v-model="userQuery"
                type="text"
                :maxlength="50"
                :placeholder="t('menu.search') + ' · ' + t('userProfile.usernameLabel')"
                :aria-label="t('menu.search')"
              />
              <t-select class="grant-input" :disabled="saving || busy" v-model="userForm.user_id"
                :placeholder="t('kbPermissions.selectAccount')" :aria-label="t('kbPermissions.selectAccount')">
                <t-option v-for="c in userMatches" :key="c.id" :value="c.id" :label="c.name" />
              </t-select>
            </div>
            <div class="time-row">
              <t-input class="grant-input" clearable :disabled="saving || busy"
                v-model="userForm.reason"
                type="text"
                :maxlength="200"
                :aria-label="t('kbPermissions.reasonPlaceholder')"
                :placeholder="t('kbPermissions.reasonPlaceholder')"
              />
              <label>
                {{ t('kbPermissions.startsAt') }}
                <LocalDateTime v-model="userForm.starts_at" :aria-label="t('kbPermissions.startsAt')" :disabled="saving || busy" />
              </label>
              <label>
                {{ t('kbPermissions.expires') }}
                <LocalDateTime v-model="userForm.expires_at" :aria-label="t('kbPermissions.expires')" :disabled="saving || busy" />
              </label>
            </div>
            <t-checkbox-group class="checks grid" v-model="userForm.permissions" :disabled="saving || busy">
              <t-checkbox v-for="act in kbActionCatalog" :key="act" :value="act">
                {{ t('iam.actions.' + act.replaceAll('.', '_'), t('system.globalSettings.audit.objects.other')) }}
              </t-checkbox>
            </t-checkbox-group>
            <div class="editor-actions">
              <t-button v-if="userForm.user_id" size="small" variant="outline" @click="resetUserForm">
                {{ t('common.cancel') }}
              </t-button>
              <t-button size="small" theme="primary" :disabled="saving || busy || !userForm.user_id" @click="handleSaveUserGrant">
                {{ t('kbPermissions.grant') }}
              </t-button>
            </div>
          </div>

          <t-empty v-if="userGrants.length === 0" size="small" :title="t('kbPermissions.emptyUserGrants')" />
          <div v-for="g in userGrants" :key="g.id" class="row">
            <div class="line">
              <div class="identity">
                <span class="avatar">{{ (g.username || g.user_id).slice(0, 1).toUpperCase() }}</span>
                <div>
                  <b>{{ g.username || g.user_id }}</b>
                  <div v-if="g.email || g.reason" class="meta">
                    {{ [g.email, g.reason].filter(Boolean).join(' · ') }}
                  </div>
                </div>
              </div>
              <div class="row-actions">
                <t-button size="small" :disabled="saving || busy" variant="text" @click="editUserGrant(g)">{{ t('common.edit') }}</t-button>
                <t-button size="small" :disabled="saving || busy" variant="text" theme="danger" @click="handleRevokeUserGrant(g.user_id)">
                  {{ t('kbPermissions.remove') }}
                </t-button>
              </div>
            </div>
            <div v-if="g.expires_at" class="meta mt-6">
              {{ t('kbPermissions.expires') }} {{ formatTime(g.expires_at) }}
            </div>
            <div class="chip-list mt-6">
              <code v-for="act in g.permissions" :key="act" class="code-chip">{{ t('iam.actions.' + act.replaceAll('.', '_'), t('system.globalSettings.audit.objects.other')) }}</code>
            </div>
          </div>
        </div>
      </fieldset>

      <p v-else-if="!error">{{ t('kbPermissions.loading') }}</p>

      <div v-if="error" role="alert">
        <div>
          <span>{{ error }}</span>
          <template v-if="conflict">
            <p v-if="changedSections(settings)">{{ t('knowledgeBase.localChanges') }} · {{ changedSections(settings) }}</p>
            <p v-if="changedSections(latest)">{{ t('knowledgeBase.savedChanges') }} · {{ changedSections(latest) }}</p>
          </template>
        </div>
        <t-button
          v-if="!settings || conflict"
          variant="outline"
          theme="default"
          size="small"
          :loading="loading"
          :disabled="saving"
          @click="load"
        >
          {{ t('kbPermissions.reload') }}
        </t-button>
      </div>

      <footer>
        <t-button variant="outline" theme="default" :disabled="saving" @click="emit('close')">
          {{ t('kbPermissions.cancel') }}
        </t-button>
        <t-button
          v-if="tab === 'basic'"
          theme="primary"
          :loading="saving"
          :disabled="!settings || conflict || loading"
          @click="save"
        >
          {{ t('kbPermissions.save') }}
        </t-button>
      </footer>
    </div>
  </t-dialog>
</template>

<style scoped>
.permissions {
  color: var(--td-text-color-primary);
  font-size: var(--app-text-base);
}
fieldset {
  min-width: 0;
  padding: 0;
  border: 0;
  margin: 0;
}
.subtitle,
.line,
footer,
.checks,
.identity,
.row-actions,
.time-row,
.editor-actions,
label {
  display: flex;
  align-items: center;
  gap: 10px;
}
.subtitle {
  color: var(--td-text-color-secondary);
  overflow-wrap: anywhere;
  margin-bottom: 6px;
}
small {
  margin-left: auto;
  white-space: nowrap;
}
.line {
  justify-content: space-between;
  flex-wrap: wrap;
}
.mt-16 {
  margin-top: 16px;
}
.mt-6 {
  margin-top: 6px;
}
p {
  color: var(--td-text-color-secondary);
  font-size: var(--app-text-md);
  line-height: 1.6;
  margin: 8px 0 0;
}
.permission-tabs {
  max-width: 100%;
  overflow-x: auto;
}
.row {
  border-bottom: 1px solid var(--td-component-border);
}
.pane {
  max-height: min(50vh, 460px);
  overflow: auto;
  padding: 14px 2px 10px;
}
.grant-editor {
  display: flex;
  flex-direction: column;
  gap: 10px;
  padding: 12px;
  border: 1px solid var(--td-component-border);
  border-radius: var(--app-radius-sm);
  margin-bottom: 12px;
  background: var(--td-bg-color-secondarycontainer);
}
.picker { margin-bottom: 12px; }
.grant-input,
.time-row label {
  flex: 1;
  min-width: min(100%, 180px);
}
.time-row label { flex-direction: column; align-items: stretch; }
.time-row {
  flex-wrap: wrap;
  font-size: var(--app-text-md);
  color: var(--td-text-color-secondary);
}
.editor-actions {
  justify-content: flex-end;
}
b {
  overflow-wrap: anywhere;
  font-weight: 500;
}
.row {
  padding: 12px 0;
}
.avatar {
  display: grid;
  place-items: center;
  border-radius: 50%;
  background: var(--td-brand-color-light);
  color: var(--td-brand-color);
  width: 28px;
  height: 28px;
  font-size: var(--app-text-sm);
  font-weight: 600;
  flex-shrink: 0;
}
.meta {
  font-size: var(--app-text-sm);
  color: var(--td-text-color-secondary);
  display: flex;
  gap: 12px;
  flex-wrap: wrap;
}
.chip-list {
  display: flex;
  flex-wrap: wrap;
  gap: 6px;
}
.code-chip {
  font-family: var(--td-font-family-mono);
  font-size: var(--app-text-sm);
  padding: 1px 6px;
  border-radius: var(--app-radius-xs);
  background: var(--td-bg-color-secondarycontainer);
  color: var(--td-text-color-secondary);
}
[role='alert'] {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  padding: 10px;
  margin-top: 10px;
  border-radius: var(--app-radius-sm);
  background: var(--td-error-color-1);
  color: var(--td-error-color);
}
.checks {
  flex-wrap: wrap;
  gap: 8px 16px;
  font-size: var(--app-text-sm);
  overflow-wrap: anywhere;
}
.grid {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(165px, 1fr));
}
label {
  gap: 6px;
}
footer {
  justify-content: flex-end;
  margin-top: 14px;
}
</style>