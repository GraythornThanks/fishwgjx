import assert from 'node:assert/strict'
import { sandbox, btn, shot, until } from './harness.mjs'

const h = await sandbox()
try {
  const url = await h.start()
  const p = await h.newPage(1366, 768)
  const plan = await (await p.request.get(url + 'api/factory')).json()
  assert.equal(plan.Routes.length, 6)
  assert.equal(plan.SightRadius, 7)
  await p.goto(url)
  const map = p.locator('.floor-map')
  const fog = map.locator('.fog')
  const me = map.locator('.actor.local')
  await me.waitFor()
  assert.equal((await me.locator('.locator text').textContent()).trim(), '你')
  assert.equal(await map.locator('.actor').last().getAttribute('data-id'), '0')
  assert.equal(await map.locator('.actor[data-id="1"]').count(), 0)
  assert.equal(await map.locator('.terminal').count(), 8)
  assert.ok((await map.locator('.patrol').count()) < plan.Routes.length)

  // Wait for a patrol to enter sight. Several positions within one server
  // step verify interpolation without imposing a hardware-specific fps target.
  const guard = map.locator('.patrol[data-id="0"]')
  await guard.waitFor({ timeout: 13000 })
  const positions = await guard.evaluate(async (el) => {
    const samples = new Set()
    for (let i = 0; i < 10; i++) {
      await new Promise(requestAnimationFrame)
      samples.add(el.getAttribute('transform'))
    }
    return samples.size
  })
  assert.ok(positions >= 4, 'patrol should move smoothly between grid cells')
  await shot(p, 'patrol')
  const initial = await fog.getAttribute('d')
  await p.keyboard.press('d')
  await until(async () => (await fog.getAttribute('d')) !== initial, 'field of view follows the player')

  const panel = p.locator('.control')
  for (const [width, height] of [
    [1366, 768],
    [1024, 600],
    [390, 844],
    [320, 568],
    [568, 320],
  ]) {
    await p.setViewportSize({ width, height })
    const before = await map.boundingBox()
    assert.ok(before.y >= 0 && before.y + before.height <= height)
    await map.hover()
    await p.mouse.wheel(0, 600)
    const bottom = await panel.evaluate((el) => {
      window.scrollTo(0, 500)
      el.scrollTop = el.scrollHeight
      return el.scrollTop
    })
    if (height < 700) assert.ok(bottom > 0, 'short screens must allow scrolling inside the controls')
    assert.deepEqual(await map.boundingBox(), before)
    assert.equal(await p.evaluate(() => window.scrollY), 0)
    await panel.evaluate((el) => (el.scrollTop = 0))
  }
  await p.setViewportSize({ width: 390, height: 844 })
  const before = await map.boundingBox()
  await btn(p, '炒股').click()
  await btn(p, '苹果').click()
  assert.equal(await p.locator('#amount').isVisible(), false)
  await btn(p, '买入').click()
  const dialog = p.getByRole('dialog', { name: '买入苹果' })
  await dialog.waitFor()
  let sent = 0
  p.on('request', (r) => {
    if (r.method() === 'POST') sent++
  })
  await p.keyboard.press('ArrowLeft')
  await p.keyboard.press('d')
  await p.keyboard.press('Escape')
  await dialog.waitFor({ state: 'hidden' })
  assert.equal(await btn(p, '苹果').getAttribute('aria-pressed'), 'true')
  await p.keyboard.press('Escape')
  await p.locator('dialog.exchange').waitFor({ state: 'hidden' })
  assert.equal(sent, 0)
  assert.deepEqual(await map.boundingBox(), before)
  assert.deepEqual(h.errors, [])
  console.log('PASS fog, visible patrol animation, fixed map, independent scrolling and modal shortcuts')
} finally {
  await h.cleanup()
}
