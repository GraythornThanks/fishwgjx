<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { request, RequestError, type Session } from './market'
import Mascot from './Mascot.vue'
const info = ref<Session>()
const username = ref('')
const password = ref('')
const confirm = ref('')
const busy = ref(false)
const register = ref(location.pathname === '/register')
const error = ref('')
onMounted(async () => {
  try {
    info.value = await request<Session>('session')
    if (info.value.username) location.replace('/')
    if (info.value.bind) register.value = true
  } catch {
    error.value = '暂时无法连接，请刷新重试'
  }
})
function toggle() {
  register.value = !register.value
  password.value = confirm.value = error.value = ''
  history.replaceState(null, '', register.value ? '/register' : '/login')
}
async function submit() {
  if (busy.value) return
  if (register.value && password.value !== confirm.value) {
    error.value = '两次输入的密码不一致'
    return
  }
  error.value = ''
  busy.value = true
  try {
    await request(register.value ? 'register' : 'login', {
      username: username.value.trim(),
      password: password.value,
    })
    location.replace('/')
  } catch (err) {
    error.value = err instanceof RequestError ? err.message : '连接失败，请重试'
  } finally {
    busy.value = false
  }
}
</script>
<template>
  <div class="auth">
    <form class="sheet" @submit.prevent="submit" @input="error = ''">
      <div class="lineup"><Mascot v-for="i in 4" :seat="i - 1" :key="i" /></div>
      <h1>{{ info?.bind ? '绑定旧账号' : register ? '注册联机账号' : '登录联机' }}</h1>
      <p>{{ info?.bind ? '原有位置会为你保留。' : '这次真存定期了 · 最多 8 人，空位由人机补齐' }}</p>
      <p v-if="register && !info?.bind && (info?.closed || info?.available === 0)">
        {{ info.closed ? '管理员已暂停注册。' : '8 个工位已满，请使用已有账号登录。' }}
      </p>
      <template v-else>
        <label
          >用户名<input
            v-model="username"
            autocomplete="username"
            :spellcheck="false"
            required
            placeholder="2 至 20 个字符"
        /></label>
        <label
          >密码<input
            v-model="password"
            type="password"
            :autocomplete="register ? 'new-password' : 'current-password'"
            required
            placeholder="8 至 128 个字符"
        /></label>
        <label v-if="register"
          >确认密码<input
            v-model="confirm"
            type="password"
            autocomplete="new-password"
            required
            placeholder="再次输入密码"
        /></label>
        <p v-if="error" role="alert">{{ error }}</p>
        <button class="action" :disabled="busy">{{ register ? '注册并进入' : '登录并进入' }}</button>
      </template>
      <div class="auth-links">
        <button type="button" class="text-button" @click="toggle" v-if="!info?.bind">
          {{ register ? '已有账号，登录' : '注册账号' }}
        </button>
        <a v-if="info?.adminURL" :href="info.adminURL">管理员登录</a>
        <a href="/">返回工厂</a>
      </div>
    </form>
  </div>
</template>
