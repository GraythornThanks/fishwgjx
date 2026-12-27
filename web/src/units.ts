import { surface, pen, ink, ice, dark, white, steel, navy } from './art'

export const roles = ['侦察车', '突击机甲', '重型坦克', '自行火炮', '无人机', '炮塔', '要塞核心', '驾驶机甲']
export const abilities = [
  '高速探路 · 提升全队射程，善于防空',
  '近战主力 · 克制轻甲与火炮',
  '前排掩护 · 抗直射，防空较弱',
  '远程攻坚 · 克制重甲与炮塔',
  '空中侧击 · 克制火炮与重甲',
]
export const tactics = ['均衡', '集火', '掩护']
export const doctrine = [
  '优先接敌，各兵种自动选择克制目标。',
  '集中攻击敌方火炮、炮塔和受损单位。',
  '压低火力缓慢推进，减少炮击和拦截损伤。',
]

// All vehicle sprites face right. Leftward travel is mirrored at draw time.
const shapes = [
  [
    '....##..........',
    '....#t#.........',
    '....#d#.........',
    '...######.......',
    '..#wwttii##.....',
    '..#wss##bb###...',
    '.##ss##ttbiwi#..',
    '#wwiii#sssidwy#.',
    '#tts######ssty#.',
    '#ssd#ddssd##sd#.',
    '.#############..',
    '..#i#....#i#....',
    '..#d#....#d#....',
    '...#......#.....',
  ],
  [
    '....#######.....',
    '...#wwwwwww#....',
    '...#i#######....',
    '...#s#ttttt#....',
    '.###s#######....',
    '#wwi#ssssi#.....',
    '#ttt#wiwiy######',
    '#sss#t#s#diiii##',
    '.###si#s##dddd##',
    '..#ssd###.####..',
    '..##id#sd#......',
    '.#wws#.#ws#.....',
    '.#sid#.#is#.....',
    '.#ddd#.#dds#....',
    '.#####.#####....',
  ],
  [
    '................',
    '..#########.....',
    '.#dssdsdsdd#....',
    '#############...',
    '#wwwwwwiiii##...',
    '#wt#######s#####',
    '#it#wiwii#iwwww#',
    '#ss#sttss#ddddd#',
    '#sd#sddds#s#####',
    '#wt######isw#...',
    '#############...',
    '.#dsdsdsdsd#....',
    '..#########.....',
    '................',
  ],
  [
    '.............###',
    '............#ww#',
    '..........##si##',
    '........##iss#..',
    '.......#wsd##...',
    '..#####is##.....',
    '.#wwwi#s#.......',
    '.#tyti#d####....',
    '##sssd#iwwww#...',
    '#i####itttis#...',
    '#dsddddssssd#...',
    '.###########....',
    '..#s#.#s#.#s#...',
    '...#...#...#....',
  ],
  [
    '.####......####.',
    '#stts#....#stts#',
    '#t##t#....#t##t#',
    '#stis######sits#',
    '.##s#wwwwww#s##.',
    '...#wisiiiswi#..',
    '..#ds#ttttt#sd#.',
    '..#ds#bbbbb#sd#.',
    '...#i#######i#..',
    '.##s#issssi#s##.',
    '#stis######sits#',
    '#t##t#....#t##t#',
    '#stts#....#stts#',
    '.####......####.',
  ],
]
const cache = new Map<string, HTMLCanvasElement>()
const urls = new Map<string, string>()
export function vehicle(role: number, tint: string) {
  const key = role + tint
  const saved = cache.get(key)
  if (saved) return saved
  const c = surface(16)
  const { p, sprite } = pen(c)
  p(2, 13, 12, 2, '#14263366')
  sprite(0, 0, shapes[role] || shapes[1], {
    '#': ink,
    i: ice,
    w: white,
    d: dark,
    s: steel,
    b: navy,
    t: tint,
    y: '#ffb44f',
  })
  cache.set(key, c.canvas)
  return c.canvas
}
export function vehicleURL(role: number, tint = '#71eddf') {
  const key = role + tint
  if (!urls.has(key)) urls.set(key, vehicle(role, tint).toDataURL())
  return urls.get(key)!
}
