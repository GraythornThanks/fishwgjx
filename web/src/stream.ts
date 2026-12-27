import type { State } from './game'

interface Changes {
  Base: number
  Boot: string
  Rev: number
  Set?: Partial<Omit<State, 'Me' | 'Boot' | 'Rev'>>
  Me?: Partial<State['Me']>
  Fog?: { At: number; Text: string }[]
}

function applyFog(source: string, spans: NonNullable<Changes['Fog']>) {
  let last = 0
  const out: string[] = []
  for (const { At, Text } of spans) {
    if (
      !Number.isSafeInteger(At) ||
      At < last ||
      typeof Text !== 'string' ||
      !Text.length ||
      At + Text.length > source.length ||
      !/^[A-Za-z0-9+/=]+$/.test(Text)
    )
      throw new Error('地图更新不完整')
    out.push(source.slice(last, At), Text)
    last = At + Text.length
  }
  return out.join('') + source.slice(last)
}

// Keep an independent chain per socket. HTTP acks can be newer or older than
// a frame in flight. Mixing the two chains could resurrect a canceled order.
export function readFrame(previous: State | undefined, raw: string): State {
  const message = JSON.parse(raw) as State | Changes
  if (!Number.isSafeInteger(message.Rev) || typeof message.Boot !== 'string') throw new Error('缺少世界进度')
  if (!('Base' in message)) {
    if (!Number.isInteger(message.Me?.ID) || !message.Me.Seen || !message.Peers)
      throw new Error('缺少席位状态')
    return message
  }
  if (
    !previous ||
    message.Boot !== previous.Boot ||
    message.Base !== previous.Rev ||
    message.Rev <= previous.Rev
  )
    throw new Error('世界状态需要重新同步')
  if (message.Me?.ID != null && message.Me.ID !== previous.Me.ID) throw new Error('席位已变化')
  let me = previous.Me
  if (message.Me || message.Fog) {
    me = { ...previous.Me, ...message.Me }
    if (message.Fog) me.Seen = applyFog(previous.Me.Seen, message.Fog)
  }
  return { ...previous, ...message.Set, Me: me, Rev: message.Rev, Boot: previous.Boot }
}
