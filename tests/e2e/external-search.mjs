import assert from 'node:assert/strict'
import { execFileSync, spawn } from 'node:child_process'
import { randomBytes } from 'node:crypto'
import { once } from 'node:events'
import { cpSync, mkdtempSync, renameSync, rmSync } from 'node:fs'
import { createServer } from 'node:net'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { setTimeout as delay } from 'node:timers/promises'
import { fileURLToPath } from 'node:url'
import { recoveryStack } from './restore-stack.mjs'

const windows = process.platform === 'win32'
const dir = fileURLToPath(new URL('.', import.meta.url))
const root = join(dir, '../..')
const host = '127.0.0.1'
const docker = (...args) => execFileSync(windows ? 'wsl' : 'docker',
  windows ? ['-d', 'Debian', '--', 'docker', ...args] : args, { encoding: 'utf8' }).trim()
const elasticsearch = version => ({
  image: 'elasticsearch:' + version, ports: [9200], health: '/_cluster/health',
  env: ['discovery.type=single-node', 'xpack.security.enabled=false', 'ES_JAVA_OPTS=-Xms512m -Xmx512m'],
  config: http => ({ ELASTICSEARCH_ADDR: 'http://' + host + ':' + http, ELASTICSEARCH_INDEX: 'test_library' }),
})
const engines = {
  elasticsearch_v7: elasticsearch('7.17.28'),
  elasticsearch_v8: elasticsearch('8.17.4'),
  opensearch: {
    image: 'opensearchproject/opensearch:2.19.1', ports: [9200], health: '/_cluster/health',
    env: ['discovery.type=single-node', 'DISABLE_INSTALL_DEMO_CONFIG=true', 'DISABLE_SECURITY_PLUGIN=true',
      'OPENSEARCH_JAVA_OPTS=-Xms512m -Xmx512m'],
    config: http => ({ OPENSEARCH_ADDR: 'http://' + host + ':' + http, OPENSEARCH_INDEX: 'test_library' }),
  },
  qdrant: {
    image: 'qdrant/qdrant:v1.18.1', ports: [6333, 6334], health: '/readyz',
    config: (_, grpc) => ({ QDRANT_HOST: host, QDRANT_PORT: grpc }),
  },
  weaviate: {
    image: 'semitechnologies/weaviate:1.28.4', ports: [8080, 50051], health: '/v1/.well-known/ready',
    env: ['DEFAULT_VECTORIZER_MODULE=none', 'ENABLE_TOKENIZER_GSE=true', 'CLUSTER_HOSTNAME=node1', 'AUTHENTICATION_ANONYMOUS_ACCESS_ENABLED=true'],
    config: (http, grpc) => ({ WEAVIATE_SCHEME: 'http', WEAVIATE_HOST: host + ':' + http, WEAVIATE_GRPC_ADDRESS: host + ':' + grpc }),
  },
  milvus: {
    image: 'milvusdb/milvus:v2.6.11', ports: [9091, 19530], health: '/healthz', args: ['milvus', 'run', 'standalone'],
    env: ['DEPLOY_MODE=STANDALONE', 'ETCD_USE_EMBED=true', 'ETCD_DATA_DIR=/var/lib/milvus/etcd', 'COMMON_STORAGETYPE=local'],
    config: (_, grpc) => ({ MILVUS_ADDRESS: host + ':' + grpc }),
  },
}

async function freePort() {
  const server = createServer().listen(0, host)
  await once(server, 'listening')
  const port = server.address().port
  server.close()
  await once(server, 'close')
  return String(port)
}

async function ready(port, path, child, id) {
  const url = 'http://' + host + ':' + port + path
  for (let i = 0; i < 90; i++) {
    if (child && child.exitCode !== null) throw new Error('Application exited with code ' + child.exitCode)
    const response = await fetch(url, { redirect: 'error', signal: AbortSignal.timeout(1500) }).catch(() => null)
    if (response?.ok) return
    if (id && i % 5 === 0 && docker('inspect', '-f', '{{.State.Running}}', id) !== 'true') {
      throw new Error('Search service exited before becoming ready')
    }
    await delay(1000)
  }
  throw new Error('Service failed to start at ' + url)
}

const secret = () => randomBytes(24).toString('hex')
const withRedis = process.argv.includes('--redis')
const recreate = process.argv.includes('--recreate')
const postgres = process.argv.includes('--postgres')
const fanout = process.argv.includes('--fanout')
const stack = process.argv.includes('--restore-stack')
const restore = stack || process.argv.includes('--restore')
const mixed = process.argv.includes('--mixed')
const restart = restore || process.argv.includes('--restart')
assert(!restore || !(mixed || recreate || withRedis), '--restore tests the built-in index with the local task queue')
assert(!fanout || !(restart || recreate || withRedis || mixed), '--fanout uses two isolated Qdrant instances')
const database = postgres ? 'postgres' : 'sqlite'
const requested = process.argv.slice(2).filter(arg => !['--redis', '--recreate', '--postgres', '--restart', '--restore', '--restore-stack', '--fanout', '--mixed'].includes(arg))
const available = stack || fanout ? ['qdrant'] : restore ? [database] : recreate ? ['weaviate', 'milvus'] : Object.keys(engines)
const drivers = requested.length ? requested : available
for (const name of drivers) assert(available.includes(name), 'Expected one of ' + available.join(', '))
const temp = mkdtempSync(join(tmpdir(), 'wekbgo-search-'))
const exe = join(temp, windows ? 'server.exe' : 'server')
const env = Object.fromEntries(Object.entries(process.env).filter(([k]) => /^(PATH|TEMP|TMP|SYSTEMROOT|HOME|USERPROFILE)$/i.test(k)))

async function stop(child) {
  if (child && child.exitCode === null && child.signalCode === null) {
    const exited = once(child, 'exit')
    child.kill()
    await exited
  }
}

async function check(name) {
  const engine = restore ? { image: 'backup and restore', ports: [], config: () => ({}) } : engines[name]
  const builtIn = (restore && !stack) || mixed
  const services = stack && recoveryStack(docker, ready, engines.qdrant)
  console.log('Testing', database, engine.image)
  const volume = recreate ? docker('volume', 'create') : ''
  let id, app, mock, redis, pg, peer
  const launch = (ports = []) => {
    const mount = '/var/lib/' + name
    id = docker('run', '-d', ...engine.ports.flatMap((p, i) => ['-p', host + ':' + (ports[i] || '') + ':' + p]),
      ...(recreate ? ['-v', volume + ':' + mount] : []),
      ...(recreate && name === 'weaviate' ? ['-e', 'PERSISTENCE_DATA_PATH=' + mount] : []),
      ...(engine.env || []).flatMap(k => ['-e', k]), engine.image, ...(engine.args || []))
    assert.match(id, /^[a-f0-9]{64}$/)
  }
  try {
    if (!restore) launch()
    const ports = engine.ports.map(p => docker('port', id, p + '/tcp').split(':').pop())
    if (!restore) await ready(ports[0], engine.health, null, id)
    let peerPort = ''
    if (fanout) {
      peer = docker('run', '-d', '-p', host + '::6333', '-p', host + '::6334', engine.image)
      assert.match(peer, /^[a-f0-9]{64}$/)
      await ready(docker('port', peer, '6333/tcp').split(':').pop(), engine.health, null, peer)
      peerPort = docker('port', peer, '6334/tcp').split(':').pop()
    }
    let redisAddr = ''
    if (withRedis) {
      redis = docker('run', '-d', '-p', host + '::6379', 'redis:7.0-alpine')
      assert.match(redis, /^[a-f0-9]{64}$/)
      redisAddr = host + ':' + docker('port', redis, '6379/tcp').split(':').pop()
    }
    const db = { DB_DRIVER: database, DB_PATH: join(temp, name + '.db') }
    if (postgres) {
      // Pass the disposable password through the environment, never the command line.
      const password = secret()
      const args = ['run', '-d', '-p', host + '::5432', '-e', 'POSTGRES_DB=wekbgo', '-e', 'POSTGRES_PASSWORD', 'paradedb/paradedb:v0.25.11-pg17']
      pg = execFileSync(windows ? 'wsl' : 'docker', windows ? ['-d', 'Debian', '--', 'docker', ...args] : args, {
        encoding: 'utf8', env: { ...process.env, POSTGRES_PASSWORD: password, WSLENV: 'POSTGRES_PASSWORD' },
      }).trim()
      assert.match(pg, /^[a-f0-9]{64}$/)
      for (let retry = 0; ; retry++) {
        try {
          docker('exec', pg, 'pg_isready', '-h', host, '-U', 'postgres', '-d', 'wekbgo')
          break
        } catch (err) {
          if (retry >= 60) throw err
          await delay(1000)
        }
      }
      // ParadeDB preloads search extensions in its default database.
      docker('exec', pg, 'createdb', '-U', 'postgres', '-T', 'template0', 'source_db')
      Object.assign(db, { DB_HOST: host, DB_PORT: docker('port', pg, '5432/tcp').split(':').pop(),
        DB_NAME: 'source_db', DB_USER: 'postgres', DB_PASSWORD: password, DB_SSLMODE: 'disable' })
    }
    const mockPort = await freePort()
    mock = spawn(process.execPath, [join(dir, 'mock-model/server.mjs')], {
      env: { ...env, E2E_MOCK_PORT: mockPort }, windowsHide: true, stdio: 'inherit',
    })
    const port = await freePort()
    const appEnv = {
      ...env, ...engine.config(...ports), SERVER_HOST: host, SERVER_PORT: port,
      ...(fanout && { MULTI_STORE_RETRIEVE_TIMEOUT_SEC: '2' }),
      ...db, RETRIEVE_DRIVER: mixed ? [database, name].join(',') : name,
      JWT_SECRET: secret(), SYSTEM_AES_KEY: secret().slice(0, 32), GIN_MODE: 'release', LOG_LEVEL: 'error',
      STORAGE_TYPE: 'local', LOCAL_STORAGE_BASE_DIR: join(temp, name), SSRF_WHITELIST_EXTRA: host,
      WEKBGO_BOOTSTRAP_SYSTEM_ADMIN_EMAIL: 'admin@example.test', STREAM_MANAGER_TYPE: withRedis ? 'redis' : 'memory',
      NEO4J_ENABLE: 'false', REDIS_ADDR: redisAddr, REDIS_DB: '0', DOCREADER_ADDR: '', AUTO_INIT_DB: 'true',
    }
    if (services) Object.assign(appEnv, await services.start())
    const startApp = async () => {
      app = spawn(exe, [], { cwd: temp, windowsHide: true, stdio: 'inherit', env: appEnv })
      await ready(port, '/health', app)
    }
    await startApp()
    const password = secret()
    const specs = ['retrieval.spec.mjs']
    if (withRedis && name !== 'elasticsearch_v7') specs.push('faq.spec.mjs', 'document.spec.mjs', 'table.spec.mjs')
    const faults = withRedis && !postgres && name === 'elasticsearch_v8'
    if (faults || restart) specs.push('library.spec.mjs')
    const special = fanout ? 'fanout.spec.mjs' : stack ? 'restore.spec.mjs' : ''
    const runTests = phase => execFileSync(process.execPath, ['node_modules/@playwright/test/cli.js', 'test',
      ...(special ? [special] : phase === 'write' ? ['retrieval.spec.mjs'] : specs),
      ...(special ? [] : phase === 'write' ? ['--grep', '同一检索实例']
        : restart && !withRedis ? ['--grep', '同一检索实例|问答检索遵守|中文 TXT 预览|检索实例能力']
        : ['--grep-invert', '浏览器']), '--output', join(temp, 'results')], {
      cwd: dir, stdio: 'inherit', env: { ...env, E2E_PASSWORD: password, E2E_LOCAL_PORT: port,
        ...(faults && { E2E_FAULT_DB: join(temp, name + '.db') }),
        E2E_PEER_PORT: peerPort, E2E_RESTORE_STACK: stack ? '1' : '', E2E_RESTORE: restore ? '1' : '', E2E_MIXED: mixed ? database : '',
        E2E_RECALL_PHASE: phase, E2E_RECALL_FILE: join(temp, name + '.json'),
        E2E_MOCK_PORT: mockPort, E2E_REGISTER: '1', E2E_SEARCH_ENGINE: name, E2E_INDEX_PORT: ports[0] || '', E2E_GRPC_PORT: ports[1] || '' },
    })
    if (recreate || restart) runTests('write')
    if (services) {
      services.pause()
      runTests('queue')
      await services.checkpoint()
    }
    if (restart) await stop(app)
    if (services) services.freeze()
    if (recreate) {
      docker('stop', '-t', '45', id)
      docker('rm', '-v', id)
      id = undefined
      launch(ports)
      await ready(ports[0], engine.health, null, id)
    }
    if (restore) {
      const files = join(temp, 'restored-files')
      cpSync(appEnv.LOCAL_STORAGE_BASE_DIR, files, { recursive: true })
      renameSync(appEnv.LOCAL_STORAGE_BASE_DIR, join(temp, 'offline-files'))
      appEnv.LOCAL_STORAGE_BASE_DIR = files
      if (postgres) {
        docker('exec', pg, 'pg_dump', '-U', 'postgres', '-Fc', '-f', '/tmp/backup.dump', db.DB_NAME)
        docker('exec', pg, 'createdb', '-U', 'postgres', '-T', 'template0', 'restored')
        docker('exec', pg, 'pg_restore', '-U', 'postgres', '--exit-on-error', '-d', 'restored', '/tmp/backup.dump')
        appEnv.DB_NAME = 'restored'
      } else {
        const { DatabaseSync, backup } = await import('node:sqlite')
        const snapshot = new DatabaseSync(db.DB_PATH, { readOnly: true })
        try {
          appEnv.DB_PATH = join(temp, 'restored.db')
          await backup(snapshot, appEnv.DB_PATH)
        } finally {
          snapshot.close()
        }
      }
    }
    if (services) Object.assign(appEnv, await services.start())
    if (restart) await startApp()
    if (fanout) {
      runTests('both')
      docker('pause', peer)
      try {
        runTests('partial')
        docker('pause', id)
        try {
          runTests('unavailable')
        } finally {
          docker('unpause', id)
        }
      } finally {
        docker('unpause', peer)
      }
      runTests('recovered')
    } else {
      runTests(recreate || restart ? 'read' : '')
    }
    if (services) services.checkDrained()
    if (postgres) {
      const installed = docker('exec', pg, 'psql', '-U', 'postgres', '-d', appEnv.DB_NAME, '-Atc',
        "SELECT extname FROM pg_extension WHERE extname IN ('vector','pg_search')")
      assert.deepEqual(installed.split(/\s+/).filter(Boolean).sort(), builtIn ? ['pg_search', 'vector'] : [])
    }
    if (redis) {
      const queues = docker('exec', redis, 'redis-cli', '--scan', '--pattern', 'asynq:*')
      assert(queues.length > 0, 'No Redis task queue activity')
    }
  } finally {
    await stop(app)
    await stop(mock)
    if (peer) docker('rm', '-fv', peer)
    if (id) docker('rm', '-fv', id)
    if (redis) docker('rm', '-fv', redis)
    if (pg) docker('rm', '-fv', pg)
    if (volume) docker('volume', 'rm', volume)
    if (services) services.close()
  }
}

try {
  cpSync(join(root, 'config'), join(temp, 'config'), { recursive: true })
  execFileSync('go', ['build', '-mod=readonly', '-tags', 'sqlite_fts5', '-o', exe, './cmd/server'], { cwd: root, stdio: 'inherit' })
  for (const name of drivers) {
    try {
      await check(name)
    } catch (err) {
      console.error('Error:', database, name, err.message)
      process.exitCode = 1
    }
  }
} finally {
  rmSync(temp, { recursive: true, force: true, maxRetries: 10, retryDelay: 200 })
}
