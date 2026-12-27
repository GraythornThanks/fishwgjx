import { surface } from './art'

// Stable pixel clouds on the unexplored side. All 16 pixels of an unknown
// cell remain opaque. Feathering extends only into already surveyed terrain.
const unit = 4
const cloudy = [
  [21, 44, 58],
  [23, 48, 63],
  [25, 51, 66],
  [27, 54, 69],
  [29, 57, 73],
]
const coast = [
  [42, 73, 82],
  [46, 81, 89],
  [57, 94, 99],
  [68, 107, 104],
]
export function createFog(rows: string[], initial: string) {
  const side = rows.length
  const dim = side * unit
  const mask = surface(dim)
  const pixels = mask.createImageData(dim, dim)
  const mini = surface(side * 2)
  const shade = new Uint8Array(dim * dim)
  for (let y = 0; y < dim; y++)
    for (let x = 0; x < dim; x++) {
      const height = Math.sin((x - y) / 9) + Math.cos(x / 15 + y / 17) + 0.6 * Math.sin(y / 3 + x / 7)
      shade[y * dim + x] = Math.max(0, Math.min(4, Math.round(height + 2)))
    }
  let prev = ''
  function update(seen: string) {
    const known = (x: number, y: number) =>
      x >= 0 && x < side && y >= 0 && y < side && seen.charCodeAt(y * side + x) > 0
    const dirty = new Uint8Array(side * side)
    if (!prev) dirty.fill(1)
    else
      for (let i = 0; i < dirty.length; i++) {
        if (prev.charCodeAt(i) === seen.charCodeAt(i)) continue
        const cx = i % side,
          cy = Math.floor(i / side)
        for (let y = Math.max(0, cy - 1); y <= Math.min(side - 1, cy + 1); y++) {
          dirty.fill(1, y * side + Math.max(0, cx - 1), y * side + Math.min(side, cx + 2))
        }
      }
    for (let i = 0; i < dirty.length; i++) {
      if (!dirty[i]) continue
      const x = i % side,
        y = Math.floor(i / side),
        lit = known(x, y)
      const left = known(x - 1, y) !== lit,
        right = known(x + 1, y) !== lit,
        up = known(x, y - 1) !== lit,
        down = known(x, y + 1) !== lit
      mini.fillStyle = lit
        ? rows[y][x] === '~'
          ? '#328b9b'
          : '#729d60'
        : x % 20 === 0 || y % 20 === 0
          ? '#375353'
          : '#263f46'
      mini.fillRect(2 * x, 2 * y, 2, 2)
      for (let iy = 0; iy < unit; iy++)
        for (let ix = 0; ix < unit; ix++) {
          const px = x * unit + ix,
            py = y * unit + iy,
            k = py * dim + px
          const d = Math.min(left ? ix : 4, right ? 3 - ix : 4, up ? iy : 4, down ? 3 - iy : 4)
          const noise = (px * 31 + py * 67 + px * py * 19) % 13
          const [r, g, b] = !lit && d === 0 && noise > 1 ? coast[Math.min(3, shade[k])] : cloudy[shade[k]]
          const alpha = lit ? (d === 0 ? 110 + noise * 5 : d === 1 ? 52 + noise * 2 : d === 2 ? 18 : 0) : 255
          const j = k * 4
          pixels.data[j] = r
          pixels.data[j + 1] = g
          pixels.data[j + 2] = b
          pixels.data[j + 3] = alpha
        }
    }
    mask.putImageData(pixels, 0, 0)
    prev = seen
  }
  update(initial)
  return { clouds: mask.canvas, mini: mini.canvas, update }
}
