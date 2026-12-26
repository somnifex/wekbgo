<template>
  <div class="mcp-server-panel">
    <div class="channels-section">
      <div class="channels-header">
        <span class="channels-title">{{ $t('integrations.mcpserver.listTitle') }}</span>
        <span class="channels-count">{{ endpoints.length }}</span>
      </div>

      <t-alert
        v-if="!loading && assignableRoles.length === 0"
        theme="warning"
        :message="$t('iam.credentials.noBindableRoles')"
        class="mcp-role-alert"
      />

      <t-loading :loading="loading" size="small" class="channels-loading-wrap">
        <div v-if="!loading" class="channel-grid">
          <div
            v-for="ep in endpoints"
            :key="ep.id"
            role="button"
            tabindex="0"
            @keydown.enter.self.prevent="openEdit(ep)" @keydown.space.self.prevent="openEdit(ep)"
            class="channel-card channel-card--clickable"
            @click="openEdit(ep)"
          >
            <div class="channel-card__badge">
              <Wrench :size="22" />
            </div>
            <div class="channel-card__body">
              <div class="channel-card__header">
                <h3 class="channel-card__title">{{ ep.name }}</h3>
                <t-tag
                  v-if="ep.authorization_status"
                  size="small"
                  variant="light"
                  :theme="authStatusTheme(ep.authorization_status)"
                >
                  {{ authStatusLabel(ep.authorization_status) }}
                </t-tag>
                <t-tag v-if="!ep.enabled" size="small" variant="light" theme="warning">
                  {{ $t('integrations.mcpserver.disabled') }}
                </t-tag>
              </div>
              <span class="channel-card__agent-name">
                {{ $t('integrations.mcpserver.cardSummary', { tools: ep.tools.length, scope: scopeLabel(ep) }) }}
              </span>
            </div>
            <div class="channel-card__actions" @click.stop>
              <t-dropdown
                trigger="click"
                placement="bottom-right"
                attach="body"
                :options="menuOptions(ep)"
                @click="handleMenuClick($event, ep)"
              >
                <t-button :aria-label="ep.name" variant="text" shape="square" size="small" class="channel-card__action-btn" @click.stop>
                  <template #icon><Ellipsis :size="16" /></template>
                </t-button>
              </t-dropdown>
              <t-popconfirm
                :content="$t('integrations.mcpserver.deleteConfirm')"
                :confirm-btn="{ content: $t('common.delete'), theme: 'danger' }"
                :cancel-btn="{ content: $t('common.cancel') }"
                placement="bottom-right"
                @confirm="() => removeEndpoint(ep)"
              >
                <t-tooltip :content="$t('common.delete')" placement="top">
                  <t-button :aria-label="$t('common.delete')" theme="danger" shape="square" variant="text" size="small" class="channel-card__action-btn" @click.stop>
                    <template #icon><Trash2 :size="16" /></template>
                  </t-button>
                </t-tooltip>
              </t-popconfirm>
            </div>
          </div>

          <button
            type="button"
            class="channel-card channel-card--add"
            :disabled="assignableRoles.length === 0"
            @click="openCreate"
          >
            <span class="channel-card__badge" aria-hidden="true">
              <Plus :size="16" />
            </span>
            <div class="channel-card__body">
              <div class="channel-card__header">
                <span class="channel-card__title">{{ $t('integrations.mcpserver.create') }}</span>
              </div>
            </div>
            <span class="channel-card__actions channel-card__actions--spacer" aria-hidden="true" />
          </button>
        </div>
      </t-loading>
    </div>

    <SettingDrawer
      v-model:visible="showDrawer"
      class="mcp-endpoint-drawer"
      :title="editing ? $t('integrations.mcpserver.editTitle') : $t('integrations.mcpserver.createTitle')"
      :description="drawerStepDescription"
      storage-key="setting-drawer:mcp-endpoint"
      width="600px"
      :confirm-loading="saving"
      :confirm-text="drawerConfirmText"
      :close-on-overlay-click="!freshToken"
      @confirm="handleDrawerConfirm"
      @cancel="closeDrawer"
    >
      <template #headerIcon><Wrench :size="18" /></template>
      <template v-if="wizardStep > 0 && editing" #footer-left>
        <t-button variant="outline" @click="goToWizardStep(0)">
          {{ $t('common.back') }}
        </t-button>
      </template>

      <div class="im-steps">
        <button
          v-for="(title, i) in stepTitles"
          :key="i"
          type="button"
          :class="['im-step', { active: wizardStep === i, done: wizardStep > i }]"
          :disabled="!editing && i > 0"
          @click="goToWizardStep(i)"
        >
          <span class="im-step-num">
            <Check v-if="wizardStep > i" class="im-step-check" :size="16" />
            <template v-else>{{ i + 1 }}</template>
          </span>
          <span class="im-step-title">{{ title }}</span>
        </button>
      </div>

      <!-- Step 1: configuration -->
      <div v-if="wizardStep === 0" class="im-step-body">
        <section class="setting-drawer__section">
          <h4 class="setting-drawer__section-title">{{ $t('integrations.mcpserver.sectionBasic') }}</h4>
          <div class="form-item">
            <label class="form-label required">{{ $t('integrations.mcpserver.nameLabel') }}</label>
            <t-input v-model="form.name" :placeholder="$t('integrations.mcpserver.namePlaceholder')" :maxlength="255" />
          </div>
          <div class="form-item">
            <label class="form-label">{{ $t('integrations.mcpserver.descriptionLabel') }}</label>
            <t-textarea v-model="form.description" :autosize="{ minRows: 2, maxRows: 4 }" :placeholder="$t('integrations.mcpserver.descriptionPlaceholder')" />
          </div>
          <div class="form-item enable-row">
            <label class="form-label form-label--inline">{{ $t('integrations.mcpserver.enabledLabel') }}</label>
            <t-switch v-model="form.enabled" size="small" />
          </div>
        </section>

        <section class="setting-drawer__section">
          <h4 class="setting-drawer__section-title">{{ $t('integrations.mcpserver.sectionScope') }}</h4>
          <div class="form-item">
            <label class="form-label required">{{ $t('iam.credentials.boundRoles') }}</label>
            <t-select
              v-model="form.user_role_ids"
              :popup-props="{ zIndex: 3050 }"
              multiple
              filterable
              :options="roleOptions"
              :placeholder="$t('iam.credentials.selectRoles')"
            />
          </div>
          <div class="form-item">
            <label class="form-label required">{{ $t('integrations.mcpserver.kbScopeLabel') }}</label>
            <t-select
              v-model="form.knowledge_base_ids"
              :popup-props="{ zIndex: 3050 }"
              multiple
              filterable
              clearable
              :loading="previewLoading"
              :options="kbOptions"
              :placeholder="$t('integrations.mcpserver.kbScopePlaceholder')"
            />
            <p class="form-desc">{{ $t('integrations.mcpserver.kbScopeHint') }}</p>
          </div>
          <div class="form-item">
            <div class="action-mode-bar">
              <label class="form-label form-label--inline">{{ $t('iam.credentials.actionMode') }}</label>
              <t-button
                v-if="readOnlyActions.length"
                size="small"
                variant="outline"
                @click="applyReadOnlyPreset"
              >
                {{ $t('iam.credentials.readOnlyPreset') }}
              </t-button>
            </div>
            <t-radio-group v-model="form.action_mode">
              <t-radio value="inherit">{{ $t('iam.credentials.modeInherit') }}</t-radio>
              <t-radio value="restricted">{{ $t('iam.credentials.modeRestricted') }}</t-radio>
            </t-radio-group>
            <div v-if="form.action_mode === 'restricted'" class="action-grid">
              <t-checkbox-group v-model="form.allowed_actions">
                <t-checkbox v-for="act in availableActions" :key="act" :value="act">
                  <span>{{ t('iam.actions.' + act.replaceAll('.', '_'), t('system.globalSettings.audit.objects.other')) }}</span>
                </t-checkbox>
              </t-checkbox-group>
            </div>
          </div>
          <div v-if="preview && form.knowledge_base_ids.length" class="preview-box">
            <div class="preview-row">
              <span>{{ $t('iam.credentials.effectiveKBs') }}</span>
              <strong>{{ preview.effective_knowledge_bases.length }}</strong>
            </div>
            <div class="preview-row">
              <span>{{ $t('iam.credentials.effectiveActions') }}</span>
              <strong>{{ preview.effective_actions.length }}</strong>
            </div>
          </div>
        </section>

        <section class="setting-drawer__section">
          <h4 class="setting-drawer__section-title">{{ $t('integrations.mcpserver.sectionTools') }}</h4>
          <p class="form-desc form-desc--block">{{ $t('integrations.mcpserver.toolsHint') }}</p>
          <div class="tool-group-list">
            <div v-for="group in groupedTools" :key="group.group" class="tool-group">
              <div class="tool-group__header">
                <span class="tool-group__name">{{ $t(`integrations.mcpserver.groups.${group.group}`) }}</span>
                <t-button size="small" variant="text" @click="toggleGroup(group, !groupAllSelected(group))">
                  {{ groupAllSelected(group) ? $t('integrations.mcpserver.clearGroup') : $t('integrations.mcpserver.selectGroup') }}
                </t-button>
              </div>
              <div class="tool-group__items">
                <div v-for="tool in group.tools" :key="tool.name" class="tool-item" :class="{ 'tool-item--danger': tool.destructive }">
                  <t-checkbox :model-value="toolSelections[tool.name] === true" @change="(v: boolean) => setToolSelected(tool.name, v)">
                    <span class="tool-item__label">
                      {{ $t(`integrations.mcpserver.tools.${tool.name}`) }}
                      <code class="tool-item__code">{{ tool.name }}</code>
                    </span>
                  </t-checkbox>
                  <p class="form-desc">{{ $t(`integrations.mcpserver.tools.${tool.name}Desc`) }}</p>
                </div>
              </div>
            </div>
          </div>
          <p v-if="selectedToolCount === 0" class="form-desc form-desc--error">{{ $t('integrations.mcpserver.toolsRequired') }}</p>
        </section>

        <section class="setting-drawer__section">
          <h4 class="setting-drawer__section-title">{{ $t('integrations.mcpserver.sectionLimits') }}</h4>
          <div class="form-item">
            <label class="form-label">{{ $t('integrations.mcpserver.rateLimitLabel') }}</label>
            <t-input-number v-model="form.rate_limit_per_minute" class="form-number" :min="1" :max="6000" theme="column" />
            <p class="form-desc">{{ $t('integrations.mcpserver.rateLimitHint') }}</p>
          </div>
          <div class="form-item">
            <label class="form-label">{{ $t('applicationKeys.expiry') }}</label>
            <input v-model="form.expires" type="datetime-local" step="1" class="expiry-input" />
          </div>
        </section>
      </div>

      <!-- Step 2: connection (token shown once right after create / rotate) -->
      <div v-else-if="editing" class="im-step-body">
        <section class="setting-drawer__section">
          <h4 class="setting-drawer__section-title">{{ $t('integrations.mcpserver.sectionConnect') }}</h4>
          <t-alert v-if="freshToken" theme="warning" :message="$t('integrations.mcpserver.tokenOnce')" class="connect-alert" />
          <p v-else class="form-desc form-desc--block">
            {{ $t('integrations.mcpserver.connectHintExisting', { hint: editing.token_hint }) }}
          </p>

          <div v-if="freshToken" class="form-item">
            <label class="form-label">{{ $t('integrations.mcpserver.tokenLabel') }}</label>
            <div class="code-toolbar">
              <pre class="code-toolbar__code">{{ freshToken }}</pre>
              <t-button class="code-toolbar__copy" size="small" variant="text" shape="square" :title="$t('common.copy')" @click="copyText(freshToken)">
                <Copy :size="16" />
              </t-button>
            </div>
          </div>

          <div class="form-item">
            <label class="form-label">{{ $t('integrations.mcpserver.urlLabel') }}</label>
            <div class="code-toolbar">
              <pre class="code-toolbar__code">{{ endpointUrl(editing) }}</pre>
              <t-button class="code-toolbar__copy" size="small" variant="text" shape="square" :title="$t('common.copy')" @click="copyText(endpointUrl(editing))">
                <Copy :size="16" />
              </t-button>
            </div>
          </div>

          <div class="form-item">
            <label class="form-label">{{ $t('integrations.mcpserver.snippetsLabel') }}</label>
            <p v-if="!freshToken" class="form-desc form-desc--block">{{ $t('integrations.mcpserver.connectPlaceholderHint') }}</p>
            <t-tabs v-model="snippetTab" size="medium" class="snippet-tabs">
              <t-tab-panel v-for="snippet in connectSnippets" :key="snippet.key" :value="snippet.key" :label="$t(`integrations.mcpserver.snippet.${snippet.key}Title`)">
                <p class="form-desc form-desc--block">{{ $t(`integrations.mcpserver.snippet.${snippet.key}Desc`) }}</p>
                <div class="code-toolbar">
                  <pre class="code-toolbar__code">{{ snippet.text }}</pre>
                  <t-button class="code-toolbar__copy" size="small" variant="text" shape="square" :title="$t('common.copy')" @click="copyText(snippet.text)">
                    <Copy :size="16" />
                  </t-button>
                </div>
              </t-tab-panel>
            </t-tabs>
          </div>
        </section>
      </div>
    </SettingDrawer>
    <t-dialog :visible="!!reenable" :header="$t('integrations.mcpserver.menuEnable')" attach="body" :z-index="3100"
      width="min(480px, calc(100vw - 32px))" :confirm-btn="$t('integrations.mcpserver.menuEnable')"
      :cancel-btn="$t('common.cancel')" @confirm="confirmReenable" @close="reenable = null" @cancel="reenable = null">
      <p v-if="reenable">{{ $t('integrations.mcpserver.reenable', { name: reenable.name }) }}</p>
    </t-dialog>
  </div>
</template>

<script setup lang="ts">
import { Check, Copy, Ellipsis, Plus, Trash2, Wrench } from 'lucide-vue-next'
import { computed, onMounted, reactive, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { MessagePlugin } from 'tdesign-vue-next'
import { copyWithToast } from '@/utils/clipboard'
import { useApiBaseUrlDisplay } from '@/composables/useApiBaseUrlDisplay'
import { resolveMcpBaseUrl } from '@/utils/mcpBaseUrl'
import SettingDrawer from '@/components/settings/SettingDrawer.vue'
import {
  listMyRoles,
  previewMyCredentialScope,
  type CredentialScopePreview,
  type UserRoleView,
} from '@/api/iam'
import {
  createMcpEndpoint,
  deleteMcpEndpoint,
  getMcpEndpointToolCatalog,
  listMcpEndpoints,
  rotateMcpEndpointToken,
  updateMcpEndpoint,
  type McpEndpoint,
  type McpEndpointPayload,
  type McpEndpointToolCatalog,
} from '@/api/mcp-endpoint'
import {
  buildClaudeCodeCommand,
  buildHttpClientSnippet,
  buildVsCodeClientSnippet,
  buildMcpEndpointUrl,
  buildStdioBridgeSnippet,
  groupTools,
} from './mcpServerIntegration'

const { t } = useI18n()
const { apiBaseUrlDisplay } = useApiBaseUrlDisplay()

const loading = ref(false)
const endpoints = ref<McpEndpoint[]>([])
const catalog = ref<McpEndpointToolCatalog>({ groups: [], tools: [], default_tools: [] })
const myRoles = ref<UserRoleView[]>([])

const assignableRoles = computed(() =>
  myRoles.value.filter((r) => r.assignable_to_key && !r.revoked_at && r.role_status === 'active' &&
    (!r.starts_at || Date.parse(r.starts_at) <= Date.now()) && (!r.expires_at || Date.parse(r.expires_at) > Date.now())),
)
const roleOptions = computed(() =>
  assignableRoles.value.map((r) => ({
    label: r.role_name === r.role_code ? r.role_name : `${r.role_name} (${r.role_code})`,
    value: r.id,
  })),
)

const previewLoading = ref(false)
const preview = ref<CredentialScopePreview | null>(null)
let previewSeq = 0

const kbOptions = computed(() =>
  (preview.value?.available_knowledge_bases ?? []).map((kb) => ({
    value: kb.kb_id,
    label: kb.kb_name || kb.kb_id,
  })),
)
const availableActions = computed(() => preview.value?.available_actions ?? [])
const readOnlyActions = computed(() => preview.value?.read_only_actions ?? [])

const showDrawer = ref(false)
const saving = ref(false)
const editing = ref<McpEndpoint | null>(null)
const wizardStep = ref(0)
const snippetTab = ref('http')
// Plaintext token from the create / rotate response; shown once on step 2.
const freshToken = ref('')

const stepTitles = computed(() => [
  t('integrations.mcpserver.stepConfig'),
  t('integrations.mcpserver.stepConnect'),
])
const drawerStepDescription = computed(() => {
  if (wizardStep.value === 0) return t('integrations.mcpserver.drawerDesc')
  return freshToken.value
    ? t('integrations.mcpserver.tokenDialogTitle')
    : t('integrations.mcpserver.connectDialogTitle')
})
const drawerConfirmText = computed(() => {
  if (wizardStep.value > 0) return t('common.finish')
  return editing.value ? t('common.save') : t('integrations.mcpserver.create')
})
const form = reactive({
  name: '',
  description: '',
  enabled: true,
  user_role_ids: [] as string[],
  action_mode: 'inherit' as 'inherit' | 'restricted',
  allowed_actions: [] as string[],
  knowledge_base_ids: [] as string[],
  default_agent_id: '',
  rate_limit_per_minute: 60,
  expires: '',
})
const toolSelections = reactive<Record<string, boolean>>({})

const groupedTools = computed(() => groupTools(catalog.value.groups, catalog.value.tools))
const selectedToolNames = computed(() => catalog.value.tools.filter((tl) => toolSelections[tl.name]).map((tl) => tl.name))
const selectedToolCount = computed(() => selectedToolNames.value.length)
const askSelected = computed(() => toolSelections.ask === true)

const connectSnippets = computed(() => {
  const ep = editing.value
  if (!ep) return []
  const url = endpointUrl(ep)
  return [
    { key: 'http', text: buildHttpClientSnippet(ep.name, url, freshToken.value, ep.id) },
    { key: 'vscode', text: buildVsCodeClientSnippet(ep.name, url, freshToken.value, ep.id) },
    { key: 'claudeCode', text: buildClaudeCodeCommand(ep.name, url, freshToken.value, ep.id) },
    { key: 'stdio', text: buildStdioBridgeSnippet(ep.name, url, freshToken.value, ep.id) },
  ]
})

function endpointUrl(ep: McpEndpoint): string {
  return buildMcpEndpointUrl(resolveMcpBaseUrl() || apiBaseUrlDisplay.value, ep.path)
}

function scopeLabel(ep: McpEndpoint): string {
  if (!ep.knowledge_base_ids?.length) return t('integrations.mcpserver.scopeNone')
  return t('integrations.mcpserver.scopeCount', { count: ep.knowledge_base_ids.length })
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

function setToolSelected(name: string, selected: boolean) {
  toolSelections[name] = selected
}

function groupAllSelected(group: { tools: { name: string }[] }) {
  return group.tools.every((tl) => toolSelections[tl.name])
}

function toggleGroup(group: { tools: { name: string }[] }, selected: boolean) {
  for (const tl of group.tools) toolSelections[tl.name] = selected
}

function resetForm(ep: McpEndpoint | null) {
  form.name = ep?.name ?? ''
  form.description = ep?.description ?? ''
  form.enabled = ep?.enabled ?? true
  form.user_role_ids = ep?.user_role_ids?.length
    ? [...ep.user_role_ids]
    : assignableRoles.value.length === 1
      ? [assignableRoles.value[0].id]
      : []
  form.action_mode = ep?.action_mode ?? 'inherit'
  form.allowed_actions = [...(ep?.allowed_actions ?? [])]
  form.knowledge_base_ids = [...(ep?.knowledge_base_ids ?? [])]
  form.default_agent_id = ep?.default_agent_id ?? ''
  form.rate_limit_per_minute = ep?.rate_limit_per_minute || 60
  const date = ep?.expires_at ? new Date(ep.expires_at) : null
  form.expires = date
    ? new Date(date.getTime() - date.getTimezoneOffset() * 60000).toISOString().slice(0, 19)
    : ''
  const selected = new Set(ep ? ep.tools : catalog.value.default_tools)
  for (const key of Object.keys(toolSelections)) delete toolSelections[key]
  for (const tl of catalog.value.tools) toolSelections[tl.name] = selected.has(tl.name)
}

async function load() {
  loading.value = true
  try {
    const [epRes, catRes, rolesRes] = await Promise.all([
      listMcpEndpoints(),
      getMcpEndpointToolCatalog(),
      listMyRoles(),
    ])
    endpoints.value = epRes?.data ?? []
    catalog.value = catRes?.data ?? { groups: [], tools: [], default_tools: [] }
    myRoles.value = rolesRes?.data ?? []
  } catch (err: any) {
    MessagePlugin.error(err?.message || t('integrations.mcpserver.loadFailed'))
  } finally {
    loading.value = false
  }
}

async function refreshPreview() {
  const seq = ++previewSeq
  previewLoading.value = false
  if (!showDrawer.value || wizardStep.value !== 0 || !form.user_role_ids.length) {
    preview.value = null
    return
  }
  previewLoading.value = true
  try {
    const res = await previewMyCredentialScope({
      credential_type: 'mcp',
      user_role_ids: [...form.user_role_ids],
      knowledge_base_ids: [...form.knowledge_base_ids],
      action_mode: form.action_mode,
      allowed_actions: form.action_mode === 'restricted' ? [...form.allowed_actions] : undefined,
    })
    if (seq !== previewSeq) return
    preview.value = res?.data ?? null
    const validKBSet = new Set((preview.value?.available_knowledge_bases ?? []).map((kb) => kb.kb_id))
    const filteredKBs = form.knowledge_base_ids.filter((id) => validKBSet.has(id))
    if (filteredKBs.length !== form.knowledge_base_ids.length) {
      form.knowledge_base_ids = filteredKBs
    }
    if (form.action_mode === 'restricted') {
      const validActSet = new Set(preview.value?.available_actions ?? [])
      const filteredActs = form.allowed_actions.filter((act) => validActSet.has(act))
      if (filteredActs.length !== form.allowed_actions.length) {
        form.allowed_actions = filteredActs
      }
    }
  } catch {
    if (seq === previewSeq) preview.value = null
  } finally {
    if (seq === previewSeq) previewLoading.value = false
  }
}

watch(
  () => [
    showDrawer.value,
    wizardStep.value,
    form.user_role_ids.join(','),
    form.knowledge_base_ids.join(','),
    form.action_mode,
    form.allowed_actions.join(','),
  ],
  () => {
    if (!showDrawer.value || wizardStep.value === 0) void refreshPreview()
  },
)

function applyReadOnlyPreset() {
  form.action_mode = 'restricted'
  form.allowed_actions = [...readOnlyActions.value]
}

function openCreate() {
  editing.value = null
  freshToken.value = ''
  wizardStep.value = 0
  resetForm(null)
  preview.value = null
  showDrawer.value = true
}

function openEdit(ep: McpEndpoint, step: 0 | 1 = 0, token = '') {
  editing.value = ep
  freshToken.value = token
  wizardStep.value = step
  snippetTab.value = 'http'
  resetForm(ep)
  preview.value = null
  showDrawer.value = true
}

function goToWizardStep(step: number) {
  if (step < 0 || step >= stepTitles.value.length) return
  if (step > 0 && !editing.value) return
  wizardStep.value = step
}

function closeDrawer() {
  showDrawer.value = false
  freshToken.value = ''
}

function handleDrawerConfirm() {
  if (wizardStep.value > 0) {
    closeDrawer()
    return
  }
  void saveForm()
}

function buildPayload(): McpEndpointPayload {
  const payload: McpEndpointPayload = {
    name: form.name.trim(),
    description: form.description.trim(),
    enabled: form.enabled,
    user_role_ids: [...form.user_role_ids],
    action_mode: form.action_mode,
    allowed_actions: form.action_mode === 'restricted' ? [...form.allowed_actions] : undefined,
    knowledge_base_ids: [...form.knowledge_base_ids],
    tools: [...selectedToolNames.value],
    default_agent_id: askSelected.value ? form.default_agent_id : '',
    rate_limit_per_minute: form.rate_limit_per_minute,
  }
  if (form.expires) {
    payload.expires_at_unix = Math.floor(Date.parse(form.expires) / 1000)
  } else if (editing.value?.expires_at) {
    payload.clear_expires_at = true
  }
  return payload
}

const reenable = ref<{ name: string; action: () => Promise<void> } | null>(null)
async function confirmReenable() {
  const pending = reenable.value
  reenable.value = null
  await pending?.action()
}

async function saveForm(confirmed = false) {
  if (saving.value || previewLoading.value) return
  if (!form.name.trim()) {
    MessagePlugin.warning(t('integrations.mcpserver.nameRequired'))
    return
  }
  if (!form.user_role_ids.length) {
    MessagePlugin.warning(t('iam.credentials.rolesRequired'))
    return
  }
  const availableSet = new Set((preview.value?.available_knowledge_bases ?? []).map((kb) => kb.kb_id))
  if (!form.knowledge_base_ids.length || form.knowledge_base_ids.some((id) => !availableSet.has(id))) {
    MessagePlugin.warning(t('integrations.mcpserver.scopeRequired'))
    return
  }
  if (form.action_mode === 'restricted' && !form.allowed_actions.length) {
    MessagePlugin.warning(t('iam.credentials.actionsRequired'))
    return
  }
  if (selectedToolCount.value === 0) {
    MessagePlugin.warning(t('integrations.mcpserver.toolsRequired'))
    return
  }
  if (form.expires) {
    const parsed = Date.parse(form.expires)
    if (Number.isNaN(parsed) || parsed <= Date.now()) {
      MessagePlugin.warning(t('iam.credentials.invalidExpiry'))
      return
    }
  }
  if (editing.value && !editing.value.enabled && form.enabled && !confirmed) {
    reenable.value = { name: form.name.trim(), action: () => saveForm(true) }
    return
  }
  saving.value = true
  try {
    const payload = buildPayload()
    if (editing.value) {
      await updateMcpEndpoint(editing.value.id, payload)
      MessagePlugin.success(t('integrations.mcpserver.updated'))
      showDrawer.value = false
      await load()
    } else {
      const res = await createMcpEndpoint(payload)
      MessagePlugin.success(t('integrations.mcpserver.created'))
      await load()
      // Stay in the drawer and move to the connection step so the one-time
      // token is read in place instead of in a second, taller dialog.
      if (res?.data) openEdit(res.data, 1, res.data.token || '')
    }
  } catch (err: any) {
    MessagePlugin.error(err?.message || t('integrations.mcpserver.saveFailed'))
  } finally {
    saving.value = false
  }
}

async function removeEndpoint(ep: McpEndpoint) {
  try {
    await deleteMcpEndpoint(ep.id)
    MessagePlugin.success(t('integrations.mcpserver.deleted'))
    await load()
  } catch (err: any) {
    MessagePlugin.error(err?.message || t('integrations.mcpserver.deleteFailed'))
  }
}

async function rotateToken(ep: McpEndpoint) {
  try {
    const res = await rotateMcpEndpointToken(ep.id)
    MessagePlugin.success(t('integrations.mcpserver.rotated'))
    await load()
    if (res?.data) openEdit(res.data, 1, res.data.token || '')
  } catch (err: any) {
    MessagePlugin.error(err?.message || t('integrations.mcpserver.rotateFailed'))
  }
}

async function toggleEnabled(ep: McpEndpoint, confirmed = false) {
  if (!ep.knowledge_base_ids?.length || (!ep.enabled && (!ep.tools?.length || !ep.name.trim()))) {
    MessagePlugin.warning(t('integrations.mcpserver.scopeRequired'))
    return
  }
  if (!ep.enabled && !confirmed) {
    reenable.value = { name: ep.name, action: () => toggleEnabled(ep, true) }
    return
  }
  try {
    await updateMcpEndpoint(ep.id, { enabled: !ep.enabled })
    MessagePlugin.success(ep.enabled ? t('integrations.mcpserver.disabledToast') : t('integrations.mcpserver.enabledToast'))
    await load()
  } catch (err: any) {
    MessagePlugin.error(err?.message || t('integrations.mcpserver.saveFailed'))
  }
}

function menuOptions(ep: McpEndpoint) {
  return [
    { content: t('integrations.mcpserver.menuConnect'), value: 'connect' },
    { content: ep.enabled ? t('integrations.mcpserver.menuDisable') : t('integrations.mcpserver.menuEnable'), value: 'toggle' },
    { content: t('integrations.mcpserver.menuRotate'), value: 'rotate' },
  ]
}

function handleMenuClick(option: { value?: string | number }, ep: McpEndpoint) {
  switch (option?.value) {
    case 'connect':
      openEdit(ep, 1)
      break
    case 'toggle':
      void toggleEnabled(ep)
      break
    case 'rotate':
      void rotateToken(ep)
      break
  }
}

const copyText = (text: string) => copyWithToast(text, 'integrations.mcpserver.copied')

onMounted(() => {
  void load()
})
</script>

<style scoped lang="less">
@import '../../components/css/channel-panel-list.less';

.mcp-server-panel {
  display: flex;
  flex-direction: column;
}

.mcp-role-alert {
  margin-bottom: 12px;
}

.action-mode-bar {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
  margin-bottom: 6px;
}

.action-grid {
  max-height: 180px;
  overflow: auto;
  margin-top: 8px;
  padding: 8px 10px;
  border: 1px solid var(--td-component-stroke);
  border-radius: var(--app-radius-md);
  background: var(--td-bg-color-secondarycontainer);
}

.preview-box {
  display: flex;
  gap: 20px;
  padding: 10px 12px;
  border: 1px solid var(--td-component-stroke);
  border-radius: var(--app-radius-md);
  background: var(--td-bg-color-secondarycontainer);
  font-size: var(--app-text-sm);
}

.preview-row {
  display: flex;
  align-items: center;
  gap: 8px;
}

.expiry-input {
  padding: 6px 9px;
  border: 1px solid var(--td-component-stroke);
  border-radius: var(--app-radius-md);
  background: var(--td-bg-color-container);
  color: inherit;
  font: inherit;
}

.form-item {
  margin-bottom: 0;
}

.form-label {
  display: block;
  margin-bottom: 6px;
  font-size: var(--app-text-md);
  font-weight: 500;
  color: var(--td-text-color-primary);
  line-height: 1.4;

  &--inline {
    margin-bottom: 0;
  }

  &.required::after {
    content: ' *';
    color: var(--td-error-color);
  }
}

.form-desc {
  margin: 4px 0 0;
  font-size: var(--app-text-sm);
  line-height: 1.45;
  color: var(--td-text-color-placeholder);

  &--block {
    margin: -2px 0 0;
    color: var(--td-text-color-secondary);
  }

  &--error {
    color: var(--td-error-color);
  }
}

.form-number {
  width: 100%;
  max-width: 200px;
}

.enable-row {
  display: flex;
  align-items: center;
  justify-content: space-between;
}

.tool-group-list {
  display: flex;
  flex-direction: column;
  gap: 12px;
}

.tool-group {
  border: 1px solid var(--td-component-stroke);
  border-radius: var(--app-radius-md);
  padding: 10px 12px;
}

.tool-group__header {
  display: flex;
  align-items: center;
  justify-content: space-between;
  margin-bottom: 6px;
}

.tool-group__name {
  font-size: var(--app-text-md);
  font-weight: 600;
  color: var(--td-text-color-primary);
}

.tool-group__items {
  display: flex;
  flex-direction: column;
  gap: 8px;
}

.tool-item {
  padding-left: 2px;

  .form-desc {
    margin-left: 24px;
  }

  &--danger .tool-item__label {
    color: var(--td-error-color);
  }
}

.tool-item__code {
  margin-left: 6px;
  font-size: var(--app-text-xs);
  color: var(--td-text-color-placeholder);
  background: var(--td-bg-color-secondarycontainer);
  padding: 1px 5px;
  border-radius: var(--app-radius-xs);
}

.code-toolbar {
  position: relative;
  margin: 6px 0 10px;
  border: 1px solid var(--td-component-stroke);
  border-radius: var(--app-radius-md);
  background: var(--td-bg-color-secondarycontainer);
}

.code-toolbar__code {
  margin: 0;
  padding: 10px 40px 10px 12px;
  font-family: var(--td-font-family-mono);
  font-size: var(--app-text-sm);
  line-height: 1.5;
  white-space: pre-wrap;
  word-break: break-all;
  color: var(--td-text-color-primary);
}

.code-toolbar__copy {
  position: absolute;
  top: 6px;
  right: 6px;
}

.connect-alert {
  margin-bottom: 8px;
}

.snippet-tabs {
  margin-top: 4px;

  :deep(.t-tabs__content) {
    padding-top: 8px;
  }
}

/* Step rail, aligned with the embed / IM channel drawers. */
.im-steps {
  display: flex;
  gap: 8px;
  margin-bottom: 16px;
  border-bottom: 1px solid var(--td-component-stroke);
  padding-bottom: 12px;
}

.im-step {
  display: flex;
  align-items: center;
  gap: 6px;
  flex: 1;
  min-width: 0;
  font-size: var(--app-text-sm);
  color: var(--td-text-color-placeholder);
  padding: 0;
  border: none;
  background: transparent;
  font-family: inherit;
  text-align: left;
  cursor: pointer;

  &:hover:not(:disabled) {
    color: var(--td-text-color-secondary);
  }

  &:disabled {
    cursor: default;
  }
}

.im-step-title {
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.im-step.active {
  color: var(--td-brand-color);
  font-weight: 500;
}

.im-step.done {
  color: var(--td-text-color-secondary);
  font-weight: 500;
}

.im-step-num {
  flex-shrink: 0;
  width: 20px;
  height: 20px;
  border-radius: 50%;
  display: flex;
  align-items: center;
  justify-content: center;
  font-size: var(--app-text-xs);
  font-weight: 600;
  border: 1px solid var(--td-component-stroke);
  color: var(--td-text-color-placeholder);
  background: transparent;
}

.im-step.active .im-step-num {
  background: var(--td-brand-color);
  color: var(--app-on-brand);
  border-color: var(--td-brand-color);
}

.im-step.done .im-step-num {
  background: var(--td-bg-color-secondarycontainer);
  color: var(--td-brand-color);
  border-color: var(--td-component-stroke);
}

.im-step-check {
  font-size: var(--app-text-sm);
}

.im-step-body {
  display: flex;
  flex-direction: column;
}
</style>
