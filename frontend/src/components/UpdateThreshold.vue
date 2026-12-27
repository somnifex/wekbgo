<script setup lang="ts">
import { ref, watch } from 'vue'

const props = defineProps<{
  modelValue?: number | null
  inherited?: number
  follow?: string
  disabled?: boolean
}>()
const emit = defineEmits<{ 'update:modelValue': [value: number | null] }>()
const draft = ref(80)
function reset() {
  draft.value = props.modelValue ?? props.inherited ?? 80
}
watch(() => [props.modelValue, props.inherited], reset, { immediate: true })
function commit() {
  const n = Number(draft.value)
  if (!Number.isInteger(n) || n < 1 || n > 100) return reset()
  if (n !== props.modelValue) emit('update:modelValue', n)
}
</script>

<template>
  <div class="threshold" @keydown.esc.stop="reset" @keydown.enter.prevent="commit">
    <t-select
      v-if="follow"
      :value="modelValue == null ? 'follow' : 'custom'"
      :disabled="disabled"
      :aria-label="$t('updates.threshold')"
      @change="(v: unknown) => emit('update:modelValue', v === 'follow' ? null : (inherited ?? 80))"
    >
      <t-option value="follow" :label="follow + (inherited ? ' · ' + inherited + '%' : '')" />
      <t-option value="custom" :label="$t('updates.custom')" />
    </t-select>
    <div v-if="!follow || modelValue != null" class="threshold-value">
      <t-slider
        v-model="draft"
        :min="1"
        :max="100"
        :disabled="disabled"
        :aria-label="$t('updates.threshold')"
        @change-end="commit"
      />
      <t-input-number
        v-model="draft"
        :disabled="disabled"
        :min="1"
        :max="100"
        :decimal-places="0"
        theme="normal"
        suffix="%"
        :aria-label="$t('updates.threshold')"
        @blur="commit"
      />
    </div>
  </div>
</template>

<style scoped>
.threshold {
  width: min(280px, 100%);
  display: grid;
  gap: 12px;
}
.threshold-value {
  display: flex;
  align-items: center;
  gap: 18px;
  min-width: 0;
  padding-left: 6px;
}
.threshold-value :deep(.t-slider__container) {
  flex: 1;
  min-width: 95px;
}
.threshold-value :deep(.t-input-number) {
  width: 88px;
  flex: none;
  font-variant-numeric: tabular-nums;
}
</style>
