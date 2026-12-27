import { occupied, type MapData, type Point, type State } from './game'

export const layers = {
  land: { label: '领地', key: '#88f6ba', guide: '绿色为家园与前哨范围 · 点格查看' },
  fire: { label: '火力', key: '#ffd477', guide: '金色为射程 · 斜纹为交叉火力' },
  sight: { label: '视野', key: '#90edf9', guide: '蓝色为实时视野 · 暗处为探索记录' },
}
export type Layer = keyof typeof layers
export type Overlay = { layer: Layer; cells: Int16Array; side: number }

// Only paint the player's own sources. A negative cell is unsurveyed, even
// if a source would reach it. Rectangles never extend into another island.
export function overlay(v: State, map: MapData, layer: Layer, moving = 0): Overlay {
  const side = map.Ground.length
  const cells = new Int16Array(side * side)
  const add = (
    at: Point,
    radius: number,
    square = true,
    region = map.Regions.find((r) => occupied(at, r, r.Width)),
  ) => {
    if (!region) return
    const right = Math.min(region.X + region.Width - 1, at.X + radius)
    const bottom = Math.min(region.Y + region.Width - 1, at.Y + radius)
    for (let y = Math.max(region.Y, at.Y - radius); y <= bottom; y++) {
      for (let x = Math.max(region.X, at.X - radius); x <= right; x++) {
        if (square || (x - at.X) ** 2 + (y - at.Y) ** 2 <= radius * radius) cells[y * side + x]++
      }
    }
  }
  if (layer === 'sight') {
    for (const zone of v.Sight) add(zone, zone.Radius, !!zone.Square, map.Regions[zone.Area])
  } else if (layer === 'land') {
    add(v.Me.Home, map.Ranges.home)
    for (const b of v.Me.Buildings) if (b.Kind === 'outpost') add(b, map.Ranges.outpost)
  } else {
    for (const b of v.Me.Buildings)
      if (b.Kind === 'tower' && b.ID !== moving && (b.RepairUntil || 0) <= v.Time) add(b, map.Ranges.tower)
  }
  const known = atob(v.Me.Seen)
  for (let i = 0; i < cells.length; i++) if (!known.charCodeAt(i)) cells[i] = -1
  return { layer, cells, side }
}
export function inspectTile(o: Overlay, map: MapData, at: Point) {
  const count = o.cells[o.side * at.Y + at.X]
  if (count < 0) return '尚未探索'
  const terrain = map.Ground[at.Y][at.X]
  if (o.layer === 'fire') return count ? count + ' 座己方炮塔覆盖' : '不在己方炮塔射程内'
  if (o.layer === 'sight') return count ? '实时视野 · ' + count + ' 个侦察源' : '已探索 · 当前不可见'
  if (terrain === '~' || terrain === '=') return terrain === '~' ? '水面不可建造' : '桥梁不可建造'
  return count ? '己方领地' : '己方领地外'
}

export function drawOverlay(
  c: CanvasRenderingContext2D,
  o: Overlay,
  left: number,
  top: number,
  right: number,
  bottom: number,
) {
  const { layer, cells, side } = o
  const col = layers[layer].key
  c.save()
  c.lineWidth = 1
  for (let y = top; y <= bottom; y++) {
    for (let x = left; x <= right; x++) {
      const i = y * side + x,
        count = cells[i]
      if (count < 0) continue
      const px = x * 16,
        py = y * 16
      const cross = layer === 'fire' && count > 1
      c.fillStyle = !count ? '#061b30a0' : cross ? '#ff864f68' : col + '35'
      c.fillRect(px, py, 16, 16)
      if (!count) continue
      c.fillStyle = col + '80'
      c.fillRect(px + 7, py + 7, 2, 2)
      if (cross) {
        c.beginPath()
        c.strokeStyle = '#ffd9a991'
        c.moveTo(px, py + 8)
        c.lineTo(px + 8, py)
        c.moveTo(px + 8, py + 16)
        c.lineTo(px + 16, py + 8)
        c.stroke()
      }
      c.fillStyle = col
      if (!x || cells[i - 1] <= 0) c.fillRect(px, py, 1, 16)
      if (x === side - 1 || cells[i + 1] <= 0) c.fillRect(px + 15, py, 1, 16)
      if (!y || cells[i - side] <= 0) c.fillRect(px, py, 16, 1)
      if (y === side - 1 || cells[i + side] <= 0) c.fillRect(px, py + 15, 16, 1)
    }
  }
  c.restore()
}
