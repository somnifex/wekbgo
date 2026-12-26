import { ref } from 'vue'
import { defineStore } from 'pinia'
import type { QuestionOrigin } from '@/utils/questionOrigin'

type MenuChild = Record<string, any>
type MaybeQuestionOrigin = QuestionOrigin | null

export const useMenuStore = defineStore('menuStore', () => {
  const isFirstSession = ref(false)
  const firstQuery = ref('')
  const firstMentionedItems = ref<any[]>([])
  const firstModelId = ref('')
  const firstImageFiles = ref<any[]>([])
  const firstAttachmentFiles = ref<any[]>([])
  const firstQuestionOrigin = ref<MaybeQuestionOrigin>(null)
  const prefillQuery = ref('')

  const updataMenuChildren = (_item: MenuChild) => {
    // 会话侧栏已移除，保留空实现以兼容聊天页与嵌入助手调用
  }

  const updatasessionTitle = (_sessionId: string, _title: string) => {
    // 会话侧栏已移除，保留空实现以兼容聊天页调用
  }

  const changeIsFirstSession = (payload: boolean) => {
    isFirstSession.value = payload
  }

  const changeFirstQuery = (
    payload: string,
    mentionedItems: any[] = [],
    modelId: string = '',
    imageFiles: any[] = [],
    attachmentFiles: any[] = [],
    questionOrigin: QuestionOrigin | null = null,
  ) => {
    firstQuery.value = payload
    firstMentionedItems.value = mentionedItems
    firstModelId.value = modelId
    firstImageFiles.value = imageFiles
    firstAttachmentFiles.value = attachmentFiles
    firstQuestionOrigin.value = questionOrigin
  }

  const setPrefillQuery = (q: string) => {
    prefillQuery.value = q
  }

  const consumePrefillQuery = () => {
    const q = prefillQuery.value
    prefillQuery.value = ''
    return q
  }

  return {
    isFirstSession,
    firstQuery,
    firstMentionedItems,
    firstModelId,
    firstImageFiles,
    firstAttachmentFiles,
    firstQuestionOrigin,
    prefillQuery,
    updataMenuChildren,
    updatasessionTitle,
    changeIsFirstSession,
    changeFirstQuery,
    setPrefillQuery,
    consumePrefillQuery,
  }
})
