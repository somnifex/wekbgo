<script setup lang="ts">
import { modes } from './retrievalDisplay'
const mode = defineModel<string>('mode', { required: true })
const rerank = defineModel<boolean>('rerank', { required: true })
const hops = defineModel<number>('hops', { required: true })
</script>
<template>
  <div class="options-row">
    <t-select v-model="mode" aria-label="检索策略" class="strategy-select">
      <t-option v-for="(label, key) in modes" :key="key" :value="key" :label="label" />
    </t-select>
    <t-radio-group v-model="mode" variant="default-filled" aria-label="检索策略" class="strategies">
      <t-radio-button v-for="(label, key) in modes" :key="key" :value="key" :data-testid="'mode-' + key">{{
        label
      }}</t-radio-button>
    </t-radio-group>
    <label v-if="mode === 'graph' || mode === 'combined' || mode === 'auto'" class="option-label"
      >图谱跳数<t-select v-model="hops" style="width: 78px" aria-label="图谱跳数" data-testid="hops"
        ><t-option v-for="n in 4" :key="n" :label="n + ' 跳'" :value="n" /></t-select
    ></label>
    <label class="option-label">重排<t-switch v-model="rerank" aria-label="重排" /></label>
    <slot />
  </div>
</template>
<style scoped>
.options-row,
.option-label {
  display: flex;
  align-items: center;
  gap: 16px;
  flex-wrap: wrap;
  min-width: 0;
}
.option-label {
  gap: 8px;
  color: var(--td-text-color-secondary);
  white-space: nowrap;
}
.strategy-select {
  display: none;
}
.strategies {
  max-width: 100%;
  height: auto;
  flex-wrap: wrap;
  row-gap: 4px;
}
@container (max-width: 700px) {
  .options-row {
    gap: 12px;
  }
  .strategies :deep(.t-radio-button) {
    padding-inline: 7px;
  }
}
@container (max-width: 360px) {
  .options-row .strategies {
    display: none;
  }
  .options-row .strategy-select {
    display: block;
    width: 100%;
  }
}
</style>
