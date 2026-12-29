import assert from 'node:assert/strict'
import { sandbox, btn, shot, until } from './harness.mjs'

for (const kind of ['progress', 'final-tier']) {
  const h = await sandbox()
  try {
    h.seed(kind)
    await h.start('-speed', '1', '-require-code')
    const page = await h.newPage(320, 180, { hasTouch: true })
    await h.login(page, 4)
    const initial = await h.state(page)
    const max = kind === 'final-tier'
    assert.equal(initial.Level, max ? 8 : 3)
    assert.equal(initial.Development.Median, max ? 42 : 12)
    await btn(page, '更多').tap()
    await btn(page, /^世界进度/).tap()
    const panel = page.locator('.worldProgress')
    await panel.waitFor()
    assert.equal(await panel.locator('.peer').count(), 4)
    assert.match(await panel.locator('.pair').first().innerText(), new RegExp('还差 ' + initial.Gap + ' 点'))
    assert.match(await panel.locator('.personal').innerText(), new RegExp('补助 ' + initial.Me.Aid + ' 份'))
    assert.match(await panel.locator('.personal').innerText(), max ? /已存满/ : /后补助/)
    assert.match(await panel.locator('.horizon').innerText(), max ? /满级/ : /折光岛/)
    assert.equal(await panel.locator('.gate').count(), max ? 0 : 3)
    if (!max) assert.match(await panel.locator('.selected').innerText(), /第 13 天/)
    for (const [width, height] of [
      [280, 180],
      [320, 180],
      [320, 280],
      [480, 320],
      [360, 640],
      [1024, 800],
    ]) {
      await page.setViewportSize({ width, height })
      await page.evaluate(() => new Promise((r) => requestAnimationFrame(() => requestAnimationFrame(r))))
      const bad = await panel.evaluate((el) =>
        [el, ...el.querySelectorAll('button, .gate, .peer, .pair, .personal')]
          .filter((x) => x.scrollWidth > x.clientWidth + 1)
          .map((x) => x.className),
      )
      assert.deepEqual(bad, [])
      const pair = await panel.locator('.pair').first().boundingBox()
      assert.ok(pair && pair.y + pair.height <= height + 1, JSON.stringify(pair))
      await shot(page, kind + '-' + width + 'x' + height)
    }
    await panel.locator('summary').click()
    await panel.getByText(/连续 72 个世界整点/).waitFor()
    await btn(page, '托管试算').click()
    await btn(page, '7 世界日').click()
    const details = page.locator('.outlook .details')
    await details.waitFor()
    assert.match(await details.innerText(), /发展 0 → 0/)
    assert.match(await details.innerText(), /距目标还差/)
    assert.equal((await h.state(page)).Me.Seq, initial.Me.Seq)
    await btn(page, '托管开关').click()
    for (const name of [/^建筑升级/, /^科技研究/]) {
      await btn(page, name).click()
      await until(
        async () => (await btn(page, name).getAttribute('aria-pressed')) === 'true',
        'enable automation',
      )
    }
    await btn(page, '离线试算').click()
    await btn(page, '7 世界日').click()
    await details.waitFor()
    assert.match(await details.innerText(), /发展 0 → [1-9]/)
    assert.match(await details.innerText(), /补助使用 [1-9]/)
    assert.equal((await h.state(page)).Me.Seq, initial.Me.Seq + 2)
    await shot(page, kind + '-outlook')
    await btn(page, '关闭').click()
    await page.locator('.time').click()
    await panel.locator('.horizon').click()
    await page.getByRole('dialog', { name: '外岛航线' }).waitFor()
    assert.deepEqual(h.errors, [])
  } finally {
    await h.cleanup()
  }
}
console.log(
  'PASS: thresholds and next island, final tier, catch-up grants, 7-day idle and managed forecasts at 280×180 to desktop',
)
