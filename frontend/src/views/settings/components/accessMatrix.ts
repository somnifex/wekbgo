import type { MyKBAccess } from '@/api/iam'
import { modules } from '../../iam/rolePermissionMeta.ts'

// 角色编辑器只显示可分配项。自查需要保留所有权转让与目录新增的动作。
const groupByAction = new Map<string, string>([['kb.owner.transfer', 'security']])
for (const [group, actions] of Object.entries(modules)) {
  for (const action of actions) groupByAction.set(action, group)
}

export function accessMatrix(kb: MyKBAccess, catalog: string[], showAll: boolean) {
  const effective = new Set(kb.allowed_actions)
  const sources = kb.sources.map(source => new Set(source.actions))
  const groups = new Map<string, { action: string; allowed: boolean; hits: boolean[] }[]>()
  for (const action of new Set([...catalog, ...effective])) {
    const allowed = effective.has(action)
    if (!allowed && !showAll) continue
    const group = groupByAction.get(action) ?? 'other'
    if (!groups.has(group)) groups.set(group, [])
    groups.get(group)!.push({ action, allowed, hits: sources.map(set => allowed && set.has(action)) })
  }
  return Array.from(groups, ([group, rows]) => ({ group, rows }))
}
