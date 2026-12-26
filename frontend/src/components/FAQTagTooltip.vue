<template>
  <div
    ref="wrapperRef"
    class="faq-tag-wrapper"
    @mouseenter="handleMouseEnter"
    @mouseleave="handleMouseLeave"
  >
    <slot />
    <Teleport to="body">
      <Transition name="fade">
        <div
          v-if="showTooltip && content"
          ref="tooltipRef"
          @mouseenter="cancelHide"
          @mouseleave="handleMouseLeave"
          class="faq-tag-tooltip"
          :class="tooltipClass"
          :style="tooltipStyle"
        >
          <div class="tooltip-content">{{ content }}</div>
        </div>
      </Transition>
    </Teleport>
  </div>
</template>

<script setup lang="ts">
import { ref, computed, nextTick, onUnmounted, watch } from 'vue'
import { getRootZoom, rectToCssPx, cssViewportSize } from '@/utils/zoom'

const props = defineProps<{
  content: string
  placement?: 'top' | 'bottom' | 'left' | 'right'
  type?: 'answer' | 'similar' | 'negative'
}>()

const showTooltip = ref(false)
const tooltipRef = ref<HTMLElement | null>(null)
const wrapperRef = ref<HTMLElement | null>(null)
const actualPlacement = ref(props.placement || 'top')
const tooltipStyle = ref<Record<string, string>>({ top: '0px', left: '0px' })

const tooltipClass = computed(() => {
  return {
    [`tooltip-${props.type || 'answer'}`]: true,
    [`placement-${actualPlacement.value}`]: true,
  }
})

const updatePosition = () => {
  const wrapper = wrapperRef.value
  const tooltip = tooltipRef.value
  if (!wrapper || !tooltip) return
  const zoom = getRootZoom()
  const rect = rectToCssPx(wrapper.getBoundingClientRect(), zoom)
  const tooltipRect = rectToCssPx(tooltip.getBoundingClientRect(), zoom)
  const { width: vw, height: vh } = cssViewportSize(zoom)
  const content = tooltip.firstElementChild as HTMLElement
  const chromeHeight = tooltip.offsetHeight - content.offsetHeight
  const naturalHeight = content.scrollHeight + chromeHeight
  let placement = props.placement || 'top'
  const room = { top: rect.top, bottom: vh - rect.bottom, left: rect.left, right: vw - rect.right }
  const opposite = { top: 'bottom', bottom: 'top', left: 'right', right: 'left' } as const
  const required = placement === 'top' || placement === 'bottom' ? naturalHeight : tooltipRect.width
  if (room[placement] < required + 16 && room[opposite[placement]] > room[placement]) {
    placement = opposite[placement]
  }
  if ((placement === 'left' || placement === 'right') && room[placement] < required + 16) {
    placement = room.top > room.bottom ? 'top' : 'bottom'
  }
  actualPlacement.value = placement
  const vertical = placement === 'top' || placement === 'bottom'
  const height = Math.min(naturalHeight, Math.max(chromeHeight, (vertical ? room[placement] : vh) - 16))
  
  let top = 0
  let left = 0
  
  switch (placement) {
    case 'top':
      top = rect.top - height - 8
      left = rect.left + (rect.width / 2) - (tooltipRect.width / 2)
      break
    case 'bottom':
      top = rect.bottom + 8
      left = rect.left + (rect.width / 2) - (tooltipRect.width / 2)
      break
    case 'left':
      top = rect.top + (rect.height / 2) - (height / 2)
      left = rect.left - tooltipRect.width - 8
      break
    case 'right':
      top = rect.top + (rect.height / 2) - (height / 2)
      left = rect.right + 8
      break
  }
  
  left = Math.max(8, Math.min(left, vw - tooltipRect.width - 8))
  top = Math.max(8, Math.min(top, vh - height - 8))
  tooltipStyle.value = {
    '--content-height': (height - chromeHeight) + 'px',
    '--arrow-x': (rect.left + rect.width / 2 - left) + 'px',
    '--arrow-y': (rect.top + rect.height / 2 - top) + 'px',
    top: `${top}px`,
    left: `${left}px`,
  }
}

let hideTimer: ReturnType<typeof setTimeout> | undefined
const cancelHide = () => clearTimeout(hideTimer)
const handleMouseEnter = () => {
  cancelHide()
  showTooltip.value = true
  nextTick(updatePosition)
}

const handleMouseLeave = () => {
  hideTimer = setTimeout(() => { showTooltip.value = false }, 150)
}

watch(showTooltip, (visible, _, onCleanup) => {
  if (!visible) return
  window.addEventListener('scroll', updatePosition, true)
  window.addEventListener('resize', updatePosition)
  onCleanup(() => {
    window.removeEventListener('scroll', updatePosition, true)
    window.removeEventListener('resize', updatePosition)
  })
})
watch(() => [props.content, props.placement], updatePosition, { flush: 'post' })
onUnmounted(cancelHide)
</script>

<style scoped lang="less">
.faq-tag-wrapper {
  display: inline-block;
  position: relative;
  max-width: 100%;
  min-width: 0;
  overflow: visible;
  flex-shrink: 1;
  flex: 0 1 auto;
  
  // 确保内部的tag也能正确收缩
  :deep(.t-tag) {
    max-width: 100% !important;
    min-width: 0 !important;
    width: auto !important;
    display: inline-flex !important;
  }
  
  :deep(.t-tag span),
  :deep(.t-tag > span) {
    display: block !important;
    overflow: hidden !important;
    text-overflow: ellipsis !important;
    white-space: nowrap !important;
    max-width: 100% !important;
    min-width: 0 !important;
  }
}

.faq-tag-tooltip {
  position: fixed;
  z-index: 9999;
  box-sizing: border-box;
  width: max-content;
  max-width: min(320px, calc(100% - 16px));
  min-width: min(100px, 90%);
  padding: 10px 14px;
  background: var(--td-bg-color-container);
  color: var(--td-text-color-primary);
  border: 1px solid var(--td-component-stroke);
  border-radius: var(--app-radius-sm);
  box-shadow: 0 0 8px 0 rgba(0, 0, 0, 0.08);
  font-family: var(--app-font-family);
  font-size: var(--app-text-sm);
  font-weight: 400;
  line-height: 1.6;
  word-break: break-word;
  pointer-events: auto;

  &::before {
    content: '';
    position: absolute;
    width: 0;
    height: 0;
    border: 5px solid transparent;
  }

  &.placement-top::before {
    bottom: -10px;
    left: clamp(10px, var(--arrow-x), 100% - 10px);
    transform: translateX(-50%);
    border-top-color: var(--td-component-stroke);
  }

  &.placement-top::after {
    content: '';
    position: absolute;
    bottom: -9px;
    left: clamp(10px, var(--arrow-x), 100% - 10px);
    transform: translateX(-50%);
    width: 0;
    height: 0;
    border: 5px solid transparent;
    border-top-color: var(--td-bg-color-container);
  }

  &.placement-bottom::before {
    top: -10px;
    left: clamp(10px, var(--arrow-x), 100% - 10px);
    transform: translateX(-50%);
    border-bottom-color: var(--td-component-stroke);
  }

  &.placement-bottom::after {
    content: '';
    position: absolute;
    top: -9px;
    left: clamp(10px, var(--arrow-x), 100% - 10px);
    transform: translateX(-50%);
    width: 0;
    height: 0;
    border: 5px solid transparent;
    border-bottom-color: var(--td-bg-color-container);
  }

  &.placement-left::before {
    right: -10px;
    top: clamp(10px, var(--arrow-y), 100% - 10px);
    transform: translateY(-50%);
    border-left-color: var(--td-component-stroke);
  }

  &.placement-left::after {
    content: '';
    position: absolute;
    right: -9px;
    top: clamp(10px, var(--arrow-y), 100% - 10px);
    transform: translateY(-50%);
    width: 0;
    height: 0;
    border: 5px solid transparent;
    border-left-color: var(--td-bg-color-container);
  }

  &.placement-right::before {
    left: -10px;
    top: clamp(10px, var(--arrow-y), 100% - 10px);
    transform: translateY(-50%);
    border-right-color: var(--td-component-stroke);
  }

  &.placement-right::after {
    content: '';
    position: absolute;
    left: -9px;
    top: clamp(10px, var(--arrow-y), 100% - 10px);
    transform: translateY(-50%);
    width: 0;
    height: 0;
    border: 5px solid transparent;
    border-right-color: var(--td-bg-color-container);
  }

  // 所有类型使用统一的常规边框颜色
  &.tooltip-answer,
  &.tooltip-similar,
  &.tooltip-negative {
    // 边框和箭头颜色已在主样式中定义为 #e7ebf0
    // 无需额外覆盖
  }
}

.tooltip-content {
  max-height: var(--content-height, calc(100dvh - 44px));
  overflow: auto;
  color: var(--td-text-color-primary);
  font-family: var(--app-font-family);
  font-size: var(--app-text-sm);
  font-weight: 400;
  line-height: 1.6;
  white-space: pre-wrap;
  word-break: break-word;
}

.fade-enter-active,
.fade-leave-active {
  transition: opacity var(--app-motion-fast) ease;
}

.fade-enter-from {
  opacity: 0;
}

.fade-leave-to {
  opacity: 0;
}
</style>

