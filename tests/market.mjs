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
  assert.equal(await p.locator('.seat').count(), 4)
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
        () => document.querySelector('.seat-3 strong').getBoundingClientRect().bottom <= innerHeight,
      ),
    )
    await shot(p, 'table-' + width)
  }
  await p.setViewportSize({ width: 1366, height: 768 })
  await btn(p, '规则').click()
  await btn(p, '关闭').click()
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
  await btn(p, '星河科技').click()
  await btn(p, '买入').click()
  await amount.fill('101')
  assert.equal(await btn(p, '买入星河科技').isDisabled(), true)
  await amount.fill('10')
  await btn(p, '买入星河科技').click()
  await until(async () => (await cash.innerText()) === '$9,599.60', 'buy')
  await btn(p, '持仓').click()
  await p.locator('.holding').click()
  await btn(p, '卖出').click()
  await btn(p, '卖出星河科技').click()
  await until(async () => (await cash.innerText()) === '$9,999.20', 'sell')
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
      assert.equal(await cash.innerText(), '$10,000.00')
    }
  }
  await shot(p, 'score')
  await btn(p, '返回交易桌').click()
  await btn(p, '再来一场').click()
  await btn(p, '提前揭晓').waitFor()
  console.log('PASS monochrome layouts, practice, gold, stock caps, settlement and replay')
  const guests = []
  for (let i = 0; i < 4; i++) {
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
  await first.getByText(/4 \/ 4 已准备/).waitFor()
  await btn(first, '开始比赛').click()
  await Promise.all(guests.map((g) => btn(g, '买入星河科技').waitFor()))
  await first.locator('#amount').fill('22')
  await btn(second, '买入星河科技').click()
  await until(async () => (await h.state(first)).Seats[1].Equity === 999960, 'second buy')
  await btn(second, /结束本轮/).click()
  await btn(second, '撤回确认').click()
  await btn(second, /结束本轮/).waitFor()
  await shot(first, 'office-phone')
  await shot(second, 'office')
  await until(
    async () => (await first.locator('.seat-1 strong').innerText()) === '$9,999.60',
    'multiplayer sync',
  )
  assert.equal(await first.locator('#amount').inputValue(), '22')
  await btn(first, '买入星河科技').click()
  await until(async () => (await h.state(first)).Wallet.Held[0] === 22, 'first buy')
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
  const admin = await h.newPage()
  assert.equal((await first.request.get(url + 'admin')).status(), 404)
  assert.equal((await first.request.get(url + 'api/admin/accounts')).status(), 404)
  await admin.goto(h.adminURL())
  await admin.getByLabel('管理密码', { exact: true }).fill('temporary-admin-123')
  await admin.getByLabel('确认管理密码').fill('temporary-admin-123')
  await btn(admin, '设置并进入管理页').click()
  await btn(admin, '暂停注册').click()
  await btn(admin, '确认暂停注册').click()
  await btn(admin, '开放注册').waitFor()
  await shot(admin, 'admin')
  await admin.locator('.account').last().getByRole('button').click()
  await btn(admin, '强制下线').click()
  await btn(admin, '确认强制下线').click()
  await guests[3].waitForURL('**/login', { timeout: 8000 })
  await guests[3].getByLabel('用户名').fill('同事4')
  await guests[3].getByLabel('密码', { exact: true }).fill('test-password-42')
  await btn(guests[3], '登录并进入').click()
  await btn(guests[3], '买入星河科技').waitFor()
  console.log(
    'PASS four accounts, presence, quote sync, confirmation, private admin, forced logout and login',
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
