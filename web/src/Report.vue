<script setup lang="ts">
import { computed } from 'vue'
import { clock, duration, specialties, type Bulletin } from './game'
import Icon from './Icon.vue'

const props = defineProps<{ report: Bulletin; pending: number }>()
const d = computed(() => props.report.Changes)
const net = computed(() => props.report.After - props.report.Before)
const income = computed(() => d.value.Mined + d.value.Loot + d.value.Refunded)
const costs = computed(() => [...d.value.Spent, d.value.Built, d.value.Donated])
const timestamp = (time: number) => '第 ' + (1 + Math.floor(time / 86400)) + ' 天 ' + clock(time)
const elapsed = (s: number) =>
  s >= 86400 ? Math.floor(s / 86400) + '天' + (s % 86400 >= 3600 ? duration(s % 86400) : '') : duration(s)
const number = (n: number) => n.toLocaleString('en-US')
</script>

<template>
  <section class="summary">
    <div class="interval">{{ timestamp(report.From) }} → {{ timestamp(report.Until) }}</div>
    <div class="balance">
      <Icon name="metal" :size="32" />
      <span
        >离开 {{ elapsed(report.Until - report.From)
        }}<small>{{ number(report.Before) }} → {{ number(report.After) }}</small></span
      >
      <b :class="{ expense: net < 0 }">{{ net > 0 ? '+' : '' }}{{ number(net) }}</b>
    </div>
    <div class="accounts">
      <div>
        <span>入库金属</span><strong>+{{ number(income) }}</strong>
      </div>
      <div>
        <span>支出金属</span><strong>{{ income - net ? '−' : '' }}{{ number(income - net) }}</strong>
      </div>
    </div>
    <dl>
      <div>
        <dt>自动采矿与领地</dt>
        <dd>+{{ number(d.Mined) }}</dd>
      </div>
      <div v-if="d.Loot">
        <dt>探索与讨伐</dt>
        <dd>+{{ number(d.Loot) }}</dd>
      </div>
      <div v-if="d.Refunded">
        <dt>已入库退款</dt>
        <dd>+{{ number(d.Refunded) }}</dd>
      </div>
      <template v-for="(n, i) in costs" :key="i">
        <div v-if="n">
          <dt>{{ ['建筑升级', '科技研究', '训练部队', '建造工事', '信标捐献'][i] }}</dt>
          <dd>−{{ number(n) }}</dd>
        </div>
      </template>
    </dl>
    <p v-if="d.Overflow" class="expense">仓满未入库 {{ number(d.Overflow) }} 金属。</p>
    <p v-if="pending">当前待退 {{ number(pending) }} 金属，仓库腾出空间后自动入库。</p>
    <div class="progress">
      <div v-for="(n, i) in [...d.Completed, d.Repaired]" :key="i">
        <Icon :name="['upgrade', 'research', 'army', 'repair'][i]" :size="22" />
        <span>{{ ['升级', '研究', '训练', '维修'][i] }}</span
        ><b>{{ n }}</b>
      </div>
    </div>
    <p v-if="report.NewSpecial">预约已生效 · 切换为{{ specialties[report.NewSpecial] }}专精</p>
    <p v-if="d.ResearchSeconds">遗迹资料令科研提前 {{ d.ResearchSeconds }} 个世界秒。</p>
    <p v-if="d.JointWins">联合行动成功 · 合作记录 +{{ d.JointWins }}</p>
    <p v-if="d.Refits">训练完成的单位中，{{ d.Refits }} 台来自改训。</p>
    <p v-if="report.FinalLevel !== report.InitialLevel">
      世界上限 Lv.{{ report.InitialLevel }} → Lv.{{ report.FinalLevel }}
    </p>
    <p v-if="d.AidGranted || d.AidUsed">追赶补助新增 {{ d.AidGranted }} 份，已用 {{ d.AidUsed }} 份。</p>
    <p v-if="d.Discoveries || d.Honor">探索 {{ d.Discoveries }} 处 · 获得 {{ d.Honor }} 荣誉</p>
    <p v-if="d.Repelled || d.Breached">
      赤蚀军团来袭 · 守住 {{ d.Repelled }} 次，失守 {{ d.Breached }} 次。基地自动修复。
    </p>
    <p v-if="d.Victories || d.Defeats || d.Defended || d.Captured || d.Lost">
      出征 {{ d.Victories }} 胜 {{ d.Defeats }} 负 · 守住 {{ d.Defended }} 次进攻<br />
      占领 {{ d.Captured }} 处 · 失守 {{ d.Lost }} 处
    </p>
    <p v-if="d.PilotFights">机甲参战 {{ d.PilotFights }} 次，返航维修 {{ d.PilotLosses }} 次</p>
    <p v-if="d.SignalParts">信标修复完成，记入 {{ d.SignalParts }} 次合作</p>
    <p v-if="d.Assists">为盟友增援 {{ d.Assists }} 次</p>
    <p v-if="report.Paused">其中 {{ elapsed(report.Paused) }} 主机暂停战事。采矿、发展与维修照常结算。</p>
    <small>以上均按世界时间统计，收益已自动入库。</small>
  </section>
</template>

<style scoped>
.summary {
  font-variant-numeric: tabular-nums;
  font-size: 14px;
}
.interval {
  font-size: 13px;
  color: var(--dim);
  margin: 3px 0 9px;
}
.balance {
  display: flex;
  align-items: center;
  gap: 10px;
  background: #0e242e;
  padding: 10px;
  border-top: 2px solid #6dc8bb;
}
.balance span {
  font-weight: 600;
}
.balance small {
  display: block;
  margin-top: 3px;
  font-weight: 400;
}
.balance b {
  margin-left: auto;
  font-size: 22px;
  color: var(--mint);
}
.expense,
.balance .expense {
  color: var(--gold);
}
.accounts,
.progress {
  display: grid;
  grid-template-columns: 1fr 1fr;
  gap: 2px;
  margin-top: 3px;
}
.accounts div,
.progress div {
  display: flex;
  gap: 6px;
  align-items: center;
  background: #213f4d;
  padding: 9px 8px;
}
.accounts div {
  flex-wrap: wrap;
}
.accounts span,
.progress span {
  color: #bbd5dc;
  font-size: 13px;
}
strong,
.progress b {
  margin-left: auto;
}
dl {
  margin: 7px 0;
}
dl div {
  display: flex;
  justify-content: space-between;
  padding: 5px 3px;
}
dd {
  margin: 0;
}
.progress {
  margin: 9px 0;
}
p {
  margin: 7px 0;
}
</style>
