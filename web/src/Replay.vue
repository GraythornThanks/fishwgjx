<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, onMounted, ref, shallowRef } from 'vue'
import type { BattleRecord, Combat, Fighter, State } from './game'
import { colors } from './game'
import { request } from './connection'
import { roles, tactics } from './units'
import Encounter from './Encounter.vue'

interface Replay {
  ID: number
  Attacker: number
  Defender: number
  Units: Omit<Fighter, 'X' | 'HP'>[]
  Frames: { Lines: [number, number][]; Shots: Combat['Shots'] }[]
}
const props = defineProps<{ v: State; record: BattleRecord }>()
const emit = defineEmits<{ back: [] }>()
const film = shallowRef<Replay>()
const error = ref('')
const step = ref(0)
const focusHit = ref<number>()
const scene = ref<HTMLElement>()
const selectedHit = computed(() =>
  focusHit.value === undefined ? undefined : current.value?.Shots?.[focusHit.value],
)
function highlight(index: number) {
  pause()
  focusHit.value = focusHit.value === index ? undefined : index
  nextTick(() => scene.value?.scrollIntoView({ block: 'start' }))
}
const playing = ref(false)
const last = computed(() => props.record.Rounds.length - 1)
const round = computed(() => props.record.Rounds[step.value])
const current = computed<Combat | undefined>(() => {
  const f = film.value,
    frame = f?.Frames[step.value]
  if (!f || !frame) return
  return {
    Summary: props.record.Rounds.slice(0, step.value + 1),
    Round: step.value,
    Orders: round.value.Tactic,
    Shots: frame.Shots,
    Units: f.Units.map((u, i) => ({ ...u, X: frame.Lines[i][0], HP: frame.Lines[i][1] })),
  }
})
const label = (id: number) =>
  id >= 0 ? props.v.Peers[id].Name : props.record.Kind === 'relay' ? '中立守军' : '赤蚀军团'
const color = (id: number) => colors[id] || '#ffac81'
const unitColor = (i: number) => {
  const u = film.value!.Units[i]
  return color(u.Owner < 0 ? (u.Side ? film.value!.Defender : film.value!.Attacker) : u.Owner)
}
const roleName = (role: number) =>
  role === 8 ? '母舰引擎' : role === 6 && props.record.Kind === 'siege' ? '指挥中心' : roles[role]
const title = (i: number) => {
  const u = film.value!.Units[i]
  const number =
    film.value!.Units.slice(0, i).filter((x) => x.Role === u.Role && x.Side === u.Side).length + 1
  return (u.Side ? '守' : '攻') + ' · ' + roleName(u.Role) + ' ' + number
}
const losses = computed(() => {
  const groups = new Map<string, { name: string; count: number; owner: number }>()
  current.value?.Units.forEach((u, i) => {
    if (u.HP || (step.value && !film.value!.Frames[step.value - 1].Lines[i][1])) return
    const owner = u.Owner < 0 ? (u.Side ? film.value!.Defender : film.value!.Attacker) : u.Owner
    const key = u.Side + '-' + owner + '-' + u.Role
    const g = groups.get(key) ?? { name: label(owner) + ' · ' + roleName(u.Role), owner, count: 0 }
    g.count++
    groups.set(key, g)
  })
  return Array.from(groups.values())
})
let pending: AbortController | undefined
let timer = 0
function pause() {
  clearTimeout(timer)
  playing.value = false
}
function move(index: number) {
  pause()
  focusHit.value = undefined
  step.value = Math.min(last.value, Math.max(0, index))
}
function play() {
  if (playing.value) return pause()
  if (!film.value || document.hidden || !last.value) return
  if (step.value === last.value) step.value = 0
  focusHit.value = undefined
  playing.value = true
  function advance() {
    if (document.hidden || !playing.value) return pause()
    step.value++
    if (step.value === last.value) pause()
    else timer = window.setTimeout(advance, 1200)
  }
  timer = window.setTimeout(advance, 1200)
}
async function fetchReplay() {
  error.value = ''
  pending?.abort()
  const controller = new AbortController()
  pending = controller
  try {
    const f = await request<Replay>(
      'replay?id=' + props.record.ReplayID + '&seat=' + (props.v.Me.ID + 1),
      undefined,
      controller.signal,
    )
    if (controller.signal.aborted) return
    if (f.ID !== props.record.ReplayID || f.Frames.length !== props.record.Rounds.length)
      throw Error('回放与战报不匹配')
    film.value = f
    await nextTick()
    if (!controller.signal.aborted && !matchMedia('(prefers-reduced-motion: reduce)').matches) play()
  } catch (e) {
    if (!controller.signal.aborted)
      error.value =
        e instanceof Error && e.message.includes('回放')
          ? e.message
          : '回放未能加载，请重新获取或返回最近的战报。'
  }
}
onMounted(() => {
  document.addEventListener('visibilitychange', pause)
  void fetchReplay()
})
onBeforeUnmount(() => {
  document.removeEventListener('visibilitychange', pause)
  pending?.abort()
  pause()
})
</script>
<template>
  <div v-if="error" role="alert" class="box">
    <p>{{ error }}</p>
    <button class="row" @click="fetchReplay">重新加载回放 <em>›</em></button>
  </div>
  <div v-else-if="!film || !current" role="status">正在读取战斗记录…</div>
  <section v-else ref="scene" class="replayScene" aria-label="战斗回放" :data-round="step">
    <div class="versus">
      <b :style="{ color: color(film.Attacker) }">{{ label(film.Attacker) }}</b>
      <span>{{ record.At.X }}, {{ record.At.Y }}</span>
      <b :style="{ color: color(film.Defender) }">{{ label(film.Defender) }}</b>
    </div>
    <Encounter
      :fight="current"
      :attacker="film.Attacker"
      :enemy="film.Defender"
      :paused="!playing"
      :focused="selectedHit"
    />
    <div role="group" aria-label="回放操作" class="controls">
      <button :disabled="!step" @click="move(step - 1)" aria-label="上一轮">‹</button>
      <button class="play" @click="play" :disabled="!last">
        {{ playing ? '暂停' : step === last ? '重播' : '播放' }}
      </button>
      <input
        type="range"
        min="0"
        :max="last"
        :value="step"
        aria-label="回放进度"
        :aria-valuetext="step ? '第 ' + step + ' 轮' : '接敌'"
        @input="move(Number(($event.target as HTMLInputElement).value))"
      />
      <small>{{ step }}/{{ last }}</small>
      <button @click="move(step + 1)" :disabled="step === last" aria-label="下一轮">›</button>
    </div>
    <button v-if="selectedHit" class="singleHit" @click="focusHit = undefined" aria-label="显示本轮全部射线">
      <span>{{ title(selectedHit.From) }} → {{ title(selectedHit.To) }} · −{{ selectedHit.Damage }}</span>
      <em>清除</em>
    </button>
    <div class="orders">
      <span
        >攻 · {{ tactics[round.Tactic[0]] }} <em>伤害 {{ round.Damage[0] }}</em></span
      >
      <span
        >守 · {{ tactics[round.Tactic[1]] }} <em>伤害 {{ round.Damage[1] }}</em></span
      >
    </div>
    <p v-if="!step">
      {{
        record.Salvos
          ? record.Towers + ' 座炮塔沿途拦截 ' + record.Salvos + ' 次'
          : '部队接敌，进入战斗队形。'
      }}
    </p>
    <div v-if="losses.length" class="losses">
      <small>本轮退出战斗</small>
      <span v-for="g of losses" :key="g.owner + '-' + g.name" :style="{ color: color(g.owner) }"
        >{{ g.name }} × {{ g.count }}</span
      >
    </div>
    <p v-if="step === last" class="verdict">
      {{ record.Draw ? '平局' : record.Won ? '我方胜利' : '我方失利' }} ·
      {{ round.Alive[0] && round.Alive[1] ? '守方坚持到时限' : '交火结束' }}
    </p>
    <details v-if="current.Shots?.length">
      <summary>命中明细 · {{ current.Shots.length }} 次 <small>点选查看射线</small></summary>
      <button
        class="strike"
        v-for="(shot, i) in current.Shots"
        :key="i"
        :aria-pressed="i === focusHit"
        @click="highlight(i)"
      >
        <span :style="{ color: unitColor(shot.From) }">{{ title(shot.From) }}</span>
        <span>→</span>
        <span :style="{ color: unitColor(shot.To) }">{{ title(shot.To) }}</span>
        <b>−{{ shot.Damage }}</b>
      </button>
    </details>
    <button class="row" @click="emit('back')">返回前线指挥 <em>›</em></button>
  </section>
</template>
<style scoped>
.replayScene {
  font-size: 13px;
}
.versus,
.controls,
.orders {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 4px;
}
.versus {
  padding: 4px 8px;
  font-size: 14px;
}
.versus span {
  color: var(--dim);
  font-variant-numeric: tabular-nums;
}
.controls {
  background: var(--deep);
  border-radius: 3px;
}
.controls button {
  padding: 0 4px;
  font-size: 23px;
}
.controls .play {
  font-size: 14px;
  color: var(--gold);
}
.controls small {
  font-variant-numeric: tabular-nums;
  min-width: 22px;
}
.controls input {
  min-width: 32px;
  width: 64px;
  padding: 0;
  margin: 0;
  height: 44px;
  accent-color: var(--mint);
  cursor: pointer;
}
.orders {
  margin-top: 8px;
}
.orders span {
  background: #23424f;
  padding: 7px;
  flex: 1;
  text-align: center;
}
.orders em {
  display: block;
}
summary {
  min-height: 44px;
  cursor: pointer;
  padding: 12px 2px;
  color: var(--mint);
}
.singleHit {
  font-size: 12px;
  padding: 3px 5px;
  justify-content: space-between;
  width: 100%;
  background: var(--deep);
}
.losses {
  margin: 12px 0;
  display: grid;
  grid-template-columns: 1fr 1fr;
  gap: 4px;
  font-size: 12px;
}
.losses small {
  grid-column: 1/-1;
}
.strike[aria-pressed='true'] {
  background: #254455;
}
.strike {
  width: 100%;
  text-align: left;
  gap: 3px;
  display: grid;
  grid-template-columns: 1fr 16px 1fr 28px;
  align-items: center;
  padding: 7px 0;
  border-top: 1px solid var(--edge);
  font-size: 12px;
}
.strike b {
  text-align: right;
  color: var(--gold);
}
.verdict {
  color: var(--gold);
}
@media (max-height: 350px) {
  .versus {
    display: none;
  }
  .orders span {
    padding: 4px 2px;
    font-size: 12px;
  }
  .orders em {
    display: inline;
  }
  .replayScene :deep(.readout) {
    font-size: 12px;
    padding: 2px 4px;
  }
  .replayScene :deep(.encounter) {
    margin: 0 0 4px;
  }
  .replayScene :deep(svg) {
    max-height: clamp(50px, 100dvh - 127px, 128px);
  }
}
</style>
