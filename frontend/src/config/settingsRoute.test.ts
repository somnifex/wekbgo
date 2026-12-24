import assert from 'node:assert/strict'
import test from 'node:test'

import {
  buildSettingsRouteQuery,
  integrationSectionKey,
  isIntegrationSection,
  settingsQueryUnchanged,
} from './settingsRoute'

test('settings nav writes section, and keeps a system-settings panel only there', () => {
  assert.deepEqual(
    buildSettingsRouteQuery('models', {
      section: 'system-global',
      tab: 'im',
      agentId: 'agt_1',
    }),
    { section: 'models' },
  )
  assert.deepEqual(
    buildSettingsRouteQuery('general', { section: 'system-global' }),
    { section: 'general' },
  )
  assert.deepEqual(
    buildSettingsRouteQuery('runtime-queues', { section: 'system-global' }),
    { section: 'runtime-queues' },
  )
  assert.deepEqual(
    buildSettingsRouteQuery('system-global', { section: 'system-global', panel: 'users', tab: 'im' }),
    { section: 'system-global', panel: 'users' },
  )
  assert.deepEqual(
    buildSettingsRouteQuery('models', { section: 'system-global', panel: 'users' }),
    { section: 'models' },
  )
  assert.deepEqual(
    buildSettingsRouteQuery('system-global', { section: 'system-global', panel: 'billing' }),
    { section: 'system-global' },
  )
  assert.deepEqual(
    buildSettingsRouteQuery(integrationSectionKey('mcpserver'), {
      section: 'integrations',
      tab: 'im',
    }),
    { section: 'integration-mcpserver' },
  )
  assert.deepEqual(
    buildSettingsRouteQuery(integrationSectionKey('api'), {
      section: 'integrations',
      tab: 'im',
      agentId: 'agt_1',
    }),
    { section: 'integration-api', agentId: 'agt_1' },
  )
})

test('仅当前 API 与 MCP 导航键属于集成页', () => {
  assert.equal(isIntegrationSection('integration-api'), true)
  assert.equal(isIntegrationSection('integration-mcpserver'), true)
  for (const section of ['models', 'integration-unknown', 'integration-cli', 'integration-chrome']) {
    assert.equal(isIntegrationSection(section), false)
  }
})

test('canonical settings query skips a redundant replace', () => {
  assert.equal(
    settingsQueryUnchanged(
      { section: 'integration-mcpserver' },
      { section: 'integration-mcpserver' },
    ),
    true,
  )
  assert.equal(
    settingsQueryUnchanged(
      { section: 'integrations', tab: 'claw' },
      { section: 'integration-mcpserver' },
    ),
    false,
  )
  assert.equal(
    settingsQueryUnchanged(
      { section: 'system-global', panel: 'users' },
      { section: 'system-global', panel: 'access' },
    ),
    false,
  )
})
