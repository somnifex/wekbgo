<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { MessagePlugin } from 'tdesign-vue-next'
import { createKey, editKey, listKeys, readMapping, revokeKey, writeMapping, type APIKey, type ApplicationKeyInput } from '@/api/keys'
import { listKnowledgeBases } from '@/api/knowledge-base'
import { listAllUsers } from '@/api/system'
import { APPLICATION_CAPABILITIES } from '@/config/apiKeyCapabilities'
import { getApiBaseUrl } from '@/utils/api-base'
import { buildKnowledgeExample } from './knowledgeExample'

const { t } = useI18n()
const keys = ref<APIKey[]>([])
const libraries = ref<{label:string;value:string}[]>([])
const users = ref<{label:string;value:string}[]>([])
const editing = ref(false)
const id = ref(0)
const busy = ref(false)
const token = ref('')
const expires = ref('')
const form = ref<ApplicationKeyInput>({ name:'', owner_id:'', capabilities:[], knowledge_base_ids:[] })
const mapping = ref<APIKey>()
const signingKey = ref('')
const rows = ref<{external: string; user: string}[]>([])
const configured = ref(false)
const base = new URL(getApiBaseUrl().replace(/\/$/, '') + '/api/v1', location.origin === 'null' ? 'http://localhost:18081' : location.origin).href
const valid = computed(() => form.value.name.trim() && form.value.capabilities.length && form.value.knowledge_base_ids.length &&
  form.value.knowledge_base_ids.every(id => libraries.value.some(kb => kb.value === id)) &&
  (!form.value.capabilities.includes('manage_kbs') || form.value.owner_id) && (!expires.value || Date.parse(expires.value) > Date.now()))
function capabilityLabel(value: string) {
  const option = APPLICATION_CAPABILITIES.find(cap => cap.value === value)
  return option ? t(option.labelKey) : value
}
const error = () => MessagePlugin.error(t('applicationKeys.failed'))
async function load() {
  keys.value = (await listKeys()).data || []
}
onMounted(async () => {
  try {
    await load()
    const res = await listKnowledgeBases()
    libraries.value = (res.data || []).filter((kb: any) => kb.allowed_actions?.includes('kb.key.manage'))
      .map((kb: any) => ({ label: kb.name, value: kb.id }))
    let offset = 0
    for (;;) {
      const page = await listAllUsers({ offset, limit: 100 })
      users.value.push(...page.users.filter(u => u.is_active).map(u => ({label: u.username + ' · ' + u.email, value: u.id})))
      if (!page.has_more || !page.users.length) break
      offset += page.users.length
    }
  } catch { error() }
})
function open(key?: APIKey) {
  id.value = key?.id || 0
  form.value = { name: key?.name || '', owner_id: key?.owner_id || '', capabilities: [...(key?.capabilities ?? ['retrieve'])], knowledge_base_ids: [...(key?.knowledge_base_ids || [])] }
  const date = key?.expires_at && new Date(key.expires_at)
  expires.value = date ? new Date(date.getTime() - date.getTimezoneOffset()*60000).toISOString().slice(0,19) : ''
  editing.value = true
}
async function save() {
  if (!valid.value || busy.value) return
  busy.value = true
  try {
    const input = {...form.value, expires_at_unix: expires.value ? Math.floor(Date.parse(expires.value)/1000) : undefined}
    if (!input.capabilities.includes('manage_kbs')) input.owner_id = ''
    if (id.value) await editKey(id.value, input)
    else token.value = (await createKey(input)).data.token || ''
    editing.value = false
    await load()
  } catch { error() } finally { busy.value = false }
}
async function remove(key: APIKey) {
  try { await revokeKey(key.id); await load() } catch { error() }
}
async function openMapping(key: APIKey) {
  try {
    const data = (await readMapping(key.id)).data
    signingKey.value = ''
    configured.value = data.configured
    rows.value = Object.entries(data.users || {}).map(([external,user]) => ({external,user}))
    mapping.value = key
  } catch { error() }
}
async function saveMapping() {
  if (!mapping.value || busy.value) return
  if ((signingKey.value || !configured.value) && new TextEncoder().encode(signingKey.value).length < 32) {
    MessagePlugin.warning(t('applicationKeys.secretMinimum'))
    return
  }
  const pairs = rows.value.map(row => [row.external.trim(), row.user])
  const users = Object.fromEntries(pairs)
  if (pairs.some(([id,user]) => !id || !user) || Object.keys(users).length !== pairs.length) { error(); return }
  busy.value = true
  try {
    await writeMapping(mapping.value.id, users, signingKey.value)
    mapping.value = undefined
  } catch { error() } finally { busy.value = false; signingKey.value = '' }
}
</script>

<template>
  <section class="application-keys">
    <h2>{{ t('integrations.api.apiKeys') }}</h2>
    <p>{{ t('applicationKeys.scope') }}</p>
    <t-button @click="open()">{{ t('integrations.api.createApiKey') }}</t-button>
    <p v-if="!keys.length">{{ t('integrations.api.noApiKeys') }}</p>
    <article v-for="key in keys" :key="key.id">
      <div><strong>{{ key.name }} · #{{ key.id }}</strong><br><code>{{ key.api_key }}</code>
        <p>{{ key.capabilities?.map(capabilityLabel).join(' · ') }}</p>
        <span>{{ key.knowledge_base_ids?.map(id => libraries.find(kb => kb.value === id)?.label || id).join(', ') }}</span>
        <p v-if="key.expires_at">{{ t('applicationKeys.expiry') }} {{ new Date(key.expires_at).toLocaleString() }}</p>
      </div>
      <div class="actions">
        <t-button variant="text" @click="open(key)">{{ t('common.edit') }}</t-button>
        <t-button variant="text" @click="openMapping(key)">{{ t('applicationKeys.identity') }}</t-button>
        <t-popconfirm :content="t('integrations.api.deleteApiKey') + ' ' + key.name + '?'" @confirm="remove(key)">
          <t-button variant="text" theme="danger">{{ t('common.delete') }}</t-button>
        </t-popconfirm>
      </div>
    </article>
    <details><summary>cURL</summary><pre>{{ buildKnowledgeExample(base, false) }}</pre></details>
    <t-dialog v-model:visible="editing" :header="t(id ? 'integrations.api.editApiKeyScope' : 'integrations.api.createApiKey')" :confirm-btn="{ disabled:!valid, loading:busy }" @confirm="save">
      <div class="fields">
        <label>{{ t('integrations.api.apiKeyName') }}<t-input v-model="form.name" :maxlength="128" /></label>
        <label>{{ t('integrations.api.apiKeyKnowledgeScope') }}<t-select v-model="form.knowledge_base_ids" multiple filterable :options="libraries" /></label>
        <t-checkbox-group v-model="form.capabilities">
          <t-checkbox v-for="cap in APPLICATION_CAPABILITIES" :key="cap.value" :value="cap.value">{{ t(cap.labelKey) }}</t-checkbox>
        </t-checkbox-group>
        <label v-if="form.capabilities.includes('manage_kbs')">{{ t('applicationKeys.owner') }}<t-select v-model="form.owner_id" filterable :options="users" /></label>
        <label>{{ t('applicationKeys.expiry') }} <input v-model="expires" type="datetime-local" step="1"></label>
      </div>
    </t-dialog>
    <t-dialog :visible="!!token" :header="t('integrations.api.apiKeyCreated')" :cancel-btn="null" :close-on-overlay-click="false" @close="token=''" @confirm="token=''">
      <p>{{ t('platformApiKeys.createdDescription') }}</p><code class="secret">{{ token }}</code>
    </t-dialog>
    <t-dialog v-if="mapping" visible :header="t('applicationKeys.identity') + ' · ' + mapping.name" :confirm-btn="{loading:busy}" @confirm="saveMapping" @close="mapping=undefined; signingKey=''">
      <div class="fields">
        <p>{{ t('applicationKeys.mapping') }}</p>
        <code>HS256 · aud = wekbgo:application:{{ mapping.id }} · sub · iat · exp ≤ 5 min</code>
        <t-input v-model="signingKey" type="password" autocomplete="new-password" :placeholder="configured ? t('applicationKeys.rotate') : t('applicationKeys.secretMinimum')" />
        <div class="actions" v-for="(row, index) in rows" :key="index">
          <t-input v-model="row.external" placeholder="sub" />
          <t-select v-model="row.user" filterable :options="users" />
          <t-button variant="text" @click="rows.splice(index,1)">{{ t('common.delete') }}</t-button>
        </div>
        <t-button variant="outline" @click="rows.push({external:'',user:''})">+ {{ t('applicationKeys.identity') }}</t-button>
        <details><summary>cURL</summary><pre>{{ buildKnowledgeExample(base, true) }}</pre></details>
      </div>
    </t-dialog>
  </section>
</template>
<style scoped>
.application-keys { max-width: 960px; overflow-wrap: anywhere; padding: 8px 0 32px; }
p, details { color: var(--td-text-color-secondary); margin: 10px 0 16px; }
article, .actions { display: flex; flex-wrap: wrap; align-items: center; gap: 8px; }
article > div { min-width: 0; overflow-wrap: anywhere; }
article { border-bottom: 1px solid var(--td-component-border); justify-content: space-between; flex-wrap: wrap; padding: 18px 0; }
.fields { display: grid; gap: 14px; max-height: 60vh; overflow: auto; }
.fields > * { min-width: 0; }
.secret, pre { overflow-wrap: anywhere; white-space: pre-wrap; user-select: all; }
summary { cursor: pointer; }
</style>
