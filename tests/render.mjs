import assert from 'node:assert/strict'
import { sandbox, btn, until, delay, shot } from './harness.mjs'
const h = await sandbox()
try {
  const url = await h.start('-speed', '1')
  const p = await h.newPage(1280, 720)
  await p.addInitScript(() => {
    const draw = CanvasRenderingContext2D.prototype.drawImage
    const report = (window.paintReport = { times: [], first: 0 })
    CanvasRenderingContext2D.prototype.drawImage = function (image, ...args) {
      if (
        args.length === 4 &&
        image.width >= 1000 &&
        this.canvas.parentElement?.classList.contains('field') &&
        this.getTransform().a === 1 &&
        this.getTransform().e === 0 &&
        this.getTransform().f === 0
      ) {
        const now = performance.now()
        report.first ||= now
        report.times.push(now)
      }
      return draw.apply(this, [image, ...args])
    }
  })
  await p.goto(url)
  await p.locator('.field[data-ready=true] canvas').waitFor()
  await p.waitForFunction(() => window.paintReport.first > 0)
  await delay(600)
  const count = () => p.evaluate(() => window.paintReport.times.length)
  const start = await count()
  await delay(2400)
  const idle = (await count()) - start
  const load = await p.evaluate(() => {
    const assets = performance.getEntriesByType('resource').filter((e) => /\.(js|css)$/.test(e.name))
    return {
      first: Math.round(window.paintReport.first),
      js: assets.filter((e) => e.name.endsWith('.js')).reduce((n, e) => n + e.decodedBodySize, 0),
      transferred: assets.reduce((n, e) => n + e.encodedBodySize, 0),
    }
  })
  await shot(p, 'render-base')
  if (!process.env.RENDER_BASELINE) {
    await p.evaluate(() => {
      Object.defineProperty(document, 'hidden', { configurable: true, value: true })
      document.dispatchEvent(new Event('visibilitychange'))
    })
    const paused = await count()
    await delay(720)
    assert.equal(await count(), paused, 'background tab must not render')
    await p.evaluate(() => {
      delete document.hidden
      document.dispatchEvent(new Event('visibilitychange'))
    })
    await until(async () => (await count()) > paused, 'visible tab resumed')
  }
  const center = await p.locator('.field').getAttribute('data-center')
  const before = await count()
  await p.mouse.move(630, 372)
  await p.mouse.down()
  await p.mouse.move(790, 450, { steps: 28 })
  await p.mouse.up()
  const pans = (await count()) - before
  assert.notEqual(await p.locator('.field').getAttribute('data-center'), center)
  await p.mouse.wheel(0, 130)
  await delay(90)
  const zoom = await count()
  await btn(p, '速览').click()
  await p.locator('.field').waitFor({ state: 'detached' })
  await delay(380)
  const stopped = await count()
  await delay(550)
  assert.equal(stopped, await count(), 'overview must stop all field draws')
  await btn(p, '地图').click()
  await p.locator('.field[data-ready=true] canvas').waitFor()
  await until(async () => (await count()) > stopped, 'drawing resumed')
  await p.setViewportSize({ width: 480, height: 320 })
  await until(
    () =>
      p.evaluate(() => {
        const c = document.querySelector('.field canvas')
        return c && c.width === 480 && c.height === c.parentElement.clientHeight
      }),
    'canvas fits after resize',
  )
  await shot(p, 'render-small')
  const me = (await h.state(p)).Me
  await h.command(p, { Kind: 'dispatch', ID: 2, Force: me.Troops })
  await p
    .locator('.alerts')
    .getByText(/部队行军中/)
    .waitFor()
  const tick = await count()
  await delay(1200)
  const march = (await count()) - tick
  if (!process.env.RENDER_BASELINE) {
    await p.setViewportSize({ width: 360, height: 640 })
    await btn(p, '更多').click()
    await p.locator('[role=dialog]').waitFor()
    await delay(160)
    const covered = await count()
    await delay(500)
    assert.equal(covered, await count(), 'full-width drawer should pause animation')
    await btn(p, '关闭').click()
    await until(async () => (await count()) > covered, 'drawer closed')
  }
  console.log('Map', JSON.stringify({ ...load, idle2400: idle, pan28: pans, march1200: march }))
  assert.ok(zoom > before + pans, 'wheel redraw')
  assert.ok(pans >= 3, 'drag should be visible in motion')
  assert.ok(march >= 10, 'march should animate')
  if (!process.env.RENDER_BASELINE) {
    assert.ok(idle <= 11 && idle >= 3, 'idle draws should follow actual ambient ticks')
    assert.ok(load.transferred > 0 && load.transferred < 180000, 'serve the compressed JS and CSS')
    assert.ok(load.js < 400000, 'avoid pulling in a redundant rendering engine')
  }
  assert.deepEqual(h.errors, [])
  console.log('PASS: idle map, camera input, wheel, release and resume, resize and march')
} finally {
  await h.cleanup()
}
