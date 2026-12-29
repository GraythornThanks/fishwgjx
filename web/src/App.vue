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
const { v, map, live, account, error, needsLogin, joining, enter, logout, send } = useConnection(flash)
onBeforeUnmount(() => clearTimeout(timer))
</script>
<template>
  <Play v-if="v && map" :v="v" :map="map" :live="live" :send="send" :flash="flash"
    :notice="toast" :username="account.username" @logout="logout" />
  <Arrival v-else-if="needsLogin" :available="account.available" :bind="account.bind" :closed="account.closed" :error="error"
    :joining="joining" @enter="enter" @clear="error = ''" />
  <div class="arrival" role="status" v-else>正在连接前哨…</div>
</template>
