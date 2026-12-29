export interface Point {
  X: number
  Y: number
}
export interface Building extends Point {
  RepairUntil?: number
  ID: number
  Kind: string
  Dir: number
  Zone: number
  Paid: number
}
export interface Spotlight extends Point {
  ID: number
  Name: string
}
export interface Site extends Point {
  Relic?: 'tunnel' | 'sensor'
  Area?: number
  Facility?: string
  Infested?: boolean
  Honor?: number
  HeldSince: number
  ID: number
  Kind: string
  Name: string
  Owner: number
  Ready: number
  Inspected: boolean[]
}
export interface Island {
  ID: number
  Level: number
  OpenedAt: number
  Owned: number
  Name: string
  Facility: string
  Landmark: string
  Effect: string
  Landing: Point
  Visited: boolean
}
export interface Bounds extends Point {
  Width: number
}
export interface VisionZone extends Point {
  Area: number
  Radius: number
  Square?: boolean
}
export interface MapData {
  Ranges: { home: number; outpost: number; radar: number; tower: number }
  Regions: Bounds[]
  Ground: string[]
  Catalog: Record<string, { Name: string; Size: number; Price: number }>
  Strength: number[]
}
export interface Battery extends Point {
  First: number
  Shots: number
  At: number[]
}
export interface Round {
  HP: number[]
  Alive: number[]
  Damage: number[]
  Tactic: number[]
}
export interface Fighter {
  Role: number
  Side: number
  Owner: number
  X: number
  HP: number
  MaxHP: number
}
export interface Combat {
  Units: Fighter[]
  Orders: number[]
  Summary: Round[]
  Shots: { From: number; To: number; Damage: number }[] | null
  Round: number
}
export interface BattleRecord {
  AvoidFire?: boolean
  Draw?: boolean
  ReplayID?: number
  Flank?: boolean
  Pilot: boolean
  PilotDown: boolean
  Time: number
  Enemy: number
  Kind: string
  At: Point
  Travel: number
  Damage?: number
  FirstShot: number
  Towers: number
  Salvos: number
  Bridges: number
  Breaches: number
  Won: boolean
  Defense: boolean
  Assisted: boolean
  Troops: number[]
  Damaged: number[]
  Loot: number
  Rounds: Round[]
}
export interface Support {
  Owner: number
  Start: number
  Arrive: number
  Force: number[]
  Route: Point[] | null
}
export interface AidAlert {
  Attacker: number
  Defender: number
  Target: number
  At: Point
  Arrive: number
  End: number
  Deadline: number
  Ready: boolean
  Reason: string
  Plan: Support | null
}
export interface March {
  AvoidFire?: boolean
  Exchange?: number
  Flank?: boolean
  Operation?: number
  Threat?: number
  Infested?: boolean
  Pilot: boolean
  Support: Support | null
  TargetAt: Point
  Times: number[]
  Tactic: number
  Batteries: Battery[] | null
  Bridges: number
  Breaches: number
  Hits: { At: number; Battery: number; Target: number; Damage: number }[] | null
  Kind: string
  Target: number
  Enemy: number
  Start: number
  Arrive: number
  End: number
  Route: Point[]
  Force: number[]
  Power: number
  Resist: number
}
interface Task {
  Replaced?: number
  Index: number
  Start: number
  End: number
}
export interface Ledger {
  ResearchSeconds: number
  Repelled: number
  Breached: number
  SignalParts: number
  PilotFights: number
  PilotLosses: number
  Assists: number
  Mined: number
  Overflow: number
  Loot: number
  Refunded: number
  Built: number
  Donated: number
  Spent: number[]
  Completed: number[]
  Refits: number
  JointWins: number
  Repaired: number
  Discoveries: number
  Victories: number
  Defeats: number
  Defended: number
  Captured: number
  Lost: number
  AidGranted: number
  AidUsed: number
  Honor: number
}
export const specialties = ['未选', '开采', '突击', '坚守']
export interface Bulletin {
  NewSpecial?: number
  From: number
  Until: number
  Paused: number
  Before: number
  After: number
  InitialLevel: number
  FinalLevel: number
  Changes: Ledger
}
interface Player {
  LastExpansion: number
  ExchangeAt: number
  HonorToday: { Prior?: number; Points: number[] }
  TitleID: number
  Daily: number
  Scan: Point
  ScanAt: number
  ScanUntil: number
  PilotRepair: number
  Mission: string
  Waypoints?: Point[]
  RecallAt: number
  NoPactUntil: number
  Guarding: number[]
  DefenseOrder: number
  Battles: BattleRecord[] | null
  Totals: Ledger
  Report: Bulletin | null
  PendingRefund: number
  PatrolLimit: number
  Runs: number
  SearchTarget: number
  ID: number
  Name: string
  Home: Point
  Mech: Point
  Veins: Point[]
  Buildings: Building[]
  Seen: string
  Route: Point[] | null
  Metal: number
  AP: number
  Lv: number[]
  Jobs: (Task | null)[]
  Queues: (number[] | null)[]
  Auto: boolean[]
  AutoPatrol: boolean
  AutoRefit: boolean
  Formation: { Guard: number[]; Field: number[]; Tactic: number; Patrol: boolean }
  Reserve: number
  Focus: number
  Special: number
  NextSpecial: number
  SpecialAt: number
  Troops: number[]
  Repairing: number[]
  Repaired: number[]
  TrainGoal: number[]
  March: March | null
  Joined: number
  AutoAt: number
  TruceAt: number
  Bonus: number
  Blueprint: Building[] | null
  ResearchLead: number
  Layouts: (Building[] | null)[]
  LayoutRev: number[]
  Shield: number
  LastRaid: number
  Cooldown: number[]
  Aid: number
  Score: number
  FocusHours: number
  Donations: number
  Discoveries: number
  Logs: { Time: number; Text: string }[]
  Seq: number
}
interface Quote {
  Saved?: number
  Name: string
  Cost: number
  Duration: number
  Reason: string
}
export interface Peer {
  CanInvite?: boolean
  InviteAt?: number
  Title: string
  ID: number
  Name: string
  Power: number
  Score: number
  FocusHours: number
  Shield: number
  Protected: boolean
  Online: boolean
  Claimed: boolean
  Home: Point | null
  Mech: Point | null
  Buildings: Building[] | null
  Incoming: March | null
}
export interface Siege {
  March: March
  Fight: Combat | null
}
export const signalLabels = {
  meet: '在此会合',
  scout: '协助侦察',
  watch: '注意此处',
  beacon: '修复信标',
  carrier: '合击母舰',
}
export interface Signal {
  ID: number
  From: number
  To: number
  At: Point
  Kind: keyof typeof signalLabels
  Until: number
  Ack: boolean[]
}
export const incomingSignals = (v: State) =>
  (v.Signals || []).filter((m) => m.From !== v.Me.ID && !m.Ack[v.Me.ID])
export interface State {
  Signals: Signal[] | null
  SignalAt: number
  HomePlans: { Rev: number; SavedAt: number; Count: number }[]
  Duel: {
    ID: number
    Host: number
    Guest: number
    Next: number
    Size: number
    Force?: number[]
    Tactic?: number
    Fight: Combat | null
  } | null
  InField: boolean
  Sight: VisionZone[]
  Blocker: {
    Kind: 'hq' | 'reserve' | 'capacity' | 'guard'
    Lane: number
    Index: number
    Limit?: number
  } | null
  Spotlight: Spotlight
  NextSpotlight: Spotlight
  ExpansionAt: number
  Leader: number
  Operation: {
    Number: number
    Ends: number
    Count: number
    Variant: number
    Site: number
    At: Point
    Escort: number[]
    Cleared: boolean[]
    QuietUntil: number
  }
  Area: number
  Islands: Island[]
  Frontier: { Strength: number; ChallengeAt: number; Siege: Siege | null }
  NextHonor: number
  TravelTime: number
  Alerts: AidAlert[] | null
  Fights: (Combat | null)[]
  LaneStatus: string[]
  PatrolStatus: string
  Boot: string
  Paused: boolean
  BackupWarning: boolean
  Me: Player
  Rev: number
  Time: number
  War: number
  Level: number
  Speed: number
  Rate: number
  Gap: number
  Development: {
    Median: number
    Target: number
    Pending: number
    Discount: number
    AidAt: number
    Checks: { At: number; Need: number }[] | null
  }
  Land: number
  Population: number
  Capacity: number
  GuardSlots: number
  HomeGuardLimit: number
  GuardLimit: number
  Garrison: number[]
  Beacon: number
  Buff: number
  Ally: number
  AlliedUntil: number
  PactAt: number
  Quotes: Quote[]
  Train: Quote[]
  Peers: Peer[]
  Sites: Site[]
}
export function incomingAttacks(v: State) {
  return v.Peers.flatMap((peer) =>
    peer.Incoming
      ? [
          {
            m: peer.Incoming,
            seat: peer.ID,
            defending: true,
            fight: v.Fights[peer.ID],
          },
        ]
      : [],
  ).sort((a, b) => a.m.Arrive - b.m.Arrive)
}
export interface CameraState {
  center: Point
  zoom: number
  tracking: boolean
}
export interface Draft {
  kind: string
  id: number
  dir: number
  at: Point | null
  to: Point | null
}
export const siteArt = (s: Site, seat: number) =>
  s.Relic && s.Inspected[seat] ? (s.Relic === 'sensor' ? 'radar' : 'tunnel') : s.Facility || s.Kind
export const point = (X: number, Y: number) => ({ X, Y })
export const dist = (a: Point, b: Point) => Math.max(Math.abs(a.X - b.X), Math.abs(a.Y - b.Y))
export const clamp = (n: number, l: number, h: number) => Math.max(l, Math.min(h, n))
export const sum = (xs: number[]) => xs.reduce((a, b) => a + b, 0)
export const occupied = (a: Point, b: Point, n: number) =>
  a.X >= b.X && a.Y >= b.Y && a.X < b.X + n && a.Y < b.Y + n
export const colors = ['#6ce9ed', '#ff8871', '#cea0ff', '#ffcf64']
export const policies = ['均衡', '经济', '军事']
export const phases = ['清晨', '白昼', '黄昏', '夜晚']
export const phase = (t: number) => (t % 3600 < 300 ? 0 : t % 3600 < 2400 ? 1 : t % 3600 < 2700 ? 2 : 3)
export const direction = ['南', '西', '北', '东']
export function duration(seconds: number) {
  const s = Math.max(0, Math.ceil(seconds))
  if (s < 60) return s + '秒'
  if (s < 3600) return Math.floor(s / 60) + '分' + (s % 60 ? (s % 60) + '秒' : '')
  return Math.floor(s / 3600) + '时' + (s % 3600 >= 60 ? Math.floor((s % 3600) / 60) + '分' : '')
}
export function clock(t: number) {
  return [Math.floor(t / 3600) % 24, Math.floor(t / 60) % 60].map((n) => String(n).padStart(2, '0')).join(':')
}
export const emptyMine = (v: State) =>
  v.Me.Veins.find((at) => !v.Me.Buildings.some((b) => b.Kind === 'mine' && !dist(b, at)))
export const hint: Record<string, string> = {
  hq: '指挥中心决定建筑和科技的等级上限。升级与科研可同时进行，阵营专精在科研中选择。',
  mine: '矿脉自动生产金属。第二站每小时额外提供 8 金属，两站共享等级。',
  barracks: '训练部队。2 级可在前线调集最多 12 台驻军。每升一级增加 2 个兵位，训练加速 6%，最高 40%。',
  tower: '拦截 5 格内经过的敌军。覆盖路线越长，开火越早，最多 2 座参战，每座最多拦截 3 次。',
  wall: '拖动或点选两端连建。前线围墙会迫使敌军绕道或花时间破墙，攻方火炮能加快破墙。',
  gate: '只允许己方单位通过，可与围墙免费互换。',
  radar: '点亮附近区域，可探测 10 格内的敌方建筑和机甲。',
  repair: '全军并行维修耗时从 2 小时缩短到 90 分钟，建造多座不重复加速。',
  outpost: '在探索过的空地扩张 6 格领地。距各基地至少 14 格，距其他前哨至少 13 格。',
}
