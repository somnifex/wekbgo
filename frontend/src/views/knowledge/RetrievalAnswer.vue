<script setup lang="ts">
import { computed } from 'vue'
import { kinds, splitValues } from './retrievalDisplay'
import RetrievalDocuments from './RetrievalDocuments.vue'
defineProps<{ kbId: string }>()
const kind = defineModel<string>('kind', { required: true })
const expected = defineModel<string[]>('expected', { required: true })
const noAnswer = defineModel<boolean>('noAnswer', { required: true })
const text = computed({
  get: () => expected.value.join('，'),
  set: (value) => {
    expected.value = value.split(/[,，|]/)
  },
})
</script>
<template>
  <div class="answer-fields">
    <label class="retrieval-field"
      >标注类型<t-select v-model="kind" @change="expected = []"
        ><t-option v-for="(label, value) in kinds" :key="value" :value="value" :label="label" /></t-select
    ></label>
    <label class="retrieval-field" v-if="!noAnswer"
      >标准答案
      <RetrievalDocuments
        v-if="kind === 'document'"
        :kb-id="kbId"
        v-model="expected"
        multiple
        placeholder="选择文档"
      />
      <t-input
        v-else
        v-model="text"
        :placeholder="kind === 'target' ? '目标实体名称' : kinds[kind] + '标识'"
        clearable
        @blur="expected = splitValues(text)"
      />
    </label>
    <t-checkbox v-model="noAnswer">无答案</t-checkbox>
  </div>
</template>
<style scoped>
.answer-fields {
  display: flex;
  align-items: flex-end;
  gap: 12px;
  flex-wrap: wrap;
}
.retrieval-field {
  display: flex;
  flex-direction: column;
  gap: 8px;
  color: var(--td-text-color-secondary);
  flex: 1 1 125px;
  min-width: 0;
}
.retrieval-field:nth-child(2) {
  flex: 3 1 195px;
}
.answer-fields :deep(.t-checkbox) {
  height: 32px;
}
</style>
