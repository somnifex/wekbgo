export const modes: Record<string, string> = {
  auto: '自动',
  hybrid: '混合检索',
  wiki: 'Wiki',
  graph: '知识图谱',
  combined: '组合检索',
}
export const kinds: Record<string, string> = {
  document: '文档',
  chunk: '分块',
  faq: '问答',
  wiki: 'Wiki 页面',
  section: 'Wiki 章节',
  evidence: '多条证据',
  path: '图谱路径',
  target: '目标实体',
}
const states: Record<string, string> = {
  pending: '排队中',
  running: '运行中',
  completed: '已完成',
  failed: '失败',
  canceled: '已取消',
  partial: '部分成功',
  ok: '成功',
  empty: '暂无数据',
  text_only: '仅文本检索',
  unavailable: '不可用',
  truncated: '已截断',
  degraded: '已降级',
  no_answer: '无答案',
  false_positive: '误召回',
  p50_ms: '中位耗时',
  p95_ms: 'P95 耗时',
  threshold_degraded: '已降低阈值',
  fallback_top1: '仅保留首条',
  all_below_threshold: '均低于阈值',
  model_error: '模型调用失败',
  model_unavailable: '模型不可用',
  no_model: '未配置模型',
  disabled: '未启用',
  no_candidates: '无候选结果',
  no_query: '问题为空',
}
export const stateLabel = (state: string) => states[state] || '未知状态'
export const sourceLabel = (key: string) =>
  (({ ...modes, rerank: '重排' }) as Record<string, string>)[key.split(':').pop()!] || '其他来源'
export const splitValues = (text: string) =>
  text
    .split(/[,，|]/)
    .map((value) => value.trim())
    .filter(Boolean)
export interface Metrics {
  hit: number
  precision: number
  recall: number
  rr: number
  complete: number
  ndcg: number
  false_positive?: boolean
}

export function taskTheme(state: string) {
  switch (state) {
    case 'succeeded':
    case 'completed':
    case 'ok':
      return 'success'
    case 'failed':
    case 'model_error':
      return 'danger'
    case 'blocked':
    case 'conflict':
    case 'permission_revoked':
    case 'degraded':
    case 'partial':
    case 'unavailable':
      return 'warning'
    case 'running':
    case 'mapped':
      return 'primary'
    default:
      return 'default'
  }
}
