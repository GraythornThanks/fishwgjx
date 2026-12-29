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
const total = computed(() => cost.value + (buying.value ? fee.value : -fee.value))
const maximum = computed(() => {
  if (!buying.value) return held.value
  if (metal.value) return Math.floor(wallet.value.Cash / unitPrice.value)
  const affordable = Math.floor((wallet.value.Cash * 1000) / (unitPrice.value * 1001))
  return Math.max(0, Math.min(instrument.value.Cap - held.value, affordable))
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
    emit('order', 'trade', { Asset: props.asset, Units: units.value, Side: side.value })
}
</script>
<template>
  <section class="ticket">
    <div v-if="inLobby" class="centered">
      <Glyph name="users" />
      <h2>{{ desk.Phase === 'done' ? '本场结束' : '联机准备' }}</h2>
      <p>{{ ready }} / 4 已准备。两人即可开场，未准备的位置由电脑补齐。</p>
      <button v-if="!mine.Ready" class="action" :disabled="pending" @click="emit('order', 'ready')">
        准备就绪
      </button>
      <template v-else>
        <button class="action" :disabled="pending || ready < 2" @click="emit('order', 'start')">
          {{ ready < 2 ? '等待其他玩家' : '开始比赛' }}
        </button>
        <button class="text-button" :disabled="pending" @click="emit('order', 'cancel')">取消准备</button>
      </template>
    </div>
    <div v-else-if="desk.Watching" class="centered">
      <Glyph name="users" />
      <h2>观战中</h2>
      <p>本场结束后即可准备参加下一场。</p>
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
      <div class="balances">
        <div>
          <span>可用美元</span><b>{{ usd(wallet.Cash) }}</b>
        </div>
        <div>
          <span>持有黄金</span><b>{{ qty(wallet.Held[gold], gold) }}</b>
        </div>
      </div>
      <div class="size-line">
        <label for="amount">{{ metal ? '兑换克数' : '交易股数' }}</label>
        <button type="button" @click="choose(maximum)">
          {{ buying ? '可买' : '可卖' }} {{ qty(maximum, asset) }}
        </button>
      </div>
      <div class="stepper">
        <button type="button" aria-label="减少数量" @click="choose(Math.max(1, (units || 1) - 1))">
          −
        </button>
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
        <span>{{ buying ? '合计支付' : '合计到账' }}</span>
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
