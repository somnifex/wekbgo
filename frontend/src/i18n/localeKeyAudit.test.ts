import { settingLabel, settingEnumLabel } from './systemSettingLabels.ts'
import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { createI18n } from 'vue-i18n'
import { auditActionLabel, auditObjectLabel, auditOutcomeLabel, auditOutcomeTheme } from './auditActionLabel.ts'
import { before, test } from 'node:test'

import { findAuditActionDefaultRegistryMismatches } from './auditActionLocaleDefaults.ts'
import { REGISTERED_AUDIT_ACTION_ENTRIES, KB_ACTIVITY_DETAIL_VALUES, KB_ACTIVITY_I18N_ROOTS, KB_ACTIVITY_OUTCOMES } from './auditActionRegistry.ts'
import {
  CRITICAL_LOCALE_KEYS,
  LOCALE_BUNDLES,
  alignLocaleBundleToReferenceKeys,
  collectI18nUsageFromSources,
  collectLocaleKeys,
  collectReferencedLocaleKeys,
  diffLocaleKeys,
  findAllLocaleMessageCompileErrors,
  findUsedKeysMissingInLocales,
  getLocaleValueAtPath,
  rebuildPrunedLocales,
  type LocaleName,
} from './localeKeyAudit.ts'

const REFERENCE_LOCALE: LocaleName = 'en-US'

let localeKeysByName: Record<LocaleName, Set<string>>
let referencedKeys: Set<string>

before(() => {
  const usage = collectI18nUsageFromSources()
  localeKeysByName = Object.fromEntries(
    Object.entries(LOCALE_BUNDLES).map(([name, bundle]) => [name, collectLocaleKeys(bundle)]),
  ) as Record<LocaleName, Set<string>>
  referencedKeys = collectReferencedLocaleKeys(LOCALE_BUNDLES[REFERENCE_LOCALE], usage)
})

test('locale bundles expose the same translation keys', () => {
  const referenceKeys = localeKeysByName[REFERENCE_LOCALE]
  const mismatches: string[] = []

  for (const [localeName, keys] of Object.entries(localeKeysByName) as Array<[LocaleName, Set<string>]>) {
    if (localeName === REFERENCE_LOCALE) continue
    const { missing, extra } = diffLocaleKeys(referenceKeys, keys)
    for (const key of missing) mismatches.push(`${localeName}: missing ${key}`)
    for (const key of extra) mismatches.push(`${localeName}: extra ${key}`)
  }

  assert.deepEqual(mismatches, [], mismatches.slice(0, 20).join('\n'))
})

test('critical runtime i18n trees are present', () => {
  const en = localeKeysByName['en-US']
  const missing = CRITICAL_LOCALE_KEYS.filter((key) => !en.has(key))
  assert.deepEqual(missing, [], missing.join('\n'))
})

test('operation labels remain referenced when pruning locale bundles', () => {
  const keys = [...localeKeysByName[REFERENCE_LOCALE]].filter((key) => key.startsWith('agentStream.operations.names.'))
  assert.ok(keys.length > 0)
  assert.deepEqual(keys.filter((key) => !referencedKeys.has(key)), [])
})

test('installer command progress messages resolve in the settings namespace', () => {
  for (const [locale, bundle] of Object.entries(LOCALE_BUNDLES)) {
    for (const name of ['installCommandRunning', 'installCommandWaiting']) {
      const key = `settings.sandbox.${name}`
      assert.equal(typeof getLocaleValueAtPath(bundle, key), 'string', `${locale}: missing ${key}`)
    }
  }
})

test('referenced i18n keys used in app code exist in every locale', () => {
  const failures = findUsedKeysMissingInLocales(referencedKeys, localeKeysByName)
  assert.deepEqual(failures, [], failures.slice(0, 20).join('\n'))
})

const PARSER_ENGINE_NAMES = [
  'builtin',
  'simple',
  'mineru',
  'mineru_cloud',
  'paddleocr_vl',
  'paddleocr_vl_cloud',
  'markitdown',
  'opendataloader',
] as const

const backend = (path: string) => readFileSync(new URL('../../../internal/' + path, import.meta.url), 'utf8')
const tasks = backend('types/task.go')
const RUNTIME_WORKER_POOL_NAMES = Array.from(tasks.matchAll(/^\s*WorkerPool\w+\s*=\s*"(\w+)"/gm), m => m[1])
const RUNTIME_QUEUE_NAMES = Array.from(tasks.matchAll(/^\s*Queue\w+\s*=\s*"(\w+)"/gm), m => m[1])
const queuePage = readFileSync(new URL('../views/system/runtimeTaskTypes.ts', import.meta.url), 'utf8')
const taskLabels = new Map(Array.from(queuePage.matchAll(/'([\w]+:[\w]+)': '([\w]+)'/g), m => [m[1], m[2]] as const))
const RUNTIME_TASK_TYPE_KEYS = [...taskLabels.values()]

test('runtime labels cover registered tasks, queues and worker pools', () => {
  assert.ok(RUNTIME_QUEUE_NAMES.includes('memory') && RUNTIME_WORKER_POOL_NAMES.includes('core'))
  const registered = Array.from(tasks.matchAll(/^\s*Type\w+\s*=\s*"([\w:]+)"/gm), m => m[1])
  assert.ok(registered.includes('memory:extract'))
  assert.deepEqual(registered.filter(type => !taskLabels.has(type)), [])
})

test('system settings and audits share translated setting names in every locale', () => {
  const registry = backend('application/service/system_setting.go')
  const settings = Array.from(registry.matchAll(/^\s*"([\w]+\.[\w]+)":\s*\{/gm), m => m[1])
  assert.ok(settings.includes('gallery.policy'))
  for (const [locale, messages] of Object.entries(LOCALE_BUNDLES)) {
    const i18n = createI18n({ legacy: false, locale, messages: { [locale]: messages } }).global
    const other = i18n.t('system.globalSettings.audit.objects.other')
    for (const key of settings) {
      const label = settingLabel(i18n, key)
      assert.ok(label && label !== key && label !== other, locale + ': ' + key)
    }
    for (const value of ['closed', 'self_serve']) {
      assert.notEqual(settingEnumLabel(i18n, 'auth.registration_mode', value), other, locale)
    }
    for (const source of ['builtin', 'system']) assert.ok(i18n.te('system.globalSettings.gallerySources.' + source))
    assert.equal(settingLabel(i18n, 'test.unregistered'), other)
  }
})

test('registered audit action labels exist as flat keys in every locale', () => {
  const failures: string[] = []

  for (const { root, actions } of REGISTERED_AUDIT_ACTION_ENTRIES) {
    for (const action of actions) {
      const dottedPath = `${root}.${action}`
      for (const [localeName, bundle] of Object.entries(LOCALE_BUNDLES) as Array<[LocaleName, unknown]>) {
        const bag = getLocaleValueAtPath(bundle, root)
        const label =
          bag !== null && typeof bag === 'object'
            ? (bag as Record<string, string>)[action]
            : undefined
        if (typeof label !== 'string' || !label) {
          failures.push(`${localeName}: missing flat ${dottedPath}`)
        }
      }
    }
  }

  assert.deepEqual(failures, [], failures.slice(0, 20).join('\n'))
})

test('locale alignment preserves flat audit action keys (regenerate safety)', () => {
  const referenceKeys = collectLocaleKeys(LOCALE_BUNDLES[REFERENCE_LOCALE])
  const aligned = alignLocaleBundleToReferenceKeys(referenceKeys, LOCALE_BUNDLES['zh-CN'], LOCALE_BUNDLES['en-US'])
  const failures: string[] = []

  for (const { root, actions } of REGISTERED_AUDIT_ACTION_ENTRIES) {
    const bag = getLocaleValueAtPath(aligned, root)
    if (bag == null || typeof bag !== 'object') {
      failures.push(`zh-CN aligned: missing bag ${root}`)
      continue
    }
    for (const action of actions) {
      if (typeof (bag as Record<string, unknown>)[action] !== 'string') {
        failures.push(`zh-CN aligned: missing flat ${root}.${action}`)
      }
      const nestedArea = action.split('.')[0]
      if (
        nestedArea &&
        (bag as Record<string, unknown>)[nestedArea] != null &&
        typeof (bag as Record<string, unknown>)[nestedArea] === 'object'
      ) {
        failures.push(`zh-CN aligned: nested corruption under ${root}.${nestedArea}`)
      }
    }
  }

  assert.deepEqual(failures, [], failures.join('\n'))
})

test('KB activity outcomes and detail values exist in every locale', () => {
  const failures: string[] = []

  for (const outcome of KB_ACTIVITY_OUTCOMES) {
    const path = `${KB_ACTIVITY_I18N_ROOTS.outcomes}.${outcome}`
    for (const [localeName, bundle] of Object.entries(LOCALE_BUNDLES) as Array<[LocaleName, unknown]>) {
      const label = getLocaleValueAtPath(bundle, path)
      if (typeof label !== 'string' || !label) failures.push(`${localeName}: missing ${path}`)
    }
  }

  for (const value of KB_ACTIVITY_DETAIL_VALUES) {
    const path = `${KB_ACTIVITY_I18N_ROOTS.detailValues}.${value}`
    for (const [localeName, bundle] of Object.entries(LOCALE_BUNDLES) as Array<[LocaleName, unknown]>) {
      const label = getLocaleValueAtPath(bundle, path)
      if (typeof label !== 'string' || !label) failures.push(`${localeName}: missing ${path}`)
    }
  }

  assert.deepEqual(failures, [], failures.slice(0, 20).join('\n'))
})

test('audit action locale defaults cover the registry', () => {
  const failures = findAuditActionDefaultRegistryMismatches()
  assert.deepEqual(failures, [], failures.join('\n'))
})

test('prune rebuild restores registered audit keys from baked-in English defaults', () => {
  const usage = collectI18nUsageFromSources()
  const emptyBundles = {
    'en-US': {},
    'zh-CN': {},
    'zh-TW': {},
    'ko-KR': {},
    'ja-JP': {},
    'ru-RU': {},
  } as Record<LocaleName, Record<string, unknown>>
  const rebuilt = rebuildPrunedLocales(emptyBundles, usage)
  const en = rebuilt['en-US'] as Record<string, unknown>
  const failures: string[] = []

  for (const { root, actions } of REGISTERED_AUDIT_ACTION_ENTRIES) {
    const bag = getLocaleValueAtPath(en, root)
    for (const action of actions) {
      if (
        bag == null ||
        typeof bag !== 'object' ||
        typeof (bag as Record<string, string>)[action] !== 'string'
      ) {
        failures.push(`en-US rebuild: missing ${root}.${action}`)
      }
    }
  }

  assert.deepEqual(failures, [], failures.join('\n'))
  assert.equal(
    getLocaleValueAtPath(en, `${KB_ACTIVITY_I18N_ROOTS.outcomes}.success`),
    'Success',
  )
})

test('runtime queue worker pool and queue labels exist in every locale', () => {
  const failures: string[] = []

  for (const pool of RUNTIME_WORKER_POOL_NAMES) {
    for (const [localeName, keys] of Object.entries(localeKeysByName) as Array<[LocaleName, Set<string>]>) {
      if (!keys.has(`system.globalSettings.runtime.pools.${pool}`)) {
        failures.push(`${localeName}: missing system.globalSettings.runtime.pools.${pool}`)
      }
      if (!keys.has(`system.globalSettings.runtime.poolDescriptions.${pool}`)) {
        failures.push(`${localeName}: missing system.globalSettings.runtime.poolDescriptions.${pool}`)
      }
    }
  }

  for (const queue of RUNTIME_QUEUE_NAMES) {
    for (const [localeName, keys] of Object.entries(localeKeysByName) as Array<[LocaleName, Set<string>]>) {
      if (!keys.has(`system.globalSettings.runtime.queueNames.${queue}`)) {
        failures.push(`${localeName}: missing system.globalSettings.runtime.queueNames.${queue}`)
      }
      if (!keys.has(`system.globalSettings.runtime.queueDescriptions.${queue}`)) {
        failures.push(`${localeName}: missing system.globalSettings.runtime.queueDescriptions.${queue}`)
      }
    }
  }

  for (const taskType of RUNTIME_TASK_TYPE_KEYS) {
    for (const [localeName, keys] of Object.entries(localeKeysByName) as Array<[LocaleName, Set<string>]>) {
      if (!keys.has(`system.globalSettings.runtime.tasks.taskTypes.${taskType}`)) {
        failures.push(`${localeName}: missing system.globalSettings.runtime.tasks.taskTypes.${taskType}`)
      }
    }
  }

  assert.deepEqual(failures, [], failures.slice(0, 20).join('\n'))
})

test('parser engine display keys exist in every locale', () => {
  const failures: string[] = []

  for (const engineName of PARSER_ENGINE_NAMES) {
    for (const [localeName, keys] of Object.entries(localeKeysByName) as Array<[LocaleName, Set<string>]>) {
      for (const suffix of ['name', 'desc'] as const) {
        const key = `kbSettings.parser.engines.${engineName}.${suffix}`
        if (!keys.has(key)) failures.push(`${localeName}: missing ${key}`)
      }
    }
  }

  assert.deepEqual(failures, [], failures.join('\n'))
})

test('locale messages compile with vue-i18n syntax rules', () => {
  const failures = findAllLocaleMessageCompileErrors(LOCALE_BUNDLES)
  const summary = failures.map(
    (failure) => `${failure.path}: ${failure.message}\n  ${failure.value}`,
  )
  assert.deepEqual(summary, [], summary.slice(0, 20).join('\n'))
})

test('Seafile picker texts and sync error codes remain localized after pruning', () => {
  const seafileErrors = [
    'permission_denied', 'not_found', 'file_too_large', 'empty_file',
    'source_changed', 'invalid_response', 'ssrf_blocked', 'fetch_failed',
  ]
  const keys = [
    'connector.seafile', 'connectorDesc.seafile',
    'seafile.baseUrl', 'seafile.apiToken', 'seafile.apiTokenHint',
    'seafile.singleLibraryOnly', 'seafile.selectionRequired',
    'resourceType.library', 'noResourcesDesc_seafile',
    ...[1, 2, 3].map(step => `guideStep${step}_seafile`),
    ...seafileErrors.map(code => `syncError.seafile_${code}`),
  ].map(key => `datasource.${key}`)
  keys.push('knowledgeBase.channelSeafile')
  for (const key of keys) {
    assert.ok(referencedKeys.has(key), `pruning would remove ${key}`)
    for (const [locale, bundle] of Object.entries(LOCALE_BUNDLES)) {
      assert.equal(typeof getLocaleValueAtPath(bundle, key), 'string', `${locale}: missing ${key}`)
    }
  }
})

test('Nextcloud configuration, picker and sync errors are localized and survive pruning', () => {
  const keys = [
    'connector.nextcloud', 'connectorDesc.nextcloud', 'nextcloud.baseUrl', 'nextcloud.baseUrlHint',
    'nextcloud.username', 'nextcloud.appPassword', 'nextcloud.appPasswordHint', 'nextcloud.selectionRequired',
    'nextcloud.includeExtensions', 'nextcloud.excludeExtensions', 'nextcloud.extensionsHint',
    'noResourcesDesc_nextcloud', ...[1, 2, 3].map(step => `guideStep${step}_nextcloud`),
    ...['permission_denied', 'not_found', 'file_too_large', 'empty_file', 'source_changed',
      'invalid_response', 'ssrf_blocked', 'fetch_failed'].map(code => `syncError.nextcloud_${code}`),
  ].map(key => `datasource.${key}`)
  keys.push('knowledgeBase.channelNextcloud')
  for (const key of keys) {
    assert.ok(referencedKeys.has(key), `pruning would remove ${key}`)
    for (const [locale, bundle] of Object.entries(LOCALE_BUNDLES)) {
      assert.equal(typeof getLocaleValueAtPath(bundle, key), 'string', `${locale}: missing ${key}`)
    }
  }
})

test('DingTalk configuration and sync failures remain localized after pruning', () => {
  const keys = [
    'connector.dingtalk', 'connectorDesc.dingtalk',
    'field.clientId', 'field.clientSecret', 'field.operatorId', 'field.operatorIdHint',
    'prereqBarText_dingtalk', 'prereqOpenConsole_dingtalk',
    ...[1, 2, 3].flatMap(step => [`prereqStep${step}Brief_dingtalk`, `prereqStep${step}Desc_dingtalk`]),
    'syncError.dingtalk_document_failed', 'syncError.dingtalk_document_too_large',
    'syncError.dingtalk_resource_failed',
  ].map(key => `datasource.${key}`)
  for (const key of keys) {
    assert.ok(referencedKeys.has(key), `pruning would remove ${key}`)
    for (const [locale, bundle] of Object.entries(LOCALE_BUNDLES)) {
      assert.equal(typeof getLocaleValueAtPath(bundle, key), 'string', `${locale}: missing ${key}`)
    }
  }
})

test('datasource ingest sync error codes are localized across all locales and survive pruning', () => {
  const keys = [
    'syncError.ingest_failed',
    'syncError.unsupported_file_type',
    'syncError.prerequisite_not_configured',
    'syncError.invalid_item_name',
    'syncError.invalid_url',
    'syncError.invalid_json_content',
    'syncError.storage_quota_exceeded',
  ].map(key => `datasource.${key}`)
  for (const key of keys) {
    assert.ok(referencedKeys.has(key), `pruning would remove ${key}`)
    for (const [locale, bundle] of Object.entries(LOCALE_BUNDLES)) {
      assert.equal(typeof getLocaleValueAtPath(bundle, key), 'string', `${locale}: missing ${key}`)
    }
  }
})

test('every backend permission and audit action has a localized label', () => {
  const actions = Array.from(backend('application/access/policy/actions.go').matchAll(/\bAction\s*=\s*"([\w.]+)"/g), match => match[1])
  const events = Array.from(backend('types/audit_log.go').matchAll(/\bAuditAction\s*=\s*"([\w.]+)"/g), match => match[1])
  assert.ok(actions.includes('iam.user.read') && events.includes('iam.user_role_granted'))
  const registered = new Set(REGISTERED_AUDIT_ACTION_ENTRIES.flatMap(entry => entry.actions))
  assert.deepEqual(events.filter(event => !registered.has(event)), [])
  for (const [locale, messages] of Object.entries(LOCALE_BUNDLES)) {
    for (const action of actions) {
      const label = getLocaleValueAtPath(messages, 'iam.actions.' + action.replaceAll('.', '_'))
      assert.ok(typeof label === 'string' && label.trim() && label !== action, locale + ': ' + action)
    }
  }
})

test('audit surfaces resolve flat action keys, actor roles, targets and results without exposing unknown codes', () => {
  const messages = LOCALE_BUNDLES['zh-CN']
  const i18n = createI18n({ legacy: false, locale: 'zh-CN', messages: { 'zh-CN': messages } }).global
  assert.equal(auditActionLabel(i18n, 'iam.user_role_granted'), '分配角色')
  assert.equal(auditActionLabel(i18n, 'system.service_account_key_issued'), '创建服务账号密钥')
  assert.equal(auditActionLabel(i18n, 'kb.permissions.update'), '更新知识库权限')
  assert.equal(auditObjectLabel(i18n, 'user_role'), '用户角色')
  assert.equal(auditObjectLabel(i18n, 'system_admin'), '系统管理员')
  assert.equal(auditOutcomeLabel(i18n, 'success'), '成功')
  assert.equal(auditOutcomeTheme('accepted'), 'primary')
  assert.equal(auditActionLabel(i18n, 'iam.future_event'), '其他')
})
