<script setup lang="ts">
import { computed } from 'vue'
import { type Combat, colors } from './game'
import { vehicleURL } from './units'
import { carrierURL } from './carrier'
import { art } from './art'
const props = defineProps<{
  fight: Combat
  attacker: number
  enemy: number
  paused?: boolean
  focused?: NonNullable<Combat['Shots']>[number]
}>()
const points = computed(() => {
  const slots = props.fight.Units.map(() => ({ x: 0, y: 0 }))
  for (const side of [0, 1]) {
    const rows = props.fight.Units.map((u, i) => ({ u, i, depth: side ? 12 - u.X : u.X }))
      .filter(({ u }) => u.Side === side)
      .sort((a, b) => b.depth - a.depth)
    rows.forEach(({ i, depth }, rank) => {
      const col = Math.floor(rank / 5)
      const x = 82 + Math.min(59, depth * 10) - col * 23
      slots[i] = { x: side ? 308 - x : x, y: 21 + (rank % 5) * 22 }
    })
  }
  return slots
})
const color = (owner: number) => colors[owner] || '#ff976b'
const sprite = (role: number, owner: number, side: number) => {
  if (role === 8) return carrierURL()
  const tint = color(owner >= 0 ? owner : side ? props.enemy : props.attacker)
  return role < 5
    ? vehicleURL(role, tint)
    : art(role === 5 ? 'tower' : role === 6 ? 'outpost' : 'mech', tint).toDataURL()
}
const latest = computed(() => props.fight.Summary[props.fight.Summary.length - 1])
</script>
<template>
  <div class="encounter" :class="{ still: paused }">
    <div class="readout">
      <span :style="{ color: color(attacker) }">攻 {{ latest.Alive[0] }} · 耐久 {{ latest.HP[0] }}</span>
      <b>{{ fight.Round ? '第 ' + fight.Round + ' 轮' : '接敌' }}</b>
      <span :style="{ color: color(enemy) }">守 {{ latest.Alive[1] }} · 耐久 {{ latest.HP[1] }}</span>
    </div>
    <svg viewBox="0 0 308 132" role="img" aria-label="交火中的攻守单位、火力和剩余耐久">
      <path d="M154,2V130" stroke="#a5c19070" stroke-dasharray="3 6" />
      <g v-for="(u, i) in fight.Units" :key="i">
        <g
          :style="{ transform: 'translate(' + points[i].x + 'px,' + points[i].y + 'px)' }"
          class="unit"
          v-if="u.HP"
        >
          <image
            :width="u.Role === 8 ? 28 : 19"
            height="19"
            :x="u.Role === 8 ? -14 : -9.5"
            y="-8"
            :href="sprite(u.Role, u.Owner, u.Side)"
            :transform="u.Side ? 'scale(-1,1)' : ''"
          />
          <rect x="-8" y="-10" height="2" width="16" fill="#10202b" />
          <rect
            x="-8"
            y="-10"
            height="2"
            :width="(16 * u.HP) / u.MaxHP"
            :fill="color(u.Owner >= 0 ? u.Owner : u.Side ? enemy : attacker)"
          />
        </g>
        <path
          v-else
          :transform="'translate(' + points[i].x + ' ' + points[i].y + ')'"
          d="M-3,-3L3,3M-3,3L3,-3"
          stroke="#9b9a84"
          stroke-width="1.8"
        />
      </g>
      <g v-if="focused" class="focused">
        <circle
          :cx="points[focused.From].x"
          :cy="points[focused.From].y"
          r="12"
          fill="none"
          stroke="#c7fff3"
          stroke-width="2"
        />
        <line
          :x1="points[focused.From].x"
          :y1="points[focused.From].y"
          :x2="points[focused.To].x"
          :y2="points[focused.To].y"
          stroke="#fff799"
          stroke-width="2"
        />
        <circle
          :cx="points[focused.To].x"
          :cy="points[focused.To].y"
          r="11"
          fill="#ff9e484a"
          stroke="#ff9b5b"
          stroke-width="2"
        />
      </g>
      <g v-else :key="fight.Round" class="volley" :class="{ paused }">
        <template v-for="(hit, i) in fight.Shots" :key="i">
          <line
            :x1="points[hit.From].x"
            :y1="points[hit.From].y"
            :x2="points[hit.To].x"
            :y2="points[hit.To].y"
            :stroke="fight.Units[hit.From].Side ? '#ffc277' : '#91f6fb'"
            stroke-width="1"
          />
          <rect :x="points[hit.To].x - 2" :y="points[hit.To].y - 2" width="4" height="4" fill="#fff5bb" />
        </template>
      </g>
    </svg>
  </div>
</template>
<style scoped>
.encounter {
  background: #102831;
  margin: 6px 0 10px;
}
svg {
  display: block;
  width: 100%;
  background:
    repeating-linear-gradient(90deg, #31534c 0 1px, transparent 1px 22px),
    repeating-linear-gradient(#31534c 0 1px, #28473f 1px 22px);
}
image {
  image-rendering: pixelated;
}
.readout {
  display: flex;
  justify-content: space-between;
  align-items: center;
  padding: 7px 9px;
  font: 13px system-ui;
  font-variant-numeric: tabular-nums;
}
.unit {
  transition: transform 240ms ease-out;
}
.still .unit {
  transition: none;
}
.volley {
  animation: fire 360ms both;
}
.volley.paused {
  opacity: 0.78;
  animation: none;
}
@keyframes fire {
  0% {
    opacity: 0;
  }
  25% {
    opacity: 1;
  }
  100% {
    opacity: 0;
  }
}
@media (prefers-reduced-motion: reduce) {
  .volley {
    animation: none;
    opacity: 0.65;
  }
  .unit {
    transition: none;
  }
}
@media (max-height: 420px) {
  .encounter {
    margin: 3px 0;
  }
  .readout {
    padding: 3px 6px;
  }
  svg {
    max-height: max(84px, calc(100dvh - 187px));
  }
}
</style>
