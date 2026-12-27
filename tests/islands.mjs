import assert from 'node:assert/strict'
import { sandbox, btn, shot, until, delay } from './harness.mjs'
async function boot(kind, width = 480, height = 320) {
  const h = await sandbox()
  try {
    h.seed(kind)
    const url = await h.start('-speed', '90')
    const p = await h.newPage(width, height, { hasTouch: true, isMobile: true })
    await h.login(p)
    const field = p.locator('.field[data-ready=true]')
    await field.waitFor()
    await p.locator('.autoTop').waitFor()
    return { h, p, url, field }
  } catch (e) {
    await h.cleanup()
    throw e
  }
}
async function explore(p) {
  const more = btn(p, '更多')
  if (p.viewportSize().width <= 480) await more.tap()
  await btn(p, '探索').tap()
}
async function atlas(p) {
  await explore(p)
  await btn(p, /外岛航线/).tap()
}
async function discovery() {
  const { h, p, field } = await boot('discovery')
  try {
    assert.equal((await h.state(p)).Level, 3)
    await atlas(p)
    await btn(p, /雾海岛/).tap()
    await p.getByText(/暂不开放占领/).waitFor()
    assert.ok(await btn(p, '派机甲登岛').evaluate((b) => b.getBoundingClientRect().bottom <= innerHeight))
    await shot(p, 'islands-early')
    await btn(p, '派机甲登岛').tap()
    await until(async () => (await h.state(p)).Area === 1, 'personal landing')
    const v = await h.state(p)
    assert.equal(v.Islands[0].Visited, true)
    assert.deepEqual(v.Me.Mech, v.Islands[0].Landing)
    await until(
      async () => (await field.getAttribute('data-center')) === v.Me.Mech.X + '.00,' + v.Me.Mech.Y + '.00',
      'camera landed',
    )
    await delay(240)
    await shot(p, 'islands-mist')
    await explore(p)
    await btn(p, /^雷达阵列/)
      .first()
      .tap()
    const claim = btn(p, /探索期.*后可争夺/)
    await claim.waitFor()
    assert.equal(await claim.isDisabled(), true)
    await shot(p, 'islands-grace')
    await btn(p, '关闭').tap()
    await explore(p)
    await btn(p, '机甲回家').tap()
    await until(async () => (await h.state(p)).Area === 0, 'return via beacon')
    assert.deepEqual(h.errors, [])
    console.log(
      'PASS: fresh island, landing route, fog, map follow, claims locked for one day and return to mainland',
    )
  } catch (e) {
    await shot(p, 'failure-early')
    throw e
  } finally {
    await h.cleanup()
  }
}
async function islands() {
  const { h, p, field } = await boot('islands', 1200, 760)
  try {
    const v = await h.state(p)
    assert.equal(v.Level, 8)
    assert.equal(v.Islands[1].Owned, 1)
    assert.equal(v.Islands[4].Owned, 1)
    await atlas(p)
    await btn(p, /折光岛/).tap()
    await btn(p, '立即折跃').waitFor()
    await shot(p, 'islands-chart')
    await btn(p, '立即折跃').tap()
    await until(async () => (await h.state(p)).Area === 2, 'fast gate')
    await until(
      async () => (await field.getAttribute('data-center')).startsWith(v.Islands[1].Landing.X + '.00,'),
      'warp camera',
    )
    await delay(240)
    await shot(p, 'islands-fold')
    await explore(p)
    assert.equal(await btn(p, /快速返航/).isDisabled(), true)
    await btn(p, /卫星扫描/).tap()
    assert.equal(await btn(p, '确认扫描').isDisabled(), true)
    await p.touchscreen.tap(840, 470)
    await delay(110)
    await shot(p, 'islands-scan')
    await btn(p, '确认扫描').tap()
    await until(async () => (await h.state(p)).Me.ScanAt > 0, 'satellite scan')
    const survey = await h.state(p)
    assert.equal(survey.Me.ScanUntil > survey.War, true)
    assert.deepEqual(survey.Me.Mech, v.Islands[1].Landing)
    await btn(p, '确认扫描').waitFor({ state: 'detached' })
    await p.setViewportSize({ width: 320, height: 280 })
    await atlas(p)
    await shot(p, 'islands-compact')
    assert.equal(await btn(p, /卫星扫描/).isDisabled(), true)
    await btn(p, /环星岛/).tap()
    await btn(p, '前往登陆点').tap()
    await until(async () => (await h.state(p)).Area === 5, 'island change')
    await until(
      async () => (await field.getAttribute('data-center')).startsWith(v.Islands[4].Landing.X + '.00,'),
      'arrived at last island',
    )
    await delay(165)
    await shot(p, 'islands-stars')
    await explore(p)
    await btn(p, /^卫星站/)
      .first()
      .tap()
    await p.getByText(/环星岛 · 每 6 小时可扫描/).waitFor()
    await btn(p, '关闭').tap()
    await p.reload()
    await field.waitFor()
    await btn(p, '更多').tap()
    await btn(p, '探索').tap()
    await btn(p, '定位机甲').tap()
    await until(
      async () => (await field.getAttribute('data-center')).startsWith(v.Islands[4].Landing.X + '.00,'),
      'restored location',
    )
    assert.deepEqual(h.errors, [])
    console.log(
      'PASS: six charts, captured gate and satellite, cooldown, precision scan, inter-island travel, refresh',
    )
  } catch (e) {
    await shot(p, 'failure-islands')
    throw e
  } finally {
    await h.cleanup()
  }
}
if (process.env.ISLAND_TEST !== 'late') await discovery()
if (process.env.ISLAND_TEST !== 'early') await islands()
