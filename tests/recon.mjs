import assert from 'node:assert/strict'
import { sandbox, btn, shot, until } from './harness.mjs'
const h = await sandbox()
try {
  const url = await h.start('-speed', '1', '-require-code')
  const p = await h.newPage(480, 320, { hasTouch: true })
  await h.login(p, 3)
  await p.locator('.field[data-ready=true]').waitFor()
  const more = btn(p, '更多')
  await more.focus()
  await p.keyboard.press('Enter')
  await p.getByRole('dialog').waitFor()
  await p.keyboard.press('Escape')
  await until(async () => more.evaluate((el) => el === document.activeElement), 'restore focus to opener')
  const before = await h.state(p)
  const open = async () => {
    await btn(p, '更多').tap()
    await btn(p, '探索').tap()
    await btn(p, /下周 · .*巡察/).tap()
    await p.locator('.recon').waitFor()
  }
  await open()
  const start = btn(p, /开始巡察/)
  await start.waitFor()
  const rows = p.locator('.recon .station')
  assert.equal(await rows.count(), 3)
  await shot(p, 'recon-stations')
  await btn(p, '预览地图').tap()
  await p.locator('.mapBody canvas').waitFor()
  await shot(p, 'recon-full')
  await btn(p, '返回路线').tap()
  await btn(p, '上移第2站').tap()
  assert.match(await rows.first().innerText(), /中央信标/)
  await btn(p, '移除第1站').tap()
  await btn(p, '地图选点').tap()
  const map = p.locator('.mapBody canvas')
  await map.waitFor()
  await shot(p, 'recon-chart')
  const box = await map.boundingBox()
  await p.touchscreen.tap(box.x + box.width * 0.35, box.y + box.height * 0.64)
  await btn(p, '加入路线').tap()
  await start.waitFor()
  assert.equal(await rows.count(), 3)
  assert.match(await rows.last().innerText(), /自定坐标/)
  await btn(p, '移除第3站').tap()
  await btn(p, '加入中央信标').tap()
  await btn(p, '上移第3站').tap()
  await start.waitFor()
  for (const [width, height] of [
    [320, 280],
    [320, 180],
    [420, 300],
    [380, 700],
  ]) {
    await p.setViewportSize({ width, height })
    await p.evaluate(
      () => new Promise((resolve) => requestAnimationFrame(() => requestAnimationFrame(resolve))),
    )
    assert.deepEqual(
      await p.evaluate(() =>
        Array.from(document.querySelectorAll('aside,.content,.recon,.strip,.station,.signal'))
          .filter((el) => el.scrollWidth > el.clientWidth + 1)
          .map((el) => el.className),
      ),
      [],
    )
    await start.scrollIntoViewIfNeeded()
    await shot(p, 'recon-' + height)
  }
  assert.equal((await h.state(p)).Me.Seq, before.Me.Seq)
  await p.setViewportSize({ width: 480, height: 320 })
  await start.tap()
  await until(async () => (await h.state(p)).Me.Mission === 'recon', 'route accepted')
  const underway = await h.state(p)
  const xy = ({ X, Y }) => ({ X, Y })
  assert.deepEqual(
    underway.Me.Waypoints,
    [before.Spotlight, before.Operation.At, before.NextSpotlight].map(xy),
  )
  assert.ok(underway.Me.Route.length > 30)
  await open()
  assert.ok(await p.locator('.world').evaluate((el) => el.inert))
  assert.ok(await p.locator('nav').evaluate((el) => el.inert))
  await p.keyboard.press('Tab')
  assert.ok(await p.evaluate(() => document.activeElement.closest('[role=dialog]') != null))
  await btn(p.locator('.recon'), /停止巡察/).tap()
  await until(async () => !(await h.state(p)).Me.Route?.length, 'cancel all')
  assert.equal((await h.state(p)).Me.Waypoints, undefined)
  await open()
  await start.tap()
  await until(async () => (await h.state(p)).Me.Mission === 'recon', 'repeat in order')
  await p.goto('about:blank')
  await h.stop()
  await h.start('-speed', '120', '-require-code')
  await until(async () => !(await h.state(p)).Me.Route?.length, 'finish while away', 30000)
  const end = await h.state(p)
  assert.equal(end.Me.Mission, '')
  assert.equal(end.Me.Waypoints, undefined)
  assert.equal(end.Me.AP, 6)
  assert.equal(end.Me.Bonus, 0)
  assert.equal(end.Me.Score, 0)
  assert.equal(end.Me.March, null)
  const ids = end.Sites.map((s) => s.ID)
  for (const ID of [before.Spotlight.ID, before.Operation.Site, before.NextSpotlight.ID])
    assert.ok(ids.includes(ID), 'visited ' + ID)
  await p.goto(url)
  await open()
  assert.equal(await rows.count(), 0)
  await p.locator('.recon .signal .row').last().tap()
  await p.getByRole('heading', { name: '野外行动' }).waitFor()
  assert.deepEqual(h.errors, [])
  console.log(
    'PASS: three-stop private reconnaissance, chart picks, 320×180, reorder, cancel, replay through restart, all signals seen offline, no automatic attack',
  )
} finally {
  await h.cleanup()
}
