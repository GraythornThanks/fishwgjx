<script setup lang="ts">
import { onMounted, onBeforeUnmount, ref, shallowRef } from 'vue'
import type { MapData, State } from './game'
import Play from './Play.vue'
import Icon from './Icon.vue'
const v = shallowRef<State>(),
  map = shallowRef<MapData>()
const code = ref(''),
  needsCode = ref(false),
  live = ref(false),
  error = ref(''),
  toast = ref('')
let timer: number,
  socket: WebSocket | undefined,
  reconnect: number,
  shutdown = false
const flash = (msg: string) => {
  if (!msg) return
  toast.value = msg
  clearTimeout(timer)
  timer = window.setTimeout(() => (toast.value = ''), 2800)
}
function apply(state: State) {
  if (!v.value || state.Rev >= v.value.Rev) v.value = state
}
async function api(path: string, body?: object) {
  const res = await fetch(
    '/api/' + path,
    body
      ? { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(body) }
      : { cache: 'no-store' },
  )
  const result = await res.json()
  if (result.state) apply(result.state)
  if (!res.ok) throw new Error(result.error || '主机暂时不可用')
  return result
}
function connect() {
  if (shutdown) return
  socket = new WebSocket((location.protocol === 'https:' ? 'wss://' : 'ws://') + location.host + '/api/ws')
  socket.onopen = () => {
    live.value = true
  }
  socket.onmessage = (event) => apply(JSON.parse(event.data))
  socket.onclose = () => {
    live.value = false
    if (!shutdown)
      reconnect = window.setTimeout(async () => {
        try {
          const state = await api('state')
          if (v.value?.Me.ID !== state.Me.ID) {
            location.reload()
            return
          }
          v.value = state
        } catch {
          /* Keep trying while the host is offline. */
        }
        connect()
      }, 1800)
  }
}
async function enter(manual = false) {
  error.value = ''
  try {
    const state = await api('join', { Code: manual ? code.value : '' })
    if (state.needCode) {
      needsCode.value = true
      return
    }
    map.value = await api('map')
    v.value = state
    needsCode.value = false
    connect()
  } catch (e) {
    needsCode.value = true
    error.value = (e as Error).message
  }
}
let pending = Promise.resolve(true)
function send(cmd: Record<string, unknown>): Promise<boolean> {
  pending = pending.then(async () => {
    try {
      if (!v.value) return false
      if (v.value.Paused) {
        flash('主机存档暂停，恢复后可继续操作')
        return false
      }
      const res = await api('command', { ...cmd, Seq: v.value.Me.Seq + 1 })
      flash(res.message)
      return true
    } catch (e) {
      flash((e as Error).message)
      return false
    }
  })
  return pending
}
onMounted(() => enter())
onBeforeUnmount(() => {
  shutdown = true
  socket?.close()
  clearTimeout(reconnect)
  clearTimeout(timer)
})
</script>
<template>
  <Play v-if="v && map" :v="v" :map="map" :live="live" :send="send" :flash="flash" />
  <div v-else class="arrival">
    <form v-if="needsCode" class="join" @submit.prevent="enter(true)">
      <Icon name="hq" :size="84" />
      <h1>星野前哨</h1>
      <p>输入主机窗口中分配给你的席位码。</p>
      <input
        v-model="code"
        placeholder="8 位席位码"
        aria-label="席位码"
        maxlength="8"
        autocomplete="off"
        required
      />
      <small v-if="error">{{ error }}</small
      ><button class="primary">进入世界</button>
    </form>
    <span v-else>正在连接前哨…</span>
  </div>
  <div class="toast" v-if="toast" role="status">{{ toast }}</div>
</template>
