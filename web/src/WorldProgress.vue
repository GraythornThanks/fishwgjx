<script setup lang="ts">
import { computed } from 'vue'
import { colors, duration, type State } from './game'
import Icon from './Icon.vue'

const props = defineProps<{ v: State }>()
const emit = defineEmits<{ page: [name: string] }>()
const d = computed(() => props.v.Development)
const me = computed(() => props.v.Me)
const own = computed(() => props.v.Peers[me.value.ID].Power)
const cap = computed(() => (props.v.Level - 1) * me.value.Lv.length)
const next = computed(() => props.v.Islands.find((i) => i.Level === props.v.Level + 1))
// Missing a midnight check is final. Reaching its target later can only
// qualify the group for a future check, never reopen yesterday's gate.
const expected = computed(() => d.value.Checks?.find((c) => c.At > props.v.Time && d.value.Median >= c.Need))
const day = (at: number) => Math.floor(at / 86400) + 1
function wait(at: number) {
  const seconds = Math.ceil((at - props.v.Time) / props.v.Speed)
  if (seconds < 86400) return duration(seconds)
  return (
    Math.floor(seconds / 86400) +
    '天' +
    (seconds % 86400 >= 3600 ? Math.floor((seconds % 86400) / 3600) + '时' : '')
  )
}
</script>

<template>
  <section class="worldProgress">
    <button class="horizon" @click="emit('page', 'atlas')">
      <Icon :name="next?.Facility || 'fort'" :size="42" />
      <span v-if="expected && next">
        <b>Lv.{{ v.Level }} → {{ next.Level }} · {{ next.Name }}</b>
        <small>预计 {{ wait(expected.At) }} 后开放（现实）</small>
      </span>
      <span v-else>
        <b>世界 Lv.{{ v.Level }} · 已满级</b>
        <small>六座外岛已开放，查看航线</small>
      </span>
      <em>›</em>
    </button>

    <div class="pair">
      <b>{{ v.Gap ? '还差 ' + v.Gap + ' 点' : own === cap ? '已达本级上限' : '已达到追赶目标' }}</b>
      <span>指挥中心 Lv.{{ me.Lv[0] }}</span>
    </div>
    <div class="personal">
      我的发展 {{ own }}<template v-if="d.Pending"> + 在建 {{ d.Pending }}</template> · 追赶目标
      {{ d.Target }}
      <template v-if="v.Gap">
        <div v-if="me.Aid">
          <strong>补助 {{ me.Aid }} 份 · 下次升级免费</strong>
        </div>
        <div>升级与科研减费、省时 {{ d.Discount }}%，开工时重算。</div>
        <small v-if="d.AidAt">持续落后，现实 {{ wait(d.AidAt) }} 后补助 +1。</small>
        <small v-else>补助已存满。</small>
      </template>
      <small v-else-if="me.Aid">已追上，补助暂停使用。下次整点仍无差距时清空。</small>
      <small v-else-if="own === cap">{{
        next ? '下一级开放前，可安排训练或探索。' : '可参与本周领地争夺和联合行动。'
      }}</small>
      <small v-else>其他建筑与科研等级不能超过指挥中心。</small>
    </div>
    <div class="segments">
      <button @click="emit('page', own === cap ? 'roster' : 'upgrade')">
        {{ own === cap ? '四方势力' : '升级队列' }}
      </button>
      <button @click="emit('page', 'outlook')">托管试算</button>
    </div>

    <div class="pair">
      <b>四方发展</b><em>中位数 {{ d.Median }}</em>
    </div>
    <div class="peer" v-for="p in v.Peers" :key="p.ID" :style="{ color: colors[p.ID] }">
      <span :title="p.Name">{{ p.ID === me.ID ? '我方' : p.Name }}</span>
      <div class="track"><i :style="{ width: (p.Power * 100) / cap + '%' }"></i></div>
      <strong>{{ p.Power }} / {{ cap }}</strong>
    </div>
    <template v-if="expected && next">
      <div class="pair">
        <b>Lv.{{ next.Level }} 开放条件</b><small>今天是第 {{ day(v.Time) }} 天</small>
      </div>
      <div
        v-for="check in d.Checks"
        :key="check.At"
        class="gate"
        :class="{ selected: check.At === expected.At, past: check.At <= v.Time }"
      >
        <span>第 {{ day(check.At) }} 天</span>
        <span>{{ check.Need ? '中位数 ≥ ' + check.Need : '自动开放' }}</span>
        <span>{{
          check.At <= v.Time ? '已错过' : check.At === expected.At ? '预计开放' : check.Need ? '候选' : '最晚'
        }}</span>
      </div>
      <small>每个世界日零点按已完工进度检查。四人发展加快时，开放时间可能提前。</small>
    </template>
    <details>
      <summary>发展点和补助怎么算？</summary>
      <p>建筑或科技每升一级加 1 点，训练不计入。四席按发展点排序，中间两席的平均值向下取整为中位数。</p>
      <p>追赶目标取中位数与上一级上限中较高的值。已开工的升级提前抵扣差距，等待中的项目不计入。</p>
      <p>
        每差 1 点，升级费用和工期各减 5%，最多减半。连续 72 个世界整点落后获得 1 份补助，最多 6
        份。仍落后时，下一次升级优先用补助，免费且最多耗时 60 个世界秒。整点追平后清空。
      </p>
    </details>
  </section>
</template>

<style scoped>
.worldProgress {
  font-variant-numeric: tabular-nums;
  font-size: 14px;
  line-height: 1.65;
}
.horizon {
  width: 100%;
  background: var(--deep);
  border-left: 3px solid var(--mint);
  text-align: left;
  padding: 9px 8px;
  gap: 10px;
}
.horizon span {
  flex: 1;
}
.horizon b {
  color: var(--gold);
  font-size: 16px;
}
.horizon em {
  font-size: 21px;
}
.worldProgress small {
  display: block;
  line-height: 1.6;
}
.pair,
.gate {
  display: flex;
  align-items: baseline;
  justify-content: space-between;
  gap: 6px;
}
.pair {
  margin: 14px 0 4px;
}
.pair b {
  font-size: 15px;
}
.pair span {
  color: var(--dim);
  font-size: 13px;
}
.personal strong {
  color: var(--gold);
}
.segments {
  margin-top: 10px;
}
.peer {
  display: grid;
  align-items: center;
  grid-template-columns: minmax(0, 30%) 1fr 50px;
  gap: 8px;
  font-size: 13px;
  line-height: 1.9;
}
.peer span {
  overflow: hidden;
  white-space: nowrap;
  text-overflow: ellipsis;
}
.peer strong {
  text-align: right;
}
.track {
  background: #0b1e29;
}
.track i {
  display: block;
  height: 7px;
  background: currentColor;
}
.gate {
  padding: 4px 7px;
  font-size: 13px;
  border-bottom: 1px solid #314b58;
}
.gate span:first-child {
  min-width: 66px;
}
.gate span:last-child {
  min-width: 55px;
  text-align: right;
}
.gate.selected {
  color: var(--mint);
  background: #1c4148;
}
.gate.past {
  color: var(--dim);
}
.gate + small {
  margin: 7px 0;
}
summary {
  cursor: pointer;
  line-height: 44px;
  color: var(--mint);
}
details p {
  font-size: 13px;
  margin: 0 0 8px;
}
@media (max-width: 360px), (max-height: 300px) {
  .worldProgress {
    font-size: 13px;
    line-height: 1.55;
  }
  .pair {
    margin: 6px 0 1px;
  }
  .segments {
    margin-top: 6px;
  }
  .horizon {
    padding: 6px 4px;
    gap: 5px;
  }
  .horizon b {
    font-size: 14px;
  }
  .horizon small,
  .gate {
    font-size: 12px;
  }
  .gate {
    padding: 4px;
  }
}
</style>
