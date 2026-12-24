import assert from 'node:assert/strict'
import test from 'node:test'
import { fixture } from '../../../test-utils/vueFixture.ts'

test('活动记录筛选仍可用，记录不传给助手', t => {
  const { vm } = fixture(t).component(new URL('./KnowledgeBaseActivitySettings.vue', import.meta.url), {
    'vue-i18n': { useI18n: () => ({ t: (key: string, params: unknown) => JSON.stringify({ key, params }), te: () => false, tm: () => ({}) }) },
    '@/stores/auth': { useAuthStore: () => ({}) },
    '@/i18n/auditActionRegistry': { AUDIT_ACTION_I18N_ROOTS: { kbActivity: 'activity' } },
    '@/i18n/auditActionLabel': { auditActionLabel: () => '' },
    '@/api/knowledge-base': {},
  }, { kbId: 'kb-1', active: false })
  vm.action = 'knowledge.update'
  vm.outcome = 'success'
  vm.entries = [{ id: 20, created_at: '2026-10-26T12:00:00Z' }, { id: 12, created_at: '2026-10-25T12:00:00Z' }]
  vm.hasMore = true
  assert.equal(vm.hasActiveFilters, true)
  assert.equal(vm.activityAssistantQuery, undefined)
  vm.action = ''
  vm.outcome = ''
  assert.equal(vm.hasActiveFilters, false)
})
