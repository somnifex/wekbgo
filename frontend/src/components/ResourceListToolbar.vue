<template>
  <div class="resource-toolbar" :class="{ 'resource-toolbar-compact': hideScopes }">
    <div v-if="!hideScopes" class="scope-filters">
      <t-radio-group variant="default-filled" :value="modelValue" :aria-label="$t('resourceFilter.all')"
        @change="(value: unknown) => $emit('update:modelValue', String(value))">
        <t-radio-button v-for="item in scopes" :key="item.value" :value="item.value">
          {{ item.label }}
          <span v-if="item.count !== undefined" class="scope-count">{{ item.count }}</span>
        </t-radio-button>
      </t-radio-group>
    </div>
    <t-input :model-value="query" class="search-input" :placeholder="$t('menu.search')"
      :aria-label="$t('menu.search')" clearable @update:model-value="(value: unknown) => $emit('update:query', String(value ?? ''))">
      <template #prefix-icon><AppIcon name="search" size="16px" /></template>
    </t-input>
  </div>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'

const props = withDefaults(defineProps<{
  modelValue: string
  query: string
  hideScopes?: boolean
  countAll?: number
  countDirect?: number
  countMine?: number
  countFavorites?: number
  countRecents?: number
}>(), { hideScopes: false })
defineEmits<{
  'update:modelValue': [value: string]
  'update:query': [value: string]
}>()
const { t } = useI18n()
const scopes = computed(() => [
  { value: 'all', label: t('resourceFilter.all'), count: props.countAll },
  { value: 'direct', label: t('resourceFilter.direct'), count: props.countDirect },
  { value: 'favorites', label: t('resourceFilter.favorites'), count: props.countFavorites },
  { value: 'recents', label: t('resourceFilter.recents'), count: props.countRecents },
  { value: 'mine', label: t('resourceFilter.mine'), count: props.countMine },
])
</script>

<style scoped lang="less">
.resource-toolbar {
  flex-shrink: 0;
  display: flex;
  align-items: center;
  justify-content: space-between;
  flex-wrap: wrap;
  gap: var(--app-space-3);
  padding-bottom: var(--app-space-3);
  border-bottom: 1px solid var(--td-component-stroke);
}
.scope-filters { min-width: 0; max-width: 100%; overflow-x: auto; }
.scope-count { margin-left: 5px; font-size: var(--app-text-xs); font-variant-numeric: tabular-nums; }
.search-input { width: 260px; max-width: 100%; margin-left: auto; }
.resource-toolbar-compact {
  max-width: 100%;
  padding-bottom: 0;
  border-bottom: 0;
}
@media (max-width: 720px) {
  .search-input { width: 100%; }
}
</style>
