import assert from 'node:assert/strict'
import { sandbox, btn, until, shot, delay } from './harness.mjs'
const h = await sandbox()
try {
  const url = await h.start('-speed', '120')
  const players = []
  for (let i = 0; i < 4; i++) {
    const p = await h.newPage(i === 3 ? 480 : 900, i === 3 ? 340 : 560)
    await p.goto(url)
    await p.locator('main[data-seat="' + i + '"]').waitFor()
    if (i >= 2) {
      for (let lane = 0; lane < 2; lane++) await h.command(p, { Kind: 'auto', Lane: lane, Enable: false })
    }
    players.push(p)
  }
  const [invader, other, owner, helper] = players
  for (const player of [invader, other]) {
    for (const index of [0, 1, 2, 3, 4, 5]) {
      await h.command(player, { Kind: 'enqueue', Lane: Math.floor(index / 3), Index: index })
    }
  }
  const v = await h.state(owner)
  const site = v.Sites.find((s) => s.Kind === 'relay')
  const aidTroops = (await h.state(helper)).Population
  await h.command(owner, { Kind: 'dispatch', ID: site.ID, Force: v.Me.Troops })
  await h.command(invader, { Kind: 'explore', At: { X: site.X, Y: site.Y } })
  await until(
    async () => (await h.state(invader)).Sites.find((s) => s.ID === site.ID)?.Owner === 2,
    'discovered occupied land',
  )
  await until(async () => (await h.state(helper)).PactAt > 0, 'weaker pair observation', 15000)
  const observed = await h.state(helper)
  assert.equal(observed.Ally, -1)
  // Exercise a full day at the host's production speed limit. Keep the
  // browsers in overview so the test does not animate four canvases for 12 min.
  for (const page of players) await btn(page, '速览').click()
  await delay(Math.max(0, (observed.PactAt - observed.Time) / observed.Speed - 2) * 1000)
  await until(async () => (await h.state(helper)).Ally === 2, 'weaker pair in pact')
  for (const page of [owner, helper]) await btn(page, '地图').click()
  await h.command(invader, { Kind: 'dispatch', ID: site.ID, Force: v.Me.Troops, Confirm: true })
  await btn(helper, /盟友求援/).click()
  await btn(helper, /派出 4 台援军/).click()
  await helper.getByText(/援军还有|援军已抵达/).waitFor()
  assert.equal((await h.state(invader)).Me.March.Support, null)
  assert.equal((await h.state(other)).Alerts, null)
  const current = await h.state(helper)
  assert.equal(current.Population, aidTroops)
  assert.equal(current.Me.AP, 5)
  assert.equal(
    current.Alerts[0].Plan.Force.reduce((a, b) => a + b),
    4,
  )
  await shot(helper, 'pact-travel')
  await owner.locator('.alerts .danger').click()
  await owner.getByText(/金穗派出 4 台援军/).waitFor()
  await shot(owner, 'pact-defense')
  await until(async () => (await h.state(helper)).Me.Totals.Assists === 1, 'aid outcome')
  await helper.getByText(/增援胜利|增援失利/).waitFor()
  assert.equal((await h.state(helper)).Population, aidTroops)
  assert.equal((await h.state(helper)).Alerts, null)
  await btn(helper, '关闭').click()
  await btn(helper, '更多').click()
  await btn(helper, '四方势力').click()
  await btn(helper, /退出盟约/).click()
  await btn(helper, '保留盟约').click()
  assert.equal((await h.state(helper)).Ally, 2)
  await btn(helper, /退出盟约/).click()
  await btn(helper, '确认退出').click()
  await until(async () => (await h.state(owner)).Ally === -1, 'exit pact')
  assert.deepEqual(h.errors, [])
  console.log(
    'PASS: four seats, adaptive alliance, private ETA, actual reinforcement, review and exit protection',
  )
} finally {
  await h.cleanup()
}
