<script setup lang="ts">
import { computed, ref, onMounted, onBeforeUnmount } from 'vue'
import { paintHorizon } from './horizon'
import type { AuthForm } from './connection'
import Icon from './Icon.vue'

const props = defineProps<{ joining: boolean; error: string; available: number; bind: boolean; closed?: boolean }>()
const emit = defineEmits<{ enter: [form: AuthForm]; clear: [] }>()
const sky = ref<HTMLCanvasElement>()
const register = ref(props.bind || location.pathname === '/register')
const username = ref('')
const password = ref('')
const confirm = ref('')
const reveal = ref(false)
const invalid = ref('')
const full = computed(() => !props.bind && (props.closed || props.available === 0))
let observer: ResizeObserver | undefined

function clear() {
  invalid.value = ''
  emit('clear')
}
function changeMode(next: boolean) {
  if (props.joining || props.bind || next === register.value) return
  clear()
  register.value = next
  password.value = confirm.value = ''
  reveal.value = false
  history.replaceState(null, '', next ? '/register' : '/login')
}
function submit() {
  if (props.joining || (register.value && full.value)) return
  clear()
  const name = username.value.trim()
  if (!name || !password.value) invalid.value = '请填写用户名和密码'
  else if (register.value && !/^[\p{L}\p{Nd}_-]{2,20}$/u.test(name)) {
    invalid.value = '用户名用 2 至 20 个汉字、字母、数字、下划线或短横线'
  } else if (register.value && (!password.value.trim() || [...password.value].length < 8 || [...password.value].length > 128)) {
    invalid.value = '密码需为 8 至 128 个字符，不能全为空格'
  } else if (register.value && password.value !== confirm.value) {
    invalid.value = '两次输入的密码不一致'
  } else {
    emit('enter', { mode: register.value ? 'register' : 'login', username: name, password: password.value })
  }
}
onMounted(() => {
  const canvas = sky.value!
  observer = new ResizeObserver(() => paintHorizon(canvas))
  observer.observe(canvas)
})
onBeforeUnmount(() => observer?.disconnect())
</script>

<template>
  <div class="arrival">
    <canvas class="horizon" ref="sky" aria-hidden="true"></canvas>
    <section class="gate">
      <div class="mark"><Icon name="hq" :size="66" /><h1>星野前哨</h1></div>
      <form :class="{ creating: register && !full }" @submit.prevent="submit" @input="clear" novalidate :aria-label="register ? '注册账号' : '账号登录'">
        <div class="modes" v-if="!bind">
          <button type="button" :aria-pressed="!register" :disabled="joining" @click="changeMode(false)">登录</button>
          <button type="button" :aria-pressed="register" :disabled="joining" @click="changeMode(true)">注册</button>
        </div>
        <p v-else class="binding">已找到原角色，注册账号即可保留进度。</p>
        <div class="fields" v-if="!register || !full">
          <label>
            <span>用户名</span>
            <input v-model="username" aria-label="用户名" name="username" autocomplete="username" autocapitalize="off"
              :spellcheck="false" :readonly="joining" :placeholder="register ? '用户名，2 至 20 个字符' : '请输入用户名'"
              required enterkeyhint="next" />
          </label>
          <div class="passwordField">
            <label for="password">密码</label>
            <div class="secret">
              <input id="password" v-model="password" aria-label="密码" name="password" :readonly="joining"
                :autocomplete="register ? 'new-password' : 'current-password'" :type="reveal ? 'text' : 'password'"
                :placeholder="register ? '8 至 128 位独立密码' : '请输入密码'" :enterkeyhint="register ? 'next' : 'go'" required />
              <button class="eye" type="button" :aria-label="reveal ? '隐藏密码' : '显示密码'" @click.prevent="reveal = !reveal">
                <svg width="22" height="18" viewBox="0 0 22 18" fill="none" stroke="currentColor" stroke-width="2" aria-hidden="true">
                  <path d="M2 10V7h2V5h3V3h8v2h3v2h2v4h-2v2h-3v2H7v-2H4v-2H2Z"/>
                  <path fill="currentColor" stroke="none" d="M9 6h4v1h1v4h-1v1H9v-1H8V7h1Z"/>
                  <path v-if="reveal" d="m3 1 16 16"/>
                </svg>
              </button>
            </div>
          </div>
          <label v-if="register">
            <span>确认密码</span>
            <input v-model="confirm" aria-label="确认密码" name="confirm" :readonly="joining" type="password"
              autocomplete="new-password" placeholder="再次输入密码" required enterkeyhint="go" />
          </label>
          <p v-if="invalid || error" role="alert">{{ invalid || error }}</p>
          <button class="primary" type="submit" :disabled="joining" :aria-label="register ? '注册并进入世界' : '登录并进入世界'">
            <span>{{ joining ? '连接中…' : register ? '注册并进入世界' : '登录并进入世界' }}</span>
            <i aria-hidden="true"></i>
          </button>
        </div>
        <div class="fields" v-else>
          <p v-if="closed">管理员已暂停注册，已有账号可直接登录。</p>
          <p v-else>四位指挥官均已注册。已有账号可以换设备登录，接着上次的进度玩。</p>
          <button class="primary" type="button" @click="changeMode(false)">返回登录</button>
        </div>
        <div class="capacity" v-if="!bind && (!register || !full)">
          <span class="signals" aria-hidden="true"><i v-for="n in 4" :key="n" :class="{ free: !closed && n <= available }"></i></span>
          {{ closed ? '管理员已暂停注册' : full ? '四人世界已满，可用已有账号登录' : '四人世界　还可注册 ' + available + ' 人' }}
        </div>
      </form>
    </section>
  </div>
</template>

<style scoped>
.arrival {
  overflow: auto;
  align-items: safe center;
  padding: 20px 14px;
  overscroll-behavior: contain;
}
.horizon {
  position: fixed;
  width: 100%;
  height: 100%;
  inset: 0;
  pointer-events: none;
}
.gate {
  width: min(370px, 100%);
  min-width: 0;
  position: relative;
}
.mark {
  display: flex;
  align-items: center;
  justify-content: center;
  gap: 14px;
  margin: 0 0 23px;
  filter: drop-shadow(0 4px 0 #0b1b2b);
}
h1 {
  font-size: clamp(30px, 9vw, 42px);
  letter-spacing: .095em;
  font-weight: 900;
  color: #fff4d7;
  -webkit-text-stroke: 5px #102335;
  paint-order: stroke fill;
}
form {
  background: #102635fa;
  border: 2px solid #658493;
  box-shadow: 0 0 0 3px #0b1926, 0 6px 0 2px #0b1926, 0 20px 38px #08121f66;
  border-radius: 4px;
  overflow: hidden;
}
.modes {
  display: grid;
  grid-template-columns: 1fr 1fr;
  background: #0a1c2b;
}
.modes button {
  font-size: 17px;
  font-weight: 700;
  min-height: 54px;
  color: #9db7c3;
  letter-spacing: .12em;
  border-bottom: 2px solid #385569;
}
.modes button[aria-pressed=true] {
  background: #203e50;
  color: var(--gold);
  border-color: var(--gold);
  box-shadow: inset 0 -1px var(--gold);
}
.modes button[aria-pressed=true]::before {
  content: '';
  width: 7px;
  height: 7px;
  background: var(--gold);
  transform: rotate(45deg);
}
.fields {
  display: grid;
  gap: 16px;
  padding: 23px 28px 20px;
}
label, .passwordField {
  min-width: 0;
  margin: 0;
  display: grid;
  gap: 7px;
  font-weight: 600;
  font-size: 14px;
  color: #d0e3ea;
}
input {
  width: 100%;
  min-height: 46px;
  background: #091c2a;
  font-size: 16px;
  font-weight: 400;
  color: #f1faf8;
  padding-inline: 13px;
}
input::placeholder {
  color: #829eae;
  font-size: 14px;
}
input:focus-visible {
  outline: 2px solid var(--mint);
  outline-offset: -2px;
}
.secret {
  position: relative;
  min-width: 0;
}
.secret input {
  padding-right: 46px;
}
.eye {
  position: absolute;
  right: 1px;
  top: 1px;
  padding: 0;
  color: var(--dim);
}
.fields .primary {
  min-height: 48px;
  font-size: 16px;
  margin-top: 6px;
  gap: 12px;
}
.primary i {
  width: 3px;
  height: 3px;
  background: currentColor;
  box-shadow: -3px -3px, -3px 3px, -6px -6px, -6px 6px;
}
.primary:focus-visible {
  outline-color: #402b13;
  outline-offset: -5px;
}
.fields p {
  padding: 0;
}
.binding {
  padding: 18px 20px 0;
  color: var(--mint);
  text-align: center;
}
p[role=alert] {
  color: #ffb499;
}
.capacity, .signals {
  display: flex;
  align-items: center;
  justify-content: center;
  gap: 10px;
}
.capacity {
  color: var(--dim);
  font-size: 13px;
  padding: 0 12px 21px;
}
.signals { gap: 3px; }
.signals i {
  width: 6px;
  height: 10px;
  background: #405968;
}
.signals .free { background: var(--mint); }
@media (max-width: 425px) {
  .fields { padding: 18px 18px 16px; }
  .mark { gap: 8px; margin-bottom: 14px; }
  .mark .ico { width: 52px !important; height: 52px !important; }
}
@media (max-height: 610px) {
  .arrival { padding: 10px; }
  .mark { gap: 8px; margin-bottom: 10px; }
  .mark .ico { width: 40px !important; height: 40px !important; }
  h1 { font-size: 27px; }
  .modes button { min-height: 44px; }
  .fields { padding: 14px 18px; gap: 10px; }
  label, .passwordField { gap: 4px; }
  .fields .primary { margin: 0; min-height: 44px; }
  .capacity { padding-bottom: 12px; }
}
@media (max-height: 430px) {
  .fields { padding: 10px 14px; gap: 7px; }
  .fields > label, .passwordField { grid-template-columns: 65px minmax(0, 1fr); align-items: center; }
  input { min-height: 44px; padding: 6px 9px; }
  .eye { top: 0; }
  .capacity { display: none; }
}
@media (max-height: 340px) {
  .mark { display: none; }
}
@media (max-height: 255px) {
  .arrival { padding: 6px; }
  .gate { width: min(440px, 100%); }
  form { display: grid; grid-template-columns: 56px minmax(0, 1fr); }
  .modes { grid-template-columns: 1fr; }
  .modes button { padding: 0; font-size: 14px; letter-spacing: 0; }
  .modes button[aria-pressed=true]::before, label span { display: none; }
  .fields > label, .passwordField { display: block; }
  .passwordField label { display: none; }
  .fields { padding: 5px; gap: 4px; }
  .fields p, .binding { font-size: 12px; line-height: 1.2; }
  .binding { padding: 4px; }
  .fields .primary { font-size: 14px; }
  .creating {
    padding: 4px;
    gap: 3px 5px;
    grid-template-rows: repeat(3, 44px);
  }
  .creating .fields, .creating .modes { display: contents; }
  .creating .fields > label, .creating .passwordField { grid-column: 2; }
  .creating .modes button { grid-column: 1; }
  .creating .modes button:first-child { grid-row: 1; }
  .creating .modes button:last-child { grid-row: 2; }
  .creating .fields .primary { grid-area: 3 / 1; }
  .creating .primary i { display: none; }
  .creating .primary span { position: absolute; clip-path: inset(100%); }
  .creating .primary::after { content: '进入'; white-space: nowrap; }
  .creating .binding { grid-area: 1 / 1 / span 2; }
  .creating p[role=alert] { grid-area: 4 / 1 / auto / span 2; }
}
</style>
