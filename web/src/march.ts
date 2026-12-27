import { clamp, dist, colors, type State, type Point, type March, type Support } from './game'
import { pen, ink } from './art'
import { vehicle } from './units'

function lead(m: March, war: number) {
  let low = 0,
    high = m.Times.length - 1
  while (low < high) {
    const mid = Math.ceil((low + high) / 2)
    if (m.Times[mid] <= war) low = mid
    else high = mid - 1
  }
  return low
}
function along(m: Pick<March, 'Route'>, step: number): Point {
  const i = Math.floor(Math.max(0, step))
  const a = m.Route[i],
    b = m.Route[i + 1] || a
  // The jump over sea is a discrete transit, never a line crossing the map.
  if (dist(a, b) > 1) return a
  const part = clamp(step - i, 0, 1)
  return { X: a.X + (b.X - a.X) * part, Y: a.Y + (b.Y - a.Y) * part }
}

// Times are authoritative per tile. Interpolate a visual position only
// between received snapshots. A long bridge or breach retains its own cost.
export function drawMarch(
  c: CanvasRenderingContext2D,
  v: State,
  m: March,
  id: number,
  war: number,
  t: number,
  preview = false,
) {
  const { p } = pen(c)
  const tint = colors[id] || '#ff8665'
  const k = preview ? 0 : lead(m, war)
  const dt = (m.Times[k + 1] || m.Times[k]) - m.Times[k]
  const step = k + (dt && !preview ? clamp((war - m.Times[k]) / dt, 0, 1) : 0)
  const pos = along(m, step)
  for (let j = k; j < m.Route.length; j++) {
    const pt = m.Route[j]
    const a = pt.X * 16 + 8,
      b = pt.Y * 16 + 8
    p(a - 2, b - 2, 5, 5, ink + 'cc')
    p(a - 1, b - 1, 3, 3, preview ? '#ffd77d' : tint)
    if ((j + Math.floor(t / 100)) % 6 === 0) p(a, b, 2, 2, '#fff7d2')
  }
  if (preview) {
    for (const tower of m.Batteries || []) {
      c.save()
      c.setLineDash([3, 3])
      c.strokeStyle = '#fc957b'
      c.strokeRect((tower.X - 5) * 16, (tower.Y - 5) * 16, 176, 176)
      c.restore()
    }
    return
  }
  const order = [2, 1, 0, 3, 4].filter((i) => m.Force[i] > 0)
  if (order.length === 1) while (order.length < Math.min(3, m.Force[order[0]])) order.push(order[0])
  const encounter = id < 0 ? v.Frontier.Siege?.Fight : v.Fights[id]
  const fighting = war >= m.Arrive
  const roles =
    fighting && encounter
      ? [...new Set(encounter.Units.filter((u) => u.Side === 0 && u.HP > 0 && u.Role < 5).map((u) => u.Role))]
      : order
  for (let j = Math.min(roles.length - 1, Math.floor(step), 3); j >= 0; j--) {
    const at = along(m, step - j)
    const before = along(m, step - j - 0.4)
    const role = roles[j]
    const x = Math.round(at.X * 16),
      y = Math.round(at.Y * 16)
    const bounce = role === 4 ? -3 + Math.round(Math.sin(t / 200)) : 0
    c.save()
    c.translate(x + 8, y + 8 + bounce)
    if (before.X > at.X) c.scale(-1, 1)
    c.drawImage(vehicle(role, tint), -8, -8)
    c.restore()
  }
  for (const h of m.Hits || []) {
    if (war - h.At > Math.max(3, v.Speed * 0.36) || h.Damage <= 0) continue
    const from = m.Batteries?.[h.Battery]
    if (!from) continue
    c.strokeStyle = '#ffb464'
    c.beginPath()
    c.moveTo(from.X * 16 + 8, from.Y * 16 + 7)
    c.lineTo(pos.X * 16 + 8, pos.Y * 16 + 8)
    c.stroke()
  }
  if (fighting) {
    const x = m.TargetAt.X * 16 + 8,
      y = m.TargetAt.Y * 16 + 8
    for (let j = 0; j < 5; j++) {
      const stage = (t / 260 + j * 0.33) % 1
      const a = j * 1.257
      p(x + Math.cos(a) * stage * 18, y + Math.sin(a) * stage * 18, 3, 3, stage < 0.5 ? '#fff6b3' : '#fd904a')
    }
    if (encounter) {
      const last = encounter.Summary[encounter.Summary.length - 1]
      const portion = last.HP[0] / Math.max(1, last.HP[0] + last.HP[1])
      p(x - 17, y - 17, 34, 5, ink)
      p(x - 16, y - 16, 32, 3, colors[m.Enemy] || '#ff8461')
      p(x - 16, y - 16, Math.round(32 * portion), 3, tint)
    }
  }
}

export function drawSupport(c: CanvasRenderingContext2D, plan: Support, war: number) {
  const route = plan.Route
  if (!route?.length) return
  const { p } = pen(c)
  const progress = clamp((war - plan.Start) / (plan.Arrive - plan.Start), 0, 1) * (route.length - 1)
  const tint = colors[plan.Owner]
  for (let i = Math.ceil(progress); i < route.length; i++) {
    p(route[i].X * 16 + 7, route[i].Y * 16 + 7, 3, 3, tint)
  }
  const roles = [2, 1, 0, 3, 4].filter((i) => plan.Force[i])
  roles.forEach((role, i) => {
    const pos = along({ Route: route }, progress - i)
    c.drawImage(vehicle(role, tint), Math.round(pos.X * 16), Math.round(pos.Y * 16))
  })
}
