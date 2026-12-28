import assert from 'node:assert/strict'
import { execFileSync, spawnSync } from 'node:child_process'
import { chmodSync, mkdtempSync, readFileSync, rmSync, writeFileSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'

const root = new URL('../', import.meta.url)
const template = readFileSync(new URL('docker-compose.yml', root), 'utf8').replaceAll('\r', '')
const example = readFileSync(new URL('.env.example', root), 'utf8').replaceAll('\r', '')
const preflight = readFileSync(new URL('scripts/check-redis-volume.sh', root), 'utf8')
const cwd = mkdtempSync(join(tmpdir(), 'wekbgo-k098-'))
const env = { PATH: process.env.PATH, HOME: process.env.HOME }

function render(compose, settings = example) {
  writeFileSync(join(cwd, 'docker-compose.yml'), compose)
  writeFileSync(join(cwd, '.env'), settings)
  return JSON.parse(execFileSync('docker', [
    'compose', '-p', 'wekbgo-k098-check', '--env-file', '.env', 'config', '--format', 'json',
  ], { cwd, env, encoding: 'utf8', stdio: 'pipe' }))
}

try {
  const defaults = render(template)
  assert(defaults.services.redis.volumes.some(v => v.type === 'volume' && v.source === 'redis-data' && v.target === '/data' && !v.read_only))
  assert.equal(defaults.volumes['redis-data'].name, 'wekbgo-k098-check_redis-data')
  assert(defaults.services.redis.command.includes('--appendonly'))
  assert.equal(defaults.services.redis.environment.REDIS_PASSWORD, 'redis123!@#')
  assert(defaults.services.redis.healthcheck.test[1].includes('REDISCLI_AUTH=\"$${REDIS_PASSWORD}\"'))

  let active = false
  const doris = template.split('\n').map(line => {
    const match = /^  # ([a-z0-9-]+):$/.exec(line)
    if (match) active = ['doris-fe', 'doris-be', 'doris-network'].includes(match[1])
    if (/^  [^ #]|^  # [^ ]+ |^[^ ]/.test(line)) active = false
    return active ? line.replace(/^  # /, '  ') : line
  }).join('\n')
    .replace('# doris-be: {condition: service_healthy}', 'doris-be: {condition: service_healthy}')
    .replace('# - doris-network', '- doris-network')
    .replace(/^# (configs:|  doris-init:|    content: .*)$/gm, '$1')
  const settings = example.replace(/^# (DORIS_)/gm, '$1').replace('RETRIEVE_DRIVER=', 'RETRIEVE_DRIVER=doris')
  const { services } = render(doris, settings)
  const fe = services['doris-fe'], be = services['doris-be']
  assert.equal(fe.healthcheck.test.at(-1), 'SHOW FRONTENDS')
  assert.equal(be.depends_on['doris-fe'].condition, 'service_healthy')
  assert.equal(services.app.depends_on['doris-be'].condition, 'service_healthy')
  assert(Object.hasOwn(services.app.networks, 'doris-network'))
  const health = be.healthcheck.test[1].replaceAll('$$', '$')
  const probe = (rows, http = '0', mysql = '0') => spawnSync('sh', ['-c', [
    'curl() { return "$HTTP_STATUS"; }',
    'mysql() { [ "$MYSQL_STATUS" = 0 ] || return "$MYSQL_STATUS"; printf "%s" "$BACKENDS"; }',
    health,
  ].join('\n')], { cwd, env: { ...env, BE_ADDR: be.environment.BE_ADDR, DORIS_DATABASE: be.environment.DORIS_DATABASE,
    HTTP_STATUS: http, MYSQL_STATUS: mysql, BACKENDS: rows }, encoding: 'utf8' })
  const header = 'BackendId\tHost\tHeartbeatPort\tAlive\n'
  const host = be.environment.BE_ADDR.split(':')[0]
  assert.equal(probe(header + '1\t' + host + '\t9050\ttrue\n').status, 0)
  assert.equal(probe(header).status, 1)
  assert.equal(probe(header + '1\t' + host + '\t9051\ttrue\n').status, 1)
  assert.equal(probe(header + '1\t' + host + '\t9051\ttrue\n2\t' + host + '\t9050\tfalse\n').status, 1)
  assert.equal(probe(header + '1\t' + host + '\t9051\ttrue\n2\t' + host + '\t9050\ttrue\n').status, 0)
  assert.equal(probe(header + '1\tother-host\t9050\ttrue\n').status, 1)
  assert.equal(probe(header, '22').status, 22)
  assert.notEqual(probe(header, '0', '1').status, 0)

  writeFileSync(join(cwd, 'preflight.sh'), preflight)
  execFileSync('bash', ['-n', join(cwd, 'preflight.sh')])
  writeFileSync(join(cwd, 'docker'), [
    '#!/usr/bin/env bash',
    'case "$1" in',
    '  info) exit "${INFO_STATUS:-0}" ;;',
    '  container) printf "%s\\n" "$NAMES"; exit "${LIST_STATUS:-0}" ;;',
    '  inspect)',
    '    [[ "$*" == *State.Status* ]] && { echo "${STATUS:-running}"; exit "${STATE_STATUS:-0}"; }',
    '    printf "%s" "$MOUNT"; exit "${MOUNT_STATUS:-0}" ;;',
    '  *) echo "unexpected mutating command" >&2; exit 99 ;;',
    'esac',
  ].join('\n'))
  chmodSync(join(cwd, 'docker'), 0o755)
  function check(overrides, expected, args = []) {
    const result = spawnSync('bash', [join(cwd, 'preflight.sh'), ...args], { cwd, encoding: 'utf8',
      env: { ...env, PATH: cwd + ':' + env.PATH, NAMES: 'wekbgo-redis', MOUNT: '', ...overrides } })
    assert.equal(result.status, expected, result.stdout + result.stderr)
    assert(!(result.stdout + result.stderr).includes('unexpected mutating command'))
  }
  check({ NAMES: '' }, 0)
  check({ NAMES: 'wekbgo-redis-other' }, 0)
  check({}, 1)
  check({ STATUS: 'exited' }, 1)
  check({ MOUNT: 'bind||true' }, 1)
  check({ MOUNT: 'volume|' + 'a'.repeat(64) + '|true' }, 1)
  check({ MOUNT: 'volume|wekbgo_redis-data|false' }, 1)
  check({ MOUNT: 'volume|wekbgo_redis-data|true' }, 0)
  check({ MOUNT: 'volume|custom_redis-data|true', COMPOSE_PROJECT_NAME: 'custom' }, 0)
  check({ MOUNT: 'volume|retained-data|true', REDIS_DATA_VOLUME: 'retained-data' }, 0)
  check({}, 0, ['--report-only'])
  for (const key of ['INFO_STATUS', 'LIST_STATUS', 'STATE_STATUS', 'MOUNT_STATUS']) {
    check({ [key]: '1' }, 2)
    check({ [key]: '1' }, 2, ['--report-only'])
  }
  check({}, 2, ['--invalid'])
  console.log('K098: Compose defaults/Doris rendering, BE readiness cases, and Redis read-only preflight cases passed.')
} finally {
  rmSync(cwd, { recursive: true, force: true })
}
