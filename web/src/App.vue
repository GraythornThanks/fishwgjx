<script setup lang="ts">
import { onBeforeUnmount, ref } from 'vue'
import { useConnection } from './connection'
import Play from './Play.vue'
import Arrival from './Arrival.vue'

const toast = ref('')
let timer: number
const flash = (msg: string) => {
  clearTimeout(timer)
  toast.value = msg
  if (!msg) return
  timer = window.setTimeout(() => (toast.value = ''), 2800)
}
const { v, map, live, code, error, needsCode, joining, enter, send } = useConnection(flash)
onBeforeUnmount(() => clearTimeout(timer))
</script>
<template>
  <Play v-if="v && map" :v="v" :map="map" :live="live" :send="send" :flash="flash" :notice="toast" />
  <Arrival v-else-if="needsCode" v-model="code" :error="error" :joining="joining" @enter="enter(true)" />
  <div class="arrival" role="status" v-else>正在连接前哨…</div>
</template>
