// Sprites are painted in native pixels and cached. One world tile is 16×16.
export const ink = '#122a39',
  dark = '#274355',
  navy = '#345971',
  steel = '#7395a5',
  ice = '#b6d4d9',
  white = '#f4f6df'
const orange = '#ed8632',
  gold = '#ffbc4c',
  sun = '#ffe696',
  blue = '#278ec5',
  cyan = '#56e6f0',
  red = '#e65343'
export function surface(w: number, h = w) {
  const c = document.createElement('canvas')
  c.width = w
  c.height = h
  const ctx = c.getContext('2d')!
  ctx.imageSmoothingEnabled = false
  return ctx
}
export function pen(c: CanvasRenderingContext2D) {
  function p(x: number, y: number, w: number, h: number, color: string) {
    c.fillStyle = color
    c.fillRect(Math.floor(x), Math.floor(y), w, h)
  }
  function sprite(x: number, y: number, lines: string[], dict: Record<string, string>) {
    lines.forEach((line, j) => {
      for (let i = 0; i < line.length; i++) if (dict[line[i]]) p(x + i, y + j, 1, 1, dict[line[i]])
    })
  }
  function slab(x: number, y: number, w: number, h: number, col = steel, top = ice, foot = dark) {
    p(x + 1, y, w - 2, h, ink)
    p(x, y + 1, w, h - 2, ink)
    p(x + 1, y + 1, w - 2, h - 2, col)
    p(x + 1, y + 1, w - 2, 1, top)
    p(x + 1, y + 1, 1, h - 4, top)
    p(x + w - 2, y + 2, 1, h - 3, foot)
    p(x + 1, y + h - 3, w - 2, 2, foot)
  }
  return { p, sprite, slab }
}
const cache = new Map<string, HTMLCanvasElement>()
export function art(kind: string, tint = cyan) {
  const key = kind + tint
  if (cache.has(key)) return cache.get(key)!
  const size =
    kind === 'hq'
      ? 48
      : ['barracks', 'mine', 'outpost', 'repair', 'ore'].includes(kind)
        ? 32
        : kind === 'mech'
          ? 20
          : 16
  const c = surface(size, size + 12),
    { p, slab, sprite } = pen(c)
  c.translate(0, 12)
  const n = size / 2
  if (!['ore', 'mech', 'wall', 'gate'].includes(kind)) {
    p(3, size - 4, size - 4, 5, '#192f3170')
    p(1, size - 6, size - 2, 5, '#21373285')
  }
  const stripe = (x: number, y: number, w: number) => {
    p(x, y, w, 3, ink)
    for (let i = 0; i < w - 2; i += 5) {
      p(x + i + 1, y, 3, 1, gold)
      p(x + i, y + 1, 3, 1, orange)
    }
  }
  const vents = (x: number, y: number, w: number, count: number) => {
    for (let i = 0; i < count; i++) {
      p(x, y + i * 3, w, 2, ink)
      p(x + 1, y + i * 3, w - 2, 1, navy)
    }
  }
  function antenna(x: number, y: number, h: number, col = red) {
    p(x, y, 2, h, ink)
    p(x, y + 1, 1, h - 3, ice)
    p(x - 1, y - 1, 4, 3, ink)
    p(x, y, 2, 1, col)
  }
  function flag(x: number, y: number, col: string) {
    p(x, y, 2, 17, ink)
    p(x, y, 1, 15, ice)
    p(x + 1, y, 12, 8, ink)
    p(x + 2, y + 1, 10, 6, col)
    p(x + 2, y + 1, 9, 1, sun)
    p(x + 2, y + 5, 10, 2, '#852c3469')
    p(x + 3, y + 2, 3, 3, white)
  }
  function door(x: number, y: number, w: number, h: number) {
    slab(x, y, w, h, steel, ice)
    p(x + 2, y + 2, w - 4, h - 2, ink)
    p(x + 3, y + 3, w - 6, 2, tint)
    p(x + 3, y + 6, w - 6, h - 7, dark)
    p(x + 4, y + 6, 1, h - 7, navy)
    p(x + Math.floor(w / 2), y + 6, 1, h - 6, ink)
  }
  switch (kind) {
    case 'hq':
      flag(23, -10, orange)
      antenna(8, -3, 15)
      slab(3, 11, 42, 34, navy, steel)
      slab(5, 6, 38, 33, steel, ice)
      slab(8, 2, 32, 29, ice, white, navy)
      slab(11, 5, 26, 16, blue, blue, navy)
      p(13, 7, 22, 9, tint)
      p(13, 7, 22, 2, '#c4ffff')
      p(13, 14, 22, 2, blue)
      for (let x = 14; x < 33; x += 5) p(x, 9, 1, 6, '#edfff83b')
      p(9, 22, 30, 1, white)
      p(9, 24, 30, 5, ink)
      p(10, 25, 28, 3, orange)
      p(10, 25, 28, 1, sun)
      for (const x of [0, 37]) {
        slab(x, 13, 11, 28, steel, white)
        slab(x + 1, 14, 9, 10, orange, sun)
        p(x + 2, 16, 7, 4, gold)
        vents(x + 2, 25, 7, 4)
        p(x + 3, 38, 5, 2, orange)
      }
      for (const x of [11, 32]) {
        p(x, 31, 5, 9, navy)
        p(x + 1, 32, 3, 6, tint)
      }
      // The research dome sits on the east wing within the HQ's existing footprint.
      sprite(
        35,
        0,
        [
          '....#####....',
          '..##wwwww##..',
          '.#wwtttttaa#.',
          '.#twtttttaa#.',
          '#twwttttaaab#',
          '#ttttttaaabb#',
          '#ttttaaaabbb#',
          '#aaaaabbbbbd#',
          '.#bbbbbbddd#.',
          '.###########.',
          '.#iiiiiiiii#.',
          '.#ddddddddd#.',
          '.###########.',
        ],
        { '#': ink, w: white, t: tint, a: blue, b: navy, d: dark, i: ice },
      )
      door(15, 30, 18, 16)
      p(16, 45, 16, 2, steel)
      stripe(17, 46, 14)
      break
    case 'barracks':
      slab(0, 4, 32, 26)
      slab(3, 0, 26, 26, navy, ice)
      slab(5, 1, 22, 13, blue, cyan, navy)
      for (let j = 0; j < 2; j++) {
        for (let i = 0; i < 6; i++) p(10 + i * 2, 4 + j * 4 + Math.floor(Math.abs(2.5 - i)), 2, 2, white)
      }
      p(5, 15, 22, 13, ink)
      stripe(5, 15, 22)
      vents(7, 19, 18, 3)
      for (const x of [1, 27]) {
        slab(x, 10, 4, 18)
        p(x + 1, 14, 2, 6, tint)
      }
      p(8, 29, 16, 2, ice)
      p(10, 29, 12, 1, steel)
      break
    case 'mine':
      slab(1, 7, 30, 22, navy)
      slab(3, 3, 21, 23, orange, sun)
      for (const x of [4, 20]) {
        slab(x, 0, 8, 16, orange, sun)
        p(x + 1, 2, 6, 6, gold)
        p(x + 2, 4, 4, 3, ink)
      }
      slab(7, 7, 18, 14, gold, sun, orange)
      slab(11, 9, 10, 8, dark, ink)
      p(14, 11, 4, 3, tint)
      p(13, 13, 6, 2, blue)
      stripe(4, 20, 24)
      vents(5, 24, 22, 2)
      p(6, 29, 20, 2, steel)
      break
    case 'outpost':
      flag(12, -8, tint)
      slab(1, 8, 30, 22)
      slab(4, 3, 24, 17, blue, ice)
      stripe(6, 13, 20)
      door(10, 16, 12, 14)
      break
    case 'repair':
      slab(1, 5, 30, 25)
      slab(4, 1, 24, 22, ice, white)
      p(13, 4, 6, 15, red)
      p(8, 9, 16, 5, red)
      vents(6, 24, 20, 2)
      break
    case 'wall':
      p(0, 1, 16, 15, ink)
      p(1, 1, 15, 11, navy)
      p(1, 1, 15, 2, ice)
      p(1, 3, 15, 5, steel)
      p(1, 8, 15, 1, '#526f7f')
      p(1, 10, 15, 2, dark)
      p(2, 13, 12, 1, navy)
      p(3, 4, 2, 2, ice)
      p(13, 4, 1, 2, navy)
      break
    case 'gate':
      p(0, 1, 16, 14, '#8e7753')
      slab(0, 0, 4, 16)
      slab(12, 0, 4, 16)
      stripe(2, 2, 12)
      p(1, 7, 2, 4, tint)
      p(13, 7, 2, 4, tint)
      break
    case 'tower':
      slab(0, 2, 16, 13, navy)
      slab(1, -3, 14, 13, steel, white)
      slab(3, -2, 10, 8, gold, sun, orange)
      p(5, 4, 6, 12, ink)
      p(6, 5, 4, 8, steel)
      p(6, 5, 1, 8, ice)
      p(4, 12, 8, 4, ink)
      p(5, 13, 6, 1, navy)
      break
    case 'landing':
      slab(0, 1, 16, 14, navy)
      p(3, 3, 10, 9, ink)
      for (const x of [2, 12]) {
        p(x, 2, 2, 3, tint)
        p(x, 10, 2, 3, tint)
      }
      for (let y = 0; y < 3; y++) p(5 + y, 6 + y * 2, 6 - y * 2, 2, white)
      break
    case 'rift':
      slab(1, 6, 14, 9)
      stripe(3, 10, 10)
      sprite(
        0,
        -8,
        [
          '.....######.....',
          '...##assssa##...',
          '..#saawwwwaas#..',
          '.#sawbbbbbbwas#.',
          '.#awbbaaaabbwa#.',
          '#aabbabwbbbabaa#',
          '#swbabbbbwbbaws#',
          '#swbabbwwbbbaws#',
          '#swbbbbwbbabaws#',
          '#swbbabbbbbbaws#',
          '#aabbbaaaabbbaa#',
          '.#awbbbbbbbbwa#.',
          '.#sawbbbbbbwas#.',
          '..#saawwwwaas#..',
          '...##assssa##...',
          '.....######.....',
        ],
        { '#': ink, a: tint, s: steel, w: white, b: '#5f4798' },
      )
      break
    case 'array':
      for (const x of [2, 7, 12]) {
        p(x, 0, 2, 9, ink)
        p(x, 0, 1, 9, ice)
        const y = x === 7 ? -7 : -3
        slab(x - 2, y, 6, 9, blue, ice)
        p(x, y + 2, 1, 5, tint)
        p(x - 1, y + 4, 4, 1, white)
      }
      slab(0, 6, 16, 9)
      vents(3, 9, 10, 2)
      break
    case 'archive':
      slab(1, 0, 14, 15)
      slab(3, -4, 10, 10, blue, white)
      p(6, -5, 4, 11, tint)
      p(4, -3, 2, 3, white)
      p(1, 6, 14, 2, ink)
      for (const x of [3, 7, 11]) p(x, 10, 2, 3, tint)
      antenna(12, -9, 12)
      break
    case 'dock':
      slab(0, 0, 16, 15, navy)
      slab(2, -4, 12, 13, ice, white)
      p(6, -2, 4, 9, red)
      p(4, 1, 8, 3, red)
      p(4, 10, 8, 2, tint)
      for (const x of [0, 13]) {
        p(x, 2, 3, 10, ink)
        p(x + 1, 3, 1, 7, gold)
      }
      break
    case 'uplink':
      slab(1, 6, 14, 9)
      p(6, -2, 4, 10, ink)
      p(7, 0, 2, 7, ice)
      slab(0, -5, 16, 8, blue, white)
      for (const x of [3, 12]) p(x, -3, 1, 4, tint)
      slab(5, -7, 6, 12, steel, white)
      p(7, -5, 2, 7, orange)
      p(2, 10, 12, 2, tint)
      break
    case 'fort':
      flag(2, -10, tint)
      slab(0, 1, 16, 14, navy)
      for (const x of [0, 11]) {
        slab(x, -2, 5, 16, steel, white)
        p(x + 1, 4, 3, 4, tint)
        p(x + 1, 0, 3, 2, ink)
      }
      p(5, 6, 6, 2, gold)
      p(6, 10, 4, 5, ink)
      break
    case 'tunnel':
      slab(0, 1, 16, 13, dark, steel, ink)
      slab(2, -3, 12, 7, navy, ice, ink)
      p(4, 3, 8, 11, ink)
      p(5, 4, 6, 1, tint)
      for (const x of [2, 12]) {
        p(x, 5, 2, 7, steel)
        p(x, 6, 2, 2, gold)
        p(x, 10, 2, 2, gold)
      }
      for (const x of [5, 10]) p(x, 7, 1, 9, ice)
      p(5, 11, 6, 1, steel)
      p(5, 14, 6, 1, steel)
      p(6, -1, 4, 2, gold)
      break
    case 'radar':
    case 'relay':
    case 'beacon':
      slab(1, 5, 14, 10)
      p(6, -3, 4, 10, ink)
      p(7, -2, 2, 8, white)
      sprite(
        0,
        -7,
        [
          '............##..',
          '.#.........#o#..',
          '#w#.......#.#...',
          '#ww#....##.#....',
          '#iaw#.##.##.....',
          '#iaaw##.#.......',
          '.siaaw##........',
          '.ssiaaw#........',
          '..ssiaaw#.......',
          '...sssiaw#......',
          '....sssss#......',
          '.....####.......',
        ],
        { '#': ink, s: navy, i: steel, w: white, a: ice, o: orange },
      )
      p(4, 8, 8, 2, tint)
      break
    case 'ruin':
      slab(1, 0, 6, 13, steel)
      slab(9, 3, 6, 10)
      p(1, -2, 10, 3, dark)
      p(2, -2, 8, 1, ice)
      p(5, 6, 6, 6, ink)
      p(6, 7, 4, 3, gold)
      break
    case 'camp':
      slab(0, 1, 16, 13, red, orange)
      slab(2, -4, 12, 12, red, gold)
      p(4, -1, 8, 4, ink)
      p(5, 0, 6, 1, gold)
      stripe(2, 8, 12)
      break
    case 'ore':
      for (const [x, y] of [
        [5, 6],
        [15, 3],
        [21, 10],
        [1, 14],
        [11, 13],
        [18, 18],
        [7, 19],
      ]) {
        sprite(
          x,
          y,
          [
            '...####....',
            '..#wwwb#...',
            '.#wwwibb#..',
            '#wwiibbb#..',
            '#iiibbbbn#.',
            '#iibbbnnn#.',
            '#ibbbnnnd#.',
            '#bbnnndd#..',
            '.######....',
          ],
          { '#': dark, w: white, i: '#ccecf2', b: '#93c4ce', n: '#5c8fa2', d: navy },
        )
      }
      break
    case 'mech':
      p(1, 16, 18, 4, '#152d387a')
      sprite(
        0,
        -1,
        [
          '.....##########.....',
          '....#wwwwwwwwww#....',
          '....#wiiiiiiiiw#....',
          '....#s########s#....',
          '....#d#tttttt#d#....',
          '....#s#bbbbbb#s#....',
          '..###s########s###..',
          '.#www#iiwwwwii#www#.',
          '#wwwww#wwwwww#wwwww#',
          '#ioooi#si##is#ioooi#',
          '#siiss#s#gg#s#ssiis#',
          '#ssss#ds#oo#sd#ssss#',
          '.####.dss##ssd.####.',
          '.#dd#..######..#dd#.',
          '.#ss#.###..###.#ss#.',
          '..##.#sis##sis#.##..',
          '.....#www##www#.....',
          '....#swww##wwws#....',
          '....#ssss##ssss#....',
          '....######.#####....',
        ],
        { '#': ink, w: white, i: ice, s: steel, d: dark, b: blue, t: tint, g: gold, o: orange },
      )
      break
  }
  cache.set(key, c.canvas)
  return c.canvas
}
