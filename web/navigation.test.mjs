import test from 'node:test'
import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { fileURLToPath } from 'node:url'
import path from 'node:path'

const __dirname = path.dirname(fileURLToPath(import.meta.url))
const navSrcPath = path.join(__dirname, 'src', 'navigation.ts')

async function loadNavigation() {
  try {
    return await import('./src/navigation.ts')
  } catch {
    const esbuild = await import('esbuild')
    const raw = readFileSync(navSrcPath, 'utf8')
    const { code } = await esbuild.transform(raw, { loader: 'ts', format: 'esm' })
    const dataUrl = `data:text/javascript;base64,${Buffer.from(code).toString('base64')}`
    return await import(dataUrl)
  }
}

const { serviceState, serviceTarget } = await loadNavigation()

test('service links resolve to the relevant view and selection', () => {
  for (const [tab, units] of Object.entries({
    litespeed: ['nginx', 'lsws', 'openlitespeed'],
    mail: ['postfix', 'opendkim', 'dovecot'],
    dns: ['bind9', 'named'],
    ftp: ['pure-ftpd'],
    security: ['fail2ban'],
  })) {
    for (const unit of units) assert.deepEqual(serviceTarget(unit), { tab })
  }
  for (const database of ['postgresql', 'mariadb']) {
    assert.deepEqual(serviceTarget(database), { tab: 'databases', database })
  }
  assert.deepEqual(serviceTarget('redis-server'), { tab: 'cache', cache: 'redis' })
  assert.deepEqual(serviceTarget('memcached'), { tab: 'cache', cache: 'memcached' })
  assert.deepEqual(serviceTarget('php8.2-fpm'), { tab: 'php', phpVersion: '8.2' })
  assert.equal(serviceTarget('other'), undefined)
})

test('status labels distinguish transitional, stopped and unknown states', () => {
  const en = (_, english) => english
  const tr = turkish => turkish
  assert.equal(serviceState('inactive', en), 'Stopped')
  assert.equal(serviceState('activating', tr), 'Başlatılıyor')
  assert.equal(serviceState('failed', tr), 'Hata')
  assert.equal(serviceState('unknown', en), 'Unknown')
})
