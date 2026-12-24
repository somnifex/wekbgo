<template>
  <section class="scope" :aria-label="t('commandPalette.scope.label')" @keydown="onScopeKey">
    <template v-if="!editing">
      <div v-if="loading" role="status">{{ t('common.loading') }}</div>
      <div v-else-if="locked && rows.length" class="scope-row">
        <LockKeyhole :size="15" aria-hidden="true" />
        <span class="name" :title="rows[0].name">{{ rows[0].name }}</span>
        <t-button v-if="issue === 'changed'" size="small" @click="emit('apply', [rows[0].id])">
          {{ t('common.confirm') }}
        </t-button>
      </div>
      <button v-else-if="rows.length" type="button" class="scope-row trigger" @click="edit">
        <ListFilter :size="16" aria-hidden="true" />
        {{ t('commandPalette.scope.label') }}
        <span v-if="selected.length === 1" class="name">{{ rows.find(k => k.id === selected[0])?.name }}</span>
        <span>{{ t('commandPalette.scope.count', { count: selected.length, total: rows.length }) }}</span>
        <ChevronDown :size="15" aria-hidden="true" />
      </button>
      <div v-if="issue" class="scope-row feedback" role="status">
        {{ t('commandPalette.scope.' + issue, { limit: SEARCH_LIMIT }) }}
        <t-button v-if="!rows.length" variant="outline" size="small" @click="emit('reload')">
          {{ t('common.retry') }}
        </t-button>
      </div>
    </template>
    <template v-else>
      <input ref="filter" v-model="filterText" type="search" :placeholder="t('commandPalette.scope.filter')"
        :aria-label="t('commandPalette.scope.filter')" @keydown.enter.exact.prevent="selectOnlyMatch" />
      <div class="choices">
        <label v-for="kb in matches" :key="kb.id" class="scope-row option">
          <input v-model="draft" type="checkbox" :value="kb.id"
            :disabled="draft.length >= SEARCH_LIMIT && !draft.includes(kb.id)" />
          <span class="name" :title="kb.name">{{ kb.name }}</span>
          <span v-if="differentGroups && kb.search_group">{{ t('commandPalette.scope.group', { id: kb.search_group }) }}</span>
        </label>
        <p v-if="!matches.length" role="status">{{ t('commandPalette.empty.noResults') }}</p>
      </div>
      <div class="scope-row actions">
        <span role="status">{{ t('commandPalette.scope.count', { count: draft.length, total: rows.length }) }}</span>
        <t-button variant="text" size="small" :disabled="!draft.length" @click="draft = []">{{ t('common.clear') }}</t-button>
        <t-button variant="outline" size="small" @click="close">{{ t('common.cancel') }}</t-button>
        <t-button size="small" :disabled="!!draftIssue" @click="apply">{{ t('common.confirm') }}</t-button>
      </div>
      <div v-if="draftIssue || draft.length === SEARCH_LIMIT" role="status">
        {{ t('commandPalette.scope.' + (draftIssue || 'limit'), { limit: SEARCH_LIMIT }) }}
      </div>
    </template>
  </section>
</template>

<script setup lang="ts">
import { computed, nextTick, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { ChevronDown, ListFilter, LockKeyhole } from 'lucide-vue-next'
import { SEARCH_LIMIT, selectionIssue, type CmdkKb } from './useSearch'

const { t } = useI18n()
const props = defineProps<{
  locked: boolean
  rows: CmdkKb[]
  selected: string[]
  loading: boolean
  issue: string
}>()
const editing = defineModel<boolean>('editing', { required: true })
const emit = defineEmits<{ apply: [ids: string[]]; reload: []; done: [] }>()
const draft = ref<string[]>([])
const filter = ref<HTMLInputElement>()
const filterText = ref('')
const draftIssue = computed(() => selectionIssue(props.rows, draft.value))
const differentGroups = computed(() => new Set(props.rows.map(k => k.search_group).filter(Boolean)).size > 1)
const matches = computed(() => {
  const text = filterText.value.trim().toLowerCase()
  return props.rows.filter(k => k.name.toLowerCase().includes(text))
})

function onScopeKey(e: KeyboardEvent) {
  if (!editing.value) return
  e.stopPropagation()
  if (e.key === 'Escape' && !e.isComposing) {
    e.preventDefault()
    close()
  }
}
function edit() {
  draft.value = [...props.selected]
  filterText.value = ''
  editing.value = true
  nextTick(() => filter.value?.focus())
}
function close() {
  editing.value = false
  nextTick(() => emit('done'))
}
function apply() {
  if (draftIssue.value) return
  emit('apply', draft.value)
  close()
}
function selectOnlyMatch(e: KeyboardEvent) {
  if (!e.isComposing && matches.value.length === 1) {
    draft.value = [matches.value[0].id]
    apply()
  }
}
watch(() => props.rows, () => { if (editing.value) close() })
</script>

<style scoped lang="less">
.scope {
  padding: 8px 14px;
  border-bottom: 1px solid var(--td-component-stroke);
  font-size: var(--app-text-sm);
  color: var(--td-text-color-secondary);
  overflow-wrap: anywhere;
}
.scope-row { display: flex; align-items: center; gap: 8px; min-height: 32px; }
.feedback, .actions { flex-wrap: wrap; }
.name { flex: 1; min-width: 0; white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
.trigger, .option { box-sizing: border-box; width: 100%; color: var(--td-text-color-primary); padding: 4px; border-radius: 4px; cursor: pointer; }
.trigger { font: inherit; border: 0; background: transparent; }
.trigger:hover, .option:hover { background: var(--td-bg-color-container-hover); }
.choices { margin: 8px 0; max-height: min(260px, 34dvh); overflow-y: auto; }
.actions > span { margin-right: auto; }
input[type='search'] {
  box-sizing: border-box; width: 100%; padding: 6px 8px; color: var(--td-text-color-primary); font: inherit;
  background: transparent; border: 1px solid var(--td-component-stroke); border-radius: 4px;
}
input[type='checkbox'] { accent-color: var(--td-brand-color); }
:focus-visible { outline: 2px solid var(--td-brand-color); outline-offset: 2px; }
@media (pointer: coarse) { .scope-row { min-height: 44px; } }
</style>
