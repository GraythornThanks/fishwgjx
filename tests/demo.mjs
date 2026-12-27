import assert from 'node:assert/strict'
import { join } from 'node:path'
import { tmpdir } from 'node:os'
import { sandbox, btn, delay, until, shot as capture } from './harness.mjs'

const { start, state, errors, newPage, command, key, cleanup } = await sandbox()
let page
try {
  const url = await start()
  const pages = []
  for (let i = 0; i < 4; i++) {
    const p = await newPage()
    await p.goto(url)
    await p.locator('.field[data-ready=true] canvas').waitFor()
    assert.equal((await state(p)).Me.ID, i)
    pages.push(p)
  }
  page = pages[0]
  await until(async () => (await page.locator('.peers').innerText()) === '4/4', 'four WebSocket connections')
  const shot = (name) => capture(page, name)
  await shot('desktop')
  await page.setViewportSize({ width: 480, height: 320 })
  await delay(300)
  await shot('small')
  await page.mouse.click(240, 134)
  await btn(page, '升级建筑').waitFor()
  await shot('hq')
  await btn(page, '科研').click()
  await page.getByRole('heading', { name: '阵营专精' }).waitFor()
  await btn(page, /^采掘技术/).click()
  await until(async () => (await state(page)).Me.Queues[1]?.[0] === 3, 'research from HQ')
  await btn(page, '关闭').click()
  await page.mouse.click(141, 187)
  await btn(page, '确认建造').waitFor()
  await shot('building')
  await btn(page, '确认建造').click()
  await until(async () => (await state(page)).Rate === 108, 'free mine')
  assert.equal((await state(pages[1])).Rate, 100)
  await btn(page, '建造').click()
  await btn(page, /围墙/).click()
  await page.mouse.move(174, 92)
  await page.mouse.down()
  await page.mouse.move(284, 92, { steps: 6 })
  await page.mouse.up()
  await btn(page, '确认建造').click()
  await until(
    async () => (await state(page)).Me.Buildings.filter((b) => b.Paid === 5).length === 6,
    'wall drag',
  )
  await btn(page, '建造').waitFor()
  await page.mouse.click(174, 224)
  await btn(page, '搬迁或旋转').click()
  await page.mouse.click(196, 224)
  await btn(page, /旋转/).click()
  await btn(page, '确认搬迁').click()
  await until(
    async () =>
      (await state(page)).Me.Buildings.some(
        (b) => b.Kind === 'tower' && b.X === 15 && b.Y === 20 && b.Dir === 1,
      ),
    'relocate',
  )
  await btn(page, '队列').click()
  await btn(page, '训练').click()
  await btn(page, /侦察车/).click()
  await btn(page, '关闭').click()
  await until(async () => (await state(page)).Me.Troops[0] === 3, 'training')
  await btn(page, '速览').click()
  await page.locator('main.compact').waitFor()
  await until(async () => (await page.locator('canvas').count()) === 0, 'glance unload')
  await btn(page, '地图').click()
  await page.locator('.field[data-ready=true]').waitFor()
  await page.setViewportSize({ width: 320, height: 180 })
  await page.locator('main.compact').waitFor()
  await shot('glance')
  await page.setViewportSize({ width: 360, height: 640 })
  await page.locator('.field[data-ready=true]').waitFor()
  await page.mouse.click(180, 295)
  await btn(page, '升级建筑').click()
  await shot('queue')
  await btn(page, /^指挥中心/).click()
  await btn(page, '关闭').click()
  await page.setViewportSize({ width: 1366, height: 768 })
  await btn(page, '探索').click()
  await btn(page, /^旧世遗迹/).click()
  await btn(page, '派遣机甲前往').click()
  await until(async () => {
    const v = await state(page)
    return !v.Me.Route?.length && v.Me.Mech.X === 26 && v.Me.Mech.Y === 12
  }, 'route')
  await btn(page, '探索').click()
  await btn(page, /^旧世遗迹/).click()
  await btn(page, '搜寻遗迹').click()
  await until(async () => (await state(page)).Me.Discoveries === 1, 'salvage')
  await btn(page, '探索').click()
  await btn(page, /^赤蚀巢穴/).click()
  await btn(page, '编队出征').click()
  await shot('army')
  await btn(page, /派出部队/).click()
  await until(async () => !!(await state(page)).Me.March, 'dispatch')
  await page.reload()
  await page.locator('.field[data-ready=true]').waitFor()
  await until(async () => {
    const v = await state(page)
    return v.Me.Logs.some((l) => l.Text.includes('击退赤蚀巢穴'))
  }, 'combat')
  await btn(page, '战报').click()
  await shot('report')
  await until(async () => (await state(page)).Me.Lv[3] === 2, 'queued research after HQ upgrade')
  assert.equal((await state(page)).Me.ID, 0)
  await btn(page, '关闭').click()
  // Exchange a real contested relay through the two authenticated sessions.
  const opponent = pages[1]
  const relay = (await state(page)).Sites.find((s) => s.Kind === 'relay')
  await command(opponent, { Kind: 'explore', At: { X: relay.X, Y: relay.Y } })
  await command(page, { Kind: 'dispatch', ID: relay.ID, Force: (await state(page)).Me.Troops })
  await until(
    async () => (await state(opponent)).Sites.some((s) => s.ID === relay.ID && s.Owner === 0),
    'shared relay capture',
  )
  await btn(opponent, '探索').click()
  await btn(opponent, /^远望哨塔.*31, 17/).click()
  await opponent.getByText(/控制者 · 青岚/).waitFor()
  await btn(opponent, '编队出征').click()
  await btn(opponent, /确认进攻/).click()
  await page.locator('.alerts .danger').waitFor()
  await until(
    async () => (await state(page)).Sites.find((s) => s.ID === relay.ID).Owner === 1,
    'PvP transfer',
    32000,
  )
  assert.ok((await state(page)).Me.LastRaid > 0)
  console.log('PASS: scouting, neutral relay, player warning, PvP transfer, loss protection')
  const fifth = await newPage()
  await fifth.goto(url)
  await fifth.getByLabel('席位码').fill(key(1))
  await btn(fifth, '进入世界').click()
  await fifth.locator('.field[data-ready=true]').waitFor()
  assert.equal((await state(fifth)).Me.ID, 0)
  assert.equal((await state(fifth)).Me.Discoveries, 1)
  await fifth.close()
  for (const p of pages.slice(1)) await p.close()
  await until(async () => (await page.locator('.peers').innerText()) === '1/4', 'offline peers')
  for (const [width, height] of [
    [320, 280],
    [480, 320],
    [640, 360],
    [760, 460],
    [901, 551],
    [1024, 720],
    [1536, 846],
  ]) {
    await page.setViewportSize({ width, height })
    await delay(200)
    const issues = await page.evaluate(() =>
      [...document.querySelectorAll('button,header,nav,.world')]
        .filter((el) => {
          const b = el.getBoundingClientRect()
          return (
            b.width &&
            (b.left < -0.5 ||
              b.right > innerWidth + 0.5 ||
              b.bottom > innerHeight + 0.5 ||
              el.scrollWidth > el.clientWidth + 2)
          )
        })
        .map((el) => el.outerHTML.slice(0, 70)),
    )
    assert.deepEqual(issues, [], width + '×' + height + ' ' + issues)
  }
  assert.deepEqual(errors, [])
  console.log(
    'PASS: four seats, WebSocket presence, placement, wall drag, relocation, training, glance, research queue, exploration, expedition, reload, responsive layout',
  )
} catch (e) {
  if (page) {
    console.error(
      await page
        .locator('body')
        .innerText()
        .catch(() => ''),
      errors,
    )
    await page.screenshot({ path: join(tmpdir(), 'wgjx-failure.png') }).catch(() => {})
  }
  throw e
} finally {
  await cleanup()
}
