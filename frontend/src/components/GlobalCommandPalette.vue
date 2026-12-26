<template>
  <t-dialog v-model:visible="dialogVisible" :footer="false" :header="false" :close-btn="false" width="min(640px, calc(100vw - 24px))" top="10vh"
    attach="body" :close-on-esc="!settingsVisible && !editingScope" destroy-on-close class="cmdk-dialog" @close="handleClose" @opened="onDialogOpened">
    <div class="cmdk" @keydown="onKeyDown">
      <!-- Input row -->
      <div class="cmdk__input-row">
        <Search :size="18" class="cmdk__input-icon" aria-hidden="true" />
        <input ref="inputRef" :disabled="editingScope" v-model="query" type="text" class="cmdk__input"
          :placeholder="lockedKbId ? t('commandPalette.scope.placeholder') : t('commandPalette.placeholder')"
          autofocus spellcheck="false" :aria-label="t('commandPalette.placeholder')" />
        <span v-if="loading" class="cmdk__input-spinner">
          <t-loading size="small" />
        </span>
        <t-popup v-if="authStore.isSystemAdmin" v-model:visible="settingsVisible" trigger="click" placement="bottom-right"
          overlay-class-name="cmdk-settings-popup" :overlay-inner-style="{ padding: '0' }" :z-index="3100">
          <button type="button" class="cmdk__icon-btn" :class="{ active: settingsVisible }"
            :title="t('commandPalette.retrieval')" :aria-label="t('retrievalSettings.title')"
            aria-haspopup="dialog" :aria-expanded="settingsVisible">
            <Settings :size="16" aria-hidden="true" />
          </button>
          <template #content>
            <div class="cmdk-settings-popover" role="dialog" :aria-label="t('retrievalSettings.title')"
              @keydown.stop @keydown.esc.prevent="settingsVisible = false">
              <button type="button" class="cmdk__icon-btn cmdk-settings-popover__close"
                :aria-label="t('commandPalette.hotkey.esc')" @click="settingsVisible = false">
                <X :size="16" aria-hidden="true" />
              </button>
              <RetrievalSettings v-if="settingsVisible" />
            </div>
          </template>
        </t-popup>
        <button type="button" class="cmdk__icon-btn" :aria-label="t('commandPalette.hotkey.esc')" @click="handleClose">
          <X :size="16" aria-hidden="true" />
        </button>
      </div>
      <SearchScope v-model:editing="editingScope" :locked="!!lockedKbId" :rows="knowledgeBases"
        :selected="selectedIds" :loading="scopeLoading" :issue="scopeIssue"
        @apply="setSelection" @reload="reloadScope()" @done="inputRef?.focus()" />
      <div v-if="!editingScope" ref="scrollRef" class="cmdk__results">
        <!-- Empty idle state: recent + quick actions -->
        <template v-if="!query.trim()">
          <ResultGroup v-if="recentQueries.length" :label="t('commandPalette.group.recent')"
            :action="t('commandPalette.clearRecent')" @action="commandPaletteStore.clearRecent()">
            <ResultItem :modifier="modifierKey" v-for="(q, i) in recentQueries" :key="'r-' + q" icon-name="history"
              :index="flatIndexFor('recent', i)" :selected="selectedIndex === flatIndexFor('recent', i)"
              :shortcut="shortcutFor(flatIndexFor('recent', i))" :title="q" @primary="query = q"
              @hover="selectItemAt($event)" />
          </ResultGroup>

          <ResultGroup :label="t('commandPalette.group.quickActions')">
            <ResultItem :modifier="modifierKey" v-for="(c, i) in allCommands" :key="'cmd-' + c.id" :index="flatIndexFor('commands', i)"
              :selected="selectedIndex === flatIndexFor('commands', i)"
              :shortcut="shortcutFor(flatIndexFor('commands', i))" :icon-name="c.icon" :title="c.label" @primary="c.run"
              @hover="selectItemAt($event)" />
          </ResultGroup>
        </template>

        <!-- Active search results -->
        <template v-else>
          <!-- Chunks (per file) -->
          <ResultGroup v-if="isGroupVisible('chunks') && fileGroups.length" :label="t('commandPalette.group.chunks')"
            :count="totalChunks">
            <template v-for="(item, i) in flatChunkItems" :key="'c-' + item.file.knowledgeId + '-' + item.chunk.id">
              <ResultItem :modifier="modifierKey" :index="flatIndexFor('chunks', i)" :selected="selectedIndex === flatIndexFor('chunks', i)"
                :shortcut="shortcutFor(flatIndexFor('chunks', i))" icon-name="file"
                :badge="item.chunk.match_type === 'vector' ? t('commandPalette.match.vector') : t('commandPalette.match.keyword')"
                :badge-variant="item.chunk.match_type === 'vector' ? 'vector' : 'keyword'" :score="item.chunk.score"
                @primary="openChunk(item)" @hover="selectItemAt($event)">
                <template #title>
                  <span class="cmdk-chunk-title" :title="item.file.title">{{ item.file.title }}</span>
                  <span v-if="item.file.kbName" class="cmdk-chunk-kb" :title="item.file.kbName">{{ item.file.kbName }}</span>
                </template>
                <template #subtitle>
                  <span v-html="highlight(item.chunk.matched_content || item.chunk.content)" />
                </template>
              </ResultItem>
            </template>
          </ResultGroup>

          <!-- KB name matches -->
          <ResultGroup v-if="isGroupVisible('kbs') && kbMatches.length" :label="t('commandPalette.group.kbs')">
            <ResultItem :modifier="modifierKey" v-for="(kb, i) in kbMatches" :key="'k-' + kb.id" :index="flatIndexFor('kbs', i)"
              :selected="selectedIndex === flatIndexFor('kbs', i)" :shortcut="shortcutFor(flatIndexFor('kbs', i))"
              icon-name="folder" :title="kb.name" @primary="openKb(kb.id)" @hover="selectItemAt($event)" />
          </ResultGroup>

          <!-- Commands matching the query -->
          <ResultGroup v-if="isGroupVisible('commands') && filteredCommands.length"
            :label="t('commandPalette.group.commands')">
            <ResultItem :modifier="modifierKey" v-for="(c, i) in filteredCommands" :key="'fcmd-' + c.id" :index="flatIndexFor('commands', i)"
              :selected="selectedIndex === flatIndexFor('commands', i)"
              :shortcut="shortcutFor(flatIndexFor('commands', i))" :icon-name="c.icon" :title="c.label" @primary="c.run"
              @hover="selectItemAt($event)" />
          </ResultGroup>

          <div v-if="!loading && searchFailures.length" class="cmdk__search-error" role="alert">
            <p v-if="searchFailures.includes('knowledge')">{{ t('commandPalette.errors.knowledge') }}</p>
            <t-button variant="outline" size="small" @keydown.enter.exact.stop @click="retrySearch">
              {{ t('common.retry') }}
            </t-button>
          </div>

          <!-- No results -->
          <div v-if="!loading && !searchFailures.length && !hasAnyResults && hasSearched" class="cmdk__empty">
            <p>{{ t('commandPalette.empty.noResults') }}</p>
            <p>{{ lockedKbId ? t('commandPalette.empty.tryKeyword') : t('commandPalette.empty.tryScope') }}</p>
            <div v-if="authStore.isSystemAdmin" class="cmdk__empty-actions">
              <t-button variant="outline" size="small" @click="settingsVisible = true">
                <template #icon><Settings :size="14" aria-hidden="true" /></template>
                {{ t('commandPalette.empty.adjustRetrieval') }}
              </t-button>
            </div>
          </div>
        </template>
      </div>

      <!-- Hotkey footer -->
      <div v-if="!editingScope" class="cmdk__footer">
        <span class="cmdk__hotkey"><kbd>↑</kbd><kbd>↓</kbd> {{ t('commandPalette.hotkey.select') }}</span>
        <span class="cmdk__hotkey"><kbd>↵</kbd> {{ t('commandPalette.hotkey.enter') }}</span>
        <span class="cmdk__hotkey"><kbd>{{ modifierKey }}</kbd><kbd>1</kbd>-<kbd>9</kbd> {{ t('commandPalette.hotkey.cmdNumber')
          }}</span>
        <span class="cmdk__hotkey"><kbd>Esc</kbd> {{ t('commandPalette.hotkey.esc') }}</span>
      </div>
    </div>

  </t-dialog>
  <t-drawer v-if="sourceTarget" :visible="true" :header="t('chat.referenceSourceView')" :footer="false"
    size="min(960px, 100vw)" @close="sourceTarget = null">
    <ChatReferenceSourceView :target="sourceTarget" :active="true" @unavailable="openSourceDocument" />
  </t-drawer>
</template>

<script setup lang="ts">
import { computed, defineAsyncComponent, nextTick, onMounted, onUnmounted, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRoute, useRouter } from 'vue-router'
import { storeToRefs } from 'pinia'
import { useCommandPaletteStore } from '@/stores/commandPalette'
import { useAuthStore } from '@/stores/auth'
import { Search, Settings, X } from 'lucide-vue-next'
import { useChatResourcesStore } from '@/stores/chatResources'
import { useAssistantDataChange } from '@/utils/assistantDataChange'
import SearchScope from './GlobalCommandPalette/SearchScope.vue'
import { useCmdkSearch, type CmdkFileGroup, type CmdkChunk } from './GlobalCommandPalette/useSearch'
import { highlightText } from './GlobalCommandPalette/useHighlight'
import { buildCommands, filterCommands } from './GlobalCommandPalette/commands'
import ResultGroup from './GlobalCommandPalette/ResultGroup.vue'
import ResultItem from './GlobalCommandPalette/ResultItem.vue'
import RetrievalSettings from '@/views/settings/RetrievalSettings.vue'

import type { ReferenceSourceTarget } from '@/utils/referenceSources'

const ChatReferenceSourceView = defineAsyncComponent(() => import('./ChatReferenceSourceView.vue'))
const sourceTarget = ref<ReferenceSourceTarget | null>(null)
const { t } = useI18n()
const route = useRoute()
const router = useRouter()
const commandPaletteStore = useCommandPaletteStore()
const authStore = useAuthStore()
const { open, initialQuery, recentQueries } = storeToRefs(commandPaletteStore)
const CHUNK_LIMIT = 5
const modifierKey = typeof navigator !== 'undefined' && /Mac|iPhone|iPad/.test(navigator.platform) ? '⌘' : 'Ctrl'
const editingScope = ref(false)
const lockedKbId = computed(() => typeof route.params.kbId === 'string' ? route.params.kbId : '')
const {
  query, loading, hasSearched, searchFailures, retrySearch,
  fileGroups, kbMatches, totalChunks, knowledgeBases, selectedIds,
  setSelection, scopeIssue, scopeLoading, reloadScope,
} = useCmdkSearch({
  enabled: () => open.value,
  identity: () => authStore.currentUserId,
  lockedKbIds: () => lockedKbId.value ? [lockedKbId.value] : [],
})

const resources = useChatResourcesStore()
const refreshOpenScope = () => {
  if (open.value) void reloadScope(true)
}
// 建库、复制、删除和权限保存后，列表页会刷新共享快照。检索单独请求授权范围。
watch(() => resources.rawKnowledgeBases, (next, previous) => {
  if (previous?.length || next?.length === 0) refreshOpenScope()
}, { flush: 'sync' })
useAssistantDataChange(refreshOpenScope, { areas: ['knowledge_base', 'model'], debounceMs: 0 })

const settingsVisible = ref(false)
const inputRef = ref<HTMLInputElement | null>(null)
const scrollRef = ref<HTMLElement | null>(null)

// Selection is identity-based (by item key) rather than positional, so
// results arriving asynchronously (e.g. slow KB search) can't silently
// reassign the user's highlight to a different row. `selectedIndex` is
// derived: it's the current position of `selectedKey` in flatItems, or 0 if
// the selected item is gone.
const selectedKey = ref<string | null>(null)

// Proxy the store's `open` to t-dialog v-model.
const dialogVisible = computed<boolean>({
  get: () => open.value,
  set: (v) => {
    if (!v) handleClose()
  },
})

// Flatten visible items into one indexable list for keyboard nav.
interface FlatChunkItem { kind: 'chunk'; file: CmdkFileGroup; chunk: CmdkChunk }

const flatChunkItems = computed<FlatChunkItem[]>(() => {
  const out: FlatChunkItem[] = []
  for (const f of fileGroups.value) {
    for (const c of f.chunks) {
      out.push({ kind: 'chunk', file: f, chunk: c })
      if (out.length >= CHUNK_LIMIT) return out
    }
  }
  return out
})

const allCommands = computed(() => buildCommands({
  router, t, close: () => commandPaletteStore.closePalette(),
}))
const filteredCommands = computed(() => filterCommands(allCommands.value, query.value))

// Stable index layout — keep group order consistent so flatIndexFor is cheap.
// Groups always render in the same order; individual groups hide themselves
// when their backing list is empty, so users with nothing to show don't see
// empty headers.
const groupOrder = computed<readonly string[]>(() => {
  if (!query.value.trim()) {
    // Empty state: recents + full command list.
    return ['recent', 'commands'] as const
  }
  if (lockedKbId.value) {
    return ['chunks'] as const
  }
  return ['chunks', 'kbs', 'commands'] as const
})

const groupSizes = computed<Record<string, number>>(() => ({
  recent: recentQueries.value.length,
  commands: query.value.trim() ? filteredCommands.value.length : allCommands.value.length,
  chunks: flatChunkItems.value.length,
  kbs: kbMatches.value.length,
}))

const flatIndexFor = (group: string, localIndex: number): number => {
  let base = 0
  for (const g of groupOrder.value) {
    if (g === group) return base + localIndex
    base += groupSizes.value[g] || 0
  }
  return base + localIndex
}

/**
 * Unified flattened list driving keyboard nav, ⌘N shortcuts and the primary
 * action. Each entry carries a stable `key` (so selection survives async
 * result arrivals) plus a `run` callback. Order follows `groupOrder`.
 */
interface FlatItem {
  key: string
  group: string
  run: () => void
}

const flatItems = computed<FlatItem[]>(() => {
  const out: FlatItem[] = []
  for (const g of groupOrder.value) {
    if (g === 'recent') {
      recentQueries.value.forEach((q, i) => {
        out.push({
          key: `recent:${i}:${q}`,
          group: g,
          run: () => { query.value = q },
        })
      })
    } else if (g === 'commands') {
      const list = query.value.trim() ? filteredCommands.value : allCommands.value
      list.forEach((cmd) => {
        out.push({ key: `cmd:${cmd.id}`, group: g, run: () => cmd.run() })
      })
    } else if (g === 'chunks') {
      flatChunkItems.value.forEach((item) => {
        out.push({
          key: `chunk:${item.chunk.id}`,
          group: g,
          run: () => openChunk(item),
        })
      })
    } else if (g === 'kbs') {
      kbMatches.value.forEach((kb) => {
        out.push({ key: `kb:${kb.id}`, group: g, run: () => openKb(kb.id) })
      })
    }
  }
  return out
})

const totalItems = computed(() => flatItems.value.length)

/** Derived: position of the currently-selected item, or 0 if it no longer exists. */
const selectedIndex = computed<number>(() => {
  if (!selectedKey.value) return 0
  const idx = flatItems.value.findIndex((it) => it.key === selectedKey.value)
  return idx >= 0 ? idx : 0
})

const hasAnyResults = computed(() => {
  // "Any result" means at least one of the groups visible under the current
  // state has items. The empty-state message should only appear when the user
  // really has nothing to click on.
  for (const g of groupOrder.value) {
    if ((groupSizes.value[g] || 0) > 0) return true
  }
  return false
})

/** Whether a named group should be rendered under the current state. */
const isGroupVisible = (name: string): boolean => groupOrder.value.includes(name as never)

// ─── Navigation helpers ───

const primaryActionForSelected = () => {
  flatItems.value[selectedIndex.value]?.run()
}

const openChunk = (item: FlatChunkItem) => {
  commandPaletteStore.pushRecent(query.value)
  commandPaletteStore.closePalette()
  if (!item.file.kbId) return
  sourceTarget.value = {
    chunkId: item.chunk.id,
    knowledgeId: item.file.knowledgeId,
    knowledgeBaseId: item.file.kbId,
    title: item.file.title,
    content: item.chunk.content,
  }
}

const openSourceDocument = () => {
  const target = sourceTarget.value
  sourceTarget.value = null
  if (!target?.knowledgeBaseId) return
  const currentKbId = typeof route.params.kbId === 'string' ? route.params.kbId : ''
  // If the user is already on this KB page, router.push to the same path+query
  // is a no-op (vue-router dedupes identical navigations), so the document
  // auto-open logic never fires. Dispatch a global event that KnowledgeBase.vue
  // listens for instead; this also avoids reloading the KB list on every click.
  if (currentKbId === target.knowledgeBaseId) {
    window.dispatchEvent(
      new CustomEvent('wekbgo:open-knowledge', {
        detail: { kbId: target.knowledgeBaseId, knowledgeId: target.knowledgeId },
      }),
    )
    return
  }
  router.push({
    path: `/platform/knowledge-bases/${target.knowledgeBaseId}`,
    query: { knowledge_id: target.knowledgeId },
  })
}

const openKb = (kbId: string) => {
  commandPaletteStore.pushRecent(query.value)
  commandPaletteStore.closePalette()
  router.push(`/platform/knowledge-bases/${kbId}`)
}

const highlight = (text: string) => highlightText(text, query.value)

// ─── Keyboard navigation ───

const scrollSelectedIntoView = () => {
  nextTick(() => {
    const el = scrollRef.value?.querySelector<HTMLElement>(`[data-cmdk-index="${selectedIndex.value}"]`)
    el?.scrollIntoView({ block: 'nearest' })
  })
}

const moveSelection = (delta: number) => {
  const total = totalItems.value
  if (total === 0) return
  const next = (selectedIndex.value + delta + total) % total
  selectedKey.value = flatItems.value[next]?.key || null
  scrollSelectedIntoView()
}

const selectItemAt = (idx: number) => {
  const item = flatItems.value[idx]
  if (!item) return
  selectedKey.value = item.key
}

/**
 * Return the ⌘N shortcut digit for the item at the given flat index, or
 * undefined if it's past the 9th slot. The ResultItem renders a kbd hint
 * iff this is defined, which is the only cue the user has that ⌘1-9 works.
 */
const shortcutFor = (flatIndex: number): number | undefined => {
  if (flatIndex < 0 || flatIndex > 8) return undefined
  return flatIndex + 1
}

const onKeyDown = (e: KeyboardEvent) => {
  if (e.isComposing || e.keyCode === 229) return
  if (settingsVisible.value && e.key === 'Escape') {
    e.preventDefault()
    settingsVisible.value = false
    return
  }
  if (e.key === 'ArrowDown') {
    e.preventDefault()
    moveSelection(1)
  } else if (e.key === 'ArrowUp') {
    e.preventDefault()
    moveSelection(-1)
  } else if (
    (e.metaKey || e.ctrlKey) &&
    e.key >= '1' && e.key <= '9'
  ) {
    const n = parseInt(e.key, 10)
    const item = flatItems.value[n - 1]
    if (item) {
      e.preventDefault()
      item.run()
    }
  } else if (e.key === 'Enter') {
    if (e.metaKey || e.ctrlKey || e.altKey || e.shiftKey) {
      e.preventDefault()
      return
    }
    if ((e.target as Element | null)?.closest('button')) return
    e.preventDefault()
    primaryActionForSelected()
  } else if (e.key === 'Escape') {
    e.preventDefault()
    handleClose()
  }
}

const handleClose = () => {
  settingsVisible.value = false
  commandPaletteStore.closePalette()
}

// ─── Global ⌘K shortcut ───

const isEditingElement = (el: EventTarget | null): boolean => {
  if (!el) return false
  const node = el as HTMLElement
  const tag = (node.tagName || '').toUpperCase()
  if (tag === 'INPUT' || tag === 'TEXTAREA' || tag === 'SELECT') return true
  if (node.isContentEditable) return true
  return false
}

const onGlobalKey = (e: KeyboardEvent) => {
  const isCmd = e.metaKey || e.ctrlKey
  if (isCmd && e.key.toLowerCase() === 'k') {
    // Always allow ⌘K to open, even from an input.
    e.preventDefault()
    if (open.value) handleClose()
    else commandPaletteStore.openPalette('')
    return
  }
  // Plain "/" opens the palette when nothing is focused.
  if (e.key === '/' && !open.value && !isEditingElement(e.target)) {
    e.preventDefault()
    commandPaletteStore.openPalette('')
  }
}

// When the palette opens programmatically (from router redirect or elsewhere),
// sync the query and initialize scope. Focus is moved to the input by
// `onDialogOpened` once the dialog's enter animation has finished — doing it
// here in a plain `nextTick` is too early for t-dialog (the input may not be
// attached to the document yet, so `.focus()` silently no-ops).
watch(() => route.fullPath, () => { sourceTarget.value = null })

watch(open, (val) => {
  if (val) {
    sourceTarget.value = null
    query.value = initialQuery.value || ''
    selectedKey.value = null
  } else {
    query.value = ''
    settingsVisible.value = false
    editingScope.value = false
  }
})

watch(() => authStore.currentUserId, () => {
  sourceTarget.value = null
  if (open.value) handleClose()
}, { flush: 'sync' })

watch(() => authStore.isSystemAdmin, admin => {
  if (!admin) settingsVisible.value = false
})

const focusInputWithRetry = () => {
  const tryFocus = () => {
    const el = inputRef.value
    if (!el) return false
    el.focus()
    // Move cursor to end so an initialQuery is editable, not overwritten.
    if (typeof el.setSelectionRange === 'function' && el.value) {
      const len = el.value.length
      try { el.setSelectionRange(len, len) } catch { /* not all input types support this */ }
    }
    return document.activeElement === el
  }
  if (tryFocus()) return
  requestAnimationFrame(() => {
    if (tryFocus()) return
    setTimeout(tryFocus, 50)
  })
}

const onDialogOpened = () => {
  focusInputWithRetry()
}

onMounted(() => {
  window.addEventListener('keydown', onGlobalKey)
  window.addEventListener('focus', refreshOpenScope)
})

onUnmounted(() => {
  window.removeEventListener('keydown', onGlobalKey)
  window.removeEventListener('focus', refreshOpenScope)
})
</script>

<style lang="less" scoped>
.cmdk {
  display: flex;
  flex-direction: column;
  gap: 0;
  min-height: min(320px, 76dvh);
  max-height: 76dvh;
  overflow-y: auto;
}

.cmdk__input-row {
  display: flex;
  align-items: center;
  gap: 8px;
  padding: 12px 14px;
  border-bottom: 1px solid var(--td-component-stroke);
}

.cmdk__input-icon {
  color: var(--td-text-color-placeholder);
  font-size: var(--app-text-xl);
}

.cmdk__input {
  min-width: 0;
  flex: 1;
  border: none;
  outline: none;
  background: transparent;
  font-size: var(--app-text-lg);
  color: var(--td-text-color-primary);
  font-family: inherit;

  &::placeholder {
    color: var(--td-text-color-placeholder);
  }
}

.cmdk__input-spinner {
  display: flex;
  align-items: center;
}

.cmdk__icon-btn {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 32px;
  height: 32px;
  @media (pointer: coarse) { width: 44px; height: 44px; }
  border: none;
  border-radius: var(--app-radius-sm);
  background: transparent;
  color: var(--td-text-color-secondary);
  cursor: pointer;
  transition: background 0.1s;

  &:hover,
  &.active {
    background: var(--td-bg-color-secondarycontainer);
    color: var(--td-text-color-primary);
  }
}

.cmdk__results {
  flex: 1;
  min-height: 0;
  overflow-y: auto;
  padding: 6px 4px;
}

.cmdk__search-error {
  padding: 12px;
  color: var(--td-text-color-secondary);
  p { margin: 0 0 8px; }
}

.cmdk__empty {
  display: flex;
  flex-direction: column;
  align-items: center;
  gap: 12px;
  padding: 40px 20px 20px;
  color: var(--td-text-color-placeholder);
  font-size: var(--app-text-md);

  p {
    margin: 0;
  }
}

.cmdk__empty-actions {
  display: flex;
  gap: 8px;
}

.cmdk__footer {
  display: flex;
  gap: 16px;
  padding: 8px 14px;
  border-top: 1px solid var(--td-component-stroke);
  font-size: var(--app-text-xs);
  color: var(--td-text-color-placeholder);
  flex-wrap: wrap;
}

.cmdk__hotkey {
  display: inline-flex;
  align-items: center;
  gap: 4px;

  kbd {
    display: inline-block;
    padding: 1px 5px;
    min-width: 16px;
    font-size: var(--app-text-2xs);
    font-family: inherit;
    line-height: 14px;
    text-align: center;
    background: var(--td-bg-color-secondarycontainer);
    border: 1px solid var(--td-component-stroke);
    border-radius: 3px;
    color: var(--td-text-color-secondary);
  }
}

.cmdk-chunk-kb {
  min-width: 0;
  max-width: 35%;
  overflow: hidden;
  text-overflow: ellipsis;
  font-size: var(--app-text-xs);
  color: var(--td-text-color-placeholder);
  padding: 1px 6px;
  background: var(--td-bg-color-secondarycontainer);
  border-radius: 3px;
  font-weight: 400;
}

.cmdk-chunk-title {
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
}

.cmdk__icon-btn:focus-visible, .cmdk__input:focus-visible {
  outline: 2px solid var(--td-brand-color);
  outline-offset: 2px;
}
@media (max-width: 520px), (max-height: 580px) {
  .cmdk__footer { display: none; }
}
</style>

<style lang="less">
/* Unscoped overrides — dialog renders in teleport. */
.cmdk-dialog {
  .t-dialog__body {
    padding: 0;
  }

  .t-dialog {
    padding: 0;
    overflow: hidden;
  }
}

.cmdk-settings-popover {
  position: relative;
  width: min(420px, calc(100vw - 32px));
  max-height: min(680px, calc(100dvh - 140px));
  overflow-y: auto;
  overscroll-behavior: contain;
  box-sizing: border-box;
  padding: 12px 14px 14px;
  &__close { position: absolute; top: 12px; right: 12px; }
}
</style>

<style lang="less">
.cmdk-settings-popup .t-popup__content {
  border-radius: var(--app-radius-xl);
  background: var(--td-bg-color-container);
  border: 0.5px solid var(--td-component-stroke);
  box-shadow: 0 0 0 0.5px rgba(0, 0, 0, 0.03), 0 2px 4px rgba(0, 0, 0, 0.04), 0 8px 24px rgba(0, 0, 0, 0.1);
  overflow: hidden;
}
</style>
