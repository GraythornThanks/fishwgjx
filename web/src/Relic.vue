<script setup lang="ts">
import { computed } from 'vue'
import { type State, type Site, dist, duration } from './game'
import Icon from './Icon.vue'

const props = defineProps<{ v: State; site: Site; busy: string }>()
const emit = defineEmits<{
  move: [s: Site]
  order: [action: Record<string, unknown>]
  travel: [action: Record<string, unknown>]
}>()
const me = computed(() => props.v.Me)
const beacon = computed(() => props.site.Kind === 'beacon')
const restored = computed(() => !!props.site.Inspected[me.value.ID])
const near = computed(() => dist(me.value.Mech, props.site) <= 2)
const research = computed(() => me.value.Lv.slice(3).some((lv) => lv < 8))
const value = computed(() => Math.min(120, 144 - me.value.Bonus, 24000 - me.value.Metal))
const inside = computed(() => props.site.Relic === 'tunnel')
const exits = computed(() =>
  beacon.value
    ? props.v.Sites.filter((s) => s.Relic === 'tunnel' && s.Inspected[me.value.ID]).map((s) => ({
        ID: s.ID,
        label: '返回矿洞 · ' + s.X + ', ' + s.Y,
      }))
    : inside.value && restored.value
      ? [{ ID: props.v.Operation.Site, label: '穿过矿道前往中央信标' }]
      : [],
)
const cooling = computed(() => duration((me.value.RecallAt - props.v.War) / props.v.Speed))
</script>
<template>
  <template v-if="!beacon">
    <p v-if="!restored">
      机甲靠近 2 格内可搜寻，当前最多回收 {{ value }} 金属并扩展视野。
      <template v-if="research">科研可提前 2 个世界分钟，剩余进度自动留给后续项目。</template>
    </p>
    <div class="box">
      <template v-if="inside"
        >{{ restored ? '已修复地下矿道' : '搜寻可修复地下矿道' }} · 机甲可往返本站与中央信标。</template
      >
      <template v-else
        >{{ restored ? '个人侦察站已启用' : '搜寻可修复个人侦察站' }} · 持续侦察周围 6
        格的建筑和机甲。</template
      >
    </div>
    <button
      v-if="!restored && near"
      :disabled="!!busy"
      class="primary"
      @click="emit('order', { Kind: 'salvage', ID: site.ID, Confirm: !value })"
    >
      {{ value ? '搜寻遗迹' : '只搜集情报，放弃本处金属' }}
    </button>
    <template v-else-if="!restored">
      <button
        class="primary"
        :disabled="!!busy || !value || me.SearchTarget === site.ID"
        @click="emit('order', { Kind: 'explore', Enable: true, ID: site.ID })"
      >
        {{ me.SearchTarget === site.ID ? '机甲已出发' : '前往并自动搜寻' }}
      </button>
      <button class="row" :disabled="!!busy" @click="emit('move', site)">派遣机甲前往</button>
    </template>
    <small v-if="!restored && !value">仓满或今日回收已达上限。可稍后再来。</small>
  </template>
  <template v-if="exits.length">
    <h3 v-if="beacon">已修复的地下矿道</h3>
    <button class="row" v-if="!near" :disabled="!!busy" @click="emit('move', site)">
      派机甲前往入口 <em>{{ dist(me.Mech, site) }} 格 ›</em>
    </button>
    <template v-else>
      <button
        class="row"
        v-for="exit in exits"
        :key="exit.ID"
        :disabled="!!busy || !!me.Route?.length || me.RecallAt > v.War"
        @click="emit('travel', { Kind: 'tunnel', Index: site.ID, ID: exit.ID })"
      >
        <Icon name="tunnel" :size="27" /><span>{{ exit.label }}</span>
        <em>{{ me.RecallAt > v.War ? cooling : me.Route?.length ? '移动中' : '通行 ›' }}</em>
      </button>
    </template>
    <small
      >机甲需停在入口 2 格内。通行不消耗行动点，与折跃和快速返航共用 1
      个世界小时冷却。部队仍按正常路线行军。</small
    >
  </template>
  <p v-if="busy" class="danger">{{ busy }}</p>
</template>
