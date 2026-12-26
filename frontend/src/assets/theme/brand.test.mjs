import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import test from 'node:test'
import { runInNewContext } from 'node:vm'
import { DOMParser } from '@xmldom/xmldom'

const asset = name => readFileSync(new URL('../../../public/' + name, import.meta.url))

test('明暗标志和方形图标共用原稿的五条路径与填充规则', () => {
  function artwork(name, viewBox) {
    const svg = new DOMParser().parseFromString(asset('brand/' + name).toString(), 'image/svg+xml')
    assert.equal(svg.documentElement.getAttribute('viewBox'), viewBox)
    assert.equal(Array.from(svg.getElementsByTagName('*')).filter(node =>
      ['transform', 'stroke', 'clip-path'].some(key => node.hasAttribute(key))).length, 0)
    const paths = Array.from(svg.getElementsByTagName('path'))
    assert.equal(paths.length, 5)
    return paths.map(path => [path.getAttribute('d'), path.getAttribute('fill-rule')])
  }
  const original = artwork('logo.svg', '-44 -42 880 592')
  assert.deepEqual(artwork('logo-dark.svg', '-44 -42 880 592'), original)
  assert.deepEqual(artwork('icon.svg', '-44 -186 880 880'), original)
})

test('移动端与标签页图标尺寸正确', () => {
  const dimensions = png => [png.readUInt32BE(16), png.readUInt32BE(20)]
  assert.deepEqual(dimensions(asset('brand/apple-touch-icon.png')), [180, 180])
  const ico = asset('favicon.ico')
  assert.equal(ico.readUInt16LE(4), 3)
  for (const [i, size] of [16, 32, 48].entries()) {
    const entry = 6 + i * 16
    assert.equal(ico[entry], size)
    assert.deepEqual(dimensions(ico.subarray(ico.readUInt32LE(entry + 12))), [size, size])
  }
})

test('首屏按账号读取主题，帮助页跟随系统，存储受限时可启动', () => {
  function boot(storage, help = false) {
    const media = { matches: true, addEventListener: (_, handler) => { media.change = handler } }
    const document = {
      documentElement: { setAttribute: (_, mode) => { media.mode = mode } },
      currentScript: { hasAttribute: key => help && key === 'data-help' },
    }
    runInNewContext(asset('brand/theme.js').toString(), {
      localStorage: { getItem: key => storage[key] }, document, matchMedia: () => media,
    })
    return media
  }
  assert.equal(boot(null).mode, 'light')
  assert.equal(boot({ WeKBGo_anon_theme: 'dark' }).mode, 'dark')
  const account = { wekbgo_user: '{"id":"42"}', WeKBGo_anon_theme: 'dark' }
  assert.equal(boot(account).mode, 'light')
  const media = boot({ ...account, WeKBGo_42_theme: 'system' }, true)
  assert.equal(media.mode, 'dark')
  media.matches = false
  media.change()
  assert.equal(media.mode, 'light')
})

test('明暗主题的主操作和常用文本满足 4.5 比 1 对比度', () => {
  function luminance(hex) {
    const rgb = hex.length === 3 ? [...hex].map(c => c + c) : hex.match(/../g)
    const [r, g, b] = rgb.map(channel => {
      const value = parseInt(channel, 16) / 255
      return value <= 0.04045 ? value / 12.92 : ((value + 0.055) / 1.055) ** 2.4
    })
    return 0.2126 * r + 0.7152 * g + 0.0722 * b
  }
  const rules = asset('brand/theme.css').toString().match(/\{[^}]+\}/g)
  assert.equal(rules.length, 2)
  for (const rule of rules) {
    const colors = Object.fromEntries(Array.from(rule.matchAll(/--app-([\w-]+):\s*#(\w+)/g),
      ([, key, hex]) => [key, luminance(hex)]))
    function check(fg, bg) {
      const [a, b] = [colors[fg], colors[bg]]
      assert.ok((Math.max(a, b) + 0.05) / (Math.min(a, b) + 0.05) >= 4.5, fg + ' / ' + bg)
    }
    check('on-brand', 'brand')
    for (const fg of ['brand-ink', 'body', 'subtle', 'brand']) {
      check(fg, 'page')
      check(fg, 'surface')
    }
  }
})
