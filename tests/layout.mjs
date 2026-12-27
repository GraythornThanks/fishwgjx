import assert from 'node:assert/strict'
import { sandbox, btn, shot, until } from './harness.mjs'
const h = await sandbox()
let p
try {
  h.seed('layout')
  await h.start('-speed', '5')
  p = await h.newPage(480, 320, { isMobile: true, hasTouch: true })
  await h.login(p)
  await p.locator('.field[data-ready=true]').waitFor()
  const view = await h.state(p)
  const [src, dst] = view.Me.Buildings.filter((b) => b.Kind === 'outpost')
  const tap = (label) => btn(p, label).tap()
  const open = async () => {
    await tap('建造')
    await tap(/^前哨蓝图/)
    await p.getByLabel('选择前哨站').waitFor()
  }
  await open()
  assert.equal(await p.getByLabel('选择前哨站').inputValue(), String(src.ID))
  await shot(p, 'layout-capture')
  await tap('保存到蓝图 A')
  await p.getByText('没有需要新建的工事').waitFor()
  await tap('保存布局')
  await tap('保存到蓝图 A')
  await btn(p, '确认覆盖蓝图 A').waitFor()
  await tap('取消覆盖')
  assert.deepEqual((await h.state(p)).Me.LayoutRev, [0, 1, 0])
  await tap('套用蓝图')
  await p.getByLabel('选择前哨站').selectOption(String(dst.ID))
  await btn(p, '跳过冲突').waitFor()
  assert.ok((await p.locator('.stage').boundingBox()).y >= 0)
  await shot(p, 'layout-conflict')
  assert.equal(await p.locator('.stage .primary:enabled').count(), 0)
  await tap('跳过冲突')
  await btn(p, /确认复建 6 处 · 160 金属/).waitFor()
  await tap('恢复全部')
  await btn(p, '跳过冲突').waitFor()
  await tap('顺时针旋转蓝图')
  await btn(p, /确认复建 7 处 · 240 金属/).waitFor()
  const box = await btn(p, /确认复建 7 处 · 240 金属/).boundingBox()
  assert.ok(
    box && box.y >= 0 && box.y + box.height <= 320,
    'entire construction button visible after rotation',
  )
  await shot(p, 'layout-ready')
  await tap('左右镜像')
  await btn(p, /确认复建 7 处 · 240 金属/).waitFor()
  await tap('左右镜像')
  await btn(p, /确认复建 7 处 · 240 金属/).waitFor()
  await p.locator('.plans svg .pick').first().tap()
  await btn(p, /确认复建 6 处 · 180 金属/).waitFor()
  await tap('恢复全部')
  await btn(p, /确认复建 7 处 · 240 金属/).waitFor()
  await p.setViewportSize({ width: 1180, height: 870 })
  await p.locator('.content').evaluate((el) => (el.scrollTop = 0))
  await shot(p, 'layout-rotated')
  await p.locator('.plans summary').click()
  await tap(/^雷达 · 39, 5/)
  await btn(p, /^雷达 · 39, 5.*已跳过/).waitFor()
  await btn(p, /确认复建 6 处 · 160 金属/).waitFor()
  await tap('恢复全部')
  const prior = await h.state(p)
  assert.equal(prior.Me.Totals.Built, view.Me.Totals.Built)
  await tap(/确认复建 7 处 · 240 金属/)
  await until(
    async () => (await h.state(p)).Me.Buildings.filter((b) => b.Zone === dst.ID).length === 7,
    'built exactly once',
  )
  await p.getByText('没有需要新建的工事').waitFor()
  const result = await h.state(p)
  assert.equal(result.Me.Totals.Built - prior.Me.Totals.Built, 240)
  assert.equal(result.Me.Buildings.filter((b) => b.Zone === src.ID).length, 7)
  await p.reload()
  await p.locator('.field[data-ready=true]').waitFor()
  await p.setViewportSize({ width: 320, height: 520 })
  await open()
  await btn(p, '蓝图 A').waitFor()
  await p.getByLabel('选择前哨站').selectOption(String(dst.ID))
  await tap('顺时针旋转蓝图')
  await p.getByText('没有需要新建的工事').waitFor()
  await shot(p, 'layout-saved')
  assert.ok(await p.locator('.content').evaluate((el) => el.scrollWidth <= el.clientWidth))
  assert.deepEqual(h.errors, [])
  console.log(
    'PASS: save and cancel overwrite, coast conflict, touch selection, rotation, exact construction costs and reload',
  )
} catch (err) {
  if (p) {
    await shot(p, 'layout-error')
    console.log((await p.locator('body').innerText()).slice(-540))
  }
  throw err
} finally {
  await h.cleanup()
}
