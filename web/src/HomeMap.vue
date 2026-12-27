<script setup lang="ts">
import { ref, watchEffect } from 'vue'
import { type MapData, type Point, type State, colors } from './game'
import { type HomeChange } from './preview'
import { art } from './art'
const props = defineProps<{
  v: State
  map: MapData
  route?: Point[] | null
  guns?: Point[] | null
  changes?: HomeChange[]
}>()
// Render the exact home layout and the selected assault route even when
// the small-window drawer covers the main map. No second game loop.
const diagram = ref<HTMLCanvasElement>()
watchEffect(() => {
  const canvas = diagram.value
  if (!canvas) return
  const c = canvas.getContext('2d')!
  const local = props.v.Me
  const pieces = new Map(props.changes?.map((b) => [b.ID, b]))
  const visible = !!props.changes
  const x = (n: number) => (n - local.Home.X + 11) * 16
  const y = (n: number) => (n - local.Home.Y + 11) * 16
  c.fillStyle = '#142d38'
  c.fillRect(0, 0, 368, 368)
  for (let i = -11; i <= 11; i++)
    for (let j = -11; j <= 11; j++) {
      const t = props.map.Ground[j + local.Home.Y][i + local.Home.X]
      c.fillStyle = t === '~' ? '#25536c' : t === '=' ? '#856840' : '#244342'
      c.fillRect((i + 11) * 16, (j + 11) * 16, 15, 15)
    }
  for (const b of props.guns || []) {
    c.strokeStyle = '#70efce'
    c.fillStyle = '#70efce22'
    c.lineWidth = 2
    c.fillRect(x(b.X) - 80, y(b.Y) - 80, 176, 176)
    c.strokeRect(x(b.X) - 80, y(b.Y) - 80, 176, 176)
  }
  const blocks = local.Buildings.filter((b) => b.Zone === 0 && b.Kind !== 'outpost')
    .map((b) => pieces.get(b.ID) || b)
    .sort((a, b) => a.Y - b.Y)
  for (const b of blocks) {
    c.drawImage(art(b.Kind, colors[local.ID]), x(b.X), y(b.Y) - 12)
    if (visible && (b.Kind === 'hq' || b.Kind === 'barracks')) {
      const r = props.map.Catalog[b.Kind].Size * 8
      const dx = [0, -1, 0, 1][b.Dir],
        dy = [1, 0, -1, 0][b.Dir]
      c.fillStyle = '#ffd988'
      c.fillRect(x(b.X) + r + (r + 4) * dx - 3, y(b.Y) + r + (r + 4) * dy - 3, 6, 6)
    }
  }
  for (const b of pieces.values()) {
    const size = props.map.Catalog[b.Kind].Size * 16
    c.strokeStyle = b.Reason ? '#ff725b' : '#fbcd67'
    c.lineWidth = 3
    c.strokeRect(x(b.X) + 1.5, y(b.Y) + 1.5, size - 3, size - 3)
    if (b.Reason) {
      c.beginPath()
      c.moveTo(x(b.X) + 3, y(b.Y) + 3)
      c.lineTo(x(b.X) + size - 3, y(b.Y) + size - 3)
      c.moveTo(x(b.X) + size - 3, y(b.Y) + 3)
      c.lineTo(x(b.X) + 3, y(b.Y) + size - 3)
      c.stroke()
    }
  }
  if (!props.route?.length) return
  for (const at of props.route) {
    c.fillStyle = '#381f26'
    c.fillRect(x(at.X) + 1, y(at.Y) + 1, 14, 14)
    c.fillStyle = '#ff9168'
    c.fillRect(x(at.X) + 4, y(at.Y) + 4, 8, 8)
  }
  const start = props.route[0]
  c.drawImage(art('camp', '#ff9262'), x(start.X) - 8, y(start.Y) - 30, 32, 44)
})
</script>
<template>
  <canvas
    aria-label="家园布局，橙色为来袭路线，绿色为炮塔射程，金框标记改动，红叉标记冲突"
    ref="diagram"
    width="368"
    height="368"
  ></canvas>
</template>
