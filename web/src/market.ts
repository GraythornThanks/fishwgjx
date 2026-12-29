export type Asset = { Name: string; Symbol: string; Open: number; Cap: number }
export type Seat = {
  Active: boolean
  Name: string
  Bot: boolean
  Online: boolean
  Ready: boolean
  Confirmed: boolean
  Equity: number
  Score: number
}
export type Fill = {
  Forced?: boolean
  MarginCall?: boolean
  Loan?: number
  Leverage?: number
  Step: number
  Asset: number
  Units: number
  Price: number
  Fee: number
  Side: string
}
export type Desk = {
  Floor: Factory
  Demo: boolean
  Paused: boolean
  Watching: boolean
  Phase: 'waiting' | 'live' | 'break' | 'done'
  Tag: string
  Username: string
  Number: number
  Round: number
  Step: number
  Me: number
  Steps: number
  Rounds: number
  Duration: number
  Remaining: number
  Assets: Asset[]
  Signal: { News: string; Hint: string }
  Quotes: number[][]
  Seats: Seat[]
  Wallet: {
    Loans: number[]
    Leverage: number[]
    Cash: number
    Held: number[]
    Cost: number[]
    Seq: number
    Fills: Fill[] | null
  }
  Results: { Equity: number[]; Points: number[]; Raids: number[] }[] | null
}
export type Session = {
  adminURL: string
  username: string
  available: number
  closed: boolean
  bind: boolean
}
export const gold = 3
const money = new Intl.NumberFormat('en-US', { minimumFractionDigits: 2, maximumFractionDigits: 2 })
export const usd = (cents: number) => (cents < 0 ? '−' : '') + '$' + money.format(Math.abs(cents) / 100)
export const price = (cents: number, asset: number) => usd(cents * (asset === gold ? 10 : 1))
export const qty = (units: number, asset: number) => (asset === gold ? units / 10 + ' 克' : units + ' 股')
export const delta = (now: number, prior: number) =>
  (now > prior ? '+' : '') + ((now / prior - 1) * 100).toFixed(2) + '%'
export class RequestError extends Error {
  constructor(
    public status: number,
    message: string,
  ) {
    super(message)
  }
}
export async function request<T>(path: string, data?: object): Promise<T> {
  const resp = await fetch('/api/' + path, {
    method: data ? 'POST' : 'GET',
    cache: path === 'factory' ? 'no-cache' : 'no-store',
    signal: AbortSignal.timeout(8000),
    headers: data ? { 'Content-Type': 'application/json' } : {},
    body: data && JSON.stringify(data),
  })
  if (resp.status === 204) return undefined as T
  const json = await resp.json()
  if (!resp.ok) throw new RequestError(resp.status, json.error)
  return json
}

export type Actor = {
  Cell: number
  Alert: number
  Hidden: number
  Stunned: number
  Hits: number
  Kills: number
}
export type Runner = {
  Cell: number
  Alert: number
  Kills: number
  Serial: number
  Path: number[] | null
  Smokes: number
  Pulses: number
  Hidden: number
  Stunned: number
  Protected: number
  Locked: boolean
  Installed: boolean
  Raided: boolean[]
  Messages: string[] | null
}
export type Factory = {
  Tick: number
  Partial: number
  Down: number[]
  Players: Actor[]
  Self: Runner
  Profit: number
  Nearby: number
  Stealable: number
  StealBps: number
  Protection: number
  Stock: number[]
}
export type Plan = {
  Grid: string[]
  Desks: number[]
  Spawns: number[]
  TickMS: number
  Pace: number
  AlertMax: number
  Routes: { Cell: number; Facing: number; Beam: [number, number][] }[][]
  Catalog: { Code: string; Name: string; Detail: string; Price: number }[]
}
