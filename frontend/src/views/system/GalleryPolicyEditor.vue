<template>
  <div v-if="policy && defaults" class="gallery-policy">
    <section v-for="source in defaults.attribute_sources" :key="source">
      <header>
        <h3>{{ sourceLabel(source) }}</h3>
        <t-switch :aria-label="sourceLabel(source)" :disabled="disabled" :model-value="policy.sources?.[source] !== false"
          @change="(value: unknown) => emit('change', setGallerySource(policy!, source, Boolean(value)))" />
      </header>
      <table v-if="policy.sources?.[source] !== false" :aria-label="sourceLabel(source)">
        <thead><tr>
          <th scope="col">{{ t('knowledgeEditor.wikiBrowser.gallery.attributes') }}</th>
          <th v-for="column in columns" :key="column.key" scope="col">{{ t(column.label) }}</th>
        </tr></thead>
        <tbody>
          <tr v-for="attr in defaults.attributes.filter(item => item.source === source)" :key="attr.id">
            <th scope="row">{{ attributeLabel(attr) }}</th>
            <td v-for="column in columns" :key="column.key">
              <t-checkbox v-if="column.key !== 'in_filter' || attr.values?.length || attr.type === 'keywords'"
                :aria-label="attributeLabel(attr) + ' ' + t(column.label)" :disabled="disabled"
                :checked="policy.overrides?.[attr.id]?.[column.key] ?? attr.usage[column.key]"
                @change="(value: unknown) => emit('change', setGalleryUsage(policy!, attr, column.key, Boolean(value)))" />
              <span v-else>—</span>
            </td>
          </tr>
        </tbody>
      </table>
    </section>
  </div>
  <t-alert v-else theme="error" :message="t('system.globalSettings.messages.loadFailed')" />
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import type { GalleryConfig, GalleryResolvedAttr } from '@/api/image-gallery'
import { readGalleryPolicy, setGallerySource, setGalleryUsage } from './galleryPolicy'

const props = defineProps<{ value: unknown; defaults?: GalleryConfig; disabled: boolean }>()
const emit = defineEmits<{ change: [value: string] }>()
const { t, te } = useI18n()
const policy = computed(() => readGalleryPolicy(props.value))
const columns = [
  { key: 'in_filter', label: 'knowledgeEditor.wikiBrowser.gallery.filters' },
  { key: 'in_searchfield', label: 'common.search' },
  { key: 'in_sortfield', label: 'knowledgeEditor.wikiBrowser.gallery.sort' },
] as const

function sourceLabel(source: string) {
  const key = 'system.globalSettings.gallerySources.' + source
  return te(key) ? t(key) : t('system.globalSettings.audit.objects.other')
}

function attributeLabel(attr: GalleryResolvedAttr) {
  const key = attr.source === 'builtin'
    ? 'knowledgeEditor.wikiBrowser.gallery.attr.builtin_' + attr.name
    : 'imageAttr.' + attr.name.replaceAll('.', '_') + '.label'
  return te(key) ? t(key) : attr.label
}
</script>

<style scoped lang="less">
.gallery-policy { grid-column: 1 / -1; }
section + section { margin-top: 24px; }
header { display: flex; justify-content: space-between; align-items: center; margin-bottom: 8px; }
h3 { margin: 0; font-size: var(--app-text-md); font-weight: 500; }
table { width: 100%; table-layout: fixed; border-collapse: collapse; font-size: var(--app-text-md); }
th, td { padding: 9px 4px; border-bottom: 1px solid var(--td-component-stroke); text-align: center; overflow-wrap: anywhere; }
th { font-weight: 400; }
th:first-child { text-align: start; width: 40%; padding-inline-start: 0; }
thead, td span { color: var(--td-text-color-secondary); }
</style>
