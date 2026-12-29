import assert from 'node:assert/strict'
import { sandbox, btn, until, delay, shot } from './harness.mjs'

const h = await sandbox()
try {
  const url = await h.start('-speed', '120')
  const p = await h.newPage(480, 320)
  const visibility = async (hidden) =>
    p.evaluate((value) => {
      Object.defineProperty(document, 'hidden', { configurable: true, value })
      document.dispatchEvent(new Event('visibilitychange'))
    }, hidden)
  await h.register(p)
  await p.locator('.field[data-ready=true]').waitFor()
  await p.locator('.autoTop').waitFor()
  const second = await p.context().newPage()
  await second.goto(url)
  await second.locator('.autoTop').waitFor()
  await visibility(true)
  assert.equal((await h.state(p)).Peers[0].Online, true)
  await h.command(second, { Kind: 'enqueue', Lane: 0, Index: 0 })
  await h.command(second, { Kind: 'enqueue', Lane: 1, Index: 3 })
  await second.close()
  await until(async () => !(await h.state(p)).Peers[0].Online, 'hidden tab closes socket')
  const left = await h.state(p)
  await h.stop()
  await delay(3000)
  await h.start('-speed', '120')
  await visibility(false)
  await p.locator('.bulletin').waitFor({ timeout: 15000 })
  const v = await h.state(p)
  const r = v.Me.Report
  assert.ok(r.Paused >= 300)
  assert.ok(r.Until - r.From >= 300)
  assert.ok(r.Before <= left.Me.Metal)
  assert.equal(r.Changes.Completed[0], 1)
  assert.equal(r.Changes.Completed[1], 0)
  assert.equal(r.Changes.Spent[1], 300)
  assert.equal(r.After - r.Before, r.Changes.Mined - 300)
  await shot(p, 'home-report')
  await p.locator('.bulletin').click()
  await p.getByText('以上均按世界时间统计，收益已自动入库。').waitFor()
  assert.equal(await p.locator('.summary').evaluate((el) => el.scrollWidth > el.clientWidth), false)
  await shot(p, 'report-small')
  await p.setViewportSize({ width: 1024, height: 720 })
  await shot(p, 'report-large')
  await btn(p, '关闭').click()
  await p.reload()
  await p.locator('.autoTop').waitFor({ state: 'attached' })
  assert.equal(await p.locator('.bulletin').count(), 0)
  await btn(p, '战报').click()
  await btn(p, /离线简报/).click()
  assert.equal((await h.state(p)).Me.Report.Until, r.Until)
  await p.setViewportSize({ width: 320, height: 180 })
  await shot(p, 'report-glance')
  await btn(p, '关闭').click()
  assert.deepEqual(
    h.errors.filter((m) => !/ERR_CONNECTION_REFUSED/.test(m)),
    [],
  )
  console.log(
    'PASS: two tabs, hidden seat, offline tasks, server downtime, receipt-free return summary and history',
  )
} finally {
  await h.cleanup()
}
