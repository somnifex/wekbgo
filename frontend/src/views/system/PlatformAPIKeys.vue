<template>
  <div class="platform-api-keys">
    <header class="section-header">
      <div class="section-header__top">
        <div class="section-header__titlewrap">
          <h2>{{ t('platformApiKeys.title') }}</h2>
          <t-popup placement="bottom-left" trigger="hover" show-arrow>
            <t-button variant="text" theme="default" shape="square" size="small" class="hint-trigger" :aria-label="t('platformApiKeys.title')">
              <AppIcon name="help-circle" size="16px" />
            </t-button>
            <template #content>
              <div class="security-hint" role="note">{{ t('platformApiKeys.securityNotice') }}</div>
            </template>
          </t-popup>
        </div>
        <t-button size="small" variant="outline" class="header-action" @click="openCreate">
          <template #icon><AppIcon name="add" /></template>
          {{ t('platformApiKeys.create') }}
        </t-button>
      </div>
      <p class="section-description">{{ t('platformApiKeys.description') }}</p>
    </header>

    <section class="keys-section">
      <div v-if="loading" class="keys-state">
        <t-loading size="small" />
        <span>{{ t('platformApiKeys.loading') }}</span>
      </div>
      <div v-else-if="keys.length === 0" class="keys-state keys-state--empty">
        <t-empty :title="t('platformApiKeys.empty')" />
        <t-button size="small" variant="outline" @click="openCreate">
          <template #icon><AppIcon name="add" /></template>
          {{ t('platformApiKeys.create') }}
        </t-button>
      </div>
      <t-table v-else class="api-key-table" row-key="id" :columns="columns" :data="keys" hover>
        <template #name="{ row: key }">
          <span class="api-key-name">{{ key.name }}</span>
        </template>
        <template #api_key="{ row: key }">
          <code class="api-key-fingerprint">{{ key.api_key }}</code>
        </template>
        <template #capability="{ row: key }">
          <div class="api-key-capability-inline">
            <span
              v-for="chip in visibleCapabilityChips(key)"
              :key="chip.id"
              class="api-key-capability-chip"
            >
              {{ chip.label }}
            </span>
            <t-popup
              v-if="hiddenCapabilityCount(key) > 0"
              trigger="click"
              placement="bottom-left"
              destroy-on-close
              overlay-class-name="platform-api-key-capability-popup-overlay"
            >
              <t-button variant="text" theme="primary" size="small"
                :aria-label="t('platformApiKeys.viewAllCapabilities')"
              >
                {{ t('platformApiKeys.capabilityMore', { count: hiddenCapabilityCount(key) }) }}
              </t-button>
              <template #content>
                <div class="api-key-capability-popup">
                  <div class="api-key-capability-popup__title">{{ t('platformApiKeys.capability') }}</div>
                  <div
                    v-for="group in capabilityGroupsForKey(key)"
                    :key="group.key"
                    class="api-key-capability-block"
                  >
                    <div class="api-key-capability-block__title">{{ group.label }}</div>
                    <div class="api-key-capability-block__chips">
                      <span
                        v-for="label in group.labels"
                        :key="label"
                        class="api-key-capability-chip"
                      >
                        {{ label }}
                      </span>
                    </div>
                  </div>
                </div>
              </template>
            </t-popup>
          </div>
        </template>
        <template #last_used_at="{ row: key }">
          <span class="api-key-meta">{{ formatDate(key.last_used_at) }}</span>
        </template>
        <template #created_at="{ row: key }">
          <time class="api-key-date" :datetime="key.created_at">{{ formatDate(key.created_at) }}</time>
        </template>
        <template #actions="{ row: key }">
          <div class="api-key-table__actions">
            <t-popconfirm
              :content="t('platformApiKeys.deleteConfirm', { name: key.name })"
              :confirm-btn="{ content: t('common.delete'), theme: 'danger' }"
              :cancel-btn="{ content: t('common.cancel') }"
              placement="bottom-right"
              @confirm="deleteKey(key)"
            >
              <t-button
                shape="square"
                variant="text"
                theme="danger"
                :aria-label="t('common.delete')" :title="t('common.delete')"
                @click.stop
              >
                <AppIcon name="delete" />
              </t-button>
            </t-popconfirm>
          </div>
        </template>
      </t-table>
    </section>

    <SettingDrawer
      :visible="drawerVisible"
      class="api-key-create-drawer"
      :title="t('platformApiKeys.create')"
      :description="t('platformApiKeys.createDescription')"
      icon="secured"
      width="560px"
      :min-width="480"
      :max-width="920"
      storage-key="setting-drawer:width:platform-api-key-create"
      :close-on-overlay-click="false"
      :confirm-text="t('platformApiKeys.create')"
      :confirm-loading="creating"
      @update:visible="drawerVisible = $event"
      @confirm="createKey"
    >
      <div class="api-key-dialog">
        <div class="api-key-dialog-row">
          <div class="api-key-dialog-row__label">
            <label>{{ t('platformApiKeys.name') }}</label>
          </div>
          <t-input v-model="form.name" :placeholder="t('platformApiKeys.namePlaceholder')" />
        </div>

        <div class="api-key-dialog-row">
          <div class="api-key-dialog-row__label">
            <label>{{ t('platformApiKeys.capability') }}</label>
          </div>
          <p class="scope-hint">{{ t('platformApiKeys.capabilityHint') }}</p>
          <div class="api-key-capability-list">
            <div
              v-for="group in PLATFORM_API_KEY_CAPABILITY_GROUPS"
              :key="group.key"
              class="api-key-capability-group"
            >
              <div class="api-key-capability-group__header">
                <span>{{ t(group.labelKey) }}</span>
                <t-button
                  size="small"
                  variant="text"
                  @click="toggleGroup(group.capabilities.map(item => item.value))"
                >
                  {{
                    groupSelected(group.capabilities.map(item => item.value))
                      ? t('integrations.api.apiKeyCapabilityClearGroup')
                      : t('integrations.api.apiKeyCapabilitySelectGroup')
                  }}
                </t-button>
              </div>
              <div class="api-key-capability-group__items">
                <div
                  v-for="item in group.capabilities"
                  :key="item.value"
                  class="api-key-capability-item"
                >
                  <t-checkbox v-model="selected[item.value]">{{ t(item.labelKey) }}</t-checkbox>
                  <p class="scope-hint">{{ t(item.hintKey) }}</p>
                </div>
              </div>
            </div>
          </div>
        </div>
      </div>
    </SettingDrawer>

    <t-dialog
      v-model:visible="tokenVisible"
      :header="t('platformApiKeys.createdTitle')"
      :confirm-btn="{ content: t('platformApiKeys.copy'), theme: 'primary' }"
      :cancel-btn="null"
      :close-on-overlay-click="false"
      @confirm="copyToken"
    >
      <p>{{ t('platformApiKeys.createdDescription') }}</p>
      <t-textarea :value="createdToken" readonly autosize />
    </t-dialog>
  </div>
</template>

<script setup lang="ts">
import { computed, onMounted, reactive, ref } from 'vue'
import { MessagePlugin } from 'tdesign-vue-next'
import { useI18n } from 'vue-i18n'
import { copyWithToast } from '@/utils/clipboard'
import SettingDrawer from '@/components/settings/SettingDrawer.vue'
import type { APIKey, APIKeyCapability } from '@/api/keys'
import { createPlatformAPIKey, deletePlatformAPIKey, listPlatformAPIKeys } from '@/api/system'
import {
  PLATFORM_API_KEY_CAPABILITY_GROUPS,
  SYSTEM_API_KEY_CAPABILITIES,
} from '@/config/apiKeyCapabilities'

const { t } = useI18n()
const allCapabilities = SYSTEM_API_KEY_CAPABILITIES
const keys = ref<APIKey[]>([])
const columns = computed(() => [
  { colKey: 'name', title: t('platformApiKeys.name'), minWidth: 120 },
  { colKey: 'api_key', title: t('platformApiKeys.key'), minWidth: 150 },
  { colKey: 'capability', title: t('platformApiKeys.capability'), minWidth: 180 },
  { colKey: 'last_used_at', title: t('platformApiKeys.lastUsed'), width: 140 },
  { colKey: 'created_at', title: t('platformApiKeys.createdAt'), width: 140 },
  { colKey: 'actions', title: t('platformApiKeys.actions'), width: 85, align: 'right' as const },
])
const loading = ref(false)
const creating = ref(false)
const drawerVisible = ref(false)
const tokenVisible = ref(false)
const createdToken = ref('')
const form = reactive({ name: '' })
const selected = reactive<Record<APIKeyCapability, boolean>>(
  allCapabilities.reduce((result, capability) => {
    result[capability] = false
    return result
  }, {} as Record<APIKeyCapability, boolean>),
)

const VISIBLE_CAPABILITY_CHIP_COUNT = 4

type CapabilityChipView = {
  id: APIKeyCapability
  label: string
}

function capabilityChipsForKey(key: APIKey): CapabilityChipView[] {
  const chips: CapabilityChipView[] = []
  for (const group of PLATFORM_API_KEY_CAPABILITY_GROUPS) {
    for (const item of group.capabilities) {
      if (key.capabilities?.includes(item.value)) {
        chips.push({ id: item.value, label: t(item.labelKey) })
      }
    }
  }
  return chips
}

function visibleCapabilityChips(key: APIKey) {
  return capabilityChipsForKey(key).slice(0, VISIBLE_CAPABILITY_CHIP_COUNT)
}

function hiddenCapabilityCount(key: APIKey) {
  const total = capabilityChipsForKey(key).length
  return Math.max(0, total - VISIBLE_CAPABILITY_CHIP_COUNT)
}

function capabilityGroupsForKey(key: APIKey) {
  return PLATFORM_API_KEY_CAPABILITY_GROUPS
    .map(group => {
      const labels = group.capabilities
        .filter(item => key.capabilities?.includes(item.value))
        .map(item => t(item.labelKey))
      if (labels.length === 0) return null
      return { key: group.key, label: t(group.labelKey), labels }
    })
    .filter((group): group is { key: string; label: string; labels: string[] } => group !== null)
}

function formatDate(value?: string) {
  if (!value) return t('platformApiKeys.never')
  const date = new Date(value)
  const pad = (part: number) => String(part).padStart(2, '0')
  return `${date.getFullYear()}-${pad(date.getMonth() + 1)}-${pad(date.getDate())} ${pad(date.getHours())}:${pad(date.getMinutes())}`
}

function resetForm() {
  form.name = ''
  allCapabilities.forEach(capability => { selected[capability] = false })
}

function openCreate() {
  resetForm()
  drawerVisible.value = true
}

function groupSelected(capabilities: APIKeyCapability[]) {
  return capabilities.every(capability => selected[capability])
}

function toggleGroup(capabilities: APIKeyCapability[]) {
  const next = !groupSelected(capabilities)
  capabilities.forEach(capability => { selected[capability] = next })
}

async function reload() {
  loading.value = true
  try {
    const response = await listPlatformAPIKeys()
    keys.value = response.data ?? []
  } catch (error: any) {
    MessagePlugin.error(error?.message || t('platformApiKeys.loadFailed'))
  } finally {
    loading.value = false
  }
}

async function createKey() {
  const capabilities = allCapabilities.filter(capability => selected[capability])
  if (!form.name.trim()) {
    MessagePlugin.warning(t('platformApiKeys.nameRequired'))
    return
  }
  if (capabilities.length === 0) {
    MessagePlugin.warning(t('platformApiKeys.capabilityRequired'))
    return
  }
  creating.value = true
  try {
    const response = await createPlatformAPIKey({ name: form.name.trim(), capabilities })
    createdToken.value = response.data?.token ?? ''
    drawerVisible.value = false
    tokenVisible.value = true
    await reload()
  } catch (error: any) {
    MessagePlugin.error(error?.message || t('platformApiKeys.createFailed'))
  } finally {
    creating.value = false
  }
}

async function deleteKey(key: APIKey) {
  try {
    await deletePlatformAPIKey(key.id)
    MessagePlugin.success(t('platformApiKeys.deleteSuccess'))
    await reload()
  } catch (error: any) {
    MessagePlugin.error(error?.message || t('platformApiKeys.deleteFailed'))
  }
}

async function copyToken() {
  const ok = await copyWithToast(createdToken.value, 'platformApiKeys.copySuccess')
  if (ok) tokenVisible.value = false
}

onMounted(reload)
</script>

<style lang="less" scoped>
@import (reference) '@/components/css/settings-section.less';
@import (reference) '@/components/css/settings-table.less';

.platform-api-keys {
  .settings-list-page();
}

.section-header {
  .settings-section-header();
  flex-shrink: 0;
  margin-bottom: 12px;
  padding-right: 32px;
}

.section-header__top {
  flex-wrap: wrap;
  margin-bottom: 8px;
}

.section-header__titlewrap {
  display: flex;
  align-items: center;
  gap: 6px;

  h2 { margin: 0; }
}

.security-hint {
  max-width: min(320px, calc(100vw - 64px));
  padding: 4px;
  color: var(--td-text-color-secondary);
  font-size: var(--app-text-sm);
  line-height: 20px;
}

.header-action.t-button {
  .settings-list-action();
}

.keys-section {
  .settings-data-table();
  min-height: 0;
  overflow: auto;
  margin: 4px 0 32px;
}

.keys-state {
  display: flex;
  align-items: center;
  justify-content: center;
  gap: 8px;
  min-height: 120px;
  color: var(--td-text-color-secondary);
  font-size: var(--app-text-md);
}

.keys-state--empty {
  flex-direction: column;
  gap: 12px;
}

.api-key-capability-inline {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 5px;
}

.api-key-capability-popup {
  width: 320px;
  max-width: min(360px, 88vw);
  max-height: 360px;
  overflow: auto;
  padding: 12px 14px;
}

.api-key-capability-popup__title {
  margin-bottom: 10px;
  color: var(--td-text-color-primary);
  font-size: var(--app-text-md);
  font-weight: 600;
  line-height: 1.4;
}

.api-key-table__actions {
  display: flex;
  align-items: center;
  justify-content: flex-end;
}

.api-key-capability-block + .api-key-capability-block {
  margin-top: 10px;
  padding-top: 10px;
  border-top: 1px dashed var(--td-component-stroke);
}

.api-key-capability-block__title {
  margin-bottom: 6px;
  color: var(--td-text-color-primary);
  font-size: var(--app-text-sm);
  font-weight: 600;
  line-height: 1.4;
}

.api-key-capability-block__chips {
  display: flex;
  flex-wrap: wrap;
  gap: 5px;
}

.api-key-capability-chip {
  display: inline-flex;
  align-items: center;
  height: 22px;
  padding: 0 8px;
  border-radius: var(--app-radius-sm);
  background: color-mix(in srgb, var(--td-success-color) 10%, var(--td-bg-color-container));
  color: var(--td-success-color);
  font-size: var(--app-text-sm);
  font-weight: 500;
  line-height: 20px;
  white-space: nowrap;
}

.api-key-name {
  display: block;
  min-width: 0;
  color: var(--td-text-color-primary);
  font-size: var(--app-text-md);
  font-weight: 600;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.api-key-fingerprint {
  display: inline-block;
  max-width: 100%;
  color: var(--td-text-color-secondary);
  font-family: var(--app-font-family-mono);
  font-size: var(--app-text-sm);
  line-height: 1.5;
  overflow: hidden;
  text-overflow: ellipsis;
  vertical-align: top;
  white-space: nowrap;
}

.api-key-meta {
  display: block;
  min-width: 0;
  font-size: var(--app-text-sm);
  line-height: 1.4;
  white-space: nowrap;
}

.api-key-date {
  display: block;
  font-family: var(--app-font-family-mono);
  font-size: var(--app-text-sm);
  line-height: 1.4;
  white-space: nowrap;
  color: var(--td-text-color-secondary);
}

.api-key-dialog {
  display: flex;
  flex-direction: column;
  gap: 0;
  padding: 0;
  border-bottom: 1px solid var(--td-component-stroke);
}

.api-key-dialog-row {
  display: flex;
  flex-direction: column;
  gap: 8px;
  padding: 14px 0 16px;
  border-bottom: 1px solid var(--td-component-stroke);
}

.api-key-dialog-row:first-child {
  padding-top: 0;
}

.api-key-dialog-row:last-child {
  border-bottom: none;
}

.api-key-dialog-row__label label {
  display: flex;
  align-items: center;
  gap: 8px;
  color: var(--td-text-color-primary);
  font-size: var(--app-text-base);
  font-weight: 600;
  line-height: 1.45;
}

.api-key-dialog-row__label label::before {
  content: '';
  flex-shrink: 0;
  width: 3px;
  height: 14px;
  border-radius: 2px;
  background: var(--td-brand-color);
}

.api-key-dialog-row :deep(.t-input) {
  border-radius: var(--app-radius-xs);
  background-color: var(--td-bg-color-secondarycontainer);
  border-color: transparent;
  box-shadow: none !important;
}

.api-key-dialog-row :deep(.t-input:hover),
.api-key-dialog-row :deep(.t-input.t-is-focused) {
  border-color: var(--td-component-border);
  background-color: var(--td-bg-color-container);
}

.scope-hint {
  margin: 0;
  color: var(--td-text-color-placeholder);
  font-size: var(--app-text-sm);
  line-height: 18px;
}

.api-key-capability-list {
  display: flex;
  flex-direction: column;
  gap: 12px;
}

.api-key-capability-group {
  display: flex;
  flex-direction: column;
  gap: 8px;
  padding: 10px 0 2px;
}

.api-key-capability-group + .api-key-capability-group {
  border-top: 1px solid var(--td-component-stroke);
}

.api-key-capability-group__header {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  min-height: 24px;
  color: var(--td-text-color-primary);
  font-size: var(--app-text-md);
  font-weight: 600;
}

.api-key-capability-group__items {
  display: flex;
  flex-direction: column;
  gap: 10px;
}

.api-key-capability-item .scope-hint {
  margin: 2px 0 0 24px;
}
</style>
