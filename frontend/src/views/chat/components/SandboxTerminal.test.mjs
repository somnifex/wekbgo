import assert from 'node:assert/strict'
import test from 'node:test'
import { readFileSync } from 'node:fs'

const terminal = readFileSync(new URL('./SandboxTerminal.vue', import.meta.url), 'utf8')
const theme = readFileSync(new URL('../../../assets/theme/theme.css', import.meta.url), 'utf8')

test('xterm palette keeps prompt green but ls directories blue', () => {
  assert.match(theme, /--td-brand-color-4: #07c05f/)
  assert.match(terminal, /brightGreen: '#07c05f'/)
  assert.match(terminal, /brightBlue: '#729fcf'/)
  assert.doesNotMatch(terminal, /brightBlue: '#07c05f'/)
  assert.match(terminal, /brightCyan: '#34e2e2'/)
  assert.doesNotMatch(terminal, /brightCyan: '#08dd6e'/)
})

test('hidden terminal does not resize the live PTY to a zero-size fit', () => {
  assert.match(terminal, /function containerHasPtySize/)
  assert.match(terminal, /clientWidth >= 20/)
  assert.match(terminal, /clientHeight >= 20/)
  const start = terminal.indexOf('function applyFit')
  const end = terminal.indexOf('function fitAndFocus')
  assert.ok(start >= 0 && end > start)
  const applyFit = terminal.slice(start, end)
  assert.match(applyFit, /containerHasPtySize\(\)/)
  assert.match(applyFit, /xterm\.cols < 2 \|\| xterm\.rows < 2/)
})

test('PTY output attaches after the first fit so FitAddon cannot wipe the prompt', () => {
  const start = terminal.indexOf('function mountTerminal')
  const end = terminal.indexOf('function unmountTerminal')
  assert.ok(start >= 0 && end > start)
  const mount = terminal.slice(start, end)
  const fitAt = mount.indexOf('applyFit()')
  const outputAt = mount.indexOf('terminal.onOutput')
  assert.ok(fitAt >= 0, 'mountTerminal must fit xterm')
  assert.ok(outputAt >= 0, 'mountTerminal must attach PTY output')
  assert.ok(
    fitAt < outputAt,
    'FitAddon.fit() clears the renderer when cols/rows change; flushing the buffered prompt before that fit leaves an empty cursor until the next keystroke',
  )
  assert.match(terminal, /xterm\.refresh\(0,\s*xterm\.rows\s*-\s*1\)/)
})

test('empty PTY screen is nudged with SIGWINCH, not keystrokes', () => {
  assert.match(terminal, /schedulePromptNudge/)
  assert.match(terminal, /estimatePtySize/)
  assert.match(terminal, /resize\(cols,\s*rows\s*-\s*1\)/)
  assert.doesNotMatch(terminal, /sendInput\(PTY_PROMPT_NUDGE\)/)
  assert.doesNotMatch(terminal, /sendInput\('\\x0c'\)/)
  assert.doesNotMatch(terminal, /sendInput\('\\r'\)/)
})

test('panel open looks up a running sandbox and only provisions on an explicit click', () => {
  assert.match(terminal, /connectLookup/)
  assert.match(terminal, /onMounted\(\(\) => \{\s*connectLookup\(\)/)
  assert.match(terminal, /connect\(\{ provision: false/)
  assert.match(terminal, /connect\(\{ provision: true/)
  assert.match(terminal, /status === 'paused'/)
  assert.match(terminal, /chat\.sandbox\.paused/)
  assert.doesNotMatch(terminal, /not_started/)
})

test('a non-reattachable (Docker) terminal never redials silently after ready', () => {
  const composable = readFileSync(
    new URL('../../../composables/useSandboxTerminal.ts', import.meta.url),
    'utf8',
  )
  assert.match(composable, /reattachable\.value = frame\.reattachable !== false/)
  assert.match(composable, /if \(readyReceived && !reattachable\.value\) return\s*scheduleReconnect\(\)/)
  assert.match(composable, /code === 'SANDBOX_PAUSED' \|\| code === 'SANDBOX_STOPPED'/)
  assert.match(terminal, /chat\.sandbox\.idleDisconnectedNewShell/)
  assert.match(terminal, /chat\.sandbox\.disconnectedNewShell/)
  assert.match(terminal, /chat\.sandbox\.stopped/)
})
