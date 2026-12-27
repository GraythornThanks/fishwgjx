<script setup lang="ts">
import { computed } from 'vue'
import { type State, duration, dist, colors } from './game'
import { roles } from './units'
import { carrierURL } from './carrier'

const props = defineProps<{ v: State; busyPilot: string }>()
const emit = defineEmits<{ scout: []; depart: []; front: []; roster: [] }>()
const op = computed(() => props.v.Operation)
const me = computed(() => props.v.Me)
const seen = computed(() => props.v.Sites.some((s) => s.ID === op.value.Site))
const done = computed(() => op.value.Cleared[me.value.ID])
const underway = computed(() => me.value.March?.Kind === 'carrier')
const tips = [
  '交叉火力 · 机甲协同或远程火炮能更快击破引擎。',
  '无人机群 · 侦察车擅长防空，集火可削弱敌军后排。',
  '装甲护卫 · 搭配火炮与无人机，绕过重坦掩护。',
]
const escort = computed(() =>
  op.value.Escort.map((n, i) => (n ? roles[i] + '×' + n : ''))
    .filter(Boolean)
    .join(' · '),
)
const rest = (s: number) => duration(s / props.v.Speed)
const closeBy = computed(() => dist(me.value.Mech, op.value.At) <= 3)
</script>
<template>
  <section class="operation">
    <div class="deck">
      <img width="150" height="83" :src="carrierURL(op.Cleared)" alt="赤蚀母舰的四座引擎" />
      <div>
        <small>第 {{ op.Number }} 轮 · 已破 {{ op.Count }} / 4</small>
        <b>赤蚀母舰</b>
        <small>{{ rest(op.Ends - v.War) }} 后换防</small>
      </div>
    </div>
    <div class="sectors">
      <div
        v-for="p in v.Peers"
        :key="p.ID"
        :class="{ done: op.Cleared[p.ID] }"
        :style="{ borderTopColor: colors[p.ID] }"
      >
        <b :title="p.Name">{{ p.ID === me.ID ? '我方' : p.Name }}</b>
        <small>{{ op.Cleared[p.ID] ? '已击破' : p.ID === me.ID && underway ? '行动中' : '待进攻' }}</small>
      </div>
    </div>
    <div class="box" v-if="op.QuietUntil > v.War">
      全员免受新突袭 · 剩余 {{ rest(op.QuietUntil - v.War) }}
    </div>
    <p v-if="op.Count < 2">
      {{ op.Count === 0 ? '两人各击破一座引擎' : '再有一人击破引擎' }}，全员免受新突袭 30
      个世界小时。可错开时间完成。
    </p>
    <p v-else>联合作战成功。每多一座引擎被击破，免突袭时间再增加 12 个世界小时。</p>
    <button v-if="underway" class="primary" @click="emit('front')">查看前线战况</button>
    <div class="box" v-else-if="done">
      {{ op.Count < 2 ? '已击破本方引擎，等待队友完成' : '本轮合作记录 +1' }} · 下轮可再次出战
    </div>
    <template v-else>
      <button class="primary" v-if="!seen" :disabled="!!busyPilot" @click="emit('scout')">
        派机甲侦察中央信标
      </button>
      <button class="primary" v-else :disabled="!!me.March || !me.AP" @click="emit('depart')">
        {{ me.March ? '部队已出征' : !me.AP ? '行动点不足' : '编队突袭母舰' }}
      </button>
      <small v-if="busyPilot">{{ busyPilot }}</small>
      <button v-else-if="seen && !closeBy" class="row" @click="emit('scout')">
        机甲前往信标 <em>协同参战 ›</em>
      </button>
      <small v-else-if="seen">机甲已在附近，停下后可加入出征编队。</small>
    </template>
    <h3>护航情报</h3>
    <div class="box">
      {{ tips[op.Variant] }}<br /><small>{{ escort }}</small>
    </div>
    <p>
      各席独立出征，每次 1 行动点。每轮最多击破一座，失利可重试。两人达成后，每位击破者计 1
      次合作，离线也生效。
    </p>
    <small>每 7 个世界日换防，主机关闭期间暂停。已预警的赤蚀突袭、主动防御挑战和玩家对战照常进行。</small>
    <button class="row" @click="emit('roster')">四方势力与信标修复 <em>›</em></button>
  </section>
</template>
<style scoped>
.deck {
  position: relative;
  display: flex;
  align-items: center;
  justify-content: space-evenly;
  gap: 5px;
  min-height: 106px;
  background:
    radial-gradient(ellipse at 26% 49%, #802e344f, transparent 55%),
    repeating-linear-gradient(0deg, transparent 0 15px, #47405155 15px 16px),
    repeating-linear-gradient(90deg, transparent 0 15px, #47405155 15px 16px), #1e2435;
  border-block: 1px solid #594451;
  padding: 7px;
}
.deck img {
  max-width: 50%;
  height: auto;
  image-rendering: pixelated;
}
.deck b {
  display: block;
  font-size: 20px;
  letter-spacing: 2px;
  color: #ffb192;
  margin: 3px 0;
}
.deck small {
  font-size: 12px;
  color: #d2cbce;
}
.sectors {
  display: grid;
  grid-template-columns: repeat(4, minmax(0, 1fr));
  gap: 4px;
  margin-top: 6px;
}
.sectors div {
  text-align: center;
  border-top: 3px solid;
  background: #233b47;
  padding: 6px 3px;
}
.sectors b {
  display: block;
  font-size: 13px;
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}
.sectors small {
  font-size: 12px;
}
.sectors .done {
  background: #214b48;
}
.done small {
  color: var(--mint);
}
.operation p {
  font-size: 14px;
  line-height: 1.6;
}
@media (max-height: 420px) {
  .deck {
    min-height: 74px;
    padding: 3px;
  }
  .deck img {
    width: 122px;
  }
  .deck b {
    font-size: 18px;
    margin-block: 0;
  }
  .sectors div {
    padding: 3px;
  }
  .operation p {
    margin: 7px 0;
  }
  .operation button.primary {
    margin: 5px 0;
  }
}
</style>
