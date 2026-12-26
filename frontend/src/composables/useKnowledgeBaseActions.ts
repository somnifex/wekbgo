import { computed } from 'vue'
import { useRouter, useRoute } from 'vue-router'
import { MessagePlugin } from 'tdesign-vue-next'
import { useI18n } from 'vue-i18n'
import { togglePinKnowledgeBase } from '@/api/knowledge-base'
import { useAuthStore } from '@/stores/auth'
import { useChatResourcesStore } from '@/stores/chatResources'
import { useUIStore } from '@/stores/ui'
import { useModelReadiness } from '@/composables/useModelReadiness'
import { useResourcePins } from '@/composables/useResourcePins'
import { markContextualGuideDone } from '@/config/contextualGuides'
import {
  canManageKb,
  dispatchKbSaved,
  isKbInitialized,
  KB_SAVED_EVENT,
  splitSidebarKnowledgeBases,
  type KbSavedDetail,
  type KnowledgeBaseSummary,
} from './knowledgeBaseSidebarHelpers'

export {
  canManageKb,
  dispatchKbSaved,
  isKbInitialized,
  KB_SAVED_EVENT,
  splitSidebarKnowledgeBases,
  type KbSavedDetail,
  type KnowledgeBaseSummary,
}

export function useKnowledgeBaseActions() {
  const router = useRouter()
  const route = useRoute()
  const uiStore = useUIStore()
  const authStore = useAuthStore()
  const chatResources = useChatResourcesStore()
  const pins = useResourcePins()
  const { loaded: modelsReadyLoaded, isReadyForDocumentKb } = useModelReadiness()
  const { t } = useI18n()

  const canCreateKb = computed(
    () =>
      authStore.isLiteMode ||
      authStore.isSystemAdmin ||
      !!authStore.iamSummary?.allowed_actions?.includes('kb.create'),
  )

  const openKnowledgeBase = (kb: KnowledgeBaseSummary) => {
    pins.touchRecent('kb', kb.id)
    if (!isKbInitialized(kb) && canManageKb(kb)) {
      uiStore.openKBSettings(kb.id)
      return
    }
    if (route.name === 'knowledgeBaseDetail' && route.params.kbId === kb.id) {
      return
    }
    router.push({ name: 'knowledgeBaseDetail', params: { kbId: kb.id } })
  }

  const openCreateKnowledgeBase = (type: 'document' | 'faq' = 'document') => {
    markContextualGuideDone('kbList')
    const initialSection =
      authStore.isSystemAdmin && modelsReadyLoaded.value && !isReadyForDocumentKb.value
        ? 'models'
        : undefined
    uiStore.openCreateKB(type, initialSection)
  }

  const togglePin = async (kbId: string): Promise<boolean> => {
    try {
      const res = await togglePinKnowledgeBase(kbId)
      if (res?.success && res.data) {
        MessagePlugin.success(
          res.data.is_pinned ? t('knowledgeList.pin.pinSuccess') : t('knowledgeList.pin.unpinSuccess'),
        )
        await chatResources.ensureKnowledgeBases(true)
        return true
      }
    } catch (error) {
      console.error('Failed to toggle pin:', error)
      MessagePlugin.error(t('knowledgeList.pin.failed'))
    }
    return false
  }

  return {
    canCreateKb,
    openKnowledgeBase,
    openCreateKnowledgeBase,
    togglePin,
  }
}
