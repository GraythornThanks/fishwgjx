import { type State, type Site, duration } from './game'

// A replacement can release only a held station, never a built outpost or
// an objective already under attack. The host also checks the holding time.
export function exchangeChoices(v: State) {
  return v.Sites.filter(
    (s) =>
      s.Kind === 'relay' &&
      s.Owner === v.Me.ID &&
      !v.Peers.some(({ Incoming: m }) => m?.Kind === 'relay' && m.Target === s.ID),
  )
}
export const organizing = (v: State) => v.ExpansionAt > v.War
export const remaining = (v: State) => duration((v.ExpansionAt - v.War) / v.Speed)

export function expansionBlock(v: State, target?: Site) {
  if (!organizing(v)) return ''
  const wait = '战线整备 · ' + remaining(v)
  if (target?.Kind !== 'relay' || (target.Owner >= 0 && target.Owner !== v.Leader)) return wait
  if (v.Me.ExchangeAt > v.War)
    return '可再次出征 · ' + duration((Math.min(v.ExpansionAt, v.Me.ExchangeAt) - v.War) / v.Speed)
  if (!exchangeChoices(v).length) return wait + ' · 无设施可换'
  return ''
}
