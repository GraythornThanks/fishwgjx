import assert from 'node:assert/strict'
import { sandbox, btn, shot, until } from './harness.mjs'
const h = await sandbox()
try {
  h.seed('islands')
  await h.start('-speed', '1', '-require-code')
  const p = await h.newPage(480, 320, { hasTouch: true, isMobile: true })
  await h.login(p)
  await p.locator('.autoTop').waitFor()
  await p.locator('.field[data-ready=true]').waitFor()
  const v = await h.state(p)
  const open = async () => {
    await btn(p, '更多').tap()
    await btn(p, /^战区图/).tap()
    await p.locator('.mapBody canvas').waitFor()
  }
  await open()
  const area = p.getByLabel('选择战区')
  const pins = p.locator('.pins button')
  async function checkVisible(id) {
    const actual = await pins.allInnerTexts()
    for (const site of v.Sites) {
      const matches = actual.some((a) => a.includes(site.Name) && a.includes(site.X + ', ' + site.Y))
      assert.equal(matches, id === (site.Area || 0), 'seat-filtered site ' + site.ID)
    }
    for (const peer of v.Peers) {
      if (!peer.Home)
        assert.equal(
          actual.some((a) => a.includes(peer.Name + '的基地')),
          false,
        )
    }
    const permitted =
      v.Sites.filter((s) => (s.Area || 0) === id).length +
      (id === 0 ? v.Peers.filter((o) => o.Home).length : 1) +
      Number(v.Area === id)
    assert.equal(actual.length, permitted, 'no uncharted bases or extra sites')
  }
  for (let i = 0; i <= 6; i++) {
    assert.equal(await area.inputValue(), String(i))
    await checkVisible(i)
    if (i === 0 || i === 5) await shot(p, 'chart' + i)
    await btn(p, '下一战区').tap()
  }
  const ruin = v.Sites.find((s) => s.Kind === 'ruin' && !s.Area)
  const canvas = p.locator('.mapBody canvas')
  const box = await canvas.boundingBox()
  await p.touchscreen.tap(
    box.x + (box.width * (ruin.X + 0.5)) / 80,
    box.y + (box.height * (ruin.Y + 0.5)) / 80,
  )
  await p.locator('.current').getByText(ruin.Name).waitFor()
  await btn(p, '定位').tap()
  await p.locator('.field[data-center="' + ruin.X + '.00,' + ruin.Y + '.00"]').waitFor()
  assert.equal((await h.state(p)).Me.Seq, v.Me.Seq, 'navigating cannot move the pilot')
  await open()
  await area.selectOption('5')
  const station = v.Sites.find((s) => s.Area === 5 && s.Owner === 0)
  const owned = pins.filter({ hasText: '我方控制' }).first()
  await owned.tap()
  for (const [width, height] of [
    [320, 280],
    [360, 640],
    [432, 292],
    [640, 360],
    [800, 480],
    [960, 540],
    [1280, 720],
    [480, 320],
  ]) {
    await p.setViewportSize({ width, height })
    await p.evaluate(() => new Promise((r) => requestAnimationFrame(() => requestAnimationFrame(r))))
    const dimensions = await p.evaluate(() =>
      [...document.querySelectorAll('aside, .content,.sheet,.mapBody,.current,.locations, .pins, .sectors')]
        .filter((el) => el.scrollWidth > el.clientWidth + 1)
        .map((el) => el.className),
    )
    assert.deepEqual(dimensions, [], width + ' horizontal overflow ' + dimensions)
    const target = await btn(p, '定位').boundingBox()
    assert.ok(target.y + target.height <= height, 'cannot confirm at ' + width + '×' + height)
    assert.equal(await area.inputValue(), '5')
    await shot(p, 'theater-' + width)
  }
  await btn(p, '详情').tap()
  await p.getByRole('heading', { name: '野外行动' }).waitFor()
  await p.getByText(station.Name, { exact: false }).first().waitFor()
  await btn(p, '关闭').tap()
  await p.setViewportSize({ width: 1024, height: 640 })
  await btn(p, '打开战区图').click()
  await p.locator('.mapBody canvas').waitFor()
  await area.selectOption('5')
  await owned.click()
  await btn(p, '定位').click()
  await p.locator('.field[data-center="' + station.X + '.00,' + station.Y + '.00"]').waitFor()
  await p.keyboard.press('m')
  await p.locator('.mapBody canvas').waitFor()
  assert.equal(await area.inputValue(), '5', 'open on the island the camera is viewing')
  assert.equal(await owned.getAttribute('aria-pressed'), 'true')
  await p.setViewportSize({ width: 320, height: 180 })
  await until(async () => !(await p.locator('canvas').count()), 'list only when tiny')
  assert.ok((await pins.count()) > 0)
  await btn(p, '关闭').tap()
  assert.equal((await h.state(p)).Me.Seq, v.Me.Seq)
  assert.deepEqual(h.errors, [])
  console.log(
    'PASS: all seven private charts, visible markers, pointer location, keyboard, island details and small-window list with no orders',
  )
} finally {
  await h.cleanup()
}
