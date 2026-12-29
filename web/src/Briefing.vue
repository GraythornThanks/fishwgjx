<script setup lang="ts">
import { computed, ref, watch, nextTick } from 'vue'
import { duration, emptyMine, type MapData, type State } from './game'
import type { Suggestion } from './agenda'
import { usePreview } from './preview'
import Icon from './Icon.vue'
const props = defineProps<{
  v: State
  map: MapData
  compact: boolean
  suggestions: Suggestion[]
  send: (cmd: Record<string, unknown>) => Promise<boolean>
}>()
const emit = defineEmits<{ visit: [s: Suggestion]; page: [id: string] }>()
const me = computed(() => props.v.Me)
const pending = ref(false)
const approval = ref<HTMLElement[]>()
const busy = ref(false)
const at = computed(() => emptyMine(props.v))
const mineOrder = computed(() =>
  pending.value && at.value
    ? { Kind: 'build', Item: 'mine', Seat: me.value.ID + 1, At: at.value }
    : undefined,
)
const mine = usePreview(
  mineOrder,
  computed(() => JSON.stringify([me.value.Seq, me.value.Mech, me.value.Buildings])),
)
const free = computed(
  () => mine.result.value?.OK && !mine.result.value.Cost && props.map.Catalog.mine.Price === 0,
)
watch(at, (current) => {
  if (!current) pending.value = false
})
function visit(s: Suggestion) {
  if (s.go === 'mine' && props.compact) {
    pending.value = true
    nextTick(() => approval.value?.[0]?.scrollIntoView({ block: 'nearest' }))
    return
  }
  emit('visit', s)
}
async function build() {
  if (!mineOrder.value || !free.value || busy.value) return
  busy.value = true
  try {
    if (await props.send(mineOrder.value)) pending.value = false
    else mine.refresh()
  } finally {
    busy.value = false
  }
}
const rest = computed(() => duration((86400 - (props.v.Time % 86400)) / props.v.Speed))
</script>
<template>
  <div class="daily">
    <div class="briefLine">
      <span
        >第 {{ 1 + Math.floor(v.Time / 86400) }} 天 <small>· {{ rest }} 后换日</small></span
      ><b>Lv.{{ v.Level }}</b>
    </div>
    <div class="indicators">
      <span><Icon name="metal" :size="16" />{{ me.Metal === 24000 ? '仓满' : '+' + v.Rate + '/时' }}</span>
      <span><Icon name="energy" :size="16" />{{ me.AP }} / 6</span>
      <span><Icon name="relay" :size="16" />{{ me.Daily }} / 24</span>
    </div>
    <div class="actions">
      <div v-for="s in suggestions" :key="s.key">
        <div ref="approval" class="confirmMine" v-if="s.go === 'mine' && pending && at">
          <b>采矿站 · {{ at.X }}, {{ at.Y }}</b
          ><small>每小时新增 8 金属</small>
          <p v-if="mine.result.value?.Reason" class="danger">{{ mine.result.value.Reason }}</p>
          <div>
            <button :disabled="busy" @click="pending = false">取消</button>
            <button v-if="mine.failed.value" @click="mine.refresh">重新检查</button>
            <button v-else class="accept" :disabled="busy || !free" @click="build">
              {{ free ? '确认免费建造' : '检查位置' }}
            </button>
          </div>
        </div>
        <button v-else class="row suggestion" :class="{ danger: s.urgent }" @click="visit(s)">
          <Icon :name="s.icon" :size="31" /><span
            >{{ s.title }}<small>{{ s.detail }}</small></span
          ><em>›</em>
        </button>
      </div>
    </div>
    <button class="row" @click="emit('page', 'outlook')">
      <Icon name="metal" :size="24" />托管试算 <em>最长 7 世界日 ›</em>
    </button>
    <button class="row" @click="emit('page', 'progress')">
      <Icon name="sun" :size="24" />世界进度
      <em>{{ v.Gap ? '还差 ' + v.Gap + ' 点' : 'Lv.' + v.Level }} ›</em>
    </button>
    <div class="links">
      <button @click="emit('page', 'auto')">托管设置</button>
      <button @click="emit('page', 'roster')">四方势力</button>
      <button @click="emit('page', 'logs')">全部战报</button>
    </div>
  </div>
</template>
<style scoped>
.daily {
  font-variant-numeric: tabular-nums;
}
.daily .briefLine,
.indicators,
.indicators span,
.links,
.confirmMine > div {
  display: flex;
  align-items: center;
  gap: 6px;
  justify-content: space-between;
}
.daily .briefLine {
  height: auto;
  min-height: 0;
  padding: 5px 3px;
  background: none;
  border: none;
  box-shadow: none;
  font-size: 14px;
}
.briefLine small {
  font-size: 12px;
}
.briefLine b {
  color: var(--mint);
}
.indicators {
  background: #102531;
  color: #d8efe9;
  font-size: 13px;
  padding: 7px 10px;
  margin-bottom: 3px;
}
.suggestion {
  gap: 9px;
  min-height: 61px;
}
.suggestion small {
  font-size: 12px;
  margin-top: 2px;
}
.suggestion em {
  font-size: 19px;
}
.suggestion.danger {
  background: #5e332f4d;
}
.links {
  margin: 12px 0;
}
.links button,
.confirmMine button {
  background: #294653;
  min-height: 44px;
  border-radius: 3px;
  font-size: 13px;
  flex: 1;
}
.confirmMine .accept {
  background: var(--gold);
  color: #28241a;
  font-weight: 700;
  flex: 2;
}
.confirmMine {
  padding: 8px;
  background: #213f48;
  line-height: 1.5;
}
.confirmMine small {
  margin-left: 5px;
}
.confirmMine > div {
  margin-top: 6px;
}
</style>
