<script setup lang="ts">
import { computed, ref } from 'vue'
import { type State, duration } from './game'
const props = defineProps<{ v: State; send: (cmd: Record<string, unknown>) => Promise<boolean> }>()
const emit = defineEmits<{ front: [] }>()
const pact = computed(() => props.v.Ally + '-' + props.v.AlliedUntil)
const leaving = ref('')
const rest = (t: number) => duration((t - props.v.Time) / props.v.Speed)
</script>

<template>
  <section v-if="v.Ally >= 0">
    <h3>
      与{{ v.Peers[v.Ally].Name }}互助 <em>剩余 {{ rest(v.AlliedUntil) }}</em>
    </h3>
    <p>盟期内互不进攻，驻防耐久增加 9 个百分点。双方共享据点预警，可以派出最多 4 台援军。</p>
    <button class="row" v-if="v.Alerts?.length" @click="emit('front')">
      盟友预警 {{ v.Alerts.length }} 条 <em>查看战况 ›</em>
    </button>
    <template v-if="leaving === pact">
      <p class="danger">
        退出后双方 6 小时内不能互相进攻，你在 24 小时内不会自动结盟。已出发的援军将继续参战。
      </p>
      <div class="segments">
        <button @click="leaving = ''">保留盟约</button>
        <button
          class="danger"
          @click="send({ Kind: 'leavePact', Confirm: true, Index: v.Ally, ID: v.AlliedUntil })"
        >
          确认退出
        </button>
      </div>
    </template>
    <button v-else class="row" @click="leaving = pact">退出盟约 <em>›</em></button>
  </section>
  <p v-else-if="v.Me.NoPactUntil > v.Time">已退出盟约，{{ rest(v.Me.NoPactUntil) }} 后可再次自动结盟。</p>
  <p v-else-if="v.PactAt > v.Time">进度差距若再持续 {{ rest(v.PactAt) }}，后两席将自动结盟。追上后会取消。</p>
  <p v-else>四席到齐后，若后两席持续落后 24 小时，且第三名的等级总和不足第二名的 75%，将自动结成互助盟约。</p>
</template>
<style scoped>
section {
  border-left: 3px solid var(--mint);
  padding: 0 0 0 12px;
  margin: 18px 0;
}
h3 em {
  font-size: 12px;
  float: right;
  font-weight: 400;
}
</style>
