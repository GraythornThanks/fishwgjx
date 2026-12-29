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
const popupOpen = ref(false)
const ticket = ref<InstanceType<typeof Trade>>()
const sheets = {
  shop: '道具商店',
  events: '行动记录',
  exchange: '股票与黄金',
  help: '玩法规则',
  tutorial: '新手教学',
  wallet: '我的持仓',
  log: '成交记录',
  cup: '今日排行',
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
const humans = computed(() => desk.value!.Seats.filter((s) => s.Active && !s.Bot).length)
const selected = computed(() => desk.value!.Assets[asset.value])
// Keep the server's instrument IDs stable, but group all stocks before gold.
const tickers = computed(() => [...desk.value!.Assets.keys()].filter((i) => i !== gold).concat(gold))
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
  windowChange = 0,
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
  popupOpen.value = true
  if (!modal.value?.open) modal.value?.showModal()
  if (modal.value) modal.value.scrollTop = 0
}
function closeSheet() {
  popupOpen.value = false
  refresh(true)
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
  const step =
    walking && state && plan.value
      ? Math.max(45, plan.value.TickMS - state.Floor.Partial + 12)
      : live && !modal.value?.open
        ? 850
        : 3000
  const idlePractice =
    isPractice.value &&
    (!live || (!walking && state && state.Floor.Self.Cell === plan.value?.Spawns[state.Me]))
  const delay = offline.value
    ? 3500
    : Math.min(left, Math.max(160, windowChange - performance.now() + 50), idlePractice ? Infinity : step)
  if (Number.isFinite(delay)) timeout = window.setTimeout(() => refresh(), delay)
}
function update(data: Desk) {
  const prev = desk.value
  const message = data.Floor.Self.Messages?.[0]
  if (prev && message && prev.Floor.Self.Messages?.[0] !== message) say(message)
  desk.value = data
  offline.value = false
  windowChange = performance.now() + data.Raid.ChangeAt - data.Raid.Now
  due = data.Remaining ? performance.now() + data.Remaining : 0
  changeClock()
  if (!prev && location.pathname === '/tutorial') {
    nextTick(() => show('tutorial'))
    return
  }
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
    if (kind === 'trade') {
      ticket.value?.close()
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
      :covered="popupOpen"
      :pending="busy || offline"
      @order="order"
      @show="show"
      @say="say"
    >
      <div class="match">
        <div class="round-title">
          <span>{{ desk.Demo ? '单人练习' : '常驻联机' }}</span>
          <i></i
          ><b>{{ desk.Demo ? '临时存档' : humans + ' 人 · ' + (desk.Seats.length - humans) + ' 人机' }}</b>
        </div>
        <div v-if="offline || desk.Paused" class="phase warn">{{ offline ? '正在重连' : '存档暂停' }}</div>
        <div v-else class="phase">
          <span>下次报价</span>
          <b :class="{ warn: seconds <= 3 }"><Glyph name="clock" />{{ countdown }}</b>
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
          <span v-if="sheet === 'exchange'" class="quote-clock">
            <span>可花收益 {{ usd(desk.Floor.Profit) }} · </span>下次报价 {{ countdown }}
          </span>
          <button aria-label="关闭" @click="modal?.close()"><Glyph name="close" /></button>
        </div>
        <Tutorial v-if="sheet === 'tutorial' && plan" :plan="plan" @finish="modal?.close()" />
        <template v-else-if="sheet === 'exchange'">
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
              <span>最近 {{ desk.Quotes.length }} 个报价</span
              ><span>{{ desk.Step ? '最新报价' : '开盘价' }}</span>
            </div>
            <div class="bulletin">
              <Glyph name="news" /><b>{{ desk.Signal.News }}</b
              ><span>{{ desk.Signal.Hint }}</span>
            </div>
            <small class="simulated">公司名称和代码取自现实，行情与消息均为游戏模拟。</small>
          </section>
          <Trade
            ref="ticket"
            :notice="toast"
            :desk="desk"
            :asset="asset"
            :seconds="seconds"
            :pending="busy || offline"
            @order="order"
          />
        </template>

        <template v-else-if="sheet === 'shop'">
          <p>
            可花收益 <b>{{ usd(desk.Floor.Profit) }}</b
            >。收取分红、卖股获利或偷取收益后可购买。道具可以留到明天。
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
            累计击杀 {{ desk.Floor.Self.Kills }} 次，今天成功潜入
            {{ desk.Floor.Players[desk.Me].Hits }} 个工位。
          </p>
          <div class="line" v-for="(message, i) in desk.Floor.Self.Messages" :key="i">{{ message }}</div>
          <p v-if="!desk.Floor.Self.Messages?.length">还没有行动记录。</p>
        </template>
        <template v-else-if="sheet === 'help'">
          <div class="rules">
            <h3>什么时候能偷？</h3>
            <p>
              仅工作日 08:00 至 18:00
              前（UTC+8）可偷取和强制卖股。周末、节假日和下班后工位受保护，调休补班按工作日。交易、分红和收取全天开放。
            </p>
            <h3>下班持股，上班收分红</h3>
            <p>
              联机市场每 3
              分钟报价。离线后股票继续涨跌，持有股票按实际时间分红。只按自有资金计算，最多计入按参考价折算的自付本金。前
              $5,000 每小时 0.1%，再往上 $5,000 减半。黄金不分红。
            </p>
            <p>
              待收分红最高
              $540，收取后转入美元账户，可以买道具，也不会被偷。上班前也能收。加杠杆不会放大分红，离线时仍可能触发平仓。
            </p>
            <h3>从工位出发</h3>
            <p>
              每个角落最多两台编号电脑。点地面或目标工位自动寻路，也能用 WASD
              和方向键逐格走。路线只绕开障碍，白帽子要自己躲。空格停步。
            </p>
            <h3>战争迷雾</h3>
            <p>
              头顶标着「你」的白环角色就是你。视距为 7
              格，墙、木箱和机器都会挡住视线。暗处仍能看到工位编号，走近才会看见巡逻和其他玩家。烟雾也会让你从对手的地图上消失。
            </p>
            <h3>避开巡逻</h3>
            <p>
              6 名白帽子轮流巡查，白色扇区是他们的视野。撞上白帽子或连续暴露约 1.25 秒会被送回起点，休整 3
              秒。自己的起点安全。靠近背后按 E 击杀，20 秒后补岗。击杀不掉钱。
            </p>
            <h3>到对方电脑旁二选一</h3>
            <p>
              可偷未收分红和可用的已实现利润，优先扣分红，最多按 $320 计算。双方净资产相同时可偷
              25%。对手每比你富 $100，比例提高 1.5 个百分点，反之降低。最低 10%，最高 40%。
            </p>
            <p>
              也可以卖掉对方一只股票的四分之一，向上取整，扣费还款后余款归对方。不能动黄金。任一操作成功后回到起点，对方工位对所有人保护
              60 分钟。工位锁挡下入侵后保护 15 分钟。
            </p>
            <h3>用股票利润买道具</h3>
            <p>
              按 B 打开行情，选中股票，点「买入」在弹窗里设置杠杆和数量。新账号本金 $10,000，1
              倍时单股限仓折合参考价 $4,000。整股买卖各收 0.1% 手续费，向上取整到美分。美元与黄金按 0.1
              克免手续费互换。消息只影响下一次涨跌的概率。所有报价和资金均为虚构。
            </p>
            <p>
              可花收益包括已收分红、净卖股利润和偷到的收益，扣除花费和被偷的部分，最多可用当前美元余额。按 1
              使用烟雾弹，按 2 使用脉冲器。工位锁安装后自动生效。
            </p>
            <h3>股票杠杆</h3>
            <p>
              首次买入可选 1、2、3 倍，可买股数上限按倍数增加。2 倍支付一半本金，3
              倍支付三分之一，手续费按全额收取。黄金不能加杠杆。卖出按比例还款，清仓后可换倍数。每次报价后，若扣费还款后的持仓净值不超过初始自付成本的一半，系统自动卖清该股。净资产和偷取比例都扣除融资欠款。
            </p>
            <h3>今日排行</h3>
            <p>
              按今日净资产变化排名。每天 00:00（UTC+8）刷新排行和潜入计数，资金、持仓、道具和工位保护保留。
            </p>
            <p>
              最多 8 人，空位由人机交易，参与排名但不会主动偷袭。登录后保留个人存档。单人练习每 15
              秒报价，可以快进，闲置 30 分钟后清空。打开交易页不会暂停巡逻。
            </p>
          </div>
        </template>
        <template v-else-if="sheet === 'wallet'">
          <div class="line">
            <span>可用美元</span><b>{{ usd(desk.Wallet.Cash) }}</b>
          </div>
          <div class="line">
            <div>
              待收分红<small>每小时约 {{ usd(desk.Hourly) }} · 上限 $540</small>
            </div>
            <b>{{ usd(desk.Wallet.Pending) }}</b>
          </div>
          <button
            class="action"
            v-if="desk.Wallet.Pending"
            :disabled="offline || busy || desk.Paused"
            @click="order('collect')"
          >
            收取分红
          </button>
          <p>已收取的分红不会被偷。黄金不参与分红，借款不增加分红。</p>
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
            <b>净资产（含待收分红）</b><strong>{{ usd(desk.Seats[desk.Me].Equity) }}</strong>
          </div>
        </template>
        <template v-else-if="sheet === 'log'">
          <p v-if="!desk.Wallet.Fills?.length">还没有成交。</p>
          <p v-else>最近 12 笔成交，黄金报价按克显示。</p>
          <div class="line" v-for="(fill, i) in desk.Wallet.Fills" :key="i">
            <div>
              {{ desk.Assets[fill.Asset].Name
              }}<small>报价 #{{ fill.Step }} · {{ price(fill.Price, fill.Asset) }}</small>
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
          <p>按今天的净资产变化排名。每天 00:00（UTC+8）重新计榜，保留所有资产。</p>
          <div class="line result"><span>工位</span><span>净资产</span><b>今日盈亏</b></div>
          <div class="line result" v-for="p in podium" :key="p.id">
            <span
              >{{ p.id + 1 }} · {{ p.Name
              }}<small>{{ p.Bot ? '人机' : p.Online ? '在线' : '离线' }}</small></span
            >
            <span>{{ usd(p.Equity) }}</span
            ><b>{{ p.Score > 0 ? '+' : '' }}{{ usd(p.Score) }}</b>
          </div>
          <button class="action" @click="modal?.close()">返回工厂</button>
        </template>
      </div>
      <div class="modal-toast" role="status" v-if="toast">{{ toast }}</div>
    </dialog>
    <div class="notice" role="status" v-if="toast">{{ toast }}</div>
  </main>
</template>
