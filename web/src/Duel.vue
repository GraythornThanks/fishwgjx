<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { type State, type BattleRecord, type Peer, colors, dist, duration, sum } from './game'
import { roles, doctrine, tactics, vehicleURL } from './units'
import { art } from './art'
import Encounter from './Encounter.vue'

const props = defineProps<{
  v: State
  initial: number
  busy: string
  send: (cmd: Record<string, unknown>) => Promise<boolean>
}>()
const emit = defineEmits<{ replay: [BattleRecord] }>()
const me = computed(() => props.v.Me)
const d = computed(() => props.v.Duel)
const selected = ref(props.initial)
const top = ref<HTMLElement>()
// Changing phase must also discard any pending pointer press or focus on
// the previous confirmation, especially when two invitations cross.
const phase = computed(() =>
  d.value ? d.value.ID + (d.value.Fight ? '-fight' : '-invite') : 'select-' + selected.value,
)
watch(phase, () => top.value?.scrollIntoView({ block: 'start' }), { flush: 'post' })
const side = computed(() => Number(d.value?.Guest === me.value.ID))
const other = computed(
  () => props.v.Peers[d.value ? (side.value ? d.value.Host : d.value.Guest) : selected.value],
)
const peers = computed(() => props.v.Peers.filter((p) => p.ID !== me.value.ID))
const last = computed(() => me.value.Battles?.find((b) => b.Kind === 'duel'))
const beacon = { X: 40, Y: 40 }
const atBeacon = computed(() => dist(beacon, me.value.Mech) <= 1)
const rest = (seconds: number) => duration(seconds / props.v.Speed)
const tint = (id: number) => colors[id]
const image = (id: number) => art('mech', tint(id)).toDataURL()
const force = ref([0, 0, 0, 0, 0])
const tactic = ref(0)
const limit = computed(() => d.value?.Size ?? 4)
const count = computed(() => sum(force.value))
const available = computed(() => force.value.every((n, i) => n <= me.value.Troops[i]))
const ready = computed(
  () => available.value && (d.value ? count.value === d.value.Size : other.value?.CanInvite),
)
const pending = ref(false)
function fill() {
  const troops = me.value.Troops
  const result = [0, 0, 0, 0, 0]
  for (let i = 0; i < 4 && sum(result) < limit.value; i++) {
    for (const role of [2, 1, 3, 0, 4]) {
      if (result[role] < troops[role] && sum(result) < limit.value) result[role]++
    }
  }
  force.value = result
}
function choose(p: Peer) {
  selected.value = p.ID
  fill()
  tactic.value = 0
}
watch(
  () => d.value?.ID,
  (id, previous) => {
    if (previous !== undefined || id !== undefined) selected.value = -1
    tactic.value = 0
    fill()
  },
  { immediate: true },
)
function condition(o: Peer) {
  if (o.InviteAt) return rest(o.InviteAt - props.v.War) + ' 后可邀'
  if (!o.Claimed) return '待加入'
  if (!o.Online) return '已离线'
  if (o.CanInvite) return '选编队 ›'
  if (!o.Mech) return '视野外'
  if (Math.hypot(o.Mech.X - me.value.Mech.X, o.Mech.Y - me.value.Mech.Y) > 7) return '距离较远'
  return '暂未就绪'
}
async function act(item: string, order = tactic.value) {
  if (pending.value || !other.value) return
  pending.value = true
  try {
    await props.send({
      Kind: 'duel',
      Item: item,
      ID: d.value?.ID || 0,
      Enemy: other.value.ID,
      ...(item === 'offer' || item === 'accept'
        ? { Confirm: true, Force: [...force.value], Tactic: order }
        : item === 'tactic'
          ? { Tactic: order }
          : {}),
    })
  } finally {
    pending.value = false
  }
}
</script>

<template>
  <section class="duel" :class="{ engaged: !!d?.Fight }" :key="phase" ref="top">
    <template v-if="other">
      <div class="versus">
        <div v-for="id in d ? [d.Host, d.Guest] : [me.ID, other.ID]" :key="id" :style="{ color: tint(id) }">
          <img :src="image(id)" alt="" width="34" height="34" />
          <b>{{ v.Peers[id].Name }}<small v-if="id === me.ID"> · 我</small></b>
        </div>
      </div>
      <template v-if="d?.Fight">
        <div class="pace">
          <span>{{ d.Fight.Round ? '第 ' + d.Fight.Round + ' / 9 轮' : '准备交火' }}</span
          ><em>{{ rest(d.Next - v.War) }} 后齐射</em>
        </div>
        <div class="segments">
          <button
            v-for="(name, i) in tactics"
            :key="i"
            :disabled="pending"
            :class="{ on: d.Fight.Orders[side] === i }"
            @click="act('tactic', i)"
          >
            {{ name }}
          </button>
        </div>
        <Encounter :fight="d.Fight" :attacker="d.Host" :enemy="d.Guest" />
        <small
          >{{
            doctrine[d.Fight.Orders[side]]
          }}
          离开网页后沿用当前战术。九轮内全歼取胜，到时比剩余总耐久，耐久相同为平局。</small
        >
      </template>
      <template v-else-if="d && !side">
        <div class="box">
          已邀请 {{ other.Name }} · 剩余 {{ rest(d.Next - v.War) }}<br />{{ tactics[d.Tactic!] }} ·
          {{ d.Size ? '随行 ' + d.Size + ' 台' : '机甲单挑' }}
        </div>
        <div class="escort" v-for="(n, i) in d.Force" :key="i" v-show="n">
          <img :src="vehicleURL(i, colors[me.ID])" alt="" /> <span>{{ roles[i] }}</span> × {{ n }}
        </div>
        <p>等待对方确认。此时离线、移动或随行部队另有任务，邀请都会失效。</p>
        <div class="segments"><button :disabled="pending" @click="act('withdraw')">撤回邀请</button></div>
      </template>
      <template v-else>
        <div v-if="d" class="pace">
          <b>邀请剩余 {{ rest(d.Next - v.War) }}</b>
          <button :disabled="pending" @click="act('decline')">婉拒</button>
        </div>
        <div v-else class="pace">
          <span>机甲 + 至多 4 台</span><button @click="selected = -1">重选对手</button>
        </div>
        <template v-if="limit > 0">
          <div class="pace">
            <b>随行 {{ count }} / {{ limit }}</b>
            <button @click="fill">配齐</button>
            <button @click="force = [0, 0, 0, 0, 0]">清空</button>
          </div>
          <div class="escort" v-for="(n, i) in force" :key="i">
            <img :src="vehicleURL(i, colors[me.ID])" alt="" />
            <span
              >{{ roles[i] }} <small>在营 {{ me.Troops[i] }}</small></span
            >
            <button :aria-label="'减少' + roles[i]" :disabled="!n" @click="force[i]--">−</button>
            <b :class="{ danger: n > me.Troops[i] }">{{ n }}</b>
            <button
              :aria-label="'增加' + roles[i]"
              :disabled="n >= me.Troops[i] || count >= limit"
              @click="force[i]++"
            >
              +
            </button>
          </div>
        </template>
        <p v-else>机甲单挑 · 双方不带随行单位</p>
        <div class="segments">
          <button v-for="(name, i) in tactics" :key="i" :class="{ on: tactic === i }" @click="tactic = i">
            {{ name }}
          </button>
        </div>
        <small>{{ doctrine[tactic] }}</small>
        <div class="box">
          {{ (d?.Size ?? count) ? '双方各带 ' + (d?.Size ?? count) + ' 台' : '双方机甲单挑' }} ·
          确认前隐藏编队与战术。<br />
          <span class="danger">败方机甲返航维修 5 分钟，随行单位送修最多 2 小时。胜方受损也需维修。</span>
          <br />不消耗行动点，不影响领地、保护、收益或排名。
        </div>
        <p v-if="!available" class="danger">在营部队已变化，请重新配队。</p>
        <p v-else-if="d && count !== limit" class="danger">本次约战须带 {{ limit }} 台。</p>
        <p v-else-if="!d && !other.CanInvite" class="danger">对方暂时无法约战，请重新选择。</p>
        <button class="primary" v-if="d" :disabled="pending || !ready" @click="act('accept')">
          确认应战
        </button>
        <button class="primary" v-else :disabled="pending || !ready" @click="act('offer')">
          发出约战邀请
        </button>
        <small v-if="!d"
          >邀请保留 {{ rest(7200) }}，发出后 {{ rest(21600) }} 内无法重复邀请同一人。对方可以婉拒。</small
        >
      </template>
    </template>
    <template v-else>
      <button class="row recent" v-if="last?.ReplayID" @click="emit('replay', last)">
        <span
          >上次约战 · {{ last.Draw ? '平局' : last.Won ? '胜利' : '失利'
          }}<small
            >与{{ v.Peers[last.Enemy].Name }}交火 {{ last.Rounds.length - 1 }} 轮 ·
            {{ last.PilotDown ? '机甲返航维修' : '机甲原地待命' }}</small
          ></span
        ><em>回放 ›</em>
      </button>
      <p>见面默认和平。两人在线，离开各方家园，在 7 格内停稳就能约战。双方确认才交火。</p>
      <div v-if="busy" class="box">{{ busy }}</div>
      <button v-else-if="me.Route?.length" class="row" @click="send({ Kind: 'stop' })">
        停止移动<em>距抵达 {{ rest(v.TravelTime) }}</em>
      </button>
      <button v-else-if="!atBeacon && v.Area === 0" class="row" @click="send({ Kind: 'move', At: beacon })">
        前往信标会合 <em>40, 40 ›</em>
      </button>
      <div v-else-if="atBeacon" class="box">已在中央信标附近停稳 · 40, 40</div>
      <p v-else>可在同一座外岛会合。</p>
      <p class="hint" v-if="!v.InField && !busy && !me.Route?.length">你在家园保护区内，先前往野外。</p>
      <button v-for="o in peers" :key="o.ID" class="row" :disabled="!o.CanInvite" @click="choose(o)">
        <img :src="image(o.ID)" width="36" height="36" alt="" />
        <span :style="{ color: tint(o.ID) }"
          >{{ o.Name }}<small v-if="o.Mech">机甲 · {{ o.Mech.X }}, {{ o.Mech.Y }}</small></span
        >
        <em>{{ condition(o) }}</em>
      </button>
      <p>可选机甲单挑或带小队。胜负不计荣誉，受损单位自动维修。盟友也可以切磋。</p>
    </template>
  </section>
</template>

<style scoped>
.duel img {
  image-rendering: pixelated;
  object-fit: contain;
}
.duel .versus {
  display: grid;
  grid-template-columns: 1fr 1fr;
  gap: 4px;
  background: #10242f;
  border-bottom: 1px solid #42656b;
  margin-bottom: 8px;
}
.versus div {
  display: flex;
  align-items: center;
  min-width: 0;
  gap: 4px;
  padding: 6px 3px;
}
.versus b {
  font-size: 14px;
  line-height: 1.3;
  overflow-wrap: anywhere;
}
.versus div + div {
  flex-direction: row-reverse;
  text-align: right;
}
.versus div + div img {
  transform: scaleX(-1);
}
.pace,
.escort {
  display: flex;
  align-items: center;
  gap: 6px;
  padding: 3px 0;
  font-size: 14px;
  min-height: 31px;
}
.pace > *:first-child,
.escort span {
  margin-right: auto;
}
.escort {
  border-top: 1px solid #29424b;
}
.escort img {
  width: 29px;
  height: 28px;
}
.escort button,
.pace button {
  min-height: 30px;
  min-width: 32px;
  padding: 4px 8px;
  color: var(--mint);
  background: #1a3d47;
  border: 1px solid #3a626a;
}
.escort b {
  min-width: 18px;
  text-align: center;
}
.escort small {
  display: inline;
  font-size: 12px;
  color: #93b0b6;
}
.duel .segments {
  margin: 9px 0;
}
@media (max-height: 420px) {
  .engaged .versus {
    display: none;
  }
  .engaged .segments {
    margin: 0 0 4px;
  }
  .engaged .pace {
    min-height: 24px;
    padding: 0;
  }
}
.recent {
  color: var(--gold);
}
.hint {
  color: var(--gold);
}
@media (max-width: 340px) {
  .versus div {
    flex-direction: column !important;
  }
  .escort {
    gap: 4px;
  }
  .escort small {
    display: block;
  }
  .escort span {
    font-size: 13px;
  }
  .escort button {
    min-width: 30px;
  }
  .duel .row {
    gap: 7px;
  }
}
</style>
