import { h, render } from 'vue'
import type { LucideIcon } from 'lucide-vue-next'

// Markdown 和全屏图表使用原生 DOM。仅序列化 Lucide 组件，不挂载额外 Vue 应用。
export function inlineIcon(icon: LucideIcon, size: number, className = '') {
  if (typeof document === 'undefined') return ''
  const host = document.createElement('span')
  render(h(icon, { size, class: className, strokeWidth: 1.8, 'aria-hidden': true }), host)
  const markup = host.innerHTML
  render(null, host)
  return markup
}
