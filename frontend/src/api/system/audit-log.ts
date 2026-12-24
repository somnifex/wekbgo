
// AuditAction mirrors internal/types/audit_log.go's namespaced action
// enum. The dot prefix (`rbac.`) is deliberate — future PRs will add
// `kb.*` / `agent.*` namespaces without a schema change, and the
// backend already treats this column as an opaque string. Keep this
// list in sync with types/audit_log.go.
export type AuditAction =
  | 'rbac.access_denied'
  | string // forward-compat: future namespaces shouldn't break the type

export type AuditOutcome = 'accepted' | 'success' | 'failed' | 'partial' | 'canceled' | 'denied'

// AuditLog mirrors internal/types/audit_log.go. `details` is the JSONB
// blob — for role changes it carries `{"old_role":..., "new_role":...}`,
// for access_denied it carries `{"required_role":...}`. We keep it as
// an opaque record so future detail shapes don't need a frontend
// breaking change.
export interface AuditLog {
  id: number
  actor_user_id: string
  actor_role: string
  action: AuditAction
  scope_type: string
  scope_id: string
  target_type: string
  target_id: string
  target_user_id: string
  request_path: string
  request_method: string
  outcome: AuditOutcome
  details: Record<string, unknown> | string | null
  created_at: string
}

export interface ListAuditLogResponse {
  success: boolean
  data?: AuditLog[]
  next_cursor?: number
  message?: string
}

export interface ListAuditLogParams {
  // Cursor: rows with id < after_id, newest first. Pass the
  // previous response's `next_cursor`. Omit on first page.
  after_id?: number
  // Page size, 1–100. Server defaults to 50 if omitted.
  limit?: number
  // Optional filters; backend matches on equality.
  action?: AuditAction
  outcome?: AuditOutcome
  actor?: string
}
