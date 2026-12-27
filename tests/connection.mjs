import assert from 'node:assert/strict'
import { sandbox, btn, until } from './harness.mjs'

const h = await sandbox()
try {
  const url = await h.start('-require-code')
  const page = await h.newPage(480, 320)
  const oldKey = h.key(1)
  await page.goto(url)
  await page.getByLabel('席位码').fill(oldKey)
  await btn(page, '进入世界').click()
  await page.locator('.field[data-ready=true]').waitFor()
  await until(async () => page.locator('.autoTop').isVisible(), 'first snapshot')

  // Simulate a response lost after the server has already committed the order.
  const bodies = []
  await page.route('**/api/command', async (route) => {
    bodies.push(route.request().postData())
    if (bodies.length === 1) {
      const original = await route.fetch()
      assert.ok(original.ok())
      await route.fulfill({ status: 200, body: '{', contentType: 'application/json' })
    } else await route.continue()
  })
  await page.mouse.click(141, 187)
  await btn(page, '确认建造').click()
  await btn(page, '建造').waitFor()
  assert.equal(bodies.length, 2)
  assert.equal(bodies[0], bodies[1])
  assert.equal((await h.state(page)).Rate, 108)
  assert.equal((await h.state(page)).Me.Seq, 1)
  await h.stop()
  await page.getByText('重连中').waitFor()
  await h.start('-require-code')
  await until(async () => {
    const label = await page
      .locator('.metal')
      .innerText()
      .catch(() => '')
    return label.includes('108') && (await page.locator('.autoTop').isVisible())
  }, 'reconnect to new host')
  await h.stop()
  await h.start('-renew-seat', '1', '-require-code')
  await page.getByLabel('席位码').waitFor()
  assert.notEqual(h.key(1), oldKey)
  await page.getByLabel('席位码').fill(h.key(1))
  await btn(page, '进入世界').click()
  await page.locator('.field[data-ready=true]').waitFor()
  assert.equal((await h.state(page)).Rate, 108)
  assert.equal((await h.state(page)).Me.ID, 0)
  assert.deepEqual(
    h.errors.filter((m) => !/401|ERR_CONNECTION_REFUSED|WebSocket connection/.test(m)),
    [],
  )
  console.log('PASS: lost command receipt, reconnect after restart, seat renewal and recovery')
} finally {
  await h.cleanup()
}
