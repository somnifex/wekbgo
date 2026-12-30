<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { RefreshCw } from 'lucide-vue-next'
import { MessagePlugin } from 'tdesign-vue-next'
import { useI18n } from 'vue-i18n'
import SettingDrawer from '@/components/settings/SettingDrawer.vue'
import type { ModelConfig } from '@/api/model'
import { getPolicy, getUsage, updatePolicy, type ModelPolicy, type UsageReport } from '@/api/model/governance'

const visible = defineModel<boolean>('visible', { required: true })
const props = defineProps<{ models: ModelConfig[] }>()
const { t, locale } = useI18n()
const label = (key: string) => t('modelSettings.governance.' + key)
const tab = ref('overview')
const report = ref<UsageReport>()
const draft = ref<ModelPolicy>()
const dates = ref<string[]>([])
const loading = ref(false)
const saving = ref(false)
const conflict = ref(false)
const periods = ['daily', 'monthly'] as const
const charges = ['tokens', 'reserved_tokens', 'cost', 'reserved_cost', 'audio_seconds'] as const
const columns = ['calls', 'estimated_calls', 'unknown_calls', ...charges] as const
function formatUsage(value: number, key: string, currency: string) {
  if (!currency && (key === 'cost' || key === 'reserved_cost')) return '—'
  return value.toLocaleString(locale.value, { maximumFractionDigits: 9 })
}
function closeIfUnauthorized(error: unknown) {
  const response = error as { $httpStatus?: number, status?: number } | null
  const status = response?.$httpStatus ?? response?.status
  if (status !== 401 && status !== 403) return false
  report.value = undefined
  draft.value = undefined
  visible.value = false
  return true
}
const models = computed(() => props.models.flatMap(m => m.id ? [{
  id: m.id, name: m.display_name || m.name, type: m.type,
  disabled: m.status === 'disabled' || m.channel?.status === 'disabled',
}] : []))
const rows = computed(() => [...(report.value?.totals || []), ...(report.value?.models || [])]
  .map((row, index) => ({ ...row, index, total: index < (report.value?.totals.length || 0) })))
const metrics = computed(() => tab.value === 'overview' ? columns : charges)
const reportColumns = computed(() => [
  { colKey: 'model_name', title: label('model'), width: 160, fixed: 'left' as const },
  ...(tab.value === 'recent' ? [
    { colKey: 'started_at', title: label('time'), width: 200 },
    { colKey: 'status', title: label('status'), width: 120 },
  ] : []),
  { colKey: 'currency', title: label('currency'), width: 100 },
  ...metrics.value.map(key => ({ colKey: key, title: label(key), minWidth: 125, align: 'right' as const })),
])

async function refresh() {
  loading.value = true
  try {
    if (tab.value === 'policy') {
      draft.value = await getPolicy()
      conflict.value = false
    } else {
      report.value = await getUsage(dates.value[0], dates.value[1])
      dates.value = [report.value.start, report.value.end]
    }
  } catch (error) {
    if (closeIfUnauthorized(error)) return
    if (report.value) dates.value = [report.value.start, report.value.end]
    MessagePlugin.error(label('loadFailed'))
  } finally {
    loading.value = false
  }
}

async function save() {
  if (!draft.value || saving.value || conflict.value) return
  saving.value = true
  try {
    draft.value = await updatePolicy(draft.value)
    MessagePlugin.success(t('common.saveSuccess'))
  } catch (error: any) {
    if (closeIfUnauthorized(error)) return
    conflict.value = error?.$httpStatus === 409 || error?.status === 409
    if (!conflict.value) MessagePlugin.error(t('common.saveFailed'))
  } finally {
    saving.value = false
  }
}
function switchTab() {
  if (tab.value === 'policy' && !draft.value) void refresh()
}
onMounted(refresh)
</script>

<template>
  <SettingDrawer v-model:visible="visible" :title="label('title')" width="880px"
    :hide-footer="tab !== 'policy'" :confirm-disabled="!draft || conflict || loading" :confirm-loading="saving" @confirm="save">
    <t-tabs v-model="tab" @change="switchTab">
      <t-tab-panel v-for="key in ['overview', 'recent', 'policy']" :key="key" :value="key" :label="label(key)" :disabled="loading || saving" />
    </t-tabs>
    <div class="controls">
      <t-date-range-picker v-if="tab !== 'policy'" v-model="dates" :disabled="loading" :clearable="false" @change="refresh" />
      <span v-if="tab !== 'policy'">UTC</span>
      <span v-else-if="conflict" role="alert">{{ label('conflict') }}</span>
      <t-tooltip :content="t('common.refresh')">
        <t-button variant="text" shape="square" :aria-label="t('common.refresh')" :loading="loading" :disabled="saving" @click="refresh">
          <template #icon><RefreshCw :size="16" /></template>
        </t-button>
      </t-tooltip>
    </div>
    <template v-if="tab === 'policy'">
      <fieldset v-if="draft" :disabled="loading || saving">
        <div class="limits">
          <strong>{{ label('limit') }}</strong>
          <strong v-for="p in periods" :key="p">{{ label(p) }}</strong>
          <template v-for="key in (['calls', 'tokens'] as const)" :key="key">
            <span>{{ label(key) }}</span>
            <t-input-number v-for="p in periods" :key="p" v-model="draft[`${p}_${key}`]" :aria-label="label(p) + ' ' + label(key)"
              theme="normal" :min="0" :decimal-places="0" :max="Number.MAX_SAFE_INTEGER" />
          </template>
          <template v-for="currency in ['CNY', 'USD']" :key="currency">
            <span>{{ label('cost') }} ({{ currency }})</span>
            <t-input-number v-for="p in periods" :key="p" v-model="draft[`${p}_cost`][currency]" :aria-label="label(p) + ' ' + currency"
              theme="normal" :min="0" :max="1e9" placeholder="0" />
          </template>
        </div>
        <h4>{{ label('fallbacks') }}</h4>
        <div class="fallbacks">
          <label>{{ label('threshold') }}<t-input-number v-model="draft.failure_threshold" theme="normal" :min="1" :max="1000" :decimal-places="0" /></label>
          <label>{{ label('cooldown') }}<t-input-number v-model="draft.cooldown_seconds" theme="normal" :min="1" :max="86400" :decimal-places="0" /></label>
        </div>
        <div v-for="m in models" :key="m.id" class="primary">
          <span>{{ m.name }}</span>
          <t-select v-model="draft.fallbacks[m.id]" multiple clearable filterable :max="5" :aria-label="m.name" :placeholder="label('fallbacks')">
            <t-option v-for="choice in models.filter(c => c.id !== m.id && c.type === m.type)" :key="choice.id"
              :value="choice.id" :label="choice.name" :disabled="choice.disabled" />
          </t-select>
        </div>
      </fieldset>
    </template>
    <div v-else-if="report" class="report">
      <t-table v-if="tab === 'overview' ? rows.length : report.recent.length" hover
        :data="tab === 'overview' ? rows : report.recent" :row-key="tab === 'overview' ? 'index' : 'id'"
        :columns="reportColumns">
        <template #model_name="{ row }">
          <strong v-if="row.total">{{ label('total') }}</strong>
          <span v-else>{{ row.model_name || '—' }}</span>
        </template>
        <template #started_at="{ row }">{{ new Date(row.started_at).toLocaleString(locale, { timeZone: 'UTC' }) }}</template>
        <template #status="{ row }">{{ label(row.status) }}</template>
        <template #currency="{ row }">{{ row.currency || '—' }}</template>
        <template v-for="metric in metrics" :key="metric" #[metric]="{ row }">
          {{ formatUsage(row[metric], metric, row.currency) }}
        </template>
      </t-table>
      <t-empty v-else :title="t('common.noData')" />
    </div>
  </SettingDrawer>
</template>

<style scoped lang="less">
.controls { display: flex; gap: 10px; align-items: center; margin: 16px 0; color: var(--td-text-color-secondary); }
.controls > :last-child { margin-left: auto; }
[role='alert'] { color: var(--td-warning-color); }
.report { overflow: auto; max-width: 100%; font-variant-numeric: tabular-nums; }
fieldset { padding: 0; margin: 0; border: 0; min-width: 0; }
.limits, .fallbacks, .primary { display: grid; align-items: center; gap: 12px; overflow-wrap: anywhere; }
.limits { grid-template-columns: 1fr repeat(2, minmax(0, 1fr)); }
.fallbacks { grid-template-columns: repeat(auto-fit, minmax(140px, 1fr)); margin-bottom: 18px; }
.primary { grid-template-columns: minmax(0, 1fr) minmax(0, 2fr); margin-block: 10px; }
fieldset :deep(.t-input-number) { display: flex; width: 100%; min-width: 0; }
h4 { margin: 24px 0 16px; padding-top: 16px; border-top: 1px solid var(--td-component-stroke); }
</style>
