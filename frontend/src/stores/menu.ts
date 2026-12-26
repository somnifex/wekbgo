import { ref } from 'vue'
import { defineStore } from 'pinia'
import type { QuestionOrigin } from '@/utils/questionOrigin'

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
    changeIsFirstSession,
    changeFirstQuery,
    setPrefillQuery,
    consumePrefillQuery,
  }
})
