import assert from 'node:assert/strict'
import { sandbox, btn, until, shot } from './harness.mjs'

const h = await sandbox()
try {
  const url = await h.start('-speed', '60')
  const p = await h.newPage(640, 360)
  await h.register(p)
  await p.locator('.field[data-ready=true]').waitFor()
  const start = await h.state(p)
  assert.equal(start.Peers.filter((o) => o.Home).length, 1)
  await btn(p, '更多').click()
  await btn(p, '探索').click()
  await shot(p, 'pilot-survey')
  await btn(p, /勘探未知区域/).click()
  await until(async () => (await h.state(p)).Me.Seen !== start.Me.Seen, 'mapped first frontier')
  await until(async () => !(await h.state(p)).Me.Route?.length, 'stopped without searching again')
  await btn(p, '更多').click()
  await btn(p, '四方势力').click()
  await btn(p, /紫鸢.*未定位/).click()
  await btn(p, /停止侦察/).waitFor()
  await shot(p, 'pilot-scout')
  await p.goto('about:blank')
  await until(
    async () => {
      const v = await h.state(p)
      return !v.Me.Route?.length && v.Peers[2].Home && v.Peers[2].Buildings?.length
    },
    'locate hidden command center while away',
    22000,
  )
  await p.goto(url)
  await p.locator('.field[data-ready=true]').waitFor()
  await btn(p, '更多').click()
  await btn(p, '探索').click()
  await btn(p, '定位机甲').click()
  await shot(p, 'pilot-contact')
  await btn(p, '更多').click()
  await btn(p, '探索').click()
  await btn(p, '机甲回家').click()
  await until(
    async () => {
      const v = await h.state(p)
      return !v.Me.Route?.length && v.Me.Mech.X === start.Me.Mech.X && v.Me.Mech.Y === start.Me.Mech.Y
    },
    'return from reconnaissance',
    22000,
  )
  const v = await h.state(p)
  assert.ok(v.Peers[2].Home)
  assert.equal(v.Peers[2].Buildings, null)
  assert.equal(v.Me.AP, 6)
  assert.equal(v.Me.Totals.Victories, 0)
  assert.deepEqual(h.errors, [])
  console.log(
    'PASS: one-shot survey, hidden homes, offline signal search, fog detour, static and live intelligence',
  )
} finally {
  await h.cleanup()
}
