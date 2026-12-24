import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import test, { type TestContext } from 'node:test'
import { reactive } from 'vue'
import { fixture, flush } from '../test-utils/vueFixture.ts'

function setup(t: TestContext, options: {
  admin?: boolean
  newUser?: boolean
  settings?: boolean
} = {}) {
  const saved = new Map<string, string>()
  const f = fixture(t, {
    getItem: key => saved.get(key) ?? null,
    setItem: (key, value) => { saved.set(key, value) },
    removeItem: key => { saved.delete(key) },
  })
  const guides = f.evaluate(readFileSync(new URL('../config/contextualGuides.ts', import.meta.url), 'utf8'), {})
  if (!options.newUser) saved.set(guides.GLOBAL_USER_GUIDE_KEY, '1')
  const ui = reactive({
    showSettingsModal: options.settings ?? false,
    expandSidebar() {},
    openSettings() { this.showSettingsModal = true },
    closeSettings() { this.showSettingsModal = false },
  })
  const dependencies = {
    '@/config/contextualGuides': guides,
    '@/stores/ui': { useUIStore: () => ui },
    '@/stores/auth': { useAuthStore: () => ({ isSystemAdmin: !!options.admin }) },
  }
  const mount = () => f.component(new URL('./NewUserGuide.vue', import.meta.url), dependencies)
  return { ...f, mount, ui, guides, saved, dependencies }
}

test('existing users can start page tours without an assistant introduction', async t => {
  const f = setup(t)
  const { vm } = f.mount()
  assert.equal(f.guides.isGlobalUserGuideDone(), true)
  assert.deepEqual(Array.from(vm.steps, (step: any) => step.key), ['welcome', 'knowledge', 'settings', 'done'])
  t.mock.timers.tick(1000)
  assert.equal(vm.active, false)
  f.guides.openNewUserGuide()
  assert.equal(vm.active, true)
})

test('new users see KBgo features once and guide-owned settings close on finish', async t => {
  const f = setup(t, { newUser: true, admin: true })
  const first = f.mount()
  t.mock.timers.tick(700)
  assert.equal(first.vm.active, true)
  assert.deepEqual(Array.from(first.vm.steps, (step: any) => step.key), ['welcome', 'knowledge', 'settings', 'models', 'done'])
  const models = first.vm.steps.find((step: any) => step.key === 'models')
  assert.equal(models.optional, true)
  models.before()
  assert.equal(f.ui.showSettingsModal, true)
  first.vm.onFinish()
  assert.equal(f.ui.showSettingsModal, false)
  first.close()
  const next = f.mount()
  t.mock.timers.tick(1000)
  assert.equal(next.vm.active, false)
})

test('the tour waits for settings and cancels pending work on unmount', async t => {
  const f = setup(t, { newUser: true, settings: true })
  const first = f.mount()
  t.mock.timers.tick(1000)
  assert.equal(first.vm.active, false)
  f.ui.closeSettings()
  await flush()
  t.mock.timers.tick(700)
  assert.equal(first.vm.active, true)
  first.close()
  const pending = f.mount()
  pending.close()
  t.mock.timers.tick(1000)
  assert.equal(pending.vm.active, false)
})
