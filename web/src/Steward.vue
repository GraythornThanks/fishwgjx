<script setup lang="ts">
import { computed, ref, watch, nextTick } from 'vue'
import Outlook from './Outlook.vue'
import Icon from './Icon.vue'
import { type State, duration, policies, sum } from './game'

const props = defineProps<{
  plan?: boolean
  outlook?: boolean
  v: State
  send: (cmd: Record<string, unknown>) => Promise<boolean>
}>()
const emit = defineEmits<{ close: [] }>()
const me = computed(() => props.v.Me)
const section = ref(props.outlook ? 2 : props.plan ? 1 : 0)
const tabs = ref<HTMLElement>()
watch(section, () => nextTick(() => tabs.value?.scrollIntoView({ block: 'start' })))
const reserve = ref(me.value.Reserve)
const policy = ref(me.value.Focus)
const goal = ref([...me.value.TrainGoal])
const saving = ref(false)
const refit = ref(me.value.AutoRefit)
const required = computed(() =>
  sum(me.value.Formation.Guard.map((n, i) => Math.max(goal.value[i], Math.min(n, owned.value[i])))),
)
const available = computed(
  () => Number.isInteger(reserve.value) && reserve.value >= 0 && reserve.value <= 24000,
)
const owned = computed(() =>
  me.value.Troops.map(
    (n, i) =>
      n +
      me.value.Guarding[i] +
      me.value.Repairing[i] +
      (me.value.March?.Force[i] || 0) +
      Number(me.value.Jobs[2]?.Index === i),
  ),
)
const planned = computed(() => sum(owned.value.map((n, i) => Math.max(n, goal.value[i]))))
const patrol = computed(() => (me.value.AutoPatrol ? me.value.PatrolLimit : 0))
const rest = (s: number) => duration(s / props.v.Speed)

const active = computed(() =>
  JSON.stringify([me.value.Focus, me.value.Reserve, me.value.TrainGoal, me.value.AutoRefit]),
)
const edited = computed(() => JSON.stringify([policy.value, reserve.value, goal.value, refit.value]))
const baseline = ref(active.value)
const conflict = computed(() => active.value !== baseline.value && edited.value !== active.value)
function reload() {
  policy.value = me.value.Focus
  reserve.value = me.value.Reserve
  goal.value = [...me.value.TrainGoal]
  refit.value = me.value.AutoRefit
  baseline.value = active.value
}
watch(active, (now) => {
  if (edited.value === baseline.value || edited.value === now) reload()
})
const draft = computed(() =>
  available.value
    ? {
        Kind: 'plan',
        Index: policy.value,
        ID: reserve.value,
        Force: goal.value,
        Enable: refit.value,
      }
    : undefined,
)
async function save() {
  if (saving.value || !draft.value || conflict.value) return
  saving.value = true
  try {
    if (await props.send(draft.value)) emit('close')
  } finally {
    saving.value = false
  }
}
</script>

<template>
  <div ref="tabs" class="segments tabs">
    <button
      v-for="(name, i) in ['托管开关', '发展计划', '离线试算']"
      :key="name"
      :class="{ on: section === i }"
      @click="section = i"
    >
      {{ name }}
    </button>
  </div>
  <div v-if="conflict && section !== 0" class="box">
    同席位已在别处修改发展计划。请选择要继续编辑的版本。
    <div class="segments">
      <button @click="reload">载入最新</button><button @click="baseline = active">保留草案</button>
    </div>
  </div>
  <template v-if="section === 0">
    <small>开关立即生效 · 离线继续 · 手动队列优先</small>
    <div class="box" v-if="v.Time < me.AutoAt">
      自动升级、科研与补兵将在 {{ rest(me.AutoAt - v.Time) }} 后开始。
    </div>
    <button
      class="row mode"
      v-for="(name, i) in ['建筑升级', '科技研究', '自动补兵']"
      :key="i"
      :aria-pressed="me.Auto[i]"
      @click="send({ Kind: 'auto', Lane: i, Enable: !me.Auto[i] })"
    >
      <Icon :name="['upgrade', 'research', 'army'][i]" :size="25" />
      <span
        >{{ name }}<small>{{ v.LaneStatus[i] }}</small></span
      >
      <em :class="{ dim: !me.Auto[i] }">{{ me.Auto[i] ? '已开启' : '已关闭' }}</em>
    </button>
    <h3>
      每日自动讨伐 <small>已出征 {{ me.Runs }} 次</small>
    </h3>
    <div class="segments limits">
      <button
        v-for="n in [0, 1, 2, 3]"
        :key="n"
        :class="{ on: n === patrol }"
        :aria-pressed="n === patrol"
        @click="send({ Kind: 'patrol', Index: n })"
      >
        {{ n ? n + ' 次' : '关闭' }}
      </button>
    </div>
    <div v-if="me.AutoPatrol" class="box">
      {{ v.PatrolStatus }}<br />
      探索与讨伐已回收 {{ me.Bonus }} / 144 金属
    </div>
    <p>
      每 5 个世界分钟检查一次。只派兵前往已发现、预计能战胜的中立敌营。每次消耗 1
      行动点，绝不主动攻打其他玩家或占地。
    </p>
    <button class="row" @click="section = 1">
      {{ policies[me.Focus] }}发展 · 保留 {{ me.Reserve }} 金属 <em>调整 ›</em>
    </button>
  </template>
  <template v-else-if="section === 1">
    <h3>发展偏好</h3>
    <div class="segments">
      <button v-for="(name, i) in policies" :key="i" :class="{ on: policy === i }" @click="policy = i">
        {{ name }}
      </button>
    </div>
    <small>{{
      [
        '优先补齐低等级建筑与科技',
        '优先升级指挥中心、采矿站与采掘技术',
        '优先升级指挥中心、兵营、火控和装甲',
      ][policy]
    }}</small>
    <label
      >保留金属
      <input type="number" v-model.number="reserve" min="0" max="24000" step="1" inputmode="numeric"
    /></label>
    <small v-if="!available" class="danger">请输入 0 至 24,000 之间的整数。</small>
    <small v-else>仅限制托管花费。手动队列开工时可使用保留金属。</small>
    <h3>补兵目标 · {{ sum(goal) }} / {{ v.Capacity }}</h3>
    <small>出征、守备、维修和训练中的单位均已计入现有数。</small>
    <div class="row number" v-for="(u, i) in v.Train" :key="i">
      <span
        >{{ u.Name }}<small>现有 {{ owned[i] }} 台</small></span
      >
      <button :disabled="goal[i] === 0" :aria-label="'减少' + u.Name" @click="goal[i]--">−</button
      ><b>{{ goal[i] }}</b>
      <button :disabled="sum(goal) >= v.Capacity" :aria-label="'增加' + u.Name" @click="goal[i]++">+</button>
    </div>
    <button class="row mode" :aria-pressed="refit" @click="refit = !refit">
      <span
        >满编自动改训<small
          >自动补兵开启时，用超出目标的在营单位补齐缺口。按新兵种全价扣费，保留驻军和金属预算。</small
        ></span
      >
      <em :class="{ dim: !refit }">{{ refit ? '已开启' : '已关闭' }}</em>
    </button>
    <p v-if="refit && !me.Auto[2]">保存后仍需开启「自动补兵」才会执行。</p>
    <p class="danger" v-if="refit && required > v.Capacity">
      驻军占用额外兵位。可在兵营调整驻防偏好，或升级兵营。
    </p>
    <p class="danger" v-else-if="!refit && planned > v.Capacity">
      现有兵种会占用额外兵位。要补齐目标还需 {{ planned - v.Capacity }} 个兵位，可开启满编自动改训或升级兵营。
    </p>
    <button class="row" :disabled="!available" @click="section = 2">试算未来收支 <em>不保存 ›</em></button>
  </template>
  <template v-else>
    <Outlook v-if="draft" :v="v" :plan="active === edited ? undefined : draft" />
    <p class="danger" v-else>请先调整保留金属。</p>
    <button class="row" @click="section = 1">
      调整发展计划 <em>{{ policies[policy] }} · 保留 {{ reserve }} ›</em>
    </button>
  </template>
  <button
    v-if="section === 1 || (section === 2 && edited !== active)"
    class="primary"
    :disabled="!available || saving || conflict"
    @click="save"
  >
    保存发展计划
  </button>
</template>
<style scoped>
.tabs button {
  padding: 0 2px;
  font-size: 14px;
}
.mode {
  gap: 10px;
  min-height: 54px;
}
.mode em {
  color: var(--mint);
}
.mode .dim {
  color: var(--dim);
}
h3 small {
  float: right;
  font-size: 13px;
  font-weight: 400;
}
.limits button {
  padding: 0 5px;
}
@media (max-height: 225px) {
  .tabs {
    margin: 0 0 4px;
  }
}
</style>
