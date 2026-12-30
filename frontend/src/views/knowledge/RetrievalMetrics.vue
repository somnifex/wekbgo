<script setup lang="ts">
import { kinds, type Metrics } from './retrievalDisplay'
defineProps<{ metrics: Record<string, Metrics>; noAnswer?: boolean }>()
function label(key: string) {
  const [kind, cutoff] = key.split('@')
  return cutoff ? (kinds[kind] || '综合') + ' @' + cutoff : '前 ' + key + ' 条'
}
</script>
<template>
  <div class="metric-table">
    <div v-if="noAnswer">
      {{ Object.values(metrics).some((row) => row.false_positive) ? '误召回' : '未误召回' }}
    </div>
    <table v-else>
      <thead>
        <tr>
          <th>排名范围</th>
          <th>命中率</th>
          <th>精确率</th>
          <th>召回率</th>
          <th>MRR</th>
          <th>NDCG</th>
          <th>完整命中率</th>
        </tr>
      </thead>
      <tbody>
        <tr
          v-for="key in Object.keys(metrics).sort((a, b) => a.localeCompare(b, 'zh', { numeric: true }))"
          :key="key"
        >
          <th>{{ label(key) }}</th>
          <td
            v-for="(value, i) in [
              metrics[key].hit,
              metrics[key].precision,
              metrics[key].recall,
              metrics[key].rr,
              metrics[key].ndcg,
              metrics[key].complete,
            ]"
            :key="i"
          >
            {{ value.toFixed(3) }}
          </td>
        </tr>
      </tbody>
    </table>
  </div>
</template>
<style scoped>
.metric-table {
  overflow: auto;
}
table {
  width: 100%;
  border-collapse: collapse;
  text-align: right;
  white-space: nowrap;
  font-variant-numeric: tabular-nums;
}
th,
td {
  padding: 10px;
  border-bottom: 1px solid var(--td-component-stroke);
  font-weight: 400;
}
th:first-child {
  text-align: left;
}
thead {
  color: var(--td-text-color-secondary);
  background: var(--td-bg-color-secondarycontainer);
}
</style>
