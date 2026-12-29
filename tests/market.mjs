// Only loopback listeners and disposable databases are created by this suite.
import assert from 'node:assert/strict'
import { sandbox, btn, shot, until } from './harness.mjs'
const h = await sandbox()
try {
  const url = await h.start('-admin', '127.0.0.1:0')
  const p = await h.newPage(1366, 768)
  await p.goto(url)
  await btn(p, '开始练习').waitFor()
  assert.equal(await p.title(), '这次真存定期了')
  assert.equal(await p.locator('.operator').count(), 8)
  assert.equal(await p.locator('canvas').count(), 0)
  for (const [width, height] of [
    [1366, 768],
    [390, 844],
    [320, 568],
    [820, 720],
  ]) {
    await p.setViewportSize({ width, height })
    assert.equal(await p.evaluate(() => document.documentElement.scrollWidth), width)
    assert.ok(
      await p.evaluate(
        () =>
          document.querySelector('.slot-3 .identity span').getBoundingClientRect().bottom <= innerHeight,
      ),
    )
    await shot(p, 'table-' + width)
  }
  await p.setViewportSize({ width: 1366, height: 768 })
  await btn(p, '规则').click()
  await btn(p, '关闭').click()
  await btn(p, '道具商店').click()
  assert.equal(await p.locator('.purchase button:disabled').count(), 3)
  await btn(p, '去炒股').click()
  await btn(p, '黄金兑换').click()
  const amount = p.locator('#amount')
  await amount.fill('3.1')
  await btn(p, '兑入黄金').click()
  await p.getByText('3.1 克', { exact: true }).first().waitFor()
  await btn(p, '黄金兑美元').click()
  await btn(p, '全部').click()
  await btn(p, '换回美元').click()
  const cash = p.locator('.balances b').first()
  await until(async () => (await cash.innerText()) === '$10,000.00', 'free conversion')
  await btn(p, '英特尔').click()
  await btn(p, '买入').click()
  await amount.fill('101')
  assert.equal(await btn(p, '买入英特尔').isDisabled(), true)
  await amount.fill('10')
  await btn(p, '买入英特尔').click()
  await until(async () => (await cash.innerText()) === '$9,599.60', 'buy')
  await btn(p, '关闭').click()
  await btn(p, '持仓').click()
  await p.locator('.holding').click()
  await btn(p, '卖出').click()
  await btn(p, '卖出英特尔').click()
  await until(async () => (await cash.innerText()) === '$9,999.20', 'sell')
  await btn(p, '关闭').click()
  await btn(p, '成交').click()
  assert.equal(await p.locator('dialog .line').count(), 4)
  await btn(p, '关闭').click()
  await shot(p, 'practice-live')
  for (let round = 1; round <= 3; round++) {
    for (let i = 0; i < 8; i++) {
      const response = p.waitForResponse(
        (r) => r.url().endsWith('/api/demo') && r.request().method() === 'POST',
      )
      await btn(p, '提前揭晓').click()
      const result = await response
      assert.ok(result.ok())
      assert.equal((await result.json()).Step, i + 1)
    }
    await p.getByRole('dialog').waitFor()
    if (round < 3) {
      await btn(p, /下一局 · /).click()
      await btn(p, '提前揭晓').waitFor()
      assert.equal(await p.locator('.accounts strong').first().innerText(), '$10,000.00')
    }
  }
  await shot(p, 'score')
  await btn(p, '返回工厂').click()
  await btn(p, '再来一场').click()
  await btn(p, '提前揭晓').waitFor()
  console.log('PASS monochrome layouts, practice, gold, stock caps, settlement and replay')
  const strikeButton = p.locator('.strike:enabled')
  await strikeButton.waitFor({ timeout: 12000 })
  const hit = p.waitForResponse(
    (r) =>
      r.url().endsWith('/api/demo') &&
      r.request().method() === 'POST' &&
      r.request().postDataJSON().Kind === 'strike',
  )
  await p.keyboard.press('e')
  const afterStrike = await (await hit).json()
  assert.equal(afterStrike.Floor.Self.Kills, 1)
  assert.equal(afterStrike.Floor.Profit, 0)
  assert.equal(afterStrike.Wallet.Cash, 1000000)
  const sneak = await h.newPage(1366, 768)
  await sneak.goto(url)
  await btn(sneak, '2 号').click()
  const demoState = async () => (await sneak.request.get(url + 'api/demo')).json()
  const liquidate = btn(sneak, /^卖出.+\d+ 股$/).first()
  await liquidate.waitFor({ timeout: 14000 })
  await shot(sneak, 'raid')
  await liquidate.click()
  await until(async () => (await demoState()).Floor.Self.Raided[1], 'opposing desk')
  assert.equal((await demoState()).Wallet.Cash, 1000000)
  await sneak.keyboard.press('b')
  await btn(sneak, '黄金兑换').waitFor()
  await btn(sneak, '关闭').click()
  await btn(sneak, '放大').click()
  await btn(sneak, '还原').click()
  await btn(sneak, '4 号').click()
  await btn(sneak, '停止移动').waitFor()
  await sneak.keyboard.press('Space')
  await until(async () => !(await demoState()).Floor.Self.Path?.length, 'stop walking')
  console.log('PASS timed stealth, forced stock sale, shortcuts, zoom and stop')
  const guests = []
  for (let i = 0; i < 8; i++) {
    const g = await h.newPage(i === 0 ? 390 : 1280, i === 0 ? 844 : 720)
    guests.push(g)
    await g.goto(url + 'register')
    await g.getByLabel('用户名').fill('同事' + (i + 1))
    await g.getByLabel('密码', { exact: true }).fill('test-password-42')
    await g.getByLabel('确认密码').fill('test-password-42')
    if (i === 0) await shot(g, 'register')
    await btn(g, '注册并进入').click()
    await btn(g, '准备就绪').click()
    await btn(g, '取消准备').waitFor()
    assert.equal((await h.state(g)).Me, i)
  }
  const [first, second] = guests
  await first.reload()
  await first.getByText(/8 \/ 8 已准备/).waitFor()
  await btn(first, '开始比赛').click()
  await btn(first, '2 号').click()
  await Promise.all(guests.map((g) => btn(g, '炒股').waitFor()))
  await btn(first, '炒股').click()
  await btn(second, '炒股').click()
  await first.locator('#amount').fill('22')
  await btn(second, '买入英特尔').click()
  await until(async () => (await h.state(first)).Seats[1].Equity === 999960, 'second buy')
  await btn(second, '关闭').click()
  await btn(second, /结束本轮/).click()
  await btn(second, '撤回确认').click()
  await btn(second, /结束本轮/).waitFor()
  assert.equal(await second.locator('.terminal').count(), 8)
  assert.equal(await second.locator('.operator').count(), 8)
  await until(
    async () => (await first.locator('.slot-1 .identity span').first().innerText()) === '$9,999.60',
    'multiplayer sync',
  )
  assert.equal(await first.locator('#amount').inputValue(), '22')
  await btn(first, '买入英特尔').click()
  await until(async () => (await h.state(first)).Wallet.Held[0] === 22, 'first buy')
  await btn(first, '关闭').click()
  // A 10-share position exposes only the three shares that can be sold.
  await btn(first, '卖出英特尔 3 股').click({ timeout: 12000 })
  await until(async () => (await h.state(first)).Floor.Self.Raided[1], 'multiplayer raid')
  const victim = (await h.state(second)).Wallet
  assert.equal(victim.Held[0], 7)
  assert.equal(victim.Cash, 971948)
  assert.equal(victim.Fills[0].Forced, true)
  await btn(second, '成交').click()
  await second.getByText(/被卖出 3 股/).waitFor()
  await btn(second, '关闭').click()
  assert.equal(await first.evaluate(() => document.documentElement.scrollWidth), 390)
  await shot(first, 'office-phone')
  await guests[6].setViewportSize({ width: 1366, height: 768 })
  await shot(guests[6], 'office')
  const extra = guests[7]
  await btn(extra, '炒股').click()
  await btn(extra, '3×').click()
  await btn(extra, '全部').click()
  assert.equal(await extra.locator('#amount').inputValue(), '300')
  await shot(extra, 'leverage')
  await extra.setViewportSize({ width: 390, height: 844 })
  await shot(extra, 'leverage-phone')
  await btn(extra, '买入英特尔').click()
  await until(async () => (await h.state(extra)).Wallet.Loans[0] === 800000, 'borrowed principal')
  const orderBook = await h.state(extra)
  assert.equal(orderBook.Wallet.Cash, 598800)
  assert.equal(orderBook.Seats[7].Equity, 998800)
  await until(() => btn(extra, '2×').isDisabled(), 'browser received the leveraged position')
  await btn(extra, '卖出').click()
  await extra.locator('#amount').fill('150')
  await btn(extra, '卖出英特尔').click()
  await until(async () => (await h.state(extra)).Wallet.Loans[0] === 400000, 'repayment')
  await btn(extra, '黄金兑换').click()
  assert.equal(await extra.locator('.leverage').count(), 0)
  await btn(extra, '关闭').click()
  await btn(extra, '持仓').click()
  await extra.getByText('待还 $4,000.00').waitFor()
  await shot(extra, 'position')
  await btn(extra, '关闭').click()
  console.log('PASS 8th player 3x buy, net equity, partial repayment and unleveraged gold')
  console.log('PASS two live players, correct net proceeds, forced sale marked on recipient')
  for (const g of guests) {
    const response = g.waitForResponse(
      (r) => r.url().endsWith('/api/order') && r.request().postDataJSON().Kind === 'confirm',
    )
    await btn(g, /结束本轮/).click()
    assert.ok((await response).ok())
  }
  assert.equal((await h.state(first)).Step, 1)
  await first.reload()
  await btn(first, '持仓').click()
  await first.getByText('22 股', { exact: true }).last().waitFor()
  await btn(first, '关闭').click()
  const admin = await h.newPage(1280, 900)
  assert.equal((await first.request.get(url + 'admin')).status(), 404)
  assert.equal((await first.request.get(url + 'api/admin/accounts')).status(), 404)
  assert.equal(await first.getByRole('link', { name: '账号管理' }).getAttribute('href'), h.adminURL())
  await admin.goto(h.adminURL())
  await admin.getByLabel('管理密码', { exact: true }).fill('temporary-admin-123')
  await admin.getByLabel('确认管理密码').fill('temporary-admin-123')
  await btn(admin, '设置并进入管理页').click()
  await btn(admin, '退出管理').click()
  assert.equal(await admin.getByLabel('管理员账号').inputValue(), 'admin')
  await admin.getByLabel('管理密码', { exact: true }).fill('temporary-admin-123')
  await btn(admin, '进入管理页').click()
  await btn(admin, '暂停注册').click()
  assert.equal(await admin.locator('.account').count(), 8)
  await btn(admin, '确认暂停注册').click()
  await btn(admin, '开放注册').waitFor()
  await shot(admin, 'admin')
  await admin.locator('.account').last().getByRole('button').click()
  await btn(admin, '强制下线').click()
  await btn(admin, '确认强制下线').click()
  await guests[7].waitForURL('**/login', { timeout: 8000 })
  await guests[7].getByLabel('用户名').fill('同事8')
  await guests[7].getByLabel('密码', { exact: true }).fill('test-password-42')
  await btn(guests[7], '登录并进入').click()
  await btn(guests[7], '炒股').waitFor()
  console.log(
    'PASS eight accounts, presence, quote sync, confirmation, private admin, forced logout and login',
  )
  assert.deepEqual(
    h.errors.filter((m) => !m.includes('401')),
    [],
  )
} catch (err) {
  console.error('Browser messages', h.errors.slice(-8))
  throw err
} finally {
  await h.cleanup()
}
