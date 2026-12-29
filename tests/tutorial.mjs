// Teaching, the real practice table, and the shared game use different state.
import assert from 'node:assert/strict'
import { sandbox, btn, shot, until } from './harness.mjs'

const h = await sandbox()
try {
  const url = await h.start()
  const p = await h.newPage(1280, 760)
  const posts = []
  p.on('request', (r) => {
    if (r.method() === 'POST') posts.push(r.url())
  })
  await p.goto(url + 'tutorial')
  const dialog = p.getByRole('dialog')
  const inside = (name) => btn(dialog, name)
  await inside(/移动到背后/).waitFor()
  const fits = async () => {
    const bounds = await dialog.evaluate((el) => [el.scrollWidth, el.clientWidth])
    assert.equal(bounds[0], bounds[1])
    assert.equal(await p.evaluate(() => document.documentElement.scrollWidth), p.viewportSize().width)
  }
  await fits()
  await shot(p, 'tutorial')
  await inside('走进白色扇区').click()
  await dialog.getByText(/这里会被发现/).waitFor()
  await inside('走到虚线圈').click()
  await p.keyboard.press('e')
  await inside('买入 10 股苹果').click()
  await inside('卖出 10 股苹果').click()
  await dialog.getByText('$35.94', { exact: true }).waitFor()
  await shot(p, 'tutorial-trade')
  await inside('购买烟雾弹').click()
  await p.keyboard.press('1')
  await inside('5 号电脑').click()
  await inside('偷取收益 $20').click()
  await dialog.getByText(/已偷到 \$20/).waitFor()
  await inside('再练一次').click()
  await p.setViewportSize({ width: 320, height: 568 })
  await fits()
  await shot(p, 'tutorial-phone')
  await p.keyboard.press('d')
  await inside('上一步').click()
  for (const label of [
    /移动到背后/,
    /背后击杀/,
    '买入 10 股苹果',
    '卖出 10 股苹果',
    '购买烟雾弹',
    /使用烟雾弹/,
    '前往 5 号工位',
    '卖出对方的苹果 3 股',
  ]) {
    await fits()
    await inside(label).click()
  }
  await dialog.getByText(/已卖出对方 3 股/).waitFor()
  await inside('返回工厂').click()
  await p.waitForURL(url)
  await btn(p, '新手教学').click()
  await inside(/移动到背后/).waitFor()
  await p.keyboard.press('Escape')
  await dialog.waitFor({ state: 'hidden' })
  assert.deepEqual(posts, [])
  assert.equal(await p.locator('.operator').count(), 8)
  assert.equal(await p.getByText('人机', { exact: true }).count(), 7)
  await btn(p, '炒股').click()
  await inside('苹果').click()
  assert.equal(await dialog.locator('.tickers button').count(), 9)
  for (const [width, height] of [
    [320, 568],
    [390, 844],
    [820, 720],
    [1366, 768],
  ]) {
    await p.setViewportSize({ width, height })
    await fits()
    await shot(p, 'quotes-' + width)
  }
  for (const ticker of ['英特尔', '苹果', '美国银行', '微软', '特斯拉', '福特汽车', '英伟达', '可口可乐']) {
    await inside(ticker).click()
    await inside('买入' + ticker).waitFor()
  }
  await inside('买入可口可乐').click()
  await dialog.getByText('10 股', { exact: true }).first().waitFor()
  await inside('卖出').click()
  await inside('卖出可口可乐').click()
  await until(
    async () => (await p.locator('.balances b').first().innerText()) === '$9,998.74',
    'last stock sold',
  )
  console.log('PASS no tutorial orders, both raid choices, mobile layout and eight equities plus gold')

  const register = async (name) => {
    const page = await h.newPage(1280, 800)
    const res = await page.request.post(url + 'api/register', {
      data: { Username: name, Password: 'tutorial-local-123' },
    })
    assert.equal(res.status(), 200)
    await page.goto(url)
    return page
  }
  const solo = await register('单人出发')
  await btn(solo, '准备就绪').click()
  await btn(solo, '开始比赛').click()
  await btn(solo, '炒股').waitFor()
  const seats = (await h.state(solo)).Seats
  assert.equal(seats.filter((s) => s.Bot && s.Active).length, 7)
  const late = await register('后来加入')
  await btn(late, '接手人机').click()
  await btn(late, '炒股').waitFor()
  const live = await h.state(late)
  assert.equal(live.Watching, false)
  assert.equal(live.Seats.filter((s) => s.Bot).length, 6)
  assert.equal(live.Seats[1].Equity, seats[1].Equity)
  assert.ok(live.Wallet.Held.some(Boolean))
  await btn(late, '新手教学').click()
  await late.keyboard.press('d')
  await late.keyboard.press('e')
  await btn(late, '关闭').click()
  const after = await h.state(late)
  assert.deepEqual(after.Wallet, live.Wallet)
  assert.equal(after.Floor.Self.Serial, live.Floor.Self.Serial)
  assert.deepEqual(h.errors, [])
  console.log('PASS single-person start, pre-funded bot takeover, isolated teaching in multiplayer')
} catch (e) {
  console.error('Browser messages', h.errors.slice(-6))
  throw e
} finally {
  await h.cleanup()
}
