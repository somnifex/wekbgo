export const SYSTEM_ADMIN_SETTINGS_SECTIONS = new Set([
  'defaults', 'models', 'model-channels', 'system', 'vectorstore', 'parser', 'storage',
  'websearch', 'sandbox', 'skills', 'mcp', 'memory', 'chathistory',
  'system-global',
  'model-catalog',
  'runtime-queues',
  'platform-api-keys',
  'service-accounts',
  'system-audit-log',
])

export const IAM_SETTINGS_SECTIONS = new Set([
  'iam-roles',
  'iam-audit-log',
])
