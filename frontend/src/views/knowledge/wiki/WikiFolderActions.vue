<template>
  <!-- Anchored in-place popup for folder actions. The trigger is icon-only to
       keep the directory row compact; everything (menu, name input, delete
       confirm) happens inside this one popup so no full-page dialog is spawned.
       click.stop on the trigger and content prevents the surrounding directory
       row from treating the interaction as an expand/collapse toggle. -->
  <t-popup v-model:visible="open" trigger="click" placement="bottom-start" destroy-on-close
    :overlay-class-name="popupOverlayClass" @visible-change="onVisibleChange">
    <t-button variant="text" shape="square" size="small" class="wiki-directory-action wiki-directory-action--reveal"
      :class="{ 'is-open': open }" :aria-expanded="open" :aria-label="t('knowledgeEditor.wikiBrowser.folderActions')"
      :title="t('knowledgeEditor.wikiBrowser.folderActions')" @click.stop @dragstart.prevent.stop>
      <template #icon><AppIcon name="more" size="16px" /></template>
    </t-button>
    <template #content>
      <div class="wiki-folder-menu" @click.stop>
        <div v-if="mode === 'menu'" class="popup-menu">
          <t-button variant="text" block v-if="canEdit" class="popup-menu-item" @click="enterMode('create')">
            <AppIcon name="folder-add" class="menu-icon" />
            <span>{{ t('knowledgeEditor.wikiBrowser.newSubfolder') }}</span>
          </t-button>
          <t-button variant="text" block v-if="canEdit" class="popup-menu-item" @click="emitRename">
            <AppIcon name="edit" class="menu-icon" />
            <span>{{ t('knowledgeEditor.wikiBrowser.renameFolder') }}</span>
          </t-button>
          <t-button variant="text" block theme="danger" v-if="canDelete" class="popup-menu-item delete" @click="enterMode('delete')">
            <AppIcon name="delete" class="menu-icon" />
            <span>{{ t('knowledgeEditor.wikiBrowser.deleteFolder') }}</span>
          </t-button>
        </div>

        <div v-else-if="mode === 'create'" class="anchored-form-popup-inner">
          <div class="anchored-form-popup-title">{{ t('knowledgeEditor.wikiBrowser.newSubfolder') }}</div>
          <t-input
            ref="inputRef"
            v-model="nameInput"
            :placeholder="t('knowledgeEditor.wikiBrowser.folderNamePlaceholder')"
            @enter="submitName"
          />
          <div class="anchored-form-popup-footer">
            <t-button variant="outline" @click="open = false">
              {{ t('common.cancel') }}
            </t-button>
            <t-button theme="primary" :disabled="!nameInput.trim()" @click="submitName">
              {{ t('common.confirm') }}
            </t-button>
          </div>
        </div>

        <div v-else class="anchored-form-popup-inner">
          <div class="anchored-form-popup-title">{{ t('knowledgeEditor.wikiBrowser.deleteFolder') }}</div>
          <div class="anchored-form-popup-body">
            {{
              deletable
                ? t('knowledgeEditor.wikiBrowser.deleteFolderConfirm', { name })
                : t('knowledgeEditor.wikiBrowser.deleteFolderNotEmpty')
            }}
          </div>
          <div class="anchored-form-popup-footer">
            <t-button variant="outline" @click="open = false">
              {{ deletable ? t('common.cancel') : t('common.confirm') }}
            </t-button>
            <t-button v-if="deletable" theme="danger" @click="submitDelete">
              {{ t('common.confirm') }}
            </t-button>
          </div>
        </div>
      </div>
    </template>
  </t-popup>
</template>

<script setup lang="ts">
import { ref, computed, nextTick } from 'vue'
import { useI18n } from 'vue-i18n'

const props = withDefaults(defineProps<{
  canEdit?: boolean
  canDelete?: boolean
  name?: string
  pageCount?: number
  hasChildren?: boolean
}>(), {
  name: '',
  pageCount: 0,
  hasChildren: false,
})

const emit = defineEmits<{
  (e: 'create', name: string): void
  (e: 'rename'): void
  (e: 'delete'): void
}>()

const { t } = useI18n()

const open = ref(false)
const mode = ref<'menu' | 'create' | 'delete'>('menu')
const nameInput = ref('')
const inputRef = ref<{ focus: () => void } | null>(null)

const deletable = computed(() => props.canDelete && props.pageCount === 0 && !props.hasChildren)

const popupOverlayClass = computed(() => (
  mode.value === 'menu'
    ? 'card-more-popup wiki-folder-action-overlay'
    : 'anchored-form-popup-overlay'
))

function onVisibleChange(visible: boolean) {
  if (!visible) {
    mode.value = 'menu'
    nameInput.value = ''
    return
  }
  mode.value = 'menu'
}

function enterMode(next: 'create' | 'delete') {
  mode.value = next
  if (next === 'create') {
    nameInput.value = ''
    nextTick(() => inputRef.value?.focus())
  }
}

function emitRename() {
  if (!props.canEdit) return
  emit('rename')
  open.value = false
}

function submitName() {
  if (!props.canEdit) return
  const value = nameInput.value.trim()
  if (!value) return
  emit('create', value)
  open.value = false
}

function submitDelete() {
  if (!deletable.value) return
  emit('delete')
  open.value = false
}
</script>

<style lang="less" scoped>
.wiki-directory-action--reveal {
  flex-shrink: 0;
  @media (hover: hover) and (pointer: fine) { opacity: 0; }
  &.is-open, &:focus-visible { opacity: 1; }
}
</style>

<style lang="less">
// Menu chrome comes from card-more-popup + .popup-menu in dropdown-menu.less.
.wiki-folder-action-overlay {
  .wiki-folder-menu {
    min-width: 188px;
  }
}
</style>
