<script setup lang="ts">
import { computed, onMounted, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { MessagePlugin } from 'tdesign-vue-next'
import { Folder } from 'lucide-vue-next'
import { get, put } from '@/utils/request'

type Candidate = {
  id: string
  name: string
  kind: 'user' | 'api_key' | 'application'
  status?: 'active' | 'disabled' | 'expired' | 'revoked' | 'removed'
}
type Member = { user_id: string; role: string; roles: string[]; expires_at?: string }
type Settings = {
  revision: number
  visibility: string
  published: boolean
  members: Member[]
  roles: { name: string; actions: string[] }[]
  integrations: { id: string; kind: string; level: string }[]
}
type Response = { data: { settings: Settings; allow_all_users: boolean; candidates: Candidate[] } }
const props = defineProps<{ id: string; name: string }>()
const emit = defineEmits(['close', 'saved'])
const { t } = useI18n()
const url = '/api/v1/knowledge-bases/' + encodeURIComponent(props.id) + '/permissions'
const settings = ref<Settings>()
const original = ref<Settings>()
const allowAllUsers = ref(false)
const choices = ref<Candidate[]>([])
const tab = ref(0)
const saving = ref(false)
const error = ref('')
const conflict = ref(false)
const latest = ref<Settings>()
const loading = ref(false)
const newRole = ref('')
const selected = ref('')
const machine = ref('')
const actions = [
  ['asset.preview', 'kbPermissions.preview'],
  ['asset.download', 'kbPermissions.download'],
  ['search.citation.view', 'kbPermissions.citations'],
  ['asset.upload', 'kbPermissions.upload'],
  ['asset.metadata', 'kbPermissions.metadata'],
  ['asset.convert', 'kbPermissions.convert'],
  ['content.edit', 'kbPermissions.edit'],
  ['content.delete', 'kbPermissions.delete'],
  ['index.rebuild', 'kbPermissions.rebuild'],
  ['task.view', 'kbPermissions.tasks'],
  ['task.cancel', 'kbPermissions.cancelTasks'],
]
const key = (c: { kind: string; id: string }) => c.kind + ':' + c.id
const query = ref('')
const matches = ref<Candidate[]>([])
watch(query, (value, _, cleanup) => {
  matches.value = []
  selected.value = ''
  if (!value.trim()) return
  let active = true
  const timer = setTimeout(async () => {
    try {
      const { data } = await get<{data: Candidate[]}>(url + '/users?q=' + encodeURIComponent(value.trim()))
      if (active) matches.value = data || []
    } catch {
      if (active) MessagePlugin.error(t('kbPermissions.loadFailed'))
    }
  }, 250)
  cleanup(() => {active = false; clearTimeout(timer)})
})
const users = computed(() =>
  matches.value.filter((c) => c.kind === 'user' && !settings.value?.members.some((m) => m.user_id === c.id)),
)
const isActive = (c: Candidate) => !c.status || c.status === 'active'
const canChangeLevel = (m: Settings['integrations'][number]) =>
  choices.value.some((c) => key(c) === key(m) && isActive(c))
const integrations = computed(() =>
  choices.value.filter(
    (c) => c.kind !== 'user' && isActive(c) && !settings.value?.integrations.some((m) => key(m) === key(c)),
  ),
)
const owners = computed(() => settings.value?.members.filter((m) => m.role === 'owner').length || 0)
const statusLabels = {
  disabled: 'knowledgeBase.credentialDisabled',
  expired: 'knowledgeBase.credentialExpired',
  revoked: 'knowledgeBase.credentialRevoked',
  removed: 'knowledgeBase.credentialRemoved',
}
function label(id: string, kind = 'user') {
  const c = choices.value.find((c) => c.id === id && c.kind === kind)
  if (!c) return t('kbPermissions.inactive') + ' · ' + id.slice(0, 8)
  const name = c.name || id.slice(0, 8)
  if (!c.status || c.status === 'active') return name
  return name + ' · ' + t(statusLabels[c.status] || 'kbPermissions.inactive')
}
function changedSections(snapshot?: Settings) {
  const before = original.value
  if (!before || !snapshot) return ''
  const fields = { visibility: 'scope', members: 'members', roles: 'roles', published: 'publish', integrations: 'external' } as const
  return (Object.keys(fields) as (keyof typeof fields)[])
    .filter((field) => JSON.stringify(before[field]) !== JSON.stringify(snapshot[field] ?? []))
    .map((field) => t('kbPermissions.' + fields[field]))
    .join(' · ')
}
async function load() {
  if (loading.value || saving.value) return
  loading.value = true
  error.value = ''
  try {
    const { data } = await get<Response>(url)
    conflict.value = false
    latest.value = undefined
    allowAllUsers.value = data.allow_all_users
    const s = data.settings
    s.members = (s.members || []).map((m) => ({ ...m, roles: m.roles || [] }))
    s.roles ||= []
    s.integrations ||= []
    original.value = JSON.parse(JSON.stringify(s))
    settings.value = s
    choices.value = data.candidates || []
    query.value = ''
    selected.value = ''
    machine.value = ''
  } catch (e: any) {
    error.value = e.error || e.message || t('kbPermissions.loadFailed')
  } finally {
    loading.value = false
  }
}
onMounted(load)
function addMember() {
  if (!selected.value || !users.value.some((user) => user.id === selected.value)) return
  const account = users.value.find(user => user.id === selected.value)!
  if (!choices.value.some(c => key(c) === key(account))) choices.value.push(account)
  query.value = ''
  settings.value?.members.push({ user_id: selected.value, role: 'viewer', roles: [] })
  selected.value = ''
}
function addRole() {
  const name = newRole.value.trim(),
    s = settings.value
  if (!s || !name || s.roles.some((r) => r.name === name)) return
  s.roles.push({ name, actions: [] })
  newRole.value = ''
}
function removeRole(name: string) {
  const s = settings.value!
  s.roles = s.roles.filter((r) => r.name !== name)
  s.members.forEach((m) => (m.roles = m.roles.filter((r) => r !== name)))
}
function addIntegration() {
  const c = integrations.value.find((c) => key(c) === machine.value)
  if (c) settings.value!.integrations.push({ id: c.id, kind: c.kind, level: 'retrieve' })
  machine.value = ''
}
async function save() {
  const s = settings.value
  if (!s || saving.value || conflict.value || loading.value) return
  if (s.roles.some((r) => !r.actions.length)) {
    error.value = t('kbPermissions.chooseActions')
    tab.value = 1
    return
  }
  const before = original.value
  if (s.visibility === 'all_users' && before?.visibility !== 'all_users' &&
      (!allowAllUsers.value || !window.confirm(t('knowledgeBase.confirmAllUsers')))) return
  if (
    before?.members.some(
      (m) => m.role === 'owner' && !s.members.some((n) => n.user_id === m.user_id && n.role === 'owner'),
    ) &&
    !window.confirm(
      t('kbPermissions.confirmOwners'),
    )
  )
    return
  error.value = ''
  saving.value = true
  try {
    await put<Response>(url, s)
    MessagePlugin.success(t('kbPermissions.saved'))
    emit('saved')
  } catch (e: any) {
    conflict.value = e.status === 409
    error.value = conflict.value
      ? t('kbPermissions.changed')
      : e.error || e.message || t('kbPermissions.saveFailed')
    if (conflict.value) {
      try {
        latest.value = (await get<Response>(url)).data.settings
      } catch {
        MessagePlugin.error(t('kbPermissions.loadFailed'))
      }
    }
  } finally {
    saving.value = false
  }
}
</script>

<template>
  <t-dialog
    :visible="true"
    attach="body"
    placement="center"
    :header="t('kbPermissions.title')"
    width="min(700px, 96vw)"
    :close-on-overlay-click="false"
    :footer="false"
    @close="!saving && emit('close')"
  >
    <div class="permissions">
      <div class="subtitle">
        <Folder :size="16" /> {{ name }}
        <small v-if="settings">{{ t('kbPermissions.revision') }} {{ settings.revision }}</small>
      </div>
      <fieldset v-if="settings" :disabled="saving">
        <p>{{ t('kbPermissions.intro') }}</p>
        <nav>
          <button
            v-for="(title, i) in [
              t('kbPermissions.members'),
              t('kbPermissions.roles'),
              t('kbPermissions.external'),
            ]"
            :key="i"
            :aria-pressed="tab === i"
            :class="{ current: tab === i }"
            @click="tab = i"
          >
            {{ title }}
          </button>
        </nav>
        <div class="pane" v-if="tab === 0">
          <div class="line">
            <strong>{{ t('kbPermissions.scope') }}</strong>
            <select v-model="settings.visibility" :aria-label="t('kbPermissions.visibility')">
              <option value="restricted">{{ t('kbPermissions.selected') }}</option>
              <option value="all_users" :disabled="!allowAllUsers">{{ t('kbPermissions.allUsers') }}</option>
            </select>
          </div>
          <p v-if="settings.visibility === 'all_users' && !allowAllUsers" role="status">{{ t('knowledgeBase.allUsersPaused') }}</p>
          <div class="line picker">
            <input v-model="query" type="search" maxlength="50" :placeholder="t('menu.search') + ' · ' + t('userProfile.usernameLabel')" :aria-label="t('menu.search')" />
            <select v-model="selected" :aria-label="t('kbPermissions.selectMember')">
              <option value="">{{ t('kbPermissions.selectAccount') }}</option>
              <option v-for="c in users" :key="c.id" :value="c.id">{{ c.name }}</option>
            </select>
            <t-button
              :disabled="!selected"
              @click="addMember"
              >{{ t('kbPermissions.addMember') }}</t-button
            >
          </div>
          <div v-for="(m, i) in settings.members" :key="m.user_id" class="row">
            <div class="line">
              <span class="avatar">{{ label(m.user_id).slice(0, 1).toUpperCase() }}</span
              ><b>{{ label(m.user_id) }}</b>
              <select
                v-model="m.role"
                :aria-label="label(m.user_id)"
                :disabled="m.role === 'owner' && owners === 1"
                @change="m.role === 'owner' && delete m.expires_at"
              >
                <option value="viewer">{{ t('kbPermissions.viewer') }}</option>
                <option value="editor">{{ t('kbPermissions.editor') }}</option>
                <option value="owner">{{ t('kbPermissions.owner') }}</option>
              </select>
              <button
                class="remove"
                :disabled="m.role === 'owner' && owners === 1"
                @click="settings.members.splice(i, 1)"
              >
                {{ t('kbPermissions.remove') }}
              </button>
            </div>
            <div class="checks" v-if="m.role !== 'owner'">
              <label v-for="r in settings.roles" :key="r.name"
                ><input type="checkbox" v-model="m.roles" :value="r.name" />{{ r.name }}</label
              >
              <label
                >{{ t('kbPermissions.expires') }}
                <input
                  type="date"
                  :value="m.expires_at?.slice(0, 10)"
                  @change="
                    m.expires_at = ($event.target as HTMLInputElement).value
                      ? ($event.target as HTMLInputElement).value + 'T23:59:59Z'
                      : undefined
                  "
                />
                UTC</label
              >
            </div>
          </div>
          <p>
            {{
              t('kbPermissions.ownerRule')
            }}
          </p>
        </div>
        <div class="pane" v-else-if="tab === 1">
          <p>
            {{
              t('kbPermissions.roleHint')
            }}
          </p>
          <div class="line picker">
            <input
              v-model="newRole"
              maxlength="48"
              :placeholder="t('kbPermissions.roleName')"
              @keyup.enter="addRole"
            /><t-button
              :disabled="!newRole.trim() || settings.roles.some((r) => r.name === newRole.trim())"
              @click="addRole"
              >{{ t('kbPermissions.createRole') }}</t-button
            >
          </div>
          <div class="row" v-for="r in settings.roles" :key="r.name">
            <div class="line">
              <b>{{ r.name }}</b
              ><button class="remove" @click="removeRole(r.name)">{{ t('kbPermissions.deleteRole') }}</button>
            </div>
            <div class="checks grid">
              <label v-for="a in actions" :key="a[0]"
                ><input v-model="r.actions" type="checkbox" :value="a[0]" />{{ t(a[1]) }}</label
              >
            </div>
          </div>
        </div>
        <div class="pane" v-else>
          <div class="line">
            <strong>{{ t('kbPermissions.publish') }}</strong
            ><t-switch v-model="settings.published" />
          </div>
          <p>
            {{
              t('kbPermissions.publishHint')
            }}
          </p>
          <p v-if="!integrations.length">
            {{ t('kbPermissions.empty') }}
          </p>
          <div v-else class="line picker">
            <select v-model="machine" :aria-label="t('kbPermissions.selectApp')">
              <option value="">
                {{ t('kbPermissions.credential') }}
              </option>
              <option v-for="c in integrations" :key="key(c)" :value="key(c)">
                {{ c.name }} · {{ c.kind === 'application' ? 'MCP' : 'API Key' }}
              </option></select
            ><t-button :disabled="!machine" @click="addIntegration">{{
              t('kbPermissions.grant')
            }}</t-button>
          </div>
          <div class="line row" v-for="(m, i) in settings.integrations" :key="key(m)">
            <b>{{ label(m.id, m.kind) }}</b
            ><select :disabled="!canChangeLevel(m)" v-model="m.level" :aria-label="label(m.id, m.kind)">
              <option value="retrieve">{{ t('kbPermissions.retrieve') }}</option>
              <option value="read">{{ t('kbPermissions.read') }}</option>
              <option value="maintain">{{ t('kbPermissions.maintain') }}</option></select
            ><button class="remove" @click="settings.integrations.splice(i, 1)">
              {{ t('kbPermissions.remove') }}
            </button>
          </div>
          <p>
            {{
              t('kbPermissions.readHint')
            }}
          </p>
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
        <t-button v-if="!settings || conflict" variant="outline" theme="default" size="small" :loading="loading" :disabled="saving" @click="load">
          {{ t('kbPermissions.reload') }}
        </t-button>
      </div>
      <footer>
        <t-button variant="outline" theme="default" :disabled="saving" @click="emit('close')">{{
          t('kbPermissions.cancel')
        }}</t-button
        ><t-button :loading="saving" :disabled="!settings || conflict || loading" @click="save">{{
          t('kbPermissions.save')
        }}</t-button>
      </footer>
    </div>
  </t-dialog>
</template>

<style scoped>
.permissions {
  color: var(--td-text-color-primary);
  font-size: 14px;
}
fieldset {
  min-width: 0;
  padding: 0;
  border: 0;
  margin: 0;
}
.subtitle,
.line,
nav,
footer,
.checks,
label {
  display: flex;
  align-items: center;
  gap: 10px;
}
.subtitle {
  color: var(--td-text-color-secondary);
  overflow-wrap: anywhere;
}
small {
  margin-left: auto;
  white-space: nowrap;
}
.line {
  justify-content: space-between;
  flex-wrap: wrap;
}
p {
  color: var(--td-text-color-secondary);
  font-size: 13px;
  line-height: 1.6;
  margin: 8px 0 0;
}
nav,
.row {
  border-bottom: 1px solid var(--td-component-border);
}
:where(button:not(.t-button)) {
  background: transparent;
  color: inherit;
  cursor: pointer;
  border: none;
  padding: 0;
  font: inherit;
}
nav {
  gap: 22px;
  overflow: auto;
}
nav button {
  padding: 10px 0;
  white-space: nowrap;
  border-bottom: 2px solid transparent;
}
nav button.current {
  color: var(--td-brand-color);
  border-color: currentColor;
  font-weight: 600;
}
.pane {
  max-height: min(44vh, 420px);
  overflow: auto;
  padding: 14px 3px 12px;
}
select,
input:not([type='checkbox']) {
  background: var(--td-bg-color-container);
  border: 1px solid var(--td-component-border);
  color: inherit;
  border-radius: 6px;
  padding: 6px 9px;
  font: inherit;
  max-width: 100%;
}
input[type='checkbox'] {
  accent-color: var(--td-brand-color);
  margin: 0;
}
.picker {
  margin: 16px 0 4px;
}
.picker select,
.picker input,
b {
  flex: 1;
  min-width: 0;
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
  width: 30px;
  height: 30px;
}
.remove,
[role='alert'] {
  color: var(--td-error-color);
}
[role='alert'] {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  padding: 10px;
  border-radius: 6px;
  background: var(--td-error-color-1);
}
button:disabled,
select:disabled {
  color: var(--td-text-color-disabled);
  cursor: default;
}
.checks {
  flex-wrap: wrap;
  gap: 10px 20px;
  margin: 10px 0 0 40px;
  font-size: 13px;
  overflow-wrap: anywhere;
}
.grid {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(150px, 1fr));
  margin: 14px 0 4px;
}
label {
  gap: 6px;
}
footer {
  justify-content: flex-end;
  margin-top: 14px;
}
@media (max-width: 520px) {
  .checks {
    margin-left: 0;
  }
  .pane {
    max-height: 38vh;
  }
  .line {
    gap: 7px;
  }
  nav {
    gap: 13px;
  }
}
</style>
