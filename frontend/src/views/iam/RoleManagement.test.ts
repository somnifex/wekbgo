import assert from 'node:assert/strict'
import { test, type TestContext } from 'node:test'
import { fixture, flush } from '../../test-utils/vueFixture.ts'
import { modules, permissionState, summary, templates } from './rolePermissionMeta.ts'
import type { UpdateRolePayload } from '@/api/iam'

const catalog = Object.values(modules).flat().map(action => ({
  action, category: action.startsWith('iam.') ? 'iam' : 'kb', assignable: true, delegable: true,
}))
const i18n = { useI18n: () => ({ t: (key: string) => key }) }
const [reader, writer, admin, sync] = templates
const role = { ...sync, code: 'original', name: 'Original', revision: 4 }

interface EditorOptions {
  failure?: number
  iamSummary?: { delegable_actions: string[]; has_all_scope: boolean }
}

async function editor(t: TestContext, { failure, iamSummary }: EditorOptions = {}) {
  const updates: UpdateRolePayload[] = []
  const { vm } = fixture(t).component(new URL('./RoleManagement.vue', import.meta.url), {
    'vue-i18n': i18n,
    'tdesign-vue-next': { MessagePlugin: { success() {}, warning() {}, error() {} } },
    '@/stores/auth': { useAuthStore: () => ({ isSystemAdmin: !iamSummary, iamSummary, ensureIAMSummary() {} }) },
    '@/api/iam': {
      getPermissionCatalog: async () => ({ data: catalog }),
      listRoles: async () => ({ data: [] }),
      updateRole: async (_id: string, request: UpdateRolePayload) => {
        updates.push(request)
        if (failure) throw { $httpStatus: failure }
      },
    },
  })
  await flush()
  return { vm, updates }
}

test('filtered batch only changes visible editable flags, preserving the other column and hidden selections', t => {
  const { vm } = fixture(t).component(new URL('./components/RolePermissionMatrix.vue', import.meta.url), {
    'vue-i18n': i18n,
  }, {
    catalog, kind: 'hybrid', ceiling: new Set(['asset.view', 'asset.upload']), initial: permissionState(writer.permissions),
    modelValue: permissionState(writer.permissions), stats: summary(writer),
  })
  vm.query = 'asset.view'
  vm.setColumn(vm.current.items, 'allowed', false)
  assert.equal(vm.state['asset.view'].allowed, false)
  assert.equal(vm.state['asset.upload'].allowed, true)
  vm.query = 'asset.'
  vm.setColumn(vm.current.items, 'delegable', true)
  assert.equal(vm.state['asset.view'].delegable, true)
  assert.equal(vm.state['asset.upload'].delegable, true)
  assert.equal(vm.state['asset.preview'].delegable, false)
  assert.equal(vm.state['asset.view'].allowed, false)
  vm.filter = 'changed'
  assert.equal(vm.current.items.length, 2)
  vm.filter = 'risk'
  assert.equal(vm.current.items.length, 2)
  vm.filter = 'selected'
  assert.equal(vm.current.items.length, 5)
  vm.filter = 'unselected'
  assert.equal(vm.current.items.length, 4)
})

test('the sync template requires all-resource scope even with full delegation', async t => {
  const { vm } = await editor(t, { iamSummary: { delegable_actions: catalog.map(d => d.action), has_all_scope: false } })
  vm.open(null)
  assert.deepEqual(vm.presetCards.map((p: { available: boolean }) => p.available), [true, true, true, false, true])
  vm.apply(sync)
  assert.equal(vm.dirty, false)
})

test('all-resource scope does not override the delegation ceiling', async t => {
  const { vm } = await editor(t, { iamSummary: { delegable_actions: reader.permissions.map(p => p.action), has_all_scope: true } })
  assert.equal(vm.available(reader), true)
  assert.equal(vm.available(writer), false)
  assert.equal(vm.available(sync), false)
})

test('type switch waits for confirmation and submits both empty arrays with the original revision', async t => {
  const { vm, updates } = await editor(t)
  vm.open(role)
  assert.equal(vm.dirty, false)
  vm.switchKind('business')
  assert.equal(vm.form.kind, 'iam')
  assert.equal(vm.stats.delegable, 33)
  vm.accept()
  vm.submit()
  assert.equal(vm.dialog.mode, 'save')
  assert.equal(updates.length, 0)
  await vm.commit()
  assert.equal(updates[0].kind, 'business')
  assert.equal(updates[0].revision, 4)
  assert.equal(updates[0].permissions?.length, 0)
  assert.equal(updates[0].scopes?.length, 0)
})

test('template risk review, overwrite, and close guards preserve identity and draft', async t => {
  const { vm } = await editor(t)
  vm.open(null)
  vm.form.code = 'test'
  vm.form.name = 'Test'
  vm.apply(admin)
  vm.submit()
  assert.equal(vm.dialog.mode, 'save')
  vm.dismiss()
  vm.closeDrawer(false)
  assert.equal(vm.prompt.message, 'iam.roles.discard')
  assert.equal(vm.drawerVisible, true)
  vm.accept()
  assert.equal(vm.drawerVisible, false)
  vm.open(role)
  vm.apply(reader)
  assert.equal(vm.form.kind, 'iam')
  vm.accept()
  assert.equal(vm.form.code, role.code)
  assert.equal(vm.stats.allowed, 8)
  assert.equal(vm.diff.delegable.removed.length, 33)
})

test('metadata-only edits do not resubmit grants or trigger a permission review', async t => {
  const { vm, updates } = await editor(t)
  vm.open(role)
  vm.form.name = 'Changed'
  vm.submit()
  await flush()
  assert.equal(updates[0].name, 'Changed')
  assert.equal(updates[0].permissions, undefined)
  assert.equal(updates[0].scopes, undefined)
})

for (const status of [403, 409]) {
  test('save failure keeps the draft and revision ' + status, async t => {
    const { vm, updates } = await editor(t, { failure: status })
    vm.open(role)
    vm.form.scopes = [{ resource_type: 'user', resource_id: ' ' }]
    vm.submit()
    assert.equal(vm.dialog, null)
    vm.form.scopes[0].resource_id = 'alice'
    vm.submit()
    assert.equal(vm.dialog.mode, 'save')
    await vm.commit()
    assert.equal(vm.drawerVisible, true)
    assert.ok(vm.saveError)
    assert.equal(vm.form.scopes[0].resource_id, 'alice')
    assert.equal(vm.stats.delegable, 33)
    assert.equal(vm.editingRole.revision, 4)
    assert.equal(updates.length, 1)
    assert.equal(updates[0].permissions, undefined)
  })
}
