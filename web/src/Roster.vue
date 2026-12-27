<script setup lang="ts">
import { computed, ref } from 'vue'
import { type State, duration, sum } from './game'
import { roles, tactics, abilities } from './units'
import Icon from './Icon.vue'

const props = defineProps<{ v: State; send: (cmd: Record<string, unknown>) => Promise<boolean> }>()
const emit = defineEmits<{ back: [] }>()
const me = computed(() => props.v.Me)
const mode = ref(0)
const saving = ref(false)
const guard = ref([...me.value.Formation.Guard])
const field = ref([...me.value.Formation.Field])
const tactic = ref(me.value.Formation.Tactic)
const patrol = ref(me.value.Formation.Patrol)
const team = computed(() => (mode.value === 0 ? guard.value : field.value))
const total = computed(() => sum(team.value))
const cap = computed(() => (mode.value === 0 ? props.v.GuardSlots : 12))
const short = computed(() =>
  sum(field.value.map((n, i) => Math.max(0, n + me.value.Formation.Guard[i] - me.value.Troops[i]))),
)
const from = ref(me.value.Troops.findIndex((n) => n > 0))
const to = ref(from.value === 3 ? 2 : 3)
const price = computed(() => props.v.Train[to.value])
const rest = (seconds: number) => duration(seconds / props.v.Speed)
const refitReason = computed(() => {
  if (me.value.Jobs[2] || me.value.Queues[2]?.length) return '请等待训练队列清空'
  if (!me.value.Troops[from.value]) return '请选择一台在营单位'
  if (from.value === to.value) return '请选择不同的目标兵种'
  return me.value.Metal < price.value.Cost ? '金属不足' : ''
})
const usesGuard = computed(() => me.value.Troops[from.value] <= me.value.Formation.Guard[from.value])
function reset() {
  if (mode.value === 0) guard.value.fill(0)
  else {
    field.value.fill(0)
    tactic.value = 0
    patrol.value = false
  }
}
async function submit() {
  if (saving.value) return
  saving.value = true
  const command =
    mode.value === 2
      ? { Kind: 'refit', Index: from.value, ID: to.value }
      : {
          Kind: 'formation',
          Lane: mode.value === 0 ? 1 : 0,
          Force: [...team.value],
          Tactic: tactic.value,
          Enable: patrol.value && total.value > 0,
        }
  try {
    if (await props.send(command)) emit('back')
  } finally {
    saving.value = false
  }
}
</script>
<template>
  <div class="orders">
    <div class="segments">
      <button
        v-for="(label, i) in ['驻防编队', '常用编队', '单位改训']"
        :key="label"
        :class="{ on: mode === i }"
        @click="mode = i"
      >
        {{ label }}
      </button>
    </div>
    <template v-if="mode !== 2">
      <div class="line">
        <b>{{ mode === 0 ? '优先留守' : '常用出征' }} · {{ total }} / {{ cap }}</b>
        <button @click="reset">清空</button>
      </div>
      <small v-if="mode === 0"
        >当前前线最多 {{ v.GuardLimit }} 台，家园最多 {{ v.HomeGuardLimit }} 台。{{
          v.GuardSlots > 8
            ? '每座参战炮塔占一个前线名额，至少保留 4 个名额。'
            : '兵营升至 2 级可扩大前线驻军。'
        }}托管讨伐和改训会避开指定驻军，手动可带走。</small
      >
      <small v-else>出征时自动套用，缺少的单位会标明。清空后保存可恢复自动编队。</small>
      <div class="row number" v-for="(u, i) in v.Train" :key="i">
        <Icon :name="'unit-' + i" :size="29" />
        <span
          >{{ u.Name
          }}<small
            >在营 {{ me.Troops[i] }} ·
            {{ mode === 0 ? '预备守军 ' + v.Garrison[i] : '留守 ' + me.Formation.Guard[i] }}</small
          ></span
        >
        <button :disabled="!team[i]" :aria-label="'减少' + u.Name" @click="team[i]--">−</button>
        <b>{{ team[i] }}</b>
        <button :disabled="total >= cap" :aria-label="'增加' + u.Name" @click="team[i]++">+</button>
      </div>
      <template v-if="mode === 1">
        <h3>首选战术</h3>
        <div class="segments">
          <button
            v-for="(label, i) in tactics"
            :key="label"
            :class="{ on: tactic === i }"
            @click="tactic = i"
          >
            {{ label }}
          </button>
        </div>
        <button class="row" :disabled="!total" :aria-pressed="!!total && patrol" @click="patrol = !patrol">
          <span
            >自动讨伐采用此编队<small
              >仅在托管讨伐开启后生效。优先尝试所选战术，凑不齐阵容时等待。</small
            ></span
          >
          <em>{{ total && patrol ? '已启用' : '未启用' }}</em>
        </button>
        <small v-if="patrol && total && short" class="danger"
          >留足驻军后还缺 {{ short }} 台，请调整补兵目标或等待部队归队。</small
        >
      </template>
      <small v-else-if="total > v.GuardLimit" class="danger"
        >当前领地分散，接敌时按兵种轮流选出前 {{ v.GuardLimit }} 台。</small
      >
      <button class="primary" :disabled="saving" @click="submit">
        {{ mode === 0 ? '保存驻防偏好' : '保存常用编队' }}
      </button>
    </template>
    <template v-else>
      <div class="box">
        兵位 {{ v.Population }} / {{ v.Capacity }} · 改训不占新兵位<br /><small
          >从在营部队中选 1 台，按新兵种全价训练。</small
        >
      </div>
      <template v-for="side in [0, 1]" :key="side">
        <h3>{{ side === 0 ? '原单位 · 在营' : '目标兵种 · 金属' }}</h3>
        <div class="picks">
          <button
            v-for="(u, i) in v.Train"
            :key="i"
            :aria-label="(side === 0 ? '选择原单位' : '改训为') + u.Name"
            :aria-pressed="(side === 0 ? from : to) === i"
            :disabled="side === 0 ? !me.Troops[i] : i === from"
            @click="side === 0 ? (from = i) : (to = i)"
          >
            <Icon :name="'unit-' + i" :size="30" />
            <small>{{ ['侦察', '突击', '坦克', '火炮', '无人机'][i] }}</small>
            <b>{{ side === 0 ? me.Troops[i] : u.Cost }}</b>
          </button>
        </div>
      </template>
      <p>
        <b>{{ roles[from] || '未选择' }} → {{ price.Name }}</b> · {{ rest(price.Duration) }}<br /><small>{{
          abilities[to]
        }}</small>
      </p>
      <small v-if="refitReason" class="danger">{{ refitReason }}</small>
      <small class="danger" v-else-if="usesGuard">这次改训会动用你指定的驻军。</small>
      <button class="primary" :disabled="saving || !!refitReason" @click="submit">
        确认改训 · {{ price.Cost }} 金属
      </button>
    </template>
    <button class="row" @click="emit('back')">返回训练队列 <em>›</em></button>
  </div>
</template>
<style scoped>
.orders .segments button {
  padding-inline: 1px;
}
.line {
  display: flex;
  align-items: center;
  justify-content: space-between;
}
.line button {
  color: var(--mint);
  padding: 6px 12px;
}
.number {
  padding: 3px 0;
}
.number small {
  font-size: 12px;
}
.picks {
  display: grid;
  grid-template-columns: repeat(5, 1fr);
  gap: 4px;
}
.picks button {
  display: flex;
  align-items: center;
  flex-direction: column;
  gap: 3px;
  background: #223e4c;
  border: 1px solid #446270;
  padding: 5px 0;
}
.picks button[aria-pressed='true'] {
  background: #275556;
  border-color: var(--mint);
  color: var(--mint);
}
.picks small {
  font-size: 12px;
  color: inherit;
}
.picks b {
  font-size: 13px;
}
</style>
