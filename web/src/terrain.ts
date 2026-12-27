import { surface, pen } from './art'
import type { Point, Bounds } from './game'

export function terrain(rows: string[], homes: Point[], seed = 794417) {
  const r = (limit: number) =>
    Math.floor(((seed = (Math.imul(seed, 1664525) + 1013904223) >>> 0) / 4294967296) * limit)
  const density = rows.length ** 2 / 80 ** 2
  const n = rows.length * 16,
    c = surface(n),
    { p, sprite } = pen(c)
  const water = new Uint8Array(n * n),
    wood = new Uint8Array(n * n)
  const cell = (x: number, y: number) => rows[y >> 4]?.[x >> 4] ?? '~'
  p(0, 0, n, n, '#709d5c')
  for (let i = 0; i < 44500 * density; i++) {
    const x = r(n),
      y = r(n)
    const d = Math.cos(x * 0.042 + Math.sin(y * 0.07)) + Math.sin(y * 0.08) + Math.sin((x + y) * 0.022)
    p(
      x,
      y,
      3 + r(18),
      2 + r(7),
      (d > 0 ? ['#709c59', '#789f5c', '#7ea55f', '#739c58'] : ['#699557', '#638e53', '#6b9755', '#679259'])[
        r(4)
      ],
    )
  }
  // Warp the visible shore a few native pixels, keeping tile centers walkable.
  for (let y = 0; y < n; y++) {
    const dx = Math.sin(y / 14) * 2.5 + Math.sin(y / 5) * 1.2
    for (let x = 0; x < n; x++) {
      const a = cell(x + dx + r(3) - 1, y + Math.sin(x / 7) * 2 + Math.cos(x / 17) * 1.8 + r(3) - 1)
      if (a !== '.') water[y * n + x] = 1
    }
  }
  for (let y = 0; y < n; y++) {
    let prev = '',
      start = 0
    for (let x = 0; x <= n; x++) {
      const k = y * n + x
      function coast(a: number) {
        return (
          water[k + a] !== water[k] ||
          water[k - a] !== water[k] ||
          water[k + n * a] !== water[k] ||
          water[k - n * a] !== water[k]
        )
      }
      let col = ''
      if (x < n) {
        if (water[k]) col = coast(1) ? '#9ee1b7' : coast(3) ? '#50b3a0' : coast(6) ? '#319899' : '#2b838e'
        else if (coast(1) || coast(3)) col = coast(1) ? '#f2d38a' : '#d9b471'
        else if (coast(5)) col = '#94ac62'
      }
      if (col !== prev) {
        if (prev) p(start, y, x - start, 1, prev)
        prev = col
        start = x
      }
    }
  }
  for (let i = 0; i < 28000 * density; i++) {
    const x = r(n),
      y = r(n)
    if (!water[y * n + x]) continue
    p(x, y, r(8) + 1, 1, ['#45a3a2', '#318b94', '#59b6ac', '#227882'][r(4)])
    if (!r(40)) {
      p(x, y, 6, 2, '#1d5961')
      p(x + 1, y - 2, 5, 3, '#548e55')
      p(x + 2, y - 2, 3, 1, '#aed86a')
      if (!r(3)) p(x + 3, y - 3, 2, 2, '#fff5b2')
    }
  }
  function road(x: number, y: number, w: number, h: number) {
    for (let j = y - 2; j < y + h + 2; j++)
      for (let i = x - 2; i < x + w + 2; i++) {
        if (water[j * n + i]) continue
        const edge = Math.min(i - x, j - y, x + w - i, y + h - j)
        if (edge < 0 && r(4)) continue
        p(i, j, 1, 1, edge < 1 ? '#a89858' : r(8) ? '#bda365' : ['#d5b774', '#d4b070', '#a18a51'][r(3)])
      }
  }
  // A newly scouted base should only change its own patch of ground.
  const scenerySeed = seed
  for (const h of homes) {
    seed = (scenerySeed + h.X * 31 + h.Y * 7919) >>> 0
    const x = h.X * 16 + 8,
      y = h.Y * 16 + 8
    road(x - 6, y - 118, 12, 246)
    road(x - 123, y - 5, 237, 10)
    road(x - 68, y - 7, 12, 38)
    road(x + 34, y - 10, 10, 43)
    road(x - 63, y + 23, 104, 9)
  }
  seed = scenerySeed
  for (let j = 0; j < rows.length; j++)
    for (let i = 0; i < rows.length; i++) {
      if (rows[j][i] !== '=') continue
      const horiz =
        (cell(i * 16 - 8, j * 16 + 8) === '=' && cell(i * 16 + 24, j * 16 + 8) === '=') ||
        (rows.length === 80 ? [17, 18, 61, 62].includes(j) : rows[j][i - 1] === '.' && rows[j][i + 1] === '.')
      c.save()
      c.translate(i * 16 + 8, j * 16 + 8)
      if (!horiz) c.rotate(Math.PI / 2)
      p(-8, -8, 16, 16, '#4d4634')
      for (let x = -8; x < 8; x += 4) {
        p(x, -8, 3, 16, '#a87745')
        p(x, -8, 1, 16, '#dfaa61')
        p(x + 1, -6 + r(5), 1, 5, '#936139')
      }
      for (const edge of [-1, 1]) {
        const side = horiz
          ? cell(i * 16 + 8, j * 16 + 8 + 16 * edge)
          : cell(i * 16 + 8 + 16 * edge, j * 16 + 8)
        if (side === '=') continue
        const y = edge === 1 ? 5 : -8
        p(-8, y, 16, 3, '#533e30')
        p(-8, y, 16, 1, '#f3c275')
        p(-7, y - 1, 4, 5, '#4d3b2d')
        p(-6, y, 2, 2, '#d2924e')
      }
      c.restore()
    }
  for (let i = 0; i < 31500 * density; i++) {
    const x = r(n),
      y = r(n)
    if (water[y * n + x] || cell(x, y) !== '.') continue
    const flower = r(6) === 0,
      petal = r(4),
      rock = r(23) === 0
    if (homes.some((h) => Math.abs(x - h.X * 16 - 8) < 105 && Math.abs(y - h.Y * 16 - 8) < 72)) continue
    p(x, y, 2, 1, '#568251')
    p(x + 2, y - 1, 1, 2, '#9eb65c')
    if (flower) {
      p(x, y - 2, 1, 2, '#3f714a')
      p(x - 1, y - 2, 2, 1, ['#e8c951', '#ccd872', '#f4df9b', '#b2d36b'][petal])
    }
    if (rock) {
      p(x - 1, y, 6, 2, '#45684b')
      p(x, y - 2, 4, 3, '#8f9e81')
      p(x + 1, y - 2, 3, 1, '#ccd1a1')
    }
  }
  const trees: number[][] = []
  for (let k = 0; k < 12800 * density; k++) {
    const x = r(n),
      y = r(n)
    if (cell(x, y) !== '.' || water[y * n + x] || water[y * n + x + 5] || water[y * n + x - 5]) continue
    if (Math.sin(x / 26 + y / 32) + Math.cos(y / 19) + Math.sin(x / 13) < 0.14 && r(16)) continue
    if (
      homes.some((h) => {
        const a = Math.abs(x - h.X * 16 - 8),
          b = Math.abs(y - h.Y * 16 - 8)
        return (a < 118 && b < 86) || (a < 14 && b < 136) || (a < 146 && b < 16)
      })
    )
      continue
    if (wood[y * n + x]) continue
    for (let j = -6; j < 7; j++) wood.fill(1, (y + j) * n + x - 7, (y + j) * n + x + 7)
    trees.push([x, y])
  }
  const pine = [
    '.......#.......',
    '......#a#......',
    '......#l#......',
    '.....#ald#.....',
    '.....#llg#.....',
    '....#allgd#....',
    '....#llggd#....',
    '...#allggdd#...',
    '...#lgggddd#...',
    '..#llgdgdddd#..',
    '...##ggddd##...',
    '...#allggdd#...',
    '..#llgggdddd#..',
    '..#lggddgddd#..',
    '.#algdgdddgdd#.',
    '.#ggggdgddgdd#.',
    '#lgdgdddgdgddd#',
    '.##ddddddddd##.',
    '...#########...',
  ]
  for (const [x, y] of trees.sort((a, b) => a[1] - b[1])) {
    p(x - 6, y - 1, 16, 4, '#233e328f')
    p(x - 4, y + 2, 11, 2, '#284b3680')
    p(x - 2, y - 6, 5, 8, '#3a3c30')
    p(x - 1, y - 5, 2, 6, '#805c39')
    const type = (x * 11 + y * 7) % 3
    sprite(x - 7, y - 20, pine, {
      '#': '#21463a',
      d: ['#215a43', '#1e5740', '#235d46'][type],
      g: ['#367848', '#397243', '#2c7a51'][type],
      l: ['#619747', '#70a74e', '#479357'][type],
      a: ['#98b952', '#acd359', '#7fbc65'][type],
    })
  }
  return c.canvas
}

// A return from glance mode creates a new canvas but can reuse immutable
// terrain. Different hosts (and future maps) have separate row arrays.
const landscapes = new WeakMap<string[], { key: string; canvas: HTMLCanvasElement; drawn: number }>()
const biomes = [
  [67, 157, 139],
  [154, 123, 192],
  [203, 157, 77],
  [185, 106, 73],
  [144, 192, 203],
  [162, 105, 130],
]
function islandTerrain(rows: string[], id: number) {
  const layer = terrain(rows, [], 370005 + id * 3011)
  const c = layer.getContext('2d')!
  const [r, g, b] = biomes[id - 1]
  const frame = c.getImageData(0, 0, layer.width, layer.height)
  const data = frame.data
  // Recolour live vegetation by luminance. Bridges and water stay legible.
  for (let i = 0; i < data.length; i += 4) {
    if (data[i + 1] <= data[i] || data[i + 1] < data[i + 2] + 7) continue
    const brightness = (data[i + 1] * 2 + data[i] + data[i + 2]) / 516
    data[i] = r * brightness
    data[i + 1] = g * brightness
    data[i + 2] = b * brightness
  }
  c.putImageData(frame, 0, 0)
  return layer
}
export function landscape(rows: string[], homes: Point[], regions: Bounds[], level: number) {
  const key = homes.map((h) => h.X + ',' + h.Y).join('|')
  let cached = landscapes.get(rows)
  const tiles = (area: Bounds) =>
    rows.slice(area.Y, area.Y + area.Width).map((row) => row.slice(area.X, area.X + area.Width))
  if (!cached) {
    cached = { key: '', canvas: surface(rows.length * 16).canvas, drawn: 0 }
    landscapes.set(rows, cached)
  }
  const ctx = cached.canvas.getContext('2d')!
  if (key !== cached.key) {
    ctx.drawImage(terrain(tiles(regions[0]), homes), 0, 0)
    cached.key = key
  }
  while (cached.drawn < level - 2) {
    const id = ++cached.drawn,
      area = regions[id]
    ctx.drawImage(islandTerrain(tiles(area), id), area.X * 16, area.Y * 16)
  }
  return cached.canvas
}
