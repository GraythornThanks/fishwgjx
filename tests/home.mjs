import assert from 'node:assert/strict'
import { sandbox, btn, shot, until, delay } from './harness.mjs'
const h = await sandbox()
try {
  const url = await h.start('-speed', '1')
  const p = await h.newPage(480, 320, { isMobile: true, hasTouch: true })
  await p.goto(url)
  await p.locator('.field[data-ready=true]').waitFor()
  const peer = await h.newPage(320, 180)
  await peer.goto(url)
  await peer.locator('main[data-seat="1"]').waitFor()
  const v = await h.state(p)
  const { X, Y } = v.Me.Home
  const first = v.Me.Buildings.find((b) => b.Kind === 'tower')
  const wall = v.Me.Buildings.find((b) => b.Kind === 'wall')
  const tap = (name) => btn(p, name).tap()
  await tap('建造')
  await tap(/^家园布防方案/)
  await btn(p, '保存到方案 A').waitFor()
  await shot(p, 'save')
  await tap('保存到方案 A')
  await p.getByText(/没有需要移动/).waitFor()
  assert.equal((await h.state(p)).HomePlans[0].Count, v.Me.Buildings.length)
  assert.deepEqual(
    (await h.state(peer)).HomePlans.map((s) => s.Rev),
    [0, 0, 0],
  )
  await h.command(p, { Kind: 'relocate', ID: first.ID, At: { X: X - 9, Y: Y - 7 }, Dir: 1 })
  const vB = await h.command(p, { Kind: 'convert', ID: wall.ID })
  await btn(p, /切换后 · 2 处/).waitFor()
  await tap(/^方案 B/)
  await tap('保存到方案 B')
  await p.getByText(/没有需要移动/).waitFor()
  await tap(/^方案 A/)
  const table = p.locator('.homePlans table')
  await table.waitFor()
  const quotePromise = p.waitForResponse(
    (r) => r.url().endsWith('/api/preview') && r.request().postDataJSON().Lane === 3,
  )
  await tap('主力军')
  const q = await (await quotePromise).json()
  assert.ok(q.OK && q.Home.Proposed && q.Home.Current && q.Count === 2)
  assert.ok(q.Home.Proposed.Salvos > q.Home.Current.Salvos)
  await table.waitFor()
  const rows = table.locator('tbody tr')
  for (const [i, s] of [q.Home.Current, q.Home.Proposed].entries()) {
    const values = await rows.nth(i).locator('td').allTextContents()
    assert.deepEqual(values, [s.Won ? '守住' : '失守', s.Salvos + ' 次', s.Damaged + ' 台'])
  }
  const render = async () => p.locator('.homePlans canvas').evaluate((c) => c.toDataURL())
  const painted = await render()
  await tap('当前布局')
  await until(async () => painted !== (await render()), 'display current map')
  await tap(/切换后 · 2 处/)
  await until(async () => painted === (await render()), 'display proposed map')
  assert.equal((await h.state(p)).Me.Seq, vB.Me.Seq + 1)
  for (const [width, height] of [
    [480, 320],
    [320, 180],
    [276, 180],
    [360, 640],
    [1280, 720],
  ]) {
    await p.setViewportSize({ width, height })
    await delay(180)
    await table.scrollIntoViewIfNeeded()
    assert.ok(
      await p.locator('.content').evaluate((el) => el.scrollWidth <= el.clientWidth + 1),
      'horizontal overflow ' + width,
    )
    await shot(p, 'compare-' + width)
  }
  await p.setViewportSize({ width: 480, height: 320 })
  await tap('切换到方案 A · 免费')
  await until(async () => (await h.state(p)).HomePlans[2].Rev === 1, 'kept undo')
  const vA = await h.state(p)
  assert.deepEqual(vA.Me.Buildings, v.Me.Buildings)
  assert.equal(vA.Me.Metal, v.Me.Metal)
  assert.equal(vA.Frontier.Siege, null)
  await tap(/^切换前\s*\d+ 座/)
  await tap('恢复切换前布局 · 免费')
  await until(async () => (await h.state(p)).HomePlans[2].Rev === 2, 'reversed changes')
  assert.deepEqual((await h.state(p)).Me.Buildings, vB.Me.Buildings)
  await tap('覆盖保存')
  await tap('取消')
  assert.equal((await h.state(p)).HomePlans[0].Rev, 1)
  await h.command(p, { Kind: 'build', Item: 'radar', At: { X: first.X, Y: first.Y } })
  await btn(p, /定位冲突/).waitFor()
  assert.ok(await btn(p, '切换到方案 A · 免费').isDisabled())
  await shot(p, 'conflict')
  await tap('覆盖保存')
  await tap('确认覆盖')
  await until(async () => (await h.state(p)).HomePlans[0].Rev === 2, 'overwrite confirmed')
  assert.equal((await h.state(peer)).HomePlans[0].Rev, 0)
  await tap(/^基地防御/)
  await btn(p, '发起防御挑战').waitFor()
  await tap(/^家园布防方案/)
  await p.getByText(/没有需要移动/).waitFor()
  assert.deepEqual(h.errors, [])
  console.log(
    'PASS: two private home layouts, touch comparison to challenge forecast, free atomic switch, undo, blocked destination and confirmed overwrite',
  )
} finally {
  await h.cleanup()
}
