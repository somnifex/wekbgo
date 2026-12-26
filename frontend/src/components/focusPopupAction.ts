import type { VNode } from 'vue'

// TDesign 在进入动画开始前隐藏弹层，等按钮可见后再聚焦。
export function focusPopupAction(node: VNode) {
  const panel = node.el as HTMLElement
  const focusWhenVisible = () => {
    if (!panel.isConnected) return
    if (getComputedStyle(panel).visibility === 'hidden') {
      requestAnimationFrame(focusWhenVisible)
      return
    }
    panel.querySelector<HTMLButtonElement>('button')?.focus({ preventScroll: true })
  }
  requestAnimationFrame(focusWhenVisible)
}
