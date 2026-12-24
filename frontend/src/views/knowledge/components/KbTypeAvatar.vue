<template>
  <span class="kb-type-avatar" :class="isFaq ? 'is-faq' : 'is-document'" aria-hidden="true">
    <MessageCircleQuestion v-if="isFaq" class="kb-type-icon" :size="16" />
    <Folder v-else class="kb-type-icon" :size="16" />
  </span>
</template>

<script setup lang="ts">
import { Folder, MessageCircleQuestion } from 'lucide-vue-next'
import { computed } from 'vue'

const props = defineProps<{ type?: string }>()
const isFaq = computed(() => props.type === 'faq')
</script>

<style scoped lang="less">
.kb-type-icon {
  display: block;
  flex-shrink: 0;
  overflow: visible;
  transform: var(--kb-icon-transform, none);
  transition: transform var(--app-motion-slow) cubic-bezier(0.2, 0.8, 0.2, 1);
}

@media (prefers-reduced-motion: reduce) {
  .kb-type-icon { transform: none; transition: none; }
}

.kb-type-avatar {
  display: flex;
  align-items: center;
  justify-content: center;
  flex-shrink: 0;
  width: 28px;
  height: 28px;
  border-radius: var(--app-radius-md);

  &.is-document {
    background: linear-gradient(135deg, color-mix(in srgb, var(--td-brand-color) 15%, transparent) 0%, color-mix(in srgb, var(--td-brand-color) 8%, transparent) 100%);
    color: var(--td-brand-color-active);
  }

  &.is-faq {
    background: linear-gradient(135deg, color-mix(in srgb, var(--wekbgo-faq-color, #0052d9) 15%, transparent) 0%, color-mix(in srgb, var(--wekbgo-faq-color, #0052d9) 8%, transparent) 100%);
    color: var(--wekbgo-faq-color, #0052d9);
  }
}
</style>
