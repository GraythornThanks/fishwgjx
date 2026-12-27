<script setup lang="ts">
import { computed, ref } from 'vue'
import {
  type State,
  type Point,
  type March,
  type Round,
  type BattleRecord,
  clock,
  duration,
  sum,
  incomingAttacks,
  colors,
} from './game'
import Encounter from './Encounter.vue'
import { roles, tactics, doctrine } from './units'
const props = defineProps<{ v: State; send: (cmd: Record<string, unknown>) => Promise<boolean> }>()
const emit = defineEmits<{ formation: []; locate: [pt: Point]; replay: [record: BattleRecord] }>()
const me = computed(() => props.v.Me)
const threats = computed(() => incomingAttacks(props.v))
const selected = ref<{ seat: number; start: number }>()
const watching = computed(
  () =>
    threats.value.find((x) => x.seat === selected.value?.seat && x.m.Start === selected.value.start) ??
    threats.value[0],
)
const active = computed(() => {
  const siege = props.v.Frontier.Siege
  const own = me.value.March
  return [
    ...(siege ? [{ m: siege.March, seat: -1, defending: true, fight: siege.Fight }] : []),
    ...(watching.value ? [watching.value] : []),
    ...(own ? [{ m: own, seat: me.value.ID, defending: false, fight: props.v.Fights[me.value.ID] }] : []),
  ]
})
const rest = (seconds: number) => duration(seconds / props.v.Speed)
const target = (m: March) =>
  m.Kind === 'carrier'
    ? '赤蚀母舰引擎'
    : m.Kind === 'siege'
      ? '指挥中心'
      : m.Kind === 'pvp'
        ? '前哨站'
        : props.v.Sites.find((s) => s.ID === m.Target)?.Name || '野外据点'
const units = (s: number[]) =>
  s
    .map((n, i) => (n ? roles[i] + ' × ' + n : ''))
    .filter(Boolean)
    .join(' · ')
const receiving = (r: Round, defending: boolean) => r.Damage[defending ? 0 : 1]
const setting = (m: March, defending: boolean) => (defending ? me.value.DefenseOrder : m.Tactic)
const title = (m: March) =>
  m.Enemy >= 0
    ? props.v.Peers[m.Enemy].Name
    : m.Kind === 'camp' || m.Kind === 'carrier' || m.Infested
      ? '赤蚀军团'
      : '中立守军'
</script>

<template>
  <section class="aid" v-for="a in v.Alerts" :key="a.Attacker + '-' + a.Arrive">
    <button class="row" @click="emit('locate', a.At)">
      <span
        >支援{{ v.Peers[a.Defender].Name
        }}<small>{{ v.Peers[a.Attacker].Name }}进攻 ({{ a.At.X }}, {{ a.At.Y }})</small></span
      >
      <em>查看地图 ›</em>
    </button>
    <template v-if="a.Plan">
      <p>{{ units(a.Plan.Force) }}</p>
      <template v-if="a.Ready">
        <small
          >预计 {{ rest(a.Plan.Arrive - v.War) }} 抵达，须在
          {{ rest(a.Deadline - v.War) }} 内出发。战后按受损程度维修。</small
        >
        <button
          class="primary"
          @click="
            send({
              Kind: 'aid',
              Enemy: a.Attacker,
              Index: a.Defender,
              ID: a.Target,
              ExpectedArrival: a.Arrive,
            })
          "
        >
          派出 {{ sum(a.Plan.Force) }} 台援军 · 1 行动点
        </button>
      </template>
      <Encounter
        v-else-if="v.Fights[a.Attacker]"
        :fight="v.Fights[a.Attacker]!"
        :attacker="a.Attacker"
        :enemy="a.Defender"
      />
      <p v-else>
        援军{{ a.Plan.Arrive > v.War ? '还有 ' + rest(a.Plan.Arrive - v.War) + ' 抵达' : '已抵达' }} ·
        {{ rest(a.Arrive - v.War) }} 后接敌
      </p>
    </template>
    <p v-else>{{ a.Reason }}</p>
  </section>
  <section v-if="threats.length > 1" class="multiFront">
    <div class="line">
      <b class="danger">{{ threats.length }} 路来袭</b><small>各阵地共用驻防战术</small>
    </div>
    <div class="segments" role="group" aria-label="切换受袭阵地">
      <button
        v-for="x in threats"
        :key="x.seat"
        :aria-pressed="watching?.seat === x.seat"
        :class="{ on: watching?.seat === x.seat }"
        @click="selected = { seat: x.seat, start: x.m.Start }"
      >
        <span :style="{ color: colors[x.seat] }">{{ v.Peers[x.seat].Name }}</span>
        <small>{{
          x.fight
            ? '驻军 ' + x.fight.Units.filter((u) => u.Owner === me.ID).length + ' 台'
            : rest(x.m.Arrive - v.War) + ' 接敌'
        }}</small>
      </button>
    </div>
    <div class="segments" aria-label="统一驻防战术" role="group">
      <button
        v-for="(t, i) in tactics"
        :key="t"
        :class="{ on: me.DefenseOrder === i }"
        @click="send({ Kind: 'tactic', Lane: 1, Tactic: i })"
      >
        {{ t }}
      </button>
    </div>
    <small>{{ sum(me.Troops) }} 台在营 · 同时接敌会根据来袭规模分兵</small>
  </section>
  <section v-for="{ m, seat, defending, fight } in active" :key="seat" :class="{ engaged: !!fight }">
    <button class="row" @click="emit('locate', m.TargetAt)">
      <span :class="{ danger: defending }"
        >{{ seat < 0 ? '赤蚀军团来袭' : defending ? v.Peers[seat].Name + '来袭' : '进攻 · ' + title(m) }}
        <small>{{ target(m) }} ({{ m.TargetAt.X }}, {{ m.TargetAt.Y }})</small>
      </span>
      <em
        ><small v-if="fight" class="remaining">{{ rest(m.End - v.War) }}</small
        >查看地图 ›</em
      >
    </button>
    <div class="progress">
      {{
        v.War < m.Arrive
          ? '行军中 · ' + rest(m.Arrive - v.War) + ' 后接敌'
          : '阵地争夺 · 剩余 ' + rest(m.End - v.War)
      }}
      <progress :value="v.War - m.Start" :max="m.End - m.Start"></progress>
    </div>
    <Encounter v-if="fight" :fight="fight" :attacker="seat" :enemy="m.Enemy" />
    <p v-else-if="m.Route?.length">
      {{ defending && seat >= 0 ? '可见路线' : '路线' }} {{ m.Route.length - 1 }} 格 · 破墙
      {{ m.Breaches }} 格 · 已遭拦截 {{ m.Hits?.length || 0 }} 次<br />{{ units(m.Force) }}
    </p>
    <p v-else>尚未进入侦察视野，来袭兵力未知。驻防部队将在接敌时自动出动。</p>
    <small v-if="defending && !fight && seat >= 0"
      >当前在营 {{ sum(me.Troops) }} 台 · 本线最多
      {{
        v.GuardSlots > 8 && m.Route?.length
          ? Math.max(4, v.GuardLimit - (m.Batteries?.length || 0))
          : v.GuardLimit
      }}
      台{{ v.GuardSlots > 8 && !m.Route?.length ? '，炮塔占位待侦察' : '' }}</small
    >
    <template v-if="!defending || threats.length < 2">
      <h3>{{ defending ? '驻防战术' : '出征战术' }}</h3>
      <div class="segments" :aria-label="defending ? '驻防战术' : '出征战术'" role="group">
        <button
          v-for="(t, i) in tactics"
          :key="t"
          :class="{ on: setting(m, defending) === i }"
          @click="send({ Kind: 'tactic', ID: m.Target, Lane: Number(defending), Tactic: i })"
        >
          {{ t }}
        </button>
      </div>
      <small>{{ doctrine[setting(m, defending)] }}离线后按当前战术继续交战。</small>
    </template>
    <small v-else>{{ doctrine[me.DefenseOrder] }}只会失去首个被突破的阵地，其余进攻自动撤回。</small>
    <p v-if="m.Flank"><em>机甲引导侧击</em> · 机甲仅标记部署点，不参加交火</p>
    <p v-if="m.AvoidFire"><em>绕行</em> · 正沿出发时选定的路线行军</p>
    <p v-if="m.Exchange">
      <em>换防</em> · 胜利后交出{{ v.Sites.find((s) => s.ID === m.Exchange)?.Name }}，撤军或失利保留。
    </p>
    <p v-if="m.Pilot"><em>机甲协同参战</em> · 战败或被击毁时自动返航</p>
    <p v-if="m.Support">
      <em>{{ v.Peers[m.Support.Owner].Name }}派出 {{ sum(m.Support.Force) }} 台援军</em> ·
      {{ m.Support.Arrive > v.War ? rest(m.Support.Arrive - v.War) + ' 后抵达' : '已抵达' }}
    </p>
    <button v-if="!defending && v.War < m.Arrive" class="row" @click="send({ Kind: 'recall' })">
      撤回部队 <em>保留战损，不退行动点</em>
    </button>
  </section>

  <template v-if="!active.length">
    <h3>自动驻防</h3>
    <button class="row" @click="emit('formation')">
      <span
        >预备守军 · {{ sum(v.Garrison) }} / {{ v.GuardLimit }} 台<small>{{
          v.Garrison.map((n, i) => (n ? roles[i] + '×' + n : ''))
            .filter(Boolean)
            .join(' · ') || '在营部队不足'
        }}</small></span
      >
      <em>编队 ›</em>
    </button>
    <div class="segments">
      <button
        v-for="(t, i) in tactics"
        :key="t"
        :class="{ on: me.DefenseOrder === i }"
        @click="send({ Kind: 'tactic', Lane: 1, Tactic: i })"
      >
        {{ t }}
      </button>
    </div>
    <small
      >{{ doctrine[me.DefenseOrder] }} 接敌时从在营部队抽调。{{
        v.GuardSlots > 8
          ? '前线每处最多 12 台，领地超过三处后每多一处减 2 台。每座参战炮塔占 1 个名额，最低可调上限为 4 台。'
          : '前线每处最多 8 台，领地超过两处后每多一处减 1 台，最低 4 台。兵营升至 2 级可扩大前线驻军。'
      }}家园目前最多 {{ v.HomeGuardLimit }} 台。</small
    >
  </template>
  <h3>交战记录 <small>最近 8 场</small></h3>
  <p v-if="!me.Battles?.length">首次交战后可在这里回看布防、交火和送修情况。</p>
  <details
    v-for="(r, i) in me.Battles"
    :data-replay="r.ReplayID"
    :key="r.ReplayID || r.Time + '-' + r.Enemy + '-' + r.Kind + '-' + i"
    class="recordCard"
  >
    <summary>
      <span :class="{ danger: !r.Won && !r.Draw }"
        >{{ r.Kind === 'duel' ? '约战' : r.Assisted ? '增援' : r.Defense ? '防守' : '进攻'
        }}{{ r.Draw ? '平局' : r.Won ? '胜利' : '失利' }}</span
      >
      {{
        r.Kind === 'duel'
          ? '野外交火'
          : r.Kind === 'carrier'
            ? '赤蚀母舰'
            : r.Kind === 'siege'
              ? '基地防御'
              : r.Kind === 'pvp'
                ? '前哨站'
                : r.Kind === 'relay'
                  ? '哨塔'
                  : '敌营'
      }}
      · 送修 {{ sum(r.Damaged) }} 台
      <small
        >第 {{ 1 + Math.floor(r.Time / 86400) }} 天 {{ clock(r.Time) }} ·
        {{
          r.Kind === 'carrier' || r.Kind === 'siege'
            ? '赤蚀军团'
            : r.Enemy < 0
              ? '野外守军'
              : v.Peers[r.Enemy].Name
        }}
        · ({{ r.At.X }}, {{ r.At.Y }})</small
      >
    </summary>
    <div class="body">
      <button v-if="r.ReplayID" class="row" @click="emit('replay', r)">
        查看战斗回放 <em>逐轮交火 ›</em>
      </button>
      <p>
        参战 {{ sum(r.Troops) }} 台 · 交火 {{ r.Rounds.length - 1 }} 轮
        <em v-if="r.Loot">· +{{ r.Loot }} 金属</em><br />{{ units(r.Troops) }}
      </p>
      <p v-if="r.Flank">机甲引导侧击 · 侧翼部署</p>
      <p v-if="r.AvoidFire">行军路线 · 绕行</p>
      <p v-if="r.Pilot">机甲协同参战 · {{ r.PilotDown ? '已返航维修' : '原地待命' }}</p>
      <p v-if="sum(r.Damaged)">送修 · {{ units(r.Damaged) }}</p>
      <p v-if="r.Kind !== 'duel'">
        行军 {{ duration(r.Travel) }} · 过桥 {{ r.Bridges }} 格 · 破墙 {{ r.Breaches }} 格<br />
        {{ r.Towers }} 座炮塔拦截 {{ r.Salvos }} 次<span v-if="r.Salvos">
          · 出发 {{ duration(r.FirstShot) }} 后首发</span
        >
      </p>
      <div class="turn" v-for="(round, j) in r.Rounds" :key="j">
        <span>{{ j ? '第 ' + j + ' 轮' : '接敌前' }}</span>
        <b>{{ tactics[round.Tactic[Number(r.Defense)]] }}</b>
        <span
          ><em>造成 {{ round.Damage[Number(r.Defense)] }}</em> · 承受 {{ receiving(round, r.Defense) }}</span
        >
      </div>
      <p v-if="r.Kind === 'duel'">双方确认后交火，九轮内全歼取胜，到时比剩余总耐久，相同为平局。</p>
      <p v-else>攻方须在九轮内清除守军且仍有单位存活。建筑也计入守军。</p>
    </div>
  </details>
</template>
<style scoped>
.multiFront {
  border-bottom: 1px solid var(--edge);
  padding: 4px 0 8px;
}
.multiFront .line {
  display: flex;
  align-items: center;
  justify-content: space-between;
}
.multiFront .segments {
  margin: 6px 0;
}
.multiFront [aria-pressed] {
  flex-direction: column;
  min-width: 0;
  padding: 3px;
  gap: 2px;
}
.multiFront [aria-pressed] span {
  max-width: 100%;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.multiFront small {
  font-size: 12px;
}

.aid {
  border: 1px solid #4a8c84;
  background: #112e35;
  padding: 0 10px 5px;
  margin: 7px 0 14px;
}
.aid .primary {
  margin-top: 8px;
}
.aid p {
  margin: 7px 0;
}

.recordCard {
  background: #112732;
  margin: 7px 0;
  border: 1px solid #385460;
}
summary {
  cursor: pointer;
  padding: 10px;
  font-size: 14px;
  line-height: 1.6;
}
summary span {
  color: var(--mint);
  margin: 0 6px 0 1px;
  font-weight: 600;
}
summary .danger {
  color: #ff9981;
}
summary small {
  display: block;
  margin-left: 17px;
  font-size: 12px;
}
.body {
  border-top: 1px solid #385460;
  padding: 0 11px;
}
.body p {
  font-size: 13px;
}
.turn {
  display: grid;
  grid-template-columns: 50px 46px 1fr;
  font-size: 12px;
  border-bottom: 1px solid #2b4552;
  padding: 7px 0;
  color: #bbd4db;
}
.turn span:last-child {
  text-align: right;
}
h3 small {
  float: right;
  font-weight: normal;
  font-size: 12px;
}
.remaining {
  display: none;
}
@media (max-height: 420px) {
  .engaged h3,
  .engaged .progress {
    display: none;
  }
  .engaged .row {
    padding-block: 2px;
    min-height: 44px;
  }
  .engaged .remaining {
    display: block;
    text-align: right;
  }
  .engaged .segments {
    margin-block: 3px 8px;
  }
}
</style>
