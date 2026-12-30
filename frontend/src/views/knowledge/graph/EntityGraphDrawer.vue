<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import type { EntityGraph } from '@/api/graph'

const props = defineProps<{ id: string; data: EntityGraph; canOpen: boolean }>()
const emit = defineEmits<{ select: [id: string]; open: [id: string] }>()
const { t } = useI18n()
const tr = (key: string) => t('knowledgeEditor.wikiBrowser.dual.' + key)
const nodes = computed(() => new Map(props.data.entities.map(n => [n.id, n])))
const entity = computed(() => nodes.value.get(props.id))
const edge = computed(() => props.data.relationships.find(e => e.id === props.id))
const related = computed(() => props.data.relationships.filter(e => [e.id, e.source_id, e.target_id].includes(props.id)))
const sources = computed(() => props.data.source_chunks.filter(c => (entity.value ?? edge.value)?.source_chunk_ids.includes(c.id)))
</script>

<template>
  <t-drawer visible :header="entity?.name || edge?.type" size="min(420px, 100vw)" :show-overlay="false"
    :footer="false" class="entity-drawer" @close="emit('select', '')">
    <div class="details">
      <template v-if="entity?.attributes.length">
        <h4>{{ tr('attributes') }}</h4>
        <ul><li v-for="(attribute, i) in entity.attributes" :key="i">{{ attribute }}</li></ul>
      </template>
      <template v-if="related.length">
        <h4>{{ tr('relations') }}</h4>
        <div v-for="e in related" :key="e.id" class="triple">
          <t-button variant="text" @click="emit('select', e.source_id)">{{ nodes.get(e.source_id)?.name }}</t-button>
          <t-button variant="text" class="type" @click="emit('select', e.id)">{{ e.type }} →</t-button>
          <t-button variant="text" @click="emit('select', e.target_id)">{{ nodes.get(e.target_id)?.name }}</t-button>
        </div>
      </template>
      <h4>{{ tr('sources') }}</h4>
      <article v-for="chunk in sources" :key="chunk.id">
        <strong>{{ chunk.title || t('knowledgeBase.untitledDocument') }}</strong>
        <p>{{ chunk.content }}{{ chunk.content_truncated ? '…' : '' }}</p>
        <t-link v-if="canOpen" theme="primary" @click="emit('open', chunk.knowledge_id)">{{ tr('open') }}</t-link>
      </article>
    </div>
  </t-drawer>
</template>

<style scoped>
.details { overflow-wrap: anywhere; color: var(--td-text-color-primary); }
h4 { font-size: var(--app-text-base); margin: 22px 0 10px; }
h4:first-child { margin-top: 0; }
ul { padding-left: 18px; }
.triple { display: grid; grid-template-columns: 1fr 1fr 1fr; gap: 8px; padding: 8px 0; border-bottom: 1px solid var(--td-component-stroke); }
.triple .t-button { height: auto; min-width: 0; padding: 4px; white-space: normal; }
.triple :deep(.t-button__text) { white-space: normal; }
.type { color: var(--td-text-color-secondary); }
article { padding: 14px; border-radius: var(--app-radius-md); background: var(--td-bg-color-secondarycontainer); margin-bottom: 12px; }
p { white-space: pre-wrap; color: var(--td-text-color-secondary); line-height: 1.7; margin: 8px 0; }
</style>
