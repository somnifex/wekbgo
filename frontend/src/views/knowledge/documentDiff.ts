import { diffWikiLines } from '../../utils/wikiLineDiff'

export interface ComparisonLine {
  left?: { number: number; text: string }
  right?: { number: number; text: string }
  changed: boolean
}

// 连续增删按各自的原行号配对，缺行留空。两侧共享一个滚动区域和行高。
export function documentDiff(left: string, right: string): ComparisonLine[] {
  const rows: ComparisonLine[] = []
  let a = 0,
    b = 0,
    i = 0,
    j = 0
  for (const { type, text } of diffWikiLines(left, right)) {
    if (type === 'same') {
      rows.push({ left: { number: ++a, text }, right: { number: ++b, text }, changed: false })
      i = j = rows.length
    } else {
      const at = type === 'del' ? i++ : j++
      const row = (rows[at] ??= { changed: true })
      if (type === 'del') row.left = { number: ++a, text }
      else row.right = { number: ++b, text }
    }
  }
  return rows
}
