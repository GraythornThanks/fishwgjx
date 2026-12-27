import {
  type State,
  type Site,
  dist,
  duration,
  emptyMine,
  incomingAttacks,
  incomingSignals,
  signalLabels,
  sum,
} from './game'
export interface Suggestion {
  key: string
  title: string
  detail: string
  icon: string
  go: string
  site?: Site
  urgent?: boolean
}
// Recommendations only link to controls. A reordered list must never turn
// a tap into an order or replace a trip the player has already started.
export function agenda(v: State, unread: boolean): Suggestion[] {
  const p = v.Me
  const items: Suggestion[] = []
  const add = (
    key: string,
    icon: string,
    title: string,
    detail: string,
    go: string,
    site?: Site,
    urgent = false,
  ) => {
    items.push({ key, icon, title, detail, go, site, urgent })
  }
  const rest = (n: number) => duration(n / v.Speed)
  const attacks = incomingAttacks(v)
  const raid = v.Frontier.Siege
  const aid = v.Alerts?.find((a) => a.Ready)
  if (raid || attacks.length) {
    const contact = raid?.March || attacks[0].m
    add(
      'defense',
      'tower',
      raid ? '赤蚀军团来袭' : attacks.length + ' 路部队来袭',
      contact.Arrive > v.War
        ? rest(contact.Arrive - v.War) + ' 后接敌 · 已安排自动防守'
        : '正在交火 · 可调整驻防战术',
      'front',
      undefined,
      true,
    )
  }
  if (aid)
    add(
      'aid',
      'army',
      '盟友请求增援',
      v.Peers[aid.Defender].Name + ' · 还可派兵 ' + rest(aid.Deadline - v.War),
      'front',
      undefined,
      true,
    )
  if (unread && p.Report) {
    const d = p.Report.Changes
    const gains = p.Report.After - p.Report.Before
    add(
      'report',
      'logs',
      '查看离线简报',
      '金属 ' +
        (gains > 0 ? '+' : '') +
        gains +
        (d.Overflow ? ' · 仓满溢出 ' + d.Overflow : ' · 完成任务 ' + sum(d.Completed) + ' 项'),
      'report',
    )
  }
  const notes = incomingSignals(v)
  if (notes.length) {
    const first = notes[0]
    add(
      'signals',
      'locate',
      notes.length + ' 条协作标记',
      v.Peers[first.From].Name + ' · ' + signalLabels[first.Kind] + ' · 查看不会派兵',
      'signals',
    )
  }
  if (emptyMine(v)) add('mine', 'mine', '建造第二座采矿站', '免费 · 每小时多产 8 金属', 'mine')
  const b = v.Blocker
  if (b) {
    const job = (b.Lane === 2 ? v.Train : v.Quotes)[b.Index].Name
    if (b.Kind === 'hq') add('hq', 'hq', '先升级指挥中心', job + '正在等前置等级，建筑托管已关闭', 'upgrade')
    if (b.Kind === 'reserve')
      add(
        'reserve',
        'metal',
        '调整托管保留额',
        job + '无法自动开工 · 保留额需降至 ' + b.Limit + ' 或更低',
        'plan',
      )
    if (b.Kind === 'capacity')
      add('capacity', 'barracks', '补兵目标受限', '兵营已满，可启用自动改训或调整目标', 'plan')
    if (b.Kind === 'guard')
      add('guard', 'army', '驻防与补兵冲突', '按当前配置还需 ' + b.Limit + ' 个兵位，可调整驻防', 'formation')
  }
  const canUpgrade = (i: number) =>
    !p.Jobs[i] &&
    !p.Queues[i]?.length &&
    !p.Auto[i] &&
    v.Quotes.slice(i * 3, i * 3 + 3).some((q) => !q.Reason)
  const lane = canUpgrade(0) ? 0 : canUpgrade(1) ? 1 : -1
  if (!b && v.Gap > 0 && lane >= 0) {
    add(
      'catchup',
      'upgrade',
      '使用追赶优惠',
      p.Aid
        ? '还有 ' + p.Aid + ' 份补助 · 落后升级可免费'
        : '当前费用与工期减免 ' + Math.min(50, v.Gap * 5) + '% · 可手动排队',
      lane ? 'research' : 'upgrade',
    )
  }
  if (!p.Special)
    add('special', 'research', '选择阵营专精', '开采、突击或坚守 · 指挥中心内免费选择', 'special')
  if (!b && !v.Gap && lane >= 0)
    add(
      'jobs',
      lane ? 'research' : 'upgrade',
      lane ? '科研队列空闲' : '建筑队列空闲',
      '有可升级的项目 · 可手动安排或开启托管',
      lane ? 'research' : 'upgrade',
    )
  if (p.March && !attacks.length && !raid)
    add('front', 'army', '查看出征部队', rest(p.March.End - v.War) + ' 后结束 · 离线继续执行', 'front')
  const mobile = !v.Duel?.Fight && !p.Route?.length && !p.March?.Pilot && p.PilotRepair <= v.Time
  const free = !p.March && p.AP > 0 && sum(p.Troops) > 0
  const budget = Math.min(144 - p.Bonus, 24000 - p.Metal)
  const ruin = v.Sites.find((s) => s.Kind === 'ruin' && !s.Inspected[p.ID] && (s.Area || 0) === v.Area)
  if (mobile && ruin && budget > 0)
    add(
      'ruin-' + ruin.ID,
      'ruin',
      '探索' + ruin.Name,
      '距离 ' + dist(p.Mech, ruin) + ' 格 · 可派机甲自动搜寻一次',
      'site',
      ruin,
    )
  if (p.Metal === 24000 && (v.Beacon >= 4 || p.Donations >= 2))
    add('full', 'metal', '金属仓库已满', '每小时产量 ' + v.Rate + ' · 可调整训练或改训计划', 'army')
  if (free && !v.Land) {
    const relay = v.Sites.find((s) => s.Kind === 'relay' && s.Owner < 0 && !s.Area)
    if (relay)
      add(
        'relay-' + relay.ID,
        'relay',
        '查看中立' + relay.Name,
        '守方为野外部队 · 编队后可先预演',
        'site',
        relay,
      )
  }
  const missing = [v.Spotlight.ID, v.Operation.Site, v.NextSpotlight.ID].filter(
    (id) => !v.Sites.some((s) => s.ID === id),
  )
  if (mobile && missing.length)
    add('recon', 'explore', '安排机甲巡察', missing.length + ' 处公开信号未侦察 · 离线继续', 'recon')
  const target = v.Sites.find((s) => s.ID === v.Spotlight.ID)
  if (target && target.Owner !== p.ID && free && v.Land > 0)
    add('focus-' + target.ID, 'relay', '查看本周焦点', target.Name + ' · 同分看完整持有小时', 'site', target)
  if (free && !v.Operation.Cleared[p.ID] && v.Sites.some((s) => s.ID === v.Operation.Site)) {
    add(
      'joint',
      'beacon',
      '参加联合行动',
      v.Operation.Count + ' / 4 引擎已击破 · 分头出征也能协作',
      'operation',
    )
  }
  if (p.Donations < 2 && v.Beacon < 4 && p.Metal >= 300)
    add(
      'beacon',
      'beacon',
      '协作修复信标',
      (p.Metal === 24000 ? '仓满 · ' : '') + '已筹集 ' + v.Beacon + ' / 4 份 · 每份 300 金属',
      'beacon',
    )
  const land = v.Islands.find((i) => i.Level <= v.Level && !i.Visited)
  if (mobile && land) add('atlas', 'landing', '探索' + land.Name, '已开放航线，首次登陆可继续勘探', 'atlas')
  if (!items.length)
    add(
      'records',
      'roster',
      '查看本周排名',
      p.Score + ' 荣誉 · 焦点持有 ' + p.FocusHours + ' 小时',
      'records',
    )
  return items.slice(0, 5)
}
