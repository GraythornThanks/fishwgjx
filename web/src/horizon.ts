import { art, pen } from './art'

// One still, in the same native pixels as the map. No animation clock, server
// data or asset fetch is needed before a commander signs in.
export function paintHorizon(canvas: HTMLCanvasElement) {
  const scale = Math.max(2, Math.ceil(canvas.clientWidth / 640), Math.ceil(canvas.clientHeight / 360))
  const w = (canvas.width = Math.ceil(canvas.clientWidth / scale)),
    h = (canvas.height = Math.ceil(canvas.clientHeight / scale))
  if (!w || !h) return
  const c = canvas.getContext('2d')!
  c.imageSmoothingEnabled = false
  const { p } = pen(c)
  let seed = 724
  const random = (max: number) => {
    seed = (seed * 16807) % 2147483647
    return Math.floor((max * seed) / 2147483647)
  }
  const level = Math.floor(h * 0.63)
  const sky = c.createLinearGradient(0, 0, 0, level)
  for (const [y, color] of [
    [0, '#0b192d'],
    [0.36, '#183654'],
    [0.66, '#2b6a81'],
    [0.84, '#62a4a9'],
    [0.95, '#ebaa79'],
    [1, '#ec845f'],
  ] as const)
    sky.addColorStop(y, color)
  c.fillStyle = sky
  c.fillRect(0, 0, w, h)
  for (let i = 0; i < (w * h) / 290; i++) {
    const x = random(w),
      y = random(level * 0.8)
    p(x, y, 1, 1, ['#6390a7', '#3e647e', '#437890', '#c7d8dc', '#dceddc'][random(5)])
    if (random(29) === 0) {
      p(x - 1, y, 3, 1, '#94bdd3')
      p(x, y - 1, 1, 3, '#94bdd3')
      p(x, y, 1, 1, '#fafdee')
    }
  }
  const portrait = h > w
  const gutter = (canvas.clientWidth - 344) / (scale * 2)
  const moonX = Math.floor(portrait ? w * 0.19 : Math.max(14, Math.min(w * 0.18, gutter * 0.5))),
    moonY = Math.floor(h * (portrait ? (canvas.clientHeight < 740 ? 0.055 : 0.1) : 0.275)),
    r = Math.max(
      6,
      Math.floor(portrait ? Math.min(w * 0.09, moonY * 0.68) : Math.min(moonX * 0.449, h * 0.111)),
    )
  const halo = c.createRadialGradient(moonX, moonY, r * 0.5, moonX, moonY, r * 2)
  halo.addColorStop(0, '#9af3fa55')
  halo.addColorStop(1, '#9af3fa00')
  c.fillStyle = halo
  c.fillRect(moonX - r * 2, moonY - r * 2, r * 4, r * 4)
  for (let y = -r; y <= r; y++) {
    const half = Math.floor(Math.sqrt(r * r - y * y))
    p(moonX - half, moonY + y, 2 * half + 1, 1, '#bfe8de')
    const light = Math.ceil((r - y) * 0.28)
    if (light <= 2 * half)
      p(moonX - half + light, moonY + y, 2 * half + 1 - light, 1, y < 0 ? '#80bac3' : '#609ab2')
    if (y % 3 === 0 && half > light + 2)
      p(moonX + random(half) - light / 3, moonY + y, random(half / 2) + 1, 1, '#78b9c7')
  }
  for (let x = -2 * r; x < 2 * r; x++) {
    const y = Math.floor(-x * 0.31 + Math.sqrt(4 * r * r - x * x) * 0.11)
    p(moonX + x, moonY + y, 1, 2, '#e3bf87')
    p(moonX + x, moonY + y - 1, 1, 1, '#fae8b8')
    if (x * x + y * y > r * r + 2 * r)
      p(moonX + x, moonY + Math.floor(-x * 0.31 - Math.sqrt(4 * r * r - x * x) * 0.11), 1, 1, '#9eaca9')
  }
  for (let i = 0; i < w / 6; i++) {
    const x = random(w),
      y = level - random(level * 0.38)
    const span = 5 + random(30)
    p(x, y, span, 1, y > level * 0.86 ? '#ffd19b80' : '#8acae154')
    p(x + random(9), y - 1, Math.ceil(span / 2), 1, '#b9e2de35')
  }
  // A distant sunlit ridge, an inhabited valley and the near pine forest.
  function ridge(height: number, rough: number, body: string, edge: string, salt: number) {
    let noise = 0
    for (let x = 0; x < w; x++) {
      noise = noise * 0.85 + random(3) - 1
      const slope = Math.abs(x / w - 0.5)
      const face =
        Math.sin(x * 0.042 + salt) + Math.sin(x * 0.081 + salt) * 0.44 + Math.sin(x * 0.18 + salt * 0.8) * 0.2
      const y = Math.floor(h * (height - slope * 0.19 + face * rough) + noise)
      p(x, y, 1, h - y, body)
      if ((x < w * 0.48 && face < 1) || (x > w * 0.52 && face > -0.5)) p(x, y, 1, 1 + random(3), edge)
      if (salt === 9 && random(9) === 0) p(x, y + 3 + random(11), 1 + random(2), 1, '#fecc87')
    }
  }
  ridge(0.667, 0.039, '#45627a', '#bb8a79', 4)
  ridge(0.72, 0.048, '#314f6a', '#44718a', 9)
  ridge(0.795, 0.033, '#203f54', '#2c566b', 12)
  function pine(x: number, y: number, size: number, body: string, cap: string) {
    p(x, y - size, 1, size, body)
    for (let j = 1; j < size * 0.87; j++) {
      const half = Math.floor((j * 0.22 + 0.43) * (0.72 + (j % 5) * 0.08))
      p(x - half, y - size + j, 2 * half + 1, 1, body)
      if (j % 4 < 2) p(x + (x < w / 2 ? half : -half), y - size + j, 1, 1, cap)
    }
  }
  for (let i = 0; i < w * 0.85; i++) {
    const x = random(w)
    pine(x, h * (0.84 - 0.16 * Math.abs(0.5 - x / w)), 6 + random(h * 0.105), '#163343', '#265765')
  }
  const dockY = Math.floor(h * (portrait ? 0.87 : 0.81))
  for (let x = 0; x < w; x++) {
    const d = Math.abs(x / w - 0.5)
    const y = x < w * 0.31 ? dockY : Math.floor(h * (0.94 - 0.42 * d) + 3 * Math.cos(x * 0.16))
    p(x, y, 1, h - y, '#0d2031')
    p(x, y, 1, 1 + random(3), '#1e4252')
    if (x < w * 0.31) {
      p(x, dockY, 1, 2, x % 17 === 0 ? '#0e2131' : '#658691')
      if (x % 17 === 0) p(x, dockY + 2, 1, 6, '#1d3a47')
      if (x % 17 === 5) p(x, dockY + 5, 4, 1, '#daa05a')
    }
  }
  const post = Math.floor(w * 0.092)
  const aerial = Math.ceil(h * 0.27)
  for (const offset of [0, 4]) {
    p(post + offset, dockY - aerial, 1, aerial, '#102637')
    p(post + offset - 1, dockY - aerial - 1, 3, 2, '#122537')
  }
  p(post + 2, dockY - aerial - 10, 1, 11, '#132b41')
  p(post + 2, dockY - aerial - 10, 1, 1, '#fd986a')
  for (let j = 0; j < aerial; j++) p(post + Math.abs((j % 8) - 4), dockY - aerial + j, 1, 1, '#102637')
  for (let j = 0; j < post; j++)
    p(j, dockY - aerial + 6 + 7 * Math.sin((j / post) * Math.PI), 1, 1, '#1c3749')
  p(post - 3, dockY - aerial + 2, 11, 2, '#112639')
  p(post - 2, dockY - aerial + 1, 4, 1, '#efaf61')
  c.drawImage(art('mech', '#6de6d2'), Math.floor(w * 0.225) - 10, dockY - 31)
  for (let i = 0; i < w / 12; i++) {
    const x = w - random(w * 0.18)
    pine(x, h * 0.86, Math.floor(h * (0.12 + 0.3 * (x / w - 0.82) * 5)) + random(7), '#102638', '#204452')
  }
  for (let i = 0; i < w / 5; i++) {
    const x = random(w)
    const y = h - 1 - random(h * 0.09)
    p(x, y, 1 + random(6), 1, random(2) ? '#183446' : '#152a3a')
  }
}
