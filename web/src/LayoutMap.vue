<script setup lang="ts">
import { computed } from 'vue'
import { type Building, type State, type MapData, colors, dist, siteArt } from './game'
import { type LayoutPiece } from './preview'
import { surface, art, pen } from './art'
const props = defineProps<{ v: State; map: MapData; base: Building; pieces: LayoutPiece[] }>()
const emit = defineEmits<{ toggle: [index: number] }>()
const width = 15,
  cell = 16,
  r = 7
const palette = { blocked: '#ff916c', build: '#91f7c3', omit: '#95afbb', same: '#9ed5ed' }
const offset = (n: number, origin: number) => cell * (r + n - origin)
const x = (b: { X: number }) => offset(b.X, props.base.X)
const y = (b: { Y: number }) => offset(b.Y, props.base.Y)
const side = (kind: string) => cell * props.map.Catalog[kind].Size
const urlCache = new Map<string, string>()
function url(kind: string) {
  if (!urlCache.has(kind)) urlCache.set(kind, art(kind, colors[props.v.Me.ID]).toDataURL())
  return urlCache.get(kind)!
}
const ground = computed(() => {
  const c = surface(width * cell)
  const { p } = pen(c)
  const { X, Y } = props.base
  const rows = props.map.Ground
  const seen = atob(props.v.Me.Seen)
  for (let j = -r; j <= r; j++)
    for (let i = -r; i <= r; i++) {
      const px = X + i,
        py = Y + j
      const terrain = rows[py]?.[px]
      const known = terrain && seen.charCodeAt(py * rows.length + px)
      const left = (i + r) * cell,
        top = (j + r) * cell
      const col = !known
        ? '#0c1e2a'
        : terrain === '~'
          ? '#265672'
          : terrain === '='
            ? '#805e40'
            : Math.max(Math.abs(i), Math.abs(j)) > 6
              ? '#273a46'
              : '#34524b'
      p(left, top, cell - 1, cell - 1, col)
      if (known && terrain === '~') p(left + 4, top + 7, 8, 1, '#54839b')
    }
  for (const b of props.v.Me.Buildings) {
    if (dist(b, props.base) > 9) continue
    c.drawImage(art(b.Kind, colors[props.v.Me.ID]), x(b), y(b) - 12)
  }
  for (const a of [
    props.v.Me.Mech,
    ...props.v.Peers.filter((o) => o.ID !== props.v.Me.ID).map((o) => o.Mech),
  ]) {
    if (a && dist(a, props.base) <= r) c.drawImage(art('mech'), x(a) - 2, y(a) - 14)
  }
  for (const site of props.v.Sites) {
    if (dist(site, props.base) <= r) c.drawImage(art(siteArt(site, props.v.Me.ID)), x(site), y(site) - 12)
  }
  return c.canvas.toDataURL()
})
</script>
<template>
  <svg
    :viewBox="'0 0 ' + width * cell + ' ' + width * cell"
    role="group"
    aria-label="前哨工事分布，点击蓝图中的工事可取消或恢复选择"
  >
    <image x="0" y="0" :width="width * cell" :height="width * cell" :href="ground" />
    <rect x="16" y="16" width="208" height="208" fill="none" stroke="#739d9d" stroke-dasharray="4 2" />
    <g v-for="(b, i) in pieces" :key="i" :transform="'translate(' + x(b) + ' ' + y(b) + ')'">
      <image
        v-if="b.State !== 'same'"
        :opacity="b.State === 'omit' ? 0.33 : 0.9"
        :href="url(b.Kind)"
        :width="side(b.Kind)"
        :height="side(b.Kind) + 12"
        y="-12"
        pointer-events="none"
      />
      <rect
        x="1"
        y="1"
        :width="side(b.Kind) - 2"
        :height="side(b.Kind) - 2"
        :fill="palette[b.State] + '33'"
        :stroke="palette[b.State]"
        :stroke-width="b.State === 'blocked' ? 2 : 1"
        :stroke-dasharray="b.State === 'omit' ? '2 1' : undefined"
        :class="{ pick: b.State !== 'same' }"
        @click="emit('toggle', i)"
      >
        <title>{{ map.Catalog[b.Kind].Name }} ({{ b.X }}, {{ b.Y }}) {{ b.Reason || '' }}</title>
      </rect>
      <path
        v-if="b.State === 'blocked'"
        d="M4 4L12 12M4 12L12 4"
        stroke="#ffcc8d"
        stroke-width="2.5"
        pointer-events="none"
      />
    </g>
  </svg>
</template>
<style scoped>
svg {
  display: block;
  image-rendering: pixelated;
  width: min(100%, 250px);
  margin: 8px auto;
  border: 1px solid #516774;
  background: #203442;
}
.pick {
  cursor: pointer;
}
@media (max-height: 420px) {
  svg {
    width: 184px;
    margin: 4px auto;
  }
}
</style>
