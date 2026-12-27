<script setup lang="ts">
import { computed, ref, watchEffect, nextTick } from 'vue'
import {
  type State,
  type MapData,
  type Point,
  type Site,
  type Building,
  siteArt,
  occupied,
  dist,
  colors,
  signalLabels,
  point,
  clamp,
} from './game'
import { type Marker, chart, survey } from './chart'
import Icon from './Icon.vue'

const props = defineProps<{
  v: State
  map: MapData
  tiny: boolean
  center?: Point
  choosing?: Point[]
  preview?: Point[]
}>()
const emit = defineEmits<{
  back: []
  pick: [p: Point]
  locate: [p: Point]
  inspect: [s: Site]
  base: [b: Building, owner: number]
  atlas: []
  front: []
  explore: []
  signal: [at?: Point]
}>()
const start = props.center ? point(Math.round(props.center.X), Math.round(props.center.Y)) : props.v.Me.Mech
const startArea = props.map.Regions.findIndex(
  (area, i) => i < props.v.Level - 1 && occupied(start, area, area.Width),
)
const land = ref(startArea >= 0 ? startArea : props.v.Area)
const region = computed(() => props.map.Regions[land.value])
const names = computed(() => [
  '初始大陆',
  ...props.v.Islands.filter((a) => a.Level <= props.v.Level).map((a) => a.Name),
])
const canvas = ref<HTMLCanvasElement>()
const list = ref<HTMLElement>()
const vision = computed(() => props.v.Me.Seen)
const known = computed(() => atob(vision.value))
const terrain = computed(() => survey(props.map, region.value, known.value))
const inside = (pt: Point) => occupied(pt, region.value, region.value.Width)
interface Place extends Marker {
  site?: Site
  building?: Building
}
const points = computed(() => {
  const v = props.v
  const me = v.Me
  const items: Place[] = []
  const attacks = v.Peers.filter((o) => o.Incoming).map((o) => o.Incoming!.TargetAt)
  const alert = (at: Point) => attacks.some((pt) => pt && dist(at, pt) <= 1)
  for (const o of v.Peers) {
    if (o.Home && inside(o.Home)) {
      items.push({
        key: 'home' + o.ID,
        at: o.Home,
        name: o.ID === me.ID ? '我的基地' : o.Name + '的基地',
        icon: 'hq',
        owner: o.ID,
        detail: o.ID === me.ID ? '指挥中心 Lv.' + me.Lv[0] : '已定位',
        alert: o.ID === me.ID && !!v.Frontier.Siege,
      })
    }
    for (const b of (o.ID === me.ID ? me.Buildings : o.Buildings) || []) {
      if (b.Kind !== 'outpost' || !inside(b)) continue
      items.push({
        key: 'post' + o.ID + '-' + b.ID,
        at: b,
        name: '前哨站',
        owner: o.ID,
        icon: 'outpost',
        detail: o.ID === me.ID ? '我的前哨' : o.Name,
        building: b,
        alert: alert(b),
      })
    }
  }
  for (const s of v.Sites) {
    if (!inside(s)) continue
    const desc =
      s.Kind === 'ruin'
        ? s.Inspected[me.ID]
          ? '已搜寻'
          : '尚未搜寻'
        : s.Infested
          ? '赤蚀驻军'
          : s.Kind === 'camp'
            ? s.Ready > v.War
              ? '休整中'
              : '敌军营地'
            : s.Kind === 'beacon'
              ? '四席共享'
              : s.Owner < 0
                ? '未占领'
                : s.Owner === me.ID
                  ? '我方控制'
                  : v.Peers[s.Owner].Name
    items.push({
      key: 'site' + s.ID,
      name: s.Name,
      at: s,
      owner: s.Owner,
      icon: siteArt(s, me.ID),
      detail: s.ID === v.Spotlight.ID ? '焦点 · ' + desc : desc,
      site: s,
      alert: alert(s),
    })
  }
  const island = v.Islands[land.value - 1]
  if (island)
    items.push({
      key: 'port' + land.value,
      name: '登陆点',
      at: island.Landing,
      owner: -1,
      icon: 'landing',
      detail: island.Visited ? '已登陆' : '尚未登陆',
    })
  if (inside(me.Mech))
    items.push({
      key: 'me',
      name: '我的机甲',
      icon: 'mech',
      at: me.Mech,
      owner: me.ID,
      detail: me.Route?.length ? '行进中' : '当前位置',
    })
  for (const m of v.Signals || []) {
    if (!inside(m.At)) continue
    items.push({
      key: 'signal' + m.From + '-' + m.ID,
      signal: true,
      name: signalLabels[m.Kind],
      at: m.At,
      owner: m.From,
      icon: 'locate',
      detail: (m.From === me.ID ? '我的' : v.Peers[m.From].Name) + '标记',
    })
  }
  return items
})
const initial = points.value.find((m) => !dist(m.at, start))
const active = ref(initial?.key || 'me')
const groundTarget = ref<Point | undefined>(!initial && startArea >= 0 ? start : undefined)
const selected = computed<Place | undefined>(() => {
  const at = groundTarget.value
  if (!at)
    return (
      points.value.find((m) => m.key === active.value) || points.value.find((m) => m.alert) || points.value[0]
    )
  const seen = known.value.charCodeAt(at.Y * props.map.Ground.length + at.X)
  const type = seen ? props.map.Ground[at.Y][at.X] : null
  return {
    key: 'point',
    name: !type ? '未知区域' : type === '~' ? '水域' : type === '=' ? '桥梁' : '地面',
    detail: '选定坐标',
    at,
    icon: 'locate',
    owner: -1,
  }
})
const included = computed(() => props.choosing?.some((pt) => selected.value && !dist(pt, selected.value.at)))
const ordered = computed(() =>
  [...points.value].sort(
    (a, b) =>
      Number(!!b.alert) - Number(!!a.alert) ||
      Number(!!b.signal) - Number(!!a.signal) ||
      Number(b.owner === props.v.Me.ID) - Number(a.owner === props.v.Me.ID),
  ),
)
function selectArea(i: number) {
  active.value = ''
  groundTarget.value = undefined
  land.value = (i + names.value.length) % names.value.length
  if (list.value) list.value.scrollTop = 0
}
function selectPlace(item: Place) {
  active.value = item.key
  groundTarget.value = undefined
}
function pick(e: MouseEvent) {
  const rect = canvas.value!.getBoundingClientRect(),
    a = region.value
  const at = point(
    a.X + clamp(Math.floor(((e.clientX - rect.left) / rect.width) * a.Width), 0, a.Width - 1),
    a.Y + clamp(Math.floor(((e.clientY - rect.top) / rect.height) * a.Width), 0, a.Width - 1),
  )
  // Select the nearest marker within a small target. No order is sent.
  const near = points.value.reduce<Place | undefined>(
    (prev, m) => (!prev || dist(m.at, at) < dist(prev.at, at) ? m : prev),
    undefined,
  )
  if (near && dist(near.at, at) <= Math.max(1, Math.round((13 * a.Width) / rect.width))) {
    selectPlace(near)
    nextTick(() => list.value?.querySelector('[aria-pressed=true]')?.scrollIntoView({ block: 'nearest' }))
  } else groundTarget.value = at
}
watchEffect(
  () => {
    if (canvas.value)
      chart(
        canvas.value,
        terrain.value.image,
        region.value,
        props.v,
        points.value,
        selected.value?.at,
        props.preview,
        props.choosing,
      )
  },
  { flush: 'post' },
)
</script>
<template>
  <div class="theater">
    <div class="sectors">
      <button aria-label="上一战区" :disabled="names.length < 2" @click="selectArea(land - 1)">‹</button>
      <select
        aria-label="选择战区"
        :value="land"
        @change="selectArea(+($event.target as HTMLSelectElement).value)"
      >
        <option v-for="(name, i) in names" :key="name" :value="i">{{ name }}</option>
      </select>
      <button aria-label="下一战区" :disabled="names.length < 2" @click="selectArea(land + 1)">›</button>
      <button class="sail" v-if="choosing" @click="emit('back')">返回路线</button>
      <button class="sail" v-else @click="emit('atlas')">外岛航线</button>
    </div>
    <div class="sheet">
      <div class="mapBody" v-if="!tiny">
        <canvas
          ref="canvas"
          role="img"
          @click="pick"
          :aria-label="names[land] + '战区，已探索 ' + terrain.percent + '%'"
        ></canvas>
        <div class="ratio">已探索 {{ terrain.percent }}%</div>
      </div>
      <div class="locations">
        <div v-if="selected" class="current">
          <span
            ><strong>{{ selected.name }}</strong>
            <small>{{ selected.at.X }}, {{ selected.at.Y }}</small></span
          >
          <div v-if="choosing">
            <button :disabled="included || choosing.length >= 3" @click="emit('pick', selected.at)">
              {{ included ? '已选' : choosing.length >= 3 ? '已满' : '加入路线' }}
            </button>
          </div>
          <div v-else>
            <button v-if="selected.signal" @click="emit('signal')">查看标记</button>
            <button
              v-else-if="known.charCodeAt(selected.at.Y * map.Ground.length + selected.at.X)"
              @click="emit('signal', selected.at)"
            >
              标记
            </button>
            <button v-if="!tiny" @click="emit('locate', selected.at)">定位</button>
            <button v-if="selected.alert" class="danger" @click="emit('front')">应战</button>
            <button v-else-if="selected.site" @click="emit('inspect', selected.site)">详情</button>
            <button
              v-else-if="selected.building && !tiny"
              @click="emit('base', selected.building, selected.owner)"
            >
              工事
            </button>
            <button v-else-if="selected.icon === 'landing'" @click="emit('atlas')">航线</button>
            <button v-else-if="selected.key === 'me'" @click="emit('explore')">探索</button>
          </div>
        </div>
        <div ref="list" class="pins">
          <button
            v-for="m in ordered"
            :key="m.key"
            :aria-pressed="m.key === selected?.key"
            @click="selectPlace(m)"
          >
            <Icon :name="m.icon" :size="28" />
            <span
              >{{ m.name
              }}<small :style="{ color: m.alert ? '#ffab8c' : colors[m.owner] }">{{
                m.alert ? '受袭中' : m.detail
              }}</small></span
            >
            <small>{{ m.at.X }}, {{ m.at.Y }}</small>
          </button>
        </div>
      </div>
    </div>
    <p v-if="choosing?.length === 3">已选三处，可返回路线调整站点顺序。金色虚线为预估路线。</p>
    <p v-else-if="choosing">选择坐标或地点后点「加入路线」。返回路线确认后才会派出机甲。</p>
    <p v-else-if="!tiny">
      方框代表基地和前哨，菱形代表已发现的地点或登陆点。旗帜代表协作标记。「定位」只移动镜头。
    </p>
  </div>
</template>
<style scoped>
.sectors,
.current div,
.pins button,
.current > span {
  display: flex;
  align-items: center;
  gap: 6px;
}
.sectors {
  padding: 0 0 7px;
}
.sectors button,
.current button,
select {
  background: #294653;
  border: 1px solid var(--edge);
  border-radius: 3px;
  padding: 0 7px;
}
.sectors button:not(.sail) {
  font-size: 23px;
}
select {
  min-width: 0;
  flex: 1;
  height: 44px;
  font: inherit;
  color: #fff;
  text-align: center;
  cursor: pointer;
}
.sail {
  color: var(--mint);
}
.sheet {
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  gap: 9px;
}
.mapBody {
  position: relative;
  min-width: 0;
  align-self: start;
  aspect-ratio: 1;
  background: #142936;
  border: 2px solid #426374;
  box-shadow: 0 2px 0 #071b28;
}
canvas {
  width: 100%;
  height: auto;
  display: block;
  cursor: crosshair;
  touch-action: manipulation;
}
.ratio {
  position: absolute;
  right: 1px;
  bottom: 1px;
  color: #b1dacf;
  pointer-events: none;
  font-size: 11px;
  line-height: 1.5;
  background: #10212be6;
  padding: 1px 5px;
}
.current {
  width: 100%;
  display: flex;
  flex-wrap: wrap;
  gap: 5px;
  align-items: center;
  justify-content: space-between;
  padding-bottom: 6px;
}
.current strong {
  font-size: 14px;
  color: var(--gold);
}
.current button {
  color: var(--mint);
  font-size: 14px;
  flex: 1;
  white-space: nowrap;
}
.current button.danger {
  color: #ff9a7f;
}
.locations {
  min-width: 0;
  display: flex;
  flex-direction: column;
}
.pins {
  overflow-y: auto;
  scrollbar-width: thin;
  scrollbar-color: #476875 #132630;
}
.pins button {
  width: 100%;
  padding: 2px 6px;
  min-height: 48px;
  border-bottom: 1px solid #314b58;
  text-align: left;
  justify-content: start;
  font-size: 14px;
}
.pins span {
  line-height: 1.4;
  flex: 1;
}
.pins button[aria-pressed='true'] {
  background: #244857;
  box-shadow: inset 3px 0 var(--mint);
}
.pins small {
  font-size: 12px;
}
.pins span small {
  display: block;
}
p {
  padding-top: 18px;
  font-size: 13px;
}
@media (min-width: 432px), (max-height: 545px) and (min-height: 280px) and (min-width: 320px) {
  .sheet:has(.mapBody) {
    --size: min(49%, calc(100dvh - 117px));
    grid-template-columns: var(--size) minmax(0, 1fr);
    grid-template-rows: min(calc(100dvh - 117px), 321px);
  }
  .locations {
    min-height: 0;
  }
  .pins {
    flex: 1;
  }
}
@media (min-width: 741px) and (min-height: 441px) {
  .sheet:has(.mapBody) {
    --size: min(49%, calc(100dvh - var(--top) - var(--dock) - 140px));
    grid-template-rows: min(322px, calc(100dvh - var(--top) - var(--dock) - 140px));
  }
}
@media (max-width: 431px) {
  .pins button {
    padding: 1px 4px;
    font-size: 13px;
  }
  .pins .ico {
    width: 22px !important;
    height: 22px !important;
  }
  .current div {
    flex: 1;
    gap: 2px;
  }
  .current button {
    padding: 0 4px;
  }
  .current > span {
    min-width: 0;
    line-height: 1.35;
  }
  .current small {
    white-space: nowrap;
  }
}
@media (max-width: 431px) and (min-height: 546px) {
  .mapBody {
    width: min(100%, 36dvh);
    justify-self: center;
  }
}
@media (max-height: 279px), (max-width: 319px) {
  .locations {
    display: block;
  }
  .current {
    position: sticky;
    top: 0;
    background: var(--bg);
  }
}
@media (max-width: 319px) {
  .sectors {
    gap: 3px;
  }
  .sectors .sail,
  select {
    padding: 0 3px;
    font-size: 13px;
  }
}
</style>
