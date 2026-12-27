<script setup lang="ts">
import { computed, nextTick, ref } from 'vue'
import type { Point, Signal, State } from './game'
import { colors, dist, duration, point, signalLabels } from './game'

const props = defineProps<{
  v: State
  initial?: Point
  tiny: boolean
  width: number
  busy: string
  send: (cmd: Record<string, unknown>) => Promise<boolean>
}>()
const emit = defineEmits<{ chart: [at?: Point]; locate: [at: Point]; beacon: []; carrier: [] }>()
const me = computed(() => props.v.Me)
const notes = computed(() => props.v.Signals || [])
const mine = computed(() => notes.value.find((m) => m.From === me.value.ID))
const members = computed(() => props.v.Peers.filter((o) => o.ID !== me.value.ID && o.Claimed))
const kinds = ['meet', 'scout', 'watch'] as const
const tab = ref<HTMLElement>()
const draft = ref(props.initial)
const intent = ref<Signal['Kind']>('meet')
const audience = ref<number | ''>('')
const pending = ref(false)
const initialID = ref(mine.value?.ID || 0)
const outdated = computed(() => initialID.value !== (mine.value?.ID || 0))
const waiting = computed(() => props.v.SignalAt > props.v.War)
const task = computed(() => intent.value === 'beacon' || intent.value === 'carrier')
const rest = (seconds: number) => duration(seconds / props.v.Speed)
const when = (m: Signal) => rest(m.Until - (m.Kind === 'beacon' ? props.v.Time : props.v.War))
const explored = computed(() => atob(me.value.Seen))
const seen = (pt: Point) => !!explored.value.charCodeAt(pt.Y * props.width + pt.X)
const who = (id: number) => (id === me.value.ID ? '我' : props.v.Peers[id].Name)
const recipients = (m: Signal) => (m.To === -1 ? '全员' : who(m.To))
const responses = (m: Signal) =>
  m.Ack.map((ack, i) => (ack ? who(i) : ''))
    .filter(Boolean)
    .join('、')
function top() {
  nextTick(() => tab.value?.scrollIntoView({ block: 'start' }))
}
function start(kind: Signal['Kind']) {
  const at = kind === 'meet' ? me.value.Mech : props.v.Operation.At
  draft.value = point(at.X, at.Y)
  intent.value = kind
  audience.value = ''
  initialID.value = mine.value?.ID || 0
  top()
}
async function post() {
  if (pending.value || waiting.value || audience.value === '' || outdated.value || !draft.value) return
  pending.value = true
  try {
    if (
      await props.send({
        Kind: 'signal',
        Item: intent.value,
        At: draft.value,
        Index: audience.value,
        Confirm: true,
        ID: initialID.value,
      })
    ) {
      draft.value = undefined
      top()
    }
  } finally {
    pending.value = false
  }
}
async function action(m: Signal, item: 'cancel' | 'ack' | 'travel') {
  if (pending.value) return
  pending.value = true
  try {
    await props.send({
      Kind: 'signal',
      Item: item,
      Enemy: m.From,
      ID: m.ID,
      At: m.At,
      Enable: !m.Ack[me.value.ID],
      Confirm: item === 'travel',
    })
  } finally {
    pending.value = false
  }
}
</script>
<template>
  <section class="signals" ref="tab">
    <template v-if="draft">
      <div class="line">
        <b>{{ signalLabels[intent] }} · {{ draft.X }}, {{ draft.Y }}</b>
        <button @click="draft = undefined" :disabled="pending">取消</button>
      </div>
      <div class="segments" v-if="!task">
        <button v-for="k in kinds" :key="k" :class="{ on: k === intent }" @click="intent = k">
          {{ signalLabels[k] }}
        </button>
      </div>
      <label
        >发送给
        <select v-model="audience" aria-label="标记接收人">
          <option disabled value="">请选择</option>
          <option :value="-1">全员 · 包括之后加入的同事</option>
          <option v-for="o in members" :key="o.ID" :value="o.ID">
            仅 {{ o.Name }} · {{ o.ID + 1 }} 号席
          </option>
        </select>
      </label>
      <div class="box">
        仅分享这个坐标和协作目的。不会共享视野、发起战斗或让机甲跟随。
        <br />{{ task ? '任务完成或轮换后自动撤回。' : '保留 3 个开服日，约 ' + rest(3 * 86400) + '。' }}
      </div>
      <p class="danger" v-if="outdated">原标记已更新，请取消后重新选择。</p>
      <p v-else-if="mine" class="gold">会替换之前的「{{ signalLabels[mine.Kind] }}」并清空回应。</p>
      <button class="primary" :disabled="pending || waiting || outdated || audience === ''" @click="post">
        {{ waiting ? rest(v.SignalAt - v.War) + ' 后可发送' : mine ? '替换并发送' : '确认发送标记' }}
      </button>
    </template>
    <template v-else>
      <article v-for="m in notes" :key="m.From + '-' + m.ID" :style="{ '--sender': colors[m.From] }">
        <div class="line">
          <b>{{ signalLabels[m.Kind] }} · {{ m.At.X }}, {{ m.At.Y }}</b>
          <small>余 {{ when(m) }}</small>
        </div>
        <div class="by">
          {{ who(m.From) }} → {{ recipients(m) }} <span v-if="!seen(m.At)"> · 未探索</span>
        </div>
        <small v-if="m.From === me.ID">{{ responses(m) ? '已回应 · ' + responses(m) : '等待回应' }}</small>
        <div class="segments">
          <button v-if="m.From === me.ID" @click="action(m, 'cancel')" :disabled="pending">撤回标记</button>
          <button v-else :disabled="pending" :class="{ on: m.Ack[me.ID] }" @click="action(m, 'ack')">
            {{ m.Ack[me.ID] ? '已回应 · 取消' : '回复收到' }}
          </button>
          <button @click="emit('chart', m.At)">战区图</button>
          <button v-if="!tiny" @click="emit('locate', m.At)">定位</button>
        </div>
        <button v-if="m.Kind === 'beacon'" class="row" @click="emit('beacon')">
          查看信标 <em>{{ v.Beacon }} / 4 ›</em>
        </button>
        <button v-else-if="m.Kind === 'carrier'" class="row" @click="emit('carrier')">
          查看联合行动 <em>{{ v.Operation.Count }} / 4 ›</em>
        </button>
        <button
          v-else
          class="row"
          @click="action(m, 'travel')"
          :disabled="pending || !!busy || !!me.Route?.length || dist(me.Mech, m.At) <= 3"
        >
          {{
            busy ||
            (me.Route?.length ? '机甲已有路线' : dist(me.Mech, m.At) <= 3 ? '机甲已在附近' : '派机甲巡察')
          }}<em>不交战</em>
        </button>
      </article>
      <p v-if="notes.length">
        回应只通知发起人。派机甲巡察会在 3 格内停下，标记过期或撤回不取消已确认的行程。
      </p>
      <p v-else>轮流上线时，可以给同事留个坐标。对方能在「今日安排」看到并回复。查看和回应都不会派兵。</p>
      <h3>{{ mine ? '更换我的标记' : '新建协作标记' }}</h3>
      <div class="menu">
        <button @click="emit('chart')">战区图选点</button>
        <button @click="start('meet')">机甲当前位置</button>
        <button @click="start('beacon')" :disabled="v.Beacon >= 4">修复信标</button>
        <button @click="start('carrier')" :disabled="v.Operation.Count >= 4">合击母舰</button>
      </div>
      <small
        >每人可留一条。打开战区图后选已探索地点，点「标记」再选择接收人。{{
          waiting ? '还需等 ' + rest(v.SignalAt - v.War) + '。' : ''
        }}</small
      >
    </template>
  </section>
</template>
<style scoped>
.line,
label {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
  flex-wrap: wrap;
}
.line b {
  font-size: 15px;
  color: var(--sender, var(--gold));
}
.line button,
select {
  background: #264451;
  color: var(--mint);
  border: 1px solid var(--edge);
  border-radius: 3px;
  min-height: 38px;
  padding: 6px 10px;
}
label {
  margin: 14px 0;
  font-size: 14px;
}
select {
  min-width: 0;
  max-width: 100%;
  flex: 1;
  font-size: 14px;
}
article {
  padding: 10px;
  margin: 0 0 10px;
  border-left: 3px solid var(--sender);
  background: #102731;
}
.by {
  font-size: 14px;
  margin: 6px 0;
  overflow-wrap: anywhere;
}
.by span,
.gold {
  color: var(--gold);
}
.segments {
  margin: 10px 0 2px;
}
.signals .segments button {
  padding: 4px;
  line-height: 1.35;
}
.signals .row {
  min-height: 38px;
  font-size: 14px;
  border: 0;
}
.signals .menu {
  margin-bottom: 10px;
}
.signals small {
  font-size: 13px;
  line-height: 1.5;
}
</style>
