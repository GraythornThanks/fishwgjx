<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { gold, price, qty, usd, type Desk } from './market'
import Glyph from './Glyph.vue'
const props = defineProps<{ desk: Desk; asset: number; pending: boolean; seconds: number; notice: string }>()
const emit = defineEmits<{ order: [kind: string, extra?: object] }>()
const ticket = ref<HTMLDialogElement>()
function close() {
  ticket.value?.close()
}
defineExpose({ close })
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
  if (metal.value) return Math.min(100000 - held.value, Math.floor(wallet.value.Cash / unitPrice.value))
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
watch(
  () => held.value > 0,
  () => {
    chosen.value = 1
  },
)
const message = computed(() => {
  if (!buying.value && !held.value) return metal.value ? '暂无可兑换的黄金' : '暂无可卖股票'
  if (!valid.value) return metal.value ? '最小兑换 0.1 克' : '请输入正整数股数'
  if (units.value > maximum.value)
    return (buying.value ? '最多可买 ' : '最多可卖 ') + qty(maximum.value, props.asset)
  return ''
})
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
function open(direction: 'buy' | 'sell') {
  side.value = direction
  chosen.value = 1
  choose(buying.value ? Math.min(10, maximum.value || 10) : held.value)
  ticket.value?.showModal()
}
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
  <div class="trade-actions">
    <div class="market-cash">
      <span>可用美元</span><b>{{ usd(wallet.Cash) }}</b>
    </div>
    <button class="sell" :disabled="pending || !held" @click="open('sell')">
      {{ metal ? '黄金兑美元' : '卖出' }}
    </button>
    <button class="buy" :disabled="pending" @click="open('buy')">{{ metal ? '美元兑黄金' : '买入' }}</button>
  </div>
  <dialog
    ref="ticket"
    class="sheet deal"
    aria-labelledby="order-title"
    @click.self="close"
    @cancel="pending && $event.preventDefault()"
  >
    <section class="ticket">
      <div class="order-heading">
        <div>
          <h2 id="order-title">{{ label }}</h2>
          <small>{{ instrument.Symbol }} · {{ price(unitPrice, asset) }} / {{ metal ? '克' : '股' }}</small>
        </div>
        <button type="button" aria-label="关闭下单窗口" autofocus @click="close">
          <Glyph name="close" />
        </button>
      </div>
      <form @submit.prevent="submit">
        <section class="order-info">
          <div class="balances">
            <div>
              <span>可用美元</span><b>{{ usd(wallet.Cash) }}</b>
            </div>
            <div>
              <span>当前持有</span><b>{{ qty(held, asset) }}</b>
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
          <span>{{ buying ? (leverage > 1 ? '保证金及费用' : '合计支付') : '合计到账' }}</span>
          <strong>{{ usd(total) }}</strong>
        </div>
        <div class="fee" :class="{ loss: message }">
          {{ message || (metal ? '双向免手续费' : '含手续费 ' + usd(fee)) }}
        </div>
        <button class="action" :disabled="pending || !!message || desk.Paused || !seconds">
          {{ metal ? '确认兑换' : buying ? '确认买入' : '确认卖出'
          }}{{ valid ? ' ' + qty(units, asset) : '' }}
        </button>
      </form>
      <div v-if="notice" class="modal-toast" role="status">{{ notice }}</div>
    </section>
  </dialog>
</template>

<style scoped>
.trade-actions {
  display: flex;
  padding: 14px clamp(14px, 2vw, 30px);
  background: #f5f5f5;
  border-top: 1px solid #ddd;
  align-items: center;
  gap: 10px;
  position: sticky;
  bottom: 0;
}
.market-cash {
  margin-right: auto;
}
.market-cash span,
.order-heading small {
  color: #5a5a5a;
  font-size: 13px;
}
.market-cash b {
  display: block;
  font-size: 18px;
}
.trade-actions button {
  min-height: 43px;
  min-width: 26%;
  padding: 0 12px;
  font-size: 16px;
  border: 1px solid #222;
  border-radius: 10px;
  font-weight: 800;
}
.trade-actions .buy {
  background: #141414;
  color: #fff;
}
.trade-actions .sell {
  background: white;
}
.deal {
  width: min(395px, calc(100vw - 28px));
  margin: auto;
}
.deal::backdrop {
  background: #10101096;
}
.deal .ticket {
  padding: 20px 23px 23px;
}
.order-heading {
  display: flex;
  justify-content: space-between;
  align-items: center;
  border-bottom: 1px dashed #b5b5b5;
  padding-bottom: 14px;
  margin-bottom: 8px;
}
.order-heading button {
  background: #eee;
  border-radius: 50%;
  width: 34px;
  height: 34px;
}
.order-heading small {
  display: block;
  margin-top: 4px;
}
.deal .ticket form {
  display: flex;
  flex-direction: column;
  gap: 10px;
}
@media (max-width: 800px) {
  .trade-actions {
    padding: 12px;
    gap: 6px;
  }
  .trade-actions button {
    font-size: 14px;
    min-width: 22%;
    padding: 0 8px;
  }
  .market-cash b {
    font-size: 15px;
  }
  .market-cash span {
    font-size: 12px;
  }
  .deal .ticket {
    padding: 14px;
  }
  .deal .ticket form {
    gap: 8px;
  }
  .order-heading h2 {
    font-size: 19px;
  }
  .deal .ticket form .action {
    min-height: 42px;
  }
}
@media (max-height: 600px) {
  .deal .ticket {
    padding: 12px;
  }
  .deal .ticket form {
    gap: 5px;
  }
  .order-heading {
    margin: 0;
    padding-bottom: 7px;
  }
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
