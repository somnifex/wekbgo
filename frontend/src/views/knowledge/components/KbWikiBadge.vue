<template>
  <t-tooltip :content="t('knowledgeList.features.wiki')" placement="top">
    <span class="kb-wiki-badge" role="img" :aria-label="t('knowledgeList.features.wiki')">
      <BookOpenText :size="15" :stroke-width="1.75" aria-hidden="true" />
    </span>
  </t-tooltip>
</template>

<script setup lang="ts">
import { BookOpenText } from 'lucide-vue-next'
import { useI18n } from 'vue-i18n'

const { t } = useI18n()
</script>

<style scoped lang="less">
.kb-wiki-badge {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  flex-shrink: 0;
  color: var(--td-text-color-secondary);

  svg {
    width: 15px;
    height: 15px;
    display: block;
  }
}
</style>
