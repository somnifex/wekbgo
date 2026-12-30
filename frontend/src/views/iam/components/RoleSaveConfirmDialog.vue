<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { previewRoleImpact, type RoleDetail, type RoleImpactPreview } from '@/api/iam'
import { actionKey, risk, summary, type GrantDiff, type Grants, type Scope } from '../rolePermissionMeta'

const props = defineProps<{
  mode: 'save' | 'impact' | 'enable' | 'disable' | 'delete'
  role: RoleDetail | null
  name: string
  grants: Grants
  diff: GrantDiff
  saving: boolean
}>()
const emit = defineEmits<{ confirm: []; close: [] }>()
const { t } = useI18n()
const impact = ref<RoleImpactPreview>()
const failed = ref(false)
const stats = computed(() => summary(props.grants))
const action = computed(() => {
  switch (props.mode) {
    case 'save': return props.role ? t('common.save') : t('iam.roles.create')
    case 'delete': return t('common.delete')
    case 'impact': return t('iam.roles.impact')
    default: return t('iam.roles.' + props.mode)
  }
})
const scopeName = (s: Scope) => [t('iam.roles.scopeTypes.' + (s.resource_type === 'knowledge_base' ? 'kb' : s.resource_type)), s.resource_id].join(' ').trim()
const rows = computed(() => (['added', 'removed'] as const).flatMap(direction => {
  const { allowed, delegable, scopes } = props.diff
  return [
    { direction, label: t('iam.roles.colAllowed'), items: allowed[direction].map(a => t(actionKey(a), a)) },
    { direction, label: t('iam.roles.colDelegable'), items: delegable[direction].map(a => t(actionKey(a), a)) },
    { direction, label: t('iam.roles.sectionScopes'), items: scopes[direction].map(scopeName) },
  ].filter(r => r.items.length)
}))
const riskyItems = computed(() => props.grants.permissions.filter(p => risk(p.action)))
async function load() {
  if (!props.role) return
  failed.value = false
  try {
    impact.value = (await previewRoleImpact(props.role.id)).data
    failed.value = !impact.value
  } catch { failed.value = true }
}
// TDesign 在 visible 切换时注册 Esc 并锁定背景滚动。
const dialogVisible = ref(false)
onMounted(() => {
  dialogVisible.value = true
  void load()
})
</script>

<template>
  <t-dialog :visible="dialogVisible" attach="body" :z-index="3200" width="min(560px, 94vw)" :header="action + ' · ' + name"
    :footer="mode !== 'impact'" :confirm-btn="{ content: action, disabled: !!role && !impact, loading: saving, theme: mode === 'delete' || mode === 'disable' ? 'danger' : 'primary' }"
    :cancel-btn="t('common.cancel')" @close="emit('close')" @confirm="emit('confirm')">
    <div class="review">
      <template v-if="mode === 'save'">
        <t-alert v-if="stats.risky || stats.sensitive" :theme="stats.risky ? 'error' : 'warning'"
          :message="t('iam.roles.riskCount', stats) + (stats.global ? ' · ' + t('iam.roles.scopeTypes.all') : '')" />
        <div v-if="role && diff.kind">{{ t('iam.roles.kindLabel') }} · {{ t('iam.roles.kinds.' + role.kind) }} → {{ t('iam.roles.kinds.' + grants.kind) }}</div>
        <template v-if="role">
          <div v-for="row in rows" :key="row.direction + row.label">
            <strong :class="row.direction">{{ t('iam.roles.' + row.direction) }} · {{ row.label }} ({{ row.items.length }})</strong>
            <div>{{ row.items.join(' / ') }}</div>
          </div>
        </template>
        <template v-else>
          <div>{{ t('iam.roles.allowedCount', { n: stats.allowed }) }} · {{ t('iam.roles.delegateCount', { n: stats.delegable }) }}</div>
          <div v-for="p in riskyItems" :key="p.action" class="line">
            <span><t-tag :theme="risk(p.action) === 'high' ? 'danger' : 'warning'" size="small">{{ t('iam.roles.' + risk(p.action)) }}</t-tag> {{ t(actionKey(p.action), p.action) }}</span>
            <span>{{ [p.allowed && t('iam.roles.colAllowed'), p.delegable && t('iam.roles.colDelegable')].filter(Boolean).join(' / ') }}</span>
          </div>
        </template>
      </template>
      <p v-if="mode === 'delete'">{{ t('iam.roles.deleteConfirm', { name }) }}</p>
      <template v-if="role">
        <strong>{{ t('iam.roles.impactTitle', { name }) }}</strong>
        <div v-if="failed" role="alert">{{ t('iam.roles.loadFailed') }} <t-button variant="text" @click="load">{{ t('common.refresh') }}</t-button></div>
        <dl v-else-if="impact">
          <div class="line"><dt>{{ t('iam.roles.impactUsers') }}</dt><dd>{{ impact.affected_users }}</dd></div>
          <div class="line"><dt>{{ t('iam.roles.impactServiceAccounts') }}</dt><dd>{{ impact.affected_service_accounts }}</dd></div>
          <div class="line"><dt>{{ t('iam.roles.impactApiKeys') }}</dt><dd>{{ impact.affected_api_keys }}</dd></div>
          <div class="line"><dt>{{ t('iam.roles.impactMcpEndpoints') }}</dt><dd>{{ impact.affected_mcp_endpoints }}</dd></div>
          <div class="line"><dt>{{ t('iam.roles.impactKnowledgeBases') }}</dt><dd>{{ impact.affected_knowledge_bases }}</dd></div>
        </dl>
        <t-loading v-else size="small" />
      </template>
    </div>
  </t-dialog>
</template>

<style scoped>
.review { max-height: 60vh; overflow: auto; overflow-wrap: anywhere; display: grid; gap: 10px; }
dl, dd { margin: 0; }
.line { display: flex; gap: 8px; justify-content: space-between; border-bottom: 1px solid var(--td-component-stroke); padding: 5px 0; }
.added { color: var(--td-brand-color); }
.removed { color: var(--td-error-color); }
</style>
