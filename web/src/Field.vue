<script setup lang="ts">
import { ref, onMounted, onBeforeUnmount, watch } from 'vue'
import {
  type State,
  type March,
  type MapData,
  type Point,
  type Draft,
  type CameraState,
  colors,
  dist,
  clamp,
  point,
  phase,
  emptyMine,
  siteArt,
  occupied,
} from './game'
import { art, pen, ink } from './art'
import { landscape } from './terrain'
import { drawOverlay, type Overlay } from './layers'
import { createFog } from './fog'
import { drawMarch, drawSupport } from './march'
import type { Preview } from './preview'
import Icon from './Icon.vue'
const props = defineProps<{
  v: State
  map: MapData
  draft: Draft | null
  focus: Point | null
  scanning: boolean
  covered: boolean
  overlay?: Overlay
  planned?: March
  camera?: CameraState
  preview?: Preview
}>()
const emit = defineEmits<{
  tap: [a: Point]
  place: [a: Point, b: Point]
  cancel: []
  chart: []
  layers: []
  remember: [state: CameraState]
}>()
const host = ref<HTMLElement>(),
  canvas = ref<HTMLCanvasElement>(),
  mini = ref<HTMLCanvasElement>()
const center = ref({
  ...(props.camera?.tracking ? props.v.Me.Mech : props.camera?.center || props.v.Me.Home),
})
let context: CanvasRenderingContext2D, land: HTMLCanvasElement, observer: ResizeObserver
let frame = 0,
  wake = 0
let w = 0,
  h = 0,
  zoom = props.camera?.zoom ?? 1,
  scale = 1,
  seen = atob(props.v.Me.Seen),
  dead = false,
  tracking = props.camera?.tracking ?? false
let lastMiniState = -1,
  miniX = -1,
  miniY = -1,
  miniW = -1,
  miniH = -1
let frameTime = performance.now(),
  moved = 0
let last = props.v.Me.Mech
const isReady = ref(false)
const side = props.map.Ground.length
const fog = createFog(props.map.Ground, seen)
const ground = () =>
  landscape(
    props.map.Ground,
    props.v.Peers.flatMap((o) => (o.Home ? [o.Home] : [])),
    props.map.Regions,
    props.v.Level,
  )
const size = () => Math.max(8, Math.round(16 * scale))
const recalc = () => {
  const mobile = w < 760 || h < 370
  scale = (clamp(Math.min(w / (mobile ? 19 : 25), h / (mobile ? 10.6 : 13.3)), 12, 64) * zoom) / 16
}
function focusAt(p: Point, follow = false) {
  center.value = point(clamp(p.X, 0, side - 1), clamp(p.Y, 0, side - 1))
  tracking = follow
  requestDraw()
}
function setZoom(factor: number) {
  zoom = clamp(zoom * factor, 0.42, 2.15)
  recalc()
  requestDraw()
}
function home() {
  zoom = 1
  recalc()
  focusAt(props.v.Me.Home)
}
function locate() {
  focusAt(props.v.Me.Mech, true)
}
defineExpose({ focusAt, home, locate, currentCenter: () => center.value })
watch(
  () => props.v,
  (v, old) => {
    frameTime = performance.now()
    if (
      v.Boot !== old.Boot ||
      v.Me.Seq !== old.Me.Seq ||
      v.Me.Seen !== old.Me.Seen ||
      v.Me.March?.Start !== old.Me.March?.Start ||
      v.Frontier.Siege?.March.Start !== old.Frontier.Siege?.March.Start ||
      v.Peers.some((p, i) => p.Incoming?.Start !== old.Peers[i].Incoming?.Start)
    )
      requestDraw()
    if (v.Me.Seen !== old.Me.Seen) {
      seen = atob(v.Me.Seen)
      fog.update(seen)
    }
    if (old.Level !== v.Level || v.Peers.some((p, i) => Boolean(p.Home) !== Boolean(old.Peers[i].Home)))
      land = ground()
    if (dist(v.Me.Mech, old.Me.Mech)) {
      last = old.Me.Mech
      moved = frameTime
      requestDraw()
      if (
        tracking ||
        (v.Me.Route?.length && dist(v.Me.Mech, center.value) > (Math.min(w, h) / size()) * 0.42)
      )
        focusAt(v.Me.Mech, true)
    }
  },
)
watch(
  [() => props.draft, () => props.focus, () => props.preview, () => props.scanning, () => props.planned],
  requestDraw,
  { deep: true },
)
watch(() => props.overlay, requestDraw)
function miniClick(e: MouseEvent) {
  const el = mini.value!,
    r = el.getBoundingClientRect()
  focusAt(
    point(
      Math.floor(((e.clientX - r.left) * side) / r.width),
      Math.floor(((e.clientY - r.top) * side) / r.height),
    ),
  )
}
function minimap() {
  if (!mini.value || mini.value.offsetWidth === 0) return
  const ctx = mini.value.getContext('2d')!,
    v = props.v
  if (
    v.Rev === lastMiniState &&
    miniX === center.value.X &&
    miniY === center.value.Y &&
    miniW === w / size() &&
    miniH === h / size()
  )
    return
  lastMiniState = v.Rev
  miniX = center.value.X
  miniY = center.value.Y
  miniW = w / size()
  miniH = h / size()
  ctx.drawImage(fog.mini, 0, 0)
  for (const peer of v.Peers) {
    if (!peer.Home) continue
    ctx.fillStyle = ink
    ctx.fillRect(peer.Home.X * 2 - 5, peer.Home.Y * 2 - 5, 12, 12)
    ctx.fillStyle = colors[peer.ID]
    ctx.fillRect(peer.Home.X * 2 - 3, peer.Home.Y * 2 - 3, 8, 8)
  }
  for (const s of v.Sites) {
    ctx.fillStyle = s.Owner !== -1 ? colors[s.Owner] : s.Kind === 'camp' || s.Infested ? '#ff6852' : '#ffdb75'
    ctx.fillRect(s.X * 2 - 1, s.Y * 2 - 1, 4, 4)
  }
  ctx.fillStyle = '#fbffde'
  ctx.fillRect(v.Me.Mech.X * 2, v.Me.Mech.Y * 2, 3, 3)
  const x = center.value.X * 2 + 1,
    y = center.value.Y * 2 + 1
  ctx.strokeStyle = '#ffffe6'
  ctx.lineWidth = 2
  ctx.strokeRect(
    Math.floor(x - w / size()),
    Math.floor(y - h / size()),
    Math.ceil((2 * w) / size()),
    Math.ceil((2 * h) / size()),
  )
}
function render() {
  frame = 0
  if (dead || !context || !land || !w || !h || document.hidden) return
  const c = context,
    { p } = pen(c)
  const t = performance.now(),
    tick = Math.floor(t / 320),
    v = props.v,
    me = v.Me,
    d = props.draft
  const s = size(),
    ox = Math.round(w / 2 - (center.value.X + 0.5) * s),
    oy = Math.round(h / 2 - (center.value.Y + 0.5) * s)
  const left = Math.max(0, Math.floor(-ox / s) - 2),
    right = Math.min(side - 1, Math.floor((w - ox) / s) + 2)
  const top = Math.max(0, Math.floor(-oy / s) - 2),
    bottom = Math.min(side - 1, Math.floor((h - oy) / s) + 2)
  c.save()
  c.setTransform(1, 0, 0, 1, 0, 0)
  c.imageSmoothingEnabled = false
  p(0, 0, w, h, '#132933')
  c.drawImage(land, ox, oy, s * side, s * side)
  c.translate(ox, oy)
  c.scale(s / 16, s / 16)
  function show(pt: Point) {
    return pt.X >= left && pt.X <= right && pt.Y >= top && pt.Y <= bottom
  }
  function draw(kind: string, a: Point, tint?: string, dir = 0) {
    const img = art(kind, tint),
      x = Math.round(a.X * 16),
      y = Math.round(a.Y * 16)
    c.save()
    if (dir && (kind === 'tower' || kind === 'gate')) {
      c.translate(x + 8, y + 8)
      c.rotate((Math.PI * dir) / 2)
      c.translate(-8 - x, -8 - y)
    }
    c.drawImage(img, x, y - 12)
    c.restore()
    if (dir && kind !== 'gate' && kind !== 'tower') {
      const n = img.width * 0.5
      c.save()
      c.translate(x + n, y + n)
      c.rotate((Math.PI * dir) / 2)
      p(-3, n - 3, 6, 1, '#ffdda0')
      p(-2, n - 2, 4, 1, '#ffbb3e')
      p(-1, n - 1, 2, 1, '#ffb13e')
      c.restore()
    }
  }
  function brackets(a: Point, n: number, col: string) {
    const l = Math.min(7, n * 3 + 1),
      x = a.X * 16,
      y = a.Y * 16
    for (const i of [0, 1])
      for (const j of [0, 1]) {
        p(x + i * (n * 16 - l), y + j * (n * 16 - 1), l, 1, col)
        p(x + i * (n * 16 - 1), y + j * (n * 16 - l), 1, l, col)
      }
  }
  function badge(x: number, y: number, col: string, plus: boolean) {
    y += tick % 2
    p(x - 5, y - 5, 11, 10, ink)
    p(x - 4, y - 6, 9, 12, ink)
    p(x - 2, y + 6, 5, 1, ink)
    p(x - 1, y + 7, 3, 1, ink)
    p(x - 4, y - 4, 9, 8, col)
    p(x - 3, y - 5, 7, 10, col)
    p(x - 1, y + 5, 3, 1, col)
    if (plus) {
      p(x - 3, y - 1, 7, 2, ink)
      p(x - 1, y - 4, 3, 8, ink)
      p(x - 4, y - 1, 9, 2, ink)
    } else {
      p(x - 1, y - 4, 3, 5, ink)
      p(x - 1, y + 2, 3, 2, ink)
    }
  }
  for (let y = top; y <= bottom; y++)
    for (let x = left; x <= right; x++) {
      if (props.map.Ground[y][x] === '~' && (x * 79 + y * 17 + tick) % 7 === 0) {
        p(16 * x + 3, 16 * y + 7, 4, 1, '#7ac9bc')
        p(16 * x + 8, 16 * y + 6, 2, 1, '#55b8b4')
      }
    }
  c.drawImage(fog.clouds, 0, 0, side * 16, side * 16)
  if (props.overlay) drawOverlay(c, props.overlay, left, top, right, bottom)
  for (const island of v.Islands) {
    if (!island.Visited || !show(island.Landing)) continue
    draw('landing', island.Landing, colors[me.ID])
  }
  if (me.ScanUntil > v.War) {
    const at = me.Scan
    c.strokeStyle = '#8af4ef'
    c.lineWidth = 1
    c.setLineDash([4, 5])
    c.beginPath()
    c.arc(at.X * 16 + 8, at.Y * 16 + 8, 160, 0, Math.PI * 2)
    c.stroke()
    c.setLineDash([])
  }
  const open = emptyMine(v)
  if (open) {
    draw('ore', open)
    brackets(open, 2, '#ffe48b')
  }
  for (const st of v.Sites) {
    if (!show(st)) continue
    const col =
      st.Owner === -1 ? (st.Kind === 'camp' || st.Infested ? '#ff8c61' : '#ffdd74') : colors[st.Owner]
    const online = st.Relic && st.Inspected[me.ID]
    c.globalAlpha = st.Ready > v.War ? 0.55 : 1
    draw(siteArt(st, me.ID), st, online ? colors[me.ID] : col)
    if (st.ID === v.Spotlight.ID) {
      const x = st.X * 16 - 3,
        y = st.Y * 16 - 9
      p(x - 1, y - 1, 3, 13, ink)
      p(x, y, 1, 11, '#ffebbb')
      p(x + 1, y - 1, 10, 7, ink)
      p(x + 1, y, 7, 5, '#f6b042')
      p(x + 1, y, 7, 1, '#ffe895')
      p(x + 8, y + 1, 2, 3, '#ffda79')
    }
    if (st.Infested || (st.Kind === 'ruin' && !st.Inspected[me.ID]))
      badge(st.X * 16 + 8, st.Y * 16 - 10, col, false)
    else p(st.X * 16 + 2, st.Y * 16 + 15, 12, 2, online ? colors[me.ID] : col)
    c.globalAlpha = 1
  }
  for (const peer of v.Peers) {
    const buildings = peer.ID === me.ID ? me.Buildings : peer.Buildings
    for (const b of buildings || []) {
      if (!show(b)) continue
      if (d?.id === b.ID) c.globalAlpha = 0.35
      draw(b.Kind, b, colors[peer.ID], b.Dir)
      if ((b.RepairUntil || 0) > v.Time) {
        const x = b.X * 16 + props.map.Catalog[b.Kind].Size * 8,
          y = b.Y * 16 - 3
        p(x - 5, y - 5, 11, 11, ink)
        p(x - 1, y - 4, 3, 9, '#7bf5b7')
        p(x - 4, y - 1, 9, 3, '#7bf5b7')
      }
      if (b.Kind === 'mine') {
        for (let j = 0; j < 3; j++) {
          const k = (tick + j * 4) % 12
          p(b.X * 16 + 7 + Math.floor(k / 4), b.Y * 16 - k, 2, 2, '#e4eddb90')
        }
      }
      c.globalAlpha = 1
    }
    if (peer.Mech) draw('mech', point(peer.Mech.X - 0.125, peer.Mech.Y - 0.1), colors[peer.ID])
  }
  if (open && !d) badge(open.X * 16 + 16, open.Y * 16 + 5, '#ffcd59', true)
  if (open && tick % 4 < 2) {
    p(open.X * 16 + 23, open.Y * 16 + 14, 5, 1, '#ffffdf')
    p(open.X * 16 + 25, open.Y * 16 + 12, 1, 5, '#ffffdf')
  }
  for (const pt of me.Route || []) p(pt.X * 16 + 7, pt.Y * 16 + 7, 3, 3, '#f9e886')
  if (me.Route?.length) brackets(me.Route[me.Route.length - 1], 1, '#fff4ab')
  const progress = dist(last, me.Mech) > 5 ? 1 : clamp((t - moved) / clamp(6000 / v.Speed, 150, 450), 0, 1)
  const pos = point(last.X + (me.Mech.X - last.X) * progress, last.Y + (me.Mech.Y - last.Y) * progress)
  draw('mech', point(pos.X - 0.125, pos.Y - 0.12), colors[me.ID])
  const mx = pos.X * 16 + 8,
    my = pos.Y * 16 - 10 + (tick % 2)
  if (me.PilotRepair > v.Time) {
    p(mx - 4, my, 9, 9, ink)
    p(mx - 1, my + 1, 3, 7, '#7bf5b7')
    p(mx - 3, my + 3, 7, 3, '#7bf5b7')
  } else
    for (let i = 0; i < 4; i++)
      p(mx - 4 + i, my + i, 8 - 2 * i, 1, me.March?.Pilot || v.Duel?.Fight ? '#ffaa74' : '#fff48a')
  const war = v.War + Math.min(1, (t - frameTime) / 1000) * v.Speed
  if (props.planned) drawMarch(c, v, props.planned, me.ID, war, t, true)
  if (v.Frontier.Siege) drawMarch(c, v, v.Frontier.Siege.March, -1, war, t)
  if (me.March) drawMarch(c, v, me.March, me.ID, war, t)
  for (const peer of v.Peers) {
    if (peer.Incoming?.Route?.length) drawMarch(c, v, peer.Incoming, peer.ID, war, t)
    else if (peer.Incoming) brackets(peer.Incoming.TargetAt, 1, '#ff805f')
  }
  for (const a of v.Alerts || []) {
    brackets(a.At, 1, colors[a.Defender])
    if (!a.Ready && a.Plan?.Route?.length && war < a.Arrive) drawSupport(c, a.Plan, war)
  }
  if (phase(v.Time) >= 2) {
    p(0, 0, side * 16, side * 16, phase(v.Time) === 2 ? '#ed77322e' : '#101f536a')
    for (const b of me.Buildings)
      if (['hq', 'mine', 'barracks'].includes(b.Kind)) {
        const x = b.X * 16 + props.map.Catalog[b.Kind].Size * 8,
          y = b.Y * 16 + props.map.Catalog[b.Kind].Size * 13
        const light = c.createRadialGradient(x, y, 0, x, y, 24)
        light.addColorStop(0, '#ffd87555')
        light.addColorStop(1, '#ffbc4c00')
        c.fillStyle = light
        c.fillRect(x - 24, y - 24, 48, 48)
      }
  }
  if (!d && !props.overlay)
    for (const m of v.Signals || []) {
      if (!show(m.At)) continue
      const x = m.At.X * 16 + 1,
        y = m.At.Y * 16
      p(x, y - 12, 3, 17, ink)
      p(x + 1, y - 12, 11, 9, ink)
      p(x + 1, y - 11, 1, 15, '#fff8bf')
      p(x + 2, y - 11, 9, 4, colors[m.From])
      p(x + 2, y - 7, 7, 3, colors[m.From])
      brackets(m.At, 1, colors[m.From])
    }
  if (d)
    for (let y = top; y <= bottom; y++) {
      for (let x = left; x <= right; x++) {
        const a = point(x, y)
        if (!seen.charCodeAt(y * side + x)) continue
        p(x * 16, y * 16, 16, 1, '#e2f9f13e')
        p(x * 16, y * 16, 1, 16, '#e2f9f13e')
      }
    }
  if (props.focus) {
    brackets(props.focus, 1, '#ffffab')
    if (props.scanning) {
      c.beginPath()
      c.arc(props.focus.X * 16 + 8, props.focus.Y * 16 + 8, 160, 0, Math.PI * 2)
      c.fillStyle = '#81c9dd30'
      c.fill()
      c.strokeStyle = '#8cfff4'
      c.stroke()
    }
  }
  if (d?.at) {
    const end = d.to || d.at,
      len = dist(d.at, end),
      n = props.map.Catalog[d.kind].Size
    for (let j = 0; j <= len; j++) {
      const pt = point(d.at.X + j * Math.sign(end.X - d.at.X), d.at.Y + j * Math.sign(end.Y - d.at.Y))
      let good = true
      for (let x = pt.X; x < pt.X + n; x++)
        for (let y = pt.Y; y < pt.Y + n; y++) {
          const a = point(x, y)
          if (
            props.map.Ground[y]?.[x] !== '.' ||
            !seen.charCodeAt(y * side + x) ||
            !dist(me.Mech, a) ||
            me.Buildings.some((b) => b.ID !== d.id && occupied(a, b, props.map.Catalog[b.Kind].Size))
          )
            good = false
        }
      c.globalAlpha = 0.65
      draw(d.kind, pt, colors[me.ID], d.dir)
      c.globalAlpha = 1
      const blocked = props.preview?.Blocked
      if (props.preview && !props.preview.OK && (!blocked || !dist(blocked, pt))) good = false
      const col = !good ? '#ff7161' : props.preview?.OK ? '#77ffd2' : '#ffd578'
      p(pt.X * 16, pt.Y * 16, n * 16, n * 16, col + '44')
      brackets(pt, n, col)
      if (!good) {
        for (let k = -3; k <= 3; k++) {
          p(pt.X * 16 + 8 * n + k, pt.Y * 16 + 8 * n + k, 2, 2, '#ffe0cb')
          p(pt.X * 16 + 8 * n - k, pt.Y * 16 + 8 * n + k, 2, 2, '#ffe0cb')
        }
      }
      if (d.kind === 'hq' || d.kind === 'barracks') {
        const [dx, dy] = [
          [Math.floor(n / 2), n],
          [-1, Math.floor(n / 2)],
          [Math.floor(n / 2), -1],
          [n, Math.floor(n / 2)],
        ][d.dir]
        brackets(point(pt.X + dx, pt.Y + dy), 1, col)
      }
      if (d.kind === 'radar' || d.kind === 'tower' || d.kind === 'outpost') {
        c.strokeStyle = '#bcffdc'
        c.setLineDash([3, 3])
        c.lineWidth = 1
        const r = props.map.Ranges[d.kind]
        c.strokeRect((pt.X - r) * 16, (pt.Y - r) * 16, (r * 2 + 1) * 16, (r * 2 + 1) * 16)
      }
    }
  }
  c.restore()
  minimap()
  isReady.value = true
  // Idle effects (water, smoke and indicators) change only every 320 ms.
  // Animate moving columns at about 30 fps. Pointer input always takes
  // priority and is coalesced to one draw per display frame.
  const moving =
    progress < 1 ||
    props.planned ||
    me.March ||
    v.Frontier.Siege ||
    v.Peers.some((p) => p.Incoming?.Route?.length) ||
    v.Alerts?.some((a) => !a.Ready && a.Plan?.Route?.length && war < a.Arrive)
  const deadline = moving ? t + 25 : (tick + 1) * 320
  // A fractional setTimeout delay is truncated by the browser. If the
  // display callback runs just before the boundary, the same ambient frame
  // would be redrawn and schedule a second, effectively zero-delay timer.
  function wakeAtDeadline() {
    const remaining = deadline - performance.now()
    if (remaining > 0) wake = window.setTimeout(wakeAtDeadline, Math.ceil(remaining))
    else requestDraw()
  }
  wakeAtDeadline()
}
function requestDraw() {
  if (dead || document.hidden || frame || (props.covered && isReady.value)) return
  clearTimeout(wake)
  frame = requestAnimationFrame(render)
}
function suspend() {
  clearTimeout(wake)
  cancelAnimationFrame(frame)
  frame = 0
}
function visibility() {
  clearGesture()
  suspend()
  if (!document.hidden) requestDraw()
}
watch(
  () => props.covered,
  (covered) => {
    if (covered && isReady.value) suspend()
    else requestDraw()
  },
)
type Drag = { id: number; x: number; y: number; at: Point; origin: Point; wall: boolean; pan: boolean }
type Pinch = { x: number; y: number; distance: number }
let drag: Drag | null = null
const touches = new Map<number, Point>()
let pinch: Pinch | null = null

function coord(e: PointerEvent) {
  const r = host.value!.getBoundingClientRect()
  return point(
    Math.round((e.clientX - r.left - w / 2) / size() + center.value.X),
    Math.round((e.clientY - r.top - h / 2) / size() + center.value.Y),
  )
}
function gesture(): Pinch {
  const [a, b] = Array.from(touches.values())
  return { x: (a.X + b.X) / 2, y: (a.Y + b.Y) / 2, distance: Math.max(1, Math.hypot(a.X - b.X, a.Y - b.Y)) }
}
function zoomAt(before: Pinch, after: Pinch) {
  const r = host.value!.getBoundingClientRect()
  const x = r.left + w / 2,
    y = r.top + h / 2
  const pivot = point(center.value.X + (before.x - x) / size(), center.value.Y + (before.y - y) / size())
  setZoom(after.distance / before.distance)
  focusAt(point(pivot.X - (after.x - x) / size(), pivot.Y - (after.y - y) / size()))
}
function wheel(e: WheelEvent) {
  const before = { x: e.clientX, y: e.clientY, distance: 1 }
  zoomAt(before, { ...before, distance: e.deltaY > 0 ? 0.9 : 1.11 })
}
function down(e: PointerEvent) {
  if (e.button === 2 || !host.value) return
  host.value.setPointerCapture(e.pointerId)
  if (e.pointerType === 'touch') {
    touches.set(e.pointerId, point(e.clientX, e.clientY))
    if (touches.size >= 2) {
      drag = null
      pinch = gesture()
      return
    }
  }
  drag = {
    id: e.pointerId,
    x: e.clientX,
    y: e.clientY,
    at: coord(e),
    origin: center.value,
    wall: props.draft?.kind === 'wall' && !props.draft.id && e.button === 0 && !e.shiftKey,
    pan: false,
  }
}
function move(e: PointerEvent) {
  if (touches.has(e.pointerId)) touches.set(e.pointerId, point(e.clientX, e.clientY))
  if (pinch && touches.size >= 2) {
    const after = gesture()
    zoomAt(pinch, after)
    pinch = after
    return
  }
  if (!drag || drag.id !== e.pointerId) return
  const dx = e.clientX - drag.x,
    dy = e.clientY - drag.y
  if (!drag.pan && Math.hypot(dx, dy) < 5) return
  drag.pan = true
  if (drag.wall && props.draft) {
    const a = drag.at,
      b = coord(e)
    if (Math.abs(dx) > Math.abs(dy)) b.Y = a.Y
    else b.X = a.X
    b.X = clamp(b.X, 0, side - 1)
    b.Y = clamp(b.Y, 0, side - 1)
    emit('place', a, b)
  } else focusAt(point(drag.origin.X - dx / size(), drag.origin.Y - dy / size()))
}
function clearPointer(e: PointerEvent) {
  if (touches.delete(e.pointerId)) pinch = touches.size >= 2 ? gesture() : null
  if (drag?.id === e.pointerId) drag = null
}
function up(e: PointerEvent) {
  const ending = drag
  clearPointer(e)
  if (!ending || ending.id !== e.pointerId || ending.pan) return
  const a = ending.at
  if (a.X >= 0 && a.Y >= 0 && a.X < side && a.Y < side) {
    if (props.draft) emit('place', a, a)
    else emit('tap', a)
  }
}
function clearGesture() {
  touches.clear()
  drag = null
  pinch = null
}
function resize() {
  if (!host.value || !canvas.value) return
  const width = host.value.clientWidth,
    height = host.value.clientHeight
  if (width === w && height === h) return
  w = width
  h = height
  if (!w || !h) {
    suspend()
    return
  }
  if (canvas.value.width !== w) canvas.value.width = w
  if (canvas.value.height !== h) canvas.value.height = h
  recalc()
  requestDraw()
}
onMounted(() => {
  context = canvas.value!.getContext('2d', { alpha: false })!
  land = ground()
  window.addEventListener('blur', clearGesture)
  document.addEventListener('visibilitychange', visibility)
  resize()
  observer = new ResizeObserver(resize)
  observer.observe(host.value!)
})
onBeforeUnmount(() => {
  emit('remember', { center: { ...center.value }, zoom, tracking })
  window.removeEventListener('blur', clearGesture)
  document.removeEventListener('visibilitychange', visibility)
  clearGesture()
  dead = true
  suspend()
  observer?.disconnect()
})
</script>
<template>
  <div
    ref="host"
    class="field"
    :data-ready="isReady"
    :data-layer="overlay?.layer"
    :data-center="center.X.toFixed(2) + ',' + center.Y.toFixed(2)"
    aria-label="战区地图"
    @pointerdown="down"
    @touchmove.prevent
    @pointermove="move"
    @pointerup="up"
    @pointercancel="clearPointer"
    @lostpointercapture="clearPointer"
    @contextmenu.prevent="emit('cancel')"
    @wheel.prevent="wheel"
  >
    <canvas ref="canvas" aria-hidden="true"></canvas>
  </div>
  <div v-if="!isReady" class="loading">正在展开地图…</div>
  <div class="minimap">
    <canvas
      :width="side * 2"
      :height="side * 2"
      ref="mini"
      @click="miniClick"
      title="点击查看地图位置"
    ></canvas>
    <button
      v-if="!draft && !scanning"
      class="chartToggle"
      title="打开战区图 (M)"
      aria-label="打开战区图"
      @click="emit('chart')"
    >
      <span>战区图</span>{{ Math.round(center.X) }},{{ Math.round(center.Y) }}
    </button>
    <div v-else><span>地图</span>{{ Math.round(center.X) }},{{ Math.round(center.Y) }}</div>
  </div>
  <div class="viewtools">
    <button
      v-if="!draft && !scanning"
      title="地图图层 (L)"
      aria-label="地图图层"
      :aria-pressed="!!overlay"
      @click="emit('layers')"
    >
      <svg
        width="22"
        height="22"
        viewBox="0 0 22 22"
        aria-hidden="true"
        fill="none"
        stroke="currentColor"
        stroke-width="2"
        stroke-linejoin="round"
      >
        <path d="M2 7L11 2L20 7L11 12Z" fill="currentColor" fill-opacity=".2" />
        <path d="M2 11L11 16L20 11M2 15L11 20L20 15" />
      </svg>
    </button>
    <button title="返回基地 (H)" aria-label="返回基地" @click="home"><Icon name="home" :size="21" /></button>
    <button title="定位机甲 (空格)" aria-label="定位机甲" @click="locate">
      <Icon name="locate" :size="21" />
    </button>
    <button class="zoom" aria-label="放大" @click="setZoom(1.2)">+</button>
    <button class="zoom" aria-label="缩小" @click="setZoom(0.83)">−</button>
  </div>
</template>
