<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { gold, qty, usd, type Desk } from './market'
import Glyph from './Glyph.vue'
const props = defineProps<{ desk: Desk; asset: number; pending: boolean; seconds: number }>()
const emit = defineEmits<{ order: [kind: string, extra?: object] }>()
const side = ref<'buy' | 'sell'>('buy')
const amount = ref('10')
const instrument = computed(() => props.desk.Assets[props.asset])
const wallet = computed(() => props.desk.Wallet)
const metal = computed(() => props.asset === gold)
const buying = computed(() => side.value === 'buy')
const held = computed(() => wallet.value.Held[props.asset])
const unitPrice = computed(() => props.desk.Quotes.at(-1)![props.asset])
const unitSize = computed(() => (metal.value ? 10 : 1))
const units = computed(() => Number(amount.value) * unitSize.value)
const valid = computed(
  () =>
    (metal.value ? /^\d+(\.\d)?$/ : /^\d+$/).test(amount.value) &&
    Number.isSafeInteger(units.value) &&
    units.value > 0 &&
    units.value <= 100000,
)
const cost = computed(() => (valid.value ? units.value * unitPrice.value : 0))
const fee = computed(() => (metal.value ? 0 : Math.ceil(cost.value / 1000)))
const chosen = ref(1)
const leverage = computed(() =>
  metal.value ? 1 : held.value ? wallet.value.Leverage[props.asset] || 1 : chosen.value,
)
const loan = computed(() =>
  buying.value
    ? cost.value - Math.ceil(cost.value / leverage.value)
    : held.value
      ? Math.floor((wallet.value.Loans[props.asset] * units.value) / held.value)
      : 0,
)
const total = computed(() => Math.max(0, cost.value - loan.value + (buying.value ? fee.value : -fee.value)))
const maximum = computed(() => {
  if (!buying.value) return held.value
  if (metal.value) return Math.floor(wallet.value.Cash / unitPrice.value)
  let low = 0,
    high = instrument.value.Cap * leverage.value - held.value
  while (low < high) {
    const n = Math.ceil((low + high) / 2)
    const gross = n * unitPrice.value
    if (Math.ceil(gross / leverage.value) + Math.ceil(gross / 1000) <= wallet.value.Cash) low = n
    else high = n - 1
  }
  return low
})
watch([() => props.asset, () => props.desk.Round, () => props.desk.Number, () => held.value > 0], () => {
  chosen.value = 1
})
const message = computed(() => {
  if (!buying.value && !held.value) return metal.value ? '暂无可兑换的黄金' : '暂无可卖股票'
  if (!valid.value) return metal.value ? '最小兑换 0.1 克' : '请输入正整数股数'
  if (units.value > maximum.value)
    return (buying.value ? '最多可买 ' : '最多可卖 ') + qty(maximum.value, props.asset)
  return ''
})
const ready = computed(() => props.desk.Seats.filter((s) => s.Ready).length)
const mine = computed(() => props.desk.Seats[props.desk.Me])
const inLobby = computed(() => !props.desk.Demo && ['waiting', 'done'].includes(props.desk.Phase))
const label = computed(() =>
  metal.value
    ? buying.value
      ? '兑入黄金'
      : '换回美元'
    : (buying.value ? '买入' : '卖出') + instrument.value.Name,
)
function choose(value: number) {
  amount.value = String(value / unitSize.value)
}
watch(
  [() => props.asset, side, () => props.desk.Round, () => props.desk.Number, () => props.desk.Demo],
  () => {
    choose(buying.value ? Math.min(10, maximum.value || 10) : held.value)
  },
)
function submit() {
  if (!message.value && !props.pending)
    emit('order', 'trade', {
      Asset: props.asset,
      Units: units.value,
      Side: side.value,
      Leverage: leverage.value,
    })
}
</script>
<template>
  <section class="ticket">
    <div v-if="inLobby" class="centered">
      <Glyph name="users" />
      <h2>{{ desk.Phase === 'done' ? '本场结束' : '联机准备' }}</h2>
      <p>{{ ready }} / {{ desk.Seats.length }} 已准备。一个人也能开场，空位由人机补齐。</p>
      <button v-if="!mine.Ready" class="action" :disabled="pending" @click="emit('order', 'ready')">
        准备就绪
      </button>
      <template v-else>
        <p v-if="ready < desk.Seats.length">现在开场将有 {{ desk.Seats.length - ready }} 位人机参赛。</p>
        <button class="action" :disabled="pending" @click="emit('order', 'start')">开始比赛</button>
        <button class="text-button" :disabled="pending" @click="emit('order', 'cancel')">取消准备</button>
      </template>
    </div>
    <div v-else-if="desk.Watching" class="centered">
      <Glyph name="users" />
      <h2>观战中</h2>
      <template v-if="mine.Active && mine.Bot && desk.Phase === 'live'">
        <p>人机正在你的 {{ desk.Me + 1 }} 号工位交易。接手后保留当前的资金、持仓和比分。</p>
        <button class="action" :disabled="pending" @click="emit('order', 'join')">接手人机</button>
      </template>
      <p v-else>{{ mine.Active ? '下一局开盘后即可接手人机。' : '本场结束后即可准备参加下一场。' }}</p>
    </div>
    <div v-else-if="desk.Phase === 'break' || desk.Phase === 'done'" class="centered">
      <Glyph name="cup" />
      <h2>{{ desk.Phase === 'done' ? '本场结束' : '本局结算' }}</h2>
      <strong class="big">{{ usd(mine.Equity) }}</strong>
      <p>本局 +{{ desk.Results!.at(-1)!.Points[desk.Me] / 2 }} 分，累计 {{ mine.Score / 2 }} 分</p>
      <button
        class="action"
        v-if="desk.Demo"
        :disabled="pending"
        @click="emit('order', desk.Phase === 'done' ? 'start' : 'skip')"
      >
        {{ desk.Phase === 'done' ? '再来一场' : '进入下一局' }}
      </button>
      <p v-else>{{ seconds }} 秒后开启下一局</p>
    </div>
    <div class="centered" v-else-if="mine.Confirmed">
      <Glyph name="clock" />
      <h2>本轮已确认</h2>
      <p>等待其余玩家。全员确认或时间结束后，更新报价。</p>
      <button class="action" :disabled="pending" @click="emit('order', 'reopen')">撤回确认</button>
    </div>
    <form v-else @submit.prevent="submit">
      <div class="segmented">
        <button type="button" :aria-pressed="buying" @click="side = 'buy'">
          {{ metal ? '美元兑黄金' : '买入' }}
        </button>
        <button type="button" :aria-pressed="!buying" @click="side = 'sell'">
          {{ metal ? '黄金兑美元' : '卖出' }}
        </button>
      </div>
      <section class="order-info">
        <div class="balances">
          <div>
            <span>可用美元</span><b>{{ usd(wallet.Cash) }}</b>
          </div>
          <div>
            <span>持有黄金</span><b>{{ qty(wallet.Held[gold], gold) }}</b>
          </div>
        </div>
        <template v-if="!metal">
          <div class="leverage">
            <span>{{ held ? '持仓杠杆' : '买入杠杆' }}</span>
            <button
              v-for="n in [1, 2, 3]"
              :key="n"
              type="button"
              :aria-pressed="leverage === n"
              :disabled="!!held || !buying"
              @click="chosen = n"
            >
              {{ n }}×
            </button>
          </div>
          <div v-if="leverage > 1" class="financing">
            <div>
              <span>成交金额</span><b>{{ usd(cost) }}</b>
            </div>
            <div>
              <span>{{ buying ? '融资借入' : '卖出还款' }}</span
              ><b>{{ usd(loan) }}</b>
            </div>
            <small>盈亏随仓位放大。保证金剩一半时自动平仓。</small>
          </div>
          <small class="fixed" v-if="held">清仓后可更换杠杆倍数。</small>
        </template>
      </section>
      <div class="size-line">
        <label for="amount">{{ metal ? '兑换克数' : '交易股数' }}</label>
        <button type="button" @click="choose(maximum)">
          {{ buying ? '可买' : '可卖' }} {{ qty(maximum, asset) }}
        </button>
      </div>
      <div class="stepper">
        <button type="button" aria-label="减少数量" @click="choose(Math.max(1, (units || 1) - 1))">−</button>
        <input
          id="amount"
          :inputmode="metal ? 'decimal' : 'numeric'"
          v-model="amount"
          autocomplete="off"
          maxlength="10"
          @focus="($event.target as HTMLInputElement).select()"
        />
        <button type="button" aria-label="增加数量" @click="choose(Math.min(maximum, (units || 0) + 1))">
          +
        </button>
      </div>
      <div class="sizes">
        <button
          type="button"
          v-for="n in [25, 50, 75, 100]"
          :key="n"
          :disabled="maximum === 0"
          @click="choose(Math.max(1, Math.floor((maximum * n) / 100)))"
        >
          {{ n === 100 ? '全部' : n + '%' }}
        </button>
      </div>
      <div class="total">
        <span>{{ buying ? (leverage > 1 ? '保证金及费用' : '合计支付') : '合计到账' }}</span>
        <strong>{{ usd(total) }}</strong>
      </div>
      <div class="fee" :class="{ loss: message }">
        {{ message || (metal ? '双向免手续费' : '含手续费 ' + usd(fee)) }}
      </div>
      <button
        class="action"
        :disabled="pending || !!message || desk.Paused || (desk.Phase === 'live' && !seconds)"
      >
        {{ label }}
      </button>
    </form>
  </section>
</template>

<style scoped>
.order-info {
  grid-column: 1/-1;
}
.leverage,
.financing div {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 7px;
  font-size: 13px;
}
.leverage {
  margin-top: 10px;
}
.leverage span {
  margin-right: 4px;
  font-weight: 700;
}
.leverage button {
  flex: 1;
  background: #fff;
  border: 1px solid #ccc;
  border-radius: 8px;
  min-height: 33px;
  font-weight: 700;
}
.leverage button[aria-pressed='true'] {
  background: #191919;
  color: #fff;
  border-color: #191919;
  opacity: 1;
}
.financing {
  margin-top: 9px;
  padding: 8px 10px;
  border: 1px dashed #999;
  border-radius: 8px;
  line-height: 1.55;
  background: #fff;
}
.financing small,
.fixed {
  font-size: 12px;
  color: #555;
}
.fixed {
  display: block;
  margin-top: 5px;
}
@media (max-width: 800px) {
  .leverage {
    margin-top: 6px;
  }
  .leverage button {
    min-height: 29px;
  }
  .financing {
    display: flex;
    justify-content: space-between;
    flex-wrap: wrap;
    gap: 3px 10px;
    padding: 5px 9px;
    margin-top: 6px;
  }
  .financing div,
  .financing small {
    font-size: 11px;
  }
}
</style>
