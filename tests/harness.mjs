// Browser tests always run against a loopback port and a temporary save.
import { spawn } from 'node:child_process'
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
  let browser, child, url, output, spawnError
  function adminURL() {
    return 'http://' + output.match(/管理入口\s+(127\.0\.0\.1:\d+)/)[1] + '/admin'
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
  async function cleanup() {
    try {
      await browser?.close()
    } finally {
      await stop()
      await rm(temp, { force: true, recursive: true })
    }
  }
  return { adminURL, start, stop, newPage, state, cleanup, errors, save, temp }
}
