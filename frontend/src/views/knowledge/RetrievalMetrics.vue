<script setup lang="ts">
import { computed } from 'vue'
import { kinds, type Metrics } from './retrievalDisplay'
const props = defineProps<{ metrics: Record<string, Metrics>; noAnswer?: boolean }>()
function label(key: string) {
  const [kind, cutoff] = key.split('@')
  return cutoff ? (kinds[kind] || '综合') + ' @' + cutoff : '前 ' + key + ' 条'
}
const fields = [
  ['hit', '命中率'], ['precision', '精确率'], ['recall', '召回率'],
  ['rr', 'MRR'], ['ndcg', 'NDCG'], ['complete', '完整命中率'],
] as const
const columns = [
  { colKey: 'range', title: '排名范围', width: 150 },
  ...fields.map(([colKey, title]) => ({ colKey, title, align: 'right' as const, width: 110 })),
]
const rows = computed(() => Object.keys(props.metrics)
  .sort((a, b) => a.localeCompare(b, 'zh', { numeric: true }))
  .map(key => ({
    key,
    range: label(key),
    ...Object.fromEntries(fields.map(([name]) => [name, props.metrics[key][name].toFixed(3)])),
  })))
</script>
<template>
  <div class="metric-table">
    <div v-if="noAnswer">
      {{ Object.values(metrics).some((row) => row.false_positive) ? '误召回' : '未误召回' }}
    </div>
    <t-table v-else row-key="key" :data="rows" :columns="columns" size="small" hover />
  </div>
</template>
<style scoped>
.metric-table {
  min-width: 0;
  font-variant-numeric: tabular-nums;
}
</style>
