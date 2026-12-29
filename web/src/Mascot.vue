<script setup lang="ts">
defineProps<{ seat: number }>()
</script>

<template>
  <svg
    viewBox="0 0 80 80"
    class="mascot"
    aria-hidden="true"
    stroke="#171717"
    stroke-width="2.6"
    stroke-linejoin="round"
    stroke-linecap="round"
  >
    <circle
      cx="40"
      cy="40"
      r="37"
      :fill="['#ededed', '#fafafa', '#d7d7d7', '#ededed'][seat]"
      stroke="#323232"
    />
    <circle cx="40" cy="40" r="34" stroke="#fff" opacity=".54" fill="none" stroke-width="1.6" />
    <path
      d="M19 68Q22 54 40 54T61 68Q40 82 19 68Z"
      :fill="['#393939', '#292929', '#262626', '#3c3c3c'][seat]"
    />
    <path d="m29 59 7 10 4-6 4 6 7-10" fill="white" stroke-width="2" />
    <!-- The four trading partners have fixed, recognizable silhouettes. -->
    <g v-if="seat === 0">
      <path d="M16 38 15 14Q17 9 33 21Q41 19 48 21Q64 9 66 14L64 39C76 67 4 67 16 38" fill="#c7c7c7" />
      <path d="m20 28-1-9 9 6m32 3 1-9-9 6" fill="#6b6b6b" stroke="none" />
      <path d="m34 21 2 6m10-6-2 6" stroke="#333333" stroke-width="3" />
      <path d="M18 45q9 6 15-1 8-8 15 1 5 5 14 0c-2 17-42 17-44 0Z" fill="#fafafa" stroke="none" />
      <path d="M12 41l9 2m-7 5 7-1m47-6-9 2m7 5-7-1" fill="none" stroke-width="2" />
      <path d="M37 43h6l-3 3Zm3 3q-4 6-7 1m7-1q4 6 7 1" fill="#171717" stroke-width="1.8" />
    </g>
    <g v-else-if="seat === 1">
      <path d="M15 42c1-12 7-23 21-24l-5-6q10 0 13 6l8-5-1 7q14 6 15 24c1 24-53 24-51-2Z" fill="#303030" />
      <path d="M20 43q4-23 20-11 16-12 20 11c4 21-44 21-40 0" fill="#ffffff" stroke="none" />
      <path d="m32 44 8-5 8 5-8 6Z" fill="#c3c3c3" stroke-width="2" />
    </g>
    <g v-else-if="seat === 2">
      <path d="M15 41C7 22 25 14 34 23Q40 21 46 23C57 12 73 24 65 41 78 70 1 70 15 41Z" fill="#ababab" />
      <path d="M16 46q25-6 48 0c1 18-49 18-48 0Z" fill="#eeeeee" stroke="none" />
      <path d="M26 45q14 8 28 0" fill="none" />
      <path d="M30 21q10-11 20 0l-10 2Z" fill="#ffffff" />
    </g>
    <g v-else>
      <path d="M24 29Q11 4 24 6Q33 6 36 24h8Q49 4 57 6Q69 9 56 29C95 72-13 72 24 29Z" fill="#ffffff" />
      <path d="m24 13 5 10m27-10-5 10" stroke="#b5b5b5" stroke-width="4" />
      <path d="m37 44 3 2 3-2m-3 2q-3 5-5 1m5-1q3 5 5 1" fill="#575757" stroke-width="1.9" />
    </g>
    <g fill="#171717" stroke="none" :transform="seat === 2 ? 'translate(0 -5)' : ''">
      <ellipse cx="29" cy="37" rx="2.7" ry="3.6" />
      <ellipse cx="51" cy="37" rx="2.7" ry="3.6" />
      <path d="M21 44h4m30 0h4" stroke="#898989" stroke-width="3" opacity=".74" />
    </g>
    <g v-if="seat === 1" stroke-width="2" fill="none">
      <circle cx="29" cy="37" r="7.5" />
      <circle cx="51" cy="37" r="7.5" />
      <path d="M37 37h6" />
    </g>
  </svg>
</template>
