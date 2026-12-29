<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import type { GraphSource } from './graphSource'

defineProps<{ source: GraphSource }>()
const emit = defineEmits<{ change: [source: GraphSource] }>()
const { t } = useI18n()
const options = ['wiki', 'entity'] as const
</script>

<template>
  <div class="graph-switch" role="group" :aria-label="t('knowledgeEditor.wikiBrowser.tabGraph')">
    <button v-for="option in options" :key="option" type="button" :aria-pressed="source === option"
      :data-source="option" :title="t('knowledgeEditor.wikiBrowser.dual.' + option + 'Tip')"
      @click="source !== option && emit('change', option)">
      {{ t('knowledgeEditor.wikiBrowser.dual.' + option) }}
    </button>
  </div>
</template>

<style scoped>
.graph-switch {
  box-sizing: border-box;
  display: inline-flex;
  flex: none;
  align-self: flex-start;
  padding: 3px;
  height: 32px;
  background: var(--td-bg-color-secondarycontainer);
  border-radius: var(--app-radius-lg);
  box-shadow: var(--td-shadow-1);
}
button {
  min-width: 84px;
  padding: 0 10px;
  white-space: nowrap;
  font: var(--td-font-body-medium);
  cursor: pointer;
  border: 0;
  border-radius: var(--app-radius-md);
  background: transparent;
  color: var(--td-text-color-secondary);
  transition: background-color var(--app-motion-fast), color var(--app-motion-fast);
}
button:hover, button[aria-pressed=true] { color: var(--td-brand-color); }
button[aria-pressed=true] { background: var(--td-bg-color-container); box-shadow: 0 1px 3px #0002; font-weight: 500; }
button:focus-visible { outline: 2px solid var(--app-focus-border); }
</style>
