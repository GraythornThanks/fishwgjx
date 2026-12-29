<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import type { Desk, Plan } from './market'

const props = defineProps<{ desk: Desk; plan: Plan; tick: number; target: number; zoom: boolean }>()
const emit = defineEmits<{ move: [cell: number]; inspect: [message: string] }>()
const map = ref<SVGSVGElement>()
const size = 40
const cols = props.plan.Grid[0].length
const point = (p: number) => [((p % cols) + 0.5) * size, (Math.floor(p / cols) + 0.5) * size]
const translate = (x: number, y: number) => 'translate(' + x + ' ' + y + ')'
const at = (p: number) => {
  const [x, y] = point(p)
  return translate(x, y)
}
const paths = (steps: number[]) => steps.map((n) => point(n).join(',')).join(' ')
const floor = computed(() => props.desk.Floor)
const me = computed(() => floor.value.Self)
const tiles = props.plan.Grid.flatMap((row, y) => [...row].map((v, x) => ({ v, x, y, p: y * cols + x })))
const blocks = tiles.filter(({ v }) => v !== '.')
const rows = props.plan.Grid.length
const width = cols * size,
  height = rows * size
const sight = computed(() => floor.value.Sight)
function visible(p: number) {
  return p >= 0 && (sight.value[Math.floor(p / cols)] & (1 << (p % cols))) !== 0
}
// Trace the outline through the doorways once per visited cell. The server
// still decides which cells contain an observable player or patrol.
const outlines = new Map<number, string>()
const rays = Array.from({ length: 360 }, (_, i) => {
  const theta = ((i + 0.5) * Math.PI) / 180
  return [Math.cos(theta), Math.sin(theta)]
})
const radius = props.plan.SightRadius + 0.5
const lit = computed(() => {
  if (props.desk.Watching) return ''
  const cell = me.value.Cell
  const cached = outlines.get(cell)
  if (cached) return cached
  const cx = cell % cols,
    cy = Math.floor(cell / cols)
  const points = rays.map(([dx, dy]) => {
    const sx = Math.sign(dx),
      sy = Math.sign(dy)
    const wx = Math.abs(1 / dx),
      wy = Math.abs(1 / dy)
    let tx = 0.5 * wx,
      ty = 0.5 * wy,
      x = cx,
      y = cy,
      dist = radius
    while (Math.min(tx, ty) < radius) {
      const next = Math.min(tx, ty)
      if (tx < ty) {
        x += sx
        tx += wx
      } else {
        y += sy
        ty += wy
      }
      if (props.plan.Grid[y]?.[x] !== '.') {
        dist = next
        break
      }
    }
    return Math.round((cx + 0.5 + dist * dx) * size) + ',' + Math.round((cy + 0.5 + dist * dy) * size)
  })
  const outline = 'M' + points.join('L') + 'Z'
  outlines.set(cell, outline)
  return outline
})
const shadow = computed(() => 'M0 0H' + width + 'V' + height + 'H0Z' + lit.value)
const camera = computed(() => {
  if (!props.zoom || props.desk.Watching) return 'none'
  const level = 1.85
  const [x, y] = point(me.value.Cell)
  const focus = (pos: number, length: number) =>
    100 * Math.max(1 - level, Math.min(0, 0.5 - (level * pos) / length))
  return 'translate(' + focus(x, width) + '%,' + focus(y, height) + '%) scale(' + level + ')'
})
// Draw the local player last so a visitor standing on the same tile cannot cover them.
const actors = computed(() =>
  floor.value.Players.map((a, id) => ({ ...a, id, mine: id === props.desk.Me }))
    .filter((a) => a.Cell >= 0 && props.desk.Seats[a.id].Active && (a.mine || visible(a.Cell)))
    .sort((a, b) => Number(a.mine) - Number(b.mine)),
)
const lamps = props.plan.Routes.map((route) =>
  route.map((w) => ({
    ...w,
    center: point(w.Cell),
    beam: [point(w.Cell).join(','), ...w.Beam.map(([x, y]) => x * size + ',' + y * size)].join(' '),
  })),
)
const step = computed(() => Math.floor(props.tick / props.plan.Pace))
const guards = computed(() =>
  lamps
    .map((route, i) => {
      const g = route[step.value % route.length]
      return { ...g, id: i }
    })
    .filter((g) => floor.value.Down[g.id] <= props.tick && visible(g.Cell)),
)
const labelBelow = computed(() => {
  const pos = me.value.Cell
  const row = Math.floor(pos / cols)
  if (row === 1) return true
  if (row === rows - 2) return false
  const above = (cell: number) =>
    Math.abs((cell % cols) - (pos % cols)) <= 1 && Math.floor(cell / cols) === row - 1
  return guards.value.some((g) => above(g.Cell)) || actors.value.some((a) => !a.mine && a.Cell === pos - cols)
})
const svgSize = '0 0 ' + width + ' ' + height
const patrols: (SVGGElement | null)[] = []
const beams: (SVGPolygonElement | null)[] = []
let runner: SVGGElement | null = null
function setRunner(el: unknown) {
  runner = el as SVGGElement | null
}
watch(
  me,
  (a) => {
    if (!a.Path?.length) runner?.setAttribute('transform', at(a.Cell))
  },
  { flush: 'post' },
)

// Interpolate around the authoritative patrol cell. Each guard stays
// within half a tile of the cell used for contact and detection. Only
// move the cone's apex; the ray endpoints remain blocked by the walls.
function paint(now: number) {
  const phase = now / props.plan.Pace - step.value - 0.5
  const f = Math.min(0.5, Math.abs(phase))
  for (const g of guards.value) {
    const route = lamps[g.id]
    const neighbor = route[(step.value + route.length + (phase < 0 ? -1 : 1)) % route.length].center
    const x = g.center[0] + (neighbor[0] - g.center[0]) * f
    const y = g.center[1] + (neighbor[1] - g.center[1]) * f
    patrols[g.id]?.setAttribute('transform', translate(x, y))
    const apex = beams[g.id]?.points.getItem(0)
    if (apex) {
      apex.x = x
      apex.y = y
    }
  }
  const a = me.value
  if (runner && a.Path?.length) {
    const [x, y] = point(a.Cell)
    const [u, v] = point(a.Path[0])
    const t = Math.max(0, Math.min(1, now - floor.value.Tick))
    runner.setAttribute('transform', translate(x + (u - x) * t, y + (v - y) * t))
  }
}
defineExpose({ paint })
function click(e: MouseEvent) {
  if (!map.value) return
  const rect = map.value.getBoundingClientRect()
  const x = Math.floor(((e.clientX - rect.left) * cols) / rect.width)
  const y = Math.floor(((e.clientY - rect.top) * props.plan.Grid.length) / rect.height)
  if (props.plan.Grid[y]?.[x] !== '.') {
    emit('inspect', '墙和设备不可通行，可以用来躲避视线')
    return
  }
  emit('move', y * cols + x)
}
</script>
<template>
  <div class="viewport" :class="{ zoom }">
    <svg
      ref="map"
      class="floor-map"
      :viewBox="svgSize"
      :style="{ transform: camera }"
      @click="click"
      aria-label="工厂俯视图，白环是你，暗处为战争迷雾，点击地面移动"
      role="img"
    >
      <defs>
        <pattern id="tiles" width="40" height="40" patternUnits="userSpaceOnUse">
          <path fill="#bdbdbd" d="M0 0h40v40H0z" />
          <path d="M40 0H0v40" fill="none" stroke="#999" stroke-width="1.4" />
          <path d="M0 40h40V0" fill="none" stroke="#ddd" />
          <path d="M4 4h1m30 31h1" stroke="#999" stroke-linecap="round" stroke-width="2" />
        </pattern>
        <pattern
          id="hatch"
          patternUnits="userSpaceOnUse"
          width="13"
          height="13"
          patternTransform="rotate(42)"
        >
          <rect width="13" height="13" fill="#ccc" />
          <rect width="6" height="13" fill="#333" />
        </pattern>
        <pattern id="belt" width="20" height="16" patternUnits="userSpaceOnUse">
          <rect width="20" height="16" fill="#585858" />
          <path d="M0 1h20M0 14h20" stroke="#303030" stroke-width="2" />
          <path d="M0 3h20" stroke="#888" stroke-width="2" />
        </pattern>
        <g id="box" stroke="#343434" stroke-linejoin="round">
          <rect x="-18" y="-15" width="37" height="36" rx="3" fill="#111" opacity=".3" stroke="none" />
          <rect x="-18" y="-18" width="36" height="35" rx="2" fill="#777" stroke-width="2" />
          <rect x="-18" y="-20" width="36" height="32" rx="2" fill="#d2d2d2" stroke-width="2" />
          <rect x="-14" y="-16" width="28" height="24" fill="#999" />
          <path d="M-14-16 14 8M14-16-14 8" stroke="#666" stroke-width="5" />
          <path d="M-14-17 14 7M14-17-14 7" stroke="#ddd" stroke-width="3" />
          <path d="M-13-17h1m25 25h-1m0-25h1M-13 8h1" stroke-width="2" stroke-linecap="round" />
        </g>
        <g id="machine" stroke="#282828" stroke-width="2">
          <rect x="-19" y="-16" width="38" height="36" rx="3" fill="#4b4b4b" />
          <rect x="-19" y="-20" width="38" height="35" rx="3" fill="#858585" />
          <circle cy="-3" r="13" fill="#353535" />
          <g fill="#bbb" stroke="none">
            <path d="M0-3Q-14-6-4-13Q0-15 0-3Q3-17 10-7Q13-3 0-3Q14 0 4 7Q0 10 0-3Q-3 12-10 1Q-12-3 0-3" />
          </g>
          <circle cy="-3" r="3.8" fill="#eee" />
          <path d="M-15-16h1m27 26h1" stroke-linecap="round" />
        </g>
        <g id="terminal" stroke="#202020" stroke-width="2.4" stroke-linejoin="round">
          <rect x="-33" y="-17" width="66" height="42" rx="5" fill="#000" opacity=".22" stroke="none" />
          <rect x="-34" y="-24" width="68" height="42" rx="4" fill="#666" />
          <rect x="-34" y="-27" width="68" height="39" rx="4" fill="#f0f0f0" />
          <path d="M-4-12h8V0h-8Z" fill="#444" />
          <rect x="-21" y="-34" width="42" height="27" rx="3" fill="#262626" />
          <rect x="-17" y="-30" width="34" height="18" fill="#fafafa" stroke="none" />
          <path d="m-14-16 8-7 5 5 12-9m-6 0h6v6" fill="none" />
          <rect x="-17" y="0" width="32" height="8" rx="1" fill="#aaa" stroke-width="1.5" />
          <path d="M-14 3h25m-25 2h25" stroke-width="1" stroke-dasharray="2 1" />
          <rect x="21" y="-3" width="6" height="9" rx="3" fill="#555" />
        </g>
        <g id="hat" stroke="#1a1a1a" stroke-width="2.6" stroke-linejoin="round">
          <ellipse cy="10" rx="20" ry="12" fill="#000" opacity=".2" stroke="none" />
          <rect x="-18" y="-2" width="36" height="20" rx="9" fill="#555" />
          <path d="M-12 1v17M12 1v17M-4 4v13M4 4v13" stroke="#eee" stroke-width="3" />
          <rect x="-14" y="-16" width="28" height="24" rx="10" fill="#252525" />
          <path d="M-7 0h3M4 0h3" stroke="#fff" stroke-width="3" stroke-linecap="round" />
          <path d="M-15-9q1-14 15-14t15 14L18-6Q0-1-18-6Z" fill="white" />
          <path d="M-4-12v-11h8v11" fill="#f6f6f6" />
          <path d="M-12-9h24" stroke="#888" stroke-width="1.4" />
        </g>
        <g id="spy" stroke="#111" stroke-width="2.8">
          <ellipse cy="12" rx="19" ry="11" fill="#000" opacity=".2" stroke="none" />
          <path d="M-13 1q-9 7-1 15l5-3v6h6l3-8 3 8h6v-6l5 3q8-8-1-15" fill="#222" stroke-linejoin="round" />
          <path d="M-15-6q-2-16 15-16T15-6v3Q15 8 0 8T-15-3Z" fill="#262626" />
          <path d="M-12-8h24l-2 8Q0 4-10 0Z" fill="#fff" stroke="none" />
          <path d="M-5-6v4M5-6v4" stroke-linecap="round" />
          <path d="M-10-13q10-5 20 0" fill="none" stroke="#777" stroke-width="2" />
          <path d="M-9 7q9 4 18 0" stroke="#f7f7f7" fill="none" stroke-width="2" />
        </g>
        <clipPath id="vision"><path :d="lit" /></clipPath>
        <pattern id="mist" width="8" height="8" patternUnits="userSpaceOnUse">
          <rect width="8" height="8" fill="#101010" opacity=".69" />
          <path d="M-2 2L2 -2 M0 8L8 0 M6 10L10 6" stroke="white" stroke-opacity=".045" stroke-width="1.5" />
        </pattern>
        <radialGradient
          id="falloff"
          gradientUnits="userSpaceOnUse"
          :cx="point(me.Cell)[0]"
          :cy="point(me.Cell)[1]"
          :r="size * radius"
        >
          <stop offset="0" stop-color="#fff" stop-opacity=".16" />
          <stop offset=".48" stop-color="#fff" stop-opacity="0" />
          <stop offset="1" stop-color="#111" stop-opacity=".57" />
        </radialGradient>
      </defs>
      <g v-once>
        <rect width="1080" height="680" fill="url(#tiles)" />
        <g fill="#e5e5e5" opacity=".48">
          <rect
            v-for="(p, i) in plan.Desks.slice(0, 4)"
            :key="i"
            :x="i % 2 ? 840 : 40"
            :y="i > 1 ? 520 : 40"
            width="200"
            height="120"
          />
        </g>
        <g stroke="#eee" stroke-width="3" opacity=".8" fill="none">
          <path d="M42 206h996M42 234h996M42 446h996M42 474h996" stroke-dasharray="20 13" />
          <path d="M286 235v210M314 235v210M766 235v210M794 235v210" />
          <path d="M446 235v210M474 235v210M606 235v210M634 235v210" stroke-dasharray="20 13" />
        </g>
        <g
          fill="#777"
          font-weight="900"
          font-family="monospace"
          font-size="24"
          text-anchor="middle"
          opacity=".7"
        >
          <text x="380" y="228">A</text>
          <text x="700" y="228">B</text>
          <text x="380" y="468">C</text>
          <text x="700" y="468">D</text>
        </g>
        <g v-for="b in blocks" :key="b.p" :transform="at(b.p)">
          <template v-if="b.v === '#'">
            <rect x="-20.4" y="-16" width="41" height="44" fill="#191919" opacity=".27" />
            <rect x="-20.4" y="-20" width="40.8" height="44" fill="#1a1a1a" />
            <path d="M-19-18H19V16H-19Z" fill="#424242" stroke="#555" stroke-width="1.5" />
            <path d="M-16-15H16" stroke="#666" stroke-width="2" />
            <path
              v-if="(b.x * 3 + b.y) % 7 === 1"
              d="M-13-9H13M-13-4H13M-13 1H13M-13 6H13"
              stroke="#222"
              stroke-width="3"
            />
          </template>
          <use v-else-if="b.v === 'c'" href="#box" />
          <use v-else-if="b.v === 'm'" href="#machine" />
        </g>
        <g stroke="#242424" stroke-width="3">
          <rect x="482" y="239" width="116" height="202" fill="#888" rx="7" />
          <rect x="494" y="246" width="92" height="188" fill="url(#belt)" rx="2" />
          <path d="M487 250v180m105-180v180" stroke="#ddd" stroke-dasharray="3 12" />
          <rect x="483" y="240" width="114" height="10" fill="url(#hatch)" />
          <rect x="483" y="430" width="114" height="10" fill="url(#hatch)" />
          <use href="#box" x="520" y="285" />
          <use href="#box" x="560" y="310" />
          <use href="#box" x="543" y="393" />
          <path d="m518 354 22-13 22 13" fill="none" stroke="#e5e5e5" stroke-width="5" />
        </g>
      </g>
      <path class="fog" :d="shadow" fill="url(#mist)" fill-rule="evenodd" />
      <path :d="lit" fill="url(#falloff)" />
      <template v-for="(desk, i) in plan.Desks" :key="desk">
        <g v-if="props.desk.Seats[i].Active" :transform="at(desk)" class="terminal">
          <use href="#terminal" :opacity="visible(desk) ? 1 : 0.36" />
          <g :transform="i % 2 ? 'translate(48 -12)' : 'translate(-48 -12)'">
            <rect
              x="-12"
              y="-13"
              width="24"
              height="26"
              rx="5"
              fill="#222"
              stroke="white"
              stroke-width="1.6"
            />
            <text text-anchor="middle" y="7" fill="white" font-size="20" font-weight="900">
              {{ i + 1 }}
            </text>
          </g>
        </g>
      </template>
      <g clip-path="url(#vision)">
        <polygon
          v-for="g in guards"
          :key="g.id"
          :ref="
            (el) => {
              beams[g.id] = el as SVGPolygonElement | null
            }
          "
          :points="g.beam"
          fill="#fff"
          fill-opacity=".62"
          stroke="#fff"
          stroke-width="2.3"
          stroke-linejoin="round"
        />
      </g>
      <g v-if="me.Path?.length">
        <polyline
          :points="paths([me.Cell, ...me.Path])"
          stroke="#fff"
          fill="none"
          stroke-dasharray="2 10"
          stroke-width="4"
          stroke-linecap="round"
        />
        <circle :transform="at(me.Path.at(-1)!)" r="12" fill="#151515" stroke="#fff" stroke-width="3" />
      </g>
      <g
        v-for="g in guards"
        :key="'hat' + g.id"
        class="patrol"
        :data-id="g.id"
        :ref="
          (el) => {
            patrols[g.id] = el as SVGGElement | null
          }
        "
        :transform="at(g.Cell)"
      >
        <circle
          v-if="g.id === target"
          r="25"
          stroke="#111"
          stroke-width="3"
          fill="#fff"
          stroke-dasharray="6 3"
        />
        <use href="#hat" />
        <g v-if="g.id === target" transform="translate(0 -36)">
          <rect x="-13" y="-13" rx="5" width="26" height="26" fill="#111" stroke="white" stroke-width="2" />
          <text fill="white" y="7" text-anchor="middle" font-weight="bold" font-size="20">E</text>
        </g>
        <path
          :transform="'rotate(' + g.Facing * 90 + ')'"
          d="m22-7 10 7-10 7z"
          stroke="#141414"
          fill="#fff"
          stroke-width="2"
        />
      </g>
      <g
        v-for="p in actors"
        :key="'p' + p.id"
        :data-id="p.id"
        :ref="p.mine ? setRunner : undefined"
        class="actor"
        :class="{ local: p.mine }"
        :transform="at(p.Cell)"
      >
        <g v-if="p.mine" class="locator">
          <circle r="30" fill="#111" stroke="#151515" stroke-width="3" />
          <circle r="27" fill="white" stroke="#fff" stroke-width="2" />
          <path
            :transform="labelBelow ? 'scale(1 -1)' : undefined"
            d="M-20-58Q-20-65-13-65H13Q20-65 20-58V-44Q20-38 13-38H7L0-30-7-38H-13Q-20-38-20-44Z"
            fill="#fff"
            stroke="#111"
            stroke-width="2.8"
            stroke-linejoin="round"
          />
          <text :y="labelBelow ? 59 : -44" text-anchor="middle" font-size="22" fill="#111" font-weight="900">
            你
          </text>
        </g>
        <use
          href="#spy"
          :transform="p.mine ? 'scale(1.13)' : undefined"
          :opacity="p.Hidden > tick ? 0.52 : 1"
        />
        <g v-if="!p.mine">
          <rect x="-14" y="-42" width="28" height="20" rx="7" fill="#111" stroke="white" stroke-width="1.8" />
          <text y="-26" text-anchor="middle" font-size="16" fill="white" font-weight="800">
            {{ p.id + 1 }}
          </text>
        </g>
        <g v-if="p.Alert > 0">
          <rect x="-21" y="22" width="42" height="8" fill="#fff" stroke="#111" stroke-width="2" />
          <rect x="-20" y="23" :width="(40 * p.Alert) / plan.AlertMax" height="6" fill="#111" />
          <text
            x="25"
            y="-12"
            font-size="26"
            font-weight="900"
            stroke="white"
            stroke-width="4"
            paint-order="stroke"
          >
            !
          </text>
        </g>
        <circle
          v-if="p.Hidden > tick"
          r="34"
          stroke="white"
          fill="none"
          stroke-width="3"
          stroke-dasharray="7 3"
        />
      </g>
    </svg>
  </div>
</template>
<style scoped>
.viewport {
  overflow: hidden;
  width: 100%;
  height: 100%;
  border-radius: 10px;
  background: #333;
}
.floor-map {
  display: block;
  width: 100%;
  height: 100%;
  transform-origin: 0 0;
  transition: transform 0.22s ease-out;
  cursor: crosshair;
  user-select: none;
  touch-action: manipulation;
}
.actor:not(.local) {
  transition: transform 0.2s linear;
}
@media (prefers-reduced-motion: reduce) {
  .actor:not(.local),
  .floor-map {
    transition: none;
  }
}
</style>
