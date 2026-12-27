import assert from 'node:assert/strict'
import { sandbox, btn, shot, until } from './harness.mjs'
const h = await sandbox()
try {
  await h.start('-speed', '1', '-require-code')
  const p = await h.newPage(320, 180, { hasTouch: true })
  await h.login(p)
  const brief = async () => {
    if (await p.locator('.overview').isVisible()) await p.locator('.last').tap()
    else if (await btn(p, '更多').isVisible()) {
      await btn(p, '更多').tap()
      await btn(p.locator('.content'), /^今日安排/).tap()
    } else await p.locator('.objective').click()
    await p.locator('.daily').waitFor()
  }
  const choice = (re) => btn(p.locator('.daily'), re)
  const before = await h.state(p)
  await brief()
  await shot(p, 'brief-glance')
  await choice(/建造第二座采矿站/).tap()
  await choice(/确认免费建造/).waitFor()
  assert.equal((await h.state(p)).Me.Seq, before.Me.Seq, 'no action before explicit confirmation')
  await until(async () => {
    const box = await choice(/确认免费建造/).boundingBox()
    return box && box.y >= 44 && box.y + box.height <= 180
  }, 'confirmation must fit without scrolling')
  await shot(p, 'brief-confirm')
  await choice(/确认免费建造/).tap()
  await until(async () => (await h.state(p)).Rate === 108, 'new mine')
  const withMine = await h.state(p)
  assert.equal(withMine.Me.Metal, before.Me.Metal)
  assert.equal(withMine.Me.Buildings.filter((b) => b.Kind === 'mine').length, 2)
  assert.equal(await p.locator('canvas').count(), 0)
  await choice(/选择阵营专精/).tap()
  await p.getByRole('heading', { name: '阵营专精' }).waitFor()
  await btn(p, '关闭').tap()
  await h.command(p, { Kind: 'auto', Lane: 0, Enable: false })
  await h.command(p, { Kind: 'enqueue', Lane: 1, Index: 3 })
  await p.setViewportSize({ width: 480, height: 320 })
  await p.locator('.field[data-ready=true]').waitFor()
  await brief()
  await shot(p, 'brief-blocked')
  await choice(/先升级指挥中心/).tap()
  assert.equal(
    await btn(p, '升级')
      .getAttribute('class')
      .then((s) => s?.includes('on')),
    true,
  )
  await btn(p, '关闭').tap()
  await h.command(p, { Kind: 'plan', ID: 24000, Index: 0, Force: withMine.Me.TrainGoal })
  await h.command(p, { Kind: 'auto', Lane: 0, Enable: true })
  await brief()
  const change = choice(/调整托管保留额/)
  await change.waitFor()
  const quote = (await h.state(p)).Quotes[0]
  assert.match(await change.innerText(), new RegExp(String(24000 - quote.Cost)))
  for (const [width, height] of [
    [320, 180],
    [320, 280],
    [360, 640],
    [480, 320],
    [1024, 640],
  ]) {
    await p.setViewportSize({ width, height })
    await p.evaluate(() => new Promise((r) => requestAnimationFrame(() => requestAnimationFrame(r))))
    const over = await p.evaluate(() =>
      Array.from(document.querySelectorAll('.daily,.links,.daily button,.content,.indicators'))
        .filter((e) => e.clientWidth > 0 && e.scrollWidth > e.clientWidth + 1)
        .map((e) => e.className),
    )
    assert.deepEqual(over, [])
    await shot(p, 'brief-' + width + '-' + height)
  }
  const seq = (await h.state(p)).Me.Seq
  await change.tap()
  const input = p.getByLabel('保留金属', { exact: true })
  assert.equal(await input.inputValue(), '24000')
  assert.equal((await h.state(p)).Me.Seq, seq)
  await input.fill('300')
  await btn(p, '保存发展计划').tap()
  await until(async () => !(await h.state(p)).Blocker, 'advice resolved')
  await brief()
  await choice(/协作修复信标/).tap()
  await btn(p, '捐献 300 金属').waitFor()
  assert.equal((await h.state(p)).Me.Donations, 0)
  assert.deepEqual(h.errors, [])
  console.log(
    'PASS: 320×180 map-free mine confirmation, HQ dependency, private reserve bottleneck, fix settings, navigate without donating',
  )
} finally {
  await h.cleanup()
}
