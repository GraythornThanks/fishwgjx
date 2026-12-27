import { pen, surface } from './art'
import { type Bounds, type MapData, type Point, type State, occupied, colors } from './game'

export interface Marker {
  key: string
  name: string
  at: Point
  icon: string
  owner: number
  detail: string
  alert?: boolean
  signal?: boolean
}

const water = '#245a75'
const bridge = '#c49863'
const colorsLand = ['#698d61', '#6c9867', '#749d6e', '#7ba371']

// Each tile occupies six physical pixels. The chart never looks at hidden
// terrain or draws a route segment across the sea between portal endpoints.
export function survey(map: MapData, region: Bounds, seen: string) {
  const n = region.Width
  const ctx = surface(n * 6)
  const { p } = pen(ctx)
  const side = map.Ground.length
  let known = 0
  for (let y = 0; y < n; y++) {
    for (let x = 0; x < n; x++) {
      const px = x * 6,
        py = y * 6
      const worldX = x + region.X,
        worldY = y + region.Y
      const seed = (x * 13 + y * 47 + x * y * 3) % 29
      if (!seen.charCodeAt(worldY * side + worldX)) {
        p(px, py, 6, 6, (x + y) % 2 ? '#172e3c' : '#162d3a')
        if (seed < 3) p(px + 2, py + 2, 2, 1, '#284355')
        continue
      }
      known++
      const type = map.Ground[worldY][worldX]
      p(px, py, 6, 6, type === '~' ? water : type === '=' ? bridge : colorsLand[seed % 4])
      if (type === '~' && seed < 7) p(px + 1, py + 2, 4, 1, '#387897')
    }
  }
  for (let i = 0; i < n; i += 8) {
    p(i * 6, 0, 1, n * 6, '#b5e0da23')
    p(0, i * 6, n * 6, 1, '#b5e0da23')
  }
  return { image: ctx.canvas, percent: ((known * 100) / (n * n)).toFixed(1) }
}

export function chart(
  canvas: HTMLCanvasElement,
  terrain: HTMLCanvasElement,
  region: Bounds,
  v: State,
  markers: Marker[],
  cursor?: Point,
  preview?: Point[],
  stops?: Point[],
) {
  const n = region.Width
  if (canvas.width !== terrain.width) canvas.width = canvas.height = terrain.width
  const ctx = canvas.getContext('2d')!
  const { p } = pen(ctx)
  ctx.imageSmoothingEnabled = false
  ctx.drawImage(terrain, 0, 0)
  const xOf = (a: Point) => (a.X - region.X) * 6 + 3,
    yOf = (a: Point) => (a.Y - region.Y) * 6 + 3
  const size = n === 80 ? 2 : 1
  const inside = (a: Point) => occupied(a, region, n)
  const sites = v.Sites.filter(inside)
  for (const b of markers) {
    if (b.icon !== 'outpost' && b.icon !== 'hq') continue
    const side = b.icon === 'hq' ? 10 : 6
    const start = xOf(b.at) - side * 6 - 3,
      top = yOf(b.at) - side * 6 - 3,
      edge = (side * 2 + 1) * 6
    const col = colors[b.owner]
    p(start, top, edge, edge, col + '29')
    ctx.strokeStyle = col + 'c0'
    ctx.lineWidth = size
    ctx.strokeRect(start, top, edge, edge)
  }
  for (const s of sites) {
    if (s.Owner < 0) continue
    p(xOf(s) - 13 * size, yOf(s) - 13 * size, 26 * size, 26 * size, colors[s.Owner] + '40')
  }
  function path(start: Point, route: Point[] | null | undefined, color: string) {
    if (!route?.length) return
    ctx.beginPath()
    for (let i = -1; i < route.length; i++) {
      const at = i < 0 ? start : route[i]
      if (!inside(at)) continue
      const prev = i <= 0 ? start : route[i - 1]
      if (i === -1 || !inside(prev)) ctx.moveTo(xOf(at), yOf(at))
      else ctx.lineTo(xOf(at), yOf(at))
    }
    ctx.lineWidth = size * 1.5
    ctx.strokeStyle = color
    ctx.setLineDash([size * 3, size * 2])
    ctx.stroke()
    ctx.setLineDash([])
  }
  path(v.Me.Mech, v.Me.Route, '#d8ffdc')
  path(v.Me.Mech, preview, '#ffd45f')
  if (v.Me.March?.Route?.length) path(v.Me.March.Route[0], v.Me.March.Route, '#ffe0a1')
  for (const m of markers) {
    const x = xOf(m.at),
      y = yOf(m.at),
      k = m.icon
    const color = m.alert
      ? '#ff6756'
      : m.owner >= 0
        ? colors[m.owner]
        : k === 'camp'
          ? '#ff8c64'
          : k === 'landing'
            ? '#9bbaff'
            : '#ffda78'
    function rect(dx: number, dy: number, w: number, h: number, c: string) {
      p(x + dx * size, y + dy * size, w * size, h * size, c)
    }
    if (m.signal) {
      rect(-2, -9, 3, 12, '#0c2331')
      rect(-1, -9, 9, 7, '#0c2331')
      rect(-1, -8, 1, 10, '#fff7bd')
      rect(0, -8, 7, 3, color)
      rect(0, -5, 5, 2, color)
    } else if (k === 'mech') {
      rect(-3, -3, 7, 7, '#0b202f')
      rect(-2, -2, 5, 5, '#fafaff')
      rect(-1, -1, 3, 3, color)
    } else if (k === 'hq' || k === 'outpost') {
      rect(-6, -5, 13, 11, '#0c2331')
      rect(-5, -4, 11, 9, color)
      rect(-3, -2, 7, 5, '#193140')
      if (k === 'hq') rect(-1, -1, 3, 3, '#f4ffee')
    } else {
      for (let row = -5; row <= 5; row++) {
        const r = 5 - Math.abs(row)
        rect(-r, row, 2 * r + 1, 1, '#0c2331')
        if (r > 0) rect(1 - r, row, 2 * r - 1, 1, color)
      }
      rect(-1, -1, 3, 3, k === 'camp' || m.alert ? '#ffffff' : '#243346')
    }
  }
  const plan = stops || v.Me.Waypoints || []
  for (let i = 0; i < plan.length; i++) {
    const pt = plan[i]
    if (!inside(pt)) continue
    const x = xOf(pt),
      y = yOf(pt)
    p(x - 7 * size, y - 7 * size, 14 * size, 14 * size, '#0f202b')
    p(x - 6 * size, y - 6 * size, 12 * size, 12 * size, '#ffd66e')
    ctx.font = 'bold ' + size * 10 + 'px monospace'
    ctx.textAlign = 'center'
    ctx.fillStyle = '#0f202b'
    ctx.fillText(String(i + 1), x, y + 4 * size)
  }
  if (!cursor) return
  for (const i of [-1, 1])
    for (const j of [-1, 1]) {
      const x = xOf(cursor) + i * size * 9,
        y = yOf(cursor) + j * size * 9
      const dx = x - (i > 0 ? 4 : 0) * size,
        dy = y - (j > 0 ? 4 : 0) * size
      p(dx - 1, y - 1, size * 5 + 2, size + 2, '#111c29')
      p(x - 1, dy - 1, size + 2, size * 5 + 2, '#111c29')
      p(dx, y, size * 5, size, '#fff7bd')
      p(x, dy, size, size * 5, '#fff7bd')
    }
}
