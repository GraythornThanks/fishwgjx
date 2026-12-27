<script setup lang="ts">
import { computed, shallowRef, ref, watch } from 'vue'
import { colors, duration, type Spotlight, type State } from './game'
import { request } from './connection'

interface Standing {
  ID: number
  Honor: number
  FocusHours: number
  Rank: number
  Name: string
  Title: string
  Progress: number[]
}
interface Board {
  Spotlight?: Spotlight
  Number: number
  From: number
  Until: number
  Signals: number
  Rows: Standing[]
}
interface Medal {
  Name: string
  Track: number
  Goal: number
}
interface Book {
  CurrentWeek: Board
  CurrentSeason: Board
  Weeks: Board[] | null
  Seasons: Board[] | null
  Career: number[]
  Medals: Medal[]
}
const props = defineProps<{ v: State; send: (cmd: Record<string, unknown>) => Promise<boolean> }>()
const emit = defineEmits<{ back: [] }>()
const tabs = ['周榜', '赛季', '成就']
const tracks = ['军事', '建设', '探索', '科技', '合作']
const units = ['获胜与成功防守', '建筑升级', '勘探地块', '科研升级', '协作贡献']
const tints = ['#ef9b75', '#ffc96c', '#7ae8d0', '#79c8ff', '#c9adff']
const section = ref(0),
  period = ref(0),
  retry = ref(0),
  busy = ref(false)
const book = shallowRef<Book>(),
  failed = ref(false)
const refreshKey = computed(() =>
  [
    Math.floor(props.v.Time / 3600),
    props.v.Beacon,
    props.v.Me.Seq,
    props.v.Me.Totals.Assists,
    props.v.Me.Totals.Victories,
    props.v.Me.Totals.Defended,
    props.v.Me.Route?.length ? 'walking' : props.v.Me.Mech.X + ',' + props.v.Me.Mech.Y,
    ...props.v.Peers.map((p) => [p.Name, p.Title, p.Claimed, p.Power, p.Score, p.FocusHours].join(':')),
  ].join('|'),
)
watch(
  [refreshKey, retry],
  (_, __, clean) => {
    const controller = new AbortController()
    const timer = window.setTimeout(async () => {
      failed.value = false
      try {
        const data = await request<Book>('records', undefined, controller.signal)
        if (!controller.signal.aborted) book.value = data
      } catch {
        if (!controller.signal.aborted) failed.value = true
      }
    }, 60)
    clean(() => {
      controller.abort()
      clearTimeout(timer)
    })
  },
  { immediate: true },
)
const periods = computed(() => {
  const b = book.value
  if (!b) return []
  return section.value === 0 ? [b.CurrentWeek, ...(b.Weeks || [])] : [b.CurrentSeason, ...(b.Seasons || [])]
})
const current = computed(() => periods.value.find((b) => b.Number === period.value) || periods.value[0])
const live = computed(() => current.value === periods.value[0])
const showFocus = computed(() => {
  const b = current.value
  return (
    !!b && (!!b.Spotlight || (section.value === 1 && (live.value || b.Rows.some((r) => r.FocusHours > 0))))
  )
})
const day = (time: number) => 1 + Math.floor(time / 86400)
const progress = (m: Medal) => book.value?.Career[m.Track] || 0
const unlocked = (m: Medal) => progress(m) >= m.Goal
function remaining(seconds: number) {
  if (seconds < 86400) return duration(seconds)
  const hours = Math.floor((seconds % 86400) / 3600)
  return Math.floor(seconds / 86400) + '天' + (hours ? hours + '时' : '')
}
const medalCount = computed(() => book.value?.Medals.filter(unlocked).length || 0)
const name = (b: Board) => '第 ' + b.Number + (section.value === 0 ? ' 周' : ' 赛季')
function switchTab(i: number) {
  section.value = i
  period.value = 0
}
async function wear(id: number) {
  if (busy.value) return
  busy.value = true
  try {
    await props.send({ Kind: 'title', ID: id === props.v.Me.TitleID ? 0 : id })
  } finally {
    busy.value = false
  }
}
</script>
<template>
  <section class="book">
    <div class="segments">
      <button
        v-for="(label, i) in tabs"
        :key="label"
        :class="{ on: section === i }"
        :aria-pressed="section === i"
        @click="switchTab(i)"
      >
        {{ label }}
      </button>
    </div>
    <button v-if="failed" class="row danger" @click="retry++">记录更新失败 <em>重试</em></button>
    <p v-if="!failed && !book">正在读取记录…</p>
    <template v-if="book && current && section !== 2">
      <div class="period">
        <select v-model="period" aria-label="选择排行时段">
          <option v-for="(board, i) in periods" :value="i === 0 ? 0 : board.Number" :key="board.Number">
            {{ name(board) }}{{ i === 0 ? ' · 当前' : '' }}
          </option>
        </select>
        <span v-if="live">距结算 {{ remaining((current.Until - v.Time) / v.Speed) }}</span>
        <span v-else>第 {{ day(current.From) }}–{{ day(current.Until - 1) }} 天</span>
      </div>
      <div v-if="current.Spotlight" class="notice">
        {{ live ? '本周焦点' : '当周焦点' }} · {{ current.Spotlight.Name }}（{{ current.Spotlight.X }},
        {{ current.Spotlight.Y }}）
      </div>
      <div v-if="current.From > (current.Number - 1) * (section ? 2419200 : 604800)" class="notice">
        从第 {{ day(current.From) }} 天升级存档起统计，保留当周已有荣誉。
      </div>
      <div
        class="standing"
        :class="{ self: r.ID === v.Me.ID }"
        v-for="r in current.Rows"
        :key="r.ID"
        :style="{ '--side': colors[r.ID] }"
      >
        <div class="name">
          <strong :class="{ lead: r.Rank === 1 }">{{ r.Rank || '–' }}</strong>
          <span
            ><b>{{ r.Name }}</b
            >{{ r.ID === v.Me.ID ? ' · 我' : '' }}</span
          >
          <em>{{ r.Honor }} 荣誉</em>
        </div>
        <small v-if="showFocus || r.Title" class="tag"
          >{{ r.Title
          }}<template v-if="showFocus"
            >{{ r.Title ? ' · ' : '' }}焦点持有 {{ r.FocusHours }} 小时</template
          ></small
        >
        <div class="stats">
          <span v-for="(n, i) in r.Progress" :key="i" :title="units[i]"
            >{{ tracks[i] }}<b>{{ n }}</b></span
          >
        </div>
      </div>
      <div class="notes">
        <b>成功修复信标 {{ current.Signals }} / {{ section === 0 ? 1 : 4 }}</b>
        <p>
          按领地荣誉排名。同分看焦点完整持有小时，两项相同则并列，零分暂不排名。每周更换焦点，持有时间不受每日荣誉上限影响。赛季合计
          4 周，结算后保留发展进度。
        </p>
        <p>五项记录依次为胜场、建筑升级、勘探地块、科研升级和协作贡献。仅作纪念，不提高战力。</p>
      </div>
    </template>
    <template v-else-if="book && section === 2">
      <div class="achieved">
        已达成 {{ medalCount }} / {{ book.Medals.length }}
        <span>{{ v.Peers[v.Me.ID].Title || '未展示称号' }}</span>
      </div>
      <p>
        达成后可选一个称号展示。每次实战增援或参与成功的联合行动记 1
        次合作，成功修复信标后，周结算时每份捐献再记 1 次。
      </p>
      <button
        v-for="(m, i) in book.Medals"
        :key="m.Name"
        class="medal"
        :disabled="busy || !unlocked(m)"
        :aria-pressed="i + 1 === v.Me.TitleID"
        @click="wear(i + 1)"
      >
        <svg viewBox="0 0 20 24" width="34" height="41" aria-hidden="true" shape-rendering="crispEdges">
          <path d="M4 13H16V24L10 20L4 24Z" :fill="unlocked(m) ? '#b55744' : '#425967'" />
          <path
            d="M6 0H14V2H17V5H19V13H17V16H14V18H6V16H3V13H1V5H3V2H6Z"
            :fill="unlocked(m) ? tints[m.Track] : '#607782'"
          />
          <path d="M6 4H14V6H16V12H14V14H6V12H4V6H6Z" fill="#213b48" />
          <path
            v-for="k in (i % 3) + 1"
            :key="k"
            d="M0 0V6"
            :transform="'translate(' + (10 + (k - 1 - (i % 3) / 2) * 3) + ' 6)'"
            :stroke="unlocked(m) ? tints[m.Track] : '#8ba0a8'"
            stroke-width="2"
          />
        </svg>
        <span
          >{{ m.Name }}
          <small>{{ units[m.Track] }} {{ Math.min(progress(m), m.Goal) }} / {{ m.Goal }}</small>
          <progress :value="Math.min(progress(m), m.Goal)" :max="m.Goal"></progress>
        </span>
        <em>{{ i + 1 === v.Me.TitleID ? '隐藏' : unlocked(m) ? '展示' : '未达成' }}</em>
      </button>
    </template>
    <button class="row" @click="emit('back')">‹ 返回四方势力</button>
  </section>
</template>
<style scoped>
.book > .segments {
  position: sticky;
  top: -12px;
  z-index: 1;
  background: #172d39;
  box-shadow:
    0 4px #172d39,
    0 -12px #172d39;
  padding-top: 4px;
}
@media (max-width: 740px), (max-height: 440px) {
  .book > .segments {
    top: -6px;
  }
}

.book {
  font-variant-numeric: tabular-nums;
}
.period,
.achieved,
.name,
.medal,
.stats {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 6px;
}
.period,
.achieved {
  font-size: 13px;
  color: var(--dim);
  margin: 8px 0 12px;
}
.period select {
  color: var(--gold);
  background: #112731;
  border: 1px solid #45626c;
  padding: 0 5px;
  max-width: 55%;
  min-height: 44px;
  border-radius: 3px;
  font-size: 14px;
}
.achieved span,
.notes b {
  color: var(--mint);
}
.notice {
  color: #ffe09e;
  font-size: 12px;
  line-height: 1.6;
}
.standing {
  padding: 9px 10px 10px;
  border-left: 3px solid var(--side);
  border-bottom: 1px solid #3e5860;
  background: #102732;
  margin-top: 7px;
}
.standing.self {
  background: #21404b;
}
.name span {
  flex: 1;
  color: var(--side);
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}
.name strong {
  font-size: 16px;
  min-width: 19px;
  color: #acc3cc;
}
.name strong.lead {
  color: var(--gold);
}
.name,
.medal {
  font-size: 15px;
}
.name em,
.medal em {
  font-size: 13px;
}
.tag {
  display: block;
  font-size: 12px;
  color: #efce8b;
  padding: 4px 0 0 26px;
}
.stats {
  margin-top: 8px;
  text-align: center;
  line-height: 1.4;
  color: var(--dim);
  font-size: 12px;
}
.stats span {
  width: 20%;
}
.stats b {
  display: block;
  color: #e7f2f2;
  font-weight: 500;
  font-size: 14px;
}
.notes {
  margin: 17px 0;
}
.notes,
.notes p,
.book > p {
  font-size: 13px;
  line-height: 1.6;
}
.medal {
  justify-content: flex-start;
  gap: 12px;
  padding: 10px 4px;
  border-bottom: 1px solid #375460;
  width: 100%;
  text-align: left;
}
.medal:disabled {
  opacity: 1;
  color: #9ab2bd;
}
.medal:disabled em {
  color: #90aab7;
}
.medal span {
  flex: 1;
}
.medal small {
  display: block;
  font-size: 12px;
  margin-top: 4px;
}
.medal progress {
  height: 4px;
  margin-top: 5px;
}
.medal[aria-pressed='true'] {
  background: #1e4347;
}
</style>
