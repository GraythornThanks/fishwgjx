<script setup lang="ts">
import { computed, onBeforeUnmount, ref, watch } from 'vue'
import { type MapData, type State, type March, duration, sum } from './game'
import { usePreview, type Plan } from './preview'
import HomeMap from './HomeMap.vue'
import { roles, tactics, doctrine } from './units'
import Icon from './Icon.vue'

const props = defineProps<{
  v: State
  map: MapData
  send: (cmd: Record<string, unknown>) => Promise<boolean>
}>()
const emit = defineEmits<{ formation: []; front: []; homes: []; path: [m?: March] }>()
const level = ref(1)
const acting = ref(false)
const me = computed(() => props.v.Me)
const rest = (n: number) => duration(n / props.v.Speed)
const siege = computed(() => props.v.Frontier.Siege)
const cooling = computed(() => props.v.Frontier.ChallengeAt > props.v.War)
const mending = computed(() => me.value.Buildings.filter((b) => (b.RepairUntil || 0) > props.v.Time))
const order = computed(() =>
  siege.value || cooling.value ? undefined : { Kind: 'defense', Index: level.value, Seat: me.value.ID + 1 },
)
const previewTravel = ref(0)
const { result, failed, refresh } = usePreview<Plan>(
  order,
  computed(() =>
    JSON.stringify([
      me.value.Seq,
      me.value.Troops,
      me.value.Lv,
      me.value.Special,
      me.value.NextSpecial,
      !!me.value.NextSpecial && me.value.SpecialAt <= props.v.Time + previewTravel.value,
      props.v.Level,
      props.v.Ally,
      props.v.Land,
      me.value.DefenseOrder,
      mending.value.length,
      props.v.Peers.some((p) => p.Incoming),
    ]),
  ),
)
const plan = computed(() => result.value?.March)
const forecast = computed(() => result.value?.Forecast)
const guns = computed(() => plan.value?.Batteries || [])
const formation = (s: number[]) =>
  s
    .map((n, i) => (n ? roles[i] + ' × ' + n : ''))
    .filter(Boolean)
    .join(' · ') || '无可用部队'
const names = ['先遣队', '攻坚队', '主力军']
const next = computed(() => 108000 - (props.v.War % 108000))
const station = computed(() => props.v.Sites.find((s) => s.ID === me.value.ID * 6 + 6))
watch(plan, (m) => {
  if (m) previewTravel.value = m.Arrive - m.Start
  emit('path', m || undefined)
})
onBeforeUnmount(() => emit('path'))
async function challenge() {
  if (acting.value || !order.value) return
  if (failed.value || result.value?.Reason) return refresh()
  if (!plan.value || !forecast.value) return
  acting.value = true
  try {
    if (await props.send(order.value)) emit('front')
    else refresh()
  } finally {
    acting.value = false
  }
}
</script>
<template>
  <div class="threat">
    <Icon name="camp" :size="32" /><span
      >赤蚀军团<small>本区集结 {{ v.Frontier.Strength }} / 3</small></span
    >
    <div><i v-for="n in 3" :key="n" :class="{ hot: v.Frontier.Strength >= n }"></i></div>
  </div>
  <button v-if="siege" class="primary" @click="emit('front')">
    进入家园防御 · {{ rest(siege.March.End - v.War) }}
  </button>
  <template v-else-if="cooling">
    <div class="box">
      <b>下一轮挑战 · {{ rest(v.Frontier.ChallengeAt - v.War) }} 后</b>
      <div v-if="mending.length">
        {{ mending.length }} 座建筑自动修复中 · {{ rest(mending[0].RepairUntil! - v.Time) }}
      </div>
      <div>历次防御 {{ me.Totals.Repelled }} 胜 {{ me.Totals.Breached }} 负</div>
    </div>
    <button class="row" @click="emit('front')">查看防御战报 <em>›</em></button>
  </template>
  <template v-else>
    <div class="segments waves">
      <button
        v-for="(name, i) in names"
        :key="name"
        :class="{ on: level === i + 1 }"
        :aria-pressed="level === i + 1"
        @click="level = i + 1"
      >
        {{ name }}
      </button>
    </div>
    <div class="forecast" v-if="plan && forecast">
      <HomeMap :v="v" :map="map" :route="plan.Route" :guns="guns" />
      <div>
        <b :class="{ danger: !forecast.Won }">{{ forecast.Won ? '预计守住' : '预计失守' }}</b>
        <small>来袭 {{ sum(plan.Force) }} · 驻防 {{ sum(forecast.Guard) }} 台</small>
        <small>交火 {{ forecast.Rounds }} 轮 · 送修 {{ forecast.Damaged }} 台</small>
        <small class="mint"
          >{{ guns.length }} 座炮塔 · {{ guns.reduce((n, b) => n + b.Shots, 0) }} 次拦截</small
        >
        <small class="amber">南侧接敌 · {{ rest(plan.Arrive - plan.Start) }}</small>
      </div>
    </div>
    <p v-else class="box">{{ failed ? '连接中断，请重新检查' : result?.Reason || '正在计算当前防线…' }}</p>
    <button class="primary launch" :disabled="acting || (!result && !failed)" @click="challenge">
      {{ failed || result?.Reason ? '重新检查' : '发起防御挑战' }}
    </button>
    <small>挑战不扣行动点，守军会实际送修。战败时建筑免费修复，保留库存、科研和领地。</small>
    <h3>自动驻防</h3>
    <button class="row" @click="emit('formation')">
      调整驻防编队 <em>{{ Math.min(sum(me.Troops), v.HomeGuardLimit) }} / {{ v.HomeGuardLimit }} 台 ›</em>
    </button>
    <div class="segments">
      <button
        v-for="(t, i) in tactics"
        :key="t"
        :class="{ on: me.DefenseOrder === i }"
        @click="send({ Kind: 'tactic', Lane: 1, Tactic: i })"
      >
        {{ t }}
      </button>
    </div>
    <small>{{ doctrine[me.DefenseOrder] }}接敌时按可用兵力集结。</small>
    <div v-if="plan && forecast" class="box lineup">
      守军 · {{ formation(forecast.Guard) }}<br />
      <span>敌军 · {{ formation(plan.Force) }}</span>
    </div>
  </template>
  <h3>山口战况</h3>
  <div class="box" v-if="v.Operation.QuietUntil > v.War">
    联合行动生效 · {{ rest(v.Operation.QuietUntil - v.War) }} 内免受新的赤蚀突袭
  </div>
  <p>
    {{
      station?.Infested
        ? '赤蚀军团已占领本区山口雷达。'
        : station && station.Owner >= 0
          ? '本区山口雷达受玩家控制，敌军无法发动突袭。'
          : '赤蚀军团会占领空置的山口雷达。'
    }}讨伐巢穴或前锋可削弱集结，夺回雷达可阻断突袭。
  </p>
  <small
    >下次突袭检查约在 {{ rest(next) }} 后。只有敌军持有雷达、集结满 3
    格，且你已连续在线半个世界小时，敌军才可能进攻。离线后不发起新袭击。已预警的战斗继续进行，主机关机时暂停。每场防御后休整
    6 个世界小时。</small
  >
  <button class="row" @click="emit('homes')">家园布防方案 <em>布局对比与切换 ›</em></button>
</template>
<style scoped>
.threat,
.forecast {
  display: flex;
  align-items: center;
  gap: 10px;
}
.threat {
  padding: 0 3px 10px;
}
.threat span {
  flex: 1;
}
.threat i {
  width: 15px;
  height: 11px;
  margin: 0 2px;
  display: inline-block;
  transform: skewX(-15deg);
  background: #335362;
}
.threat i.hot {
  background: #ff8b61;
}
.forecast {
  margin-bottom: 10px;
  background: #112631;
  padding-right: 5px;
  border: 1px solid #3a5c63;
}
.forecast canvas {
  width: min(46%, 148px);
  height: auto;
  image-rendering: pixelated;
}
.forecast b,
.mint {
  color: var(--mint);
}
.forecast .danger,
.lineup span,
.amber {
  color: #ffa37a;
}
.forecast b {
  display: block;
  font-size: 16px;
  margin-bottom: 2px;
}
small {
  display: block;
  line-height: 1.6;
}
.waves button {
  padding: 0 4px;
}
@media (max-width: 360px), (max-height: 400px) {
  .threat {
    padding-bottom: 3px;
  }
  .forecast {
    gap: 7px;
    margin-bottom: 5px;
  }
  small {
    font-size: 12px;
  }
}
@media (max-height: 400px) {
  .threat {
    height: 29px;
    padding: 0 3px 1px;
  }
  .threat span {
    display: flex;
    align-items: center;
    gap: 9px;
  }
  .waves {
    margin-bottom: 6px;
  }
  .forecast {
    gap: 14px;
  }
  .forecast canvas {
    width: min(40%, 110px);
  }
  .launch.primary {
    margin: 0 0 6px;
  }
  .forecast small {
    line-height: 1.45;
  }
}
@media (max-height: 300px) {
  .threat:not(:last-child) {
    height: 24px;
  }
  .threat img {
    width: 22px;
  }
  .waves {
    margin: 2px 0 4px;
  }
  .forecast canvas {
    width: min(38%, 96px);
  }
  .forecast small {
    line-height: 1.4;
  }
}
</style>
