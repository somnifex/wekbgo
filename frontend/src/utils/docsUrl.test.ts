import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import test from 'node:test'
import { DOC_PAGES, docsUrl, type DocPage } from './docsUrl'

test('帮助链接指向随前端构建的本地页面和有效章节', () => {
  for (const page of Object.keys(DOC_PAGES) as DocPage[]) {
    const [path, anchor] = docsUrl(page).split('#')
    assert.equal(path, '/help.html')
    const html = readFileSync(new URL('../../public' + path, import.meta.url), 'utf8')
    if (anchor) assert.ok(html.includes('id="' + anchor + '"'), page)
  }
})

test('帮助链接保留子路径部署前缀', () => {
  assert.equal(docsUrl('home', '/wekbgo/'), '/wekbgo/help.html')
  assert.equal(docsUrl('models', '/wekbgo'), '/wekbgo/help.html#models')
})
