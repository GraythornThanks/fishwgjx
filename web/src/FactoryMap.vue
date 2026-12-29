<script setup lang="ts">
import { computed, ref, watch, nextTick } from 'vue'
import type { Desk, Plan } from './market'

const props = defineProps<{ desk: Desk; plan: Plan; tick: number; target: number; zoom: boolean }>()
const emit = defineEmits<{ move: [cell: number]; inspect: [message: string] }>()
const scroll = ref<HTMLDivElement>()
const map = ref<SVGSVGElement>()
const size = 40
const cols = props.plan.Grid[0].length
const point = (p: number) => [((p % cols) + 0.5) * size, (Math.floor(p / cols) + 0.5) * size]
const at = (p: number) => 'translate(' + point(p).join(' ') + ')'
const paths = (steps: number[]) => steps.map((n) => point(n).join(',')).join(' ')
const floor = computed(() => props.desk.Floor)
const me = computed(() => floor.value.Self)
const tiles = props.plan.Grid.flatMap((row, y) => [...row].map((v, x) => ({ v, x, y, p: y * cols + x })))
const blocks = tiles.filter(({ v }) => v !== '.')
const lamps = props.plan.Routes.map((route) =>
  route.map((w) => ({
    ...w,
    beam: [point(w.Cell).join(','), ...w.Beam.map(([x, y]) => x * size + ',' + y * size)].join(' '),
  })),
)
const guards = computed(() =>
  lamps.map((route) => route[Math.floor(props.tick / props.plan.Pace) % route.length]),
)
const svgSize = '0 0 ' + cols * size + ' ' + props.plan.Grid.length * size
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
watch([() => props.zoom, () => me.value.Cell], async ([on]) => {
  await nextTick()
  const el = scroll.value
  if (!el || !on || props.desk.Watching) return
  const [x, y] = point(me.value.Cell)
  el.scrollLeft = (x / (cols * size)) * el.scrollWidth - el.clientWidth / 2
  el.scrollTop = (y / (props.plan.Grid.length * size)) * el.scrollHeight - el.clientHeight / 2
})
</script>
<template>
  <div ref="scroll" class="viewport" :class="{ zoom }">
    <svg
      ref="map"
      class="floor-map"
      :viewBox="svgSize"
      @click="click"
      aria-label="工厂俯视图，点击地面移动，避开白色扇形视野"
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
          <path
            d="M-13 1q-9 7-1 15l5-3v6h6l3-8 3 8h6v-6l5 3q8-8-1-15"
            fill="#222"
            stroke-linejoin="round"
          />
          <path d="M-15-6q-2-16 15-16T15-6v3Q15 8 0 8T-15-3Z" fill="#262626" />
          <path d="M-12-8h24l-2 8Q0 4-10 0Z" fill="#fff" stroke="none" />
          <path d="M-5-6v4M5-6v4" stroke-linecap="round" />
          <path d="M-10-13q10-5 20 0" fill="none" stroke="#777" stroke-width="2" />
          <path d="M-9 7q9 4 18 0" stroke="#f7f7f7" fill="none" stroke-width="2" />
        </g>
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
      <template v-for="(desk, i) in plan.Desks" :key="desk">
        <g v-if="props.desk.Seats[i].Active" :transform="at(desk)" class="terminal">
          <use href="#terminal" />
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
      <g v-for="(g, i) in guards" :key="'beam' + i">
        <polygon
          v-if="floor.Down[i] <= tick"
          :points="g.beam"
          fill="#fff"
          fill-opacity=".63"
          stroke="#fff"
          stroke-width="2.3"
          stroke-linejoin="round"
        />
      </g>
      <g v-if="me.Path?.length">
        <polyline
          :points="paths([me.Cell, ...me.Path])"
          stroke="#171717"
          fill="none"
          stroke-dasharray="3 9"
          stroke-width="4"
          stroke-linecap="round"
        />
        <circle :transform="at(me.Path.at(-1)!)" r="12" fill="none" stroke="#151515" stroke-width="3" />
      </g>
      <g v-for="(g, i) in guards" :key="'hat' + i">
        <g v-if="floor.Down[i] <= tick" :transform="at(g.Cell)">
          <circle
            v-if="i === target"
            r="25"
            stroke="#111"
            stroke-width="3"
            fill="#fff"
            stroke-dasharray="6 3"
          />
          <use href="#hat" />
          <g v-if="i === target" transform="translate(0 -36)">
            <rect
              x="-13"
              y="-13"
              rx="5"
              width="26"
              height="26"
              fill="#111"
              stroke="white"
              stroke-width="2"
            />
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
      </g>
      <g v-for="(p, i) in floor.Players" :key="'p' + i">
        <g
          v-if="desk.Seats[i].Active && desk.Seats[i].Name"
          class="actor"
          :style="{ transform: 'translate(' + point(p.Cell)[0] + 'px,' + point(p.Cell)[1] + 'px)' }"
        >
          <circle
            v-if="i === desk.Me && !desk.Watching"
            r="25"
            fill="#fff"
            stroke="#161616"
            stroke-width="3"
            stroke-dasharray="5 3"
          />
          <use href="#spy" :opacity="p.Hidden > tick ? 0.48 : 1" />
          <rect
            x="-14"
            y="-42"
            width="28"
            height="20"
            rx="7"
            fill="#111"
            stroke="white"
            stroke-width="1.8"
          />
          <text y="-26" text-anchor="middle" font-size="16" fill="white" font-weight="800">
            {{ i === desk.Me && !desk.Watching ? '你' : i + 1 }}
          </text>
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
            r="28"
            stroke="white"
            fill="none"
            stroke-width="3"
            stroke-dasharray="7 3"
          />
        </g>
      </g>
    </svg>
  </div>
</template>
<style scoped>
.viewport {
  overflow: hidden;
  border-radius: 10px;
  background: #333;
}
.floor-map {
  display: block;
  width: 100%;
  cursor: crosshair;
  user-select: none;
  touch-action: manipulation;
}
.actor {
  transition: transform 0.14s linear;
}
.zoom {
  overflow: auto;
  max-height: 57dvh;
  overscroll-behavior: contain;
}
.zoom .floor-map {
  width: 185%;
  max-width: none;
}
@media (prefers-reduced-motion: reduce) {
  .actor {
    transition: none;
  }
}
</style>
