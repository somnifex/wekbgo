import assert from 'node:assert/strict'
import test from 'node:test'
import { createRenderer, h } from 'vue'
import { renderToString } from 'vue/server-renderer'
import { tdLucideIcons } from './tdLucideIcons.ts'

test('TDesign 的图标以 Lucide 渲染并保留组件状态类', async () => {
  for (const [key, icon] of Object.entries(tdLucideIcons)) {
    const svg = await renderToString(h(icon, { class: 't-input__suffix-clear' }))
    assert.match(svg, /class="lucide [^"]*t-icon t-icon-[-a-z0-9]+ t-input__suffix-clear"/, key)
    assert.match(svg, /width="1em" height="1em"/, key)
    assert.match(svg, /stroke-width="1.8"/, key)
  }
})

test('关闭图标把点击事件交给使用它的控件', () => {
  let clicked = 0
  const renderer = createRenderer({
    createElement: tag => ({ tag }),
    patchProp: (node, key, _, value) => { node[key] = value },
    insert: (node, parent) => { parent.child = node },
    remove: () => {},
  })
  const container = {}
  renderer.render(h(tdLucideIcons.CloseIcon, { onClick: () => clicked++ }), container)
  assert.equal(container.child.tag, 'svg')
  container.child.onClick()
  assert.equal(clicked, 1)
})
