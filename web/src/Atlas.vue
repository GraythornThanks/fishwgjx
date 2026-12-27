<script setup lang="ts">
import { computed, ref, nextTick } from 'vue'
import { type State, type Island, type Site, duration, dist, siteArt } from './game'
import Icon from './Icon.vue'
const props = defineProps<{ v: State; busy: string }>()
const emit = defineEmits<{
  travel: [action: Record<string, unknown>]
  inspect: [site: Site]
  scan: []
  mainland: []
}>()
const expanded = ref(props.v.Area || 0)
const own = (kind: string) => props.v.Islands.some((i) => i.Facility === kind && i.Owned > 0)
const open = computed(() => props.v.Islands.filter((i) => i.Level <= props.v.Level))
const time = (n: number) => duration(n / props.v.Speed)
const left = (a: Island, days: number) => a.OpenedAt + 86400 * days - props.v.War
const sites = (a: Island) => props.v.Sites.filter((s) => s.Area === a.ID)
async function toggle(id: number, event: MouseEvent) {
  const row = event.currentTarget as HTMLElement
  expanded.value = expanded.value === id ? 0 : id
  await nextTick()
  if (expanded.value === id && row.parentElement!.getBoundingClientRect().bottom > innerHeight) {
    row.scrollIntoView({ block: 'start' })
  }
}
function status(i: Island) {
  if (props.v.Level < i.Level) return '世界 ' + i.Level + ' 级'
  if (left(i, 1) > 0) return '探索期'
  if (i.Owned) return '控制 ' + i.Owned + ' 处'
  return !i.Visited ? '未登陆' : '可争夺'
}
</script>

<template>
  <button v-if="own('uplink')" class="row" :disabled="v.Me.ScanAt > v.War" @click="emit('scan')">
    <Icon name="uplink" :size="34" />
    <span>卫星扫描<small>10 格视野持续 10 分钟</small></span>
    <em>{{ v.Me.ScanAt > v.War ? time(v.Me.ScanAt - v.War) + ' 后' : '选择位置 ›' }}</em>
  </button>
  <button class="caption" @click="emit('mainland')">
    ‹ 返回探索 <em>{{ open.length }} / {{ v.Islands.length }} 已开放</em>
  </button>
  <article
    v-for="area in v.Islands"
    :key="area.ID"
    :class="{ active: expanded === area.ID, locked: v.Level < area.Level }"
  >
    <button class="row entry" :aria-expanded="expanded === area.ID" @click="toggle(area.ID, $event)">
      <Icon :name="area.Facility" :size="40" />
      <span
        >{{ area.Name }}<small>{{ area.Landmark }}{{ v.Area === area.ID ? ' · 机甲在此' : '' }}</small></span
      >
      <em>{{ status(area) }} {{ expanded === area.ID ? '⌃' : '⌄' }}</em>
    </button>
    <div class="body" v-if="expanded === area.ID">
      <p>{{ area.Effect }}。相同增益不叠加。</p>
      <template v-if="area.Level <= v.Level">
        <small v-if="left(area, 1) > 0"
          >探索期还剩 {{ time(left(area, 1)) }}，可搜寻个人遗迹。暂不开放占领。</small
        >
        <small v-else-if="left(area, 3) > 0"
          >每席限一处设施，{{ time(left(area, 3)) }} 后解除限制并开放前哨建设。</small
        >
        <small v-else>可以争夺设施和自建前哨。登陆点与公共道路禁止建设。</small>
        <div class="segments travel">
          <button
            :disabled="!!busy || !dist(v.Me.Mech, area.Landing)"
            @click="emit('travel', { Kind: 'expedition', Index: area.ID })"
          >
            {{ !dist(v.Me.Mech, area.Landing) ? '已在登陆点' : area.Visited ? '前往登陆点' : '派机甲登岛' }}
          </button>
          <button
            v-if="own('rift') && area.Visited"
            :disabled="!!busy || v.Me.RecallAt > v.War || !dist(v.Me.Mech, area.Landing)"
            @click="emit('travel', { Kind: 'expedition', Index: area.ID, Enable: true })"
          >
            {{ v.Me.RecallAt > v.War ? time(v.Me.RecallAt - v.War) : '立即折跃' }}
          </button>
        </div>
        <small v-if="busy">{{ busy }}</small>
        <small v-else-if="own('rift') && area.Visited">折跃与快速返航共用 1 小时冷却。</small>
        <button v-for="s in sites(area)" :key="s.ID" class="row" @click="emit('inspect', s)">
          <Icon :name="siteArt(s, v.Me.ID)" :size="32" />
          <span
            >{{ s.Name }}<small>({{ s.X }}, {{ s.Y }})</small></span
          >
          <em
            >{{
              s.Kind === 'ruin'
                ? s.Inspected[v.Me.ID]
                  ? '已搜寻'
                  : '个人遗迹'
                : s.Owner < 0
                  ? '中立'
                  : v.Peers[s.Owner].Name
            }}
            ›</em
          >
        </button>
      </template>
      <small v-else>世界达到 {{ area.Level }} 级后开放。首个开服世界日仅供探索。</small>
    </div>
  </article>
  <p>每座岛有 4 处设施、1 座个人遗迹。机甲会自动经过中央信标，关闭网页仍会继续行进。</p>
</template>
<style scoped>
.caption {
  display: flex;
  justify-content: space-between;
  margin: 0;
  width: 100%;
  padding: 0 5px;
  color: var(--gold);
  font-weight: 700;
  font-size: 14px;
}
.caption em {
  font-weight: 400;
}
.entry {
  padding: 6px;
  line-height: 1.2;
}
.entry span {
  font-weight: 600;
}
.entry small {
  font-weight: 400;
}
.locked .entry em {
  color: var(--dim);
}
.locked:not(.active) img {
  filter: grayscale(0.8);
}
.active {
  background: #102731;
  border-left: 3px solid #6fdfba;
}
.active .entry {
  border-color: transparent;
}
.body {
  padding: 0 10px 10px;
}
.body p {
  margin: 0 0 6px;
  padding: 0;
  font-size: 14px;
  line-height: 1.6;
}
.body small {
  display: block;
  line-height: 1.65;
  font-size: 13px;
}
.body .row {
  padding: 3px 0;
}
.travel {
  margin: 9px 0;
}
.travel button {
  border-color: #55b19f;
  color: #9af2d4;
}
@media (max-width: 360px) {
  .entry {
    gap: 5px;
  }
  .body .row {
    gap: 4px;
  }
  .travel button {
    padding: 0 5px;
  }
}
</style>
