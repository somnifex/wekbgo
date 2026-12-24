<template>
  <SpotlightGuide v-model:active="active" :steps="steps" step-i18n-prefix="newUserGuide.steps"
    labels-prefix="newUserGuide"
    @finish="onFinish" @step-change="onStepChange" />
</template>

<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import SpotlightGuide from '@/components/SpotlightGuide.vue'
import {
  GLOBAL_USER_GUIDE_KEY,
  OPEN_NEW_USER_GUIDE_EVENT,
  isGlobalUserGuideDone,
} from '@/config/contextualGuides'
import { useAuthStore } from '@/stores/auth'
import { useUIStore } from '@/stores/ui'
import type { SpotlightGuideStep } from '@/types/spotlightGuide'

const uiStore = useUIStore()
const authStore = useAuthStore()
const active = ref(false)
let openTimer: ReturnType<typeof setTimeout> | null = null
let settingsOpenedByGuide = false

const steps = computed<SpotlightGuideStep[]>(() => [
  { key: 'welcome' },
  {
    key: 'knowledge',
    target: '[data-guide="nav-knowledge-bases"]',
    placement: 'right',
    before: () => uiStore.expandSidebar(),
  },
  {
    key: 'settings',
    target: '[data-guide="user-menu"]',
    placement: 'right',
    before: () => uiStore.expandSidebar(),
  },
  ...(authStore.isSystemAdmin ? [{
    key: 'models',
    optional: true,
    target: '[data-guide="settings-add-model"], [data-guide="settings-models"]',
    placement: 'left' as const,
    before: () => {
      uiStore.openSettings('models')
      settingsOpenedByGuide = true
    },
  }] : []),
  { key: 'done' },
])

const closeGuideSettings = () => {
  if (settingsOpenedByGuide) {
    uiStore.closeSettings()
    settingsOpenedByGuide = false
  }
}

const onFinish = () => {
  localStorage.setItem(GLOBAL_USER_GUIDE_KEY, '1')
  closeGuideSettings()
}

const onStepChange = ({ toKey }: { toKey: string }) => {
  if (toKey !== 'models') {
    closeGuideSettings()
  }
}

const handleOpenEvent = () => {
  if (active.value) return
  if (openTimer) clearTimeout(openTimer)
  active.value = true
}

const scheduleAutoGuide = () => {
  if (openTimer) clearTimeout(openTimer)
  openTimer = null
  if (active.value || isGlobalUserGuideDone()) return

  if (uiStore.showSettingsModal) return

  openTimer = setTimeout(() => {
    openTimer = null
    if (active.value || isGlobalUserGuideDone()) return
    active.value = true
  }, 700)
}

watch(() => uiStore.showSettingsModal, scheduleAutoGuide)

onMounted(() => {
  window.addEventListener(OPEN_NEW_USER_GUIDE_EVENT, handleOpenEvent)
  scheduleAutoGuide()
})

onBeforeUnmount(() => {
  if (openTimer) clearTimeout(openTimer)
  window.removeEventListener(OPEN_NEW_USER_GUIDE_EVENT, handleOpenEvent)
  closeGuideSettings()
})
</script>
