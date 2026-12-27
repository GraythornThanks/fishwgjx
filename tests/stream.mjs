import assert from 'node:assert/strict'
import { sandbox, btn, until } from './harness.mjs'

const h = await sandbox()
try {
  const url = await h.start('-speed', '120')
  const p = await h.newPage(780, 560)
  // Drop one complete message *after* WebSocket decompression. This still
  // exercises real permessage-deflate and the production socket handlers.
  await p.addInitScript(() => {
    const counts = (window.framesTest = {
      full: 0,
      delta: 0,
      drop: false,
      fog: 0,
      links: 0,
      skipped: 0,
      badFog: false,
    })
    window.WebSocket = class extends WebSocket {
      constructor(...args) {
        super(...args)
        if (!this.url.includes('/api/ws?changes=1')) return
        counts.links++
        this.addEventListener('message', (e) => {
          const data = JSON.parse(e.data)
          if (!data.Base) {
            counts.full++
            return
          }
          if (counts.drop) {
            counts.skipped++
            counts.drop = false
            e.stopImmediatePropagation()
            return
          }
          if (counts.badFog) {
            counts.badFog = false
            data.Fog = [{ At: 1e8, Text: 'AA' }]
            Object.defineProperty(e, 'data', { value: JSON.stringify(data) })
          }
          if (data.Fog) counts.fog++
          counts.delta++
        })
      }
    }
  })
  await p.goto(url)
  await p.locator('.field[data-ready=true]').waitFor()
  await p.waitForFunction(() => window.framesTest.delta > 0)
  await btn(p, '探索').click()
  await p.evaluate(() => (window.framesTest.drop = true))
  await h.command(p, { Kind: 'explore', At: { X: 40, Y: 40 } })
  await p.waitForFunction(() => window.framesTest.full === 2)
  await p.getByText('机甲 · 40, 40').waitFor()
  const v = await h.state(p)
  const covered = Buffer.from(v.Me.Seen, 'base64').filter((x) => x).length
  assert.equal(
    await btn(p, /勘探未知区域/)
      .locator('em')
      .innerText(),
    ((100 * covered) / 6400).toFixed(1) + '%',
  )
  assert.ok(await p.evaluate(() => window.framesTest.fog > 0))
  // Send an invalid offset, then require a new full view before proceeding.
  await p.evaluate(() => (window.framesTest.badFog = true))
  await p.waitForFunction(() => window.framesTest.full === 3)
  await p.locator('.autoTop').waitFor({ state: 'attached' })
  let release
  const delayed = new Promise((resolve) => (release = resolve))
  let ack
  await p.route('**/api/command', async (route) => {
    const response = await route.fetch()
    ack = await response.json()
    await delayed
    await route.fulfill({ response })
  })
  await h.command(p, { Kind: 'home' })
  await btn(p, /停止返航 剩余/).click()
  await until(() => !!ack, 'stop receipt')
  assert.equal(ack.state.Me.Seq, 3)
  const latest = await h.command(p, { Kind: 'explore', At: { X: 40, Y: 40 } })
  assert.equal(latest.Me.Seq, 4)
  await p.getByText('机甲 · 40, 40').waitFor()
  const fulfilled = p.waitForResponse('**/api/command')
  release()
  await fulfilled
  const prev = await p.evaluate(() => window.framesTest.delta)
  await p.waitForFunction((n) => window.framesTest.delta > n, prev)
  assert.ok(await p.getByText('机甲 · 40, 40').isVisible())
  const tracking = await p.evaluate(() => window.framesTest)
  assert.equal(tracking.links, 3)
  assert.equal(tracking.skipped, 1)
  assert.equal((await h.state(p)).Me.Seq, 4)
  assert.deepEqual(h.errors, [])
  console.log('PASS: interrupted chain, invalid fog, fresh snapshot and delayed HTTP receipt', tracking)
} finally {
  await h.cleanup()
}
