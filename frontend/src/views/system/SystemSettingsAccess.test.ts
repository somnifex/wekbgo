import { strict as assert } from 'node:assert'
import { test, type TestContext } from 'node:test'
import { fixture, flush } from '../../test-utils/vueFixture.ts'

const modeKey = 'auth.registration_mode'
const allowKey = 'auth.allow_all_users'
async function setup(t: TestContext, mode: string, permission: boolean, fail = false) {
  const writes: unknown[][] = []
  const errors: string[] = []
  const { vm } = fixture(t).component(new URL('./SystemSettings.vue', import.meta.url), {
    './GalleryPolicyEditor.vue': { default: {} },
    '@/i18n/systemSettingLabels': { settingLabel: () => 'Setting', settingEnumLabel: () => 'Option' },
    'lucide-vue-next': {},
    'vue-router': { useRoute: () => ({ query: {} }), useRouter: () => ({}) },
    'vue-i18n': { useI18n: () => ({ te: () => false, t: (key: string) => key }) },
    'tdesign-vue-next': { MessagePlugin: { error: (message: string) => errors.push(message), success() {} } },
    '@/utils/passwordPolicy': { PASSWORD_SPECIAL_CHARS: '' },
    '@/api/system': {
      listSystemSettings: async () => [{ key: modeKey, value: mode }, { key: allowKey, value: permission }],
      async updateSystemSetting(key: string, value: unknown) {
        writes.push([key, value])
        if (fail) throw new Error('failed')
        return { key, value }
      },
    },
  })
  await flush()
  return { vm, writes, errors }
}

for (const mode of ['closed', 'self_serve']) {
  for (const permission of [true, false]) {
    test('all-user access ' + mode + '/' + permission + ' previews actual visibility once and rolls back on cancel', async t => {
      const { vm, writes } = await setup(t, mode, permission)
      assert.equal(vm.allUsersAllowed, mode === 'closed' || permission)
      vm.editValues[allowKey] = !permission
      await vm.onChange(vm.settingsByKey.get(allowKey))
      assert.equal(vm.editValues[allowKey], permission)
      assert.equal(writes.length, 0)
      assert.match(vm.pendingChange.message, mode === 'closed' || !permission ? /accessGranted/ : /accessSuspended/)
      assert.doesNotMatch(vm.pendingChange.message, /Docker/)
      vm.pendingChange = null
      await vm.approveChange()
      assert.equal(writes.length, 0)
      vm.editValues[allowKey] = !permission
      await vm.onChange(vm.settingsByKey.get(allowKey))
      await Promise.all([vm.approveChange(), vm.approveChange()])
      assert.deepEqual(writes, [[allowKey, !permission]])
      assert.equal(vm.allUsersAllowed, mode === 'closed' || !permission)
    })
  }
}

test('registration change previews restored visibility and failed save restores the saved state', async t => {
  const { vm, writes, errors } = await setup(t, 'self_serve', false, true)
  vm.editValues[modeKey] = 'closed'
  await vm.onChange(vm.settingsByKey.get(modeKey))
  assert.match(vm.pendingChange.message, /bodyAuthRegistrationMode.*accessGranted/)
  await vm.approveChange()
  assert.deepEqual(writes, [[modeKey, 'closed']])
  assert.deepEqual(errors, ['failed'])
  assert.equal(vm.editValues[modeKey], 'self_serve')
  assert.equal(vm.allUsersAllowed, false)
})
