<template>
  <SettingsModalShell :visible="visible" :title="$t('general.settings')" overlay-class="all-settings-overlay"
    @close="modalShell.requestClose">
    <template #nav>
      <template v-for="group in navGroups" :key="group.key">
        <div class="nav-group-title">{{ group.label }}</div>
        <template v-for="item in group.items" :key="item.key">
          <div :class="['nav-item', {
            'active': currentSection === item.key,
            'has-submenu': item.children && item.children.length > 0,
            'expanded': expandedMenus.includes(item.key)
          }]" role="button" tabindex="0" @click="handleNavClick(item)"
            @keydown.enter.prevent="handleNavClick(item)" @keydown.space.prevent="handleNavClick(item)">
            <component :is="item.icon" :size="17" class="nav-icon" aria-hidden="true" />
            <span class="nav-label">{{ item.label }}</span>
            <component v-if="item.children?.length" :is="expandedMenus.includes(item.key) ? ChevronDown : ChevronRight" class="expand-icon" :size="16" />
          </div>

          <!-- 子菜单 -->
          <Transition name="submenu">
            <div v-if="item.children && expandedMenus.includes(item.key)" class="submenu">
              <div v-for="(child, childIndex) in item.children" :key="childIndex"
                :class="['submenu-item', { 'active': currentSubSection === child.key }]"
                @click.stop="handleSubMenuClick(item.key, child.key)">
                <span class="submenu-label">{{ child.label }}</span>
              </div>
            </div>
          </Transition>
        </template>
      </template>
    </template>
    <div class="content-wrapper" :class="{
      'content-wrapper--resource-list': ['models', 'mymemory', 'platform-api-keys', 'service-accounts', 'iam-roles', 'model-catalog', 'sandbox'].includes(currentSection),
      'content-wrapper--full': SYSTEM_ADMIN_SECTIONS.has(currentSection) || IAM_SECTIONS.has(currentSection) || isIntegrationSection(currentSection),
    }">
      <!-- 角色不允许访问当前 section（直接访问链接或角色降级）—— 优先于具体 section 渲染。
           正常导航走 navItems filter 不会到这里，但 watch(navItems) 的 fallback 会在角色降级
           的瞬间触发；这一段做兜底兼容旧 URL。 -->
      <div v-if="!navItems.some(item => item.key === currentSection)" class="section role-denied">
        <div class="role-denied-icon">
          <Lock :size="48" />
        </div>
        <div class="role-denied-title">{{ $t('settings.roleDenied.title') }}</div>
        <div class="role-denied-desc">{{ $t('settings.roleDenied.desc') }}</div>
      </div>
      <template v-else>
        <!-- 常规设置 -->
        <div v-if="currentSection === 'general'" class="section">
          <GeneralSettings />
        </div>

        <!-- 模型配置 -->
        <div v-if="currentSection === 'models'" class="section">
          <ModelSettings />
        </div>
        <div v-if="currentSection === 'model-channels'" class="section">
          <ModelChannelSettings />
        </div>

        <!-- 默认配置（系统默认模型） -->
        <div v-if="currentSection === 'defaults'" class="section">
          <DefaultSettings />
        </div>

        <!-- 向量数据库引擎 -->
        <div v-if="currentSection === 'vectorstore'" class="section">
          <VectorStoreSettings />
        </div>

        <!-- 解析引擎 -->
        <div v-if="currentSection === 'parser'" class="section">
          <ParserEngineSettings />
        </div>

        <!-- 存储引擎 -->
        <div v-if="currentSection === 'storage'" class="section">
          <StorageBackendSettings />
        </div>

        <!-- 系统信息 -->
        <div v-if="currentSection === 'system' && authStore.isSystemAdmin" class="section">
          <SystemInfo />
        </div>

        <!-- 系统管理员可见的全局运行时设置 -->
        <div v-if="currentSection === 'system-global'" class="section">
          <SystemSettings />
        </div>

        <div v-if="currentSection === 'model-catalog'" class="section">
          <ModelCatalog />
        </div>

        <!-- 系统管理员可见的任务队列运行状态 -->
        <div v-if="currentSection === 'runtime-queues'" class="section">
          <RuntimeQueues />
        </div>

        <div v-if="currentSection === 'platform-api-keys'" class="section">
          <PlatformAPIKeys />
        </div>

        <div v-if="currentSection === 'service-accounts'" class="section">
          <ServiceAccounts />
        </div>

        <div v-if="currentSection === 'iam-roles'" class="section">
          <RoleManagement />
        </div>

        <div v-if="currentSection === 'iam-audit-log'" class="section">
          <IAMAuditLog />
        </div>

        <div v-if="currentSection === 'system-audit-log'" class="section">
          <SystemAuditLog />
        </div>

        <!-- 用户信息（账户基础信息：ID / 用户名 / 邮箱 / 注册时间）。
           用户的基本信息不该跟 owner 权限绑定。 -->
        <div v-if="currentSection === 'userprofile'" class="section">
          <UserProfile />
        </div>

        <!-- 发布集成 -->
        <div v-if="isIntegrationSection(currentSection)" class="section">
          <IntegrationSettingsSection :tab="integrationTabFromSection(currentSection)" />
        </div>
      </template>
    </div>
  </SettingsModalShell>
</template>

<script setup lang="ts">
import {
  Bot, ChevronDown, ChevronRight, Cloud, Database, FileSearch, History, Info, KeyRound, Layers,
  Library, ListChecks, Lock, Server, Settings, Shield, ShieldCheck, SlidersHorizontal, UserRound, Wrench,
  type LucideIcon,
} from 'lucide-vue-next'
import { ref, computed, watch, onMounted, onUnmounted, nextTick } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import type { LocationQueryRaw } from 'vue-router'
import { useUIStore } from '@/stores/ui'
import { useAuthStore } from '@/stores/auth'
import { useDeploymentCapabilitiesStore } from '@/stores/deploymentCapabilities'
import { useI18n } from 'vue-i18n'
import { MessagePlugin } from 'tdesign-vue-next'
import { useModalShell } from '@/composables/useModalShell'
import SettingsModalShell from '@/components/SettingsModalShell.vue'
import SystemInfo from './SystemInfo.vue'
import UserProfile from './UserProfile.vue'
import GeneralSettings from './GeneralSettings.vue'
import ModelSettings from './ModelSettings.vue'
import ModelChannelSettings from './ModelChannelSettings.vue'
import ModelCatalog from '../system/ModelCatalog.vue'
import DefaultSettings from './DefaultSettings.vue'
import VectorStoreSettings from './VectorStoreSettings.vue'
import ParserEngineSettings from './ParserEngineSettings.vue'
import StorageBackendSettings from './StorageBackendSettings.vue'
import SystemSettings from '@/views/system/SystemSettings.vue'
import RuntimeQueues from '@/views/system/RuntimeQueues.vue'
import PlatformAPIKeys from '@/views/system/PlatformAPIKeys.vue'
import ServiceAccounts from '@/views/system/ServiceAccounts.vue'
import SystemAuditLog from '@/views/system/SystemAuditLog.vue'
import RoleManagement from '@/views/iam/RoleManagement.vue'
import IAMAuditLog from '@/views/iam/IAMAuditLog.vue'
import IntegrationSettingsSection from '@/views/integrations/IntegrationSettingsSection.vue'
import {
  INTEGRATION_PREVIEW_ITEMS,
  INTEGRATION_TAB_CAPABILITY,
} from '@/config/integrations'
import {
  IAM_SETTINGS_SECTIONS,
  SYSTEM_ADMIN_SETTINGS_SECTIONS,
} from '@/config/settingsAccess'
import { SETTINGS_SECTION_CAPABILITY } from '@/config/deploymentCapabilities'
import { isToolboxSection, toolboxLocation } from '@/config/toolbox'
import {
  buildSettingsRouteQuery,
  integrationSectionKey,
  integrationTabFromSection,
  isIntegrationSection,
  settingsQueryUnchanged,
} from '@/config/settingsRoute'

const route = useRoute()
const router = useRouter()
const uiStore = useUIStore()
const authStore = useAuthStore()
const deploymentCapabilities = useDeploymentCapabilitiesStore()
const { t } = useI18n()

const currentSection = ref<string>('general')
const currentSubSection = ref<string>('')
const expandedMenus = ref<string[]>([])

type NavItem = {
  key: string
  icon: LucideIcon
  label: string
  children?: Array<{ key: string; label: string }>
}

type NavGroup = {
  key: string
  label: string
  items: NavItem[]
}

const SYSTEM_ADMIN_SECTIONS = SYSTEM_ADMIN_SETTINGS_SECTIONS
const IAM_SECTIONS = IAM_SETTINGS_SECTIONS

const syncSettingsRoute = (sectionKey: string) => {
  if (route.path !== '/platform/settings') return
  const query = buildSettingsRouteQuery(sectionKey, route.query)
  if (settingsQueryUnchanged(route.query, query)) return
  void router.replace({
    path: '/platform/settings',
    query: query as LocationQueryRaw,
  })
}

const isSectionSupported = (key: string): boolean => {
  if (isIntegrationSection(key)) {
    return deploymentCapabilities.isSupported(
      INTEGRATION_TAB_CAPABILITY[integrationTabFromSection(key)],
    )
  }
  return deploymentCapabilities.isSupported(SETTINGS_SECTION_CAPABILITY[key])
}

const canSeeSection = (key: string): boolean => {
  if (SYSTEM_ADMIN_SECTIONS.has(key)) return authStore.isSystemAdmin
  if (IAM_SECTIONS.has(key)) {
    const action = key === 'iam-roles' ? 'iam.role.read' : 'iam.audit.read'
    return authStore.isSystemAdmin || !!authStore.iamSummary?.allowed_actions.includes(action)
  }
  return true
}

const registeredItems = computed(() => {
  const integrationItems: NavItem[] = INTEGRATION_PREVIEW_ITEMS.map((item) => ({
    key: integrationSectionKey(item.key),
    icon: item.key === 'api' ? KeyRound : Wrench,
    label: t(`integrations.tabs.${item.key}`),
  }))
  const all: NavItem[] = [
    { key: 'general', icon: Settings, label: t('general.title') },
    { key: 'models', icon: Layers, label: t('settings.modelManagement') },
    { key: 'model-channels', icon: Cloud, label: t('modelChannels.title') },
    { key: 'defaults', icon: SlidersHorizontal, label: t('defaultSettings.title') },
    { key: 'vectorstore', icon: Database, label: t('settings.vectorStoreEngine') },
    { key: 'parser', icon: FileSearch, label: t('settings.parserEngine') },
    { key: 'storage', icon: Cloud, label: t('settings.storageEngine') },
    { key: 'system', icon: Info, label: t('settings.versionInfo') },
    { key: 'system-global', icon: Server, label: t('settings.system') },
    { key: 'model-catalog', icon: Library, label: t('modelCatalog.title') },
    { key: 'runtime-queues', icon: ListChecks, label: t('settings.taskQueue') },
    { key: 'platform-api-keys', icon: ShieldCheck, label: t('platformApiKeys.title') },
    { key: 'service-accounts', icon: Bot, label: t('serviceAccounts.title') },
    { key: 'iam-roles', icon: Shield, label: t('iam.roles.title') },
    { key: 'iam-audit-log', icon: History, label: t('iam.audit.title') },
    { key: 'system-audit-log', icon: History, label: t('system.globalSettings.audit.tabLabel') },
    { key: 'userprofile', icon: UserRound, label: t('userProfile.title') },
    ...integrationItems,
  ]
  return all
})
const navItems = computed(() => registeredItems.value.filter(it => canSeeSection(it.key) && isSectionSupported(it.key)))

const navGroups = computed<NavGroup[]>(() => {
  const itemMap = new Map(navItems.value.map((item) => [item.key, item]))
  const pickItems = (keys: string[]) => keys.map((key) => itemMap.get(key)).filter(Boolean) as NavItem[]
  return [
    {
      key: 'account',
      label: t('settings.navGroups.account'),
      items: pickItems(['general', 'userprofile']),
    },
    {
      key: 'models_runtime',
      label: t('settings.navGroups.modelsRuntime'),
      items: pickItems(['model-channels', 'models', 'defaults']),
    },
    {
      key: 'integrations',
      label: t('integrations.title'),
      items: pickItems(INTEGRATION_PREVIEW_ITEMS.map((item) => integrationSectionKey(item.key))),
    },
    {
      key: 'data_extensions',
      label: t('settings.navGroups.dataExtensions'),
      items: pickItems([
        'vectorstore',
        'parser',
        'storage',
      ]),
    },
    {
      key: 'iam',
      label: t('settings.navGroups.iam'),
      items: pickItems(['iam-roles', 'iam-audit-log']),
    },
    {
      key: 'system_administration',
      label: t('settings.navGroups.systemAdministration'),
      items: pickItems(['system-global', 'model-catalog', 'runtime-queues', 'platform-api-keys', 'service-accounts', 'system-audit-log']),
    },
    {
      key: 'platform',
      label: t('settings.navGroups.platform'),
      items: pickItems(['system']),
    },
  ].filter((group) => group.items.length > 0)
})

// 导航项点击处理
const handleNavClick = (item: any) => {
  if (item.children && item.children.length > 0) {
    // 有子菜单，切换展开状态
    const index = expandedMenus.value.indexOf(item.key)
    if (index > -1) {
      expandedMenus.value.splice(index, 1)
    } else {
      expandedMenus.value.push(item.key)
    }
    currentSubSection.value = item.children[0].key
  } else {
    currentSubSection.value = ''
  }

  // 切换到对应页面，并同步 URL 为 ?section=<navKey>（含 integration-api）。
  // 否则从其它 section 点进来时 query 不变，路由监听会把内容拉回去。
  currentSection.value = item.key
  syncSettingsRoute(item.key)
}

// 子菜单点击处理
const handleSubMenuClick = (parentKey: string, childKey: string) => {
  currentSection.value = parentKey
  currentSubSection.value = childKey

  // 滚动到对应的模型类型区域
  setTimeout(() => {
    const element = document.querySelector(`[data-model-type="${childKey}"]`)
    if (element) {
      element.scrollIntoView({ behavior: 'smooth', block: 'start' })
    }
  }, 100)
}

// 控制弹窗显示
const visible = computed(() => {
  return route.path === '/platform/settings' || uiStore.showSettingsModal
})


// 关闭弹窗
const handleClose = () => {
  // Blur before unmount so TDesign textarea autosize won't run on a detached node.
  if (document.activeElement instanceof HTMLElement) {
    document.activeElement.blur()
  }
  uiStore.closeSettings()
  // Only go back when Vue Router knows the previous route is inside the app.
  if (route.path === '/platform/settings') {
    const sec = route.query.section
    if (sec === 'model-catalog' || sec === 'system-global' || sec === 'runtime-queues' || sec === 'platform-api-keys' || sec === 'service-accounts' || sec === 'iam-roles' || sec === 'iam-audit-log' || sec === 'system-audit-log') {
      router.push('/platform/knowledge-bases')
    } else {
      const back = router.options.history.state.back
      if (typeof back === 'string' && back.startsWith('/platform/')) {
        router.back()
      } else {
        router.push('/platform/knowledge-bases')
      }
    }
  }
}

// Existing in-product shortcuts can still call openSettings; moved tools
// always navigate to the toolbox, with the requested sandbox selection intact.
const redirectToToolbox = (section: string, subSection?: string | null) => {
  if (!isToolboxSection(section)) return false
  uiStore.closeSettings()
  void router.push(toolboxLocation(section, subSection || undefined))
  return true
}

function selectSection(requested: unknown, subsection?: string | null) {
  if (!authStore.user || !visible.value) return
  const key = typeof requested === 'string' ? requested : ''
  const item = navItems.value.find(item => item.key === key)
  if (!item && registeredItems.value.some(item => item.key === key)) {
    MessagePlugin.warning(t(canSeeSection(key) ? 'settings.capabilityUnavailable' : 'settings.roleDenied.title'))
  }
  const next = item ?? navItems.value[0]
  if (!next) {
    uiStore.closeSettings()
    void router.replace('/platform/knowledge-bases')
    return
  }
  currentSection.value = next.key
  currentSubSection.value = ''
  if (next.children?.length) {
    if (!expandedMenus.value.includes(next.key)) expandedMenus.value.push(next.key)
    currentSubSection.value = subsection || next.children[0].key
  }
  syncSettingsRoute(next.key)
}

watch(() => [visible.value, route.path, route.query.section, authStore.currentUserId, authStore.canAccessIAM, deploymentCapabilities.loaded] as const,
  async ([open, path, section], previous, onCleanup) => {
    if (!open) return
    let current = true
    onCleanup(() => { current = false })
    if (!previous?.[0]) await authStore.refreshIAMSummary()
    else await authStore.ensureIAMSummary()
    if (!current) return
    selectSection(path === '/platform/settings' ? section : uiStore.settingsInitialSection, uiStore.settingsInitialSubSection)
  }, { immediate: true })

watch(() => uiStore.settingsInitialSection, (normalizedSection) => {
  if (!normalizedSection || !visible.value) return
  if (redirectToToolbox(normalizedSection, uiStore.settingsInitialSubSection)) return
  selectSection(normalizedSection, uiStore.settingsInitialSubSection)
})

watch(navItems, (items) => {
  if (visible.value && !items.some(item => item.key === currentSection.value)) selectSection(currentSection.value)
})

const modalShell = useModalShell({
  visible: () => visible.value,
  close: handleClose,
})

// 处理快捷导航事件
const handleSettingsNav = (e: CustomEvent) => {
  const { section, subsection } = e.detail
  if (!section) return
  const normalizedSection = section
  if (redirectToToolbox(normalizedSection, subsection)) return
  selectSection(normalizedSection, subsection)
}

onMounted(() => {
  window.addEventListener('settings-nav', handleSettingsNav as EventListener)
})

watch([currentSection, visible], async () => {
  if (visible.value && window.innerWidth <= 720) {
    await nextTick()
    document.querySelector('.all-settings-overlay .nav-item.active')?.scrollIntoView({ block: 'nearest', inline: 'nearest' })
  }
}, { immediate: true })

onUnmounted(() => {
  window.removeEventListener('settings-nav', handleSettingsNav as EventListener)
})
</script>

<style lang="less">
.settings-modal-shell.all-settings-overlay > .settings-modal {
  max-width: 1280px;
  height: 900px;
}

@media (max-width: 720px) {
  .settings-modal-shell.settings-overlay.all-settings-overlay {
    padding: 8px;
    .settings-modal { max-height: calc(100dvh - 16px); }
    .settings-container { flex-direction: column; }
    .settings-sidebar { width: 100%; border: 0; border-bottom: 1px solid var(--td-component-stroke); }
    .settings-nav { flex: none; display: flex; gap: 4px; overflow-x: auto; padding: 4px 8px; }
    .nav-group-title { display: none; }
    .nav-item { flex: none; min-height: 40px; white-space: nowrap; margin: 0; }
    .close-btn { top: 8px; right: 8px; width: 40px; height: 40px; }
    .content-wrapper { padding: 18px 16px; }
    .setting-row { flex-wrap: wrap; gap: 8px; }
    .setting-info, .setting-control { min-width: 0; max-width: 100%; }
  }
}

</style>

<style lang="less" scoped>
.expand-icon {
  margin-left: 4px;
  font-size: var(--app-text-base);
  transition: transform var(--app-motion-base) ease;
}

/* 子菜单 */
.submenu {
  margin-left: 28px;
  margin-bottom: 3px;
  overflow: hidden;
}

.submenu-item {
  padding: 5px 12px;
  margin-bottom: 2px;
  border-radius: var(--app-radius-xs);
  cursor: pointer;
  color: var(--td-text-color-primary);
  font-size: var(--app-text-md);
  transition: all var(--app-motion-base) ease;
  user-select: none;

  &:hover {
    background-color: var(--td-bg-color-container-hover);
    color: var(--td-text-color-primary);
  }

  &.active {
    background-color: var(--td-bg-color-secondarycontainer);
    color: var(--td-brand-color);
    font-weight: 500;
  }
}

.submenu-label {
  display: block;
}

/* 子菜单动画 */
.submenu-enter-active,
.submenu-leave-active {
  transition: all var(--app-motion-base) ease;
}

.submenu-enter-from {
  opacity: 0;
  max-height: 0;
}

.submenu-enter-to {
  opacity: 1;
  max-height: 300px;
}

.submenu-leave-from {
  opacity: 1;
  max-height: 300px;
}

.submenu-leave-to {
  opacity: 0;
  max-height: 0;
}

/* 右侧内容区域 */
.content-wrapper {
  width: 100%;
  min-width: 0;
  box-sizing: border-box;
  padding: 40px 48px;

  /* 表格页面缩小内边距，为多列内容留出空间。 */
  &--wide {
    padding: 32px 36px 40px;
  }

  &--full {
    padding: 30px 34px 40px;
  }

  &--resource-list {
    flex: 1;
    min-height: 0;
    overflow: hidden;
    display: flex;
    flex-direction: column;
    padding: 20px 28px 0;

    > .section {
      flex: 1;
      min-height: 0;
    }

    @media (max-width: 720px) {
      padding: 16px 16px 0;
    }
  }
}

.section {
  animation: fadeIn 0.3s ease;
}

@keyframes fadeIn {
  from {
    opacity: 0;
    transform: translateY(10px);
  }

  to {
    opacity: 1;
    transform: translateY(0);
  }
}

.role-denied {
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  text-align: center;
  padding: 64px 24px;
  gap: 12px;
  min-height: 240px;

  .role-denied-icon {
    color: var(--td-text-color-placeholder);
  }

  .role-denied-title {
    font-size: var(--app-text-xl);
    font-weight: 600;
    color: var(--td-text-color-primary);
  }

  .role-denied-desc {
    font-size: var(--app-text-md);
    color: var(--td-text-color-secondary);
    max-width: 360px;
    line-height: 1.6;
  }
}
</style>
