import assert from 'node:assert/strict'
import test from 'node:test'
import { IAM_SETTINGS_SECTIONS, SYSTEM_ADMIN_SETTINGS_SECTIONS } from './settingsAccess'

test('系统管理员维护系统资源，普通账号可访问个人信息', () => {
  for (const key of ['models','defaults','storage','parser','vectorstore','system','system-global','platform-api-keys','service-accounts','system-audit-log']) assert.ok(SYSTEM_ADMIN_SETTINGS_SECTIONS.has(key))
  for (const key of ['userprofile','general']) assert.ok(!SYSTEM_ADMIN_SETTINGS_SECTIONS.has(key))
  for (const key of ['iam-roles','iam-audit-log']) {
    assert.ok(IAM_SETTINGS_SECTIONS.has(key))
    assert.ok(!SYSTEM_ADMIN_SETTINGS_SECTIONS.has(key))
  }
})
