import assert from 'node:assert/strict'
import { sandbox, btn, until, shot } from './harness.mjs'

const h = await sandbox()
try {
  h.seed('fronts')
  await h.start('-speed', '10')
  const p = await h.newPage(480, 320, { hasTouch: true })
  await h.login(p, 4)
  await btn(p, /3 路来袭/).tap()
  const selector = p.getByRole('group', { name: '切换受袭阵地' })
  const combat = p.getByRole('group', { name: '统一驻防战术' })
  const colors = ['青岚', '赤霞', '紫鸢']
  for (const color of colors) {
    await selector.getByRole('button', { name: new RegExp(color) }).tap()
    await p.getByText(new RegExp(color + '来袭')).waitFor()
  }
  await combat.getByRole('button', { name: '掩护' }).tap()
  await until(async () => (await h.state(p)).Me.DefenseOrder === 2, 'simultaneous orders')
  await shot(p, 'fronts-alert')
  const pages = await Promise.all(
    [1, 2, 3].map(async (id) => {
      const other = await h.newPage(320, 180)
      await h.login(other, id)
      return other
    }),
  )
  for (const page of pages) {
    const v = await h.state(page)
    assert.equal(v.Peers.filter((o) => o.Incoming).length, 0)
    assert.ok(!v.Me.March.LaunchOrder)
  }
  await p.setViewportSize({ width: 320, height: 280 })
  assert.equal(await p.locator('.content').evaluate((el) => el.scrollWidth > el.clientWidth), false)
  await until(async () => (await h.state(p)).Fights.filter(Boolean).length === 3, 'three fronts', 22000)
  const v = await h.state(p)
  const fights = v.Fights.filter(Boolean)
  assert.equal(
    v.Me.Guarding.reduce((a, b) => a + b),
    12,
  )
  for (const fight of fights) {
    assert.equal(fight.Units.filter((u) => u.Owner === 3).length, 4)
    assert.equal(fight.Orders[1], 2)
  }
  await selector.getByText('驻军 4 台').first().waitFor()
  assert.equal(await selector.getByText('驻军 4 台').count(), 3)
  await shot(p, 'fronts-engaged')
  await combat.getByRole('button', { name: '集火' }).tap()
  await until(
    async () => (await h.state(p)).Fights.filter((f) => f?.Orders[1] === 1).length === 3,
    'all orders changed',
  )
  await until(async () => (await h.state(p)).Me.Totals.Lost === 1, 'exactly one loss')
  const resolved = await h.state(p)
  assert.ok(resolved.Me.LastRaid > resolved.War)
  assert.equal(
    resolved.Me.Guarding.reduce((a, b) => a + b),
    0,
  )
  const remaining = await Promise.all(pages.map(async (page) => (await h.state(page)).Me))
  assert.deepEqual(remaining.map((player) => player.AP).sort(), [5, 6, 6])
  assert.equal(remaining.filter((player) => player.March).length, 0)
  await p.locator('.multiFront').waitFor({ state: 'detached' })
  assert.deepEqual(h.errors, [])
  console.log(
    'PASS: four private clients, simultaneous alerts, 320×280 shared tactics across three battles, loss cap and AP refunds',
  )
} finally {
  await h.cleanup()
}
