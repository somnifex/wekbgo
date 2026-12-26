<template>
  <t-popup
    v-model:visible="popupVisible"
    trigger="click"
    destroy-on-close
    :placement="placement"
    :overlay-style="{ padding: 0 }"
    :overlay-inner-style="{ padding: 0 }"
  >
    <template #content>
      <div class="kb-switcher-card" @vue:mounted="focusPopupAction" @keydown.esc.stop="closePopup">
        <div class="kb-switcher-list">
          <button
            v-for="item in sortedList"
            :key="item.id"
            type="button"
            class="kb-switcher-row"
            :class="{ active: item.id === currentKbId }"
            :aria-current="item.id === currentKbId ? 'page' : undefined"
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
            <span v-if="loading">{{ t('common.loading') }}</span>
            <button v-else-if="loadError" type="button" class="kb-switcher-row" @click="emit('retry')">
              <RotateCw :size="14" aria-hidden="true" />{{ t('common.retry') }}
            </button>
            <span v-else>{{ t('common.noData') }}</span>
          </div>
        </div>
      </div>
    </template>
    <slot />
  </t-popup>
</template>

<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { focusPopupAction } from './focusPopupAction'
import { useI18n } from 'vue-i18n'
import { Check, Folder, MessageCircleQuestion, RotateCw } from 'lucide-vue-next'

interface KBEntry {
  id: string
  name: string
  type?: string
}

const props = withDefaults(defineProps<{
  kbList: KBEntry[]
  currentKbId: string
  loading?: boolean
  loadError?: boolean
  placement?: 'bottom-left' | 'right-top' | 'right'
}>(), {
  placement: 'bottom-left',
})

const emit = defineEmits<{
  (e: 'retry'): void
  (e: 'select', kbId: string): void
}>()

const { t } = useI18n()
const popupVisible = ref(false)
let trigger: HTMLElement | null = null
watch(popupVisible, visible => {
  trigger = visible && document.activeElement instanceof HTMLElement ? document.activeElement : null
})

function closePopup() {
  popupVisible.value = false
  trigger?.focus({ preventScroll: true })
}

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
  closePopup()
  if (id === props.currentKbId) return
  emit('select', id)
}
</script>

<style scoped lang="less">
.kb-switcher-card {
  min-width: 220px;
  max-width: min(320px, 80vw);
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
  color: var(--td-text-color-secondary);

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
  color: var(--td-text-color-secondary);
}
</style>
