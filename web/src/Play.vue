<script setup lang="ts">
import { computed, onMounted, onBeforeUnmount, ref, nextTick, watch } from 'vue'
import Icon from './Icon.vue'
import Briefing from './Briefing.vue'
import WorldProgress from './WorldProgress.vue'
import { agenda, type Suggestion } from './agenda'
import Field from './Field.vue'
import { layers, overlay, inspectTile, type Layer } from './layers'
import Relic from './Relic.vue'
import Layouts from './Layouts.vue'
import HomePlans from './HomePlans.vue'
import Operation from './Operation.vue'
import Roster from './Roster.vue'
import Deployment from './Deployment.vue'
import { expansionBlock, organizing, remaining } from './expansion'
import Front from './Front.vue'
import Replay from './Replay.vue'
import Duel from './Duel.vue'
import Signals from './Signals.vue'
import Defense from './Defense.vue'
import Atlas from './Atlas.vue'
import Chart from './Chart.vue'
import Recon from './Recon.vue'
import Pact from './Pact.vue'
import Records from './Records.vue'
import Honor from './Honor.vue'
import Spotlight from './Spotlight.vue'
import Special from './Special.vue'
import { abilities } from './units'
import { usePreview } from './preview'
import Report from './Report.vue'
import Steward from './Steward.vue'
import {
  type MapData,
  type BattleRecord,
  type State,
  type March,
  type Draft,
  type CameraState,
  type Point,
  type Site,
  type Building,
  type Peer,
  colors,
  clock,
  duration,
  dist,
  point,
  occupied,
  emptyMine,
  incomingAttacks,
  incomingSignals,
  siteArt,
  hint,
  phase,
  phases,
  policies,
  direction,
} from './game'
defineEmits<{ logout: [] }>()
const props = defineProps<{
  username: string
  v: State
  map: MapData
  live: boolean
  notice: string
  send: (cmd: Record<string, unknown>) => Promise<boolean>
  flash: (s: string) => void
}>()
const me = computed(() => props.v.Me),
  openMine = computed(() => emptyMine(props.v))
const reportKey = 'wgjx:report:' + props.v.Me.ID
const readUntil = ref(0)
try {
  readUntil.value = Number(localStorage.getItem(reportKey)) || 0
} catch {
  /* Browser storage is optional. */
}
const unread = computed(() => me.value.Report && me.value.Report.Until !== readUntil.value)
const headline = computed(() => {
  const r = me.value.Report
  if (!r) return ''
  const delta = r.After - r.Before
  return '离线简报 · 金属 ' + (delta > 0 ? '+' : '') + delta.toLocaleString('en-US')
})
const managed = computed(() => me.value.Auto.some(Boolean) || me.value.AutoPatrol)
const duelTarget = ref(-1)
const signalDraft = ref<Point>()
function openSignals(at?: Point) {
  show('signals')
  if (at) signalDraft.value = point(at.X, at.Y)
}
function signalChart(at?: Point) {
  show('chart')
  if (at) chartCenter = at
}
function openBeacon() {
  show('roster')
  nextTick(() => panel.value?.querySelector('.beaconHead')?.scrollIntoView({ block: 'start' }))
}
const duelNotice = computed(() => {
  const d = props.v.Duel
  return d
    ? (d.Fight ? '野外约战中' : d.Guest === me.value.ID ? '收到约战邀请' : '约战待应答') +
        ' · ' +
        rest(d.Next - props.v.War)
    : ''
})
function openDuel(id = -1) {
  duelTarget.value = id
  show('duel')
}
const busyPilot = computed(() =>
  props.v.Duel?.Fight
    ? '机甲正在野外约战'
    : me.value.March?.Pilot
      ? '机甲已在前线待命'
      : me.value.PilotRepair > props.v.Time
        ? '机甲维修中 · 剩余 ' + rest(me.value.PilotRepair - props.v.Time)
        : '',
)
const coverage = computed(() => {
  const seen = atob(me.value.Seen)
  const area = props.map.Regions.slice(0, props.v.Level - 1).reduce((s, r) => s + r.Width * r.Width, 0)
  return ((100 * seen.replaceAll('\x00', '').length) / area).toFixed(1) + '%'
})
const mission = computed(
  () =>
    (
      ({
        recon: '巡察',
        survey: '勘探',
        island: '登岛',
        scout: '侦察',
        ruin: '搜寻',
        home: '返航',
      }) as Record<string, string>
    )[me.value.Mission] || '移动',
)
const siege = computed(() => props.v.Frontier.Siege)
const attacks = computed(() => incomingAttacks(props.v))
const incoming = computed(() => attacks.value[0])
const warning = computed(() => {
  const first = incoming.value
  if (!first) return ''
  const name =
    attacks.value.length > 1 ? attacks.value.length + ' 路来袭' : props.v.Peers[first.seat].Name + ' 来袭'
  return (
    name +
    ' · ' +
    (first.m.Arrive > props.v.War
      ? rest(first.m.Arrive - props.v.War) + ' 后接敌'
      : '交战中 ' + rest(first.m.End - props.v.War))
  )
})
const assistance = computed(() => props.v.Alerts?.find((a) => a.Ready) || props.v.Alerts?.[0])
const aidText = computed(() => {
  const a = assistance.value
  if (!a) return ''
  if (a.Ready) return '盟友求援 · 还可派兵 ' + rest(a.Deadline - props.v.War)
  if (a.Plan) return '增援中 · ' + rest(a.End - props.v.War)
  return '盟友受袭 · ' + rest(a.End - props.v.War)
})
const rest = (s: number) => duration(s / props.v.Speed)
const field = ref<InstanceType<typeof Field>>()
const title: Record<string, string> = {
  build: '建造',
  upgrade: '升级',
  research: '科研',
  army: '部队',
  explore: '探索',
  auto: '托管',
  logs: '战报',
  report: '离线简报',
  roster: '四方势力',
  records: '荣誉记录',
  glance: '速览',
  more: '更多',
  brief: '今日安排',
  progress: '世界进度',
  plan: '托管',
  outlook: '托管',
  jobs: '队列',
  base: '基地管理',
  site: '野外行动',
  info: '指挥官',
  battle: '编队出征',
  front: '前线指挥',
  replay: '战斗回放',
  duel: '野外约战',
  signals: '协作标记',
  formation: '编队与改训',
  layouts: '前哨蓝图',
  homes: '家园布防方案',
  operation: '联合行动',
  defense: '基地防御',
  atlas: '外岛航线',
  chart: '战区图',
  recon: '机甲巡察',
  enemy: '前线侦察',
  beacon: '中央信标',
}
const nav = ['build', 'upgrade', 'research', 'army', 'explore', 'auto', 'logs'],
  smallNav = ['build', 'jobs', 'auto', 'more']
const construction: Record<string, string> = {
  mine: '每小时 +8 金属',
  wall: '拖动或点选两端',
  gate: '己方通行',
  tower: '保护附近据点',
  radar: '侦察周边',
  repair: '缩短全军维修时间',
  barracks: '训练速度 +10%，总加速上限 40%',
  outpost: '在野外扩张领地',
}
const lanes = ['升级', '科研', '训练'],
  icons = ['upgrade', 'research', 'army']
const slot = (lane: number, index: number) => (lane === 2 ? props.v.Train[index] : props.v.Quotes[index])
const lane = ref(0),
  tab = ref(''),
  panel = ref<HTMLElement>()
const editingQueue = ref(false)
async function changeQueue(kind: 'prioritize' | 'cancel', index: number, item: number) {
  if (editingQueue.value || me.value.Queues[lane.value]?.[index] !== item) return
  editingQueue.value = true
  try {
    await props.send({ Kind: kind, Lane: lane.value, Index: index, ID: item + 1 })
  } finally {
    editingQueue.value = false
  }
}
const selected = ref(0),
  owner = ref(0),
  siteID = ref(0),
  draft = ref<Draft | null>(null),
  marker = ref<Point | null>(null)
const selectedBuilding = computed(() =>
  (owner.value === me.value.ID ? me.value.Buildings : props.v.Peers[owner.value].Buildings)?.find(
    (b) => b.ID === selected.value,
  ),
)
const site = computed(() => props.v.Sites.find((s) => s.ID === siteID.value))
const sector = computed(() => (site.value?.Area ? props.v.Islands[site.value.Area - 1] : undefined))
const here = computed(() => (props.v.Area ? props.v.Islands[props.v.Area - 1].Name : '初始大陆'))
const discovered = computed(() =>
  props.v.Sites.filter((s) => !s.Area || s.Area === props.v.Area).sort(
    (a, b) => (b.Area || 0) - (a.Area || 0),
  ),
)
const unavailable = computed(() => {
  const s = sector.value
  const block = site.value?.Kind === 'relay' ? expansionBlock(props.v, site.value) : ''
  if (!s) return block
  const age = props.v.War - s.OpenedAt
  if (age < 86400) return '探索期 · ' + rest(86400 - age) + ' 后可争夺'
  if (age < 3 * 86400 && s.Owned && site.value?.Owner !== me.value.ID)
    return '本岛暂限一处 · ' + rest(3 * 86400 - age) + ' 后解锁'
  return block
})
const scanning = ref(false)
const inspecting = ref(false)
const layer = ref<Layer>('land')
const buildAt = ref<Point | null>(null)
const mapOverlay = computed(() => {
  const d = draft.value
  if (!inspecting.value && !d) return
  const mode = !d ? layer.value : d.kind === 'tower' ? 'fire' : d.kind === 'radar' ? 'sight' : 'land'
  return overlay(props.v, props.map, mode, d?.id)
})
const tileNote = computed(() => {
  if (!inspecting.value || !mapOverlay.value) return ''
  const at = marker.value
  return at
    ? at.X + ', ' + at.Y + ' · ' + inspectTile(mapOverlay.value, props.map, at)
    : layers[layer.value].guide
})
function toggleLayers() {
  const open = !inspecting.value
  close()
  if (open) {
    focusMode.value = false
    props.flash('')
    inspecting.value = true
  }
}
function buildingAt(at: Point) {
  for (const peer of props.v.Peers) {
    const buildings = peer.ID === me.value.ID ? me.value.Buildings : peer.Buildings
    const b = buildings?.find((b) => occupied(at, b, props.map.Catalog[b.Kind].Size))
    if (b) return { b, owner: peer.ID }
  }
}
const tileAction = computed(() => {
  const at = marker.value
  if (!at) return { name: '建造', run: () => show('build') }
  if (!mapOverlay.value || mapOverlay.value.cells[at.Y * mapOverlay.value.side + at.X] < 0)
    return { name: '未探索' }
  const target = buildingAt(at)
  if (target) return { name: '查看建筑', run: () => details(target.b, target.owner) }
  const landmark = props.v.Sites.find((s) => !dist(s, at))
  if (landmark) return { name: '查看地点', run: () => inspect(landmark) }
  if (openMine.value && occupied(at, openMine.value, 2))
    return { name: '建采矿站', run: () => startBuild('mine') }
  if (
    props.map.Ground[at.Y][at.X] !== '.' ||
    !dist(at, me.value.Mech) ||
    props.v.Peers.some((p) => p.Mech && !dist(at, p.Mech))
  )
    return { name: '不可建造' }
  return {
    name: '在此建造',
    run: () => {
      show('build')
      buildAt.value = at
    },
  }
})
function chooseTile() {
  tileAction.value.run?.()
}
function mark() {
  if (tiny.value) return props.flash('放大窗口即可选取扫描位置')
  close()
  focusMode.value = false
  scanning.value = true
}
async function scan() {
  const target = marker.value
  if (!target || submitting.value) return
  submitting.value = true
  try {
    if (await props.send({ Kind: 'scan', At: target })) close()
  } finally {
    submitting.value = false
  }
}
const focusMode = ref(false),
  tiny = ref(false),
  glance = computed(() => focusMode.value || tiny.value)
const smallPanel = ref(false)
const fullDrawer = ref(false)
// The alerts below all open the same front panel. Keep a stationary,
// separate stop button for the pilot even when a new threat appears.
const combinedFront = computed(() => {
  if (!smallPanel.value) return ''
  const parts: string[] = []
  if (siege.value) parts.push('赤蚀来袭')
  if (incoming.value) parts.push(attacks.value.length + ' 路来袭')
  if (assistance.value)
    parts.push(assistance.value.Ready ? '盟友求援' : assistance.value.Plan ? '增援中' : '盟友受袭')
  if (me.value.March) parts.push(props.v.War < me.value.March.Arrive ? '部队行军中' : '部队交战中')
  return parts.length > 1 ? parts.join(' · ') + ' ›' : ''
})
const modal = computed(() => !!tab.value && smallPanel.value)
const drawer = ref<HTMLElement>()
let opener: HTMLElement | null = null
watch([tab, smallPanel], ([page, small], [previous, wasSmall]) => {
  if (page && (!previous || (small && !wasSmall))) {
    if (!previous) opener = document.activeElement instanceof HTMLElement ? document.activeElement : null
    if (small) nextTick(() => drawer.value?.focus({ preventScroll: true }))
  } else if (!page && previous) {
    const origin = opener
    opener = null
    if (origin && wasSmall) nextTick(() => origin.isConnected && origin.focus({ preventScroll: true }))
  }
})
const scaleWindow = () => {
  smallPanel.value = matchMedia('(max-width: 740px), (max-height: 440px)').matches
  fullDrawer.value = matchMedia('(max-width: 431px)').matches
  tiny.value = innerWidth < 320 || innerHeight < 280
}
const callsign = ref('')
const plannedMarch = ref<March>()
const cost = computed(() => {
  const d = draft.value
  return !d || d.id ? 0 : props.map.Catalog[d.kind].Price * (d.at && d.to ? 1 + dist(d.at, d.to) : 1)
})
let camera: CameraState | undefined
const picking = ref(false)
function pickMode(value: boolean) {
  picking.value = value
  nextTick(() => {
    if (panel.value) panel.value.scrollTop = 0
  })
}
let chartCenter: Point | undefined
const submitting = ref(false)
const buildOrder = computed(() => {
  const d = draft.value
  if (!d?.at || glance.value || !props.live || props.v.Paused) return
  return {
    Kind: d.id ? 'relocate' : 'build',
    Item: d.kind,
    ID: d.id,
    At: d.at,
    To: d.to,
    Dir: d.dir,
    Seat: me.value.ID + 1,
  }
})
const {
  result: preview,
  failed: previewFailed,
  refresh: refreshPreview,
} = usePreview(
  buildOrder,
  computed(() => {
    const d = draft.value
    if (!d?.at) return ''
    const a = d.at,
      b = d.to || a,
      n = props.map.Catalog[d.kind].Size
    const covers = (at?: Point | null) =>
      !!at &&
      at.X >= Math.min(a.X, b.X) &&
      at.X < Math.max(a.X, b.X) + n &&
      at.Y >= Math.min(a.Y, b.Y) &&
      at.Y < Math.max(a.Y, b.Y) + n
    return JSON.stringify([
      me.value.Seq,
      me.value.Metal >= cost.value,
      covers(me.value.Mech),
      !!siege.value,
      ...props.v.Peers.map((o) => [o.Buildings, o.Incoming?.Target, covers(o.Mech)]),
    ])
  }),
)
const previewNote = computed(() => {
  const d = draft.value
  if (!d) return ''
  if (!d.at) return d.kind === 'wall' ? '拖动或点选两端' : '点击地图选址'
  if (!props.live || props.v.Paused) return '等待主机恢复'
  if (previewFailed.value) return '预检失败，请重试'
  if (!preview.value) return '正在检查选址…'
  if (!preview.value.OK) return preview.value.Reason
  if (d.kind === 'wall' && !d.id) return preview.value.Count > 1 ? preview.value.Count + ' 格' : '可再点终点'
  return '朝' + direction[d.dir] + '  ' + d.at.X + ', ' + d.at.Y
})
function close() {
  inspecting.value = false
  buildAt.value = null
  picking.value = false
  scanning.value = false
  tab.value = ''
  draft.value = null
  marker.value = null
}
function centerOn(target: 'home' | 'locate') {
  if (tiny.value) return props.flash('放大窗口即可查看地图')
  close()
  focusMode.value = false
  nextTick(() => field.value?.[target]())
}
function show(page: string) {
  if (page === 'signals') signalDraft.value = undefined
  if (page === 'chart') chartCenter = field.value?.currentCenter() || camera?.center
  props.flash('')
  close()
  if (['upgrade', 'research', 'army', 'jobs'].includes(page)) {
    lane.value = Math.max(0, icons.indexOf(page))
    page = 'jobs'
  }
  if (page === 'report' && me.value.Report) {
    readUntil.value = me.value.Report.Until
    try {
      localStorage.setItem(reportKey, String(readUntil.value))
    } catch {
      /* Still mark it as read in this tab. */
    }
  }
  if (page === 'info') callsign.value = me.value.Name
  tab.value = page
  nextTick(() => {
    if (panel.value) panel.value.scrollTop = 0
  })
}
const review = ref<BattleRecord>()
function openReplay(r: BattleRecord) {
  review.value = r
  show('replay')
}
function backToFront() {
  const id = review.value?.ReplayID
  show('front')
  nextTick(() => {
    const item = panel.value?.querySelector<HTMLDetailsElement>('[data-replay="' + id + '"]')
    if (item) {
      item.open = true
      item.scrollIntoView({ block: 'start' })
      item.querySelector('summary')?.focus({ preventScroll: true })
    }
  })
}
function startBuild(kind: string, b?: Building) {
  const at = b ? point(b.X, b.Y) : kind === 'mine' ? openMine.value : buildAt.value
  close()
  if (kind === 'mine' && !at) {
    props.flash('两片矿脉均已开采')
    return
  }
  if (at && !b) field.value?.focusAt(kind === 'mine' ? me.value.Home : at)
  draft.value = { kind, id: b?.ID || 0, dir: b?.Dir || 0, at: at || null, to: at || null }
}
function place(a: Point, b: Point) {
  const d = draft.value!
  if (d.kind === 'mine') {
    const v = me.value.Veins.find((v) => occupied(a, v, 2))
    if (v) a = b = v
  }
  if (d.kind === 'wall' && !d.id && d.at && d.to && !dist(d.at, d.to) && !dist(a, b)) {
    const head = d.at
    b = Math.abs(a.X - head.X) > Math.abs(a.Y - head.Y) ? point(a.X, head.Y) : point(head.X, a.Y)
    a = head
  }
  d.at = a
  d.to = b
}
async function confirm() {
  const order = buildOrder.value
  if (!order || submitting.value) return
  if (previewFailed.value) return refreshPreview()
  if (!preview.value?.OK) return
  submitting.value = true
  const d = draft.value
  try {
    const done = await props.send(order)
    if (done && draft.value === d) close()
    else refreshPreview()
  } finally {
    submitting.value = false
  }
}
function details(b: Building, o = me.value.ID) {
  owner.value = o
  selected.value = b.ID
  show(o === me.value.ID ? 'base' : 'enemy')
  marker.value = point(b.X, b.Y)
}
function inspect(s: Site) {
  siteID.value = s.ID
  show('site')
  marker.value = point(s.X, s.Y)
}
function tap(a: Point) {
  if (scanning.value || inspecting.value) {
    marker.value = a
    return
  }
  close()
  const self = me.value
  const targetBuilding = buildingAt(a)
  if (targetBuilding) return details(targetBuilding.b, targetBuilding.owner)
  if (openMine.value && occupied(a, openMine.value, 2)) return startBuild('mine')
  const target = props.v.Sites.find((s) => !dist(s, a) || (s.X === a.X && s.Y === a.Y + 1))
  if (target) return inspect(target)
  const contact = props.v.Peers.find((o) => o.Mech && !dist(o.Mech, a))
  if (contact) return openDuel(contact.CanInvite ? contact.ID : -1)
  if (!dist(self.Mech, a)) {
    show('explore')
    return
  }
  if (props.v.Signals?.some((m) => !dist(m.At, a))) return openSignals()
  if (busyPilot.value) return props.flash(busyPilot.value)
  props.send({ Kind: 'move', At: a })
}
async function doClose(action: Record<string, unknown>) {
  if (await props.send(action)) close()
}
function openPlans(id = 0) {
  selected.value = id
  show('layouts')
}
function depart() {
  if (tab.value === 'operation') siteID.value = props.v.Operation.Site
  if (tab.value === 'enemy') siteID.value = 0
  show('battle')
}
function visitFront(at: Point) {
  if (tiny.value) {
    props.flash('放大窗口即可查看地图')
    return
  }
  close()
  focusMode.value = false
  nextTick(() => field.value?.focusAt(at))
}
function visit(s: Site) {
  field.value?.focusAt(s)
  inspect(s)
}
async function pilot(order: Record<string, unknown>) {
  if (await props.send(order)) {
    close()
    field.value?.locate()
  }
}
function moveTo(a: Point) {
  pilot({ Kind: 'explore', At: point(a.X, a.Y) })
}
function scout(p: Peer) {
  if (p.ID === me.value.ID) return centerOn('home')
  pilot({ Kind: 'scout', Index: p.ID })
}
function switchGlance() {
  tab.value = ''
  focusMode.value = !focusMode.value
}
const suggestions = computed(() => agenda(props.v, !!unread.value))
const lead = computed(() => suggestions.value[0])
const showBulletin = computed(
  () =>
    unread.value &&
    !siege.value &&
    !incoming.value &&
    !assistance.value &&
    !props.v.Duel &&
    !me.value.Route?.length &&
    !me.value.March,
)
function goTo(a: Suggestion) {
  if (a.site) return visit(a.site)
  if (a.go === 'mine') {
    if (openMine.value && !glance.value) startBuild('mine')
    return
  }
  if (a.go === 'beacon') return openBeacon()
  if (a.go === 'special') {
    show('research')
    nextTick(() => panel.value?.querySelector('.special')?.scrollIntoView({ block: 'start' }))
    return
  }
  show(a.go)
}
function guide() {
  if (lead.value.key === 'mine') goTo(lead.value)
  else show('brief')
}
let lastKey = 0
function key(e: KeyboardEvent) {
  if (e.key === 'Escape') {
    close()
    return
  }
  if ((e.target as HTMLElement)?.tagName === 'INPUT' || e.ctrlKey || e.metaKey || e.altKey || glance.value)
    return
  const key = e.key.toLowerCase()
  if (draft.value) {
    if (key === 'r') draft.value.dir = (draft.value.dir + 1) % 4
    if (key === 'enter' && (e.target as HTMLElement).tagName !== 'BUTTON') confirm()
    return
  }
  if (tab.value || scanning.value) return
  if (key === 'h') field.value?.home()
  if (key === 'l' && !e.repeat) return toggleLayers()
  if (key === 'b') return inspecting.value ? chooseTile() : show('build')
  if (key === 'm' && !e.repeat) show('chart')
  if (key === ' ') {
    e.preventDefault()
    field.value?.locate()
  }
  if (inspecting.value) return
  const i = ['s', 'a', 'd', 'w', 'arrowdown', 'arrowleft', 'arrowright', 'arrowup'].indexOf(key)
  if (i >= 0) {
    e.preventDefault()
    if (busyPilot.value || document.hidden || (e.repeat && me.value.Mission === 'step')) return
    if (performance.now() - lastKey > 120) {
      lastKey = performance.now()
      field.value?.locate()
      props.send({ Kind: 'step', Dir: i % 4 })
    }
  }
}
onMounted(() => {
  scaleWindow()
  window.addEventListener('resize', scaleWindow)
  window.addEventListener('keydown', key)
})
onBeforeUnmount(() => {
  window.removeEventListener('resize', scaleWindow)
  window.removeEventListener('keydown', key)
})
scaleWindow()
</script>
<template>
  <main :class="{ compact: glance, placing: !!draft && !glance }" :data-seat="me.ID">
    <header :inert="modal">
      <button class="brand" @click="show('info')" title="指挥官与操作说明">
        <Icon name="mech" :size="47" /><b>星野<span>前哨</span></b>
      </button>
      <button class="metal" @click="show('info')" title="库存上限 24,000">
        <Icon name="metal" :size="29" /><strong>{{ me.Metal.toLocaleString('en-US') }}</strong
        ><em>+{{ v.Rate }}/时</em>
      </button>
      <button
        class="stat energy"
        @click="show('explore')"
        :aria-label="'行动点 ' + me.AP + ' / 6，打开探索'"
        title="行动点，每 4 小时恢复 1 点"
      >
        <Icon name="energy" /><b>{{ me.AP }}<small>/6</small></b>
      </button>
      <button
        class="stat strength"
        @click="show('army')"
        :aria-label="'兵位 ' + v.Population + ' / ' + v.Capacity + '，打开部队'"
        title="部队与兵位"
      >
        <Icon name="army" /><b
          >{{ v.Population }}<small>/{{ v.Capacity }}</small></b
        >
      </button>
      <div class="grow"></div>
      <span class="offline" role="status" v-if="!live">重连中</span>
      <button class="offline" v-else-if="v.Paused || v.BackupWarning" @click="show('info')">
        {{ v.Paused ? '存档暂停' : '备份异常' }}
      </button>
      <button
        v-else
        class="autoTop"
        @click="show('auto')"
        :aria-label="managed ? policies[me.Focus] + '托管' : '手动'"
      >
        <i class="dot" :class="{ off: !managed }"></i
        ><span
          ><template v-if="managed"
            ><span class="policy">{{ policies[me.Focus] }}</span
            >托管</template
          ><template v-else>手动</template></span
        >
      </button>
      <button class="peers" @click="show('roster')">
        <Icon name="roster" :size="24" />{{ v.Peers.filter((p) => p.Online).length }}/4
      </button>
      <button v-if="tiny" class="quick" @click="show('more')"><Icon name="more" :size="19" />更多</button>
      <button v-else class="quick" @click="switchGlance">
        <Icon name="glance" :size="19" />{{ glance ? '地图' : '速览' }}
      </button>
      <button class="help" aria-label="帮助" @click="show('info')">?</button>
    </header>
    <template v-if="!glance">
      <section class="world" :inert="!!tab">
        <Field
          ref="field"
          :v="v"
          :map="map"
          :covered="fullDrawer && !!tab"
          :draft="draft"
          :overlay="mapOverlay"
          @layers="toggleLayers"
          :preview="preview"
          :planned="plannedMarch"
          :camera="camera"
          @remember="camera = $event"
          @chart="show('chart')"
          :focus="marker"
          :scanning="scanning"
          @tap="tap"
          @place="place"
          @cancel="close"
        />
        <div class="hud" v-if="!draft && !scanning && !inspecting">
          <button class="time" title="世界进度" @click="show('progress')">
            <Icon :name="phase(v.Time) === 3 ? 'moon' : 'sun'" :size="22" />{{ phases[phase(v.Time)] }}
            <span>第 {{ 1 + Math.floor(v.Time / 86400) }} 天</span><b>世界 Lv.{{ v.Level }}</b>
          </button>
          <button
            v-if="!lead.urgent && !showBulletin && !v.Duel"
            class="objective"
            :key="lead.key"
            @click="guide"
          >
            <span class="objectiveMark">!</span
            ><span
              ><small>{{ lead.key === 'mine' ? '开拓任务' : '今日安排' }}</small
              >{{ lead.title }}</span
            ><strong>›</strong>
          </button>
        </div>
        <div class="alerts" v-if="!draft && !scanning">
          <button
            v-if="combinedFront"
            :class="{ danger: siege || incoming }"
            class="grouped"
            @click="show('front')"
          >
            {{ combinedFront }}
          </button>
          <template v-else>
            <button v-if="siege" class="danger" @click="show('front')">
              赤蚀来袭 · {{ rest(siege.March.End - v.War) }}
            </button>
            <button v-if="incoming" class="danger" @click="show('front')">
              {{ warning }}
            </button>
            <button v-if="assistance" @click="show('front')">{{ aidText }}</button>
            <button v-if="showBulletin" @click="show('report')" class="bulletin">
              <Icon name="logs" :size="19" />{{ headline }} ›
            </button>
            <button v-if="me.March" @click="show('front')">
              部队{{ v.War < me.March.Arrive ? '行军' : '交战' }}中 · {{ rest(me.March.End - v.War) }}
            </button>
          </template>
          <button v-if="v.Duel" @click="openDuel()">{{ duelNotice }} ›</button>
          <button v-if="me.Route?.length" @click="send({ Kind: 'stop' })">
            停止{{ mission }} · {{ me.Route.length }} 格 · {{ rest(v.TravelTime) }}
          </button>
        </div>
        <div
          v-if="draft"
          class="placementHint"
          :class="{ invalid: previewFailed || (preview && !preview.OK) }"
          role="status"
        >
          <template v-if="!preview || preview.OK"
            >{{ draft.id ? '搬迁' : '建造' }}{{ map.Catalog[draft.kind].Name }} ·
          </template>
          {{ previewNote }}
          <span v-if="!preview || preview.OK">{{ cost ? cost + ' 金属' : '免费' }}</span>
        </div>
        <div
          class="placementHint layerHint"
          v-else-if="inspecting"
          role="status"
          :style="{ color: layers[layer].key }"
        >
          {{ tileNote }}
        </div>
        <div class="placementHint" v-else-if="scanning">
          {{ marker ? '扫描 (' + marker.X + ', ' + marker.Y + ') · 半径 10 格' : '点击地图选择扫描中心' }}
        </div>
        <div class="hints" v-else><span>点击移动</span><span>拖动地图</span><span>滚轮缩放</span></div>
      </section>
      <nav :inert="modal" v-if="inspecting" class="layerTools" aria-label="地图图层">
        <button
          v-for="(item, id) in layers"
          :key="id"
          :aria-pressed="layer === id"
          @click="layer = id"
          :style="{ '--tone': item.key }"
        >
          {{ item.label }}
        </button>
        <button @click="chooseTile" class="primary" :disabled="!tileAction.run">{{ tileAction.name }}</button>
        <button @click="close">退出</button>
      </nav>
      <nav :inert="modal" v-else-if="scanning" class="placement">
        <button @click="close">取消</button>
        <button class="primary" :disabled="!marker || submitting" @click="scan">确认扫描</button>
      </nav>
      <nav :inert="modal" v-else-if="draft" class="placement">
        <button @click="close">取消</button>
        <button @click="draft.dir = (draft.dir + 1) % 4">↻ 旋转</button>
        <button
          class="primary"
          :disabled="submitting || !draft.at || (!preview?.OK && !previewFailed)"
          @click="confirm"
        >
          {{ previewFailed ? '重新检查' : draft.id ? '确认搬迁' : '确认建造' }}
        </button>
      </nav>
      <nav :inert="modal" v-else>
        <button class="pilot" @click="show('info')">
          <Icon name="hq" :size="52" /><span
            >{{ me.Name }}<small>基地 Lv.{{ me.Lv[0] }}</small></span
          >
        </button>
        <div class="dock full">
          <button
            v-for="id in nav"
            :key="id"
            :class="{ active: tab === id || (tab === 'jobs' && id === icons[lane]) }"
            @click="show(id)"
          >
            <Icon :name="id" :size="30" />{{ title[id]
            }}<i v-if="id === 'logs' && (siege || incoming || assistance || unread)" class="dot"></i>
          </button>
        </div>
        <div class="dock narrow">
          <button v-for="id in smallNav" :key="id" @click="show(id)">
            <Icon :name="id === 'jobs' ? 'upgrade' : id" :size="21" />{{ title[id]
            }}<i v-if="id === 'more' && (siege || incoming || assistance || unread)" class="dot"></i>
          </button>
        </div>
        <button class="speed" @click="show('info')">
          <strong>×{{ v.Speed }}</strong
          ><small>世界速度</small>
        </button>
      </nav>
    </template>
    <div class="overview" :inert="!!tab" v-else>
      <button class="task" v-for="(job, i) in me.Jobs" :key="i" @click="show(icons[i])">
        <Icon :name="icons[i]" :size="20" /><span>{{ lanes[i] }}</span>
        <b>{{ job ? slot(i, job.Index).Name : me.Queues[i]?.length ? '等待条件' : '空闲' }}</b>
        <small>{{ job ? rest(job.End - v.Time) : me.Auto[i] ? '托管中' : '手动' }}</small>
      </button>
      <div class="summaryLine">
        <button
          class="last"
          @click="
            show(
              siege || incoming || assistance
                ? 'front'
                : v.Duel
                  ? 'duel'
                  : unread
                    ? 'report'
                    : me.March
                      ? 'front'
                      : 'brief',
            )
          "
        >
          {{
            siege
              ? '赤蚀来袭 · ' + rest(siege.March.End - v.War)
              : incoming
                ? '⚠ ' + warning
                : assistance
                  ? aidText
                  : v.Duel
                    ? duelNotice
                    : unread
                      ? headline
                      : me.March
                        ? '部队出征中 · ' + rest(me.March.End - v.War)
                        : '今日安排 · ' + lead.title + ' ›'
          }}
        </button>
        <span class="result" v-if="notice && !tab" role="status">{{ notice }}</span>
      </div>
    </div>
    <div class="shade" v-if="tab" @click.self="close">
      <aside
        ref="drawer"
        tabindex="-1"
        role="dialog"
        :aria-label="title[tab]"
        :aria-modal="modal"
        :class="{ wide: tab === 'chart' || picking }"
        @contextmenu.prevent="close"
      >
        <div class="bar">
          <h2 :class="{ visuallyHidden: notice.length > 12 }">{{ title[tab] }}</h2>
          <span v-if="notice" class="ack" role="status">{{ notice }}</span>
          <button class="returnRecord" v-if="tab === 'replay'" @click="backToFront">返回记录</button>
          <button aria-label="关闭" @click="close">×</button>
        </div>
        <div class="content" ref="panel">
          <Briefing
            v-if="tab === 'brief'"
            :v="v"
            :map="map"
            :compact="glance"
            :suggestions="suggestions"
            :send="send"
            @page="show"
            @visit="goTo"
          />
          <WorldProgress v-if="tab === 'progress'" :v="v" @page="show" />
          <template v-if="tab === 'more'">
            <div class="menu">
              <button
                v-for="id in ['explore', 'army', 'research', 'logs', 'roster', 'info']"
                @click="show(id)"
                :key="id"
              >
                <Icon :name="id === 'info' ? 'mech' : id" />{{ title[id] }}
              </button>
            </div>
            <button class="row" @click="show('brief')">
              <Icon name="logs" /><span
                >今日安排<small>{{ lead.title }}</small></span
              ><em>›</em>
            </button>
            <button class="row" @click="show('progress')">
              <Icon name="sun" />世界进度<em>Lv.{{ v.Level }} ›</em>
            </button>
            <button class="row" @click="show('chart')"><Icon name="locate" />战区图<em>›</em></button>
            <button v-if="!tiny" class="row" @click="toggleLayers" aria-label="地图图层">
              <Icon name="radar" />地图图层<em>领地、火力与视野 ›</em>
            </button>
            <button v-if="!tiny" class="row" @click="centerOn('home')">返回基地</button
            ><button v-if="!tiny" class="row" @click="centerOn('locate')">定位机甲</button>
          </template>
          <template v-if="tab === 'build'">
            <p v-if="buildAt">预选位置 {{ buildAt.X }}, {{ buildAt.Y }} · 确认前可以改选。</p>
            <p v-else>选择建筑后在地图上选址。拖动可以连续建墙。</p>
            <button class="row" @click="toggleLayers" aria-label="地图图层">
              <Icon name="radar" />地图图层<em>领地、火力与视野 ›</em>
            </button>
            <button class="row" @click="show('homes')">
              <Icon name="hq" :size="34" />家园布防方案 <em>保存与切换 ›</em>
            </button>
            <button class="row" v-if="me.Buildings.some((b) => b.Kind === 'outpost')" @click="openPlans()">
              <Icon name="outpost" :size="34" />前哨蓝图 <em>保存与复建 ›</em>
            </button>
            <button
              v-for="id in Object.keys(construction)"
              :key="id"
              class="row"
              :disabled="id === 'mine' && !openMine"
              @click="startBuild(id)"
            >
              <Icon :name="id" :size="40" /><span
                >{{ map.Catalog[id].Name }}<small>{{ construction[id] }}</small></span
              >
              <em>{{ id === 'mine' ? (openMine ? '免费' : '已建满') : map.Catalog[id].Price + ' 金属' }}</em>
            </button>
          </template>
          <template v-else-if="tab === 'base' || tab === 'enemy'">
            <template v-if="selectedBuilding">
              <div class="row">
                <Icon :name="selectedBuilding.Kind" :size="56" /><span
                  >{{ map.Catalog[selectedBuilding.Kind].Name
                  }}<small
                    >{{ v.Peers[owner].Name }} · {{ selectedBuilding.X }}, {{ selectedBuilding.Y }} · 朝{{
                      direction[selectedBuilding.Dir]
                    }}</small
                  ></span
                >
              </div>
              <p>{{ hint[selectedBuilding.Kind] }}</p>
              <p v-if="(selectedBuilding.RepairUntil || 0) > v.Time" class="danger">
                自动修复中 · {{ rest(selectedBuilding.RepairUntil! - v.Time) }} 后恢复
              </p>
              <template v-if="tab === 'base'">
                <button class="row" v-if="selectedBuilding.Kind === 'outpost'" @click="openPlans(selected)">
                  前哨蓝图 <em>保存与复建 ›</em>
                </button>
                <div v-if="selectedBuilding.Kind === 'hq'" class="segments">
                  <button @click="show('upgrade')"><Icon name="upgrade" />升级建筑</button>
                  <button @click="show('research')"><Icon name="research" />科研</button>
                </div>
                <button v-else-if="selectedBuilding.Kind === 'mine'" class="primary" @click="show('upgrade')">
                  升级建筑
                </button>
                <button
                  v-else-if="selectedBuilding.Kind === 'barracks'"
                  class="primary"
                  @click="show('army')"
                >
                  训练部队
                </button>
                <button
                  class="row"
                  v-if="selectedBuilding.Kind === 'hq' || selectedBuilding.Kind === 'tower'"
                  @click="show('defense')"
                >
                  <Icon name="tower" :size="30" /><span>基地防御<small>查看火力覆盖与赤蚀攻势</small></span
                  ><em>{{ siege ? '交战中' : '挑战 ›' }}</em>
                </button>
                <button v-if="selectedBuilding.Kind === 'hq'" class="row" @click="show('homes')">
                  家园布防方案 <em>保存与切换 ›</em>
                </button>
                <button
                  :disabled="(selectedBuilding.RepairUntil || 0) > v.Time"
                  v-if="selectedBuilding.Kind !== 'outpost'"
                  class="row"
                  @click="startBuild(selectedBuilding.Kind, selectedBuilding)"
                >
                  搬迁或旋转
                </button>
                <button
                  v-if="['gate', 'wall'].includes(selectedBuilding.Kind)"
                  class="row"
                  @click="doClose({ Kind: 'convert', ID: selected })"
                >
                  改为{{ selectedBuilding.Kind === 'wall' ? '大门' : '围墙' }}
                </button>
                <button
                  v-if="
                    selectedBuilding.Kind !== 'hq' &&
                    (selectedBuilding.Kind !== 'mine' || !openMine) &&
                    (selectedBuilding.Kind !== 'barracks' ||
                      me.Buildings.filter((b) => b.Kind === 'barracks').length > 1)
                  "
                  class="row danger"
                  @click="doClose({ Kind: 'remove', ID: selected })"
                >
                  拆除 · 返还 {{ Math.floor(selectedBuilding.Paid / 2) }} 金属
                </button>
              </template>
              <button
                v-else-if="selectedBuilding.Kind === 'outpost'"
                class="primary"
                @click="depart"
                :disabled="organizing(v)"
              >
                {{ expansionBlock(v) || '进攻前哨站' }}
              </button>
              <p v-else>家园受保护，只能争夺野外前哨站与哨塔。</p>
            </template>
            <p v-else>目标已离开视野。</p>
          </template>
          <template v-else-if="tab === 'jobs'">
            <div class="segments">
              <button v-for="(name, i) in lanes" :key="name" :class="{ on: lane === i }" @click="lane = i">
                {{ name }}
              </button>
            </div>
            <div class="progress">
              <template v-if="me.Jobs[lane]">
                <b>{{
                  me.Jobs[lane]?.Replaced ? v.LaneStatus[lane] : slot(lane, me.Jobs[lane]!.Index).Name
                }}</b>
                · 还需
                {{ rest(me.Jobs[lane]!.End - v.Time) }}
                <progress
                  :max="me.Jobs[lane]!.End - me.Jobs[lane]!.Start"
                  :value="v.Time - me.Jobs[lane]!.Start"
                ></progress>
              </template>
              <template v-else
                >{{ v.LaneStatus[lane] }} · {{ me.Auto[lane] ? '托管开启' : '手动安排' }}</template
              >
            </div>
            <!-- A pointer-down on a queue row must never retarget after a remote reorder. -->
            <div class="row queueItem" v-for="(idx, j) in me.Queues[lane]" :key="lane + '-' + idx + '-' + j">
              <span>等待 {{ j + 1 }} · {{ slot(lane, idx).Name }}</span>
              <button
                v-if="j > 0"
                :aria-label="'置顶' + slot(lane, idx).Name"
                :disabled="editingQueue"
                @click="changeQueue('prioritize', j, idx)"
              >
                置顶
              </button>
              <button
                :aria-label="'取消' + slot(lane, idx).Name"
                :disabled="editingQueue"
                @click="changeQueue('cancel', j, idx)"
              >
                取消
              </button>
            </div>
            <div v-if="lane === 2">
              <p>兵位 {{ v.Population }} / {{ v.Capacity }} · 每支出征队伍最多 12 台</p>
              <button class="row" @click="show('formation')">
                <Icon name="army" />编队与改训
                <em>驻防 {{ v.Garrison.reduce((a, b) => a + b, 0) }} / {{ v.GuardLimit }} ›</em>
              </button>
              <button class="row" @click="show('front')">前线指挥与自动驻防 <em>›</em></button>
              <button class="row" @click="show('defense')">
                基地防御 <em>{{ siege ? '交战中' : '赤蚀军团 ›' }}</em>
              </button>
              <div class="box" v-if="me.March">
                <b
                  >{{ v.War < me.March.Arrive ? '正在行军' : '交战中' }} · 还需
                  {{ rest(me.March.End - v.War) }}</b
                >
                <p>
                  已派出 {{ me.March.Force.reduce((a, b) => a + b, 0) }} 台，沿途已知
                  {{ me.March.Batteries?.length || 0 }} 座炮塔覆盖。
                </p>
                <button v-if="v.War < me.March.Arrive" class="row" @click="send({ Kind: 'recall' })">
                  撤回部队 · 不退行动点
                </button>
              </div>
            </div>
            <div class="box" v-if="lane === 1 && me.ResearchLead && me.Lv.slice(3).some((l) => l < 8)">
              遗迹资料 · 科研可提前 {{ duration(me.ResearchLead) }}（世界时间）<br />
              <small>下次开工自动抵扣，未用完的进度保留。下方耗时已按本项先开工计算。</small>
            </div>
            <template v-for="i in lane === 0 ? [0, 1, 2] : lane === 1 ? [3, 4, 5] : [0, 1, 2, 3, 4]" :key="i">
              <button
                class="row"
                @click="send({ Kind: 'enqueue', Lane: lane, Index: i })"
                :disabled="
                  (lane < 2 &&
                    (me.Lv[i] >= v.Level || me.Jobs[lane]?.Index === i || me.Queues[lane]?.includes(i))) ||
                  (me.Queues[lane]?.length || 0) >= 3 ||
                  (lane === 2 && v.Population + (me.Queues[lane]?.length || 0) >= v.Capacity)
                "
              >
                <span
                  ><Icon v-if="lane === 2" :name="'unit-' + i" :size="25" />{{ slot(lane, i).Name }}
                  {{ lane === 2 ? '× ' + me.Troops[i] : 'Lv.' + me.Lv[i] }}
                  <small v-if="lane === 2">{{ abilities[i] }}</small>
                  <small v-if="lane === 2 && me.Repairing[i]"
                    >{{ me.Repairing[i] }} 台维修中 · {{ rest(me.Repaired[i] - v.Time) }}</small
                  >
                  <small v-if="lane === 2 && me.Guarding[i]"
                    >{{ v.Duel?.Fight ? '驻防或约战' : '驻防中' }} {{ me.Guarding[i] }} 台</small
                  >
                  <small>{{
                    slot(lane, i).Reason || slot(lane, i).Cost + ' 金属 · ' + rest(slot(lane, i).Duration)
                  }}</small> </span
                ><em>{{
                  lane === 2
                    ? '训练'
                    : me.Lv[i] >= v.Level
                      ? '已满'
                      : me.Jobs[lane]?.Index === i
                        ? '进行中'
                        : me.Queues[lane]?.includes(i)
                          ? '已排队'
                          : '安排'
                }}</em>
              </button>
            </template>
            <button v-if="lane === 2" class="primary" @click="show('explore')">前往探索与出征</button>
            <button v-if="lane !== 2" class="row" @click="show('progress')">
              <Icon name="sun" />世界进度<em
                >{{ v.Gap ? '追赶减免 ' + v.Development.Discount + '%' : '上限 Lv.' + v.Level }} ›</em
              >
            </button>
            <Special v-if="lane === 1" :v="v" :send="send" />
            <p>
              每列可再排 3 项。开工时扣费，受等级或金属限制的任务会等待。时间已按 {{ v.Speed }} 倍速换算。
            </p>
          </template>
          <Recon
            v-else-if="tab === 'recon'"
            :v="v"
            :map="map"
            :tiny="tiny"
            :busy="busyPilot"
            @wide="pickMode"
            @travel="pilot"
            @inspect="visit"
            @back="show('explore')"
          />
          <Chart
            v-else-if="tab === 'chart'"
            @signal="openSignals"
            :v="v"
            :map="map"
            :tiny="tiny"
            :center="chartCenter"
            @locate="visitFront"
            @inspect="visit"
            @base="details"
            @atlas="show('atlas')"
            @explore="show('explore')"
            @front="show('front')"
          />
          <Atlas
            v-else-if="tab === 'atlas'"
            :v="v"
            :busy="busyPilot"
            @mainland="show('explore')"
            @travel="pilot"
            @inspect="visit"
            @scan="mark"
          />
          <template v-else-if="tab === 'explore'">
            <div class="row">
              <Icon name="mech" :size="45" /><span
                >机甲 · {{ me.Mech.X }}, {{ me.Mech.Y
                }}<small>行动点 {{ me.AP }} / 6 · 每 4 小时恢复 1 点</small></span
              >
            </div>
            <p v-if="busyPilot" class="danger">{{ busyPilot }}。基地与军队仍可操作。</p>
            <button class="row" @click="openDuel()">
              野外约战 <em>{{ duelNotice || '与同事会合' }} ›</em>
            </button>
            <div class="segments">
              <button @click="show('chart')">战区图</button>
              <button v-if="!tiny" @click="centerOn('locate')">定位机甲</button
              ><button :disabled="!!busyPilot" @click="pilot({ Kind: 'home' })">机甲回家</button>
            </div>
            <button class="row" v-if="me.Route?.length" @click="send({ Kind: 'stop' })">
              停止{{ mission }} <em>剩余 {{ me.Route.length }} 格 · {{ rest(v.TravelTime) }}</em>
            </button>
            <button
              v-if="v.Level >= 4"
              class="row"
              :disabled="!!busyPilot || me.RecallAt > v.War"
              @click="pilot({ Kind: 'home', Enable: true })"
            >
              快速返航<em>{{
                me.RecallAt > v.War ? rest(me.RecallAt - v.War) + ' 后可用' : '冷却 1 小时'
              }}</em>
            </button>
            <button class="row" :disabled="!!busyPilot" @click="pilot({ Kind: 'survey' })">
              <Icon name="explore" :size="32" />
              <span>勘探未知区域<small>前往最近的未知地块，抵达后停下</small></span
              ><em>{{ coverage }}</em>
            </button>
            <button class="row" @click="show('operation')">
              <Icon name="beacon" :size="32" />
              <span>联合行动<small>赤蚀母舰 · 分头击破引擎</small></span>
              <em>{{ v.Operation.Count }} / 4 ›</em>
            </button>
            <button class="row" @click="show('atlas')">
              <Icon name="landing" :size="32" /><span
                >外岛航线<small>{{ here }} · 世界 3 至 8 级逐步开放</small></span
              ><em>{{ v.Level - 2 }} / 6 ›</em>
            </button>
            <button
              class="row"
              v-if="v.Islands.some((i) => i.Facility === 'uplink' && i.Owned)"
              :disabled="me.ScanAt > v.War"
              @click="mark"
            >
              <Icon name="uplink" :size="32" /><span>卫星扫描<small>实时侦察附近 10 格</small></span
              ><em>{{ me.ScanAt > v.War ? rest(me.ScanAt - v.War) + ' 后' : '选择位置 ›' }}</em>
            </button>
            <Spotlight
              @plan="show('recon')"
              :v="v"
              :busy="busyPilot"
              @inspect="visit"
              @scout="moveTo(v.Spotlight)"
            />
            <h3>已发现的地点</h3>
            <small>今日探索与讨伐回收 {{ me.Bonus }} / 144 金属</small>
            <button class="row" v-for="s in discovered" :key="s.ID" @click="visit(s)">
              <Icon :name="siteArt(s, me.ID)" :size="38" /><span
                >{{ s.Name
                }}<small
                  >{{ s.X }}, {{ s.Y }} ·
                  {{ (s.Area || 0) === v.Area ? '距离 ' + dist(s, me.Mech) + ' 格' : '跨海 · 初始大陆' }}
                  {{ s.Honor === 2 ? (s.Facility === 'fort' ? ' · 双倍荣誉' : ' · 本周双倍') : '' }}</small
                ></span
              >
              <em>{{
                s.Inspected[me.ID]
                  ? s.Relic === 'tunnel'
                    ? '矿道已通'
                    : '侦察中'
                  : s.Owner >= 0
                    ? v.Peers[s.Owner].Name
                    : s.Ready > v.War
                      ? '恢复中'
                      : s.Kind === 'camp'
                        ? '讨伐'
                        : s.Infested
                          ? '赤蚀驻军'
                          : s.Kind === 'relay'
                            ? '争夺'
                            : '查看'
              }}</em>
            </button>
            <button class="row" @click="show('roster')">其他玩家与中央信标 <em>›</em></button>
          </template>
          <template v-else-if="tab === 'site' && site">
            <div class="row">
              <Icon :name="siteArt(site, me.ID)" :size="51" /><span
                >{{ site.Name
                }}<small
                  >{{ site.ID === v.Spotlight.ID ? '本周焦点 · ' : '' }}{{ site.X }}, {{ site.Y }} ·
                  {{
                    (site.Area || 0) === v.Area ? '距机甲 ' + dist(me.Mech, site) + ' 格' : '跨海行动'
                  }}</small
                ></span
              >
            </div>
            <div class="box" v-if="sector">
              {{ sector.Name }} · {{ site.Kind === 'ruin' ? '每席可独立搜寻一次' : sector.Effect }}
            </div>
            <template v-if="site.Kind === 'ruin' || site.Kind === 'beacon'">
              <template v-if="site.Kind === 'beacon'">
                <button class="primary" @click="show('operation')">联合行动 · 赤蚀母舰</button>
                <button class="row" @click="show('roster')">
                  协作修复信标 <em>{{ v.Beacon }} / 4 ›</em>
                </button>
              </template>
              <Relic :v="v" :site="site" :busy="busyPilot" @move="moveTo" @order="doClose" @travel="pilot" />
            </template>
            <template v-else>
              <p>
                {{
                  site.Kind === 'camp'
                    ? '本次最多回收 ' + Math.min(60, 144 - me.Bonus) + ' 金属。击退后敌营 4 小时恢复。'
                    : '完整持有一小时获 ' +
                      site.Honor +
                      ' 荣誉。今日此处已得 ' +
                      me.HonorToday.Points[site.ID] +
                      ' / ' +
                      site.Honor! * 8 +
                      '，全席每日最多 24。'
                }}
              </p>
              <p>
                {{
                  site.Owner >= 0
                    ? '控制者 · ' + v.Peers[site.Owner].Name
                    : site.Infested
                      ? '赤蚀军团驻守 · 夺回后阻止本区袭击'
                      : '预计守军战力 ' + (site.Kind === 'relay' ? 80 : site.Name === '赤蚀前锋' ? 140 : 95)
                }}
              </p>
              <button
                class="primary"
                v-if="site.Owner !== me.ID"
                :disabled="site.Ready > v.War || !!me.March || !!unavailable"
                @click="depart"
              >
                {{
                  unavailable
                    ? unavailable
                    : me.March
                      ? '部队出征中'
                      : site.Ready > v.War
                        ? '恢复中 · ' + rest(site.Ready - v.War)
                        : site.Kind === 'relay' && organizing(v)
                          ? '选择换防设施'
                          : '编队出征'
                }}
              </button>
              <button class="row" :disabled="!!busyPilot" @click="moveTo(site)">机甲前往侦察</button>
              <small v-if="busyPilot">{{ busyPilot }}</small>
              <small v-else-if="site.Owner < 0">机甲停在 3 格内时，可在编队中选择协同参战。</small>
            </template>
          </template>
          <Steward
            v-else-if="tab === 'auto' || tab === 'plan' || tab === 'outlook'"
            :key="tab"
            :plan="tab === 'plan'"
            :outlook="tab === 'outlook'"
            :v="v"
            :send="send"
            @close="close"
          />
          <HomePlans
            v-else-if="tab === 'homes'"
            :v="v"
            :map="map"
            :send="send"
            @defense="show('defense')"
            @locate="visitFront"
            @interact="flash('')"
          />
          <Layouts
            @interact="flash('')"
            v-else-if="tab === 'layouts'"
            :initial="selected"
            :v="v"
            :map="map"
            :send="send"
            @locate="visitFront"
          />
          <Operation
            v-else-if="tab === 'operation'"
            :v="v"
            :busy-pilot="busyPilot"
            @scout="moveTo(v.Operation.At)"
            @depart="depart"
            @front="show('front')"
            @roster="show('roster')"
          />
          <Deployment
            v-else-if="tab === 'battle'"
            :v="v"
            :site="site"
            :owner="owner"
            :base="selected"
            :send="send"
            @path="plannedMarch = $event"
            @close="close"
          />
          <Roster v-else-if="tab === 'formation'" :v="v" :send="send" @back="show('army')" />
          <Defense
            @formation="show('formation')"
            @homes="show('homes')"
            v-else-if="tab === 'defense'"
            :v="v"
            :map="map"
            :send="send"
            @front="show('front')"
            @path="plannedMarch = $event"
          />
          <Signals
            v-else-if="tab === 'signals'"
            :width="map.Ground.length"
            :v="v"
            :initial="signalDraft"
            :busy="busyPilot"
            :send="send"
            @beacon="openBeacon"
            @carrier="show('operation')"
            @chart="signalChart"
            @locate="visitFront"
            :tiny="tiny"
          />
          <Duel
            v-else-if="tab === 'duel'"
            :v="v"
            :initial="duelTarget"
            :busy="busyPilot"
            :send="send"
            @replay="openReplay"
          />
          <Replay v-else-if="tab === 'replay' && review" :v="v" :record="review" @back="backToFront" />
          <Front
            v-else-if="tab === 'front'"
            @replay="openReplay"
            :v="v"
            :send="send"
            @locate="visitFront"
            @formation="show('formation')"
          />
          <template v-else-if="tab === 'report' && me.Report">
            <Report :report="me.Report" :pending="me.PendingRefund" />
            <button class="row" @click="show('logs')">查看详细战报 <em>›</em></button>
            <button class="row" @click="show('auto')">调整托管计划 <em>›</em></button>
          </template>
          <template v-else-if="tab === 'logs'">
            <button class="row" @click="show('front')">
              <Icon name="army" />前线指挥与战斗回顾 <em>›</em>
            </button>
            <button class="row" @click="show('defense')">
              <Icon name="tower" />基地防御<em>{{ siege ? '交战中' : '挑战 ›' }}</em>
            </button>
            <button v-if="me.Report" class="row" @click="show('report')">
              <Icon name="logs" />{{ headline }}<em>›</em>
            </button>
            <button class="row" @click="show('records')">
              <Icon name="roster" />周榜、赛季与成就 <em>›</em>
            </button>
            <div class="row record" v-for="(l, i) in me.Logs" :key="i">
              <small>第 {{ Math.floor(l.Time / 86400) + 1 }} 天 {{ clock(l.Time) }}</small
              >{{ l.Text }}
            </div>
          </template>
          <Records v-else-if="tab === 'records'" :v="v" :send="send" @back="show('roster')" />
          <template v-else-if="tab === 'roster'">
            <button class="row" @click="openSignals()">
              <Icon name="locate" />协作标记
              <em
                >{{ incomingSignals(v).length ? incomingSignals(v).length + ' 条待回应' : '分享坐标' }} ›</em
              >
            </button>
            <button class="row" @click="openDuel()">
              <Icon name="mech" />野外约战 <em>{{ duelNotice || '与同事会合' }} ›</em>
            </button>
            <button class="row" @click="show('records')">
              <Icon name="roster" />周榜、赛季与成就<em>›</em>
            </button>
            <Honor :v="v" @inspect="visit" />
            <Spotlight
              @plan="show('recon')"
              :v="v"
              :busy="busyPilot"
              @inspect="visit"
              @scout="moveTo(v.Spotlight)"
            />
            <div v-if="organizing(v)" class="box">
              <b>战线整备 · {{ remaining(v) }} 后可继续扩张</b>
              <p v-if="me.ExchangeAt > v.War">换防冷却 {{ rest(me.ExchangeAt - v.War) }}</p>
              <p v-else>可选一处己方设施，换防中立设施或领地明显领先者的设施。获胜后原设施归还中立守军。</p>
              <small
                >现有 {{ v.Land }} 处领地。从第 3 处起，每多一处需多整备 1 个开服世界日，最多 7
                日。领地减少会重新计算，建造、讨伐和协防照常。</small
              >
            </div>
            <div v-if="v.Leader >= 0" class="box">
              {{ v.Leader === me.ID ? '我方领地领先' : v.Peers[v.Leader].Name + '领地领先' }}<br />
              <small
                >控制至少 4 处并领先第二名至少 2
                处时，对手可用机甲引导部队从侧翼出发。行动点和预警不变。</small
              >
            </div>
            <p>点击其他阵营可循信号侦察，机甲不会主动开战。</p>
            <button
              class="row"
              v-for="o in [...v.Peers].sort((a, b) => b.Score - a.Score || b.FocusHours - a.FocusHours)"
              :key="o.ID"
              @click="scout(o)"
            >
              <i class="flag" :style="{ background: colors[o.ID] }"></i>
              <span
                >{{ o.Name }} {{ o.ID === me.ID ? '· 我' : v.Ally === o.ID ? '· 盟友' : ''
                }}<small v-if="o.Title">{{ o.Title }}</small
                ><small
                  >{{ o.Online ? '在线' : o.Claimed ? '离线' : '待加入' }} · 进度 {{ o.Power }}
                  {{ o.Protected ? '· 保护中' : '' }}{{ !o.Home ? ' · 未定位' : '' }}</small
                ></span
              ><em
                >{{ o.Score }} 荣誉<small>焦点 {{ o.FocusHours }} 时</small></em
              >
            </button>
            <p v-if="Math.max(me.LastRaid, me.Shield) > v.War">
              {{ me.LastRaid > v.War ? '失地' : '停战' }}保护剩余
              {{ rest(Math.max(me.LastRaid, me.Shield) - v.War) }}。主动进攻其他玩家需先同意解除保护。
            </p>
            <button
              v-else-if="v.Gap > 0"
              class="row"
              :disabled="me.TruceAt > v.War || !!incoming || (me.March?.Enemy ?? -1) >= 0"
              @click="send({ Kind: 'truce' })"
            >
              <span
                >申请 6 小时停战保护
                <small>{{
                  me.TruceAt > v.War
                    ? '还需等待 ' + rest(me.TruceAt - v.War)
                    : incoming || (me.March?.Enemy ?? -1) >= 0
                      ? '交战中暂时无法申请'
                      : '每 24 个开服世界小时可申请一次'
                }}</small></span
              >
            </button>
            <Pact :v="v" :send="send" @front="show('front')" />
            <button class="row" @click="show('operation')">
              联合行动 · 赤蚀母舰 <em>{{ v.Operation.Count }} / 4 ›</em>
            </button>
            <h3 class="beaconHead">中央信标 · {{ v.Beacon }} / 4</h3>
            <p>每人每周最多贡献两份。修复成功后全员下周维修缩短基础耗时的 1/8，失败返还捐款。</p>
            <button
              class="primary"
              @click="send({ Kind: 'donate' })"
              :disabled="me.Donations >= 2 || v.Beacon === 4"
            >
              捐献 300 金属
            </button>
          </template>
          <template v-else-if="tab === 'info'">
            <button class="row" @click="show('brief')"><Icon name="logs" />今日安排<em>›</em></button>
            <p class="danger" v-if="v.Paused">
              主机写入失败，已暂停游戏。请检查存档目录和磁盘空间，主机将自动重试。
            </p>
            <p class="danger" v-else-if="v.BackupWarning">
              游戏正常保存，自动备份失败。请检查主机备份目录的空间和权限。
            </p>
            <div class="accountRow">
              <span>账号 <b>{{ username }}</b></span>
              <button @click="$emit('logout')">退出登录</button>
            </div>
            <label
              >指挥官 <input v-model="callsign" maxlength="8" /><button
                @click="send({ Kind: 'rename', Name: callsign })"
              >
                改名
              </button></label
            >
            <p>
              席位 {{ me.ID + 1 }} · 第 {{ Math.floor(v.Time / 86400) + 1 }} 天 {{ clock(v.Time) }} ·
              {{ v.Speed }} 倍速
            </p>
            <p>
              库存 {{ me.Metal }} / 24,000 · 每小时 +{{ v.Rate }} 金属<br />领地 {{ v.Land }} · 世界上限 Lv.{{
                v.Level
              }}
              · 追赶折扣 {{ v.Development.Discount }}% · 补助 {{ me.Aid }}
            </p>
            <p v-if="me.PendingRefund">待退 {{ me.PendingRefund }} 金属，有空位后自动入库。</p>
            <button class="row" @click="show('defense')">
              <Icon name="tower" />基地防御<em>{{ siege ? '交战中' : '挑战 ›' }}</em>
            </button>
            <button v-if="me.Report" class="row" @click="show('report')">{{ headline }} <em>›</em></button>
            <h3>操作指南</h3>
            <p>
              点击地面自动寻路，WASD 逐格移动。按住拖动地图，滚轮缩放。H 返回基地，空格定位机甲，M
              打开战区图。L 查看地图图层，点格子查看覆盖，Esc 退出。
            </p>
            <p>点击带加号的矿脉免费建矿。点建筑可升级、搬迁或拆除。B 建造，R 旋转，右键或 Esc 取消。</p>
            <p>
              在「探索」中指定一处遗迹，机甲可在抵达后自动搜寻。部队可独立讨伐敌营和争夺哨塔，受损后自动维修。
            </p>
            <p>
              天色每小时循环。基础产量与在线时长无关，世界上限约每周提升一级。主机关闭时，经济继续，战争暂停。
            </p>
            <button class="row" @click="show('roster')">四方势力与信标 <em>›</em></button>
          </template>
        </div>
      </aside>
    </div>
    <div v-if="notice && !tab && !glance" class="toast" role="status">{{ notice }}</div>
  </main>
</template>
