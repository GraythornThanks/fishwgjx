// Force a company closure on the isolated server, even on a working day.
import assert from 'node:assert/strict'
import { writeFile } from 'node:fs/promises'
import { sandbox, btn, shot, until } from './harness.mjs'
const h = await sandbox()
try {
  const day = new Date(Date.now() + 8 * 3600_000).toISOString().slice(0, 10)
  await writeFile(h.save + '.calendar.json', JSON.stringify({ [day]: false }))
  const url = await h.start()
  const p = await h.newPage(1366, 768, { timezoneId: 'America/Los_Angeles' })
  await p.goto(url)
  await p.locator('.schedule.closed').waitFor()
  assert.match(await p.locator('.schedule').innerText(), /节假日保护.*08:00 开放/)
  await shot(p, 'holiday')
  await btn(p, '2 号').click()
  await p.getByText('保护期间不能偷取或卖出对方的股票。').waitFor({ timeout: 14000 })
  assert.equal(await p.locator('.sale-options,.loot').count(), 0)
  const getState = async () => (await p.request.get(url + 'api/demo')).json()
  const d = await getState()
  assert.equal(d.Raid.Open, false)
  assert.equal(d.Floor.Nearby, 1)
  assert.equal(d.Floor.Stock.some(Boolean), false)
  for (const Kind of ['steal', 'liquidate']) {
    const result = await p.request.post(url + 'api/demo', {
      data: {
        Kind,
        Asset: 0,
        Target: 2,
        Serial: d.Floor.Self.Serial + 1,
        Number: d.Number,
        Round: d.Round,
        Step: d.Step,
        Seat: 1,
      },
    })
    assert.equal(result.status(), 409)
    assert.match((await result.json()).error, /节假日保护/)
  }
  await p.setViewportSize({ width: 390, height: 844 })
  await shot(p, 'holiday-phone')
  await btn(p, '炒股').click()
  await btn(p, '买入').click()
  await btn(p, /^确认买入/).click()
  await until(async () => (await getState()).Wallet.Held[0] === 10, 'trade during holiday')
  assert.deepEqual(h.errors, [])
  console.log('PASS closed day in a different browser timezone, server rejection, trading available')
} finally {
  await h.cleanup()
}
