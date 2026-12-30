<script setup lang="ts">
import type { DocumentPermissions } from '../documentPermissions';
import { computed } from 'vue';

interface KnowledgeItem {
  id: string;
  file_name?: string;
  title?: string;
  type?: string;
  parse_status?: string;
  metadata?: { datasource_id?: string };
}

const props = defineProps<{
  permissions?: DocumentPermissions;
  item: KnowledgeItem;
  canDownload: boolean;
  canMutateKnowledge: boolean;
  traceVisible: boolean;
  /** Whether the knowledge base has a folder structure to file documents into. */
  foldersAvailable?: boolean;
}>();

const emit = defineEmits<{
  (e: 'review', action: 'detect' | 'versions' | 'uploadVersion' | 'merge'): void;
  (e: 'download'): void;
  (e: 'edit'): void;
  (e: 'view-trace'): void;
  (e: 'reparse'): void;
  (e: 'cancel-parse'): void;
  (e: 'move'): void;
  (e: 'move-folder'): void;
  (e: 'batch-manage'): void;
  (e: 'delete'): void;
}>();


const CANCELABLE_PARSE_STATUSES = new Set(['pending', 'processing', 'finalizing']);

const isParseInFlight = computed(() =>
  CANCELABLE_PARSE_STATUSES.has(String(props.item.parse_status ?? ''))
);

const fileName = computed(() => props.item.file_name || props.item.title || props.item.id);
</script>

<template>
  <!-- 下载原始文档 -->
  <t-button variant="text" block
    v-if="canDownload && (item.type === 'file' || item.type === 'manual')"
    class="card-menu-item doc-action-menu-item"
    @click.stop="emit('download')"
  >
    <AppIcon class="icon" name="download" />
    <span>{{ $t('common.download') }}</span>
  </t-button>

  <template v-if="permissions?.view && item.type === 'file' && item.parse_status === 'completed' && !item.metadata?.datasource_id">
    <t-button variant="text" block v-if="permissions?.upload && permissions.edit" class="card-menu-item doc-action-menu-item" @click.stop="emit('review', 'uploadVersion')">
      <AppIcon class="icon" name="file-add" />{{ $t('updates.uploadVersion') }}
    </t-button>
    <t-button variant="text" block class="card-menu-item doc-action-menu-item" @click.stop="emit('review', 'versions')">
      <AppIcon class="icon" name="file-clock" />{{ $t('updates.versions') }}
    </t-button>
    <t-button variant="text" block v-if="permissions?.edit" class="card-menu-item doc-action-menu-item" @click.stop="emit('review', 'detect')">
      <AppIcon class="icon" name="file-diff" />{{ $t('updates.detect') }}
    </t-button>
    <t-button variant="text" block v-if="permissions?.edit && permissions.content && permissions.remove" class="card-menu-item doc-action-menu-item" @click.stop="emit('review', 'merge')">
      <AppIcon class="icon" name="compare-documents" />{{ $t('updates.merge') }}
    </t-button>
  </template>
  <!-- 编辑文档 -->
  <t-button variant="text" block v-if="permissions?.edit !== false && item.type === 'manual'" class="card-menu-item doc-action-menu-item" @click.stop="emit('edit')">
    <AppIcon class="icon" name="edit" />
    <span>{{ $t('knowledgeBase.editDocument') }}</span>
  </t-button>

  <!-- 查看处理过程 -->
  <t-button variant="text" block v-if="traceVisible && permissions?.task" class="card-menu-item doc-action-menu-item" @click.stop="emit('view-trace')">
    <AppIcon class="icon" name="chart-bar" />
    <span>{{ $t('knowledgeStages.viewTrace') }}</span>
  </t-button>

  <!-- 重建知识 (in-flight: no popconfirm, just emits) -->
  <t-button variant="text" block v-if="isParseInFlight && permissions?.convert !== false" class="card-menu-item doc-action-menu-item" @click.stop="emit('reparse')">
    <AppIcon class="icon" name="refresh" />
    <span>{{ $t('knowledgeBase.rebuildDocument') }}</span>
  </t-button>

  <!-- 重建知识 (normal: with popconfirm) -->
  <t-popconfirm v-else-if="permissions?.convert !== false" theme="warning"
    :content="$t('knowledgeBase.rebuildConfirm', { fileName })"
    :confirm-btn="{ content: $t('common.confirm'), theme: 'primary' }"
    :cancel-btn="{ content: $t('common.cancel') }" placement="left"
    @confirm="emit('reparse')">
    <t-button variant="text" block class="card-menu-item doc-action-menu-item" @click.stop>
      <AppIcon class="icon" name="refresh" />
      <span>{{ $t('knowledgeBase.rebuildDocument') }}</span>
    </t-button>
  </t-popconfirm>

  <!-- 取消解析 -->
  <t-popconfirm v-if="isParseInFlight && permissions?.cancel !== false" theme="warning"
    :content="$t('knowledgeBase.cancelParseConfirmBody', { title: fileName })"
    :confirm-btn="{ content: $t('knowledgeBase.cancelParse'), theme: 'danger' }"
    :cancel-btn="{ content: $t('common.cancel') }" placement="left"
    @confirm="emit('cancel-parse')">
    <t-button variant="text" block theme="danger" class="card-menu-item doc-action-menu-item danger" @click.stop>
      <AppIcon class="icon" name="close-circle" />
      <span>{{ $t('knowledgeBase.cancelParse') }}</span>
    </t-button>
  </t-popconfirm>

  <!-- 移动到目录 -->
  <t-button variant="text" block v-if="permissions?.edit ?? canMutateKnowledge" class="card-menu-item doc-action-menu-item" @click.stop="emit('move-folder')">
    <AppIcon class="icon" name="folder" />
    <span>{{ $t('knowledgeBase.moveToFolder.action') }}</span>
  </t-button>

  <!-- 移动到其他知识库 -->
  <t-button variant="text" block v-if="permissions?.move ?? canMutateKnowledge" class="card-menu-item doc-action-menu-item" @click.stop="emit('move')">
    <AppIcon class="icon" name="swap" />
    <span>{{ $t('knowledgeBase.moveDocument') }}</span>
  </t-button>

  <!-- 批量管理 -->
  <t-button variant="text" block v-if="permissions?.batch ?? (canMutateKnowledge || canDownload)" class="card-menu-item doc-action-menu-item" @click.stop="emit('batch-manage')">
    <AppIcon class="icon" name="queue" />
    <span>{{ $t('menu.batchManage') }}</span>
  </t-button>

  <!-- 删除文档 -->
  <t-popconfirm v-if="permissions?.remove ?? true" theme="warning"
    :content="$t('knowledgeBase.confirmDeleteDocument', { fileName })"
    :confirm-btn="{ content: $t('knowledgeBase.confirmDelete'), theme: 'danger' }"
    :cancel-btn="{ content: $t('common.cancel') }" placement="left"
    @confirm="emit('delete')">
    <t-button variant="text" block theme="danger" class="card-menu-item doc-action-menu-item danger" @click.stop>
      <AppIcon class="icon" name="delete" />
      <span>{{ $t('knowledgeBase.deleteDocument') }}</span>
    </t-button>
  </t-popconfirm>
</template>
