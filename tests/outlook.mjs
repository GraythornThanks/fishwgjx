import assert from 'node:assert/strict'
import { sandbox, btn, shot, until, delay } from './harness.mjs'
const h = await sandbox()
try {
  const url = await h.start('-speed', '1', '-require-code')
  const p = await h.newPage(320, 180, { hasTouch: true })
  await h.login(p)
  let posts = 0
  p.on('request', (req) => {
    if (req.url() === url + 'api/outlook') posts++
  })
  const first = await h.state(p)
  await p.locator('.last').tap()
  await btn(p, /托管试算/).tap()
  const panel = p.locator('.outlook')
  await panel.locator('.stock').waitFor()
  const panelBox = await panel.locator('.stock').boundingBox()
  assert.ok(panelBox.y + panelBox.height <= 180, 'show the stock totals on the first screen')
  await shot(p, 'outlook-glance')
  assert.equal(await panel.locator('.plot polyline').count(), 1)
  await btn(p, '72 世界小时').tap()
  assert.equal(await btn(p, '72 世界小时').getAttribute('aria-pressed'), 'true')
  await btn(p, '7 世界日').tap()
  assert.equal(await btn(p, '7 世界日').getAttribute('aria-pressed'), 'true')
  assert.match(await panel.locator('.details').innerText(), /指挥中心 Lv/)
  assert.match(await panel.locator('.ticks').innerText(), /168h/)
  await delay(650)
  assert.equal(posts, 1, 'clock and horizon changes must reuse the same result')
  await btn(p, '发展计划').tap()
  const input = p.getByLabel('保留金属', { exact: true })
  await input.fill('24001')
  await btn(p, '离线试算').tap()
  await p.getByText('请先调整保留金属。').waitFor()
  assert.equal(posts, 1)
  await btn(p, '发展计划').tap()
  await input.fill('24000')
  await btn(p, /试算未来收支/).tap()
  await panel.locator('.comparison').waitFor()
  assert.equal(await panel.locator('.plot polyline').count(), 2)
  assert.match(await panel.locator('.issue').innerText(), /保留额/)
  assert.equal(await panel.locator('.stock b').nth(1).innerText(), '0')
  assert.equal((await h.state(p)).Me.Seq, first.Me.Seq)
  await btn(p, '7 世界日').tap()
  for (const [width, height] of [
    [320, 180],
    [320, 280],
    [480, 320],
    [360, 640],
    [1024, 840],
  ]) {
    await p.setViewportSize({ width, height })
    await panel.locator('figure').scrollIntoViewIfNeeded()
    await p.evaluate(
      () => new Promise((resolve) => requestAnimationFrame(() => requestAnimationFrame(resolve))),
    )
    const over = await p.evaluate(() =>
      [...document.querySelectorAll('.content,.tabs,.outlook,.outlook div,.outlook figure,.outlook button')]
        .filter((e) => e.clientWidth && e.scrollWidth > e.clientWidth + 1)
        .map((e) => e.className),
    )
    assert.deepEqual(over, [])
    await shot(p, 'outlook-' + width + '-' + height)
  }
  const second = await h.newPage(480, 320)
  await h.login(second)
  await btn(second, '托管').click()
  await btn(second, '发展计划').click()
  await second.getByLabel('保留金属', { exact: true }).fill('650')
  await btn(second, '保存发展计划').click()
  await btn(p, '载入最新').waitFor()
  assert.ok(await btn(p, '保存发展计划').isDisabled())
  await btn(p, '载入最新').click()
  await btn(p, '发展计划').click()
  assert.equal(await input.inputValue(), '650')
  await input.fill('400')
  await h.command(second, { Kind: 'plan', Index: 1, ID: 850, Force: first.Me.TrainGoal })
  await btn(p, '保留草案').click()
  assert.equal(await input.inputValue(), '400')
  await btn(p, '离线试算').click()
  await panel.locator('.comparison').waitFor()
  await btn(p, '保存发展计划').click()
  await until(async () => (await h.state(p)).Me.Reserve === 400, 'save manually')
  assert.equal((await h.state(p)).Me.Seq, first.Me.Seq + 3)
  assert.deepEqual(h.errors, [])
  console.log(
    'PASS: current and draft cash flow, 24/72/168 h, invalid input, no mutations, same-seat conflict, 320×180 to desktop',
  )
} finally {
  await h.cleanup()
}
