<template>
  <div class="kb-storage-settings">
    <div class="section-header">
      <h2>{{ $t('kbSettings.storage.title') }}</h2>
      <p class="section-description">{{ $t('kbSettings.storage.selectDescription') }}</p>
    </div>
    <div v-if="loading" class="loading-inline"><t-loading size="small" /><span>{{ $t('kbSettings.storage.loading') }}</span></div>
    <div v-else class="settings-group">
      <div class="setting-row">
        <div class="setting-info">
          <label>{{ $t('kbSettings.storage.instanceLabel') }}</label>
          <p class="desc">{{ $t('kbSettings.storage.instanceDesc') }}</p>
        </div>
        <div class="setting-control">
          <t-select :model-value="localID" style="width:100%;min-width:260px" :disabled="!!props.hasFiles" @change="handleChange">
            <t-option v-for="backend in backends" :key="backend.id" :value="backend.id" :label="backend.name">
              <span class="select-option">
                <span>{{ backend.name }}</span>
                <t-tag theme="primary" variant="light" size="small">{{ backend.provider.toUpperCase() }}</t-tag>
                <t-tag v-if="backend.id === defaultID" variant="light" size="small">{{ $t('kbSettings.storage.defaultTag') }}</t-tag>
              </span>
            </t-option>
          </t-select>
          <p v-if="props.hasFiles" class="option-hint locked-hint">
            <LockKeyhole :size="14" aria-hidden="true" class="locked-hint-icon" />
            <span>{{ $t('kbSettings.storage.migrateHint') }}</span>
          </p>
          <p v-else-if="localID && !selected" role="alert" class="option-hint">{{ $t('knowledgeBase.resourceUnavailable') }}</p>
          <t-link v-if="authStore.isSystemAdmin" theme="primary" @click="uiStore.openSettings('storage')">{{ $t('kbSettings.storage.manageInstances') }}</t-link>
          <p v-else-if="!backends.length" class="option-hint">{{ $t('knowledgeBase.contactAdmin') }}</p>
        </div>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { LockKeyhole } from 'lucide-vue-next'
import { computed, onMounted, ref, watch } from 'vue'
import { listStorageBackendOptions, type StorageBackendOption } from '@/api/storage-backend'
import { useAuthStore } from '@/stores/auth'
import { useUIStore } from '@/stores/ui'

const props = defineProps<{ storageBackendId?: string; hasFiles?: boolean }>()
const emit = defineEmits<{
  'update:storageBackendId': [value: string]
}>()
const authStore = useAuthStore()
const uiStore = useUIStore()
const loading = ref(false), backends = ref<StorageBackendOption[]>([]), defaultID = ref('')
const localID = computed(() => props.storageBackendId || defaultID.value)
const selected = computed(() => backends.value.find(item => item.id === localID.value))

function handleChange(value: unknown) {
  if (!props.hasFiles && typeof value === 'string' && backends.value.some(item => item.id === value)) {
    emit('update:storageBackendId', value)
  }
}
async function load() {
  loading.value = true
  try {
    const response = await listStorageBackendOptions()
    backends.value = (response.data || []).filter(item => item.status === 'active')
    defaultID.value = backends.value.find(item => item.id === response.default_storage_backend_id)?.id || ''
  } finally { loading.value = false }
}
watch(() => uiStore.showSettingsModal, open => { if (!open) void load() })
onMounted(load)
</script>

<style scoped lang="less">
.section-header{margin-bottom:20px}.section-header h2{font-size:var(--app-text-3xl);margin:0 0 6px}.section-description,.desc,.option-hint{color:var(--td-text-color-secondary)}
.setting-row{display:flex;justify-content:space-between;gap:28px}.setting-info{flex:1}.setting-control{width:45%;min-width:300px}.select-option{display:flex;align-items:center;gap:8px}.option-hint{font-size:var(--app-text-sm);margin:8px 0}.locked-hint{display:flex;align-items:flex-start;gap:6px;line-height:18px}.locked-hint-icon{flex-shrink:0;margin-top:2px;font-size:var(--app-text-base);color:var(--td-text-color-placeholder)}.go-settings{font-size:var(--app-text-md);color:var(--td-brand-color)}.loading-inline{display:flex;gap:8px}
@container kb-editor (max-width: 560px) {
  .setting-row { flex-direction: column; gap: 10px; }
  .setting-control { width: 100%; min-width: 0; }
}
</style>
