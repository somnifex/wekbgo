<template>
  <component :is="icons[type]" class="resource-icon" :size="size" aria-hidden="true" />
</template>

<script setup lang="ts">
import { LibraryBig, Bot, Files, Wrench, Workflow, Sparkles } from 'lucide-vue-next'

const icons = { knowledge: LibraryBig, agent: Bot, artifact: Files, toolbox: Wrench, automation: Workflow, assistant: Sparkles }
withDefaults(defineProps<{ type: keyof typeof icons; size?: number }>(), { size: 20 })
</script>

<style scoped>
.resource-icon {
  display: inline-block;
  flex-shrink: 0;
  vertical-align: middle;
}
</style>
