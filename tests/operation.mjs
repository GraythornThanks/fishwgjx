import assert from 'node:assert/strict'
import { sandbox, btn, shot, until } from './harness.mjs'
const h = await sandbox()
let visible
try {
  const url = await h.start('-speed', '42')
  const a = await h.newPage(480, 320, { isMobile: true, hasTouch: true })
  const b = await h.newPage(1120, 700)
  const open = async (p) => {
    visible = p
    if (p === a) await btn(p, '更多').click()
    await btn(p, '探索').click()
    await btn(p, /^联合行动/).click()
    await p.locator('.operation').waitFor()
    assert.ok(await p.locator('.content').evaluate((el) => el.scrollWidth <= el.clientWidth))
  }
  for (const p of [a, b]) {
    await h.register(p)
    await p.locator('.field[data-ready=true]').waitFor()
    await p.locator('main[data-seat="' + (p === a ? 0 : 1) + '"]').waitFor()
    await open(p)
    if (p === a) {
      const scout = await btn(a, '派机甲侦察中央信标').boundingBox()
      assert.ok(scout && scout.y >= 0 && scout.y + scout.height <= 320, 'first operation fits above fold')
    }
    await shot(p, p === a ? 'operation-small' : 'operation-large')
    await btn(p, '派机甲侦察中央信标').click()
  }
  for (const p of [a, b]) {
    await until(
      async () => {
        const v = await h.state(p)
        return v.Me.Mech.X === v.Operation.At.X && v.Me.Mech.Y === v.Operation.At.Y
      },
      'beacon discovered',
      25000,
    )
  }
  for (const p of [a, b]) {
    await open(p)
    await btn(p, '编队突袭母舰').click()
    await p.getByText(/预计失利/).waitFor()
    await btn(p, /机甲协同参战/).click()
    await p.getByText(/预计取胜/).waitFor()
    if (p === b) await shot(p, 'engine-plan')
    await btn(p, /派出部队/).click()
    await btn(p, /部队行军中/).click()
    await p.locator('.encounter').waitFor({ timeout: 18000 })
    if (p === a) {
      const tactic = await btn(a, '掩护').boundingBox()
      assert.ok(tactic && tactic.y >= 0 && tactic.y + tactic.height <= 320, 'all live tactics fit above fold')
    }
    await shot(p, p === a ? 'engine-fight-small' : 'engine-fight-large')
    await until(async () => (await h.state(p)).Operation.Cleared[p === a ? 0 : 1], 'sector victory')
    if (p === a) {
      assert.equal((await h.state(b)).Operation.Count, 1)
      assert.equal((await h.state(a)).Me.Totals.JointWins, 0)
      await p.goto('about:blank')
    }
  }
  const state = await h.state(b)
  assert.equal(state.Operation.Count, 2)
  assert.ok(state.Operation.QuietUntil > state.War)
  assert.equal(state.Me.Totals.JointWins, 1)
  assert.equal(state.Me.Totals.Captured, 0)
  assert.equal(state.Me.Totals.Loot, 0)
  await btn(b, '关闭').click()
  await open(b)
  await b.getByText(/全员免受新突袭/).waitFor()
  await shot(b, 'operation-done')
  await a.goto(url)
  visible = a
  await a.locator('.bulletin').click()
  await a.getByText(/联合行动成功/).waitFor()
  await shot(a, 'operation-away')
  await btn(a, '关闭').click()
  await open(a)
  await a.getByText(/本轮合作记录/).waitFor()
  assert.equal(await btn(a, '编队突袭母舰').count(), 0)
  assert.deepEqual(h.errors, [])
  console.log(
    'PASS: two independent engines, pilot forecast, offline partner, operation reward, no repeat or loot',
  )
} catch (err) {
  if (visible) {
    await shot(visible, 'operation-error')
    console.log((await visible.locator('body').innerText()).slice(-500))
  }
  throw err
} finally {
  await h.cleanup()
}
