<template>
  <div class="iam-audit-log">
    <header class="section-header audit-header">
      <div>
        <h2>{{ t('iam.audit.title') }}</h2>
      </div>
      <t-button size="small" variant="outline" :loading="loading" @click="loadLogs(true)">
        <template #icon><RefreshCw :size="14" /></template>
        {{ t('common.refresh') }}
      </t-button>
    </header>

    <t-alert v-if="error" theme="error" :message="error" class="mb-12" />
    <t-empty v-else-if="!loading && entries.length === 0" :description="t('iam.audit.empty')" />

    <div v-else class="audit-table-wrap">
      <t-table
        row-key="id"
        :data="entries"
        :columns="columns"
        :loading="loading && entries.length === 0"
        size="small"
        hover
        @row-click="openDetail"
      >
        <template #created_at="{ row }">
          <span class="mono">{{ formatTime(row.created_at) }}</span>
        </template>
        <template #actor="{ row }">
          <span>{{ row.actor_user_id ? row.actor_user_id.slice(0, 8) : t('iam.audit.systemActor') }}</span>
          <span v-if="row.actor_role" class="actor-role">{{ objectLabel(row.actor_role) }}</span>
        </template>
        <template #action="{ row }">
          <span class="audit-action">{{ actionLabel(row.action) }}</span>
        </template>
        <template #target="{ row }">
          <span class="audit-target" :title="formatTarget(row)">{{ formatTarget(row, true) }}</span>
        </template>
        <template #outcome="{ row }">
          <t-tag size="small" variant="light" :theme="auditOutcomeTheme(row.outcome)">
            {{ outcomeLabel(row.outcome) }}
          </t-tag>
        </template>
      </t-table>

      <div v-if="hasMore" class="load-more">
        <t-button size="small" variant="outline" :loading="loading" @click="loadLogs(false)">
          {{ t('iam.audit.loadMore') }}
        </t-button>
      </div>
    </div>

    <SettingDrawer
      v-model:visible="detailVisible"
      :title="selectedEntry ? actionLabel(selectedEntry.action) : t('iam.audit.detailTitle')"
      :description="selectedEntry ? formatTime(selectedEntry.created_at) : ''"
      width="600px"
      storage-key="setting-drawer:iam-audit-detail"
      hide-footer
    >
      <template v-if="selectedEntry">
        <section class="setting-drawer__section">
          <h4 class="setting-drawer__section-title">{{ t('iam.audit.detailSummary') }}</h4>
          <dl class="detail-list">
            <div class="detail-row"><dt>{{ t('iam.audit.colTime') }}</dt><dd class="mono">{{ formatTime(selectedEntry.created_at) }}</dd></div>
            <div class="detail-row"><dt>{{ t('iam.audit.colActor') }}</dt><dd class="mono">{{ selectedEntry.actor_user_id || t('iam.audit.systemActor') }}</dd></div>
            <div class="detail-row"><dt>{{ t('iam.audit.colAction') }}</dt><dd class="mono">{{ actionLabel(selectedEntry.action) }}</dd></div>
            <div class="detail-row"><dt>{{ t('iam.audit.colTarget') }}</dt><dd class="mono">{{ formatTarget(selectedEntry) }}</dd></div>
            <div class="detail-row"><dt>{{ t('iam.audit.colOutcome') }}</dt><dd>{{ outcomeLabel(selectedEntry.outcome) }}</dd></div>
            <div v-if="selectedEntry.request_path" class="detail-row">
              <dt>{{ t('iam.audit.request') }}</dt>
              <dd class="mono">{{ selectedEntry.request_method }} {{ selectedEntry.request_path }}</dd>
            </div>
          </dl>
        </section>
        <section class="setting-drawer__section">
          <h4 class="setting-drawer__section-title">{{ t('system.globalSettings.audit.expanded.details') }}</h4>
          <pre class="detail-json mono">{{ formatJSON(selectedEntry.details) }}</pre>
        </section>
      </template>
    </SettingDrawer>
  </div>
</template>

<script setup lang="ts">
import { RefreshCw } from 'lucide-vue-next'
import { computed, onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import SettingDrawer from '@/components/settings/SettingDrawer.vue'
import { listIAMAuditLog, type AuditLog } from '@/api/iam'
import { auditActionLabel, auditObjectLabel, auditOutcomeLabel, auditOutcomeTheme } from '@/i18n/auditActionLabel'

const { t, tm, locale } = useI18n()
const actionLabel = (value: string) => auditActionLabel({ t, tm }, value)
const objectLabel = (value: string) => auditObjectLabel({ t, tm }, value)
const outcomeLabel = (value: string) => auditOutcomeLabel({ t, tm }, value)

const entries = ref<AuditLog[]>([])
const loading = ref(false)
const error = ref('')
const cursor = ref(0)
const hasMore = ref(false)
const detailVisible = ref(false)
const selectedEntry = ref<AuditLog | null>(null)

const columns = computed(() => [
  { colKey: 'created_at', title: t('iam.audit.colTime'), width: 110 },
  { colKey: 'actor', title: t('iam.audit.colActor'), width: 112 },
  { colKey: 'action', title: t('iam.audit.colAction'), width: 174 },
  { colKey: 'target', title: t('iam.audit.colTarget'), minWidth: 110 },
  { colKey: 'outcome', title: t('iam.audit.colOutcome'), width: 78 },
])

function formatTime(raw?: string): string {
  if (!raw) return '—'
  try {
    return new Date(raw).toLocaleString(locale.value || 'zh-CN')
  } catch {
    return raw
  }
}

function formatTarget(row: AuditLog, compact = false): string {
  const id = row.target_id || row.target_user_id
  const type = row.target_type || (row.target_user_id ? 'user' : '')
  return [type && objectLabel(type), compact ? id?.slice(0, 8) : id].filter(Boolean).join(' · ') || '—'
}

function formatJSON(val: unknown): string {
  if (val == null) return '{}'
  if (typeof val === 'string') return val
  try {
    return JSON.stringify(val, null, 2)
  } catch {
    return String(val)
  }
}

function openDetail(ctx: { row: AuditLog }) {
  selectedEntry.value = ctx.row
  detailVisible.value = true
}

async function loadLogs(reset: boolean) {
  if (loading.value) return
  loading.value = true
  error.value = ''
  try {
    const res = await listIAMAuditLog({
      after_id: reset ? undefined : cursor.value || undefined,
      limit: 50,
    })
    const rows = res?.data || []
    entries.value = reset ? rows : [...entries.value, ...rows]
    cursor.value = res?.next_cursor || 0
    hasMore.value = !!res?.next_cursor && rows.length === 50
  } catch (err: any) {
    error.value = err?.response?.data?.error || err?.message || t('iam.audit.loadFailed')
  } finally {
    loading.value = false
  }
}

onMounted(() => {
  void loadLogs(true)
})
</script>

<style scoped lang="less">
.iam-audit-log {
  display: flex;
  flex-direction: column;
  gap: 14px;
}
.audit-header {
  padding-inline-end: 40px;
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: 16px;
  h2 {
    margin: 0 0 4px;
    font-size: var(--app-text-3xl);
    font-weight: 600;
    color: var(--td-text-color-primary);
  }
}
.mb-12 { margin-bottom: 12px; }
.audit-table-wrap {
  border: 1px solid var(--td-component-stroke);
  border-radius: var(--app-radius-lg);
  overflow: hidden;
  background: var(--td-bg-color-container);
  :deep(.t-table tbody tr) { cursor: pointer; }
}
.audit-action { overflow-wrap: anywhere; }
.audit-target { display: block; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.actor-role {
  display: block;
  overflow-wrap: anywhere;
  color: var(--td-text-color-secondary);
  font-size: var(--app-text-sm);
}
.load-more {
  display: flex;
  justify-content: center;
  padding: 12px;
  border-top: 1px solid var(--td-component-stroke);
}
.mono { font-family: var(--td-font-family-mono); }
.detail-list {
  margin: 0;
  display: flex;
  flex-direction: column;
  gap: 8px;
}
.detail-row {
  display: grid;
  grid-template-columns: 96px minmax(0, 1fr);
  gap: 12px;
  dt { margin: 0; color: var(--td-text-color-secondary); font-size: var(--app-text-sm); }
  dd { margin: 0; color: var(--td-text-color-primary); word-break: break-all; }
}
.detail-json {
  margin: 0;
  padding: 12px;
  border-radius: var(--app-radius-md);
  border: 1px solid var(--td-component-stroke);
  background: var(--td-bg-color-secondarycontainer);
  white-space: pre-wrap;
  word-break: break-all;
  font-size: var(--app-text-sm);
}
</style>
