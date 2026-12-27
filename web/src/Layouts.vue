<script setup lang="ts">
import { computed, ref, shallowRef, nextTick, watch } from 'vue'
import { type Point, type State, type MapData, dist, direction } from './game'
import { usePreview, type LayoutQuote, type LayoutPiece } from './preview'
import LayoutMap from './LayoutMap.vue'
import Icon from './Icon.vue'
const props = defineProps<{
  v: State
  map: MapData
  initial: number
  send: (cmd: Record<string, unknown>) => Promise<boolean>
}>()
const emit = defineEmits<{ locate: [target: Point]; interact: [] }>()
const me = computed(() => props.v.Me)
const outposts = computed(() => me.value.Buildings.filter((b) => b.Kind === 'outpost'))
const selected = ref(props.initial || outposts.value[0]?.ID || 0)
const base = computed(() => outposts.value.find((b) => b.ID === selected.value))
const local = computed(() => me.value.Buildings.filter((b) => b.Zone === selected.value))
const plans = computed(() => [me.value.Blueprint, ...me.value.Layouts])
const labels = ['失地', '蓝图 A', '蓝图 B']
const first = plans.value.findIndex((b) => b?.length)
const saving = ref(first < 0)
const slot = ref(first < 0 ? 1 : first)
const version = computed(() => me.value.LayoutRev[slot.value])
const replacing = ref(false)
const turns = ref(0),
  mirror = ref(false)
const busy = ref(false)
const omit = ref<boolean[]>([])
const lastQuote = ref(0)
const parts = shallowRef<LayoutPiece[]>([])
const stage = ref<HTMLElement>()
let focusPending = false
function focusPreview() {
  emit('interact')
  focusPending = !saving.value && innerHeight <= 420
}
function reset() {
  omit.value = Array(plans.value[slot.value]?.length || 0).fill(false)
}
watch(
  [selected, slot, version, saving],
  () => {
    replacing.value = false
    parts.value = []
    if (saving.value && !slot.value) slot.value = 1
    turns.value = 0
    mirror.value = false
    reset()
  },
  { immediate: true },
)
watch([turns, mirror], reset)
const order = computed(() => {
  if (saving.value || !base.value || !plans.value[slot.value]?.length) return
  return {
    Kind: 'rebuild',
    Seat: me.value.ID + 1,
    ID: selected.value,
    Index: slot.value,
    LayoutRev: version.value,
    Dir: turns.value,
    Enable: mirror.value,
    Omit: omit.value.map(Number).join(''),
  }
})
const context = computed(() => {
  const b = base.value
  if (!b || saving.value) return ''
  const near = (at?: Point | null) => (at && dist(b, at) <= 8 ? at : null)
  return JSON.stringify([
    me.value.Seq,
    me.value.Metal >= lastQuote.value,
    near(me.value.Mech),
    local.value,
    ...props.v.Peers.map((o) => [near(o.Mech), o.Incoming?.Target, o.Buildings?.filter(near)]),
  ])
})
const { result, failed, refresh } = usePreview<LayoutQuote>(order, context)
watch(result, (v) => {
  if (v) {
    lastQuote.value = v.Cost
    parts.value = v.Layout || []
    if (focusPending) {
      focusPending = false
      nextTick(() => stage.value?.scrollIntoView({ block: 'start' }))
    }
  }
})
const conflicts = computed(() => parts.value.filter((b) => b.State === 'blocked').length)
const existing = computed(() => parts.value.filter((b) => b.State === 'same').length)
const skipped = computed(() => omit.value.filter(Boolean).length)
function skipConflicts() {
  omit.value = parts.value.map((b) => b.State === 'blocked' || b.State === 'omit')
}
function toggle(i: number) {
  const b = parts.value[i]
  if (result.value && b && b.State !== 'same' && !busy.value) omit.value[i] = !omit.value[i]
}
async function apply() {
  const quote = result.value
  if (!quote?.OK || !order.value || busy.value) return
  busy.value = true
  try {
    if (!(await props.send({ ...order.value, Confirm: true, ExpectedCost: quote.Cost }))) refresh()
  } finally {
    busy.value = false
  }
}
async function save() {
  if (!base.value || !slot.value || busy.value || !local.value.length) return
  if (version.value && !replacing.value) {
    replacing.value = true
    return
  }
  busy.value = true
  try {
    if (
      await props.send({
        Kind: 'layout',
        ID: selected.value,
        Index: slot.value,
        LayoutRev: version.value,
        Confirm: replacing.value,
      })
    ) {
      replacing.value = false
      saving.value = false
    }
  } finally {
    busy.value = false
  }
}
</script>
<template>
  <section class="plans">
    <div class="picker">
      <label for="outpost-picker">前哨站</label>
      <select id="outpost-picker" aria-label="选择前哨站" v-model="selected" @change="focusPreview">
        <option v-for="b in outposts" :key="b.ID" :value="b.ID">
          ({{ b.X }}, {{ b.Y }}) · {{ me.Buildings.filter((f) => f.Zone === b.ID).length }} 处工事
        </option>
      </select>
      <button v-if="base" @click="emit('locate', base)">定位</button>
    </div>
    <p v-if="!base">前哨站已失守或已拆除，请重新选择。</p>
    <template v-else>
      <div class="segments">
        <button :class="{ on: !saving }" @click="saving = false">套用蓝图</button>
        <button :class="{ on: saving }" @click="saving = true">保存布局</button>
      </div>
      <div class="segments slots">
        <template v-for="(name, i) in labels" :key="name">
          <button
            v-if="!saving || i !== 0"
            :aria-label="name"
            :class="{ on: slot === i }"
            :disabled="!saving && !plans[i]?.length"
            @click="slot = i"
          >
            {{ name }}<small>{{ plans[i]?.length ? plans[i]!.length + ' 处' : '空' }}</small>
          </button>
        </template>
      </div>
      <template v-if="saving">
        <LayoutMap :base="base" :v="v" :map="map" :pieces="[]" />
        <p v-if="!local.length">这里尚无工事。建好围墙、门、炮塔、雷达或维修站后，即可保存相对位置和朝向。</p>
        <p v-else>保存本站的 {{ local.length }} 处工事。前哨站本身不复制，失地蓝图单独保留。</p>
        <p v-if="replacing" class="danger">
          将覆盖{{ labels[slot] }} 中的 {{ plans[slot]?.length }} 处工事。
        </p>
        <button class="primary" :disabled="busy || !local.length" @click="save">
          {{ replacing ? '确认覆盖' : '保存到' }}{{ labels[slot] }}
        </button>
        <button v-if="replacing" class="row" @click="replacing = false">取消覆盖</button>
      </template>
      <template v-else-if="order">
        <div ref="stage" class="stage">
          <div class="segments modify">
            <button @click="turns = (turns + 1) % 4" aria-label="顺时针旋转蓝图">
              旋转 · {{ turns * 90 }}°
            </button>
            <button :aria-pressed="mirror" :class="{ on: mirror }" @click="mirror = !mirror">左右镜像</button>
          </div>
          <LayoutMap :base="base" :v="v" :map="map" :pieces="parts" @toggle="toggle" />
          <div class="summary" aria-live="polite">
            <span v-if="failed">预检中断 <button @click="refresh">重试</button></span>
            <span v-else-if="!result">正在检查布局…</span>
            <template v-else>
              <div class="counts">
                <span>新建 {{ result.Count - conflicts }}</span
                ><span>已有 {{ existing }}</span>
                <span :class="{ danger: conflicts }">冲突 {{ conflicts }}</span
                ><span>跳过 {{ skipped }}</span>
              </div>
              <small class="danger" v-if="result.Reason">{{ result.Reason }}</small>
              <small v-else>点选绿色工事可跳过，再点恢复。</small>
            </template>
          </div>
          <div class="segments" v-if="conflicts || skipped">
            <button v-if="conflicts" :disabled="!result" @click="skipConflicts">跳过冲突</button>
            <button v-if="skipped" @click="reset">恢复全部</button>
          </div>
          <button class="primary" :disabled="!result?.OK || busy" @click="apply">
            {{
              result?.OK
                ? '确认复建 ' + result.Count + ' 处 · ' + result.Cost + ' 金属'
                : conflicts
                  ? '请先处理冲突'
                  : '确认复建'
            }}
          </button>
        </div>
        <small>已有同类同向工事会保留。旋转或镜像后会重置跳过项。</small>
        <details v-if="parts.length">
          <summary>逐项选择 · {{ parts.length }} 处</summary>
          <button
            v-for="(b, i) in parts"
            :key="i"
            class="row"
            :disabled="!result || b.State === 'same'"
            @click="toggle(i)"
          >
            <Icon :name="b.Kind" />
            <span
              >{{ map.Catalog[b.Kind].Name }} · {{ b.X }}, {{ b.Y
              }}<small>{{ b.Reason || '朝' + direction[b.Dir] }}</small></span
            >
            <em :class="{ danger: b.State === 'blocked' }">{{
              { same: '已有', build: '新建', blocked: '冲突', omit: '已跳过' }[b.State]
            }}</em>
          </button>
        </details>
      </template>
      <p v-else>暂无可用蓝图。可以先保存现有布局，失守后还会自动保留最近一份失地蓝图。</p>
    </template>
  </section>
</template>
<style scoped>
.picker label {
  margin: 0;
}
.picker {
  display: flex;
  align-items: center;
  margin: 0 0 8px;
  gap: 8px;
}
.picker button {
  border: 1px solid #446575;
  background: #294653;
  padding-inline: 9px;
}
select {
  min-width: 0;
  flex: 1;
  padding: 7px 3px;
  font-size: 14px;
  color: inherit;
  min-height: 41px;
  background: #102831;
  border: 1px solid #446575;
}
.slots button {
  padding-inline: 1px;
  font-size: 14px;
}
.slots small {
  display: block;
  font-size: 12px;
}
.plans p {
  font-size: 14px;
}
.summary {
  font-size: 14px;
  line-height: 1.55;
  margin: 5px 0;
  min-height: 44px;
}
.counts {
  display: grid;
  grid-template-columns: repeat(4, minmax(0, 1fr));
  gap: 2px 6px;
}
.summary span:not(.danger) {
  color: var(--mint);
}
.summary button {
  color: var(--mint);
  padding: 8px;
}
details summary {
  cursor: pointer;
  line-height: 44px;
  font-size: 14px;
}
@media (max-height: 420px) {
  .plans .segments {
    margin: 4px 0;
  }
  .stage {
    display: grid;
    grid-template-columns: min(50%, calc(100dvh - 164px)) 1fr;
    align-items: center;
    gap: 2px 7px;
    scroll-margin-top: 1px;
  }
  .stage .modify {
    grid-row: 1;
    grid-column: 1/-1;
  }
  .counts {
    grid-template-columns: 1fr 1fr;
  }
  .stage .summary {
    font-size: 13px;
    margin: 0;
  }
  .stage .summary small {
    font-size: 12px;
  }
  .stage :deep(svg) {
    grid-column: 1;
    grid-row: 2/4;
    width: 100%;
    margin: 0;
  }
  .stage .segments:not(.modify) {
    grid-column: 2;
    flex-wrap: wrap;
  }
  .stage .segments:not(.modify) button {
    padding: 4px;
  }
  .stage .primary {
    padding-inline: 4px;
    grid-column: 1/-1;
    margin: 1px 0 5px;
  }
  .stage .primary:disabled {
    display: none;
  }
  .slots small {
    display: inline;
    margin-left: 6px;
  }
}
</style>
