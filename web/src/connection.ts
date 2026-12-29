import { onBeforeUnmount, onMounted, ref, shallowRef } from 'vue'
import type { MapData, State } from './game'
import { readFrame } from './stream'

export type AuthForm = { mode: 'login' | 'register'; username: string; password: string }
type SessionInfo = { username: string; available: number; bind: boolean; closed?: boolean }

type Command = Record<string, unknown>
interface Acknowledgement {
  state: State
  message: string
  replayed?: boolean
}
class ResponseError extends Error {
  constructor(
    readonly status: number,
    message: string,
    readonly state?: State,
  ) {
    super(message)
  }
}

export async function request<T>(path: string, body?: string, signal?: AbortSignal): Promise<T> {
  const controller = new AbortController()
  const abort = () => controller.abort()
  const timer = window.setTimeout(abort, 6000)
  signal?.addEventListener('abort', abort)
  try {
    const res = await fetch('/api/' + path, {
      signal: controller.signal,
      cache: 'no-store',
      method: body ? 'POST' : 'GET',
      headers: body ? { 'Content-Type': 'application/json' } : {},
      body,
    })
    const result = await res.json()
    if (!res.ok) throw new ResponseError(res.status, result.error || '主机暂时不可用', result.state)
    return result
  } finally {
    signal?.removeEventListener('abort', abort)
    clearTimeout(timer)
  }
}

function orderID() {
  return Array.from(crypto.getRandomValues(new Uint32Array(4)), (n) => n.toString(16).padStart(8, '0')).join(
    '',
  )
}

export function useConnection(flash: (msg: string) => void) {
  const v = shallowRef<State>()
  const map = shallowRef<MapData>()
  const live = ref(false)
  const joining = ref(false)
  const needsLogin = ref(false)
  const account = ref<SessionInfo>({ username: '', available: 4, bind: false })
  const error = ref('')
  let ws: WebSocket | undefined
  let reconnect = 0
  let attempts = 0
  let session = 0
  let sync = 0
  let disposed = false
  let pending = Promise.resolve(true)
  let directionPending = false

  function closeConnection() {
    clearTimeout(reconnect)
    ws?.close()
    ws = undefined
    live.value = false
    session++
  }
  function loginAgain(message = '登录已失效，请重新登录') {
    closeConnection()
    v.value = undefined
    map.value = undefined
    flash('')
    account.value = { ...account.value, username: '', bind: false }
    error.value = message
    history.replaceState(null, '', '/login')
    needsLogin.value = true
    const generation = session
    request<SessionInfo>('session').then((info) => {
      if (!disposed && generation === session && needsLogin.value) account.value = info
    }).catch(() => {})
  }
  function apply(current: State) {
    if (!v.value || disposed) return
    if (current.Me.ID !== v.value.Me.ID) {
      // A different tab switched the shared browser cookie.
      closeConnection()
      location.reload()
      return
    }
    if (current.Boot !== v.value.Boot) {
      // Loading the host again also picks up migrated map metadata and new assets.
      closeConnection()
      location.reload()
      return
    }
    if (current.Rev >= v.value.Rev) v.value = current
  }
  function retry() {
    if (disposed || !v.value || document.hidden) return
    clearTimeout(reconnect)
    live.value = false
    reconnect = window.setTimeout(refresh, Math.min(6000, 500 * 2 ** attempts++))
  }
  async function refresh() {
    if (!v.value || disposed || document.hidden) return
    const generation = session
    const current = ++sync
    try {
      const state = await request<State>('state')
      if (session !== generation || current !== sync || document.hidden) return
      apply(state)
      if (session !== generation) return
      if (!ws || ws.readyState > WebSocket.OPEN) connect()
      else if (ws.readyState === WebSocket.OPEN) live.value = true
    } catch (e) {
      if (session !== generation || current !== sync || document.hidden) return
      if (e instanceof ResponseError && e.status === 401) loginAgain()
      else retry()
    }
  }
  function connect() {
    if (disposed || !v.value || document.hidden) return
    clearTimeout(reconnect)
    const socket = new WebSocket(
      (location.protocol === 'https:' ? 'wss://' : 'ws://') + location.host + '/api/ws?changes=1',
    )
    ws = socket
    let base: State | undefined
    socket.onmessage = (event) => {
      if (ws !== socket) return
      try {
        base = readFrame(base, event.data)
      } catch {
        // Discard this chain immediately. A new socket always starts in full.
        ws = undefined
        socket.close()
        retry()
        return
      }
      apply(base)
      if (ws !== socket) return
      attempts = 0
      live.value = true
    }
    socket.onclose = () => {
      if (ws !== socket) return
      ws = undefined
      retry()
    }
  }
  async function enter(form?: AuthForm) {
    if (joining.value || disposed) return
    closeConnection()
    error.value = ''
    joining.value = true
    try {
      let state: State
      if (form) {
        const { mode, username, password } = form
        state = await request<State>(mode, JSON.stringify({ username, password }))
        account.value = { username, bind: false, available: state.Peers.filter((p) => !p.Claimed).length }
      } else {
        account.value = await request<SessionInfo>('session')
        if (!account.value.username) {
          needsLogin.value = true
          return
        }
        state = await request<State>('state')
      }
      map.value = await request<MapData>('map')
      v.value = state
      needsLogin.value = false
      history.replaceState(null, '', '/')
      connect()
    } catch (e) {
      needsLogin.value = true
      error.value = e instanceof ResponseError ? e.message : '暂时无法连接主机，请刷新重试。'
    } finally {
      joining.value = false
    }
  }

  async function logout() {
    if (joining.value || disposed) return
    joining.value = true
    try {
      await request('logout', '{}')
      loginAgain('')
    } catch (e) {
      flash(e instanceof ResponseError ? e.message : '退出失败，请检查连接后重试')
    } finally {
      joining.value = false
    }
  }

  async function deliver(cmd: Command, generation: number) {
    if (generation !== session || !v.value) return false
    if (v.value.Paused || !live.value) {
      flash(v.value.Paused ? '存档暂停，恢复后可继续操作' : '正在同步，操作尚未发送')
      return false
    }
    const payload = JSON.stringify({
      ...cmd,
      Seat: v.value.Me.ID + 1,
      Seq: v.value.Me.Seq + 1,
      Request: orderID(),
    })
    // Freeze both the request ID and the sequence. A WebSocket update may arrive
    // while the HTTP acknowledgement is lost. Reusing the bytes avoids charging again.
    for (let attempt = 0; attempt < 2; attempt++) {
      try {
        const ack = await request<Acknowledgement>('command', payload)
        if (generation !== session) return false
        apply(ack.state)
        flash(ack.message)
        return true
      } catch (e) {
        if (generation !== session) return false
        if (e instanceof ResponseError) {
          if (e.state) apply(e.state)
          if (e.status === 401) loginAgain()
          else flash(e.message)
          return false
        }
        if (attempt === 0 && live.value) continue
        live.value = false
        flash('回执未收到，正在同步，请核对战报')
        await refresh()
      }
    }
    return false
  }

  function send(cmd: Command) {
    const isDirection = cmd.Kind === 'step'
    if (isDirection && directionPending) return Promise.resolve(false)
    if (isDirection) directionPending = true
    const generation = session
    const frozen = JSON.parse(JSON.stringify(cmd)) as Command
    pending = pending
      .then(() => deliver(frozen, generation))
      .catch(() => {
        flash('操作已中断，请重新确认')
        return false
      })
      .finally(() => {
        if (isDirection) directionPending = false
      })
    return pending
  }
  function suspend() {
    clearTimeout(reconnect)
    ++sync
    const old = ws
    ws = undefined
    old?.close()
    live.value = false
  }
  function resume() {
    if (document.hidden) {
      suspend()
    } else if (v.value) {
      live.value = false
      void refresh()
    }
  }
  function pageRestored(e: PageTransitionEvent) {
    if (e.persisted) resume()
  }
  onMounted(() => {
    document.addEventListener('visibilitychange', resume)
    window.addEventListener('online', resume)
    window.addEventListener('pageshow', pageRestored)
    window.addEventListener('pagehide', suspend)
    void enter()
  })
  onBeforeUnmount(() => {
    disposed = true
    closeConnection()
    document.removeEventListener('visibilitychange', resume)
    window.removeEventListener('online', resume)
    window.removeEventListener('pageshow', pageRestored)
    window.removeEventListener('pagehide', suspend)
  })
  return { v, map, live, account, error, needsLogin, joining, enter, logout, send }
}
