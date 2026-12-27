<script setup lang="ts">
import { onBeforeUnmount, ref } from 'vue'
import { useConnection } from './connection'
import Play from './Play.vue'
import Icon from './Icon.vue'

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
  <Play v-if="v && map" :v="v" :map="map" :live="live" :send="send" :flash="flash" />
  <div v-else class="arrival">
    <form v-if="needsCode" class="join" @submit.prevent="enter(true)">
      <Icon name="hq" :size="84" />
      <h1>星野前哨</h1>
      <p>输入主机窗口中分配给你的席位码。</p>
      <input
        v-model="code"
        placeholder="8 位席位码"
        aria-label="席位码"
        maxlength="8"
        autocomplete="off"
        required
      />
      <small v-if="error">{{ error }}</small
      ><button class="primary" :disabled="joining">{{ joining ? '正在连接…' : '进入世界' }}</button>
    </form>
    <span v-else>正在连接前哨…</span>
  </div>
  <div class="toast" v-if="toast" role="status">{{ toast }}</div>
</template>
