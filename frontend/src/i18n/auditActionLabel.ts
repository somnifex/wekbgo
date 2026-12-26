import { AUDIT_ACTION_I18N_ROOTS } from './auditActionRegistry.ts'

interface Messages {
  tm(key: string): unknown
  t(key: string): string
}
const auditRoot = 'system.globalSettings.audit'

// Actions are flat keys containing dots. Never interpret server values as i18n paths.
function labelFrom(i18n: Messages, roots: string[], value: string): string {
  for (const root of roots) {
    const labels = i18n.tm(root) as Record<string, unknown> | null
    const label = labels?.[value]
    if (typeof label === 'string' && label.trim()) return label
  }
  return i18n.t('system.globalSettings.audit.objects.other')
}

export function auditActionLabel(i18n: Messages, action: string): string {
  return labelFrom(i18n, [AUDIT_ACTION_I18N_ROOTS.systemGlobal, AUDIT_ACTION_I18N_ROOTS.kbActivity], action)
}

export function auditObjectLabel(i18n: Messages, value: string): string {
  return labelFrom(i18n, [auditRoot + '.objects', auditRoot + '.actorRole', 'knowledgeEditor.activity.targets', 'knowledgeEditor.activity.detailValues'], value)
}

export function auditOutcomeLabel(i18n: Messages, value: string): string {
  return labelFrom(i18n, [auditRoot + '.outcome', 'knowledgeEditor.activity.outcomes'], value)
}

export function auditOutcomeTheme(value: string) {
  switch (value) {
    case 'success': return 'success'
    case 'failed': case 'denied': return 'danger'
    case 'partial': case 'canceled': return 'warning'
    case 'accepted': return 'primary'
    default: return 'default'
  }
}
