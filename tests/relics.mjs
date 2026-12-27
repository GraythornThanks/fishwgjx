import assert from 'node:assert/strict'
import { sandbox, btn, shot, until } from './harness.mjs'
const h = await sandbox()
let p
try {
  const url = await h.start('-speed', '120')
  p = await h.newPage(480, 320, { isMobile: true, hasTouch: true })
  await p.goto(url)
  await p.locator('.field[data-ready=true]').waitFor()
  await p.locator('.autoTop').waitFor()
  const tap = (label) => btn(p, label).tap()
  const explore = async (label) => {
    await tap('更多')
    await tap('探索')
    await tap(label)
  }
  await explore(/^隐秘矿洞/)
  await tap('前往并自动搜寻')
  await until(async () => (await h.state(p)).Me.Discoveries === 1, 'tunnel surveyed')
  await explore(/^隐秘矿洞/)
  await p.getByText(/已修复地下矿道/).waitFor()
  await shot(p, 'tunnel')
  await tap(/穿过矿道前往中央信标/)
  await until(async () => (await h.state(p)).Me.Mech.X === 40, 'arrived at beacon')
  const after = await h.state(p)
  assert.equal(after.Me.AP, 6)
  assert.equal(after.Me.ResearchLead, 120)
  await explore(/^中央信标/)
  await btn(p, /返回矿洞/).waitFor()
  assert.ok(await btn(p, /返回矿洞/).isDisabled())
  await shot(p, 'return-tunnel')
  await tap('关闭')
  await tap('队列')
  await tap(/^指挥中心 Lv/)
  await tap('科研')
  await p.getByText(/遗迹资料 · 科研可提前/).waitFor()
  await shot(p, 'research-carry')
  await tap(/^装甲技术/)
  await until(async () => (await h.state(p)).Me.Totals.ResearchSeconds === 120, 'applied once')
  await tap('关闭')
  await p.reload()
  await p.locator('.field[data-ready=true]').waitFor()
  await explore(/^中央信标/)
  await until(async () => await btn(p, /返回矿洞/).isEnabled(), 'cooldown expires', 34000)
  await tap(/返回矿洞/)
  await until(async () => (await h.state(p)).Me.Mech.X === 17, 'tunnel return')
  const restored = await h.state(p)
  assert.equal(restored.Me.ResearchLead, 0)
  assert.equal(restored.Me.Lv[5], 2)
  assert.equal(restored.Me.Totals.Loot, 120)
  await explore(/^旧世遗迹/)
  await tap('前往并自动搜寻')
  await until(async () => (await h.state(p)).Me.Discoveries === 2, 'restored sensor')
  await explore(/^旧世遗迹/)
  await p.getByText(/个人侦察站已启用/).waitFor()
  assert.equal((await h.state(p)).Me.Totals.Loot, 144)
  await shot(p, 'sensor')
  assert.deepEqual(h.errors, [])
  console.log(
    'PASS: restored tunnel and personal radar, carried research, shared travel cooldown, daily salvage cap',
  )
} catch (e) {
  if (p) {
    await shot(p, 'relic-error')
    console.log((await p.locator('body').innerText()).slice(-490))
  }
  throw e
} finally {
  await h.cleanup()
}
