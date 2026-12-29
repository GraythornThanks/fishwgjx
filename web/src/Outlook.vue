<script setup lang="ts">
import { computed, ref } from 'vue'
import { type State, clock, duration, sum } from './game'
import { usePreview } from './preview'
type Projection = {
  Level: number
  Power: number
  HQ: number
  Gap: number
  Metal: number
  Rate: number
  Mined: number
  Refunded: number
  PendingRefund: number
  Overflow: number
  Honor: number
  Refits: number
  Repaired: number
  AidUsed: number
  Completed: number[]
  Spent: number[]
  Blocker: State['Blocker']
}
interface Path {
  Day: Projection
  ThreeDays: Projection
  SevenDays: Projection
  Balances: number[]
}
interface Prediction {
  Time: number
  Seq: number
  Result: Path
  Current?: Path
}
const props = defineProps<{ v: State; plan?: Record<string, unknown> }>()
const hours = ref(24)
const request = computed(() => ({
  ...props.plan,
  Kind: props.plan ? 'plan' : 'outlook',
  Seat: props.v.Me.ID + 1,
}))
// Refresh on economic events or a new hour. A clock-only frame must never
// clear the chart or start a request for every unit of production.
const context = computed(() => {
  const v = props.v,
    p = v.Me
  return JSON.stringify([
    v.Boot,
    p.Seq,
    Math.floor(v.Time / 3600),
    v.Beacon,
    v.Level,
    v.Land,
    v.Rate,
    v.Peers.map((x) => x.Power),
    p.Jobs,
    p.Repairing,
    p.Guarding,
    p.March?.Force,
    p.Special,
    p.Totals.Loot,
    p.Totals.Refunded,
    v.Sites?.filter((s) => s.Owner === p.ID).map((s) => s.ID),
  ])
})
const { result, failed, refresh } = usePreview<Prediction>(request, context, 'outlook')
const key = computed(() => (hours.value === 24 ? 'Day' : hours.value === 72 ? 'ThreeDays' : 'SevenDays'))
const trial = computed(() => result.value?.Result[key.value])
const base = computed(() => result.value?.Current?.[key.value])
const differences = computed(() => {
  const t = trial.value,
    b = base.value
  if (!t || !b) return ''
  return [
    '库存 ' + signed(t.Metal - b.Metal),
    '完工 ' + signed(sum(t.Completed) - sum(b.Completed)),
    '溢出 ' + signed(t.Overflow - b.Overflow),
  ].join(' · ')
})
function signed(n: number) {
  return n > 0 ? '+' + n : String(n)
}
const ymax = computed(() => {
  const max = Math.max(
    ...(result.value?.Result.Balances.slice(0, hours.value + 1) || []),
    ...(result.value?.Current?.Balances.slice(0, hours.value + 1) || []),
  )
  return Math.max(1000, Math.ceil(max / 1000) * 1000)
})
function points(path: Path) {
  return path.Balances.slice(0, hours.value + 1)
    .map((v, i) => [(i * 240) / hours.value, 70 - (68 * v) / ymax.value].join(','))
    .join(' ')
}
const block = computed(() => {
  const b = trial.value?.Blocker
  if (!b) return ''
  if (b.Kind === 'reserve') return '仍受保留额限制，可调到 ' + b.Limit + ' 或更低。'
  if (b.Kind === 'capacity') return '兵营已满，仍有补兵目标未完成。'
  if (b.Kind === 'guard') return '驻防与补兵冲突，还差 ' + b.Limit + ' 个兵位。'
  return '队列仍在等指挥中心升级。'
})
</script>
<template>
  <section class="outlook">
    <div class="segments">
      <button
        v-for="h in [24, 72, 168]"
        :key="h"
        :class="{ on: hours === h }"
        :aria-pressed="hours === h"
        @click="hours = h"
      >
        {{ h === 168 ? '7 世界日' : h + ' 世界小时' }}
      </button>
    </div>
    <div v-if="failed" class="box">本次试算失败，计划未改动。<button @click="refresh">重试试算</button></div>
    <template v-else-if="trial && result">
      <div class="stock" role="status">
        <div>
          <small>{{ base ? '草案' : '预计' }}库存</small><b>{{ trial.Metal.toLocaleString('en-US') }}</b>
        </div>
        <div>
          <small>支出</small><b>{{ sum(trial.Spent) }}</b>
        </div>
        <div>
          <small>仓满溢出</small><b :class="{ danger: trial.Overflow > 0 }">{{ trial.Overflow }}</b>
        </div>
      </div>
      <div class="comparison" v-if="base">
        <div><em>━ 草案</em> 相比 <strong>┄ 现行计划</strong></div>
        <div>{{ differences }}</div>
      </div>
      <figure>
        <figcaption>
          <span>金属库存</span><span>{{ hours }} 小时后 · 现实 {{ duration((hours * 3600) / v.Speed) }}</span>
        </figcaption>
        <div class="plot">
          <div>
            <span>{{ ymax.toLocaleString('en-US') }}</span
            ><span>0</span>
          </div>
          <svg
            role="img"
            :aria-label="'库存走势，从 ' + result.Result.Balances[0] + ' 到 ' + trial.Metal"
            viewBox="0 0 240 72"
            preserveAspectRatio="none"
          >
            <path
              d="M0 2H240M0 36H240M0 70H240M60 2V70M120 2V70M180 2V70"
              fill="none"
              stroke="#365362"
              stroke-width="1"
            />
            <polygon :points="'0,70 ' + points(result.Result) + ' 240,70'" fill="#80e7c21a" />
            <polyline :points="points(result.Result)" fill="none" stroke="var(--mint)" stroke-width="2" />
            <polyline
              v-if="result.Current"
              :points="points(result.Current)"
              fill="none"
              stroke="var(--gold)"
              stroke-width="2"
              stroke-dasharray="5 4"
            />
          </svg>
        </div>
        <figcaption class="ticks">
          <span>现在</span><span v-for="i in 4" :key="i">+{{ (hours * i) / 4 }}h</span>
        </figcaption>
      </figure>
      <div v-if="block" class="issue">{{ block }}</div>
      <div class="lanes">
        <small>任务</small><small>完工</small><small>支出</small><small v-if="base">现行完工</small>
        <template v-for="(name, i) in ['建筑', '科研', '训练']" :key="i">
          <span>{{ name }}</span
          ><b>{{ trial.Completed[i] }}</b
          ><span>{{ trial.Spent[i] }}</span
          ><span v-if="base">{{ base.Completed[i] }}</span>
        </template>
      </div>
      <div class="details">
        <div>采矿入库 {{ trial.Mined }} · 期末产量 {{ trial.Rate }} / 时</div>
        <div>世界 Lv.{{ trial.Level }} · 指挥中心 Lv.{{ trial.HQ }} · 荣誉 +{{ trial.Honor }}</div>
        <div>
          发展 {{ v.Peers[v.Me.ID].Power }} → {{ trial.Power }} ·
          <em>{{ trial.Gap ? '距目标还差 ' + trial.Gap + ' 点' : '达到追赶目标' }}</em>
        </div>
        <div v-if="trial.Refunded || trial.PendingRefund">
          退款入库 {{ trial.Refunded }} · 待退 {{ trial.PendingRefund }}
        </div>
        <div v-if="trial.AidUsed || trial.Refits || trial.Repaired">
          补助使用 {{ trial.AidUsed }} · 改训 {{ trial.Refits }} · 修复 {{ trial.Repaired }}
        </div>
      </div>
      <div class="source">
        <small>第 {{ 1 + Math.floor(result.Time / 86400) }} 天 {{ clock(result.Time) }} 起算</small
        ><button @click="refresh">重新试算</button>
      </div>
    </template>
    <p v-else role="status">正在试算收支…</p>
    <small
      >沿用现有托管开关与手动队列。假设领地和同事的公开发展值不变，无人下达新指令。未计战斗、讨伐和探索收益。{{
        plan ? '草案尚未保存。' : ''
      }}</small
    >
  </section>
</template>
<style scoped>
.outlook {
  font-variant-numeric: tabular-nums;
}
.segments button {
  padding: 0 2px;
  font-size: 13px;
}
@media (max-width: 312px) {
  .segments button {
    font-size: 12px;
  }
}
.stock,
.source,
figcaption {
  display: flex;
  justify-content: space-between;
  align-items: center;
}
.stock {
  padding: 6px 10px;
  background: var(--deep);
  text-align: right;
}
.stock div:first-child {
  text-align: left;
}
.stock b {
  display: block;
  font-size: 18px;
}
.stock div:first-child b,
.source button,
.lanes b {
  color: var(--mint);
}
.comparison {
  padding: 6px 1px 0;
  font-size: 13px;
  line-height: 1.7;
}
.comparison strong {
  color: var(--gold);
  font-weight: 500;
}
figure {
  margin: 8px 0 14px;
  background: var(--deep);
  padding: 9px;
}
figcaption,
.plot div {
  font-size: 12px;
  color: var(--dim);
}
.plot {
  display: flex;
  gap: 6px;
  margin: 6px 0 2px;
}
.plot div {
  display: flex;
  flex-direction: column;
  justify-content: space-between;
  width: 40px;
  text-align: right;
}
.plot svg {
  width: 100%;
  min-width: 0;
  flex: 1;
  height: 78px;
}
.ticks {
  margin-left: 41px;
}
.lanes {
  display: grid;
  grid-template-columns: 1fr 1fr 1fr;
  gap: 7px;
  text-align: right;
  font-size: 14px;
}
.lanes:has(> small:nth-child(4)) {
  grid-template-columns: 1fr 1fr 1fr 1.3fr;
}
.lanes > span:first-of-type,
.lanes > small:first-child,
.lanes > span:has(+ b) {
  text-align: left;
}
.details {
  border-top: 1px solid var(--edge);
  margin-top: 11px;
  padding-top: 10px;
  font-size: 14px;
  line-height: 1.65;
}
.issue {
  font-size: 14px;
  line-height: 1.6;
  color: var(--gold);
  padding: 0 0 10px;
}
.source button {
  padding: 0 2px;
  font-size: 14px;
}
.outlook > small {
  line-height: 1.6;
  display: block;
  margin-bottom: 8px;
}
@media (max-height: 225px) {
  .outlook .segments {
    margin: 0 0 4px;
  }
  .stock {
    padding: 5px 4px;
    gap: 2px;
  }
  .stock small {
    font-size: 12px;
  }
  .stock b {
    display: inline;
    font-size: 13px;
    margin-left: 3px;
  }
}
</style>
