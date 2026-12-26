import type { GalleryAttrUsage, GalleryResolvedAttr } from '@/api/image-gallery'

export interface GalleryPolicy {
  sources?: Record<string, boolean>
  overrides?: Record<string, Partial<GalleryAttrUsage>>
}

export function readGalleryPolicy(value: unknown): GalleryPolicy | null {
  if (value === '') return {}
  if (typeof value !== 'string') return null
  try {
    const parsed = JSON.parse(value)
    if (!parsed || typeof parsed !== 'object' || Array.isArray(parsed)) return null
    return parsed
  } catch {
    return null
  }
}

// Only persist differences so unchanged fields keep following source defaults.
export function setGallerySource(policy: GalleryPolicy, source: string, enabled: boolean) {
  const sources = { ...policy.sources }
  if (enabled) delete sources[source]
  else sources[source] = false
  return JSON.stringify({ ...policy, sources: Object.keys(sources).length ? sources : undefined })
}

export function setGalleryUsage(policy: GalleryPolicy, attr: GalleryResolvedAttr, key: keyof GalleryAttrUsage, value: boolean) {
  const overrides = { ...policy.overrides }
  const usage = { ...overrides[attr.id] }
  if (value === attr.usage[key]) delete usage[key]
  else usage[key] = value
  if (Object.keys(usage).length) overrides[attr.id] = usage
  else delete overrides[attr.id]
  return JSON.stringify({ ...policy, overrides: Object.keys(overrides).length ? overrides : undefined })
}
