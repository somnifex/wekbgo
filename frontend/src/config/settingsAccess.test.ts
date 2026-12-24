import assert from 'node:assert/strict'
import test from 'node:test'
import { SYSTEM_ADMIN_SETTINGS_SECTIONS } from './settingsAccess'

test('系统管理员维护系统资源，普通账号可访问个人信息', () => {
  for (const key of ['models','defaults','storage','parser','vectorstore','system-global','platform-api-keys','system-audit-log']) assert.ok(SYSTEM_ADMIN_SETTINGS_SECTIONS.has(key))
  for (const key of ['userprofile','general']) assert.ok(!SYSTEM_ADMIN_SETTINGS_SECTIONS.has(key))
})
