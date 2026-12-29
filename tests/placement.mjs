import assert from 'node:assert/strict'
import { sandbox, btn, until, delay, shot } from './harness.mjs'

const h = await sandbox()
try {
  const url = await h.start('-speed', '1')
  const p = await h.newPage(480, 320, { hasTouch: true, isMobile: true })
  let frames = 0
  let quotes = 0
  p.on('websocket', (ws) => ws.on('framereceived', () => frames++))
  p.on('request', (r) => {
    if (r.url().endsWith('/api/preview')) quotes++
  })
  await h.register(p)
  const field = p.locator('.field[data-ready=true]')
  const tap = (x, y) => p.touchscreen.tap(x, y)
  await field.waitFor()
  await p.locator('.autoTop').waitFor()
  const start = await h.state(p)
  const sendPreview = async (data) => (await p.request.post(url + 'api/preview', { data })).json()
  assert.equal((await sendPreview({ Kind: 'build', Item: 'mine', At: start.Me.Veins[1] })).OK, true)
  await btn(p, '建造').tap()
  await btn(p, /围墙/).tap()
  await tap(174, 92)
  await p.getByText(/可再点终点/).waitFor()
  await tap(284, 92)
  await p.getByText(/6 格.*30 金属/).waitFor()
  // The world clock can advance between a finger landing and lifting.
  // An unchanged plan must stay confirmed across unrelated snapshots.
  const confirmed = quotes
  const readyAt = frames
  await until(() => frames >= readyAt + 2, 'idle snapshots')
  await delay(150)
  assert.equal(quotes, confirmed, 'idle clock invalidated an unchanged wall plan')
  await shot(p, 'wall')
  assert.equal((await h.state(p)).Me.Seq, 0)
  await btn(p, '确认建造').tap()
  await until(async () => (await h.state(p)).Me.Seq === 1, 'two end points')
  let v = await h.state(p)
  assert.equal(v.Me.Buildings.length - start.Me.Buildings.length, 6)
  assert.equal(v.Me.Metal, 2370)
  await btn(p, '建造').tap()
  await btn(p, /炮塔/).tap()
  let slow = false
  await p.route('**/api/preview', async (route) => {
    const body = route.request().postDataJSON()
    if (body.At.X === 15 && body.At.Y === 20) {
      slow = true
      const response = await route.fetch()
      await delay(440)
      await route.fulfill({ response }).catch(() => {})
    } else await route.continue()
  })
  await tap(196, 224)
  await until(() => slow, 'delayed quote')
  await tap(240, 134)
  await p.locator('.placementHint.invalid').waitFor()
  await delay(600)
  assert.ok(await btn(p, '确认建造').isDisabled())
  await shot(p, 'invalid')
  assert.equal((await h.state(p)).Me.Seq, 1)
  await tap(196, 224)
  await until(() => btn(p, '确认建造').isEnabled(), 'new valid quote')
  await p.setViewportSize({ width: 320, height: 180 })
  await until(async () => (await p.locator('canvas').count()) === 0, 'unload field')
  await p.setViewportSize({ width: 480, height: 320 })
  await field.waitFor()
  await until(() => btn(p, '确认建造').isEnabled(), 're-validated layout')
  await shot(p, 'retained')
  await btn(p, '确认建造').tap()
  await until(async () => (await h.state(p)).Me.Seq === 2, 'retained placement')
  assert.ok((await h.state(p)).Me.Buildings.some((b) => b.X === 15 && b.Y === 20 && b.Kind === 'tower'))
  await btn(p, '建造').waitFor()

  // Chromium sends real touch pointer streams, cancellation and capture.
  const cdp = await p.context().newCDPSession(p)
  const gesture = (type, touchPoints) => cdp.send('Input.dispatchTouchEvent', { type, touchPoints })
  await gesture('touchStart', [
    { x: 190, y: 170, id: 1 },
    { x: 290, y: 170, id: 2 },
  ])
  await gesture('touchMove', [
    { x: 110, y: 170, id: 1 },
    { x: 360, y: 170, id: 2 },
  ])
  await gesture('touchEnd', [])
  await gesture('touchStart', [{ x: 220, y: 180, id: 3 }])
  await gesture('touchMove', [{ x: 108, y: 124, id: 3 }])
  await gesture('touchEnd', [])
  await delay(75)
  const center = await field.getAttribute('data-center')
  assert.notEqual(center, '17.00,17.00')
  await shot(p, 'zoom')
  await btn(p, '速览').tap()
  await p.locator('main.compact').waitFor()
  await btn(p, '地图').tap()
  await field.waitFor()
  assert.equal(await field.getAttribute('data-center'), center)
  await gesture('touchStart', [{ x: 220, y: 180, id: 4 }])
  await gesture('touchCancel', [])
  await delay(170)
  assert.equal((await h.state(p)).Me.Seq, 2)
  assert.deepEqual(h.errors, [])
  console.log(
    'PASS: two-tap wall, delayed preview, obstruction, reflow with pending placement, pinch/pan, camera restore and cancellation',
  )
} finally {
  await h.cleanup()
}
