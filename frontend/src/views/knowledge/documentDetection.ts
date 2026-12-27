import { makeSteerClientId as newID } from '../../utils/steerId'

export const newUploadBatch = newID

export function hasBlockComparison(row?: { mode: string; has_blocks?: boolean }) {
  return row?.mode === 'deep' && row.has_blocks === true
}

export type DetectionMode = 'off' | 'quick' | 'deep'
export interface DetectionOptions {
  mode: DetectionMode
  threshold?: number | null
  extensions: Record<string, number | null>
}
export interface DetectionFields {
  detection_mode: DetectionMode
  detection_threshold?: number
  detection_batch_id: string
  upload_item_id: string
}
export const extension = (name: string) => (name.includes('.') ? name.split('.').pop()!.toLowerCase() : '')
export function detectionFields(name: string, batch: string, options?: DetectionOptions): DetectionFields {
  const mode = options?.mode ?? 'off'
  const threshold = options?.extensions[extension(name)] ?? options?.threshold ?? undefined
  return {
    detection_mode: mode,
    detection_batch_id: batch,
    upload_item_id: newID(),
    detection_threshold: mode === 'off' ? undefined : threshold,
  }
}
