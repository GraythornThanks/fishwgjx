import assert from 'node:assert/strict'
import { sandbox, btn, shot } from './harness.mjs'
const h = await sandbox()
try {
  h.seed('honor')
  await h.start('-speed', '1')
  const p = await h.newPage(480, 320, { hasTouch: true })
  await h.login(p)
  await p.locator('.autoTop').waitFor()
  await btn(p, '更多').tap()
  await btn(p, '四方势力').tap()
  await p.locator('.honor summary').tap()
  const panel = p.locator('.honor')
  await panel.getByText(/今日荣誉 24 \/ 24/).waitFor()
  assert.equal(await panel.locator('i.earned').count(), 24)
  assert.ok((await panel.innerText()).includes('当前控制 2 处'))
  assert.ok((await panel.innerText()).includes('8 / 8'))
  const station = panel.getByRole('button', { name: /远望哨塔.*16 \/ 16/ })
  await station.scrollIntoViewIfNeeded()
  await shot(p, 'honor')
  await p.setViewportSize({ width: 320, height: 280 })
  await station.tap()
  await p.getByText(/今日此处已得 16 \/ 16/).waitFor()
  await btn(p, '关闭').tap()
  const second = await h.newPage()
  await h.login(second, 2)
  const v = await h.state(second)
  assert.equal(v.Peers[0].Score, 24)
  assert.equal('HonorToday' in v.Peers[0], false)
  assert.equal(v.Me.Daily, 0)
  assert.deepEqual(h.errors, [])
  console.log(
    'PASS: independent hours from two outposts and a weekly site, source drilldown and peer privacy',
  )
} finally {
  await h.cleanup()
}
