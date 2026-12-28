import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import test from 'node:test'
import { runInNewContext } from 'node:vm'
import ts from 'typescript'
import { mermaidConfig } from './mermaidConfig.ts'

const source = readFileSync(new URL('./mermaidShared.ts', import.meta.url), 'utf8')
const compiled = ts.transpileModule(source, {
  compilerOptions: { module: ts.ModuleKind.CommonJS, target: ts.ScriptTarget.ES2022 },
}).outputText

test('Mermaid shares initialization, retries failures and ignores a late theme', async () => {
  const themes: boolean[] = []
  let theme = 'light', loads = 0
  let release!: (value: { svg: string }) => void
  let notifyStart!: () => void
  const late = new Promise<{ svg: string }>(resolve => { release = resolve })
  const started = new Promise<void>(resolve => { notifyStart = resolve })
  const renderer = {
    initialize(config: ReturnType<typeof mermaidConfig>) {
      themes.push(config.themeVariables.darkMode)
      if (themes.length === 1) throw new Error('initialization failed')
    },
    parse() {},
    render() {
      if (theme === 'dark') {
        notifyStart()
        return late
      }
      return { svg: '<svg>light</svg>' }
    },
  }
  const api: any = {}
  runInNewContext(compiled, {
    exports: api,
    console: { error() {} },
    document: { documentElement: { getAttribute: () => theme } },
    require(name: string) {
      if (name === './mermaidConfig') return { mermaidConfig }
      if (name === 'mermaid') { loads++; return { __esModule: true, default: renderer } }
      return {}
    },
  })
  await api.renderMermaidInContainer({ querySelectorAll: () => [] })
  assert.equal(loads, 0)
  const render = () => api.renderMermaidToSvg('flowchart LR')
  assert.deepEqual(await Promise.all([render(), render()]), [null, null])
  assert.deepEqual(themes, [false])
  assert.equal(await render(), '<svg>light</svg>')
  const el = {
    textContent: 'flowchart LR', innerHTML: '', isConnected: true,
    querySelector: () => null, classList: { add() {} }, setAttribute() {},
  }
  const root = { querySelectorAll: () => [el], contains: () => true }
  theme = 'dark'
  const old = api.renderMermaidInContainer(root)
  await started
  theme = 'light'
  await api.renderMermaidInContainer(root, true)
  release({ svg: '<svg>dark</svg>' })
  await old
  assert.equal(el.innerHTML, '<svg>light</svg>')
  assert.deepEqual(themes, [false, false, true, false])
  assert.equal(loads, 1)
})
