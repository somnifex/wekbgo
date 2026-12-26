<script setup lang="ts">
import { computed, onMounted, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { MessagePlugin } from 'tdesign-vue-next'
import { KeyRound, Plus } from 'lucide-vue-next'
import {
  createMyKey,
  editMyKey,
  listMyKeys,
  revokeMyKey,
  type APIKey,
  type APIKeyCapability,
  type PersonalAPIKeyInput,
} from '@/api/keys'
import {
  listMyRoles,
  previewMyCredentialScope,
  type CredentialScopePreview,
  type UserRoleView,
} from '@/api/iam'
import { APPLICATION_CAPABILITIES } from '@/config/apiKeyCapabilities'
import { getApiBaseUrl } from '@/utils/api-base'
import { buildKnowledgeExample } from './knowledgeExample'

const { t } = useI18n()

const keys = ref<APIKey[]>([])
const myRoles = ref<UserRoleView[]>([])
const loading = ref(false)
const editing = ref(false)
const id = ref(0)
const busy = ref(false)
const token = ref('')
const expires = ref('')

const previewLoading = ref(false)
const preview = ref<CredentialScopePreview | null>(null)
let previewSeq = 0

const form = ref<PersonalAPIKeyInput>({
  name: '',
  user_role_ids: [],
  action_mode: 'inherit',
  allowed_actions: [],
  capabilities: ['retrieve'],
  knowledge_base_ids: [],
})

const base = new URL(
  getApiBaseUrl().replace(/\/$/, '') + '/api/v1',
  location.origin === 'null' ? 'http://localhost:18081' : location.origin,
).href

const capabilityOptions = computed(() => [
  ...APPLICATION_CAPABILITIES,
  { value: 'manage_iam' as APIKeyCapability, labelKey: 'serviceAccounts.capabilities.manage_iam', hintKey: '' },
])

const assignableRoles = computed(() =>
  myRoles.value.filter((r) => r.assignable_to_key && !r.revoked_at && r.role_status === 'active' &&
    (!r.starts_at || Date.parse(r.starts_at) <= Date.now()) && (!r.expires_at || Date.parse(r.expires_at) > Date.now())),
)

const roleOptions = computed(() =>
  assignableRoles.value.map((r) => ({
    value: r.id,
    label: r.role_name === r.role_code ? r.role_name : `${r.role_name} (${r.role_code})`,
  })),
)

const roleLabelMap = computed(() =>
  Object.fromEntries(myRoles.value.map((r) => [r.id, `${r.role_name} (${r.role_code})`])),
)

const availableKBOptions = computed(() =>
  (preview.value?.available_knowledge_bases || []).map((kb) => ({
    value: kb.kb_id,
    label: kb.kb_name || kb.kb_id,
  })),
)

const availableActions = computed(() => preview.value?.available_actions || [])
const readOnlyActions = computed(() => preview.value?.read_only_actions || [])

const requiresKB = computed(() =>
  (form.value.capabilities || []).some((cap) => cap !== 'manage_iam'),
)

const valid = computed(() => {
  if (!form.value.name.trim() || previewLoading.value || !preview.value) return false
  if (!form.value.user_role_ids.length) return false
  if (!form.value.capabilities?.length) return false
  if (requiresKB.value && !(form.value.knowledge_base_ids?.length)) return false
  if (form.value.action_mode === 'restricted' && !(form.value.allowed_actions?.length)) return false
  if (expires.value && Date.parse(expires.value) <= Date.now()) return false
  return true
})

function capabilityLabel(value: string) {
  const option = capabilityOptions.value.find((cap) => cap.value === value)
  return option ? t(option.labelKey) : t('system.globalSettings.audit.objects.other')
}

function authStatusTheme(status?: string): 'success' | 'warning' | 'danger' | 'default' {
  if (status === 'role_bound') return 'success'
  if (status === 'pending_assignment') return 'warning'
  if (status === 'revoked') return 'danger'
  return 'default'
}

function authStatusLabel(status?: string): string {
  if (status === 'role_bound') return t('iam.credentials.statusRoleBound')
  if (status === 'pending_assignment') return t('iam.credentials.statusPending')
  if (status === 'revoked') return t('iam.credentials.statusRevoked')
  return status ? t('system.unknown') : '—'
}

function extractError(err: any): string {
  return err?.response?.data?.error?.message || err?.response?.data?.error || err?.message || t('applicationKeys.failed')
}

async function load() {
  loading.value = true
  try {
    const [keysRes, rolesRes] = await Promise.all([listMyKeys(), listMyRoles()])
    keys.value = keysRes.data || []
    myRoles.value = rolesRes.data || []
  } catch (err) {
    MessagePlugin.error(extractError(err))
  } finally {
    loading.value = false
  }
}

async function refreshPreview() {
  const seq = ++previewSeq
  previewLoading.value = false
  if (!editing.value || !form.value.user_role_ids.length) {
    preview.value = null
    return
  }
  previewLoading.value = true
  try {
    const res = await previewMyCredentialScope({
      credential_type: 'api_key',
      user_role_ids: [...form.value.user_role_ids],
      knowledge_base_ids: [...(form.value.knowledge_base_ids || [])],
      action_mode: form.value.action_mode,
      allowed_actions: form.value.action_mode === 'restricted' ? [...(form.value.allowed_actions || [])] : undefined,
    })
    if (seq !== previewSeq) return
    preview.value = res?.data || null
    const validKBSet = new Set((preview.value?.available_knowledge_bases || []).map((k) => k.kb_id))
    form.value.knowledge_base_ids = (form.value.knowledge_base_ids || []).filter((kbId) => validKBSet.has(kbId))
    if (form.value.action_mode === 'restricted') {
      const validActSet = new Set(preview.value?.available_actions || [])
      form.value.allowed_actions = (form.value.allowed_actions || []).filter((a) => validActSet.has(a))
    }
  } catch {
    if (seq === previewSeq) preview.value = null
  } finally {
    if (seq === previewSeq) previewLoading.value = false
  }
}

watch(
  [
    editing,
    () => form.value.user_role_ids.join(','),
    () => form.value.knowledge_base_ids?.join(','),
    () => form.value.action_mode,
    () => form.value.allowed_actions?.join(','),
  ],
  () => {
    void refreshPreview()
  },
)

onMounted(load)

function open(key?: APIKey) {
  id.value = key?.id || 0
  const defaultRoleIds = key?.user_role_ids?.length
    ? [...key.user_role_ids]
    : assignableRoles.value.length === 1
      ? [assignableRoles.value[0].id]
      : []
  form.value = {
    name: key?.name || '',
    user_role_ids: defaultRoleIds,
    action_mode: key?.action_mode || 'inherit',
    allowed_actions: [...(key?.allowed_actions || [])],
    capabilities: [...(key?.capabilities ?? ['retrieve'])],
    knowledge_base_ids: [...(key?.knowledge_base_ids || [])],
  }
  const date = key?.expires_at && new Date(key.expires_at)
  expires.value = date
    ? new Date(date.getTime() - date.getTimezoneOffset() * 60000).toISOString().slice(0, 19)
    : ''
  preview.value = null
  editing.value = true
}

function applyReadOnlyPreset() {
  form.value.action_mode = 'restricted'
  form.value.allowed_actions = [...readOnlyActions.value]
}

async function save() {
  if (!valid.value || busy.value) return
  busy.value = true
  try {
    const input: PersonalAPIKeyInput = {
      name: form.value.name.trim(),
      user_role_ids: [...form.value.user_role_ids],
      action_mode: form.value.action_mode,
      allowed_actions: form.value.action_mode === 'restricted' ? [...(form.value.allowed_actions || [])] : undefined,
      capabilities: [...(form.value.capabilities || [])],
      knowledge_base_ids: [...(form.value.knowledge_base_ids || [])],
      expires_at_unix: expires.value ? Math.floor(Date.parse(expires.value) / 1000) : undefined,
    }
    if (id.value) {
      await editMyKey(id.value, input)
    } else {
      token.value = (await createMyKey(input)).data.token || ''
    }
    editing.value = false
    await load()
  } catch (err) {
    MessagePlugin.error(extractError(err))
  } finally {
    busy.value = false
  }
}

async function remove(key: APIKey) {
  try {
    await revokeMyKey(key.id)
    await load()
  } catch (err) {
    MessagePlugin.error(extractError(err))
  }
}
</script>

<template>
  <section class="application-keys">
    <header class="keys-header">
      <h2>{{ t('integrations.api.apiKeys') }}</h2>
      <t-button size="small" theme="primary" :disabled="assignableRoles.length === 0" @click="open()">
        <template #icon><Plus :size="14" /></template>
        {{ t('integrations.api.createApiKey') }}
      </t-button>
    </header>

    <t-alert
      v-if="!loading && assignableRoles.length === 0"
      theme="warning"
      :message="t('iam.credentials.noBindableRoles')"
    />

    <t-loading :loading="loading" size="small">
      <t-empty v-if="!loading && !keys.length" :description="t('integrations.api.noApiKeys')" />
      <article v-for="key in keys" :key="key.id">
        <div class="key-meta">
          <div class="key-title">
            <KeyRound :size="15" />
            <strong>{{ key.name }} · #{{ key.id }}</strong>
            <t-tag size="small" variant="light" :theme="authStatusTheme(key.authorization_status)">
              {{ authStatusLabel(key.authorization_status) }}
            </t-tag>
            <t-tag size="small" variant="outline">
              {{ key.action_mode === 'restricted' ? t('iam.credentials.modeRestricted') : t('iam.credentials.modeInherit') }}
            </t-tag>
          </div>
          <code>{{ key.api_key }}</code>
          <p v-if="key.user_role_ids?.length">
            {{ t('iam.credentials.boundRoles') }}: {{ key.user_role_ids.map((rid) => roleLabelMap[rid] || rid).join(', ') }}
          </p>
          <p v-if="key.capabilities?.length">{{ key.capabilities.map(capabilityLabel).join(' · ') }}</p>
          <p v-if="key.knowledge_base_ids?.length">
            {{ t('integrations.api.apiKeyKnowledgeScope') }}: {{ key.knowledge_base_ids.join(', ') }}
          </p>
          <p v-if="key.expires_at">{{ t('applicationKeys.expiry') }} {{ new Date(key.expires_at).toLocaleString() }}</p>
        </div>
        <div class="actions">
          <t-button variant="text" size="small" @click="open(key)">{{ t('common.edit') }}</t-button>
          <t-popconfirm :content="t('integrations.api.deleteApiKey') + ' ' + key.name + '?'" @confirm="remove(key)">
            <t-button variant="text" size="small" theme="danger">{{ t('common.delete') }}</t-button>
          </t-popconfirm>
        </div>
      </article>
    </t-loading>

    <details>
      <summary>cURL</summary>
      <pre>{{ buildKnowledgeExample(base, false) }}</pre>
    </details>

    <t-dialog
      v-model:visible="editing"
      attach="body"
      :z-index="3060"
      placement="center"
      width="min(620px, calc(100vw - 32px))"
      :header="t(id ? 'integrations.api.editApiKeyScope' : 'integrations.api.createApiKey')"
      :confirm-btn="{ disabled: !valid, loading: busy }"
      @confirm="save"
    >
      <div class="fields">
        <label>
          {{ t('integrations.api.apiKeyName') }}
          <t-input v-model="form.name" :maxlength="128" />
        </label>
        <label>
          {{ t('iam.credentials.boundRoles') }}
          <t-select
            v-model="form.user_role_ids"
            multiple
            filterable
            :options="roleOptions"
            :popup-props="{ zIndex: 3100 }"
          />
        </label>
        <label>
          {{ t('integrations.api.apiKeyKnowledgeScope') }}
          <t-select
            v-model="form.knowledge_base_ids"
            multiple
            filterable
            :loading="previewLoading"
            :options="availableKBOptions"
            :popup-props="{ zIndex: 3100 }"
          />
        </label>
        <div class="field-block">
          <span class="field-title">{{ t('iam.credentials.capabilities') }}</span>
          <t-checkbox-group v-model="form.capabilities">
            <t-checkbox v-for="cap in capabilityOptions" :key="cap.value" :value="cap.value">
              {{ t(cap.labelKey) }}
            </t-checkbox>
          </t-checkbox-group>
        </div>
        <div class="field-block">
          <div class="action-mode-bar">
            <span class="field-title">{{ t('iam.credentials.actionMode') }}</span>
            <t-button
              v-if="readOnlyActions.length"
              size="small"
              variant="outline"
              @click="applyReadOnlyPreset"
            >
              {{ t('iam.credentials.readOnlyPreset') }}
            </t-button>
          </div>
          <t-radio-group v-model="form.action_mode">
            <t-radio value="inherit">{{ t('iam.credentials.modeInherit') }}</t-radio>
            <t-radio value="restricted">{{ t('iam.credentials.modeRestricted') }}</t-radio>
          </t-radio-group>
          <div v-if="form.action_mode === 'restricted'" class="action-grid">
            <t-checkbox-group v-model="form.allowed_actions">
              <t-checkbox v-for="act in availableActions" :key="act" :value="act">
                <span>{{ t('iam.actions.' + act.replaceAll('.', '_'), t('system.globalSettings.audit.objects.other')) }}</span>
              </t-checkbox>
            </t-checkbox-group>
          </div>
        </div>
        <div v-if="preview && (!requiresKB || form.knowledge_base_ids?.length)" class="preview-box">
          <div class="preview-row">
            <span>{{ t('iam.credentials.effectiveKBs') }}</span>
            <strong>{{ preview.effective_knowledge_bases.length }}</strong>
          </div>
          <div class="preview-row">
            <span>{{ t('iam.credentials.effectiveActions') }}</span>
            <strong>{{ preview.effective_actions.length }}</strong>
          </div>
        </div>
        <label>
          {{ t('applicationKeys.expiry') }}
          <input v-model="expires" type="datetime-local" step="1" />
        </label>
      </div>
    </t-dialog>

    <t-dialog
      :visible="!!token"
      attach="body"
      :z-index="3080"
      :header="t('integrations.api.apiKeyCreated')"
      :cancel-btn="null"
      :close-on-overlay-click="false"
      @close="token = ''"
      @confirm="token = ''"
    >
      <p>{{ t('platformApiKeys.createdDescription') }}</p>
      <code class="secret">{{ token }}</code>
    </t-dialog>
  </section>
</template>

<style scoped>
.application-keys {
  display: flex;
  flex-direction: column;
  gap: 14px;
}
.keys-header {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
}
.keys-header h2 {
  margin: 0;
  font-size: var(--app-text-xl);
  font-weight: 600;
}
article {
  display: flex;
  justify-content: space-between;
  align-items: flex-start;
  gap: 12px;
  padding: 12px 14px;
  border: 1px solid var(--td-component-border);
  border-radius: 8px;
  background: var(--td-bg-color-container);
}
.key-meta {
  display: flex;
  flex-direction: column;
  gap: 4px;
  min-width: 0;
}
.key-title {
  display: flex;
  align-items: center;
  gap: 8px;
  flex-wrap: wrap;
}
.key-meta p {
  margin: 0;
  font-size: var(--app-text-sm);
  color: var(--td-text-color-secondary);
}
.actions {
  display: flex;
  align-items: center;
  gap: 4px;
  flex-shrink: 0;
}
.fields {
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  gap: 14px;
  max-height: calc(100dvh - 180px);
  overflow-y: auto;
  padding: 2px;
}
.fields > label {
  display: flex;
  flex-direction: column;
  gap: 6px;
  font-size: var(--app-text-md);
  font-weight: 500;
}
.field-block {
  display: flex;
  flex-direction: column;
  gap: 8px;
}
.field-title {
  font-size: var(--app-text-md);
  font-weight: 500;
}
.action-mode-bar {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
}
.fields :deep(.t-checkbox-group) {
  display: flex;
  flex-wrap: wrap;
  gap: 10px 16px;
}
.fields :deep(.t-checkbox) {
  margin: 0;
}
.action-grid {
  max-height: 180px;
  overflow: auto;
  padding: 8px 10px;
  border: 1px solid var(--td-component-border);
  border-radius: 6px;
  background: var(--td-bg-color-secondarycontainer);
}
.preview-box {
  display: flex;
  gap: 20px;
  padding: 10px 12px;
  border: 1px solid var(--td-component-border);
  border-radius: 6px;
  background: var(--td-bg-color-secondarycontainer);
  font-size: var(--app-text-md);
}
.preview-row {
  display: flex;
  align-items: center;
  gap: 8px;
}
input[type='datetime-local'] {
  padding: 6px 9px;
  border: 1px solid var(--td-component-border);
  border-radius: 6px;
  background: var(--td-bg-color-container);
  color: inherit;
  font: inherit;
}
code {
  font-family: var(--td-font-family-mono);
  font-size: var(--app-text-sm);
}
.secret {
  display: block;
  margin-top: 8px;
  padding: 10px;
  border-radius: 6px;
  background: var(--td-bg-color-secondarycontainer);
  word-break: break-all;
}
pre {
  overflow: auto;
  padding: 10px 12px;
  border-radius: 6px;
  background: var(--td-bg-color-secondarycontainer);
  font-size: var(--app-text-sm);
}
</style>
