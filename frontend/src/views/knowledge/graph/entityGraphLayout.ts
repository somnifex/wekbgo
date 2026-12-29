import type { EntityGraph, Entity, Relation } from '@/api/graph'
import { buildGraphLayout, stepGraphLayout, graphPointBounds, type GraphPoint } from '../wiki/wikiGraphLayout'

export type EntityPoint = Entity & GraphPoint & { radius: number }
export interface Viewport extends GraphPoint { scale: number }
export interface EntitySession {
  query?: string
  hidden?: string[]
  viewport?: Viewport
  selected?: string
  arrows?: boolean
  labels?: boolean
  positions?: Map<string, GraphPoint>
}

export function layout(data: EntityGraph, width: number, height: number, prior?: Map<string, GraphPoint>): EntityPoint[] {
  const degree = new Map<string, number>()
  const links = data.relationships.map(({ source_id: source, target_id: target }) => {
    for (const id of [source, target]) degree.set(id, (degree.get(id) ?? 0) + 1)
    return { source, target }
  })
  const input = data.entities.map(n => ({ slug: n.id, title: n.name, link_count: degree.get(n.id) ?? 0 }))
  const { placements } = buildGraphLayout(input, links, width, height)
  const points = input.map(n => {
    const { x, y } = placements.get(n.slug)!
    return { slug: n.slug, x, y, vx: 0, vy: 0, pinned: false, linkCount: n.link_count }
  })
  for (let i = 0; i < 60; i++) stepGraphLayout(points, links, placements, 1 - i / 60)
  return data.entities.map((entity, i) => {
    const n = points[i]!
    const position = prior?.get(entity.id) ?? { x: n.x * 1.65, y: n.y * 1.65 }
    return { ...entity, ...position, radius: Math.min(20, 9 + Math.sqrt(n.linkCount) * 2) }
  })
}

export function fit(points: GraphPoint[], width: number, height: number): Viewport {
  if (!points.length) return { x: 0, y: 0, scale: 1 }
  const b = graphPointBounds(points)
  const scale = Math.min(1.35, Math.max(80, width - 144) / Math.max(1, b.right - b.left),
    Math.max(80, height - 212) / Math.max(1, b.bottom - b.top))
  return { scale, x: width / 2 - scale * (b.left + b.right) / 2, y: height / 2 + Math.min(26, height / 12) - scale * (b.top + b.bottom) / 2 }
}

// Assign lanes across both directions, keeping the stored source and target for arrowheads.
export function routeEdges(edges: Relation[], points: Map<string, EntityPoint>) {
  const groups = new Map<string, Relation[]>()
  for (const edge of edges) {
    const key = [edge.source_id, edge.target_id].sort().join(':')
    const group = groups.get(key) ?? []
    group.push(edge)
    groups.set(key, group)
  }
  return [...groups.values()].flatMap(group => group.map((edge, i) => {
    const a = points.get(edge.source_id)!, b = points.get(edge.target_id)!
    const dx = b.x - a.x, dy = b.y - a.y
    const length = Math.hypot(dx, dy)
    if (length < 1) {
      const r = 42 + i * 28, offset = a.radius * 0.75
      return { ...edge, x: a.x, y: a.y - r * 0.75 - offset,
        path: `M${a.x - offset},${a.y - offset} c${-r},${-r} ${r + offset * 2},${-r} ${offset * 2},0` }
    }
    const bend = (i - (group.length - 1) / 2) * 56 * (a.id < b.id ? 1 : -1)
    const cx = (a.x + b.x) / 2 - bend * dy / length
    const cy = (a.y + b.y) / 2 + bend * dx / length
    const endpoint = (n: EntityPoint) => {
      const fraction = (n.radius + 2) / Math.hypot(cx - n.x, cy - n.y)
      return `${n.x + (cx - n.x) * fraction},${n.y + (cy - n.y) * fraction}`
    }
    return { ...edge, x: (a.x + 2 * cx + b.x) / 4, y: (a.y + 2 * cy + b.y) / 4,
      path: `M${endpoint(a)} Q${cx},${cy} ${endpoint(b)}` }
  }))
}
