import { execFileSync } from 'node:child_process'
import { randomUUID } from 'node:crypto'
import { expect } from '@playwright/test'
import { wikiFixture } from './wiki-fixture.mjs'

// Only interrupt app instances in a tagged, disposable Compose project.
export async function recoverAssociation() {
  const project = process.env.E2E_ASSOCIATION_FAULT_PROJECT
  if (!/^wkassoc[0-9]+$/.test(project)) throw new Error('Expected isolated association test project')
  const docker = (...args) => {
    const cmd = process.platform === 'win32' ? ['wsl', '-d', 'Debian', '--', 'docker'] : ['docker']
    return execFileSync(cmd[0], [...cmd.slice(1), ...args], { encoding: 'utf8', timeout: 60000 }).trim()
  }
  const app = project + '-app-1'
  const names = [app]
  if (process.env.E2E_ASSOCIATION_DUAL === '1') names.push(project + '-peer')
  const containers = names.map(name => JSON.parse(docker('inspect','--format','{{json .}}',name)))
  for (const {Config,State} of containers) {
    expect(Config.Labels['com.docker.compose.project']).toBe(project)
    expect(Config.Labels['com.docker.compose.service']).toBe('app')
    expect(Config.Image).toMatch(/^wekbgo-e2e\/app:/)
    expect(State.Running).toBe(true)
  }
  expect(docker('port', project + '-frontend-1','80/tcp')).toBe('127.0.0.1:' + process.env.E2E_UI_PORT)
  const key = 'wiki-probe-' + randomUUID()
  const gate = async method => (await fetch('http://127.0.0.1:' + process.env.E2E_MOCK_PORT + '/' + key + '/gate', {method})).json()
  await gate('POST')
  const {api,kb,path} = await wikiFixture(false,key + '/v1')
  const root = '/knowledge-bases/' + kb.id
  const base = root + '/associations/builds'
  try {
    const run = (await api('POST',base,{mode:'incremental',targets:['wiki']},202,{'Idempotency-Key':randomUUID()})).data
    await expect.poll(async () => (await gate('GET')).wiki, { timeout: 45000 }).toBeGreaterThan(0)
    try {
      docker('kill',...names)
    } finally {
      docker('start',...names)
      await gate('PUT')
    }
    await expect.poll(async () => {
      try { return (await api('GET',base+'/'+run.id)).data.state } catch { return 'starting' }
    }, {timeout:210000, intervals:[1000,3000,5000]}).toBe('succeeded')
    expect((await api('GET', base)).data.runs).toHaveLength(1)
    expect((await api('GET', path+'/pages?page_type=summary')).pages).toHaveLength(1)
    expect((await api('GET', root+'/associations/status')).data.wiki_pending).toBe(0)
    expect((await gate('GET')).page).toBeGreaterThan(0)
  } finally {
    await gate('DELETE')
    await api('DELETE',root,undefined,[200,202])
  }
}
