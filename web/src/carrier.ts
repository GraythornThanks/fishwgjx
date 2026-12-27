import { pen, surface, dark, steel, ice, ink } from './art'

// Four reactor lights on the hull correspond to the four personal objectives.
// Build the small set of battle silhouettes once in native pixel resolution.
const hulls = new Map<number, string>()
export function carrierURL(disabled: boolean[] = []) {
  const mask = disabled.reduce((n, v, i) => n + (Number(v) << i), 0)
  const last = hulls.get(mask)
  if (last) return last
  const ctx = surface(76, 42)
  const { p, slab } = pen(ctx)
  const shade = '#4c2939',
    red = '#cc4436',
    coral = '#ff8156',
    lamp = '#ffdb83',
    jet = '#8f3639'
  for (const flip of [false, true]) {
    ctx.save()
    if (flip) {
      ctx.translate(76, 0)
      ctx.scale(-1, 1)
    }
    // Swept armour wings with segmented leading edges.
    for (let x = 0; x < 30; x++) {
      const y = 6 + Math.floor(x / 3)
      const h = 4 + Math.floor(x / 2)
      p(x + 2, y, 1, h, ink)
      if (x > 0) p(x + 2, y + 1, 1, h - 2, shade)
      if (x > 1) {
        p(x + 2, y + 1, 1, 1, ice)
        p(x + 2, y + 2, 1, 2, steel)
        p(x + 2, y + 4, 1, Math.max(1, h - 6), dark)
        p(x + 2, y + 4, 1, 1, red)
      }
    }
    p(6, 4, 1, 7, steel)
    p(6, 3, 1, 2, coral)
    slab(4, 8, 6, 8, dark, ice, ink)
    slab(12, 12, 10, 10, red, coral, shade)
    p(14, 15, 5, 1, lamp)
    p(11, 20, 8, 3, ink)
    p(12, 21, 6, 1, red)
    slab(23, 10, 10, 19, steel, ice, dark)
    slab(25, 7, 6, 11, red, coral, shade)
    p(27, 9, 2, 4, shade)
    slab(30, 15, 8, 20, red, coral, jet)
    slab(32, 21, 6, 11, steel, ice, dark)
    p(32, 33, 4, 3, ink)
    p(33, 35, 2, 3, red)
    p(33, 35, 2, 1, lamp)
    p(18, 23, 2, 3, coral)
    ctx.restore()
  }
  slab(32, 9, 12, 14, red, coral, shade)
  slab(34, 4, 8, 13, steel, ice, dark)
  p(37, 0, 2, 7, ink)
  p(37, 0, 2, 2, coral)
  slab(30, 11, 16, 8, dark, ice, shade)
  p(33, 14, 10, 2, red)
  p(36, 14, 4, 2, lamp)
  slab(34, 20, 8, 17, red, coral, shade)
  p(37, 23, 2, 11, jet)
  p(36, 26, 4, 4, ink)
  p(37, 27, 2, 2, lamp)
  for (const [i, x] of [20, 27, 49, 56].entries()) {
    const y = i === 0 || i === 3 ? 21 : 27
    slab(x - 4, y - 4, 8, 8, disabled[i] ? steel : red, disabled[i] ? dark : coral, shade)
    p(x - 2, y - 2, 4, 4, ink)
    if (disabled[i]) {
      for (let n = 0; n < 4; n++) {
        p(x - 2 + n, y - 2 + n, 1, 1, '#82eed8')
        p(x - 2 + n, y + 1 - n, 1, 1, '#82eed8')
      }
    } else {
      p(x - 1, y - 2, 2, 4, coral)
      p(x - 2, y - 1, 4, 2, lamp)
    }
  }
  const url = ctx.canvas.toDataURL()
  hulls.set(mask, url)
  return url
}
