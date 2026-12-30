<script setup lang="ts">
import { ref, onUnmounted } from 'vue'
import { listKnowledgeFiles } from '@/api/knowledge-base'
import { MessagePlugin } from 'tdesign-vue-next'
const props = defineProps<{ kbId: string; multiple?: boolean; placeholder: string }>()
const value = defineModel<string | string[]>({ required: true })
const options = ref<{ label: string; value: string }[]>([])
const loading = ref(false)
let controller: AbortController | undefined
let timer: ReturnType<typeof setTimeout>
function search(keyword = '') {
  clearTimeout(timer)
  controller?.abort()
  const request = (controller = new AbortController())
  loading.value = true
  timer = setTimeout(
    async () => {
      try {
        const { data } = await listKnowledgeFiles(
          props.kbId,
          { page: 1, page_size: 50, keyword },
          { signal: request.signal },
        )
        if (request.signal.aborted) return
        const choices = new Map(
          options.value
            .filter((o) =>
              Array.isArray(value.value) ? value.value.includes(o.value) : o.value === value.value,
            )
            .map((o) => [o.value, o.label]),
        )
        for (const doc of data || []) choices.set(doc.id, doc.title || doc.file_name || '未命名文档')
        options.value = Array.from(choices, ([value, label]) => ({ label, value }))
      } catch {
        if (!request.signal.aborted) MessagePlugin.error('文档加载失败')
      } finally {
        if (!request.signal.aborted) loading.value = false
      }
    },
    keyword ? 200 : 0,
  )
}
onUnmounted(() => {
  clearTimeout(timer)
  controller?.abort()
})
</script>
<template>
  <t-select
    v-model="value"
    :multiple="multiple"
    :placeholder="placeholder"
    :options="options"
    :loading="loading"
    filterable
    clearable
    :min-collapsed-num="2"
    @search="search"
    @popup-visible-change="(open: boolean) => open && search()"
  />
</template>
