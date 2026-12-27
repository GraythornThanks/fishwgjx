<script setup lang="ts">
import { computed } from 'vue'
import { type State, type Site, duration } from './game'
import Icon from './Icon.vue'
const props = defineProps<{ v: State }>()
const emit = defineEmits<{ inspect: [s: Site] }>()
const today = computed(() => props.v.Me.HonorToday)
const stations = computed(() =>
  props.v.Sites.filter((s) => s.Kind === 'relay' && (s.Owner === props.v.Me.ID || today.value.Points[s.ID])),
)
const posts = computed(() => props.v.Me.Buildings.filter((b) => b.Kind === 'outpost').length)
const next = computed(() => duration((3600 - (props.v.Time % 3600)) / props.v.Speed))
const bonus = computed(() => (Math.floor(props.v.Time / 604800) % 2 ? '山口雷达' : '远望哨塔'))
const objective = computed(() =>
  props.v.Sites.find((s) => s.Name === bonus.value && s.Owner !== props.v.Me.ID && !today.value.Points[s.ID]),
)
</script>
<template>
  <details class="honor">
    <summary>
      <span
        >今日荣誉 {{ v.Me.Daily }} / 24
        <b>{{ v.Me.Daily === 24 ? '今日已满' : '下次 +' + v.NextHonor }}</b></span
      >
      <small>{{ next }} 后结算 · 本周{{ bonus }}双倍</small>
      <div class="ticks" aria-hidden="true">
        <i
          v-for="i in 24"
          :key="i"
          :class="{ earned: i <= v.Me.Daily, next: i > v.Me.Daily && i <= v.Me.Daily + v.NextHonor }"
        ></i>
      </div>
    </summary>
    <div class="sources">
      <p>
        每处每天计前 8 个完整小时，普通每小时 1 分，双倍 2
        分。所有前哨合计一处，易手再夺回也不重置。离线照常结算。
      </p>
      <div class="row" v-if="today.Prior">
        旧存档保留<em>{{ today.Prior }} 分</em>
      </div>
      <div class="row">
        <Icon name="outpost" /><span
          >前哨站合计<small>当前控制 {{ posts }} 处</small></span
        ><em>{{ today.Points[0] }} / 8</em>
      </div>
      <button class="row" v-for="s in stations" :key="s.ID" @click="emit('inspect', s)">
        <Icon :name="s.Facility || 'relay'" />
        <span
          >{{ s.Name
          }}<small
            >{{ s.X }}, {{ s.Y }} ·
            {{ s.Owner !== v.Me.ID ? '已失守' : s.Honor === 2 ? '双倍' : '普通' }}</small
          ></span
        >
        <em>{{ today.Points[s.ID] }} / {{ (s.Honor || 1) * 8 }} ›</em>
      </button>
      <button v-if="objective" class="row" @click="emit('inspect', objective)">
        查看双倍据点<em>{{ bonus }} ›</em>
      </button>
    </div>
  </details>
</template>
<style scoped>
.honor {
  background: #10242f;
  margin-top: 8px;
}
summary {
  position: relative;
  cursor: pointer;
  padding: 10px 30px 12px 12px;
  list-style: none;
  line-height: 1.6;
  color: var(--mint);
  font-size: 14px;
}
summary::-webkit-details-marker {
  display: none;
}
summary::after {
  content: '›';
  position: absolute;
  top: calc(50% - 16px);
  right: 11px;
  font-size: 20px;
  transform: rotate(90deg);
}
details[open] summary::after {
  transform: rotate(-90deg);
}
summary span {
  display: flex;
  justify-content: space-between;
}
summary b {
  color: var(--gold);
  font-weight: 500;
}
summary small {
  font-size: 12px;
}
.ticks {
  display: flex;
  gap: 2px;
  margin-top: 6px;
}
.ticks i {
  height: 6px;
  flex: 1;
  background: #324c59;
}
.ticks i:nth-child(8n + 1):not(:first-child) {
  margin-left: 4px;
}
.ticks .earned {
  background: var(--mint);
}
.ticks .next {
  background: var(--gold);
}
.sources {
  padding: 0 10px 8px;
}
p {
  padding: 0 2px 6px;
  font-size: 13px;
}
</style>
