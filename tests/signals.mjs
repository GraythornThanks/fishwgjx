import assert from 'node:assert/strict'
import { sandbox, btn, until, delay, shot } from './harness.mjs'
const h = await sandbox()
try {
  const url = await h.start('-speed', '30')
  const players = []
  for (const [width, height] of [
    [480, 320],
    [320, 180],
    [360, 640],
    [320, 280],
  ]) {
    const page = await h.newPage(width, height, { hasTouch: true, isMobile: true })
    await h.register(page)
    await page.locator('main[data-seat="' + players.length + '"]').waitFor()
    players.push(page)
  }
  const [a, first, c, d] = players
  const initial = await h.state(first)
  const context = first.context()
  await first.close()
  await until(async () => !(await h.state(a)).Peers[1].Online, 'recipient offline')
  const open = async (p) => {
    await btn(p, '更多').tap()
    await btn(p, '四方势力').tap()
    await btn(p, /^协作标记/).tap()
    await p.locator('.signals').waitFor()
  }
  const articles = (p) => p.locator('.signals article')
  const fits = async (p) =>
    assert.ok(await p.locator('.content').evaluate((el) => el.scrollWidth <= el.clientWidth + 1))
  const recipient = (p) => p.getByLabel('标记接收人')
  await open(a)
  await btn(a, '战区图选点').tap()
  await a.locator('.pins button').filter({ hasText: '远望哨塔' }).first().tap()
  await btn(a, '标记').tap()
  await btn(a, '协助侦察').tap()
  assert.ok(await btn(a, '确认发送标记').isDisabled())
  await recipient(a).selectOption('1')
  await fits(a)
  await shot(a, 'compose')
  await btn(a, '确认发送标记').tap()
  await btn(a, '撤回标记').waitFor()
  const note = (await h.state(a)).Signals[0]
  assert.equal(note.To, 1)
  assert.equal(note.Kind, 'scout')
  for (const p of [c, d]) assert.equal((await h.state(p)).Signals, null)
  const b = await context.newPage()
  b.setDefaultTimeout(6200)
  b.on('pageerror', (e) => h.errors.push(e.message))
  await b.goto(url)
  await b.locator('main[data-seat="1"]').waitFor()
  await btn(b, '更多').tap()
  await btn(b.locator('aside'), /^今日安排/).tap()
  await btn(b.locator('aside'), /1 条协作标记/).tap()
  await btn(b, '回复收到').waitFor()
  await fits(b)
  await shot(b, 'asleep')
  assert.match(await articles(b).innerText(), /未探索/)
  await btn(b, '回复收到').tap()
  await a.getByText(/已回应 · /).waitFor()
  const viewed = await h.state(b)
  assert.equal(viewed.Me.Seen, initial.Me.Seen)
  assert.equal(viewed.Me.Route, null)
  assert.equal(viewed.Me.March, null)
  assert.equal(viewed.Peers[0].Home, null)
  assert.equal(viewed.Sites.length, initial.Sites.length)
  await btn(b, '战区图').tap()
  await b.locator('.pins button').filter({ hasText: '协助侦察' }).tap()
  await btn(b, '查看标记').waitFor()
  for (const [width, height] of [
    [276, 180],
    [320, 280],
    [432, 300],
    [480, 320],
    [360, 640],
  ]) {
    await b.setViewportSize({ width, height })
    await delay(150)
    await fits(b)
    assert.ok(await b.locator('.current').evaluate((el) => el.scrollWidth <= el.clientWidth + 1))
    await shot(b, 'chart-' + width)
  }
  await btn(b, '查看标记').tap()
  await btn(b, /派机甲巡察/).tap()
  await until(async () => !!(await h.state(b)).Me.Route?.length, 'explicit travel')
  await btn(a, '撤回标记').tap()
  await until(async () => !(await h.state(b)).Signals?.length, 'withdraw private marker')
  assert.ok((await h.state(b)).Me.Route?.length)
  await open(c)
  await btn(c, '修复信标').tap()
  await recipient(c).selectOption('-1')
  await btn(c, '确认发送标记').tap()
  await open(d)
  await btn(d, '回复收到').tap()
  await c.getByText(/已回应 · /).waitFor()
  await shot(c, 'response')
  assert.equal((await h.state(a)).Signals[0].Ack[3], false)
  await btn(d, /查看信标/).tap()
  await btn(d, '捐献 300 金属').waitFor()
  assert.equal((await h.state(d)).Beacon, 0)
  for (const p of [a, b, c, d]) await h.command(p, { Kind: 'donate' })
  await until(async () => (await h.state(c)).Signals === null, 'completed beacon clears open markers')
  await until(async () => !(await articles(c).count()), 'remove marker from board')
  await until(async () => !(await h.state(b)).Me.Route?.length, 'separate route completes', 18000)
  assert.equal((await h.state(b)).Me.AP, 6)
  assert.equal((await h.state(b)).Me.March, null)
  assert.deepEqual(h.errors, [])
  console.log(
    'PASS: four seats, offline private marker, hidden terrain, response privacy, small charts, uncoupled travel, public beacon completion',
  )
} finally {
  await h.cleanup()
}
