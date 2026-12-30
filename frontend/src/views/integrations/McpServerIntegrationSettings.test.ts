import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { runInNewContext } from 'node:vm'
import test from 'node:test'
import { compileScript, parse } from '@vue/compiler-sfc'
import ts from 'typescript'
import * as vue from 'vue'
import * as integration from './mcpServerIntegration'

function compileSettings(file: string) {
  const filename = new URL(file, import.meta.url)
  const { descriptor } = parse(readFileSync(filename, 'utf8'))
  const script = compileScript(descriptor, { id: 'mcp-server-settings-test' }).content
    .replace(/__expose\([^;]*\);/g, '')
    .replace('return __returned__', '__expose(__returned__); return __returned__')
  const compiled = ts.transpileModule(script, {
    compilerOptions: { module: ts.ModuleKind.CommonJS, target: ts.ScriptTarget.ES2022 },
  }).outputText
  return { compiled, descriptor }
}
const { compiled, descriptor } = compileSettings('./McpServerIntegrationSettings.vue')
const api = compileSettings('./ApiIntegrationSettings.vue')

const flush = async () => {
  await new Promise<void>(resolve => setImmediate(resolve))
  await vue.nextTick()
}

async function fixture(componentCode = compiled) {
  const calls = { preview: 0 }
  const endpoint = {
    id: 'endpoint', name: 'Docs', description: '', enabled: true,
    user_role_ids: ['ur-1'], action_mode: 'inherit', allowed_actions: [],
    authorization_status: 'role_bound',
    knowledge_base_ids: ['granted-kb'], tools: ['ask'], default_agent_id: 'agent',
    rate_limit_per_minute: 60,
  }
  const warnings: string[] = []
  const updates: unknown[] = []
  const dependencies: Record<string, unknown> = {
    'lucide-vue-next': {},
    vue,
    'vue-i18n': { useI18n: () => ({ t: (key: string) => key }) },
    'tdesign-vue-next': { MessagePlugin: { error: assert.fail, success() {}, warning: (text: string) => warnings.push(text) } },
    '@/utils/clipboard': { copyWithToast: assert.fail },
    '@/utils/mcpBaseUrl': { resolveMcpBaseUrl: () => '' },
    '@/composables/useApiBaseUrlDisplay': { useApiBaseUrlDisplay: () => ({ apiBaseUrlDisplay: vue.ref('https://example.com') }) },
    '@/components/settings/SettingDrawer.vue': { default: {} },
    '@/components/LocalDateTime.vue': { default: {} },
    '@/api/iam': {
      listMyRoles: async () => ({
        data: [
          { id: 'ur-1', role_id: 'r-1', role_code: 'reader', role_name: 'Reader', role_kind: 'business', role_status: 'active', assignable_to_key: true, revoked_at: null },
          { id: 'ur-2', role_id: 'r-2', role_code: 'nobind', role_name: 'NoBind', role_kind: 'business', role_status: 'active', assignable_to_key: false, revoked_at: null },
        ],
      }),
      previewMyCredentialScope: async () => {
        calls.preview++
        if (calls.preview > 5) throw new Error('Unexpected repeated preview')
        return {
          data: {
            available_knowledge_bases: [
              { kb_id: 'own-kb', kb_name: 'Own knowledge base', role_actions: ['kb.view', 'search.execute'], effective_actions: ['kb.view', 'search.execute'] },
              { kb_id: 'granted-kb', kb_name: 'Granted knowledge base', role_actions: ['kb.view', 'search.execute'], effective_actions: ['kb.view', 'search.execute'] },
            ],
            effective_knowledge_bases: [
              { kb_id: 'granted-kb', kb_name: 'Granted knowledge base', role_actions: ['kb.view', 'search.execute'], effective_actions: ['kb.view', 'search.execute'] },
            ],
            available_actions: ['kb.view', 'search.execute', 'asset.upload'],
            effective_actions: ['kb.view', 'search.execute'],
            read_only_actions: ['kb.view', 'search.execute'],
          },
        }
      },
    },
    '@/api/mcp-endpoint': {
      updateMcpEndpoint: async (id: string, body: unknown) => updates.push([id, body]),
      createMcpEndpoint: async (body: unknown) => ({ data: { ...endpoint, ...body as object, token: 'tok' } }),
      deleteMcpEndpoint: async () => ({}),
      rotateMcpEndpointToken: async () => ({ data: { ...endpoint, token: 'tok2' } }),
      listMcpEndpoints: async () => ({ data: [endpoint] }),
      getMcpEndpointToolCatalog: async () => ({ data: {
        groups: ['chat'], tools: [{ name: 'ask', group: 'chat', destructive: false }], default_tools: ['ask'],
      } }),
    },
    './mcpServerIntegration': integration,
    '@/api/keys': { listMyKeys: async () => ({ data: [] }) },
    '@/config/apiKeyCapabilities': { APPLICATION_CAPABILITIES: [] },
    '@/utils/api-base': { getApiBaseUrl: () => '' },
    './knowledgeExample': {},
  }
  const exports: any = {}
  runInNewContext(componentCode, {
    URL, location: { origin: 'http://localhost' },
    exports,
    require(name: string) {
      assert.ok(name in dependencies, `Unexpected dependency: ${name}`)
      return dependencies[name]
    },
  })
  const component = exports.default
  component.render = () => null
  const renderer = vue.createRenderer<any, any>({
    createElement: () => ({}), createText: () => ({}), createComment: () => ({}),
    insert() {}, remove() {}, setElementText() {}, setText() {}, patchProp() {},
    parentNode: () => null, nextSibling: () => null,
  })
  const app = renderer.createApp(component)
  const state: any = app.mount({})
  await flush()
  return { state, endpoint, calls, warnings, updates, close: () => app.unmount() }
}

test('loads assignable roles and previews authorized KBs when opening configuration', async t => {
  const f = await fixture()
  t.after(f.close)
  assert.deepEqual(f.state.assignableRoles.map((r: any) => r.id), ['ur-1'])
  f.state.openCreate()
  await flush()
  assert.equal(f.calls.preview, 1)
  assert.deepEqual(Array.from(f.state.kbOptions, (o: any) => ({ ...o })), [
    { value: 'own-kb', label: 'Own knowledge base' },
    { value: 'granted-kb', label: 'Granted knowledge base' },
  ])
  f.state.applyReadOnlyPreset()
  assert.equal(f.state.form.action_mode, 'restricted')
  assert.deepEqual([...f.state.form.allowed_actions], ['kb.view', 'search.execute'])
})

test('saving requires bound role and authorized knowledge base', async t => {
  const f = await fixture()
  t.after(f.close)
  f.state.openCreate()
  await flush()
  f.state.form.name = 'Docs'
  f.state.form.user_role_ids = []
  await f.state.saveForm()
  assert.equal(f.warnings.at(-1), 'iam.credentials.rolesRequired')

  f.state.form.user_role_ids = ['ur-1']
  await flush()
  f.state.form.knowledge_base_ids = []
  await f.state.saveForm()
  assert.equal(f.warnings.at(-1), 'integrations.mcpserver.scopeRequired')
})

test('re-enabling requires explicit confirmation, including a direct toggle', async t => {
  assert.match(descriptor.template!.content, /<t-dialog [^>]*attach="body"/)
  const f = await fixture()
  t.after(f.close)
  const disabled = { ...f.endpoint, enabled: false }
  await f.state.toggleEnabled(disabled)
  assert.equal(f.state.reenable.name, 'Docs')
  f.state.reenable = null
  await f.state.confirmReenable()
  assert.equal(f.updates.length, 0)
  f.state.openEdit(disabled)
  await flush()
  f.state.form.enabled = true
  await f.state.saveForm()
  assert.equal(f.updates.length, 0)
  await f.state.confirmReenable()
  await f.state.confirmReenable()
  assert.equal(f.updates.length, 1)
})
test('API key preview runs once per change and stops after closing', async t => {
  const f = await fixture(api.compiled)
  t.after(f.close)
  f.state.open()
  await flush()
  assert.equal(f.calls.preview, 1)
  f.state.form.knowledge_base_ids = ['granted-kb']
  await flush()
  assert.equal(f.calls.preview, 2)
  f.state.applyReadOnlyPreset()
  await flush()
  assert.equal(f.calls.preview, 3)
  assert.deepEqual([...f.state.form.allowed_actions], ['kb.view', 'search.execute'])
  f.state.editing = false
  await flush()
  assert.equal(f.state.preview, null)
  assert.equal(f.calls.preview, 3)
})
