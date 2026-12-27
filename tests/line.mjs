import assert from 'node:assert/strict'
import { sandbox, btn, until, shot } from './harness.mjs'
const h = await sandbox()
try {
  h.seed('line')
  const url = await h.start('-speed', '32')
  const p = await h.newPage(320, 280, { hasTouch: true })
  const other = await h.newPage(480, 320)
  await h.login(p)
  await h.login(other, 2)
  const tap = async (name) => btn(p, name).tap()
  const v = await h.state(p)
  assert.equal(v.GuardLimit, 12)
  assert.equal(v.HomeGuardLimit, 8)
  await tap('队列')
  await tap('训练')
  await tap(/编队与改训/)
  await p.getByText(/当前前线最多 12 台，家园最多 8 台/).waitFor()
  await shot(p, 'line-small')
  for (const [i, { Name }] of v.Train.entries()) {
    for (let n = 0; n < v.Me.Troops[i]; n++) await tap('增加' + Name)
  }
  assert.ok(await btn(p, '增加重型坦克').isDisabled())
  await tap('保存驻防偏好')
  await until(
    async () => (await h.state(p)).Me.Formation.Guard.reduce((a, b) => a + b) === 12,
    'guard preference',
  )
  await tap('关闭')
  await tap('更多')
  await tap('战报')
  await tap(/基地防御/)
  await btn(p, /调整驻防编队.*8 \/ 8/).waitFor()
  await tap('关闭')
  assert.equal((await h.state(other)).Peers[0].Garrison, undefined)
  await h.command(other, { Kind: 'dispatch', ID: 3, Force: (await h.state(other)).Me.Troops, Confirm: true })
  await p.locator('.alerts .danger').tap()
  await p.getByText(/本线最多 12 台/).waitFor()
  await shot(p, 'line-attack')
  await p.goto('about:blank')
  await until(
    async () => (await h.state(other)).Fights[1]?.Units.filter((u) => u.Owner === 0).length === 12,
    'defender assembled while away',
    26000,
  )
  await until(async () => !(await h.state(other)).Me.March, 'skirmish done')
  await p.goto(url)
  await p.locator('.autoTop').waitFor()
  const after = await h.state(p)
  assert.equal(after.Me.Totals.Defended, 1)
  assert.equal(after.Sites.find((s) => s.ID === 3).Owner, 0)
  assert.deepEqual(after.Me.Formation.Guard, v.Me.Troops)
  assert.equal(after.Population, v.Population)
  assert.deepEqual(h.errors, [])
  console.log(
    'PASS: 12-unit preference in a 320px window, separate 8-unit home limit, offline muster and successful defense',
  )
} finally {
  await h.cleanup()
}
