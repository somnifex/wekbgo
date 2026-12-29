<template>
  <div class="relation-tags" @keydown.capture="onKey" @paste.capture="onPaste">
    <t-tag-input
      :value="tags"
      :input-value="draft"
      :placeholder="t('graphSettings.tagsPlaceholder')"
      clearable
      excess-tags-display-type="break-line"
      @input-change="onInput"
      @change="onChange"
      @focus="visible = true"
      @blur="visible = false"
    />
    <div v-if="open" class="choices" @mousedown.prevent>
      <button type="button" :class="{ active: !split }" @click="commit(false)">
        {{ t('graphSettings.keepOne') }} <kbd>Enter</kbd>
        <small>{{ draft }}</small>
      </button>
      <button type="button" :class="{ active: split }" @click="commit(true)">
        {{ t('graphSettings.splitTags', { count: additions.length }) }}
        <small>{{ additions.join(' · ') }}</small>
        <small v-if="parts.length > additions.length">{{ t('graphSettings.duplicates', { count: parts.length - additions.length }) }}</small>
      </button>
    </div>
    <div v-if="combined && !open" class="existing">
      <span :title="combined">{{ combined }}</span>
      <t-button variant="text" theme="primary" size="small" @click="splitExisting">
        {{ t('graphSettings.splitTags', { count: unique(tokenize(combined)).length }) }}
      </t-button>
      <t-button variant="text" size="small" @click="keep(combined)">{{ t('graphSettings.keepOne') }}</t-button>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed, ref } from 'vue'
import { useI18n } from 'vue-i18n'

const props = defineProps<{ tags: string[] }>()
const emit = defineEmits<{ change: [tags: string[]] }>()
const { t } = useI18n()
const draft = ref('')
const visible = ref(false)
const split = ref(false)
const kept = ref(new Set<string>())
const unique = (items: string[]) => [...new Set(items.map(v => v.trim()).filter(Boolean))]
const tokenize = (value: string) => value.split(/[,，、;；\r\n\t]+/).map(v => v.trim()).filter(Boolean)
const parts = computed(() => tokenize(draft.value))
const open = computed(() => visible.value && parts.value.length > 1)
const additions = computed(() => {
  const existing = new Set(unique(props.tags))
  return unique(parts.value).filter(v => !existing.has(v))
})
const combined = computed(() => props.tags.find(tag => !kept.value.has(tag) && tokenize(tag).length > 1))

function keep(value: string) {
  kept.value.add(value)
}
function splitExisting() {
  emit('change', unique(props.tags.flatMap(tag => tag === combined.value ? tokenize(tag) : [tag])))
}
function onInput(value: string) {
  draft.value = value
  visible.value = true
  split.value = false
}
function onChange(values: (string | number)[]) {
  emit('change', unique(values.map(String)))
}
function commit(separate: boolean) {
  const value = draft.value.trim()
  if (!value) return
  if (!separate) keep(value)
  emit('change', unique([...props.tags, ...(separate ? additions.value : [value])]))
  onInput('')
}
function onKey(e: KeyboardEvent) {
  if (e.isComposing || e.keyCode === 229) return
  if (open.value && ['ArrowDown', 'ArrowUp', 'Escape'].includes(e.key)) {
    if (e.key === 'Escape') visible.value = false
    else split.value = e.key === 'ArrowDown'
  } else if (e.key === 'Enter') {
    commit(open.value && split.value)
  } else return
  e.preventDefault()
  e.stopPropagation()
}
// Single-line inputs discard line breaks before Vue receives the input event.
function onPaste(e: ClipboardEvent) {
  const input = e.target
  const value = e.clipboardData?.getData('text/plain')
  if (!(input instanceof HTMLInputElement) || !value || !/[\r\n\t]/.test(value)) return
  e.preventDefault()
  input.setRangeText(value.replace(/[\r\n\t]+/g, ', '), input.selectionStart ?? 0, input.selectionEnd ?? 0, 'end')
  input.dispatchEvent(new Event('input', { bubbles: true }))
}
</script>

<style scoped lang="less">
.relation-tags {
  flex: 1 1 320px;
  min-width: 0;
  max-width: 100%;
  position: relative;
  /* 与 TDesign 悬停时测得的清空图标宽度和间距保持一致。 */
  --t-tag-input-suffix-icon-width: calc(var(--td-font-size-body-large) + 8px);
  /* 预留悬停时的输入宽度，避免末行刚好填满时多出一行。 */
  :deep(.t-input__inner) { min-width: 20px; }
}
.choices {
  position: absolute; inset: calc(100% + 4px) 0 auto; z-index: 5; padding: 4px;
  border: 1px solid var(--td-component-border); border-radius: var(--td-radius-medium);
  background: var(--td-bg-color-container); box-shadow: var(--td-shadow-2);
  button {
    width: 100%; text-align: left; border: 0; background: transparent; padding: 8px;
    border-radius: var(--td-radius-default); cursor: pointer; color: var(--td-text-color-primary);
    &.active, &:hover { background: var(--td-bg-color-container-hover); }
    kbd { float: right; color: var(--td-text-color-secondary); }
  }
}
.existing { display: flex; align-items: center; gap: 4px; margin-top: 6px; }
.existing span, small { display: block; white-space: nowrap; overflow: hidden; text-overflow: ellipsis; color: var(--td-text-color-secondary); }
</style>
