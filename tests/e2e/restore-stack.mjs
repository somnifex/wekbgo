import assert from 'node:assert/strict'
import { setTimeout as delay } from 'node:timers/promises'

const redisImage = 'redis:7.0-alpine'
const pauseKey = 'asynq:{default}:paused'
const queueKey = 'asynq:{default}:pending'

// All ports and volumes belong to this run. Never accept an existing service address.
export function recoveryStack(docker, ready, qdrant) {
  const volumes = []
  const containers = []
  let redis, source, pending
  const cli = (...args) => docker('exec', redis, 'redis-cli', '--raw', ...args)
  const launch = (image, mount, ports, env = []) => {
    const volume = docker('volume', 'create')
    assert.match(volume, /^[a-f0-9]{64}$/)
    volumes.push(volume)
    if (source) {
      const original = source.shift()
      docker('run', '--rm', '--network', 'none', '--user', '0', '-v', original + ':/source:ro',
        '-v', volume + ':/target', '--entrypoint', 'sh', redisImage, '-c', 'cp -a /source/. /target/')
    }
    // Let Qdrant finish flushing. Its shell wrapper exits as soon as it forwards SIGTERM.
    const entrypoint = image === qdrant.image ? ['--entrypoint', '/qdrant/qdrant'] : []
    const id = docker('run', '-d', ...entrypoint, '-v', volume + ':' + mount,
      ...ports.flatMap(port => ['-p', '127.0.0.1::' + port]), ...env.flatMap(value => ['-e', value]), image)
    assert.match(id, /^[a-f0-9]{64}$/)
    containers.push(id)
    return [id, ...ports.map(port => docker('port', id, port + '/tcp').split(':').pop())]
  }
  return {
    async start() {
      const [graph, http, bolt] = launch('neo4j:2025.10.1', '/data', [7474, 7687], [
        'NEO4J_AUTH=none', 'NEO4J_PLUGINS=["apoc"]', 'NEO4J_dbms_security_procedures_unrestricted=apoc.*',
        'NEO4J_server_memory_heap_initial__size=256m', 'NEO4J_server_memory_heap_max__size=512m',
        'NEO4J_server_memory_pagecache_size=128m',
      ])
      const [search, rest, grpc] = launch(qdrant.image, '/qdrant/storage', qdrant.ports)
      const [queue, port] = launch(redisImage, '/data', [6379])
      redis = queue
      await ready(http, '/', null, graph)
      await ready(rest, qdrant.health, null, search)
      assert.equal(cli('PING'), 'PONG')
      if (source) {
        assert.equal(cli('LRANGE', queueKey, '0', '-1'), pending)
        assert.equal(cli('DEL', pauseKey), '1')
      }
      return { ...qdrant.config(rest, grpc), NEO4J_ENABLE: 'true', NEO4J_URI: 'bolt://127.0.0.1:' + bolt,
        NEO4J_USERNAME: 'neo4j', REDIS_ADDR: '127.0.0.1:' + port, STREAM_MANAGER_TYPE: 'redis' }
    },
    pause() {
      assert.equal(cli('SET', pauseKey, '1', 'NX'), 'OK')
    },
    async checkpoint() {
      for (let i = 0; i < 20 && cli('LLEN', queueKey) === '0'; i++) await delay(250)
      assert.equal(cli('LLEN', queueKey), '1')
      pending = cli('LRANGE', queueKey, '0', '-1')
      assert(pending.length > 0)
    },
    freeze() {
      assert.equal(cli('SAVE'), 'OK')
      docker('stop', '-t', '60', ...containers)
      for (const id of containers) {
        const status = docker('inspect', '-f', '{{.Config.Image}} {{.State.ExitCode}} {{.State.OOMKilled}}', id)
        assert(status.endsWith(' 0 false'), 'Unexpected shutdown ' + status)
      }
      source = volumes.slice()
    },
    checkDrained() {
      assert.equal(cli('LLEN', queueKey), '0')
      assert.equal(cli('LLEN', 'asynq:{default}:active'), '0')
      assert.equal(cli('ZCARD', 'asynq:{default}:retry'), '0')
    },
    close() {
      if (containers.length) docker('rm', '-fv', ...containers)
      if (volumes.length) docker('volume', 'rm', ...volumes)
    },
  }
}
