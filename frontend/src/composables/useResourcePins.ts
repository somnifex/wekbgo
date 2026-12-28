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

// 侧栏与总览共享同一份收藏状态，星标变化会同步显示。
const favoritesByType: Record<ResourceType, Ref<PinEntry[]>> = {
  kb: ref<PinEntry[]>([]),
  agent: ref<PinEntry[]>([]),
}
type FavoriteLoadState = 'idle' | 'loading' | 'ready' | 'error'
type FavoriteMutationResult =
  | { status: 'changed' | 'failed'; favorited: boolean }
  | { status: 'ignored' }

const loadState = ref<Record<ResourceType, FavoriteLoadState>>({ kb: 'idle', agent: 'idle' })
const pending = ref<Record<ResourceType, Set<string>>>({ kb: new Set(), agent: new Set() })
const inFlight: Record<ResourceType, Promise<void> | null> = { kb: null, agent: null }
let scopeGeneration = 0

// 本地存储没有响应性，写入后通过版本号让最近访问列表重新计算。
const recentsRevision = ref(0)
function bumpRecents() {
  recentsRevision.value++
}

if (typeof window !== 'undefined') {
  // Cross-tab sync for recents (localStorage event); favorites changes from
  // another tab are not propagated because the server is the source of
  // truth and a manual refresh will pull fresh state.
  window.addEventListener('storage', (e) => {
    if (e.key?.endsWith(`_${RECENTS_SUFFIX}`)) bumpRecents()
  })
}

async function fetchFavorites(type: ResourceType): Promise<void> {
  // 多个列表同时挂载时复用请求，写入期间跳过刷新，避免覆盖乐观更新。
  if (inFlight[type]) return inFlight[type]!
  if (pending.value[type].size) return
  loadState.value[type] = 'loading'
  const generation = scopeGeneration
  inFlight[type] = (async () => {
    try {
      const res = await listFavorites(type)
      if (generation !== scopeGeneration) return
      if (!res?.success) throw new Error('Failed to load favorites')
      const data = res.data ?? []
      favoritesByType[type].value = data.map((e) => ({
        type: e.resource_type,
        id: e.resource_id,
        ts: e.created_at ? new Date(e.created_at).getTime() : Date.now(),
      }))
      loadState.value[type] = 'ready'
    } catch (err) {
      if (generation !== scopeGeneration) return
      console.warn(`[useResourcePins] failed to load ${type} favorites:`, err)
      loadState.value[type] = 'error'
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
      loadState.value = { kb: 'idle', agent: 'idle' }
      pending.value = { kb: new Set(), agent: new Set() }
      favoritesByType.kb.value = []
      favoritesByType.agent.value = []
      // 切换账号时已挂载的列表不会重新初始化，需要主动加载新账号的收藏。
      if (authStore.user?.id) void fetchFavorites('kb')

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
  favoriteLoadState: ComputedRef<FavoriteLoadState>
  isFavoritePending: (type: ResourceType, id: string) => boolean
  toggleFavorite: (type: ResourceType, id: string) => Promise<FavoriteMutationResult>
  touchRecent: (type: ResourceType, id: string) => void
  removeRecent: (type: ResourceType, id: string) => void
  /** 刷新知识库收藏。写入期间跳过刷新。 */
  refresh: () => Promise<void>
}

export function useResourcePins(): UseResourcePinsResult {
  installAccountWatcher()

  const favoriteLoadState = computed(() => loadState.value.kb)
  if (favoriteLoadState.value === 'idle' && useAuthStore().user?.id) void fetchFavorites('kb')

  const favorites = computed<PinEntry[]>(() => {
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

  const isFavoritePending = (type: ResourceType, id: string) => pending.value[type].has(id)

  const toggleFavorite = async (type: ResourceType, id: string): Promise<FavoriteMutationResult> => {
    const generation = scopeGeneration
    if (type === 'agent' && loadState.value.agent !== 'ready') await fetchFavorites(type)
    if (generation !== scopeGeneration || loadState.value[type] !== 'ready' || isFavoritePending(type, id)) {
      return { status: 'ignored' }
    }
    const writes = pending.value[type]
    writes.add(id)
    const entries = favoritesByType[type]
    const previous = entries.value.find(e => e.id === id)
    entries.value = previous
      ? entries.value.filter(e => e.id !== id)
      : [{ type, id, ts: Date.now() }, ...entries.value]
    try {
      const res = await (previous ? removeFavorite(type, id) : addFavorite(type, id))
      if (generation !== scopeGeneration) return { status: 'ignored' }
      if (!res?.success) throw new Error('Failed to update favorites')
      return { status: 'changed', favorited: !previous }
    } catch (err) {
      if (generation !== scopeGeneration) return { status: 'ignored' }
      // 其他知识库也可能正在操作，只回滚本条。
      entries.value = previous ? [previous, ...entries.value] : entries.value.filter(e => e.id !== id)
      console.warn('[useResourcePins] update failed:', err)
      return { status: 'failed', favorited: !!previous }
    } finally {
      writes.delete(id)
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

  const refresh = () => fetchFavorites('kb')
  return { favorites, recents, isFavorite, toggleFavorite, touchRecent, removeRecent,
    favoriteLoadState, isFavoritePending, refresh }
}
