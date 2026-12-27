<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { dist, point, duration, type MapData, type Point, type Site, type State } from './game'
import { usePreview, type Preview } from './preview'
import Icon from './Icon.vue'
import Chart from './Chart.vue'
const props = defineProps<{ v: State; map: MapData; tiny: boolean; busy: string }>()
const emit = defineEmits<{
  travel: [cmd: Record<string, unknown>]
  inspect: [s: Site]
  wide: [value: boolean]
  back: []
}>()
const me = computed(() => props.v.Me)
const signals = computed(() => [
  { at: props.v.Spotlight, name: '本周焦点', icon: 'relay' },
  { at: props.v.Operation.At, name: '中央信标', icon: 'beacon' },
  { at: props.v.NextSpotlight, name: '下周焦点', icon: 'relay' },
])
const onSite = (at: Point) => props.v.Sites.find((s) => dist(s, at) === 0)
const clean = (a: Point) => point(a.X, a.Y)
const travel = computed(() => !!me.value.Route?.length)
const active = computed(() => travel.value && me.value.Mission === 'recon')
const draft = ref<Point[]>(signals.value.filter((s) => !onSite(s.at)).map((s) => clean(s.at)))
const stops = computed(() => (active.value ? me.value.Waypoints || [] : draft.value))
watch(active, (now, was) => {
  if (was && !now) draft.value = []
})
const choosing = ref(false)
function choose(value: boolean) {
  choosing.value = value
  emit('wide', value)
}
function add(at: Point) {
  if (draft.value.length >= 3 || contains(at)) return
  draft.value.push(clean(at))
  choose(false)
}
function first(i: number) {
  const [moved] = draft.value.splice(i, 1)
  draft.value.splice(i - 1, 0, moved)
}
function label(at: Point) {
  return signals.value.find((s) => dist(s.at, at) === 0)?.name || onSite(at)?.Name || '自定坐标'
}
const contains = (at: Point) => draft.value.some((s) => !dist(s, at))
const order = computed(() =>
  !travel.value && !props.busy && draft.value.length
    ? { Kind: 'recon', Seat: me.value.ID + 1, Waypoints: draft.value }
    : undefined,
)
const context = computed(() =>
  JSON.stringify([me.value.Mech, props.v.Level, me.value.Seq, ...props.v.Peers.map((o) => o.Buildings)]),
)
const { result, failed, refresh } = usePreview<Preview & { Route?: Point[] }>(order, context)
const eta = computed(() =>
  duration((active.value ? props.v.TravelTime : (result.value?.Count || 0) * 6) / props.v.Speed),
)
const etaWeek = computed(() => {
  const left = (604800 - (props.v.Time % 604800)) / props.v.Speed
  const days = Math.floor(left / 86400)
  return days ? days + '天' + Math.floor((left % 86400) / 3600) + '时' : duration(left)
})
function submit() {
  if (order.value && result.value?.OK) emit('travel', order.value)
}
</script>
<template>
  <Chart
    v-if="choosing"
    :v="v"
    :map="map"
    :tiny="tiny"
    :choosing="draft"
    :preview="result?.Route"
    :center="draft.at(-1)"
    @pick="add"
    @back="choose(false)"
  />
  <section v-else class="recon">
    <div class="strip">
      <strong>{{ active ? '巡察中' : '巡察路线' }} · {{ stops.length }} / 3</strong>
      <button v-if="!travel && !busy" @click="choose(true)">
        <Icon name="locate" :size="17" />{{ stops.length === 3 ? '预览地图' : '地图选点' }}
      </button>
    </div>
    <p v-if="busy || (travel && !active)" class="danger">
      {{ busy || '机甲正在移动，先停止原任务才能巡察。' }}
    </p>
    <template v-else>
      <div v-for="(at, i) in stops" :key="at.X + ',' + at.Y" class="station">
        <b>{{ i + 1 }}</b>
        <span
          >{{ label(at)
          }}<small
            >{{ at.X }}, {{ at.Y }} ·
            {{
              onSite(at)?.Name ||
              (dist(at, v.Spotlight) === 0
                ? v.Spotlight.Name
                : dist(at, v.NextSpotlight) === 0
                  ? v.NextSpotlight.Name
                  : '坐标巡察')
            }}</small
          ></span
        >
        <template v-if="!active">
          <button :aria-label="'上移第' + (i + 1) + '站'" :disabled="i === 0" @click="first(i)">↑</button>
          <button :aria-label="'移除第' + (i + 1) + '站'" @click="draft.splice(i, 1)">×</button>
        </template>
      </div>
      <p v-if="!stops.length">从下方信号或战区图选择目标，最多三处。</p>
      <button class="row danger" v-else-if="active" @click="emit('travel', { Kind: 'stop' })">
        停止巡察<em>还需 {{ eta }}</em>
      </button>
      <button v-else-if="failed" class="row danger" @click="refresh">路线预览失败<em>重试</em></button>
      <p v-else-if="result && !result.OK" class="danger">{{ result.Reason }}</p>
      <button v-else class="primary" :disabled="!result?.OK" @click="submit">
        {{ result ? '开始巡察 · ' + result.Count + ' 格 · 约 ' + eta : '正在规划…' }}
      </button>
      <p>机甲依次接近目标 3 格内。离线继续，不攻击、不占领。遇到障碍会绕路，无法抵达时停下。</p>
    </template>
    <h3>公开信号 · {{ etaWeek }} 后换周</h3>
    <div class="signal" v-for="s in signals" :key="s.name">
      <button class="row" :disabled="!onSite(s.at)" @click="emit('inspect', onSite(s.at)!)">
        <Icon :name="s.icon" :size="29" /><span
          >{{ s.name
          }}<small>{{ s.at.X }}, {{ s.at.Y }} · {{ onSite(s.at) ? '查看详情 ›' : '未侦察' }}</small></span
        >
      </button>
      <button
        v-if="!travel && !busy"
        :disabled="contains(s.at) || stops.length >= 3"
        :aria-label="'加入' + s.name"
        @click="add(s.at)"
      >
        {{ contains(s.at) ? '已选' : '加入' }}
      </button>
    </div>
    <button class="row" @click="emit('back')">‹ 返回探索</button>
  </section>
</template>
<style scoped>
.strip,
.station,
.signal,
.strip button {
  display: flex;
  align-items: center;
  gap: 5px;
}
.strip,
.station,
.signal {
  justify-content: space-between;
}
.strip {
  color: var(--gold);
  min-height: 44px;
}
.strip button,
.station button,
.signal > button:last-child:not(.row) {
  min-width: 44px;
  min-height: 44px;
  background: #254854;
  color: var(--mint);
  font-size: 14px;
  border-radius: 3px;
  padding: 0 9px;
}
.station {
  background: #102832;
  margin-top: 5px;
  padding: 4px;
}
.station b {
  display: grid;
  place-items: center;
  width: 22px;
  height: 22px;
  color: var(--mint);
  background: #254854;
  border-radius: 50%;
  margin: 0 3px;
}
.station button {
  font-size: 19px;
}
.station span,
.signal .row {
  min-width: 0;
  flex: 1;
  font-size: 14px;
}
.station small,
.signal small {
  display: block;
  font-size: 12px;
  line-height: 1.6;
}
.signal .row:disabled {
  opacity: 1;
  color: var(--dim);
}
.signal .row {
  border: 0;
  gap: 6px;
}
.signal {
  border-bottom: 1px solid var(--edge);
}
.recon p {
  margin: 6px 0;
  font-size: 13px;
}
</style>
