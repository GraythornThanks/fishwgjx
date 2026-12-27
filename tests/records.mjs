import assert from 'node:assert/strict'
import { sandbox, btn, shot, until } from './harness.mjs'
const h = await sandbox()
try {
  h.seed('archive')
  const url = await h.start('-speed', '1')
  const p = await h.newPage(480, 320)
  await h.login(p)
  const response = await p.request.get(url + 'api/records')
  assert.ok(response.ok())
  const r = await response.json()
  assert.equal(r.Weeks.length, 8)
  assert.equal(r.Seasons.length, 2)
  assert.equal(r.CurrentWeek.Number, 9)
  assert.equal(r.CurrentSeason.Number, 3)
  const open = async () => {
    await btn(p, '更多').click()
    await btn(p, '四方势力').click()
    await btn(p, /周榜、赛季与成就/).click()
    await p.locator('.book .standing').first().waitFor()
  }
  await open()
  await shot(p, 'record-small')
  const period = p.getByLabel('选择排行时段')
  await period.selectOption('1')
  assert.equal(await p.locator('.book .standing').count(), 4)
  assert.equal(await p.locator('.book .lead').count(), 3)
  await btn(p, '赛季').click()
  await period.selectOption('2')
  assert.match(await p.locator('.book').innerText(), /第 29–56 天/)
  await p.setViewportSize({ width: 360, height: 680 })
  await shot(p, 'record-season')
  await btn(p, '成就').click()
  const medal = btn(p, /初阵告捷/)
  await medal.click()
  await until(async () => (await h.state(p)).Me.TitleID === 1, 'selected title')
  await p.getByText('初阵告捷', { exact: true }).waitFor()
  await shot(p, 'record-title')
  await p.setViewportSize({ width: 320, height: 280 })
  for (const name of ['周榜', '赛季', '成就']) {
    await btn(p, name).click()
    assert.equal(await p.locator('.book').evaluate((el) => el.scrollWidth - el.clientWidth), 0)
  }
  await p.reload()
  await btn(p, '更多').click()
  await btn(p, '四方势力').click()
  await btn(p, /青岚.*初阵告捷/).waitFor()
  await btn(p, /周榜、赛季与成就/).click()
  await btn(p, '成就').click()
  await btn(p, /初阵告捷.*隐藏/).click()
  await until(async () => (await h.state(p)).Me.TitleID === 0, 'hid title')
  assert.deepEqual(h.errors, [])
  console.log(
    'PASS: 57th world day, ties, two archived seasons, narrow history, cosmetic title restore and hide',
  )
} finally {
  await h.cleanup()
}
