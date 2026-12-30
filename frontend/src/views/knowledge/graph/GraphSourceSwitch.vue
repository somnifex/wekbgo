<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import type { GraphSource } from './graphSource'

defineProps<{ source: GraphSource }>()
const emit = defineEmits<{ change: [source: GraphSource] }>()
const { t } = useI18n()
const options = ['wiki', 'entity'] as const
</script>

<template>
  <t-radio-group class="graph-switch" variant="default-filled" :value="source"
    :aria-label="t('knowledgeEditor.wikiBrowser.tabGraph')"
    @change="emit('change', $event as GraphSource)">
    <t-radio-button v-for="option in options" :key="option" :value="option"
      :data-source="option" :title="t('knowledgeEditor.wikiBrowser.dual.' + option + 'Tip')">
      {{ t('knowledgeEditor.wikiBrowser.dual.' + option) }}
    </t-radio-button>
  </t-radio-group>
</template>

<style scoped>
.graph-switch { flex: none; align-self: flex-start; }
</style>
