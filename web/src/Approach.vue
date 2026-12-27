<script setup lang="ts">
import { computed } from 'vue'
import { type March, type Point, duration, dist } from './game'

const props = defineProps<{ fast: March; detour: March; speed: number }>()
const avoid = defineModel<boolean>({ required: true })
const routes = computed(() => [props.fast, props.detour])
// A close-up of the last approach. Do not draw a straight line across an
// inter-island jump, or include any data from outside the current forecast.
function trail(m: March) {
  const parts: string[] = []
  let last: Point | undefined
  for (const tile of m.Route) {
    if (dist(tile, m.TargetAt) > 14) continue
    const join = last && dist(tile, last) === 1
    parts.push((join ? 'L' : 'M') + (tile.X - m.TargetAt.X) + ' ' + (tile.Y - m.TargetAt.Y))
    last = tile
  }
  return parts.join('')
}
const towers = computed(() => {
  const found = new Map<string, Point>()
  for (const m of routes.value) for (const b of m.Batteries || []) found.set(b.X + ',' + b.Y, b)
  return [...found.values()]
})
const shots = (m: March) => m.Batteries?.reduce((sum, b) => sum + b.Shots, 0) || 0
</script>

<template>
  <div class="approaches" aria-label="选择行军路线" role="group">
    <button v-for="(m, i) in routes" :key="i" :aria-pressed="avoid === !!i" @click="avoid = !!i">
      <span>{{ i ? '绕行' : '直达' }} · {{ m.Route.length - 1 }} 格</span>
      <svg viewBox="-13 -8 26 16" aria-hidden="true">
        <g
          v-for="b in towers"
          :key="b.X + ',' + b.Y"
          :transform="`translate(${b.X - m.TargetAt.X} ${b.Y - m.TargetAt.Y})`"
        >
          <rect
            x="-5.5"
            y="-5.5"
            width="11"
            height="11"
            fill="#ef795033"
            stroke="#ec9067"
            stroke-width=".22"
            stroke-dasharray=".6 .45"
          />
          <path
            d="M-0.8 -0.8H0.8V0.8H-0.8Z M0 -0.7V-1.7"
            fill="#ff986c"
            stroke="#ff986c"
            stroke-width=".45"
          />
        </g>
        <path :d="trail(m)" fill="none" stroke="currentColor" stroke-width=".6" stroke-linejoin="round" />
        <path d="M0 -1.1L1.1 0L0 1.1L-1.1 0Z" fill="#fff7cc" stroke="#18343f" stroke-width=".3" />
      </svg>
      <small>{{ duration((m.Arrive - m.Start) / speed) }} · 预计拦截 {{ shots(m) }} 次</small>
    </button>
  </div>
</template>
<style scoped>
.approaches {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 6px;
  margin-top: 8px;
}
.approaches button {
  display: block;
  text-align: center;
  background: #132a35;
  border: 1px solid #375767;
  padding: 5px 3px;
  color: #b4c6ce;
  line-height: 1.3;
  font-size: 13px;
  border-radius: 3px;
  font-weight: 650;
}
.approaches button[aria-pressed='true'] {
  border-color: var(--gold);
  background: #394739;
  color: var(--gold);
  box-shadow: inset 0 -2px 0 var(--gold);
}
.approaches button[aria-pressed='true'] small {
  color: #fff5da;
}
svg {
  display: block;
  width: calc(100% - 4px);
  height: 53px;
  margin: 4px auto;
  background-color: #0e222c;
  background-image:
    linear-gradient(#7995ae11 1px, transparent 1px), linear-gradient(90deg, #7995ae11 1px, transparent 1px);
  background-size: 10px 10px;
}
small {
  display: block;
  font-size: 12px;
  font-weight: 500;
  font-variant-numeric: tabular-nums;
}
</style>
