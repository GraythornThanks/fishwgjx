import assert from 'node:assert/strict'
import { sandbox, btn, until, delay, shot } from './harness.mjs'

const h = await sandbox()
try {
  const url = await h.start('-speed', '30')
  const p = await h.newPage(480, 320, { hasTouch: true })
  await h.register(p)
  await p.locator('.field[data-ready=true]').waitFor()
  const peer = await h.newPage(320, 180)
  await h.register(peer)
  await peer.locator('main.compact').waitFor()
  let loads = 0,
    commands = 0
  p.on('request', (r) => {
    if (r.url().includes('api/replay?')) loads++
    if (r.url().endsWith('api/command')) commands++
  })
  const v = await h.state(p)
  await h.command(p, { Kind: 'dispatch', ID: 2, Force: v.Me.Troops, Tactic: 2 })
  await until(async () => !!(await h.state(p)).Me.Battles?.length, 'complete the expedition', 23000)
  const record = (await h.state(p)).Me.Battles[0]
  const last = record.Rounds.length - 1
  assert.ok(record.ReplayID && last >= 3)
  assert.equal((await peer.request.get(url + 'api/replay?seat=2&id=' + record.ReplayID)).status(), 404)
  assert.equal((await peer.request.get(url + 'api/replay?seat=1&id=' + record.ReplayID)).status(), 401)
  const open = async () => {
    await btn(p, '更多').tap()
    await btn(p, '战报').tap()
    await btn(p, /前线指挥与战斗回顾/).tap()
    await p.locator('summary').first().tap()
  }
  await open()
  assert.equal(loads, 0)
  const playbtn = btn(p, /查看战斗回放/)
  await playbtn.tap()
  const scene = p.locator('.replayScene')
  const frame = (i) => p.locator('.replayScene[data-round="' + i + '"]')
  await frame(1).waitFor()
  await btn(p, '暂停').tap()
  assert.equal(loads, 1)
  await btn(p, '上一轮').tap()
  await frame(0).waitFor()
  await delay(1300)
  assert.ok(await frame(0).isVisible())
  await btn(p, '下一轮').tap()
  await frame(1).waitFor()
  for (const [width, height] of [
    [480, 320],
    [320, 180],
    [320, 280],
    [360, 640],
    [1024, 720],
  ]) {
    await p.setViewportSize({ width, height })
    await delay(160)
    const b = await scene.getByRole('group', { name: '回放操作' }).boundingBox()
    assert.ok(
      b.y >= 0 && b.y + b.height <= height + 1 && b.x >= 0 && b.x + b.width <= width + 1,
      JSON.stringify({ width, height, b }),
    )
    assert.ok(await p.locator('.content').evaluate((el) => el.scrollWidth <= el.clientWidth + 1))
    await shot(p, 'replay-' + width + '-' + height)
  }
  for (let j = 1; j <= last; j++) {
    if (j > 1) await btn(p, '下一轮').tap()
    await frame(j).waitFor()
    const summary = await scene.locator('.readout span').allTextContents()
    for (const side of [0, 1])
      assert.ok(summary[side].includes(record.Rounds[j].Alive[side] + ' · 耐久 ' + record.Rounds[j].HP[side]))
    const dmg = await scene.locator('.orders em').allTextContents()
    assert.deepEqual(
      dmg,
      record.Rounds[j].Damage.map((n) => '伤害 ' + n),
    )
  }
  assert.equal(await btn(p, '下一轮').isDisabled(), true)
  await btn(p, '重播').tap()
  await frame(0).waitFor()
  await btn(p, '暂停').tap()
  await p.getByLabel('回放进度').press('End')
  await frame(last).waitFor()
  await scene.locator('summary').tap()
  const count = await scene.locator('.strike').count()
  assert.ok(count > 0)
  await scene.locator('.strike').first().click()
  await scene.locator('.focused').waitFor()
  assert.equal(await scene.locator('.focused line').count(), 1)
  assert.equal(await scene.locator('.volley').count(), 0)
  assert.ok(
    await scene
      .locator('.unit')
      .evaluateAll((els) => els.every((el) => getComputedStyle(el).transitionDuration === '0s')),
  )
  await shot(p, 'replay-detail')
  await btn(p, '显示本轮全部射线').click()
  assert.equal(await scene.locator('.volley line').count(), count)
  await btn(p, '返回记录').tap()
  assert.ok(await playbtn.isVisible())
  await btn(p, '关闭').tap()
  assert.equal(commands, 0)
  await h.stop()
  await h.start('-speed', '30')
  await p.setViewportSize({ width: 320, height: 180 })
  await p.emulateMedia({ reducedMotion: 'reduce' })
  await p.reload()
  await p.locator('main.compact').waitFor()
  await open()
  await playbtn.tap()
  await frame(0).waitFor()
  assert.ok(await btn(p, '播放').isVisible())
  assert.equal(loads, 2)
  assert.deepEqual((await h.state(p)).Me.Battles[0], record)
  assert.equal(commands, 0)
  assert.deepEqual(h.errors, [])
  console.log(
    'PASS: private on-demand replay, round HP & damage, pause, scrub, small windows, restart and reduced motion',
  )
} finally {
  await h.cleanup()
}
