// 知识库和智能体的收藏保存在服务端，便于同一账号跨设备访问。
// 最近访问记录保存在本地，避免每次打开资源都发起网络请求。

import { ref, computed, watch, effectScope, type ComputedRef, type Ref } from 'vue'
import {
  listFavorites,
  addFavorite,
  removeFavorite,
  type FavoriteResourceType,
} from '@/api/user-favorites'
import { safeGetItem, safeSetItem, readUserId } from './preferenceStorage'
import { useAuthStore } from '@/stores/auth'

export type ResourceType = FavoriteResourceType

export interface PinEntry {
  type: ResourceType
  id: string
  /** Unix ms when the pin was created (favorite) or last accessed (recent). */
  ts: number
}

const RECENTS_SUFFIX = 'resource_recents'
const RECENTS_CAP = 30

// 最近访问记录按账号隔离，避免侧栏统计包含当前账号在列表中看不到的其他账号记录。

function recentsKey(): string {
  return `WeKBGo_${readUserId()}_${RECENTS_SUFFIX}`
}

function readRecents(): PinEntry[] {
  const raw = safeGetItem(recentsKey())
  if (!raw) return []
  try {
    const parsed = JSON.parse(raw)
    if (!Array.isArray(parsed)) return []
    return parsed.filter(
      (e: unknown): e is PinEntry =>
        !!e &&
        typeof (e as PinEntry).type === 'string' &&
        ((e as PinEntry).type === 'kb' || (e as PinEntry).type === 'agent') &&
        typeof (e as PinEntry).id === 'string' &&
        typeof (e as PinEntry).ts === 'number'
    )
  } catch {
    return []
  }
}

function writeRecents(list: PinEntry[]): void {
  safeSetItem(recentsKey(), JSON.stringify(list))
}

// Module-level shared state: a single source of truth for the whole tab
// so all list views stay in sync after a star toggle, and so two list
// views don't double-fetch the same data.
const favoritesByType: Record<ResourceType, Ref<PinEntry[]>> = {
  kb: ref<PinEntry[]>([]),
  agent: ref<PinEntry[]>([]),
}
const loaded: Record<ResourceType, boolean> = { kb: false, agent: false }
const inFlight: Record<ResourceType, Promise<void> | null> = { kb: null, agent: null }
let scopeGeneration = 0

// recents revision counter — same bump-to-invalidate pattern as before.
const recentsRevision = ref(0)
function bumpRecents() {
  recentsRevision.value++
}

if (typeof window !== 'undefined') {
  // Cross-tab sync for recents (localStorage event); favorites changes from
  // another tab are not propagated because the server is the source of
  // truth and a manual refresh / next mutation will pull fresh state.
  window.addEventListener('storage', (e) => {
    if (e.key?.endsWith(`_${RECENTS_SUFFIX}`)) bumpRecents()
  })
}

async function fetchFavorites(type: ResourceType): Promise<void> {
  // Single-flight guard: list views mount in parallel and would otherwise
  // each fire a request. Reuse the in-flight promise instead.
  if (inFlight[type]) return inFlight[type]!
  const generation = scopeGeneration
  inFlight[type] = (async () => {
    try {
      const res = (await listFavorites(type)) as unknown as { success: boolean; data?: any[] }
      if (generation !== scopeGeneration) return
      const data = res?.data || []
      favoritesByType[type].value = data.map((e: any) => ({
        type: e.resource_type as ResourceType,
        id: e.resource_id as string,
        ts: e.created_at ? new Date(e.created_at).getTime() : Date.now(),
      }))
      loaded[type] = true
    } catch (err) {
      if (generation !== scopeGeneration) return
      console.warn(`[useResourcePins] failed to load ${type} favorites:`, err)
      favoritesByType[type].value = []
    } finally {
      if (generation === scopeGeneration) inFlight[type] = null
    }
  })()
  return inFlight[type]!
}

// 账号监听器由多个列表共用，首次调用的组件卸载后仍须继续监听。
let accountWatcherInstalled = false
function installAccountWatcher(): void {
  if (accountWatcherInstalled) return
  const authStore = useAuthStore()
  accountWatcherInstalled = true
  effectScope(true).run(() => watch(
    () => authStore.user?.id,
    () => {
      ++scopeGeneration
      inFlight.kb = null
      inFlight.agent = null
      loaded.kb = false
      loaded.agent = false
      favoritesByType.kb.value = []
      favoritesByType.agent.value = []
      // Eagerly refetch knowledge bases so any already-mounted list view sees
      // fresh data without a manual refresh.
      void fetchFavorites('kb')

      // 切换账号后触发重新计算，改用新账号的本地记录。
      bumpRecents()
    },
    { flush: 'sync' },
  ))
}

export interface UseResourcePinsResult {
  favorites: ComputedRef<PinEntry[]>
  recents: ComputedRef<PinEntry[]>
  isFavorite: (type: ResourceType, id: string) => boolean
  toggleFavorite: (type: ResourceType, id: string) => Promise<boolean>
  touchRecent: (type: ResourceType, id: string) => void
  removeRecent: (type: ResourceType, id: string) => void
  /** Force a refetch (e.g. after a debug-y state mismatch). */
  refresh: () => Promise<void>
}

export function useResourcePins(): UseResourcePinsResult {
  installAccountWatcher()

  // Lazy first load. Calling the composable always kicks off (or reuses)
  // the in-flight fetch for both types; the templates render with empty
  // arrays until data lands, which is fine because the counts default to
  // 0 and no view depends on a synchronous read.
  if (!loaded.kb) void fetchFavorites('kb')

  const favorites = computed<PinEntry[]>(() => {
    // Merge both type lists and sort by ts desc.
    return [...favoritesByType.kb.value, ...favoritesByType.agent.value].sort(
      (a, b) => b.ts - a.ts
    )
  })

  const recents = computed<PinEntry[]>(() => {
    // eslint-disable-next-line @typescript-eslint/no-unused-vars
    const _ = recentsRevision.value
    return readRecents().sort((a, b) => b.ts - a.ts)
  })

  const isFavorite = (type: ResourceType, id: string): boolean => {
    return favoritesByType[type].value.some((e) => e.id === id)
  }

  const toggleFavorite = async (type: ResourceType, id: string): Promise<boolean> => {
    const generation = scopeGeneration
    const list = favoritesByType[type].value
    const idx = list.findIndex((e) => e.id === id)
    // Optimistic update first so the star animation feels instant; on
    // network failure we roll back to the previous state. Errors are
    // swallowed here (logged + rollback) because callers wire this to a
    // click handler that can't surface a useful message — the rolled-back
    // UI itself is the error indication.
    if (idx >= 0) {
      const removed = list[idx]
      favoritesByType[type].value = list.filter((_, i) => i !== idx)
      try {
        await removeFavorite(type, id)
        return false
      } catch (err) {
        if (generation === scopeGeneration) {
          favoritesByType[type].value = [removed, ...favoritesByType[type].value]
        }
        console.warn('[useResourcePins] removeFavorite failed:', err)
        return true
      }
    }
    const optimistic: PinEntry = { type, id, ts: Date.now() }
    favoritesByType[type].value = [optimistic, ...list]
    try {
      await addFavorite(type, id)
      return true
    } catch (err) {
      if (generation === scopeGeneration) {
        favoritesByType[type].value = favoritesByType[type].value.filter((e) => e.id !== id)
      }
      console.warn('[useResourcePins] addFavorite failed:', err)
      return false
    }
  }

  const touchRecent = (type: ResourceType, id: string): void => {
    const list = readRecents()
    const idx = list.findIndex((e) => e.type === type && e.id === id)
    if (idx >= 0) list.splice(idx, 1)
    list.unshift({ type, id, ts: Date.now() })
    if (list.length > RECENTS_CAP) list.length = RECENTS_CAP
    writeRecents(list)
    bumpRecents()
  }

  const removeRecent = (type: ResourceType, id: string): void => {
    const list = readRecents()
    const next = list.filter((e) => !(e.type === type && e.id === id))
    if (next.length !== list.length) {
      writeRecents(next)
      bumpRecents()
    }
  }

  const refresh = async (): Promise<void> => {
    loaded.kb = false
    loaded.agent = false
    await fetchFavorites('kb')
  }

  return { favorites, recents, isFavorite, toggleFavorite, touchRecent, removeRecent, refresh }
}
