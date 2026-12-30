<script setup lang="ts">
import { computed, type Directive } from 'vue'

const props = defineProps<{ seconds?: boolean; disabled?: boolean; ariaLabel?: string }>()
const model = defineModel<string>({ required: true })
const format = computed(() => props.seconds ? 'YYYY-MM-DD HH:mm:ss' : 'YYYY-MM-DD HH:mm')

// TDesign applies arbitrary inputProps to the wrapper. Label the focusable input itself.
const vInputLabel: Directive<HTMLElement, string | undefined> = (el, { value }) => {
  const input = el.querySelector('input')
  if (value) input?.setAttribute('aria-label', value)
  else input?.removeAttribute('aria-label')
}

// Keep the local wall-clock value. Each API owns its timezone and wire format.
function change(value: unknown) {
  model.value = typeof value === 'string' ? value.replace(' ', 'T') : ''
}
</script>

<template>
  <t-date-picker
    :value="model?.replace('T', ' ') || ''" :disabled="disabled" v-input-label="ariaLabel"
    :format="format" :value-type="format"
    :time-picker-props="{ format: seconds ? 'HH:mm:ss' : 'HH:mm' }"
    :popup-props="{ zIndex: 3200 }" clearable enable-time-picker allow-input @change="change"
  />
</template>
