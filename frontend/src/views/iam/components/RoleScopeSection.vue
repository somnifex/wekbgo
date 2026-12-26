<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { ExternalLink, Plus, Trash2 } from 'lucide-vue-next'
import type { RoleKind } from '@/api/iam'
import { allScope, type Scope } from '../rolePermissionMeta'

defineProps<{ kind: RoleKind; canAll: boolean; submitted: boolean }>()
const scopes = defineModel<Scope[]>({ required: true })
const { t } = useI18n()
const mode = computed(() => !scopes.value.length ? 'none' : scopes.value.some(s => s.resource_type === 'all') ? 'all' : 'specific')
const options = computed(() => ['knowledge_base', 'role', 'user'].map(value => ({
  value, label: t('iam.roles.scopeTypes.' + (value === 'knowledge_base' ? 'kb' : value)),
})))
const blank = (): Scope => ({ resource_type: 'knowledge_base', resource_id: '' })
function choose(key: string) {
  if (key === mode.value) return
  scopes.value = key === 'none' ? [] : key === 'all' ? [allScope()] : [blank()]
}
</script>

<template>
  <section class="setting-drawer__section">
    <div v-if="kind === 'business'" class="scope-help">
      <span>{{ t('iam.roles.businessHelp') }}</span>
      <a :href="($router.resolve('/platform/knowledge-bases')).href" target="_blank" rel="noopener">
        {{ t('iam.roles.openKb') }} <ExternalLink :size="14" />
      </a>
    </div>
    <template v-else>
      <h4 class="setting-drawer__section-title">{{ t('iam.roles.sectionScopes') }}</h4>
      <div class="choices" role="radiogroup" :aria-label="t('iam.roles.sectionScopes')">
        <label v-for="item in ['none', 'specific', 'all']" :key="item">
          <input type="radio" name="role-scope" :checked="mode === item" :disabled="item === 'all' && !canAll" @change="choose(item)" />
          {{ item === 'all' ? t('iam.roles.scopeTypes.all') : t('iam.roles.' + item) }}
          <t-tag v-if="item === 'all'" theme="danger" size="small">{{ t('iam.roles.high') }}</t-tag>
        </label>
      </div>
      <span v-if="mode === 'none'" class="hint">{{ t('iam.roles.noneHelp') }}</span>
      <template v-if="mode === 'specific'">
        <div v-for="(scope, i) in scopes" :key="i" class="scope-row">
          <t-select v-model="scope.resource_type" :options="options" :popup-props="{ zIndex: 3100 }" />
          <t-input v-model="scope.resource_id" :placeholder="t('iam.roles.scopeIdPlaceholder')"
            :status="submitted && !scope.resource_id.trim() ? 'error' : 'default'" />
          <t-button variant="text" shape="square" :title="t('common.delete')" :aria-label="t('common.delete')" @click="scopes.splice(i, 1)">
            <Trash2 :size="15" />
          </t-button>
        </div>
        <span v-if="submitted && scopes.some(s => !s.resource_id.trim())" role="alert">{{ t('iam.roles.scopeRequired') }}</span>
        <t-button class="add" variant="outline" size="small" @click="scopes.push(blank())"><template #icon><Plus :size="14" /></template>{{ t('iam.roles.addScope') }}</t-button>
      </template>
    </template>
  </section>
</template>

<style scoped>
.choices, label, .scope-help, a { display: flex; align-items: center; flex-wrap: wrap; gap: 6px; }
.choices { gap: 16px; }
input { accent-color: var(--td-brand-color); width: 16px; height: 16px; }
.scope-row { display: grid; grid-template-columns: minmax(90px, 22%) minmax(0, 1fr) 32px; gap: 8px; }
.scope-help { justify-content: space-between; padding: 12px; background: var(--td-bg-color-secondarycontainer); border-radius: 6px; }
.scope-help span { flex: 1 1 230px; }
.scope-help, .hint { color: var(--td-text-color-secondary); font-size: 13px; line-height: 1.6; }
a { color: var(--td-brand-color); }
.add { align-self: flex-start; }
[role=alert] { color: var(--td-error-color); }
</style>
