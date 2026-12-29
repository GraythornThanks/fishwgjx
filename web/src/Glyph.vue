<script setup lang="ts">
defineProps<{ name: string }>()
const paths: Record<string, string> = {
  book: 'M12 6Q7 3 2 5v14q5-2 10 1 5-3 10-1V5q-5-2-10 1v14M5 9l4 1m6 0 4-1',
  help: 'M22 12a10 10 0 1 1-20 0 10 10 0 0 1 20 0M9 9a3 3 0 1 1 5 2l-2 2v1m0 3h.01',
  users:
    'M16 21v-2a5 5 0 0 0-5-5H7a5 5 0 0 0-5 5v2M13 7a4 4 0 1 1-8 0 4 4 0 0 1 8 0M18 4q6 3 0 7m1 4q3 1 3 6',
  wallet: 'M20 9V6H5a2 2 0 0 1 0-4h12v4M3 4v14a2 2 0 0 0 2 2h15v-4M21 10h-4a3 3 0 0 0 0 6h4z',
  log: 'M5 3h14v18l-3-2-4 2-4-2-3 2zM9 8h6m-6 5h6',
  cup: 'M6 3h12v5q0 8-6 8T6 8ZM6 5H2q0 7 5 7m11-7h4q0 7-5 7m-5 4v5m-5 0h10',
  news: 'M3 10v4h4l11 5V5L7 10ZM7 14l2 6h3l-1-4m10-6v4',
  next: 'M4 5l10 7-10 7zM19 5v14',
  close: 'M6 6l12 12M6 18 18 6',
  clock: 'M22 12a10 10 0 1 1-20 0 10 10 0 0 1 20 0M12 6v6l4 2',
  start: 'M6 4l13 8-13 8Z',
  trend: 'M3 19h18M3 15l6-6 4 4 8-9m-7 0h7v7',
  bag: 'M4 8h16l1 13H3ZM8 9V6a4 4 0 0 1 8 0v3M8 13h8',
  shield: 'M12 2 3 5v6q1 8 9 11 8-3 9-11V5Zm-4 9 3 3 5-6',
  skull: 'M7 17a8 8 0 1 1 10 0v4H7zM8 10l2 2m-2 0 2-2m4 0 2 2m-2 0 2-2m-4 6v2',
  smoke: 'M7 18a4 4 0 1 1-1-8 6 6 0 1 1 12 0 4 4 0 1 1-1 8ZM4 21h16',
  pulse: 'm13 2-9 12h6l-1 8 11-13h-8z',
  zoom: 'M3 9V3h6m6 0h6v6m0 6v6h-6M9 21H3v-6',
  stop: 'M5 5h14v14H5z',
  exit: 'M10 4H4v16h6m-1-8h12m-5-5 5 5-5 5',
}
</script>
<template>
  <svg
    viewBox="0 0 24 24"
    width="19"
    height="19"
    fill="none"
    stroke="currentColor"
    stroke-linecap="round"
    stroke-linejoin="round"
    stroke-width="1.9"
    aria-hidden="true"
  >
    <path :d="paths[name]" />
  </svg>
</template>
