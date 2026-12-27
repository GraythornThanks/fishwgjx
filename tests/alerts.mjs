import assert from 'node:assert/strict'
import { sandbox, btn, shot, until } from './harness.mjs'
const h = await sandbox()
try {
  h.seed('fronts')
  await h.start('-speed', '1')
  const p = await h.newPage(320, 280, { hasTouch: true })
  await h.login(p, 4)
  await p.locator('.field[data-ready=true]').waitFor()
  await h.command(p, { Kind: 'dispatch', ID: 20, Force: [1, 0, 0, 0, 0] })
  await h.command(p, { Kind: 'explore', At: { X: 40, Y: 40 } })
  const together = btn(p, /3 路来袭.*部队行军中/)
  await together.waitFor()
  const stop = btn(p, /停止移动/)
  await stop.waitFor()
  for (const [width, height] of [
    [320, 280],
    [360, 420],
    [480, 320],
  ]) {
    await p.setViewportSize({ width, height })
    await p.evaluate(() => new Promise((r) => requestAnimationFrame(() => requestAnimationFrame(r))))
    assert.equal(await p.locator('.alerts button').count(), 2)
    const a = await together.boundingBox(),
      b = await stop.boundingBox()
    assert.ok(
      a.y >= 44 && a.x + a.width <= width - 50 && a.y + a.height <= b.y && b.y + b.height <= height - 48,
    )
    assert.equal(await p.locator('.objective').count(), 0)
    await shot(p, 'alerts-' + width)
  }
  await together.tap()
  await p.getByRole('group', { name: '切换受袭阵地' }).waitFor()
  await btn(p, '关闭').tap()
  assert.ok((await h.state(p)).Me.Route.length > 0)
  await stop.tap()
  await until(async () => !(await h.state(p)).Me.Route?.length, 'stop pilot only')
  assert.ok((await h.state(p)).Me.March)
  await p.setViewportSize({ width: 1200, height: 721 })
  await p.locator('.alerts .danger').waitFor()
  await btn(p, /部队行军中/).waitFor()
  assert.equal(await p.locator('.alerts .grouped').count(), 0)
  assert.deepEqual(h.errors, [])
  console.log(
    'PASS: three incoming forces, outgoing team, independent movement stop, narrow and wide map alerts',
  )
} finally {
  await h.cleanup()
}
