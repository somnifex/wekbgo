export type GraphSource = 'wiki' | 'entity'

export function resolveGraphSource(wiki: boolean, entity: boolean, query: { slug?: unknown; graphSource?: unknown }, remembered?: string | null): GraphSource | undefined {
  if (!wiki) return entity ? 'entity' : undefined
  if (!entity || (typeof query.slug === 'string' && query.slug)) return 'wiki'
  const source = query.graphSource
  if (source === 'wiki' || source === 'entity') return source
  return remembered === 'entity' ? 'entity' : 'wiki'
}
