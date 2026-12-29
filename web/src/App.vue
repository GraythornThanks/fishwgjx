<script setup lang="ts">
import { computed, ref, shallowRef, onMounted, onBeforeUnmount, nextTick } from 'vue'
import { delta, gold, price, qty, request, RequestError, usd, type Desk, type Session } from './market'
import Trade from './Trade.vue'
import AssetIcon from './AssetIcon.vue'
import Glyph from './Glyph.vue'
import Mascot from './Mascot.vue'
import QuoteChart from './QuoteChart.vue'

const desk = shallowRef<Desk>()
const asset = ref(0)
const busy = ref(false)
const offline = ref(false)
const toast = ref('')
const seconds = ref(0)
const modal = ref<HTMLDialogElement>()
const sheets = { help: '玩法规则', wallet: '我的持仓', log: '成交记录', cup: '比赛成绩' }
type Sheet = keyof typeof sheets
const sheet = ref<Sheet>('help')
const isPractice = ref(true)
const signedIn = ref(false)
const q = computed(() => desk.value!.Quotes.at(-1)!)
const prior = computed(() => desk.value!.Quotes.at(-2)!)
const countdown = computed(() =>
  seconds.value < 60
    ? seconds.value + 's'
    : Math.floor(seconds.value / 60) + ':' + String(seconds.value % 60).padStart(2, '0'),
)
const confirmed = computed(() => desk.value!.Seats.filter((s) => s.Confirmed).length)
const humans = computed(() => desk.value!.Seats.filter((s) => !s.Bot).length)
const selected = computed(() => desk.value!.Assets[asset.value])
const leader = computed(() => Math.max(...desk.value!.Seats.map((s) => s.Score)))
const quantities = computed(() => desk.value!.Wallet.Held.flatMap((n, i) => (n ? [i] : [])))
const podium = computed(() =>
  desk.value!.Seats.map((p, i) => ({ ...p, id: i })).sort((a, b) => b.Score - a.Score),
)
let timeout: number,
  messageTimer: number,
  timer: number,
  due = 0,
  generation = 0
function say(message: string) {
  toast.value = message
  clearTimeout(messageTimer)
  messageTimer = window.setTimeout(() => {
    toast.value = ''
  }, 2900)
}
function show(value: Sheet) {
  sheet.value = value
  if (!modal.value?.open) modal.value?.showModal()
}
function openHolding(id: number) {
  asset.value = id
  modal.value?.close()
}
function changeClock() {
  seconds.value = Math.ceil(Math.max(0, due - performance.now()) / 1000)
}
function schedule() {
  clearTimeout(timeout)
  if (document.hidden) return
  const left = due ? Math.max(160, due - performance.now() + 65) : Infinity
  const delay = offline.value ? 3500 : isPractice.value ? left : Math.min(3000, left)
  if (Number.isFinite(delay)) timeout = window.setTimeout(() => refresh(), delay)
}
function update(data: Desk) {
  const prev = desk.value
  desk.value = data
  offline.value = false
  due = data.Remaining ? performance.now() + data.Remaining : 0
  changeClock()
  if (data.Phase === 'done' && prev?.Phase !== 'done') nextTick(() => show('cup'))
  if (prev && (data.Round !== prev.Round || data.Number !== prev.Number)) {
    modal.value?.close()
    say('第 ' + data.Round + ' 局开盘，本金已重置')
  }
  if (data.Phase === 'break' && prev?.Phase !== 'break') nextTick(() => show('cup'))
}
function failed(e: unknown) {
  if (e instanceof RequestError && e.status === 401) {
    location.replace('/login')
    return
  }
  offline.value = true
  say(e instanceof RequestError ? e.message : '连接中断，正在重试')
}
async function refresh(full = false) {
  if (busy.value) return
  const gen = ++generation
  try {
    const since = full ? '' : desk.value?.Tag
    const data = await request<Desk | undefined>(
      isPractice.value ? 'demo' : 'state' + (since ? '?since=' + since : ''),
    )
    if (gen !== generation) return
    if (data) update(data)
    else offline.value = false
  } catch (e) {
    if (gen === generation) failed(e)
  } finally {
    if (gen === generation) schedule()
  }
}
async function order(kind: string, extra: object = {}) {
  if (busy.value || !desk.value) return
  const d = desk.value
  busy.value = true
  clearTimeout(timeout)
  generation++
  try {
    const data = await request<Desk>(d.Demo ? 'demo' : 'order', {
      Kind: kind,
      Seat: d.Me + 1,
      Number: d.Number,
      Round: d.Round,
      Step: d.Step,
      Seq: d.Wallet.Seq + 1,
      ...extra,
    })
    update(data)
    if (kind === 'trade') {
      const fill = data.Wallet.Fills![0]
      say(
        (fill.Side === 'buy' ? '已买入' : '已卖出') +
          qty(fill.Units, fill.Asset) +
          ' · ' +
          data.Assets[fill.Asset].Name,
      )
    }
  } catch (e) {
    if (e instanceof RequestError) say(e.message)
    else say('未收到成交回执，请核对记录')
    busy.value = false
    refresh(true)
    return
  } finally {
    busy.value = false
  }
  schedule()
}
async function logout() {
  if (busy.value) return
  try {
    await request('logout', {})
    location.replace('/login')
  } catch {
    say('退出失败，请重试')
  }
}
function visible() {
  if (document.hidden) {
    clearTimeout(timeout)
    clearInterval(timer)
  } else {
    clearInterval(timer)
    timer = window.setInterval(changeClock, 1000)
    refresh(true)
  }
}
async function openDesk() {
  try {
    signedIn.value = !!(await request<Session>('session')).username
    isPractice.value = !signedIn.value || location.pathname === '/practice'
    await refresh(true)
  } catch (e) {
    failed(e)
    timeout = window.setTimeout(openDesk, 3500)
  }
}
onMounted(() => {
  openDesk()
  timer = window.setInterval(changeClock, 1000)
  document.addEventListener('visibilitychange', visible)
})
onBeforeUnmount(() => {
  clearTimeout(timeout)
  clearTimeout(messageTimer)
  clearInterval(timer)
  document.removeEventListener('visibilitychange', visible)
})
</script>

<template>
  <main class="game">
    <header class="mast">
      <div class="wordmark">
        <img src="/mark.svg" width="43" height="43" alt="" />
        <h1>这次真存定期了</h1>
      </div>
      <div class="nav">
        <button :disabled="!desk" @click="show('help')"><Glyph name="help" />规则</button>
        <a v-if="!signedIn" href="/login" class="login"><Glyph name="users" />登录联机</a>
        <template v-else>
          <a :href="isPractice ? '/' : '/practice'" class="login">{{
            isPractice ? '返回联机' : '单人练习'
          }}</a>
          <button aria-label="退出登录" @click="logout"><Glyph name="exit" /></button>
        </template>
      </div>
    </header>
    <div v-if="!desk" class="loading" role="status">
      {{ offline ? '连接中断，正在重试…' : '正在打开交易桌…' }}
    </div>
    <div v-else class="board" :class="{ 'is-practice': desk.Demo, 'is-office': !desk.Demo }">
      <section
        v-for="(seat, i) in desk.Seats"
        :key="i"
        class="seat"
        :class="'seat-' + i"
        :data-mine="i === desk.Me && !desk.Watching"
      >
        <Mascot :seat="i" />
        <div class="seat-info">
          <div class="who">
            <b :title="seat.Name">{{ seat.Name || '空位' }}</b>
            <span v-if="i === desk.Me && !desk.Watching" class="mine">{{ desk.Demo ? '玩家' : '我' }}</span>
            <span v-else-if="seat.Bot">电脑</span>
            <span v-else-if="seat.Name">{{
              seat.Confirmed ? '已确认' : seat.Online ? '在线' : '离线'
            }}</span>
          </div>
          <strong>{{ seat.Name ? usd(seat.Equity) : '等待加入' }}</strong>
          <small v-if="!desk.Demo && (desk.Phase === 'waiting' || (desk.Phase === 'done' && seat.Ready))">{{
            seat.Ready ? '已准备' : seat.Name ? '未准备' : '可注册'
          }}</small>
          <small v-else :class="{ winning: leader > 0 && seat.Score === leader }"
            ><Glyph name="cup" />{{ seat.Score / 2 }} 分</small
          >
        </div>
      </section>

      <div class="match">
        <div class="round-title">
          <span>{{
            desk.Demo ? '单人练习' : desk.Watching && desk.Phase !== 'done' ? '联机观战' : '联机对战'
          }}</span>
          <i></i><b>第 {{ desk.Round }} / {{ desk.Rounds }} 局</b>
        </div>
        <div v-if="offline || desk.Paused" class="phase warn">{{ offline ? '正在重连' : '存档暂停' }}</div>
        <div v-else-if="desk.Phase === 'waiting'" class="phase">
          <button v-if="desk.Demo" class="begin" :disabled="busy" @click="order('start')">
            <Glyph name="start" />开始练习
          </button>
          <span v-else>等待开场</span>
        </div>
        <div v-else-if="desk.Phase === 'done'" class="phase">比赛结束</div>
        <div v-else class="phase">
          <span>{{
            desk.Phase === 'break' ? '下局开盘' : '第 ' + (desk.Step + 1) + ' / ' + desk.Steps + ' 轮'
          }}</span>
          <b :class="{ warn: seconds <= 3 }"><Glyph name="clock" />{{ countdown }}</b>
          <button
            v-if="!desk.Demo && !desk.Watching && desk.Phase === 'live'"
            class="next confirm"
            :disabled="busy || offline || desk.Seats[desk.Me].Confirmed"
            @click="order('confirm')"
          >
            {{ desk.Seats[desk.Me].Confirmed ? '已确认' : '结束本轮' }} {{ confirmed }}/{{ humans }}
          </button>
          <button
            v-if="desk.Demo"
            class="next"
            :disabled="busy"
            aria-label="提前揭晓"
            title="提前揭晓"
            @click="order('skip')"
          >
            <Glyph name="next" />
          </button>
        </div>
      </div>

      <div class="surface">
        <section class="market">
          <div class="tickers" aria-label="交易品种">
            <button
              v-for="(a, i) in desk.Assets"
              :key="a.Symbol"
              :aria-pressed="asset === i"
              :aria-label="i === gold ? '黄金兑换' : a.Name"
              @click="asset = i"
            >
              <AssetIcon :id="i" />
              <span
                ><b>{{ a.Name }}</b
                ><small :class="q[i] < prior[i] ? 'loss' : 'gain'">{{ delta(q[i], prior[i]) }}</small></span
              >
            </button>
          </div>
          <div class="quote">
            <div class="quote-name">
              <b>{{ selected.Name }}</b
              ><span>{{ selected.Symbol }}</span>
            </div>
            <div class="price">
              <strong>{{ price(q[asset], asset) }}</strong
              ><span>/ {{ asset === gold ? '克' : '股' }}</span>
            </div>
            <div class="held">
              持有 <b>{{ desk.Watching ? '—' : qty(desk.Wallet.Held[asset], asset) }}</b>
            </div>
          </div>
          <QuoteChart :quotes="desk.Quotes" :id="asset" :step="desk.Step" />
          <div class="chart-caption">
            <span>盘前走势</span><span>{{ desk.Step ? '最新报价' : '开盘价' }}</span>
          </div>
          <div class="bulletin">
            <Glyph name="news" /><b>{{ desk.Step === desk.Steps ? '本局收盘' : desk.Signal.News }}</b
            ><span>{{ desk.Step === desk.Steps ? '按收盘价计算净资产' : desk.Signal.Hint }}</span>
          </div>
        </section>
        <Trade :desk="desk" :asset="asset" :seconds="seconds" :pending="busy || offline" @order="order" />
      </div>

      <div class="bottom">
        <div class="ledger">
          <button @click="show('wallet')" :disabled="desk.Watching"><Glyph name="wallet" />持仓</button>
          <button @click="show('log')" :disabled="desk.Watching"><Glyph name="log" />成交</button>
          <button @click="show('cup')"><Glyph name="cup" />比分</button>
        </div>
        <small>{{
          desk.Phase === 'waiting' && desk.Demo
            ? '直接买入开局，或点开始练习先观望'
            : desk.Phase === 'live'
              ? desk.Demo
                ? '每 ' + desk.Duration / 1000 + ' 秒更新报价，按局排名计分'
                : '全员确认即更新，超时保持仓位'
              : '每局重新分配 $10,000 本金'
        }}</small>
      </div>
    </div>

    <dialog ref="modal" aria-labelledby="sheet-title" class="sheet" @click.self="modal?.close()">
      <div v-if="desk" class="inside">
        <div class="modal-heading">
          <h2 id="sheet-title">{{ sheets[sheet] }}</h2>
          <button aria-label="关闭" @click="modal?.close()"><Glyph name="close" /></button>
        </div>
        <template v-if="sheet === 'help'">
          <div class="rules">
            <h3>三局比总分</h3>
            <p>
              每局从 $10,000 开始，共 {{ desk.Steps }} 次报价变化，每轮最多
              {{ desk.Duration / 1000 }} 秒。用美元买卖股票或兑换黄金，在收盘时争取更高的净资产。
            </p>
            <h3>看消息，选仓位</h3>
            <p>
              消息会影响下一轮涨跌的概率，方向不保证。股票按整股交易，买卖各收 0.1%
              手续费，向上取整到美分。黄金按 0.1 克双向兑换，免手续费。
            </p>
            <h3>领先不会增加下局本金</h3>
            <p>
              单只股票限仓 100 股星河、50 股海风或 80 股青禾，按开盘价各值
              $4,000。黄金只受余额限制。没有借款、做空和场外收入。
            </p>
            <p>
              收盘按美元、黄金与股票市值合计。每超过一位对手得 1 分，打平各得 0.5 分。单局最多 3
              分，下一局只保留比分。总分相同则并列。
            </p>
            <h3>和朋友一起玩</h3>
            <p>
              联机至少两人准备后开场，空位由电脑补齐。全员确认可提前揭晓，超时自动保持原仓位。离开页面后再次登录可接着玩。练习可独自提前揭晓。所有报价与资金均为虚构。
            </p>
          </div>
        </template>
        <template v-else-if="sheet === 'wallet'">
          <div class="line">
            <span>可用美元</span><b>{{ usd(desk.Wallet.Cash) }}</b>
          </div>
          <p v-if="!quantities.length">当前全部持有美元。选择股票或黄金即可交易。</p>
          <button
            class="line holding"
            v-for="i in quantities"
            :key="i"
            @click="openHolding(i)"
          >
            <AssetIcon :id="i" />
            <div>
              {{ desk.Assets[i].Name }}<small>{{ qty(desk.Wallet.Held[i], i) }}</small>
            </div>
            <div>
              {{ usd(desk.Wallet.Held[i] * q[i])
              }}<small :class="desk.Wallet.Held[i] * q[i] >= desk.Wallet.Cost[i] ? 'gain' : 'loss'"
                >浮盈亏 {{ usd(desk.Wallet.Held[i] * q[i] - desk.Wallet.Cost[i]) }}</small
              >
            </div>
          </button>
          <div class="line">
            <b>本局净资产</b><strong>{{ usd(desk.Seats[desk.Me].Equity) }}</strong>
          </div>
        </template>
        <template v-else-if="sheet === 'log'">
          <p v-if="!desk.Wallet.Fills?.length">本局还没有成交。</p>
          <p v-else>本局最近 12 笔成交，黄金报价按克显示。</p>
          <div class="line" v-for="(fill, i) in desk.Wallet.Fills" :key="i">
            <div>
              {{ desk.Assets[fill.Asset].Name
              }}<small>第 {{ fill.Step }} 轮 · {{ price(fill.Price, fill.Asset) }}</small>
            </div>
            <div>
              {{ fill.Side === 'buy' ? '买入' : '卖出' }} {{ qty(fill.Units, fill.Asset)
              }}<small>手续费 {{ usd(fill.Fee) }}</small>
            </div>
          </div>
        </template>
        <template v-else>
          <h3 v-if="desk.Phase === 'done'">
            {{
              podium
                .filter((p) => p.Score === leader)
                .map((p) => p.Name)
                .join('、')
            }}
            获胜
          </h3>
          <p v-else>
            {{
              desk.Phase === 'break'
                ? '本局已收盘，下一局本金重置。'
                : '每超过一名对手得 1 分，平手各得 0.5 分。'
            }}
          </p>
          <div class="line result">
            <span>玩家</span><span v-for="n in desk.Rounds" :key="n">第{{ n }}局</span><b>总分</b>
          </div>
          <div class="line result" v-for="p in podium" :key="p.id">
            <span>{{ p.Name || '空位' }}</span>
            <span v-for="n in desk.Rounds" :key="n">{{
              desk.Results?.[n - 1] ? desk.Results[n - 1].Points[p.id] / 2 : '—'
            }}</span>
            <b>{{ p.Score / 2 }}</b>
          </div>
          <button v-if="desk.Phase === 'break' && desk.Demo" class="action" @click="order('skip')">
            下一局 · {{ seconds }}s
          </button>
          <button v-else class="action" @click="modal?.close()">返回交易桌</button>
        </template>
      </div>
    </dialog>
    <div class="notice" role="status" v-if="toast">{{ toast }}</div>
  </main>
</template>
