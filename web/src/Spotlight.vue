<script setup lang="ts">
import { computed } from 'vue'
import { type State, type Site } from './game'
import Icon from './Icon.vue'
const props = defineProps<{ v: State; busy: string }>()
const emit = defineEmits<{ inspect: [s: Site]; scout: [] }>()
const station = computed(() => props.v.Sites.find((s) => s.ID === props.v.Spotlight.ID))
const blocked = computed(() =>
  station.value ? '' : props.busy || (props.v.Me.Route?.length ? '机甲行进中' : ''),
)
</script>
<template>
  <button
    class="row spotlight"
    :disabled="!!blocked"
    @click="station ? emit('inspect', station) : emit('scout')"
  >
    <Icon name="relay" :size="34" />
    <span
      >本周焦点 · {{ v.Spotlight.Name }}
      <small>{{ v.Spotlight.X }}, {{ v.Spotlight.Y }} · 已守 {{ v.Me.FocusHours }} 小时</small>
      <small v-if="blocked">{{ blocked }}</small>
      <small v-else>荣誉同分时比较完整持有小时</small></span
    >
    <em>{{ station ? '查看 ›' : '侦察 ›' }}</em>
  </button>
</template>
<style scoped>
.spotlight {
  color: var(--gold);
  background: linear-gradient(90deg, #ffcb6020, transparent);
  border-left: 3px solid #edb552;
  margin-top: 7px;
  padding: 8px;
  gap: 7px;
}
.spotlight small {
  font-size: 12px;
}
</style>
