<script setup lang="ts">
defineProps<{ id: number }>()
</script>
<template>
  <svg class="asset-icon" viewBox="0 0 36 36" aria-hidden="true">
    <rect
      x="1"
      y="1"
      width="34"
      height="34"
      rx="10"
      :fill="['#262626', '#363636', '#454545', '#e0e0e0'][id]"
    />
    <path
      v-if="id === 0"
      d="M17 5Q18 16 30 17Q18 19 17 30Q15 19 5 17Q16 16 17 5M26 5Q26 9 31 10Q26 11 26 15Q25 11 21 10Q25 9 26 5"
      fill="white"
    />
    <path
      v-if="id === 1"
      d="M6 21q10-2 11-14v14M20 10l9 11h-9ZM6 24h24q-4 7-12 4-9 2-12-4"
      fill="#ffffff"
    />
    <path
      v-if="id === 2"
      d="M17 28Q11 11 29 7q0 18-10 17l4-9-5 8zM15 26Q3 25 6 13q11 2 9 13"
      fill="#ffffff"
    />
    <g v-if="id === 3" stroke="#111111" stroke-width="1.4" stroke-linejoin="round">
      <path d="m6 21 9-10h12l3 8-9 7H6Z" fill="#f4f4f4" />
      <path d="m6 26 2-8h11l2 8Z" fill="#afafaf" />
      <path d="m19 18 8-7 3 8-9 7Z" fill="#777777" />
    </g>
  </svg>
</template>
