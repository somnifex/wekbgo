const runtimeTaskTypeKeys: Record<string, string> = {
  'document:process': 'documentProcess',
  'manual:process': 'manualProcess',
  'temporary_document:process': 'temporaryDocumentProcess',
  'knowledge:post_process': 'postProcess',
  'summary:generation': 'summary',
  'datatable:summary': 'tableSummary',
  'question:generation': 'question',
  'image:multimodal': 'multimodal',
  'chunk:extract': 'graph',
  'datasource:sync': 'sync',
  'faq:import': 'faqImport',
  'knowledge:list_reembed': 'batchReembed',
  'knowledge:auto_tag': 'autoTag',
  'kb:profile': 'kbProfile',
  'memory:extract': 'memoryExtract',
  'knowledge:list_reparse': 'batchReparse',
  'knowledge:list_delete': 'batchDelete',
  'knowledge:move': 'move',
  'index:delete': 'indexDelete',
  'kb:clone': 'kbClone',
  'kb:delete': 'kbDelete',
  'wiki:ingest': 'wikiIngest',
  'wiki:finalize': 'wikiFinalize',
}

export const runtimeTaskLabelKey = (type: string) => Object.hasOwn(runtimeTaskTypeKeys, type)
  ? 'system.globalSettings.runtime.tasks.taskTypes.' + runtimeTaskTypeKeys[type]
  : 'system.globalSettings.audit.objects.other'
