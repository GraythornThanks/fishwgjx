import assert from 'node:assert/strict'
import { sandbox, btn, shot, until } from './harness.mjs'
const h = await sandbox()
try {
  h.seed('spotlight')
  const url = await h.start('-speed', '60')
  const p = await h.newPage(480, 320, { hasTouch: true })
  await h.login(p, 3)
  const before = await h.state(p)
  assert.equal(before.Spotlight.ID, 3)
  assert.deepEqual(Object.keys(before.Spotlight).sort(), ['ID', 'Name', 'X', 'Y'])
  assert.ok(!before.Sites.some((s) => s.ID === 3))
  const ranks = await (await p.request.get(url + 'api/records')).json()
  for (const b of [ranks.CurrentWeek, ranks.CurrentSeason]) {
    assert.deepEqual(
      b.Rows.map((r) => [r.ID, r.Rank, r.Honor, r.FocusHours]),
      [
        [0, 1, 24, 15],
        [1, 2, 24, 0],
        [2, 0, 0, 0],
        [3, 0, 0, 0],
      ],
    )
  }
  await btn(p, '更多').tap()
  await btn(p, '四方势力').tap()
  const signal = btn(p, /本周焦点.*远望哨塔/)
  assert.match(await signal.innerText(), /侦察/)
  await signal.scrollIntoViewIfNeeded()
  await shot(p, 'spotlight-hidden')
  await btn(p, /周榜、赛季与成就/).tap()
  await p.locator('.book .standing').first().waitFor()
  assert.equal(await p.locator('.lead').count(), 1)
  assert.match(await p.locator('.book .standing').first().innerText(), /焦点持有 15 小时/)
  await p.setViewportSize({ width: 320, height: 280 })
  await shot(p, 'spotlight-board')
  await btn(p, /返回四方势力/).tap()
  await signal.tap()
  await until(async () => (await h.state(p)).Me.Route?.length > 0, 'starting scout')
  await btn(p, '更多').tap()
  await btn(p, '四方势力').tap()
  assert.ok(await signal.isDisabled())
  await until(
    async () => (await h.state(p)).Sites.some((s) => s.ID === 3 && s.Owner === 0),
    'identify correct holding',
  )
  await signal.tap()
  await p.getByText(/控制者 · 青岚/).waitFor()
  await shot(p, 'spotlight-inspect')
  await btn(p, '关闭').tap()
  await p.setViewportSize({ width: 850, height: 520 })
  await until(async () => !(await h.state(p)).Me.Route?.length, 'scout stops')
  await p.waitForFunction(
    () => {
      const c = document.querySelector('.field[data-ready="true"] canvas')
      if (!c || c.width < 800) return false
      const data = c.getContext('2d').getImageData(0, 0, c.width, c.height).data
      let gold = 0
      for (let i = 0; i < data.length; i += 4)
        if (data[i] === 246 && data[i + 1] === 176 && data[i + 2] === 66) gold++
      return gold > 0
    },
    null,
    { timeout: 4000 },
  )
  await shot(p, 'spotlight-map')
  assert.deepEqual(h.errors, [])
  console.log(
    'PASS: two equal 24-point seats, hourly tiebreak in both boards, scout a public coordinate, protect existing route, inspect after discovery',
  )
} finally {
  await h.cleanup()
}
