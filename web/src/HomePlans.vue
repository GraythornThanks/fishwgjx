<script setup lang="ts">
import { computed, nextTick, ref, watch } from 'vue'
import { type MapData, type State, type Point, clock, direction, dist } from './game'
import { usePreview, type HomeQuote } from './preview'
import HomeMap from './HomeMap.vue'
const props = defineProps<{
  v: State
  map: MapData
  send: (cmd: Record<string, unknown>) => Promise<boolean>
}>()
const emit = defineEmits<{ defense: []; locate: [Point]; interact: [] }>()
const me = computed(() => props.v.Me)
const slots = ['方案 A', '方案 B', '切换前']
const selected = ref(0)
const slot = computed(() => props.v.HomePlans[selected.value])
const wave = ref(2)
const current = ref(false)
const saving = ref(false)
const overwrite = ref(false)
const currentCount = computed(
  () => me.value.Buildings.filter((b) => b.Zone === 0 && b.Kind !== 'outpost').length,
)
const common = computed(() => ({
  Index: selected.value,
  LayoutRev: slot.value.Rev,
  BaseSeq: me.value.Seq,
  Seat: me.value.ID + 1,
}))
const order = computed(() =>
  !slot.value.Rev ? undefined : { Kind: 'applyHome', ...common.value, Lane: wave.value },
)
const travel = ref([0, 0])
const { result, failed, refresh } = usePreview<HomeQuote>(
  order,
  computed(() => {
    const v = props.v,
      p = v.Me
    const near = (pt: Point | null) => (pt && dist(p.Home, pt) <= 10 ? pt : null)
    return JSON.stringify([
      p.Troops,
      p.Lv,
      p.Special,
      p.NextSpecial,
      p.DefenseOrder,
      travel.value.map((t) => !!p.NextSpecial && p.SpecialAt <= v.Time + t),
      v.Level,
      v.Ally,
      v.Land,
      !!v.Frontier.Siege,
      v.Frontier.ChallengeAt > v.War,
      p.Buildings.filter((b) => (b.RepairUntil || 0) > v.Time).map((b) => b.ID),
      near(p.Mech),
      ...v.Peers.map((o) => [o.Incoming?.Target, near(o.Mech)]),
    ])
  }),
)
const quote = computed(() => result.value?.Home)
watch(quote, (q) => {
  if (q) travel.value = [q.Current?.Travel || 0, q.Proposed?.Travel || 0]
})
const changes = computed(() => quote.value?.Changes || [])
const changed = computed(() => changes.value.length > 0)
const target = computed(() => !current.value && changed.value)
const model = computed(() => (target.value ? quote.value?.Proposed : quote.value?.Current))
const problems = computed(() => changes.value.filter((b) => b.Reason))
const top = ref<HTMLElement>()
function reset() {
  current.value = overwrite.value = false
  emit('interact')
}
function choose(i: number) {
  selected.value = i
  reset()
}
function compare(level: number) {
  wave.value = level
  reset()
}
watch(common, (a, b) => {
  if (a.BaseSeq !== b.BaseSeq || a.LayoutRev !== b.LayoutRev) overwrite.value = false
})
async function submit(kind: 'saveHome' | 'applyHome') {
  if (saving.value) return
  const apply = kind === 'applyHome'
  if (!apply && slot.value.Rev && !overwrite.value) {
    overwrite.value = true
    emit('interact')
    return
  }
  if (apply && !result.value?.OK) return
  saving.value = true
  try {
    const ok = await props.send({
      Kind: kind,
      ...common.value,
      Lane: wave.value,
      Confirm: apply || overwrite.value,
    })
    if (ok) {
      overwrite.value = current.value = false
      if (apply && selected.value === 2) selected.value = 0
      nextTick(() => top.value?.scrollIntoView({ block: 'start' }))
    } else refresh()
  } finally {
    saving.value = false
  }
}
</script>
<template>
  <section class="homePlans" ref="top">
    <div class="segments slots" aria-label="家园方案位置">
      <button
        v-for="(name, i) in slots"
        :key="i"
        :disabled="saving || (i === 2 && !v.HomePlans[2].Rev)"
        :class="{ on: selected === i }"
        :aria-pressed="selected === i"
        @click="choose(i)"
      >
        {{ name }}<small>{{ v.HomePlans[i].Rev ? v.HomePlans[i].Count + ' 座' : '空' }}</small>
      </button>
    </div>
    <template v-if="!slot.Rev">
      <div class="box">
        当前家园 · {{ currentCount }} 座建筑<br />保存布局后可以自由搬迁，再随时切换回来。
      </div>
      <button class="primary" :disabled="saving" @click="submit('saveHome')">
        保存到{{ slots[selected] }}
      </button>
      <HomeMap class="map" :v="v" :map="map" :changes="[]" />
    </template>
    <template v-else>
      <div class="stamp">
        <span>第 {{ 1 + Math.floor(slot.SavedAt / 86400) }} 天 {{ clock(slot.SavedAt) }} 保存</span>
        <button v-if="selected !== 2 && !overwrite" :disabled="saving" @click="submit('saveHome')">
          覆盖保存
        </button>
      </div>
      <div v-if="overwrite" class="box">
        用当前 {{ currentCount }} 座建筑覆盖{{ slots[selected] }}，之前的记录会被替换。
        <div class="segments">
          <button :disabled="saving" @click="overwrite = false">取消</button
          ><button :disabled="saving" @click="submit('saveHome')">确认覆盖</button>
        </div>
      </div>
      <button class="row" v-if="failed" @click="refresh">试算失败 <em>重新检查 ›</em></button>
      <p v-else-if="!result">检查建筑位置和通道…</p>
      <template v-else>
        <div v-if="!changed" class="box">
          {{ result.Reason }}
          <span v-if="quote?.Skipped"><br />已拆除或移出家园 {{ quote.Skipped }} 座</span>
        </div>
        <template v-else>
          <div class="segments compare">
            <button :class="{ on: current }" :aria-pressed="current" @click="current = true">当前布局</button>
            <button :class="{ on: !current }" :aria-pressed="!current" @click="current = false">
              切换后 · {{ changes.length }} 处
            </button>
          </div>
        </template>
        <div class="compareMap">
          <HomeMap
            :v="v"
            :map="map"
            :route="model?.Route"
            :guns="model?.Guns"
            :changes="target ? changes : []"
          />
          <div class="legend">
            <b>{{ target ? '切换后' : '当前家园' }}</b>
            <small v-if="target" class="gold">金框 · 调整位置</small>
            <small v-if="target && problems.length" class="danger"
              >红叉 · 冲突 {{ problems.length }} 处</small
            >
            <small v-if="model" class="orange">橙线 · 敌军路径</small>
            <small v-if="model">绿框 · 拦截范围</small>
            <small>金点 · 建筑出口</small>
          </div>
        </div>
        <div class="box" v-if="changed && !result.OK">
          <b class="danger">{{ result.Reason }}</b>
          <button v-if="result.Blocked" class="row" @click="emit('locate', result.Blocked)">
            定位冲突 <em>›</em>
          </button>
        </div>
        <template v-if="quote?.Current && quote.Proposed">
          <div class="segments waves">
            <button
              v-for="(name, i) in ['先遣队', '攻坚队', '主力军']"
              :key="name"
              :class="{ on: i + 1 === wave }"
              @click="compare(i + 1)"
            >
              {{ name }}
            </button>
          </div>
          <table>
            <thead>
              <tr>
                <th>预计</th>
                <th>结果</th>
                <th>拦截</th>
                <th>送修</th>
              </tr>
            </thead>
            <tbody>
              <tr
                v-for="(r, i) in [quote.Current, quote.Proposed]"
                :key="i"
                :class="{ active: !!i === target }"
              >
                <th>{{ i ? '切换后' : '当前' }}</th>
                <td :class="{ danger: !r.Won }">{{ r.Won ? '守住' : '失守' }}</td>
                <td>{{ r.Salvos }} 次</td>
                <td>{{ r.Damaged }} 台</td>
              </tr>
            </tbody>
          </table>
          <small>按当前驻军与战术试算，不会发起挑战。</small>
        </template>
        <p v-else-if="quote?.Note">暂时无法比较战损 · {{ quote.Note }}</p>
        <template v-if="changed">
          <p v-if="quote?.Skipped" class="gold">跳过已拆除或移出家园的 {{ quote.Skipped }} 座建筑。</p>
          <details>
            <summary>查看 {{ changes.length }} 处变动</summary>
            <div class="change" v-for="b in changes" :key="b.ID">
              <span>{{ map.Catalog[b.Kind].Name }} · {{ b.X }}, {{ b.Y }} 朝{{ direction[b.Dir] }}</span
              ><small v-if="b.Reason" class="danger">{{ b.Reason }}</small>
            </div>
          </details>
          <button class="primary" :disabled="saving || !result.OK || overwrite" @click="submit('applyHome')">
            {{ selected === 2 ? '恢复切换前布局' : '切换到' + slots[selected] }} · 免费
          </button>
        </template>
      </template>
    </template>
    <small>只移动原有建筑或转换墙门。新增建筑留在原位，拆掉的不补建。切换会保留一份「切换前」布局。</small>
    <button class="row" @click="emit('defense')">基地防御 <em>实战挑战 ›</em></button>
  </section>
</template>
<style scoped>
.homePlans small {
  line-height: 1.45;
  display: block;
  font-size: 13px;
}
.segments button small {
  font-size: 12px;
  font-weight: 400;
}
.slots button {
  flex-direction: column;
  gap: 0;
  white-space: nowrap;
  padding: 3px 4px;
}
.stamp,
.compareMap {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
}
.stamp {
  font-size: 13px;
  color: #b1c7d0;
  margin-bottom: 7px;
}
.stamp button {
  min-height: 32px;
  padding: 4px 10px;
  border: 1px solid #43636b;
  color: var(--mint);
}
canvas {
  display: block;
  height: auto;
  image-rendering: pixelated;
  border: 1px solid #496568;
}
.map {
  width: min(100%, 240px);
  margin: 5px auto 12px;
}
.compareMap {
  justify-content: flex-start;
  gap: 12px;
  margin: 8px 0 12px;
  background: #10252e;
}
.compareMap canvas {
  width: min(56%, 172px);
}
.legend {
  color: var(--mint);
  line-height: 2;
}
.legend b {
  font-size: 15px;
}
.legend small {
  line-height: 1.75;
  font-size: 12px;
}
.gold {
  color: var(--gold);
}
.orange {
  color: #ff9b71;
}
table {
  border-collapse: collapse;
  width: 100%;
  font-size: 14px;
  margin-bottom: 6px;
  text-align: center;
}
th,
td {
  padding: 5px 2px;
  font-weight: 400;
  font-variant-numeric: tabular-nums;
}
thead {
  color: #9eb4bf;
  font-size: 13px;
}
tbody tr {
  border-top: 1px solid #385363;
}
.active {
  background: #173942;
  color: var(--mint);
}
details {
  font-size: 13px;
  padding: 10px 0 0;
}
summary {
  cursor: pointer;
  color: var(--gold);
}
.change {
  padding: 6px 4px;
  border-bottom: 1px solid #36505a;
}
@media (max-height: 440px) {
  .compareMap canvas {
    width: min(46%, 126px);
  }
  .legend small {
    line-height: 1.45;
  }
  .homePlans .segments {
    margin: 3px 0 7px;
  }
}
</style>
