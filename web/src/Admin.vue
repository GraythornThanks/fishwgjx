<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, onMounted, ref } from 'vue'
import Mascot from './Mascot.vue'
type Row = {
  Seat: number
  Username: string
  Commander: string
  Online: boolean
  Pending: boolean
  Disabled: boolean
  Legacy: boolean
  Sessions: number
  LastLogin: number
  Revision: number
}
type List = { Accounts: Row[]; Closed: boolean }
type Session = { configured: boolean; authenticated: boolean }

const dialog = ref<HTMLDialogElement>()
const mode = ref<'loading' | 'setup' | 'login' | 'list'>('loading')
const list = ref<List>()
const selected = ref<Row>()
const username = ref('')
const adminName = ref('admin')
const password = ref('')
const confirm = ref('')
const current = ref('')
const busy = ref(false)
const problem = ref('')
const success = ref('')
const colors = ['#c5c5c5', '#aeaeae', '#b7b7b7', '#ffffff']
const occupied = computed(() => list.value?.Accounts.filter((a) => a.Username || a.Legacy).length)
const online = computed(() => list.value?.Accounts.filter((a) => a.Online).length)
const actions = {
  manage: '管理账号',
  create: '创建账号',
  bind: '绑定账号',
  rename: '修改用户名',
  reset: '重置密码',
  revoke: '强制下线',
  disable: '停用账号',
  enable: '恢复账号',
  password: '修改管理密码',
  registration: '注册设置',
}
type Action = keyof typeof actions
const action = ref<Action>('manage')
const title = computed(() =>
  action.value === 'registration' ? (list.value?.Closed ? '开放注册' : '暂停注册') : actions[action.value],
)
const destructive = computed(() => ['revoke', 'disable'].includes(action.value))
const notices = computed(() => ({
  create: '创建后会为玩家保留此位置。首次登录时自动接替人机，起始资金为 $10,000。',
  bind: '保留原位置与账户记录。绑定成功后，原浏览器需要使用新账号登录。',
  rename: '仅修改登录名，位置和账户记录不变。所有设备都需重新登录。',
  reset: '所有设备都需使用新密码登录。账号的停用状态不会改变。',
  revoke: '立即结束该账号的所有登录会话。玩家可用原密码重新登录。',
  disable: '立即退出所有设备，阻止再次登录。位置和进度会保留，仍占用一个位置。',
  enable: '允许玩家使用现有用户名和密码重新登录，继续原有进度。',
  password: '修改后，其他设备上的管理员需要重新登录。',
  registration: list.value?.Closed
    ? '允许玩家自行注册剩余的空位。'
    : '暂停玩家自行注册。已有账号仍可登录，管理员仍可创建账号。',
  manage: '',
}))
let interval: number
let messageTimer: number

function status(row: Row) {
  if (row.Disabled) return '已停用'
  if (row.Legacy) return '待绑定'
  if (!row.Username) return '人机补位'
  if (row.Pending) return '待登录'
  return row.Online ? '在线' : '离线'
}
function lastLogin(row: Row) {
  if (!row.LastLogin) return row.Pending ? '尚未登录' : '暂无记录'
  return new Date(row.LastLogin * 1000).toLocaleString('zh-CN', {
    month: '2-digit',
    day: '2-digit',
    hour: '2-digit',
    minute: '2-digit',
    hour12: false,
  })
}
function clearInputs() {
  username.value = password.value = current.value = confirm.value = problem.value = ''
}
function dismiss() {
  dialog.value?.close()
  selected.value = undefined
  clearInputs()
}
function signedOut() {
  dismiss()
  list.value = undefined
  success.value = ''
  mode.value = 'login'
}
function notify(message: string) {
  clearTimeout(messageTimer)
  success.value = message
  messageTimer = window.setTimeout(() => (success.value = ''), 3500)
}
async function api<T>(path: string, body?: object): Promise<T> {
  const response = await fetch('/api/admin/' + path, {
    headers: { 'X-WGJX-Admin': '1', 'Content-Type': 'application/json' },
    method: body ? 'POST' : 'GET',
    body: JSON.stringify(body),
    cache: 'no-store',
    signal: AbortSignal.timeout(12000),
  })
  const result = await response.json()
  if (!response.ok) {
    if (response.status === 401 && path !== 'login' && path !== 'password') signedOut()
    if (response.status === 409 && path === 'setup') signedOut()
    throw new Error(result.error || '操作未完成')
  }
  return result
}
async function run(job: () => Promise<void>) {
  if (busy.value) return
  busy.value = true
  problem.value = ''
  try {
    await job()
  } catch (err) {
    problem.value =
      err instanceof Error && err.constructor === Error ? err.message : '无法连接管理服务，请检查连接后重试'
  } finally {
    busy.value = false
  }
}
async function refresh() {
  list.value = await api<List>('accounts')
  mode.value = 'list'
}
function initialize() {
  run(async () => {
    const session = await api<Session>('session')
    if (session.authenticated) await refresh()
    else mode.value = session.configured ? 'login' : 'setup'
  })
}
function authenticate() {
  run(async () => {
    if (mode.value === 'setup' && !matchingPasswords()) return
    await api(mode.value, { Username: adminName.value.trim(), Password: password.value })
    clearInputs()
    mode.value = 'login'
    await refresh()
  })
}
function logout() {
  run(async () => {
    await api('logout', {})
    signedOut()
  })
}
function show(next: Action, row?: Row) {
  clearInputs()
  success.value = ''
  action.value = next
  selected.value = row
  username.value = row?.Username ?? ''
  const el = dialog.value!
  if (!el.open) el.showModal()
  nextTick(() => el.querySelector('input')?.focus())
}
function matchingPasswords() {
  if (confirm.value === password.value) return true
  problem.value = '两次输入的密码不一致'
  return false
}
function save() {
  run(async () => {
    const operation = action.value
    const label = title.value
    const row = selected.value
    if (['create', 'bind', 'reset', 'password'].includes(operation) && !matchingPasswords()) return
    if (operation === 'password') {
      await api('password', { Current: current.value, Password: password.value })
    } else {
      list.value = await api<List>('accounts', {
        Action: operation,
        Seat: row?.Seat,
        Revision: row?.Revision,
        Closed: operation === 'registration' ? !list.value?.Closed : undefined,
        Username: username.value.trim(),
        Password: password.value,
      })
    }
    dismiss()
    notify(label + '成功')
  })
}
onMounted(() => {
  document.title = '账号管理 · 这次真存定期了'
  initialize()
  interval = window.setInterval(() => {
    if (!document.hidden && !dialog.value?.open && mode.value === 'list' && !problem.value) run(refresh)
  }, 15000)
})
onBeforeUnmount(() => {
  clearInterval(interval)
  clearTimeout(messageTimer)
})
</script>

<template>
  <div class="console">
    <section v-if="mode !== 'list'" class="gate panel">
      <div class="identity">
        <img src="/mark.svg" width="56" alt="" />
        <div>
          <b>这次真存定期了</b>
          <h1>{{ mode === 'setup' ? '设置管理密码' : '管理员登录' }}</h1>
        </div>
      </div>
      <form v-if="mode !== 'loading'" @submit.prevent="authenticate" @input="problem = ''">
        <p v-if="mode === 'setup'">首次使用，请为 admin 设置独立密码。管理员不占用玩家名额。</p>
        <label
          >管理员账号<input
            v-model="adminName"
            name="username"
            autocomplete="username"
            required
            :readonly="mode === 'setup' || busy"
        /></label>
        <label
          >管理密码
          <input
            v-model="password"
            type="password"
            name="password"
            required
            :readonly="busy"
            :autocomplete="mode === 'setup' ? 'new-password' : 'current-password'"
            :placeholder="mode === 'setup' ? '12 至 128 个字符' : '请输入管理密码'"
          />
        </label>
        <label v-if="mode === 'setup'"
          >确认管理密码
          <input
            v-model="confirm"
            type="password"
            required
            :readonly="busy"
            autocomplete="new-password"
            placeholder="再次输入管理密码"
          />
        </label>
        <p v-if="problem" role="alert">{{ problem }}</p>
        <button class="primary" :disabled="busy">
          {{ busy ? '连接中…' : mode === 'setup' ? '设置并进入管理页' : '进入管理页' }}
        </button>
      </form>
      <template v-else>
        <p role="status">{{ problem || '正在连接管理服务…' }}</p>
        <button v-if="problem" class="primary" @click="initialize">重试</button>
      </template>
    </section>

    <section v-else-if="list" class="panel roster">
      <div class="heading">
        <div class="identity">
          <img src="/mark.svg" width="52" alt="" />
          <div>
            <b>这次真存定期了 · admin</b>
            <h1>账号管理</h1>
          </div>
        </div>
        <div class="tools">
          <button
            :disabled="busy"
            @click="
              run(async () => {
                await refresh()
                notify('列表已刷新')
              })
            "
          >
            刷新
          </button>
          <button :disabled="busy" @click="show('password')">修改管理密码</button>
          <button :disabled="busy" @click="logout">退出管理</button>
        </div>
      </div>
      <div class="summary">
        <div>
          已分配 <strong>{{ occupied }} / {{ list.Accounts.length }}</strong
          >　在线 <em>{{ online }}</em>
        </div>
        <button class="outlined" :disabled="busy" @click="show('registration')">
          {{ list.Closed ? '开放注册' : '暂停注册' }}
        </button>
      </div>
      <div class="columns" aria-hidden="true">
        <span>位置</span><span>用户名</span><span>状态</span><span>上次登录</span><span>操作</span>
      </div>
      <div
        v-for="row in list.Accounts"
        :key="row.Seat"
        class="account"
        :style="{ '--accent': colors[(row.Seat - 1) % 4] }"
      >
        <div class="commander">
          <Mascot :seat="(row.Seat - 1) % 4" width="40" height="40" />
          <b>{{ row.Seat }} · {{ row.Commander }}</b>
        </div>
        <div class="name">{{ row.Username || (row.Legacy ? '旧位置' : '未分配') }}</div>
        <div
          class="state"
          :class="{
            online: row.Online,
            off: row.Disabled,
            pending: (row.Pending && !row.Disabled) || row.Legacy,
          }"
        >
          {{ status(row) }}
        </div>
        <div class="last-login">{{ !row.Username ? '—' : lastLogin(row) }}</div>
        <button
          class="outlined"
          :disabled="busy"
          @click="show(row.Username ? 'manage' : row.Legacy ? 'bind' : 'create', row)"
        >
          {{ row.Username ? '管理' : row.Legacy ? '绑定账号' : '创建账号' }}
        </button>
      </div>
      <div class="foot" aria-live="polite">
        <span v-if="problem && !dialog?.open" role="alert">{{ problem }}</span>
        <em v-else-if="success">{{ success }}</em>
        <span v-else>{{ list.Closed ? '玩家注册已暂停' : '玩家注册已开放' }}　·　每 15 秒刷新</span>
      </div>
    </section>

    <dialog ref="dialog" class="panel" aria-labelledby="dialog-title" @cancel.prevent="!busy && dismiss()">
      <h2 id="dialog-title">{{ title }}</h2>
      <div v-if="selected" class="target">
        <b>{{ selected.Username || selected.Commander }}</b>
        <small v-if="selected.Username"
          >{{ selected.Commander }} · {{ status(selected) }} · {{ selected.Sessions }} 个有效会话</small
        >
      </div>
      <div v-if="action === 'manage' && selected" class="choices">
        <button class="outlined" @click="show('rename', selected)">修改用户名</button>
        <button class="outlined" @click="show('reset', selected)">重置密码</button>
        <button class="outlined" :disabled="!selected.Sessions" @click="show('revoke', selected)">
          强制下线
        </button>
        <button
          class="outlined"
          :class="{ danger: !selected.Disabled }"
          @click="show(selected.Disabled ? 'enable' : 'disable', selected)"
        >
          {{ selected.Disabled ? '恢复账号' : '停用账号' }}
        </button>
        <button class="close" @click="dismiss">关闭</button>
      </div>
      <form v-else @submit.prevent="save" @input="problem = ''">
        <p>{{ notices[action] }}</p>
        <label v-if="['create', 'bind', 'rename'].includes(action)"
          >用户名
          <input
            v-model="username"
            autocomplete="off"
            :readonly="busy"
            required
            spellcheck="false"
            placeholder="2 至 20 个字符"
          />
        </label>
        <label v-if="action === 'password'"
          >当前管理密码
          <input
            v-model="current"
            type="password"
            autocomplete="current-password"
            :readonly="busy"
            required
          />
        </label>
        <template v-if="['create', 'bind', 'reset', 'password'].includes(action)">
          <label
            >新密码
            <input
              v-model="password"
              type="password"
              autocomplete="new-password"
              required
              :readonly="busy"
              :placeholder="action === 'password' ? '12 至 128 个字符' : '8 至 128 个字符'"
            />
          </label>
          <label
            >确认新密码
            <input
              v-model="confirm"
              type="password"
              autocomplete="new-password"
              required
              :readonly="busy"
              placeholder="再次输入新密码"
            />
          </label>
        </template>
        <p v-if="problem" role="alert">{{ problem }}</p>
        <div class="buttons">
          <button type="button" :disabled="busy" @click="dismiss">取消</button>
          <button :class="destructive ? 'warning' : 'primary'" :disabled="busy">
            {{ busy ? '保存中…' : '确认' + title }}
          </button>
        </div>
      </form>
    </dialog>
  </div>
</template>

<style scoped>
.console {
  background: #eeeeee;
  color: #eeeeee;
  --dim: #c6c6c6;
  --edge: #666666;
  --gold: #ffffff;
  --mint: #f3f3f3;
  position: fixed;
  inset: 0;
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  place-items: safe center;
  overflow: auto;
  padding: 26px 16px;
  isolation: isolate;
}
.primary {
  background: var(--gold);
  color: #323232;
  font-weight: bold;
  border-radius: 4px;
}
button {
  min-height: 44px;
  padding: 0 12px;
}
button:hover:enabled {
  filter: brightness(1.2);
}
small {
  color: var(--dim);
}
.panel {
  background: #242424;
  color: #eeeeee;
  border: 2px solid #7e7e7e;
  border-radius: 4px;
  box-shadow:
    0 0 0 3px #171717,
    0 6px 0 2px #171717,
    0 20px 38px #11111166;
}
.gate,
dialog {
  width: min(400px, 100%);
  padding: clamp(18px, 4vw, 28px);
}
.identity,
.heading,
.tools,
.summary,
.buttons,
.commander {
  display: flex;
  align-items: center;
}
.identity {
  gap: 16px;
}
.identity b {
  color: var(--gold);
  font-size: 13px;
  letter-spacing: 0.16em;
}
h1 {
  color: #f4f4f4;
  font-size: 25px;
  letter-spacing: 0.05em;
}
.gate .identity {
  padding-bottom: 18px;
  border-bottom: 1px solid var(--edge);
}
.gate p {
  padding: 15px 0 0;
}
.gate button {
  width: 100%;
  margin-top: 22px;
  font-size: 16px;
}
label {
  display: grid;
  gap: 6px;
  margin: 15px 0 0;
  font-size: 14px;
}
input {
  background: #1d1d1d;
  color: white;
  border: 1px solid #616161;
  width: 100%;
  height: 44px;
  padding: 8px 12px;
  font-size: 16px;
}
input::placeholder {
  color: #9f9f9f;
}
[role='alert'] {
  color: #ffffff;
}
.roster {
  width: min(960px, 100%);
}
.heading,
.summary {
  justify-content: space-between;
  gap: 10px;
  padding: 18px 24px;
}
.tools {
  color: #d3d3d3;
  font-size: 14px;
}
.summary {
  background: #343434;
  padding-block: 9px;
}
.summary strong,
.summary em {
  margin-left: 6px;
  font:
    bold 18px ui-monospace,
    monospace;
}
.summary strong {
  color: var(--gold);
}
.outlined {
  background: #404040;
  border: 1px solid #616161;
  border-radius: 3px;
  box-shadow: inset 0 -2px #272727;
  font-weight: 600;
}
.summary button {
  font-size: 14px;
}
.columns,
.account {
  display: grid;
  grid-template-columns: 1.15fr 1.55fr 0.85fr 1.12fr 98px;
  align-items: center;
  gap: 12px;
  padding: 0 24px;
}
.columns {
  min-height: 42px;
  font-size: 13px;
  color: var(--dim);
  background: #1e1e1e;
}
.columns span:last-child {
  text-align: center;
}
.account {
  min-height: 62px;
  padding-block: 10px;
  border-top: 1px solid #464646;
}
.account:hover {
  background: #303030;
}
.account button {
  font-size: 14px;
}
.commander {
  gap: 12px;
  color: var(--accent);
}
.commander b,
.name,
.target b {
  overflow-wrap: anywhere;
  user-select: text;
}
.name {
  font-size: 16px;
}
.state,
.last-login {
  color: var(--dim);
  font-size: 14px;
  font-variant-numeric: tabular-nums;
}
.state::before {
  content: '';
  display: inline-block;
  width: 7px;
  height: 7px;
  background: currentColor;
  margin: 0 8px 2px 0;
}
.online {
  color: var(--mint);
}
.off,
.danger {
  color: #ffffff;
}
.pending {
  color: var(--gold);
}
.foot {
  font-size: 13px;
  padding: 13px 24px;
  color: var(--dim);
  min-height: 48px;
  border-top: 1px solid var(--edge);
}
dialog {
  max-width: calc(100% - 28px);
  max-height: calc(100dvh - 36px);
  overflow: auto;
}
dialog::backdrop {
  background: #131313c4;
}
dialog h2 {
  color: #f4f4f4;
  font-size: 21px;
}
dialog p {
  padding: 14px 0 0;
}
.target {
  display: grid;
  gap: 6px;
  margin-top: 14px;
}
.target b {
  font-size: 17px;
  color: var(--gold);
}
.choices {
  display: grid;
  grid-template-columns: 1fr 1fr;
  gap: 12px;
  margin-top: 20px;
}
.close {
  grid-column: 1 / -1;
}
.buttons {
  margin-top: 22px;
  justify-content: flex-end;
  gap: 12px;
}
.buttons button {
  min-width: 84px;
}
.warning {
  background: #5a5a5a;
  color: white;
  border: 1px solid #ffffff;
  font-weight: 700;
}
.warning:hover:enabled {
  background: #666666;
}
@media (max-width: 720px) {
  .heading {
    align-items: start;
    flex-direction: column;
    padding: 14px 14px 0;
    gap: 6px;
  }
  .tools {
    justify-content: space-between;
    width: 100%;
    border-top: 1px solid var(--edge);
  }
  .tools button {
    padding: 0 5px;
  }
  .summary,
  .account,
  .foot {
    padding-inline: 14px;
  }
  .summary {
    font-size: 14px;
  }
  .summary strong,
  .summary em {
    font-size: 16px;
    margin-left: 0;
  }
  .columns {
    display: none;
  }
  .account {
    grid-template-columns: minmax(68px, 0.9fr) minmax(0, 1.6fr) 84px;
    grid-template-areas: 'commander name action' 'state login action';
    gap: 6px 12px;
    font-size: 14px;
  }
  .account button {
    grid-area: action;
    padding: 0 4px;
  }
  .commander {
    grid-area: commander;
    gap: 6px;
  }
  .commander svg {
    width: 28px;
    height: 28px;
  }
  .name {
    grid-area: name;
    font-size: 15px;
  }
  .state {
    grid-area: state;
  }
  .last-login {
    grid-area: login;
  }
  .state,
  .last-login {
    font-size: 12px;
  }
}
@media (max-width: 380px) {
  .console {
    background: #eeeeee;
    color: #eeeeee;
    --dim: #c6c6c6;
    --edge: #666666;
    --gold: #ffffff;
    --mint: #f3f3f3;
    padding: 16px 10px;
  }
  .summary,
  .account,
  .foot {
    padding-inline: 9px;
  }
  .account {
    column-gap: 6px;
    grid-template-columns: 66px minmax(0, 1fr) 74px;
  }
  .summary button {
    padding: 0 6px;
  }
}
</style>
