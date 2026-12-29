<script setup lang="ts">
import { computed, ref, shallowRef, onMounted, onBeforeUnmount, nextTick } from 'vue'
import {
  delta,
  gold,
  price,
  qty,
  request,
  RequestError,
  usd,
  type Desk,
  type Session,
  type Plan,
} from './market'
import Trade from './Trade.vue'
import Tutorial from './Tutorial.vue'
import Glyph from './Glyph.vue'
import Factory from './Factory.vue'
import QuoteChart from './QuoteChart.vue'

const plan = shallowRef<Plan>()
const desk = shallowRef<Desk>()
const asset = ref(0)
const busy = ref(false)
const offline = ref(false)
const toast = ref('')
const seconds = ref(0)
const modal = ref<HTMLDialogElement>()
const sheets = {
  shop: '道具商店',
  events: '行动记录',
  exchange: '股票与黄金',
  help: '玩法规则',
  tutorial: '新手教学',
  wallet: '我的持仓',
  log: '成交记录',
  cup: '比赛成绩',
}
type Sheet = keyof typeof sheets
const sheet = ref<Sheet>('help')
const isPractice = ref(true)
const signedIn = ref(false)
const adminURL = ref('')
const q = computed(() => desk.value!.Quotes.at(-1)!)
const prior = computed(() => desk.value!.Quotes.at(-2)!)
const countdown = computed(() =>
  seconds.value < 60
    ? seconds.value + 's'
    : Math.floor(seconds.value / 60) + ':' + String(seconds.value % 60).padStart(2, '0'),
)
const confirmed = computed(() => desk.value!.Seats.filter((s) => s.Confirmed).length)
const humans = computed(() => desk.value!.Seats.filter((s) => s.Active && !s.Bot).length)
const selected = computed(() => desk.value!.Assets[asset.value])
// Keep the server's instrument IDs stable, but group all stocks before gold.
const tickers = computed(() => [...desk.value!.Assets.keys()].filter((i) => i !== gold).concat(gold))
const leader = computed(() => Math.max(...desk.value!.Seats.map((s) => s.Score)))
const quantities = computed(() => desk.value!.Wallet.Held.flatMap((n, i) => (n ? [i] : [])))
const podium = computed(() =>
  desk
    .value!.Seats.map((p, i) => ({ ...p, id: i }))
    .filter((p) => p.Active)
    .sort((a, b) => b.Score - a.Score),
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
function closeSheet() {
  if (sheet.value !== 'tutorial') return
  sheet.value = 'help'
  if (location.pathname === '/tutorial') history.replaceState(null, '', '/')
}
function openHolding(id: number) {
  asset.value = id
  show('exchange')
}
function changeClock() {
  seconds.value = Math.ceil(Math.max(0, due - performance.now()) / 1000)
}
function schedule() {
  clearTimeout(timeout)
  if (document.hidden) return
  const left = due ? Math.max(160, due - performance.now() + 65) : Infinity
  const state = desk.value
  const walking = state?.Floor.Self.Path?.length || state?.Floor.Self.Alert
  const live = state?.Phase === 'live'
  const step = walking ? 235 : live && !modal.value?.open ? 850 : 3000
  const idlePractice =
    isPractice.value &&
    (!live || (!walking && state && state.Floor.Self.Cell === plan.value?.Spawns[state.Me]))
  const delay = offline.value ? 3500 : Math.min(left, idlePractice ? Infinity : step)
  if (Number.isFinite(delay)) timeout = window.setTimeout(() => refresh(), delay)
}
function update(data: Desk) {
  const prev = desk.value
  const message = data.Floor.Self.Messages?.[0]
  if (prev && message && prev.Floor.Self.Messages?.[0] !== message) say(message)
  desk.value = data
  offline.value = false
  due = data.Remaining ? performance.now() + data.Remaining : 0
  changeClock()
  if (!prev && location.pathname === '/tutorial') {
    nextTick(() => show('tutorial'))
    return
  }
  if (sheet.value === 'tutorial' && modal.value?.open) return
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
      (isPractice.value ? 'demo' : 'state') + (since ? '?since=' + since : ''),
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
      Serial: d.Floor.Self.Serial + 1,
      ...extra,
    })
    update(data)
    if (kind === 'join') say('已接手 ' + (d.Me + 1) + ' 号工位，可在「持仓」查看股票')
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
    const [session, layout] = await Promise.all([request<Session>('session'), request<Plan>('factory')])
    plan.value = layout
    signedIn.value = !!session.username
    adminURL.value = session.adminURL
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
        <a
          class="admin-link"
          v-if="adminURL"
          :href="adminURL"
          target="_blank"
          rel="noopener"
          aria-label="账号管理"
          ><Glyph name="shield" /><span>账号管理</span></a
        >
        <button class="learn" aria-label="新手教学" :disabled="!desk" @click="show('tutorial')">
          <Glyph name="book" /><span><span>新手</span>教学</span>
        </button>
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
    <div v-if="!desk || !plan" class="loading" role="status">
      {{ offline ? '连接中断，正在重试…' : '正在进入工厂…' }}
    </div>
    <Factory
      v-else
      :desk="desk"
      :plan="plan"
      :pending="busy || offline"
      :seconds="seconds"
      @order="order"
      @show="show"
      @say="say"
    >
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
    </Factory>

    <dialog
      ref="modal"
      aria-labelledby="sheet-title"
      class="sheet"
      :class="{ exchange: sheet === 'exchange', teaching: sheet === 'tutorial' }"
      @close="closeSheet"
      @click.self="modal?.close()"
    >
      <div v-if="desk" class="inside">
        <div class="modal-heading">
          <h2 id="sheet-title">{{ sheets[sheet] }}</h2>
          <span v-if="sheet === 'exchange' && desk.Phase === 'live'" class="quote-clock">
            <span>可花收益 {{ usd(desk.Floor.Profit) }} · </span>下次报价 {{ countdown }}
          </span>
          <button aria-label="关闭" @click="modal?.close()"><Glyph name="close" /></button>
        </div>
        <Tutorial
          v-if="sheet === 'tutorial' && plan"
          :plan="plan"
          :running="desk.Phase === 'live' || desk.Phase === 'break'"
          @finish="modal?.close()"
        />
        <div v-else-if="sheet === 'exchange'" class="surface">
          <section class="market">
            <div class="tickers" aria-label="交易品种">
              <button
                v-for="i in tickers"
                :key="i"
                :aria-pressed="asset === i"
                :aria-label="i === gold ? '黄金兑换' : desk.Assets[i].Name"
                @click="asset = i"
              >
                <span
                  ><b>{{ desk.Assets[i].Name }}</b
                  ><small>{{ desk.Assets[i].Symbol }}</small></span
                >
                <span
                  ><b>{{ price(q[i], i) }}</b
                  ><small>{{ delta(q[i], prior[i]) }}</small></span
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
            <small class="simulated">公司名称和代码取自现实，行情与消息均为游戏模拟。</small>
          </section>
          <Trade :desk="desk" :asset="asset" :seconds="seconds" :pending="busy || offline" @order="order" />
        </div>

        <template v-else-if="sheet === 'shop'">
          <p>
            可花收益 <b>{{ usd(desk.Floor.Profit) }}</b
            >。卖出盈利的股票或从对手工位偷取收益后可购买。道具只在本局有效。
          </p>
          <div class="line purchase" v-for="item in plan?.Catalog" :key="item.Code">
            <Glyph :name="item.Code === 'lock' ? 'shield' : item.Code" />
            <div>
              <b>{{ item.Name }}</b
              ><small>{{ item.Detail }}</small>
            </div>
            <button
              :disabled="
                busy ||
                offline ||
                desk.Phase !== 'live' ||
                desk.Floor.Profit < item.Price ||
                (item.Code === 'lock' && desk.Floor.Self.Installed) ||
                (item.Code === 'smoke' && desk.Floor.Self.Smokes >= 3) ||
                (item.Code === 'pulse' && desk.Floor.Self.Pulses >= 2)
              "
              @click="order('shop', { Item: item.Code })"
            >
              {{ usd(item.Price) }} 购买
            </button>
          </div>
          <button class="action" @click="show('exchange')">去炒股</button>
        </template>
        <template v-else-if="sheet === 'events'">
          <p>
            本局击杀 {{ desk.Floor.Self.Kills }} 次，成功潜入 {{ desk.Floor.Players[desk.Me].Hits }} 个工位。
          </p>
          <div class="line" v-for="(message, i) in desk.Floor.Self.Messages" :key="i">{{ message }}</div>
          <p v-if="!desk.Floor.Self.Messages?.length">本局还没有行动记录。</p>
        </template>
        <template v-else-if="sheet === 'help'">
          <div class="rules">
            <h3>从工位出发</h3>
            <p>
              每个角落最多两台编号电脑。点地面或目标工位自动寻路，也能用 WASD
              和方向键逐格走。路线只绕开障碍，白帽子要自己躲。空格停步。
            </p>
            <h3>避开巡逻</h3>
            <p>
              墙、木箱和机器能挡住白色视野。撞上白帽子或连续暴露约 1.25 秒会被送回起点，休整 3
              秒。自己的起点安全。靠近背后按 E 击杀，20 秒后补岗。击杀不掉钱。
            </p>
            <h3>到对方电脑旁二选一</h3>
            <p>
              双方净资产相同时可偷对方可花收益的 25%。对手每比你富 $100，比例提高 1.5 个百分点，反之降低。最低
              10%，最高 40%，只计算前 $320
              可花收益。或者卖掉对方一只股票的四分之一，向上取整，扣费还款后余款归对方。不能动黄金。成功后回到起点，对方获得
              20 秒保护。每局对同一工位只能成功一次。
            </p>
            <h3>用股票利润买道具</h3>
            <p>
              按 B 打开行情。每局本金 $10,000，1 倍时单股限仓折合开盘价 $4,000。整股买卖各收 0.1%
              手续费，向上取整到美分。美元与黄金按 0.1
              克免手续费互换。消息只影响下一次涨跌的概率。所有报价和资金均为虚构。
            </p>
            <p>
              净卖股利润加上偷到的收益，减去买道具的花费和被偷的金额，最多可用当前美元余额。按 1
              使用烟雾弹，按 2 使用脉冲器。工位锁安装后自动生效。
            </p>
            <h3>股票杠杆</h3>
            <p>
              首次买入可选 1、2、3 倍，可买股数上限按倍数增加。2 倍支付一半本金，3
              倍支付三分之一，手续费按全额收取。黄金不能加杠杆。卖出按比例还款，清仓后可换倍数。每次报价后，若扣费还款后的持仓净值不超过初始自付成本的一半，系统自动卖清该股。净资产和偷取比例都扣除融资欠款。
            </p>
            <h3>三局比总分</h3>
            <p>
              每局 8 轮。净资产每超过一人得 1 分，平手各 0.5 分。每成功潜入一个不同工位再得 1
              分，每局最高分为对手人数的两倍。下局重置资金、道具和位置，总分并列可共享第一。
            </p>
            <p>
              1 至 8 人均可开场。空位由人机补齐，人机会交易、参与排名，也能被潜入，但不会主动偷袭。
              中途登录可接手自己工位的人机，继承持仓和分数。单人每轮 15 秒，多人每轮 3 分钟。
              所有真人结束本轮即可提前更新报价。练习可单独快进。打开交易页不会暂停巡逻。
            </p>
          </div>
        </template>
        <template v-else-if="sheet === 'wallet'">
          <div class="line">
            <span>可用美元</span><b>{{ usd(desk.Wallet.Cash) }}</b>
          </div>
          <div class="line" v-if="desk.Wallet.Loans.some(Boolean)">
            <span>融资欠款</span><b>{{ usd(desk.Wallet.Loans.reduce((a, b) => a + b, 0)) }}</b>
          </div>
          <p v-if="!quantities.length">当前全部持有美元。选择股票或黄金即可交易。</p>
          <button class="line holding" v-for="i in quantities" :key="i" @click="openHolding(i)">
            <span class="holding-code">{{ desk.Assets[i].Symbol }}</span>
            <div>
              {{ desk.Assets[i].Name }}<b v-if="desk.Wallet.Loans[i]"> · {{ desk.Wallet.Leverage[i] }}×</b
              ><small>{{ qty(desk.Wallet.Held[i], i) }}</small>
              <small v-if="desk.Wallet.Loans[i]">待还 {{ usd(desk.Wallet.Loans[i]) }}</small>
            </div>
            <div>
              {{ desk.Wallet.Loans[i] ? '净值 ' : ''
              }}{{ usd(desk.Wallet.Held[i] * q[i] - desk.Wallet.Loans[i])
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
              {{
                fill.MarginCall ? '自动平仓' : fill.Forced ? '被卖出' : fill.Side === 'buy' ? '买入' : '卖出'
              }}
              {{ qty(fill.Units, fill.Asset)
              }}<small v-if="fill.Loan"
                >{{ fill.Leverage }}× · {{ fill.Side === 'buy' ? '借入' : '还款' }}
                {{ usd(fill.Loan) }}</small
              ><small>手续费 {{ usd(fill.Fee) }}</small>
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
                : '每超过一名对手得 1 分，成功潜入每个不同工位再得 1 分。'
            }}
          </p>
          <div class="line result">
            <span>玩家</span><span v-for="n in desk.Rounds" :key="n">第{{ n }}局</span><b>总分</b>
          </div>
          <div class="line result" v-for="p in podium" :key="p.id">
            <span>{{ p.Name || '空位' }}<small v-if="p.Bot">人机</small></span>
            <span v-for="n in desk.Rounds" :key="n">{{
              desk.Results?.[n - 1] ? desk.Results[n - 1].Points[p.id] / 2 : '—'
            }}</span>
            <b>{{ p.Score / 2 }}</b>
          </div>
          <button v-if="desk.Phase === 'break' && desk.Demo" class="action" @click="order('skip')">
            下一局 · {{ seconds }}s
          </button>
          <button v-else class="action" @click="modal?.close()">返回工厂</button>
        </template>
      </div>
      <div class="modal-toast" role="status" v-if="toast">{{ toast }}</div>
    </dialog>
    <div class="notice" role="status" v-if="toast">{{ toast }}</div>
  </main>
</template>
