import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import test from 'node:test'
import { runInNewContext } from 'node:vm'
import ts from 'typescript'
import { computed } from 'vue'
import { INTEGRATION_PREVIEW_ITEMS } from '../../config/integrations'
import { integrationSectionKey } from '../../config/settingsRoute'

// Exercise the actual sidebar grouping without mounting the settings panels.
const source = readFileSync(new URL('./Settings.vue', import.meta.url), 'utf8')
const script = source.match(/<script setup lang="ts">([\s\S]*?)<\/script>/)![1]!
const ast = ts.createSourceFile('Settings.ts', script, ts.ScriptTarget.Latest, true)
const grouping = ast.statements.find((statement) =>
  ts.isVariableStatement(statement) && statement.declarationList.declarations.some(
    (declaration) => ts.isIdentifier(declaration.name) && declaration.name.text === 'navGroups',
  ),
)
assert.ok(grouping, 'Settings must define sidebar groups')
const compiled = ts.transpileModule(grouping.getText(ast), {
  compilerOptions: { target: ts.ScriptTarget.ES2022 },
}).outputText

function integrationMenu(visibleKeys: string[]): string[] {
  const groups = runInNewContext(`${compiled}\nnavGroups.value`, {
    computed,
    navItems: { value: visibleKeys.map((key) => ({ key })) },
    t: (key: string) => key,
    integrationSectionKey,
    INTEGRATION_PREVIEW_ITEMS,
  }) as Array<{ key: string; items: Array<{ key: string }> }>
  const integrationGroup = groups.find((group) => group.key === 'integrations')
  return Array.from(integrationGroup?.items ?? [], (item) => item.key)
}

const integrationKeys = INTEGRATION_PREVIEW_ITEMS.map((item) => integrationSectionKey(item.key))

test('settings sidebar includes every registered integration, in navigation order', () => {
  assert.deepEqual(integrationMenu(['general', ...integrationKeys]), integrationKeys)
})

test('settings sidebar preserves visibility filtering', () => {
  const visible = integrationKeys.filter((key) => key !== 'integration-api' && key !== 'integration-im')
  assert.deepEqual(integrationMenu(visible), visible)
  assert.deepEqual(integrationMenu(['general']), [])
})

// Keep navigation tests tied to the real close handler, without mounting
// settings panels that require backend services.
const closeHandler = ast.statements.find((statement) =>
  ts.isVariableStatement(statement) && statement.declarationList.declarations.some(
    (declaration) => ts.isIdentifier(declaration.name) && declaration.name.text === 'handleClose',
  ),
)
assert.ok(closeHandler, 'Settings must define a close handler')
const compiledClose = ts.transpileModule(closeHandler.getText(ast), {
  compilerOptions: { target: ts.ScriptTarget.ES2022 },
}).outputText

function closeSettings(back: unknown, section = 'members', path = '/platform/settings'): string[] {
  const actions: string[] = []
  class FocusedElement {
    blur() { actions.push('blur') }
  }
  runInNewContext(`${compiledClose}\nhandleClose()`, {
    document: { activeElement: new FocusedElement() },
    HTMLElement: FocusedElement,
    route: { path, query: { section } },
    uiStore: { closeSettings: () => actions.push('close') },
    router: {
      options: { history: { state: { back } } },
      push: (target: string) => actions.push(`push:${target}`),
      back: () => actions.push('back'),
    },
  })
  return actions
}

test('closing a directly opened settings route stays in the application', () => {
  for (const back of [null, undefined, '', 'https://example.com/', '//example.com/', '/login']) {
    assert.deepEqual(closeSettings(back), ['blur', 'close', 'push:/platform/knowledge-bases'])
  }
})

test('closing settings preserves a known in-app previous route', () => {
  for (const back of ['/platform/knowledge-bases', '/platform/chat/session-123']) {
    assert.deepEqual(closeSettings(back), ['blur', 'close', 'back'])
  }
})

test('closing system settings retains its explicit knowledge-base destination', () => {
  for (const section of ['model-catalog', 'system-global', 'runtime-queues', 'platform-api-keys', 'service-accounts', 'iam-roles', 'iam-audit-log', 'system-audit-log']) {
    assert.deepEqual(closeSettings('/platform/chat/session-123', section), [
      'blur', 'close', 'push:/platform/knowledge-bases',
    ])
  }
})

test('closing an overlaid settings panel leaves the underlying route alone', () => {
  assert.deepEqual(closeSettings(null, 'general', '/platform/chat/session-123'), ['blur', 'close'])
})

const select = ast.statements.find((statement) =>
  ts.isFunctionDeclaration(statement) && statement.name?.text === 'selectSection',
)
assert.ok(select)
const compiledSelect = ts.transpileModule(select.getText(ast), {
  compilerOptions: { target: ts.ScriptTarget.ES2022 },
}).outputText

function openSection(requested: unknown, admin = false, loaded = true) {
  const registered = ['general', 'userprofile', 'system', 'models', 'storage']
  const visibleKeys = admin ? registered.slice(0, -1) : registered.slice(0, 2)
  const items = (keys: string[]) => ({ value: keys.map(key => ({ key })) })
  const changed: string[] = []
  const warnings: string[] = []
  const currentSection = { value: '' }
  runInNewContext(compiledSelect + '\nselectSection(requested)', {
    requested, currentSection, currentSubSection: { value: '' },
    authStore: { user: loaded ? { id: 'test' } : null }, visible: { value: true },
    registeredItems: items(registered), navItems: items(visibleKeys),
    MessagePlugin: { warning: (key: string) => warnings.push(key) },
    t: (key: string) => key,
    canSeeSection: () => admin,
    syncSettingsRoute: (key: string) => changed.push(key),
  })
  return { section: currentSection.value, changed, warnings }
}

test('retired, unknown and repeated settings parameters open the first accessible section', () => {
  for (const section of ['tenant', 'members', 'unknown', 'integration-missing', '', null, ['models', 'general']]) {
    assert.deepEqual(openSection(section), { section: 'general', changed: ['general'], warnings: [] })
  }
})

test('settings navigation waits for identity, distinguishes permission and capability, and preserves valid destinations', () => {
  assert.deepEqual(openSection('models', false, false), { section: '', changed: [], warnings: [] })
  assert.deepEqual(openSection('system'), { section: 'general', changed: ['general'], warnings: ['settings.roleDenied.title'] })
  assert.deepEqual(openSection('system', true), { section: 'system', changed: ['system'], warnings: [] })
  assert.deepEqual(openSection('models'), { section: 'general', changed: ['general'], warnings: ['settings.roleDenied.title'] })
  assert.deepEqual(openSection('storage', true), { section: 'general', changed: ['general'], warnings: ['settings.capabilityUnavailable'] })
  assert.deepEqual(openSection('models', true), { section: 'models', changed: ['models'], warnings: [] })
})
