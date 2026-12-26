<script setup lang="ts">
import { effectiveTheme } from '@/composables/useTheme'
import { watch, onBeforeUnmount, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { openMermaidFullscreen } from '@/utils/mermaidViewer'
import { renderMermaidImages } from './renderImages'

const props = defineProps<{ source: string; title: string; beforeOpen: () => Promise<void> }>()
const emit = defineEmits<{ fallback: [source: string] }>()
const { t } = useI18n()
const src = ref('')
const img = ref<HTMLImageElement>()
let closeViewer: (() => void) | undefined
function failed() {
  emit('fallback', props.source)
}
watch([effectiveTheme, () => props.source], async (_, __, onCleanup) => {
  const controller = new AbortController()
  onCleanup(() => controller.abort())
  try {
    const [image] = await renderMermaidImages([props.source], controller.signal)
    if (controller.signal.aborted) return
    if (!image) return failed()
    src.value = image
  } catch {
    if (!controller.signal.aborted) failed()
  }
}, { immediate: true })
async function open() {
  await props.beforeOpen()
  if (img.value) closeViewer = openMermaidFullscreen(img.value)
}
onBeforeUnmount(() => {
  closeViewer?.()
})
</script>
<template>
  <div class="mermaid-preview">
    <button v-if="src" class="open-diagram" :aria-label="t('preview.fullscreen')" @click="open">
      <img ref="img" :src="src" :alt="title" @error="failed" />
    </button>
  </div>
</template>
<style scoped>
.mermaid-preview {
  position: relative;
  display: grid;
  place-items: center;
  background: var(--td-bg-color-container);
  height: min(380px, 60vh);
}
button {
  padding: 0;
  border: 0;
  background: transparent;
  cursor: zoom-in;
}
img {
  display: block;
  max-width: 100%;
  max-height: min(380px, 60vh);
}
</style>
