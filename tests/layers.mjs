import assert from 'node:assert/strict'
import { sandbox, btn, until, shot } from './harness.mjs'

const h = await sandbox()
try {
  const url = await h.start('-speed', '1')
  const clients = []
  for (let i = 0; i < 4; i++) {
    const p = await h.newPage(480, 320, { hasTouch: true, isMobile: true })
    await p.goto(url)
    await p.locator('.field[data-ready=true]').waitFor()
    clients.push(p)
  }
  const p = clients[0]
  const before = await h.state(p)
  let orders = 0
  p.on('request', (r) => {
    if (r.url().endsWith('/api/command')) orders++
  })
  const mode = (id) => p.locator('.field[data-layer="' + id + '"]')
  const at = (dx, dy) => p.touchscreen.tap(240 + 22 * dx, 158 + 22 * dy)
  const note = async (re) => assert.match(await p.locator('.layerHint').innerText(), re)
  await btn(p, '更多').tap()
  await btn(p, '地图图层').tap()
  await mode('land').waitFor()
  await at(0, -1)
  await btn(p, '查看建筑').tap()
  await btn(p, '科研').waitFor()
  await btn(p, '关闭').tap()
  await p.keyboard.press('l')
  await at(0, 1)
  assert.ok(await btn(p, '不可建造').isDisabled())
  await at(-5, 1)
  await btn(p, '建采矿站').tap()
  await btn(p, '确认建造').waitFor()
  await btn(p, '取消').tap()
  await p.keyboard.press('l')
  await at(-3, -3)
  await note(/14, 14.*己方领地/)
  await shot(p, 'layers-land')
  await btn(p, '火力').tap()
  await note(/不在己方炮塔射程/)
  await at(0, 2)
  await note(/2 座己方炮塔/)
  await shot(p, 'layers-fire')
  await at(4, 2)
  await note(/1 座己方炮塔/)
  await btn(p, '视野').tap()
  await note(/2 个侦察源/)
  await at(9, 2)
  await note(/1 个侦察源/)
  await at(-3, -3)
  await p.keyboard.press('w')
  await btn(p, '速览').tap()
  await p.locator('main.compact').waitFor()
  await btn(p, '地图').tap()
  await mode('sight').waitFor()
  await note(/14, 14.*实时视野/)
  for (const [width, height] of [
    [320, 280],
    [360, 640],
    [1280, 720],
    [480, 320],
  ]) {
    await p.setViewportSize({ width, height })
    await p.evaluate(() => new Promise((r) => requestAnimationFrame(() => requestAnimationFrame(r))))
    const tools = p.locator('.layerTools button')
    for (const b of await tools.all()) {
      const box = await b.boundingBox()
      assert.ok(
        box &&
          box.width >= 44 &&
          box.height >= 44 &&
          box.x >= 0 &&
          box.x + box.width <= width + 1 &&
          box.y + box.height <= height + 1,
        JSON.stringify(box),
      )
    }
    await shot(p, 'layers-' + width)
  }
  await btn(p, '在此建造').tap()
  await p.getByText(/预选位置 14, 14/).waitFor()
  await btn(p, /炮塔/).tap()
  await mode('fire').waitFor()
  await p.getByText(/朝南.*14, 14/).waitFor()
  await shot(p, 'layers-tower')
  assert.equal(orders, 0)
  assert.equal((await h.state(p)).Me.Seq, before.Me.Seq)
  await btn(p, '确认建造').tap()
  await until(
    async () => (await h.state(p)).Me.Buildings.some((b) => b.Kind === 'tower' && b.X === 14 && b.Y === 14),
    'only confirm spends',
  )
  const after = await h.state(p)
  assert.equal(after.Me.Metal, before.Me.Metal - 60)
  assert.deepEqual(after.Me.Mech, before.Me.Mech)
  await p.locator('nav .narrow').waitFor({ state: 'visible' })
  await p.keyboard.press('l')
  await mode('sight').waitFor()
  await btn(p, '火力').tap()
  await at(0, 0)
  await note(/14, 14.*1 座己方炮塔/)
  await p.keyboard.press('Escape')
  assert.equal(await p.locator('.layerHint').count(), 0)
  await p.setViewportSize({ width: 1280, height: 720 })
  await btn(p, '地图图层').tap()
  await btn(p, '视野').tap()
  for (let i = 1; i < 4; i++) {
    const peer = clients[i]
    const v = await h.state(peer)
    await h.command(peer, { Kind: 'build', Item: 'radar', At: { X: v.Me.Home.X - 3, Y: v.Me.Home.Y - 3 } })
    assert.equal((await h.state(peer)).Sight.length, 3)
  }
  assert.deepEqual((await h.state(p)).Sight, before.Sight)
  await btn(p, '缩小').tap()
  await btn(p, '缩小').tap()
  await shot(p, 'layers-sight')
  await p.touchscreen.tap(1194, 400)
  await note(/尚未探索/)
  assert.ok(await btn(p, '未探索').isDisabled())
  await btn(p, '退出').tap()
  await btn(p, '建造').tap()
  await p.locator('[role=dialog]').getByRole('button', { name: '地图图层' }).tap()
  await mode('sight').waitFor()
  assert.equal(orders, 1)
  assert.deepEqual(h.errors, [])
  console.log(
    'PASS: four private coverage views, range intersections, tiny touch targets, zoom, glance, one explicit build',
  )
} finally {
  await h.cleanup()
}
