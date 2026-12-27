import assert from 'node:assert/strict'
import { sandbox, btn, shot, until } from './harness.mjs'

const h = await sandbox()
try {
  h.seed('archive')
  const url = await h.start('-speed', '1', '-require-code')
  const p = await h.newPage(320, 180, { hasTouch: true, isMobile: true, deviceScaleFactor: 1.25 })
  let sockets = 0,
    orders = 0
  p.on('websocket', () => sockets++)
  p.on('request', (r) => {
    if (r.url().endsWith('/api/command')) orders++
  })
  const dimensions = async (width, height) => {
    await p.setViewportSize({ width, height })
    await p.evaluate(
      () => new Promise((resolve) => requestAnimationFrame(() => requestAnimationFrame(resolve))),
    )
    assert.deepEqual(await p.evaluate(() => [window.innerWidth, window.innerHeight]), [width, height])
  }
  const visible = async (item) => {
    const box = await item.boundingBox()
    const { width, height } = p.viewportSize()
    assert.ok(
      box && box.y >= -1 && box.x >= -1 && box.x + box.width <= width + 1 && box.y + box.height <= height + 1,
      item + ' is clipped at ' + width + '×' + height + ' ' + JSON.stringify(box),
    )
    assert.ok(box.height >= 44 && box.width >= 44, 'small target ' + item)
  }
  await p.goto(url)
  const entry = p.getByLabel('席位码')
  await entry.waitFor()
  for (const [w, height] of [
    [320, 180],
    [280, 180],
    [320, 280],
    [480, 320],
    [360, 640],
    [960, 540],
    [1280, 720],
  ]) {
    await dimensions(w, height)
    await visible(entry)
    await visible(btn(p, '进入世界'))
    await shot(p, 'join-' + w + 'x' + height)
  }
  await dimensions(320, 180)
  await entry.fill('0000')
  await btn(p, '进入世界').tap()
  await p.getByRole('alert').waitFor()
  await visible(btn(p, '进入世界'))
  const code = h.key(1).toLowerCase()
  await entry.fill(' ' + code.slice(0, 4) + ' - ' + code.slice(4) + ' ')
  await btn(p, '进入世界').tap()
  await p.locator('main.compact .autoTop').waitFor()
  assert.equal(await p.locator('canvas').count(), 0)
  assert.equal((await h.state(p)).Me.Metal, 24000)
  await p.locator('.autoTop').tap()
  await btn(p, /^自动补兵/).tap()
  await p.locator('.bar [role=status]').waitFor()
  await p.getByRole('button', { name: '关闭', exact: true }).filter({ hasNotText: '关闭' }).tap()
  await until(async () => (await h.state(p)).Me.Auto[2], 'switch in glance')
  const receipt = p.locator('.overview [role=status]')
  await receipt.waitFor()
  for (const width of [276, 320]) {
    await dimensions(width, 180)
    assert.equal(await p.locator('.toast').count(), 0)
    const link = await p.locator('.last').boundingBox()
    const msg = await receipt.boundingBox()
    assert.ok(link.width >= 130 && link.x + link.width <= msg.x && msg.x + msg.width <= width)
    assert.ok(msg.y >= link.y && msg.y + msg.height <= 180)
    await shot(p, 'glance-result-' + width)
  }
  await btn(p, '更多').tap()
  await btn(p, '战报').tap()
  await btn(p, '关闭').tap()
  for (const [width, height] of [
    [276, 180],
    [320, 180],
    [320, 279],
    [319, 344],
    [320, 280],
    [360, 640],
    [432, 300],
    [480, 320],
    [532, 340],
    [568, 320],
    [640, 360],
    [740, 441],
    [741, 441],
    [750, 548],
    [901, 551],
    [960, 540],
    [1080, 720],
    [1081, 720],
    [1280, 720],
    [800, 440],
    [320, 180],
    [480, 320],
  ]) {
    await dimensions(width, height)
    const small = width < 320 || height < 280
    await p.locator(small ? 'main.compact' : '.field[data-ready=true]').waitFor()
    assert.equal(await p.locator('.field canvas').count(), Number(!small))
    assert.equal(await p.locator('canvas').count(), small ? 0 : 2)
    assert.equal(sockets, 1)
    await visible(p.locator('.autoTop'))
    await visible(p.locator('.metal'))
    await visible(p.locator('.quick'))
    if (!small) {
      await visible(btn(p, '建造'))
      if (width <= 740 || height <= 440) await visible(btn(p, '队列'))
    }
    const overflow = await p.evaluate(() =>
      [...document.querySelectorAll('main, header, header button,nav,nav button, .overview,.dock,.content')]
        .filter((el) => el.clientWidth && el.scrollWidth - el.clientWidth > 1)
        .map((el) => [el.className || el.tagName, el.clientWidth, el.scrollWidth]),
    )
    assert.deepEqual(
      overflow,
      [],
      'horizontal overflow at ' + width + '×' + height + ' ' + JSON.stringify(overflow),
    )
    if (width === 320 || width === 480 || width === 901) await shot(p, 'stock-' + width + 'x' + height)
  }
  await btn(p, '队列').tap()
  await btn(p, '训练').tap()
  await btn(p, /^侦察车/)
    .first()
    .tap()
  await p.locator('.bar [role=status]').waitFor()
  const checkNotice = async () => {
    const msg = await p.locator('.bar [role=status]').boundingBox()
    const body = await p.locator('.content').boundingBox()
    assert.ok(msg.y + msg.height <= body.y)
    await visible(btn(p, '关闭'))
  }
  await checkNotice()
  await dimensions(320, 280)
  await checkNotice()
  await shot(p, 'queue-notice')
  await btn(p, '关闭').tap()
  assert.equal(orders, 2)
  assert.deepEqual(h.errors, [])
  console.log(
    'PASS: 7 entry sizes, compact mode without map, live seat at 22 sizes, full balance, touch controls and unobstructed feedback',
  )
} finally {
  await h.cleanup()
}
