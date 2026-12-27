<script setup lang="ts">
import { computed, onBeforeUnmount, ref, watch } from 'vue'
import { type State, type Site, type March, type Point, duration, sum, dist } from './game'
import { usePreview, type Plan } from './preview'
import { abilities, doctrine, tactics, roles } from './units'
import Icon from './Icon.vue'
import Approach from './Approach.vue'
import { exchangeChoices, expansionBlock, organizing, remaining } from './expansion'

const props = defineProps<{
  v: State
  site?: Site
  base: number
  owner: number
  send: (cmd: Record<string, unknown>) => Promise<boolean>
}>()
const emit = defineEmits<{ close: []; path: [m?: March] }>()
const me = computed(() => props.v.Me)
const target = props.site?.ID || 0
const operation = props.site?.Kind === 'beacon' ? props.v.Operation.Number : 0
const expired = computed(() => operation !== 0 && props.v.Operation.Number !== operation)
const enemy = ref(props.site?.Owner ?? props.owner)
const infested = ref(!!props.site?.Infested)
const changed = computed(
  () => !!props.site && (props.site.Owner !== enemy.value || !!props.site.Infested !== infested.value),
)
const trading = computed(() => props.site?.Kind === 'relay' && organizing(props.v) && !changed.value)
const unavailable = computed(() => (trading.value ? expansionBlock(props.v, props.site) : ''))
const options = computed(() => (trading.value && !unavailable.value ? exchangeChoices(props.v) : []))
const pledge = ref('')
const keyOf = (s: Site) => s.ID + '-' + s.HeldSince
const chosen = computed(() => options.value.find((s) => keyOf(s) === pledge.value))
const staleTrade = computed(() => !!pledge.value && !chosen.value)
const protection = computed(() => {
  const until = Math.max(me.value.Shield, me.value.LastRaid)
  return enemy.value >= 0 && !changed.value && until > props.v.War ? until : 0
})
const waived = ref(false)
const avoidFire = ref(false)
watch([protection, enemy, changed, pledge, avoidFire], () => (waived.value = false), { flush: 'sync' })
const needsWaiver = computed(() => protection.value > 0 && !waived.value)
const shieldName = computed(() => (me.value.LastRaid > props.v.War ? '失地保护' : '停战保护'))
const tactic = ref(0)
const pilot = ref(false)
// Freeze the selected tile. A movement in another tab must never silently
// change the departure point or switch to a normal attack.
const flank = ref<Point>()
const canFlank = computed(() => enemy.value >= 0 && props.v.Leader === enemy.value && !changed.value)
const flankReason = computed(() => {
  if (props.v.Duel?.Fight) return '机甲正在约战'
  if (!canFlank.value) return '对手已不再明显领先'
  if (me.value.PilotRepair > props.v.Time) return '机甲正在维修'
  if (me.value.Route?.length || (flank.value && dist(me.value.Mech, flank.value)))
    return '机甲已移动，请重新选点'
  const dest = props.site || props.v.Peers[enemy.value].Buildings?.find((b) => b.ID === props.base)
  if (!dest) return '前哨已离开视野'
  const n = dist(dest, me.value.Mech)
  if (n < 4 || n > 12 || (props.site && props.v.Area !== (props.site.Area || 0)))
    return '机甲需停在同区距目标 4 至 12 格处'
  return ''
})
const pilotReason = computed(() => {
  if (props.v.Duel?.Fight) return '机甲正在约战'
  if (!props.site || props.site.Owner >= 0) return '仅限野外守军'
  if (me.value.PilotRepair > props.v.Time) return '机甲正在维修'
  if (me.value.Route?.length) return '请等机甲停下'
  if (dist(me.value.Mech, props.site) > 3) return '先派机甲到目标 3 格内'
  return ''
})
watch(pilotReason, (reason) => {
  if (reason) pilot.value = false
})

const squad = ref<number[]>([])
const submitting = ref(false)
const total = computed(() => sum(squad.value))
const rest = (seconds: number) => duration(seconds / props.v.Speed)
const name = computed(() =>
  operation ? '赤蚀母舰 · 引擎' : props.site?.Name || props.v.Peers[enemy.value]?.Name + '的前哨站',
)
function fill() {
  const available = me.value.Troops
  const next = [0, 0, 0, 0, 0]
  for (let n = 1; n <= 12; n++) for (let i = 0; i < 5 && sum(next) < 12; i++) if (available[i] >= n) next[i]++
  squad.value = next
}
const saved = computed(() => me.value.Formation)
const hasPreset = computed(() => sum(saved.value.Field) > 0)
const missing = computed(() => sum(saved.value.Field.map((n, i) => Math.max(0, n - me.value.Troops[i]))))
function applyPreset() {
  squad.value = saved.value.Field.map((n, i) => Math.min(n, me.value.Troops[i]))
  tactic.value = saved.value.Tactic
}
if (hasPreset.value) applyPreset()
else fill()
const order = computed(() => {
  if (!total.value || expired.value || (trading.value && !chosen.value) || staleTrade.value) return
  return {
    Kind: 'dispatch',
    Operation: operation,
    Exchange: chosen.value?.ID,
    ExchangeSince: chosen.value?.HeldSince,
    Pilot: pilot.value,
    Flank: !!flank.value,
    At: flank.value,
    Seat: me.value.ID + 1,
    ID: target,
    Enemy: enemy.value,
    Index: props.base,
    ExpectedOwner: target ? (infested.value ? -1 : enemy.value + 2) : 0,
    Force: squad.value,
    Tactic: tactic.value,
    Confirm: enemy.value >= 0,
  }
})
const condition = computed(() =>
  [
    me.value.Troops.join('/'),
    pilotReason.value,
    props.v.Leader,
    props.v.Land,
    flank.value ? flankReason.value : '',
    me.value.Seq,
    me.value.AP,
    protection.value,
    Number(me.value.Cooldown[enemy.value] > props.v.War),
    me.value.Special,
    me.value.Lv.join('/'),
    props.site?.Owner,
    props.site?.Infested,
    Number((props.site?.Ready || 0) > props.v.War),
    props.v.Level,
    props.v.Ally,
    ...props.v.Peers.map((o) => JSON.stringify([o.Protected, o.Buildings])),
  ].join(','),
)
const { result, failed, refresh } = usePreview<Plan>(order, condition)
const staleApproach = computed(() => avoidFire.value && result.value?.OK && !result.value.Alternative)
const march = computed(() => (avoidFire.value ? result.value?.Alternative : result.value?.March))
const tooLate = computed(
  () =>
    operation && march.value && props.v.Operation.Ends - props.v.War < march.value.End - march.value.Start,
)
const prediction = computed(() => result.value?.Forecast)
const guard = computed(() =>
  prediction.value?.Guard.map((n, i) => (n ? roles[i] + '×' + n : ''))
    .filter(Boolean)
    .join(' · '),
)
watch(march, (m) => emit('path', m || undefined))
onBeforeUnmount(() => emit('path', undefined))
const confirmText = computed(() => {
  if (expired.value || tooLate.value) return '结束编队'
  if (staleTrade.value) return '换防已变化 · 重新预检'
  if (changed.value) return '控制者已变化 · 重新预检'
  if (staleApproach.value) return '改走直达 · 重新预检'
  if (failed.value || result.value?.Reason) return '重新预检'
  if (trading.value && !chosen.value) return unavailable.value ? '暂时无法出征' : '请先选择换出设施'
  const action = trading.value
    ? protection.value
      ? '解除保护并换防进攻'
      : enemy.value >= 0
        ? '确认换防进攻'
        : '确认换防出征'
    : protection.value
      ? '解除保护并确认进攻'
      : enemy.value >= 0
        ? '确认进攻'
        : '派出部队'
  return action + ' · 1 行动点'
})
async function dispatch() {
  if (expired.value || tooLate.value) {
    emit('close')
    return
  }
  if ((changed.value || staleTrade.value) && props.site) {
    avoidFire.value = false
    pledge.value = ''
    flank.value = undefined
    enemy.value = props.site.Owner
    infested.value = !!props.site.Infested
    refresh()
    return
  }
  if (staleApproach.value) {
    avoidFire.value = false
    refresh()
    return
  }
  if (failed.value || result.value?.Reason) {
    refresh()
    return
  }
  if (!order.value || !result.value?.OK || submitting.value || needsWaiver.value) return
  submitting.value = true
  try {
    if (
      await props.send({
        ...order.value,
        AvoidFire: avoidFire.value || undefined,
        ExpectedThreat: march.value?.Threat,
        WaiveUntil: protection.value,
        ConfirmExchange: !!chosen.value,
      })
    )
      emit('close')
    else {
      waived.value = false
      refresh()
    }
  } finally {
    submitting.value = false
  }
}
</script>

<template>
  <div class="formation">
    <div class="head">
      <b>{{ name }}</b
      ><em>{{ total }} / 12 台</em>
    </div>
    <small v-if="missing" class="danger">常用编队缺 {{ missing }} 台。请核对在营数量和出征名单。</small>
    <div v-if="trading && !unavailable" class="trade box">
      <b>换防 · {{ remaining(v) }} 后可直接扩张</b>
      <select v-model="pledge" aria-label="选择换出的设施">
        <option value="">选择换出的设施</option>
        <option v-for="s in options" :key="keyOf(s)" :value="keyOf(s)">
          {{ s.Name }} ({{ s.X }}, {{ s.Y }}) · {{ s.Honor }} 荣誉 / 时
        </option>
      </select>
      <small>胜利后原设施归还中立守军，24 个开服世界小时后可再次换防。撤军或战败保留原设施。</small>
    </div>
    <Approach
      v-if="!changed && result?.March && result.Alternative"
      v-model="avoidFire"
      :fast="result.March"
      :detour="result.Alternative"
      :speed="v.Speed"
    />
    <div class="box route" aria-live="polite">
      <span class="danger" v-if="expired || tooLate">{{
        expired ? '母舰已换防，请重新选择联合行动。' : '即将换防，来不及完成交火，请等下一轮。'
      }}</span>
      <span v-else-if="staleTrade" class="danger">整备时间或设施状态已变化，请重新预检。</span>
      <span v-else-if="unavailable" class="danger">{{ unavailable }}</span>
      <span v-else-if="trading && !chosen">换防不会增加领地总数。先选择愿意交出的设施。</span>
      <span v-else-if="staleApproach" class="danger"
        >已知火力有变化，绕行不再减少拦截。请重新确认直达路线。</span
      >
      <template v-else-if="march">
        <div>
          <b v-if="march.Flank">侧翼 · </b><b v-if="march.AvoidFire">绕行 · </b
          ><b>{{ march.Route.length - 1 }} 格</b> · 行军 {{ rest(march.Arrive - march.Start) }} · 交火
          {{ rest(march.End - march.Arrive) }}
        </div>
        <small
          >过桥 {{ march.Bridges }} 格 · 破墙 {{ march.Breaches }} 格 · 已知
          {{ march.Batteries?.length || 0 }} 座炮塔覆盖</small
        >
        <small v-if="result?.ExpansionDelay" class="recovery"
          >占领后 {{ v.Land + 1 }} 处领地 · 预计整备 {{ rest(result.ExpansionDelay) }}</small
        >
        <template v-if="prediction">
          <div class="result" :class="{ danger: !prediction.Won }">
            {{ prediction.Won ? '预计取胜' : '预计失利' }} · {{ prediction.Rounds }} 轮 · 预计送修
            {{ prediction.Damaged }} 台
          </div>
          <div v-if="march.Pilot" class="pilot" :class="{ danger: prediction.PilotDown }">
            {{ prediction.PilotDown ? '机甲预计返航维修' : '机甲预计可继续探索' }}
          </div>
          <small v-if="operation">引擎 Lv.{{ march.Threat }} · 护航编队</small>
          <small v-else>守军 Lv.{{ march.Threat }} · 出发后等级固定</small>
          <small>{{ march.Infested ? '赤蚀驻军 · ' : '' }}{{ guard }}</small>
        </template>
        <p v-else class="danger">
          进攻{{ v.Peers[enemy].Name }}会发出预警。未侦察的工事可能改变路线或拦截部队。2 级起的兵营可调动最多
          12 台驻军，接敌时确认守军与援军。<template v-if="result?.Alternative"
            >绕过炮塔也可能遇到更多驻军。</template
          >
        </p>
      </template>
      <span v-else-if="!total">选择 1 至 12 台单位</span>
      <span v-else-if="failed || result?.Reason" class="danger">{{
        result?.Reason || '预检失败，请重试'
      }}</span>
      <span v-else>正在规划行军路线…</span>
    </div>
    <button
      class="row"
      v-if="canFlank || flank"
      :aria-pressed="!!flank"
      :disabled="!flank && !!flankReason"
      @click="flank = flank ? undefined : { ...me.Mech }"
    >
      <Icon name="mech" :size="30" />
      <span
        >机甲引导侧击<small>{{
          flankReason || '从机甲所在的 ' + me.Mech.X + ', ' + me.Mech.Y + ' 出发，预警至少 10 个世界分钟'
        }}</small></span
      >
      <em>{{ flank ? '取消侧击' : flankReason ? '未就绪' : '试算侧击' }}</em>
    </button>
    <div class="segments">
      <button v-for="(name, i) in tactics" :key="i" :class="{ on: tactic === i }" @click="tactic = i">
        {{ name }}
      </button>
    </div>
    <small>{{ doctrine[tactic] }}</small>
    <button
      class="row"
      v-if="site && site.Owner < 0"
      :disabled="!!pilotReason"
      :aria-pressed="pilot"
      @click="pilot = !pilot"
    >
      <Icon name="mech" :size="31" />
      <span
        >机甲协同参战<small>{{ pilotReason || '不占兵位，战败或被击毁后返航维修 ' + rest(300) }}</small></span
      >
      <em>{{ pilot ? '已加入' : pilotReason ? '未就绪' : '加入' }}</em>
    </button>
    <div class="row number" v-for="(u, i) in v.Train" :key="i">
      <Icon :name="'unit-' + i" :size="29" />
      <span
        >{{ u.Name }} · {{ me.Troops[i] }}<small>{{ abilities[i].split(' · ')[0] }}</small></span
      >
      <button :aria-label="'移出' + u.Name" :disabled="squad[i] === 0" @click="squad[i]--">−</button>
      <b>{{ squad[i] }}</b>
      <button
        :aria-label="'编入' + u.Name"
        :disabled="total >= 12 || squad[i] >= me.Troops[i]"
        @click="squad[i]++"
      >
        +
      </button>
    </div>
    <div class="segments">
      <button @click="squad = [0, 0, 0, 0, 0]">清空</button>
      <button @click="fill">自动编队</button>
      <button v-if="hasPreset" @click="applyPreset">常用编队</button>
    </div>
    <button
      class="row"
      :disabled="!total"
      @click="send({ Kind: 'formation', Force: squad, Tactic: tactic, Enable: saved.Patrol })"
    >
      存为常用编队 <em>{{ saved.Patrol ? '同步自动讨伐' : tactics[tactic] }}</em>
    </button>
    <label v-if="protection && result?.OK" class="row waiver">
      <input type="checkbox" v-model="waived" :aria-label="'同意解除' + shieldName" />
      <span>
        同意解除{{ shieldName }} · 还剩 {{ rest(protection - v.War) }}
        <small>确认进攻后，其他玩家就能争夺你的领地。撤军也不会恢复保护。</small>
      </span>
    </label>
    <div class="deployFooter" :class="{ withTrade: trading }">
      <small v-if="chosen" class="pledge">胜利后交出{{ chosen.Name }} ({{ chosen.X }}, {{ chosen.Y }})</small>
      <button
        class="primary"
        :disabled="
          submitting ||
          (!(expired || tooLate || changed || staleTrade || staleApproach) &&
            (!total || (!failed && !result) || (result?.OK && needsWaiver)))
        "
        @click="dispatch"
      >
        {{ confirmText }}
      </button>
    </div>
  </div>
</template>
<style scoped>
.trade b,
.pledge {
  color: var(--gold);
  display: block;
  font-size: 13px;
}
.trade select {
  color: inherit;
  display: block;
  width: 100%;
  font: inherit;
  font-size: 14px;
  min-height: 44px;
  background: #183743;
  border: 1px solid #517579;
  padding: 6px;
  margin: 7px 0;
}
.trade small {
  display: block;
  line-height: 1.45;
}
.pledge {
  padding: 0 0 5px;
  text-align: center;
}

.pilot:not(.danger) {
  font-size: 13px;
  color: var(--mint);
}
.row[aria-pressed='true'] {
  background: #194341;
}
.waiver {
  color: #ffb599;
  background: #402e2e;
  margin: 8px 0;
  cursor: pointer;
  padding: 9px;
}
.waiver input {
  flex: 0 0 20px;
  padding: 0;
  width: 20px;
  height: 20px;
  margin: 0;
  accent-color: #ffc085;
}
.waiver small {
  color: #ffddca;
}
.deployFooter {
  position: sticky;
  bottom: -1px;
  z-index: 1;
  background: #172d39;
  box-shadow: 0 -6px 9px #172d39be;
  padding: 6px 0 3px;
}
.waiver + .deployFooter {
  position: static;
  box-shadow: none;
}
.deployFooter button {
  margin: 0;
}
.formation:has(.withTrade) :is(button:not(.primary), select) {
  scroll-margin-bottom: 86px;
}
.formation {
  scroll-margin-bottom: 65px;
}
.formation :is(button:not(.primary), input) {
  scroll-margin-bottom: 60px;
}

.head {
  display: flex;
  justify-content: space-between;
  gap: 6px;
  align-items: center;
}
.route {
  margin: 8px 0;
  min-height: 68px;
}
.route b {
  color: #f5fffc;
}
.route .result {
  margin-top: 5px;
}
.route p {
  font-size: 13px;
  margin-bottom: 0;
}
.route small {
  line-height: 1.45;
  display: block;
  font-size: 12px;
}
.number {
  padding: 4px 1px;
}
.number span {
  font-size: 14px;
}
.number small {
  font-size: 12px;
}
.number button {
  padding: 0;
}
</style>
