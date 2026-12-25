import { defineStore } from 'pinia'
import { ref } from 'vue'
import { listModelChannels, type ModelChannel } from '@/api/modelChannel'

export const useModelChannelsStore = defineStore('modelChannels', () => {
  const channels = ref<ModelChannel[]>([])
  const loading = ref(false)
  const loaded = ref(false)

  async function load(force = false) {
    if (loaded.value && !force) return channels.value
    loading.value = true
    try {
      channels.value = await listModelChannels()
      loaded.value = true
      return channels.value
    } finally {
      loading.value = false
    }
  }

  function replace(items: ModelChannel[]) {
    channels.value = items
    loaded.value = true
  }

  return { channels, loading, loaded, load, replace }
})
