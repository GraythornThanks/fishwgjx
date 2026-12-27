<script setup lang="ts">
import { computed, ref } from 'vue'
import { duration, specialties, type State } from './game'
import Icon from './Icon.vue'
const props = defineProps<{ v: State; send: (cmd: Record<string, unknown>) => Promise<boolean> }>()
const me = computed(() => props.v.Me)
const locked = computed(() => me.value.SpecialAt > props.v.Time)
const busy = ref(false)
const effects = ['每小时多产 4 金属', '部队火力增加基础值的 6%', '驻防耐久增加基础值的 9%']
const icons = ['mine', 'unit-3', 'tower']
const when = computed(() => duration((me.value.SpecialAt - props.v.Time) / props.v.Speed))
function action(i: number) {
  if (me.value.Special === i) return '生效中'
  if (me.value.NextSpecial === i) return '取消预约'
  if (!locked.value) return '启用'
  if (me.value.NextSpecial) return '改约'
  return '预约'
}
async function change(next: number) {
  if (busy.value || me.value.Special === next) return
  busy.value = true
  try {
    await props.send({
      Kind: 'special',
      Index: me.value.NextSpecial === next ? -1 : next - 1,
      Enable: locked.value,
      ID: locked.value ? me.value.SpecialAt : 0,
    })
  } finally {
    busy.value = false
  }
}
</script>
<template>
  <section class="special">
    <h3>阵营专精</h3>
    <div v-if="locked" class="due">
      <b>{{ when }} 后{{ me.NextSpecial ? '切换为' + specialties[me.NextSpecial] : '可再次选择' }}</b>
      <small>可提前预约一次，离线也会切换。</small>
    </div>
    <p v-else>立即生效，选定后保持 24 个世界小时。期满可保留或免费更换。</p>
    <button
      class="row"
      v-for="(text, i) in effects"
      :key="i"
      :disabled="busy || me.Special === i + 1"
      :class="{ current: me.Special === i + 1, booked: me.NextSpecial === i + 1 }"
      @click="change(i + 1)"
    >
      <Icon :name="icons[i]" :size="30" />
      <span
        >{{ specialties[i + 1] }}<small>{{ text }}</small></span
      >
      <em>{{ action(i + 1) }}</em>
    </button>
  </section>
</template>
<style scoped>
.special .row {
  gap: 8px;
}
.special .current {
  box-shadow: inset 3px 0 var(--mint);
  background: #13383f;
  opacity: 1;
}
.special .booked {
  box-shadow: inset 3px 0 var(--gold);
}
.booked em,
.due b {
  color: var(--gold);
}
.due {
  font-size: 14px;
  line-height: 1.55;
  margin: 4px 0 9px;
}
.due small {
  display: block;
}
.special small {
  font-size: 12px;
}
</style>
