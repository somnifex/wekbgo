<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { MessagePlugin } from 'tdesign-vue-next'
import { get, put } from '@/utils/request'

type Candidate = { id: string; name: string; kind: 'user' | 'api_key' | 'application' }
type Member = { user_id: string; role: string; roles: string[]; expires_at?: string }
type Settings = {
  revision: number
  visibility: string
  published: boolean
  members: Member[]
  roles: { name: string; actions: string[] }[]
  integrations: { id: string; kind: string; level: string }[]
}
type Response = { data: { settings: Settings; candidates: Candidate[] } }
const props = defineProps<{ id: string; name: string }>()
const emit = defineEmits(['close', 'saved'])
const { locale } = useI18n()
const tr = (zh: string, en: string) => (locale.value.startsWith('zh') ? zh : en)
const url = '/api/v1/knowledge-bases/' + encodeURIComponent(props.id) + '/permissions'
const settings = ref<Settings>()
const original = ref<Settings>()
const choices = ref<Candidate[]>([])
const tab = ref(0)
const saving = ref(false)
const error = ref('')
const conflict = ref(false)
const newRole = ref('')
const selected = ref('')
const machine = ref('')
const actions = [
  ['asset.preview', '预览原件', 'Preview files'],
  ['asset.download', '下载原件', 'Download files'],
  ['search.citation.view', '查看引用详情', 'View citations'],
  ['asset.upload', '上传文件', 'Upload files'],
  ['asset.metadata', '编辑元数据', 'Edit metadata'],
  ['asset.convert', '重新解析', 'Reparse files'],
  ['content.edit', '编辑内容', 'Edit content'],
  ['content.delete', '删除内容', 'Delete content'],
  ['index.rebuild', '重建索引', 'Rebuild index'],
  ['task.view', '查看任务', 'View tasks'],
  ['task.cancel', '取消任务', 'Cancel tasks'],
]
const key = (c: { kind: string; id: string }) => c.kind + ':' + c.id
const users = computed(() =>
  choices.value.filter((c) => c.kind === 'user' && !settings.value?.members.some((m) => m.user_id === c.id)),
)
const integrations = computed(() =>
  choices.value.filter(
    (c) => c.kind !== 'user' && !settings.value?.integrations.some((m) => key(m) === key(c)),
  ),
)
const owners = computed(() => settings.value?.members.filter((m) => m.role === 'owner').length || 0)
const label = (id: string, kind = 'user') =>
  choices.value.find((c) => c.id === id && c.kind === kind)?.name ||
  tr('已失效', 'Inactive') + ' · ' + id.slice(0, 8)
async function load() {
  error.value = ''
  conflict.value = false
  try {
    const { data } = await get<Response>(url)
    const s = data.settings
    s.members = (s.members || []).map((m) => ({ ...m, roles: m.roles || [] }))
    s.roles ||= []
    s.integrations ||= []
    original.value = JSON.parse(JSON.stringify(s))
    settings.value = s
    choices.value = data.candidates || []
    selected.value = ''
    machine.value = ''
  } catch (e: any) {
    error.value = e.error || e.message || tr('无法读取配置', 'Could not load settings')
  }
}
onMounted(load)
function addMember() {
  if (!selected.value || !users.value.some((user) => user.id === selected.value)) return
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
  if (!s || saving.value) return
  if (s.roles.some((r) => !r.actions.length)) {
    error.value = tr('请为每个自定义角色选择动作', 'Select actions for each custom role')
    tab.value = 1
    return
  }
  const before = original.value
  if (
    before?.members.some(
      (m) => m.role === 'owner' && !s.members.some((n) => n.user_id === m.user_id && n.role === 'owner'),
    ) &&
    !window.confirm(
      tr('部分所有者将失去管理权限。继续保存？', 'Some owners will lose management access. Continue?'),
    )
  )
    return
  error.value = ''
  saving.value = true
  try {
    await put<Response>(url, s)
    MessagePlugin.success(tr('权限配置已保存', 'Permissions saved'))
    emit('saved')
  } catch (e: any) {
    conflict.value = e.status === 409
    error.value = conflict.value
      ? tr('权限已更新。重新加载会放弃本次未保存的修改。', 'Permissions changed. Reloading will discard unsaved edits.')
      : e.error || e.message || tr('保存失败', 'Save failed')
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
    :header="tr('访问权限', 'Access permissions')"
    width="min(700px, 96vw)"
    :close-on-overlay-click="false"
    :footer="false"
    @close="!saving && emit('close')"
  >
    <div class="permissions">
      <div class="subtitle">
        <t-icon name="folder" /> {{ name }}
        <small v-if="settings">{{ tr('版本', 'Revision') }} {{ settings.revision }}</small>
      </div>
      <fieldset v-if="settings" :disabled="saving">
        <p>{{ tr('权限始终生效。保存后立即应用成员、角色和外部访问授权。', 'Permissions always apply. Saving immediately updates member, role and external access grants.') }}</p>
        <nav>
          <button
            v-for="(title, i) in [
              tr('成员', 'Members'),
              tr('自定义角色', 'Custom roles'),
              tr('外部访问', 'External access'),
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
            <strong>{{ tr('库内可见范围', 'Visibility') }}</strong>
            <select v-model="settings.visibility" :aria-label="tr('可见范围', 'Visibility')">
              <option value="restricted">{{ tr('仅指定成员', 'Selected members') }}</option>
              <option value="tenant">{{ tr('租户内所有成员可查看', 'All tenant members can view') }}</option>
            </select>
          </div>
          <div class="line picker">
            <select v-model="selected" :aria-label="tr('选择成员', 'Select member')">
              <option value="">{{ tr('选择租户成员', 'Select a tenant member') }}</option>
              <option v-for="c in users" :key="c.id" :value="c.id">{{ c.name }}</option>
            </select>
            <t-button
              :disabled="!selected"
              @click="addMember"
              >{{ tr('添加成员', 'Add member') }}</t-button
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
                <option value="viewer">{{ tr('查看者', 'Viewer') }}</option>
                <option value="editor">{{ tr('编辑者', 'Editor') }}</option>
                <option value="owner">{{ tr('所有者', 'Owner') }}</option>
              </select>
              <button
                class="remove"
                :disabled="m.role === 'owner' && owners === 1"
                @click="settings.members.splice(i, 1)"
              >
                {{ tr('移除', 'Remove') }}
              </button>
            </div>
            <div class="checks" v-if="m.role !== 'owner'">
              <label v-for="r in settings.roles" :key="r.name"
                ><input type="checkbox" v-model="m.roles" :value="r.name" />{{ r.name }}</label
              >
              <label
                >{{ tr('有效至', 'Expires') }}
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
              tr(
                '至少保留一位所有者。编辑和下载仍受租户角色限制。',
                'Keep at least one owner. Tenant role limits still apply to edits and downloads.',
              )
            }}
          </p>
        </div>
        <div class="pane" v-else-if="tab === 1">
          <p>
            {{
              tr(
                '为基础角色补充动作，再到成员页分配。每个角色仅在当前库生效。',
                'Add permissions to a base role, then assign it on the Members tab. Roles apply to this library only.',
              )
            }}
          </p>
          <div class="line picker">
            <input
              v-model="newRole"
              maxlength="48"
              :placeholder="tr('角色名称，例如：资料审核员', 'Role name, e.g. Reviewer')"
              @keyup.enter="addRole"
            /><t-button
              :disabled="!newRole.trim() || settings.roles.some((r) => r.name === newRole.trim())"
              @click="addRole"
              >{{ tr('新建角色', 'Create role') }}</t-button
            >
          </div>
          <div class="row" v-for="r in settings.roles" :key="r.name">
            <div class="line">
              <b>{{ r.name }}</b
              ><button class="remove" @click="removeRole(r.name)">{{ tr('删除角色', 'Delete role') }}</button>
            </div>
            <div class="checks grid">
              <label v-for="a in actions" :key="a[0]"
                ><input v-model="r.actions" type="checkbox" :value="a[0]" />{{ tr(a[1], a[2]) }}</label
              >
            </div>
          </div>
        </div>
        <div class="pane" v-else>
          <div class="line">
            <strong>{{ tr('允许对外发布', 'Publish externally') }}</strong
            ><t-switch v-model="settings.published" />
          </div>
          <p>
            {{
              tr(
                '关闭时仅本租户授权成员可以访问。发布后仍须分别授权 API Key、MCP 端点或组织共享。',
                'Only authorized local members can access an unpublished library. Publishing still requires explicit key, MCP or organization grants.',
              )
            }}
          </p>
          <p v-if="!integrations.length">
            {{ tr('没有可添加的有效凭据或端点。', 'No more active keys or endpoints available.') }}
          </p>
          <div v-else class="line picker">
            <select v-model="machine" :aria-label="tr('选择应用', 'Select integration')">
              <option value="">
                {{ tr('选择 API Key 或 MCP 端点', 'Choose an API key or MCP endpoint') }}
              </option>
              <option v-for="c in integrations" :key="key(c)" :value="key(c)">
                {{ c.name }} · {{ c.kind === 'application' ? 'MCP' : 'API Key' }}
              </option></select
            ><t-button :disabled="!machine" @click="addIntegration">{{
              tr('添加授权', 'Add grant')
            }}</t-button>
          </div>
          <div class="line row" v-for="(m, i) in settings.integrations" :key="key(m)">
            <b>{{ label(m.id, m.kind) }}</b
            ><select v-model="m.level" :aria-label="label(m.id, m.kind)">
              <option value="retrieve">{{ tr('仅检索', 'Retrieve') }}</option>
              <option value="read">{{ tr('检索与读取', 'Read') }}</option>
              <option value="maintain">{{ tr('读取与维护', 'Maintain') }}</option></select
            ><button class="remove" @click="settings.integrations.splice(i, 1)">
              {{ tr('移除', 'Remove') }}
            </button>
          </div>
          <p>
            {{
              tr(
                '读取包含原件预览和下载。已有凭据的能力和知识库限制仍然有效。',
                'Read includes preview and download. Existing credential restrictions still apply.',
              )
            }}
          </p>
        </div>
      </fieldset>
      <p v-else-if="!error">{{ tr('正在读取权限…', 'Loading permissions…') }}</p>
      <div v-if="error" role="alert">
        <span>{{ error }}</span>
        <t-button v-if="!settings || conflict" variant="outline" theme="default" size="small" @click="load">
          {{ tr('重新加载', 'Reload') }}
        </t-button>
      </div>
      <footer>
        <t-button variant="outline" theme="default" :disabled="saving" @click="emit('close')">{{
          tr('取消', 'Cancel')
        }}</t-button
        ><t-button :loading="saving" :disabled="!settings || conflict" @click="save">{{
          tr('保存权限', 'Save permissions')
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
