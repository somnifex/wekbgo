<template>
  <t-popup
    v-model:visible="popupVisible"
    trigger="click"
    :placement="placement"
    :overlay-style="{ padding: 0 }"
    :overlay-inner-style="{ padding: 0 }"
  >
    <template #content>
      <div class="kb-switcher-card">
        <div class="kb-switcher-list">
          <button
            v-for="item in sortedList"
            :key="item.id"
            type="button"
            class="kb-switcher-row"
            :class="{ active: item.id === currentKbId }"
            @click="handleSelect(item.id)"
          >
            <MessageCircleQuestion
              v-if="item.type === 'faq'"
              class="kb-switcher-row-icon"
              :size="16"
              aria-hidden="true"
            />
            <Folder
              v-else
              class="kb-switcher-row-icon"
              :size="16"
              aria-hidden="true"
            />
            <span class="kb-switcher-row-name" :title="item.name">{{ item.name }}</span>
            <Check
              v-if="item.id === currentKbId"
              class="kb-switcher-row-check"
              :size="14"
              aria-hidden="true"
            />
          </button>
          <div v-if="!sortedList.length" class="kb-switcher-empty">
            {{ t('common.noData') }}
          </div>
        </div>
      </div>
    </template>
    <slot />
  </t-popup>
</template>

<script setup lang="ts">
import { computed, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { Check, Folder, MessageCircleQuestion } from 'lucide-vue-next'

interface KBEntry {
  id: string
  name: string
  type?: string
}

const props = withDefaults(defineProps<{
  kbList: KBEntry[]
  currentKbId: string
  placement?: 'bottom-left' | 'right-top' | 'right'
}>(), {
  placement: 'bottom-left',
})

const emit = defineEmits<{
  (e: 'select', kbId: string): void
}>()

const { t } = useI18n()
const popupVisible = ref(false)

// Sort the list with the current KB pinned to the top so users always
// see "where they are" without scrolling. The rest preserves the
// caller's order (typically "mine first, then shared"); we don't
// re-sort alphabetically because that loses the recency / share-source
// signal embedded in the input order.
const sortedList = computed<KBEntry[]>(() => {
  const all = props.kbList || []
  const current = all.find((kb) => kb.id === props.currentKbId)
  if (!current) return all
  return [current, ...all.filter((kb) => kb.id !== props.currentKbId)]
})

const handleSelect = (id: string): void => {
  popupVisible.value = false
  if (id === props.currentKbId) return
  emit('select', id)
}
</script>

<style scoped lang="less">
.kb-switcher-card {
  min-width: 220px;
  max-width: 320px;
  /* Mirror the info popover's cap so both header surfaces stay inside
     the viewport on shorter laptops. */
  max-height: min(60vh, 420px);
  display: flex;
  flex-direction: column;
  padding: 6px;
  overflow: hidden;
}

.kb-switcher-list {
  flex: 1 1 auto;
  overflow-y: auto;
  display: flex;
  flex-direction: column;
  gap: 1px;
}

.kb-switcher-row {
  display: flex;
  align-items: center;
  gap: 8px;
  padding: 6px 10px;
  border: none;
  border-radius: var(--app-radius-xs);
  background: transparent;
  color: var(--td-text-color-primary);
  font-family: var(--app-font-family);
  font-size: var(--app-text-base);
  font-weight: 400;
  line-height: 20px;
  cursor: pointer;
  transition: background var(--app-motion-fast) ease, color var(--app-motion-fast) ease;
  text-align: left;

  &:hover {
    background: var(--td-bg-color-container-hover);
  }

  &.active {
    background: var(--app-selection-bg);
    color: var(--td-brand-color);
  }
}

.kb-switcher-row-icon {
  flex: 0 0 auto;
  color: var(--td-text-color-placeholder);

  .kb-switcher-row.active & {
    color: var(--td-brand-color);
  }
}

.kb-switcher-row-name {
  flex: 1 1 auto;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.kb-switcher-row-check {
  flex: 0 0 auto;
  color: var(--td-brand-color);
}

.kb-switcher-empty {
  padding: 16px;
  text-align: center;
  font-size: var(--app-text-sm);
  color: var(--td-text-color-placeholder);
}
</style>
