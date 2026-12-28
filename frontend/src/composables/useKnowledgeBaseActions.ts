import { useRouter, useRoute } from 'vue-router'
import { MessagePlugin } from 'tdesign-vue-next'
import { useI18n } from 'vue-i18n'
import { useAuthStore } from '@/stores/auth'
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
  const pins = useResourcePins()
  const { loaded: modelsReadyLoaded, isReadyForDocumentKb } = useModelReadiness()
  const { t } = useI18n()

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

  const toggleFavoriteKb = async (id: string) => {
    const result = await pins.toggleFavorite('kb', id)
    if (result.status === 'failed') MessagePlugin.error(t('knowledgeList.favorite.failed'))
  }

  return {
    openKnowledgeBase,
    openCreateKnowledgeBase,
    toggleFavoriteKb,
    favorites: pins.favorites,
    recents: pins.recents,
    favoriteLoadState: pins.favoriteLoadState,
    retryFavorites: pins.refresh,
    isKbFavorited: (id: string) => pins.isFavorite('kb', id),
    isFavoritePending: (id: string) => pins.isFavoritePending('kb', id),
  }
}
