<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { price } from './market'
const props = defineProps<{ quotes: number[][]; id: number; step: number }>()
const hover = ref<number>()
const values = computed(() => props.quotes.map((q) => q[props.id]))
const line = computed(() => {
  const list = values.value
  const high = Math.max(...list),
    low = Math.min(...list)
  const gap = Math.max(4, Math.ceil((high - low) / 3))
  const base = Math.round((high + low) / 2)
  const positions = list.map((v, i) => [(i * 596) / (list.length - 1) + 2, 90 - ((v - base) * 46) / gap])
  const ticks = [1.5, 0.5, -0.5, -1.5].map((t) => price(Math.round(base + t * gap), props.id))
  return {
    positions,
    ticks,
    points: positions.map(([x, y]) => x.toFixed(1) + ',' + y.toFixed(1)).join(' '),
  }
})
const spot = computed(() => line.value.positions[hover.value ?? values.value.length - 1])
function inspect(e: PointerEvent) {
  const el = e.currentTarget as HTMLElement
  const portion = (e.clientX - el.getBoundingClientRect().left) / el.clientWidth
  hover.value = Math.round(Math.min(1, Math.max(0, portion)) * (values.value.length - 1))
}
watch([() => props.id, () => props.step], () => {
  hover.value = undefined
})
</script>
<template>
  <div class="chart" :class="{ red: values.at(-1)! < values.at(-2)! }">
    <div class="plot" @pointermove="inspect" @pointerdown="inspect" @pointerleave="hover = undefined">
      <svg viewBox="0 0 600 180" preserveAspectRatio="none" aria-hidden="true">
        <defs>
          <linearGradient id="shade" x1="0" x2="0" y1="0" y2="1">
            <stop stop-color="currentColor" stop-opacity=".24" />
            <stop offset="1" stop-color="currentColor" stop-opacity=".01" />
          </linearGradient>
        </defs>
        <path
          d="M0 21H600M0 67H600M0 113H600M0 159H600"
          stroke="#dcdcdc"
          stroke-dasharray="4 5"
          vector-effect="non-scaling-stroke"
        />
        <polygon fill="url(#shade)" :points="'2,180 ' + line.points + ' 598,180'" />
        <polyline
          :points="line.points"
          fill="none"
          stroke="currentColor"
          stroke-width="3"
          stroke-linejoin="round"
          stroke-linecap="round"
          vector-effect="non-scaling-stroke"
        />
      </svg>
      <div class="dot" :style="{ left: spot[0] / 6 + '%', top: spot[1] / 1.8 + '%' }"></div>
      <div
        class="readout"
        v-if="hover !== undefined"
        :style="{ left: Math.max(15, Math.min(85, spot[0] / 6)) + '%' }"
      >
        {{
          hover < values.length - 1 - step
            ? '盘前'
            : hover === values.length - 1 - step
              ? '开盘'
              : '第' + (hover - values.length + 1 + step) + '次'
        }}
        {{ price(values[hover], id) }}
      </div>
    </div>
    <div class="axis">
      <span v-for="(tick, i) in line.ticks" :key="i">{{ tick }}</span>
    </div>
  </div>
</template>
<style scoped>
.chart {
  display: flex;
  gap: 16px;
  color: var(--gain);
  min-height: 104px;
  flex: 1;
  position: relative;
}
.chart.red {
  color: var(--loss);
}
.plot {
  flex: 1;
  position: relative;
  cursor: crosshair;
}
.plot svg {
  position: absolute;
  inset: 0;
  width: 100%;
  height: 100%;
}
.axis {
  display: flex;
  flex-direction: column;
  justify-content: space-around;
  font-size: 12px;
  color: #717171;
  text-align: right;
}
.dot {
  background: currentColor;
  border: 2px solid white;
  border-radius: 50%;
  width: 12px;
  height: 12px;
  position: absolute;
  transform: translate(-50%, -50%);
  box-shadow: 0 0 0 4px color-mix(in srgb, currentColor 18%, transparent);
}
.readout {
  position: absolute;
  top: -8px;
  transform: translateX(-50%);
  background: var(--ink);
  color: white;
  border-radius: 7px;
  font-size: 12px;
  padding: 5px 9px;
  white-space: nowrap;
  pointer-events: none;
}
</style>
