import assert from 'node:assert/strict'
import { sandbox, btn, until } from './harness.mjs'
// Simulate an update from another tab while the pointer is held down.
// A row must not retarget its cancel action after an incoming reorder.
const h = await sandbox()
try {
  const url = await h.start('-speed', '1')
  const p = await h.newPage(740, 680)
  await p.goto(url)
  await p.locator('.field[data-ready=true]').waitFor()
  for (const i of [3, 4, 5]) await h.command(p, { Kind: 'enqueue', Lane: 1, Index: i })
  if (await btn(p, '队列').isVisible()) {
    await btn(p, '队列').click()
  }
  await btn(p, '科研').click()
  const finger = btn(p, '取消采掘技术')
  await finger.waitFor()
  const waiting = [3, 4, 5]
  const names = ['采掘技术', '火控技术', '装甲技术']
  const cancellations = []
  p.on('request', (r) => {
    if (r.url().endsWith('/api/command') && r.postDataJSON()?.Kind === 'cancel')
      cancellations.push(r.postDataJSON().ID)
  })
  for (let n = 0; n < 10; n++) {
    const box = await btn(p, '取消' + names[waiting[0] - 3]).boundingBox()
    await p.mouse.move(box.x + box.width / 2, box.y + box.height / 2)
    await p.mouse.down()
    const item = waiting.pop()
    waiting.unshift(item)
    await h.command(p, { Kind: 'prioritize', Lane: 1, Index: 2, ID: item + 1 })
    await p
      .locator('.queueItem')
      .first()
      .getByRole('button', { name: '取消' + names[item - 3] })
      .waitFor()
    await p.mouse.up()
    await p.evaluate(() => new Promise((done) => requestAnimationFrame(() => requestAnimationFrame(done))))
    assert.deepEqual(
      cancellations,
      [],
      'the old gesture must not cancel the replacement at the same position',
    )
    assert.deepEqual((await h.state(p)).Me.Queues[1], waiting)
  }
  assert.deepEqual((await h.state(p)).Me.Queues[1], [5, 3, 4])
  await finger.click()
  await until(async () => (await h.state(p)).Me.Queues[1]?.length === 2, 'explicit cancellation')
  assert.deepEqual((await h.state(p)).Me.Queues[1], [5, 4])
  assert.deepEqual(cancellations, [4])
  assert.deepEqual(h.errors, [])
  console.log('PASS: another tab reorders a job between press and release without retargeting cancel')
} finally {
  await h.cleanup()
}
