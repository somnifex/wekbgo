import type { APIKeyCapability } from '@/api/keys'

export type ApiKeyCapabilityOption = {
  value: APIKeyCapability
  labelKey: string
  hintKey: string
}

export type ApiKeyCapabilityGroup = {
  key: string
  labelKey: string
  capabilities: ApiKeyCapabilityOption[]
}

export const SYSTEM_API_KEY_CAPABILITIES: APIKeyCapability[] = [
  'system_settings_read', 'system_settings_manage', 'system_runtime_read', 'system_runtime_manage',
  'system_audit_read', 'manage_models', 'manage_vector_stores', 'manage_storage_backends',
]
export const APPLICATION_CAPABILITIES: ApiKeyCapabilityOption[] = [
      { value: 'retrieve', labelKey: 'integrations.api.capabilityRetrieve', hintKey: 'integrations.api.capabilityRetrieveHint' },
      { value: 'run_evaluations', labelKey:'integrations.api.evaluation', hintKey:'integrations.api.evaluationHint' },
      { value: 'ingest', labelKey: 'integrations.api.capabilityIngest', hintKey: 'integrations.api.capabilityIngestHint' },
      { value: 'manage_kbs', labelKey: 'integrations.api.capabilityManageKbs', hintKey: 'integrations.api.capabilityManageKbsHint' },
      { value: 'manage_datasources', labelKey: 'integrations.api.capabilityManageDatasources', hintKey: 'integrations.api.capabilityManageDatasourcesHint' },
]

export const SYSTEM_API_KEY_CAPABILITY_GROUP: ApiKeyCapabilityGroup = {
  key: 'system',
  labelKey: 'platformApiKeys.systemCapabilityGroup',
  capabilities: [
    { value: 'system_settings_read', labelKey: 'platformApiKeys.capabilities.settingsRead', hintKey: 'platformApiKeys.capabilityHints.settingsRead' },
    { value: 'system_settings_manage', labelKey: 'platformApiKeys.capabilities.settingsManage', hintKey: 'platformApiKeys.capabilityHints.settingsManage' },
    { value: 'system_runtime_read', labelKey: 'platformApiKeys.capabilities.runtimeRead', hintKey: 'platformApiKeys.capabilityHints.runtimeRead' },
    { value: 'system_runtime_manage', labelKey: 'platformApiKeys.capabilities.runtimeManage', hintKey: 'platformApiKeys.capabilityHints.runtimeManage' },
    { value: 'system_audit_read', labelKey: 'platformApiKeys.capabilities.auditRead', hintKey: 'platformApiKeys.capabilityHints.auditRead' },
  ],
}

export const PLATFORM_API_KEY_CAPABILITY_GROUPS: ApiKeyCapabilityGroup[] = [
  SYSTEM_API_KEY_CAPABILITY_GROUP,
  {key: 'resources', labelKey: 'settings.navGroups.modelsRuntime', capabilities: [
      { value: 'manage_models', labelKey: 'integrations.api.capabilityManageModels', hintKey: 'integrations.api.capabilityManageModelsHint' },
      { value: 'manage_vector_stores', labelKey: 'integrations.api.capabilityManageVectorStores', hintKey: 'integrations.api.capabilityManageVectorStoresHint' },
      { value: 'manage_storage_backends', labelKey: 'integrations.api.capabilityManageStorageBackends', hintKey: 'integrations.api.capabilityManageStorageBackendsHint' },
  ] },
]
