import assert from 'node:assert/strict'
import { sandbox, btn, until, delay, shot } from './harness.mjs'

const h = await sandbox()
try {
  const url = await h.start('-speed', '45')
  const players = []
  for (const [width, height] of [
    [480, 320],
    [320, 180],
    [360, 640],
  ]) {
    const p = await h.newPage(width, height, { hasTouch: true })
    await p.goto(url)
    await p.locator('main[data-seat="' + players.length + '"]').waitFor()
    players.push(p)
  }
  const [a, b, c] = players
  const fits = async (p) =>
    assert.ok(await p.locator('.content').evaluate((el) => el.scrollWidth <= el.clientWidth + 1))
  const open = async (p) => {
    await btn(p, '更多').tap()
    await btn(p, '四方势力').tap()
    await btn(p, /野外约战/).tap()
    await p.locator('.duel').waitFor()
  }
  await Promise.all(
    players.map(async (p) => {
      await open(p)
      await btn(p, /前往信标会合/).tap()
    }),
  )
  const v = await h.state(a)
  await until(
    async () => (await h.state(a)).Peers.filter((o) => o.CanInvite).length === 2,
    'three neutral pilots meet',
    18000,
  )
  for (const p of players) {
    const s = await h.state(p)
    assert.equal(s.Duel, null)
    assert.equal(s.Me.Battles?.length || 0, 0)
  }
  await btn(a, new RegExp(v.Peers[1].Name + '.*选编队')).waitFor()
  await shot(a, 'meeting')
  await btn(b, '关闭').tap()
  await btn(a, new RegExp(v.Peers[1].Name + '.*选编队')).tap()
  await btn(a, '集火').tap()
  await btn(a, '减少侦察车').tap()
  await btn(a, '增加无人机').tap()
  await fits(a)
  await shot(a, 'squad')
  await btn(a, '发出约战邀请').tap()
  await btn(a, '撤回邀请').waitFor()
  const invite = await h.state(b)
  assert.equal(invite.Duel.Size, 4)
  assert.equal(invite.Duel.Force, undefined)
  assert.equal(invite.Duel.Tactic, undefined)
  assert.equal((await h.state(c)).Duel, null)
  await shot(a, 'waiting')
  await btn(b, /收到约战邀请/).waitFor()
  await shot(b, 'notification')
  await btn(b, /收到约战邀请/).tap()
  await btn(b, '婉拒').waitFor()
  await shot(b, 'invited')
  await btn(b, '清空').tap()
  assert.equal(await btn(b, '确认应战').isDisabled(), true)
  await btn(b, '配齐').tap()
  await btn(b, '掩护').tap()
  await fits(b)
  await btn(b, '确认应战').tap()
  await a.locator('.encounter').waitFor()
  await b.locator('.encounter').waitFor()
  const start = await h.state(a)
  assert.deepEqual(start.Duel.Fight.Summary[0].Tactic, [1, 2])
  assert.equal(start.Duel.Fight.Trace, undefined)
  assert.equal(
    start.Me.Guarding.reduce((n, x) => n + x, 0),
    4,
  )
  assert.equal((await h.state(c)).Duel, null)
  await btn(b, '均衡').tap()
  await until(async () => (await h.state(a)).Duel?.Fight?.Orders[1] === 0, 'guest adjusts orders')
  await fits(b)
  await shot(b, 'live-small')
  await shot(a, 'live')
  await b.context().close()
  await btn(a, /上次约战/).waitFor({ timeout: 17000 })
  const resultBox = await btn(a, /上次约战/).boundingBox()
  assert.ok(
    resultBox.y >= 0 && resultBox.y + resultBox.height <= 320,
    'the result must be visible without scrolling',
  )
  const end = await h.state(a)
  assert.equal(end.Duel, null)
  assert.equal(end.Me.Battles[0].Kind, 'duel')
  assert.equal(end.Me.AP, v.Me.AP)
  assert.equal(end.Population, v.Population)
  assert.equal(end.Me.Score, 0)
  assert.equal((await h.state(c)).Me.Battles?.length || 0, 0)
  await shot(a, 'result')
  await btn(a, /上次约战/).tap()
  await a.locator('.replayScene').waitFor()
  await btn(a, '返回记录').tap()
  await a.locator('.recordCard[open]').waitFor()
  assert.match(await a.locator('.recordCard[open]').innerText(), /约战(平局|胜利|失利)/)
  await delay(100)
  assert.deepEqual(h.errors, [])
  console.log(
    'PASS: three neutral pilots, private consent, equal-size squads, 320×180 tactics, offline resolution and replay',
  )
} finally {
  await h.cleanup()
}
