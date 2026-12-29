// Browser tests always run against a loopback port and a temporary save.
import { spawn, execFileSync } from 'node:child_process'
import { once } from 'node:events'
import { existsSync } from 'node:fs'
import { mkdtemp, rm, mkdir } from 'node:fs/promises'
import { createRequire } from 'node:module'
import { tmpdir } from 'node:os'
import { join, resolve } from 'node:path'
import { fileURLToPath } from 'node:url'

const requireWeb = createRequire(new URL('../web/package.json', import.meta.url))
const { chromium } = process.env.PLAYWRIGHT_MODULE
  ? await import(process.env.PLAYWRIGHT_MODULE)
  : requireWeb('playwright')
export const root = fileURLToPath(new URL('../', import.meta.url))
export const delay = (ms) => new Promise((r) => setTimeout(r, ms))
export async function until(predicate, reason, ms = 15000) {
  const end = Date.now() + ms
  while (Date.now() < end) {
    if (await predicate()) return
    await delay(130)
  }
  throw Error('Timeout: ' + reason)
}
export const btn = (page, name) => page.getByRole('button', { name, exact: typeof name === 'string' })
export async function shot(p, name) {
  if (!process.env.DEMO_SHOTS) return
  await mkdir(process.env.DEMO_SHOTS, { recursive: true })
  await p.screenshot({ path: join(process.env.DEMO_SHOTS, name + '.png') })
}
export async function sandbox() {
  const temp = await mkdtemp(join(tmpdir(), 'wgjx-e2e-'))
  const binary = resolve(process.argv[2] || join(root, 'release', 'wgjx-linux-amd64'))
  const save = join(temp, 'test.db')
  const errors = []
  let registered = 0
  let browser, child, url, output, spawnError
  function seed(kind) {
    if (child || existsSync(save)) throw Error('Only seed an empty test directory')
    registered = 4
    execFileSync('go', ['test', '-count=1', '-run', '^TestBrowserFixture$', '.'], {
      cwd: root,
      encoding: 'utf8',
      env: { ...process.env, WGJX_FIXTURE_KIND: kind, WGJX_FIXTURE_DIR: temp },
    })
  }
  const fixturePassword = 'offline-fixture'
  async function register(page) {
    const res = await page.request.post(url + 'api/register', {
      data: { username: 'tester' + (registered + 1), password: fixturePassword },
    })
    if (!res.ok()) throw Error('Test registration failed: ' + (await res.text()))
    registered++
    await page.goto(url)
  }
  async function login(page, seat = 1) {
    // Create any earlier commanders as ordinary users, without sharing cookies.
    while (registered < seat) {
      const res = await fetch(url + 'api/register', {
        method: 'POST', headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ username: 'tester' + (registered + 1), password: fixturePassword }),
      })
      if (!res.ok) throw Error('Test account setup failed')
      await res.arrayBuffer()
      registered++
    }
    await page.goto(url)
    await page.getByLabel('用户名').fill('tester' + seat)
    await page.getByLabel('密码', { exact: true }).fill(fixturePassword)
    await btn(page, '登录并进入世界').click()
    await page.locator('main[data-seat="' + (seat - 1) + '"]').waitFor()
  }
  async function start(...args) {
    if (child) throw Error('The test world is already running')
    output = ''
    child = spawn(binary, ['-db', save, '-addr', url ? new URL(url).host : '127.0.0.1:0', ...args], {
      stdio: ['ignore', 'pipe', 'inherit'],
    })
    child.on('error', (err) => (spawnError = err))
    child.stdout.setEncoding('utf8').on('data', (s) => (output += s))
    await until(() => {
      if (spawnError) throw spawnError
      if (child.exitCode != null) throw Error('Host startup failed')
      return output.includes('Ctrl+C')
    }, 'start host')
    url = output.match(/http:\/\/127\.0\.0\.1:\d+\//)[0]
    return url
  }
  async function stop() {
    if (child?.pid && child.exitCode == null && child.signalCode == null) {
      const exited = once(child, 'exit')
      child.kill('SIGTERM')
      await exited
    }
    child = null
  }
  async function newPage(width = 1280, height = 720, options = {}) {
    if (!browser) {
      const systemBrowser =
        process.platform === 'linux' &&
        !existsSync(chromium.executablePath()) &&
        existsSync('/usr/bin/chromium')
          ? '/usr/bin/chromium'
          : undefined
      browser = await chromium.launch({
        headless: true,
        executablePath: process.env.CHROMIUM_BIN || systemBrowser,
      })
    }
    const context = await browser.newContext({ viewport: { width, height }, ...options })
    const page = await context.newPage()
    page.setDefaultTimeout(6500)
    page.on('pageerror', (e) => errors.push(e.message))
    page.on('console', (m) => {
      if (['error', 'warning'].includes(m.type())) errors.push(m.text().slice(0, 240))
    })
    return page
  }
  async function state(page) {
    const res = await page.request.get(url + 'api/state')
    if (!res.ok()) throw Error('Failed to load seat state: ' + res.status())
    return res.json()
  }
  async function command(page, action) {
    const v = await state(page)
    const resp = await page.request.post(url + 'api/command', {
      data: { ...action, Seq: v.Me.Seq + 1, Seat: v.Me.ID + 1 },
    })
    const reply = await resp.json()
    if (!resp.ok()) throw Error(reply.error)
    return reply.state
  }
  async function cleanup() {
    try {
      await browser?.close()
    } finally {
      await stop()
      await rm(temp, { force: true, recursive: true })
    }
  }
  return { seed, login, start, stop, newPage, state, command, register, cleanup, errors, save, temp }
}
