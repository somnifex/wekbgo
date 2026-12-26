<template>
  <div v-if="collapsed" class="kb-sidebar-collapsed">
    <KBSwitcherDropdown
      :kb-list="switcherKbList"
      :current-kb-id="activeKbId"
      placement="right-top"
      @select="handleSwitcherSelect"
    >
      <button
        type="button"
        class="kb-collapsed-trigger"
        :class="{ 'is-active': isDetailRoute }"
        :title="t('menu.knowledgeBase')"
        :aria-label="t('menu.knowledgeBase')"
      >
        <Folder
          :size="16"
          aria-hidden="true"
        />
      </button>
    </KBSwitcherDropdown>
  </div>

  <div v-else class="kb-sidebar" role="navigation" :aria-label="t('menu.knowledgeBase')">
    <!-- 首次加载骨架 -->
    <div v-if="loading && !allKnowledgeBases.length" class="kb-sidebar-skeleton">
      <div class="kb-section-header">
        <span class="kb-section-title">{{ t('menu.knowledgeBase') }}</span>
      </div>
      <div v-for="n in 4" :key="n" class="kb-skeleton-row">
        <span class="kb-skeleton-icon" />
        <span class="kb-skeleton-bar" :style="{ width: `${64 + (n % 3) * 12}%` }" />
      </div>
    </div>

    <!-- 加载失败且无缓存 -->
    <div v-else-if="loadError && !allKnowledgeBases.length" class="kb-sidebar-state">
      <span class="kb-state-text">{{ t('knowledgeBase.getInfoFailed') }}</span>
      <button type="button" class="kb-retry-btn" @click="loadKnowledgeBases(true)">
        <RotateCw
          :size="13"
          aria-hidden="true"
        />
        <span>{{ t('common.retry') }}</span>
      </button>
    </div>

    <template v-else>
      <!-- 置顶分组 -->
      <section v-if="grouped.pinned.length" class="kb-section">
        <div class="kb-section-header">
          <span class="kb-section-title">{{ t('knowledgeList.sections.pinned') }}</span>
        </div>
        <div class="kb-list" role="list">
          <div
            v-for="kb in grouped.pinned"
            :key="kb.id"
            :ref="(el) => setRowRef(kb.id, el as HTMLElement | null)"
            class="kb-row"
            :class="{
              'is-active': isKbActive(kb.id),
              'is-menu-open': openMenuKbId === kb.id,
            }"
            role="listitem"
          >
            <button
              type="button"
              class="kb-row-main"
              :title="kb.name"
              @click="openKnowledgeBase(kb)"
            >
              <MessageCircleQuestion
                v-if="kb.type === 'faq'"
                class="kb-row-icon"
                :size="16"
                aria-hidden="true"
              />
              <Folder
                v-else
                class="kb-row-icon"
                :size="16"
                aria-hidden="true"
              />
              <span class="kb-row-name">{{ kb.name }}</span>
              <t-tooltip
                v-if="!isKbInitialized(kb) && canManageKb(kb)"
                :content="t('knowledgeBase.notInitialized')"
                placement="right"
              >
                <span class="kb-row-warning-dot" aria-hidden="true" />
              </t-tooltip>
            </button>

            <t-popup
              trigger="click"
              placement="right-top"
              overlay-class-name="card-more-popup"
              :visible="openMenuKbId === kb.id"
              @visible-change="(visible: boolean) => setMenuVisible(kb.id, visible)"
            >
              <template #content>
                <div class="popup-menu" @click.stop>
                  <div class="popup-menu-item" @click.stop="handleTogglePin(kb.id)">
                    <Pin
                      class="menu-icon"
                      :size="15"
                      :fill="kb.is_pinned ? 'currentColor' : 'none'"
                      aria-hidden="true"
                    />
                    <span>{{ kb.is_pinned ? t('knowledgeList.pin.unpin') : t('knowledgeList.pin.pin') }}</span>
                  </div>
                  <div
                    v-if="canManageKb(kb)"
                    class="popup-menu-item"
                    @click.stop="handleOpenSettings(kb.id)"
                  >
                    <Settings
                      class="menu-icon"
                      :size="15"
                      aria-hidden="true"
                    />
                    <span>{{ t('knowledgeBase.settings') }}</span>
                  </div>
                </div>
              </template>
              <button
                type="button"
                class="kb-row-more"
                :aria-label="t('common.more')"
                @click.stop
              >
                <Ellipsis
                  :size="15"
                  aria-hidden="true"
                />
              </button>
            </t-popup>
          </div>
        </div>
      </section>

      <!-- 知识库常规分组 -->
      <section class="kb-section">
        <div class="kb-section-header">
          <span class="kb-section-title">{{ t('menu.knowledgeBase') }}</span>
          <t-tooltip v-if="canCreateKb" :content="t('knowledgeList.create')" placement="top">
            <button
              type="button"
              class="kb-section-action"
              :aria-label="t('knowledgeList.create')"
              @click="openCreateKnowledgeBase('document')"
            >
              <Plus
                :size="14"
                aria-hidden="true"
              />
            </button>
          </t-tooltip>
        </div>

        <div v-if="grouped.regular.length" class="kb-list" role="list">
          <div
            v-for="kb in grouped.regular"
            :key="kb.id"
            :ref="(el) => setRowRef(kb.id, el as HTMLElement | null)"
            class="kb-row"
            :class="{
              'is-active': isKbActive(kb.id),
              'is-menu-open': openMenuKbId === kb.id,
            }"
            role="listitem"
          >
            <button
              type="button"
              class="kb-row-main"
              :title="kb.name"
              @click="openKnowledgeBase(kb)"
            >
              <MessageCircleQuestion
                v-if="kb.type === 'faq'"
                class="kb-row-icon"
                :size="16"
                aria-hidden="true"
              />
              <Folder
                v-else
                class="kb-row-icon"
                :size="16"
                aria-hidden="true"
              />
              <span class="kb-row-name">{{ kb.name }}</span>
              <t-tooltip
                v-if="!isKbInitialized(kb) && canManageKb(kb)"
                :content="t('knowledgeBase.notInitialized')"
                placement="right"
              >
                <span class="kb-row-warning-dot" aria-hidden="true" />
              </t-tooltip>
            </button>

            <t-popup
              trigger="click"
              placement="right-top"
              overlay-class-name="card-more-popup"
              :visible="openMenuKbId === kb.id"
              @visible-change="(visible: boolean) => setMenuVisible(kb.id, visible)"
            >
              <template #content>
                <div class="popup-menu" @click.stop>
                  <div class="popup-menu-item" @click.stop="handleTogglePin(kb.id)">
                    <Pin
                      class="menu-icon"
                      :size="15"
                      :fill="kb.is_pinned ? 'currentColor' : 'none'"
                      aria-hidden="true"
                    />
                    <span>{{ kb.is_pinned ? t('knowledgeList.pin.unpin') : t('knowledgeList.pin.pin') }}</span>
                  </div>
                  <div
                    v-if="canManageKb(kb)"
                    class="popup-menu-item"
                    @click.stop="handleOpenSettings(kb.id)"
                  >
                    <Settings
                      class="menu-icon"
                      :size="15"
                      aria-hidden="true"
                    />
                    <span>{{ t('knowledgeBase.settings') }}</span>
                  </div>
                </div>
              </template>
              <button
                type="button"
                class="kb-row-more"
                :aria-label="t('common.more')"
                @click.stop
              >
                <Ellipsis
                  :size="15"
                  aria-hidden="true"
                />
              </button>
            </t-popup>
          </div>
        </div>

        <div v-else-if="!grouped.pinned.length" class="kb-sidebar-empty">
          {{ t('common.noData') }}
        </div>
      </section>
    </template>
  </div>
</template>

<script setup lang="ts">
import { computed, nextTick, onMounted, ref, watch } from 'vue'
import { useRoute } from 'vue-router'
import { useI18n } from 'vue-i18n'
import {
  Ellipsis,
  Folder,
  MessageCircleQuestion,
  Pin,
  Plus,
  RotateCw,
  Settings,
} from 'lucide-vue-next'
import KBSwitcherDropdown from '@/components/KBSwitcherDropdown.vue'
import { useAuthStore } from '@/stores/auth'
import { useChatResourcesStore } from '@/stores/chatResources'
import { useUIStore } from '@/stores/ui'
import {
  canManageKb,
  isKbInitialized,
  splitSidebarKnowledgeBases,
  useKnowledgeBaseActions,
  type KnowledgeBaseSummary,
} from '@/composables/useKnowledgeBaseActions'

const props = defineProps<{
  collapsed: boolean
}>()

const route = useRoute()
const { t } = useI18n()
const authStore = useAuthStore()
const chatResources = useChatResourcesStore()
const uiStore = useUIStore()
const { canCreateKb, openKnowledgeBase, openCreateKnowledgeBase, togglePin } = useKnowledgeBaseActions()

const loading = ref(false)
const loadError = ref(false)
const openMenuKbId = ref<string | null>(null)
const rowRefs = new Map<string, HTMLElement>()

const allKnowledgeBases = computed<KnowledgeBaseSummary[]>(() =>
  (chatResources.rawKnowledgeBases || []).map((item: any) => ({
    ...item,
    id: String(item.id),
    name: item.name || '',
    type: item.type || 'document',
  })),
)

const grouped = computed(() => splitSidebarKnowledgeBases(allKnowledgeBases.value))

const switcherKbList = computed(() =>
  allKnowledgeBases.value.map((kb) => ({
    id: kb.id,
    name: kb.name,
    type: kb.type,
  })),
)

const isDetailRoute = computed(() => route.name === 'knowledgeBaseDetail')

const activeKbId = computed(() =>
  isDetailRoute.value ? String((route.params as Record<string, unknown>)?.kbId || '') : '',
)

const isKbActive = (kbId: string) => isDetailRoute.value && activeKbId.value === kbId

const setRowRef = (kbId: string, el: HTMLElement | null) => {
  if (el) rowRefs.set(kbId, el)
  else rowRefs.delete(kbId)
}

const setMenuVisible = (kbId: string, visible: boolean) => {
  if (visible) openMenuKbId.value = kbId
  else if (openMenuKbId.value === kbId) openMenuKbId.value = null
}

const handleTogglePin = async (kbId: string) => {
  openMenuKbId.value = null
  await togglePin(kbId)
}

const handleOpenSettings = (kbId: string) => {
  openMenuKbId.value = null
  uiStore.openKBSettings(kbId)
}

const handleSwitcherSelect = (kbId: string) => {
  const kb = allKnowledgeBases.value.find((item) => item.id === kbId)
  if (kb) openKnowledgeBase(kb)
}

const loadKnowledgeBases = async (force = false) => {
  loading.value = true
  loadError.value = false
  try {
    await chatResources.ensureKnowledgeBases(force)
  } catch (error) {
    console.error('Failed to load sidebar knowledge bases:', error)
    loadError.value = true
  } finally {
    loading.value = false
  }
}

const scrollActiveIntoView = () => {
  if (props.collapsed || !activeKbId.value) return
  nextTick(() => {
    rowRefs.get(activeKbId.value)?.scrollIntoView({ block: 'nearest' })
  })
}

watch(activeKbId, () => {
  scrollActiveIntoView()
})

watch(
  () => props.collapsed,
  (collapsed) => {
    if (collapsed) openMenuKbId.value = null
    else scrollActiveIntoView()
  },
)

onMounted(() => {
  void loadKnowledgeBases()
  void authStore.ensureIAMSummary().catch(() => {})
  scrollActiveIntoView()
})
</script>

<style lang="less" scoped>
.kb-sidebar-collapsed {
  display: flex;
  flex-direction: column;
  align-items: center;
}

.kb-collapsed-trigger {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 32px;
  height: 32px;
  margin: 0 auto 6px;
  padding: 0;
  border: none;
  border-radius: var(--app-radius-sm);
  background: transparent;
  color: var(--td-text-color-secondary);
  cursor: pointer;
  transition: background-color var(--app-motion-base) ease, color var(--app-motion-base) ease;

  &:hover {
    background: var(--td-bg-color-container-hover);
    color: var(--td-text-color-primary);
  }

  &.is-active {
    background: var(--td-brand-color-light);
    color: var(--td-brand-color);
  }
}

.kb-sidebar {
  display: flex;
  flex-direction: column;
  gap: 8px;
  padding-top: 8px;
  min-width: 0;
}

.kb-section {
  display: flex;
  flex-direction: column;
  min-width: 0;
}

.kb-section-header {
  display: flex;
  align-items: center;
  justify-content: space-between;
  height: 28px;
  padding: 0 4px 0 var(--sidebar-inset-x, 10px);
  user-select: none;
}

.kb-section-title {
  font-family: var(--app-font-family);
  font-size: var(--app-text-xs, 12px);
  font-weight: 500;
  line-height: 16px;
  color: var(--td-text-color-secondary);
  letter-spacing: 0.01em;
}

.kb-section-action {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 24px;
  height: 24px;
  padding: 0;
  border: none;
  border-radius: var(--app-radius-xs);
  background: transparent;
  color: var(--td-text-color-secondary);
  cursor: pointer;
  transition: background-color var(--app-motion-fast) ease, color var(--app-motion-fast) ease;

  &:hover {
    background: var(--td-bg-color-container-hover);
    color: var(--td-text-color-primary);
  }
}

.kb-list {
  display: flex;
  flex-direction: column;
  gap: 1px;
  min-width: 0;
}

.kb-row {
  position: relative;
  display: flex;
  align-items: center;
  height: 34px;
  padding: 0 4px 0 var(--sidebar-inset-x, 10px);
  border-radius: var(--app-radius-xs);
  color: var(--td-text-color-primary);
  transition: background-color var(--app-motion-fast) ease, color var(--app-motion-fast) ease;
  min-width: 0;

  &:hover,
  &.is-menu-open {
    background: var(--td-bg-color-container-hover);

    .kb-row-more {
      opacity: 1;
      pointer-events: auto;
    }
  }

  &:focus-within {
    .kb-row-more {
      opacity: 1;
      pointer-events: auto;
    }
  }

  &.is-active {
    background: var(--td-brand-color-light);
    color: var(--td-brand-color);

    .kb-row-icon,
    .kb-row-name {
      color: var(--td-brand-color);
    }

    .kb-row-name {
      font-weight: 500;
    }
  }
}

.kb-row-main {
  display: flex;
  align-items: center;
  gap: var(--sidebar-icon-gap, 8px);
  flex: 1 1 auto;
  min-width: 0;
  height: 100%;
  padding: 0;
  border: none;
  background: transparent;
  color: inherit;
  text-align: left;
  cursor: pointer;
}

.kb-row-icon {
  flex: 0 0 auto;
  color: var(--td-text-color-secondary);
  transition: color var(--app-motion-fast) ease;
}

.kb-row-name {
  flex: 1 1 auto;
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  font-family: var(--app-font-family);
  font-size: var(--app-text-base);
  font-weight: 400;
  line-height: 20px;
}

.kb-row-warning-dot {
  flex: 0 0 auto;
  width: 6px;
  height: 6px;
  border-radius: 50%;
  background: var(--td-warning-color);
  margin-right: 2px;
}

.kb-row-more {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  flex: 0 0 auto;
  width: 24px;
  height: 24px;
  padding: 0;
  border: none;
  border-radius: var(--app-radius-xs);
  background: transparent;
  color: var(--td-text-color-secondary);
  cursor: pointer;
  opacity: 0;
  pointer-events: none;
  transition: opacity var(--app-motion-fast) ease, background-color var(--app-motion-fast) ease, color var(--app-motion-fast) ease;

  &:hover {
    background: var(--td-bg-color-container-active);
    color: var(--td-text-color-primary);
  }
}

.kb-sidebar-skeleton {
  display: flex;
  flex-direction: column;
  gap: 2px;
}

.kb-skeleton-row {
  display: flex;
  align-items: center;
  gap: 8px;
  height: 34px;
  padding: 0 10px;
}

.kb-skeleton-icon {
  width: 16px;
  height: 16px;
  border-radius: 4px;
  background: var(--td-bg-color-secondarycontainer);
  flex-shrink: 0;
}

.kb-skeleton-bar {
  height: 12px;
  border-radius: 4px;
  background: var(--td-bg-color-secondarycontainer);
}

.kb-sidebar-state {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
  padding: 8px var(--sidebar-inset-x, 10px);
}

.kb-state-text {
  font-size: var(--app-text-sm);
  color: var(--td-text-color-secondary);
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.kb-retry-btn {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  flex-shrink: 0;
  padding: 4px 8px;
  border: 1px solid var(--td-component-stroke);
  border-radius: var(--app-radius-xs);
  background: transparent;
  color: var(--td-text-color-primary);
  font-size: var(--app-text-xs, 12px);
  cursor: pointer;

  &:hover {
    background: var(--td-bg-color-container-hover);
  }
}

.kb-sidebar-empty {
  padding: 6px var(--sidebar-inset-x, 10px);
  font-size: var(--app-text-sm);
  color: var(--td-text-color-placeholder);
}
</style>
