<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref } from 'vue'
import { usd, type Plan } from './market'
import Glyph from './Glyph.vue'

const props = defineProps<{ plan: Plan }>()
const emit = defineEmits<{ finish: [] }>()
// A scripted sample independent of the live exchange. Going back, retrying
// or using a shortcut never submits an order to either room.
const step = ref(0)
const sold = ref(false)
const warning = ref('')
const smoke = computed(() => props.plan.Catalog.find((item) => item.Code === 'smoke')!)
const profit = 5594 // 10 × ($206 − $200), less $2.00 and $2.06 in fees.
const lessons = [
  [
    '走到白帽子背后',
    '正式游戏中白环标出你的位置，暗处是迷雾。白色扇区是白帽子的视野，贴墙或躲在木箱后能挡住视线。点虚线圈，从背后靠近。',
    '移动到背后',
    'D',
  ],
  [
    '趁他背对你时出手',
    '出现 E 就能背后击杀。白帽子 20 秒后补岗。击杀能清路，赚钱要靠交易。',
    '背后击杀',
    'E',
  ],
  [
    '用本金买入股票',
    '起始资金 $10,000。联机持股离线也有分红，记得收取。按 B 打开行情，点「买入」打开下单弹窗。先用 1 倍杠杆买 10 股苹果。2 倍和 3 倍会放大盈亏。',
    '买入 10 股苹果',
  ],
  [
    '卖出股票，落袋盈利',
    '示例中，苹果每股涨了 $6。卖出 10 股，减去买卖两次手续费，净赚 $55.94。正式行情也可能下跌。',
    '卖出 10 股苹果',
  ],
  [
    '用利润购买道具',
    '本金和浮盈不能买道具。用刚才的可花收益买一枚烟雾弹，准备穿过下一道巡逻线。',
    '购买烟雾弹',
  ],
  [
    '穿过巡逻线',
    '直接撞上白帽子或持续暴露约 1.25 秒会被送回起点。按 1 使用烟雾弹，可以隐身 8 秒。',
    '使用烟雾弹',
    '1',
  ],
  [
    '潜入 5 号工位',
    '点编号电脑自动寻路。平时也可以用 WASD 走，空格停步。自动路线会绕开墙，但不会避开白帽子。',
    '前往 5 号工位',
  ],
  [
    '偷收益，或卖出对手股票',
    '双方净资产相同，可偷对方 $80 收益的 25%。你相对越穷，比例越高。也可以卖掉对方 10 股苹果的四分之一，向上取整，钱归对方。',
    '偷取收益 $20',
  ],
] as const
const done = computed(() => step.value === lessons.length)
const balance = computed(() => profit - smoke.value.Price + (!sold.value && done.value ? 2000 : 0))
const lesson = computed(() => lessons[step.value])
const field = computed(() => step.value < 2 || step.value >= 5)
const position = computed(() => {
  if (step.value === 0 || done.value) return 60
  if (step.value === 1) return 140
  return step.value === 7 ? 340 : 180
})
function go(to: number) {
  warning.value = ''
  step.value = to
}
function act(sell = false) {
  if (done.value) return emit('finish')
  sold.value = sell
  go(step.value + 1)
}
function key(e: KeyboardEvent) {
  if (e.altKey || e.ctrlKey || e.metaKey || e.repeat || done.value) return
  if (e.key.toUpperCase() === lesson.value[3] || (step.value === 0 && e.key === 'ArrowRight')) {
    e.preventDefault()
    act()
  }
}
onMounted(() => window.addEventListener('keydown', key))
onBeforeUnmount(() => window.removeEventListener('keydown', key))
</script>

<template>
  <section class="training" aria-label="新手教学演练">
    <div class="track" aria-hidden="true">
      <i v-for="(_, i) in lessons" :key="i" :class="{ passed: i <= step }"></i>
    </div>
    <div aria-live="polite">
      <div class="step-title">
        <h3>{{ done ? '潜入成功' : lesson[0] }}</h3>
        <span>{{ done ? '教学完成' : step + 1 + ' / ' + lessons.length }}</span>
      </div>
      <div v-if="field" class="training-map">
        <svg viewBox="0 0 440 160" aria-hidden="true">
          <rect width="440" height="160" fill="url(#tiles)" />
          <path d="M0 8H440M0 152H440" stroke="url(#hatch)" stroke-width="16" />
          <path d="M0 64H440M0 116H440" stroke="#ededed" stroke-width="2" stroke-dasharray="13 8" />
          <use href="#machine" x="23" y="34" />
          <use href="#box" x="62" y="34" />
          <use href="#box" x="223" y="130" />
          <use href="#box" x="262" y="130" />
          <use href="#machine" x="419" y="130" />
          <use href="#terminal" x="390" y="88" />
          <text x="390" y="41" class="label">5 号</text>
          <g v-if="!done" :transform="step < 2 ? 'translate(180 90)' : 'translate(300 90) scale(-1 1)'">
            <path
              d="M0 0 113 -66Q147 0 113 54Z"
              fill="white"
              fill-opacity=".78"
              stroke="white"
              stroke-width="2"
            />
            <path d="M21 -6 31 0 21 6Z" fill="white" stroke="#111" stroke-width="2" />
            <use href="#hat" />
          </g>
          <path
            v-if="step === 0 || step === 6"
            :d="step === 0 ? 'M78 90h59' : 'M201 90H370'"
            fill="none"
            stroke="#171717"
            stroke-width="3"
            stroke-linecap="round"
            stroke-dasharray="2 7"
          />
          <g :transform="'translate(' + position + ' 90)'">
            <circle v-if="step === 6 || step === 7" r="26" fill="#fff" stroke="#111" stroke-dasharray="4 3" />
            <use href="#spy" :opacity="step === 6 || step === 7 ? 0.56 : 1" />
            <text class="label" y="-32">{{ step === 6 ? '隐身' : '你' }}</text>
          </g>
          <g v-if="step === 1">
            <rect x="167" y="33" width="26" height="26" rx="6" fill="#111" stroke="white" stroke-width="2" />
            <text x="180" y="52" text-anchor="middle" font-size="18" font-weight="800" fill="white">E</text>
          </g>
          <text v-if="done" class="label" x="220" y="96">已回到安全起点</text>
        </svg>
        <button
          v-if="step === 0 || step === 6"
          class="spot"
          :class="{ goal: step === 6 }"
          :aria-label="step === 0 ? '走到虚线圈' : '5 号电脑'"
          @click="act()"
        ></button>
        <button
          v-if="step === 0"
          class="danger"
          aria-label="走进白色扇区"
          @click="warning = '这里会被发现，再试试白帽子背后的虚线圈。'"
        ></button>
      </div>
      <div v-else class="receipt">
        <template v-if="step === 2 || step === 3">
          <div><b>苹果　AAPL</b><span>模拟报价 · 1×</span></div>
          <div>
            <span>{{ step === 2 ? '$200.00' : '$206.00' }} × 10 股</span>
            <span>手续费 {{ step === 2 ? '$2.00' : '$2.06' }}</span>
          </div>
          <div>
            <b>{{ step === 2 ? '合计支付' : '合计到账' }}</b
            ><strong>{{ step === 2 ? '$2,002.00' : '$2,057.94' }}</strong>
          </div>
        </template>
        <template v-else>
          <div>
            <b>可花收益</b><strong>{{ usd(profit) }}</strong>
          </div>
          <div>
            <span><Glyph name="smoke" /> 烟雾弹 × 1</span><b>−{{ usd(smoke.Price) }}</b>
          </div>
          <div>
            <b>购买后剩余</b><strong>{{ usd(balance) }}</strong>
          </div>
        </template>
      </div>
      <p v-if="done">
        {{ sold ? '已卖出对方 3 股，款项归对方。' : '已偷到 $20。' }}你剩余
        {{ usd(balance) }} 可花收益。正式游戏仅工作日
        08:00–18:00（UTC+8）可以偷取或强制卖股。成功后对方工位受保护 60 分钟。
      </p>
      <p v-else>{{ warning || lesson[1] }}</p>
    </div>
    <button v-if="step === 7" class="alternative" @click="act(true)">卖出对方的苹果 3 股</button>
    <div class="steps">
      <button class="back" :disabled="!step" @click="go(done ? 0 : step - 1)">
        {{ done ? '再练一次' : '上一步' }}
      </button>
      <button class="perform" @click="act()">
        {{ done ? '返回工厂' : lesson[2] }}
        <kbd v-if="!done && lesson[3]">{{ lesson[3] }}</kbd>
      </button>
    </div>
    <small>教学不影响账户和排行，市场照常运行。</small>
  </section>
</template>

<style scoped>
.track,
.step-title,
.steps,
.receipt div,
.perform {
  display: flex;
  align-items: center;
}
.track {
  gap: 5px;
}
.track i {
  height: 4px;
  border-radius: 3px;
  background: #e2e2e2;
  flex: 1;
}
.track .passed {
  background: var(--ink);
}
.step-title,
.receipt div {
  justify-content: space-between;
  gap: 6px;
}
.step-title {
  margin: 16px 0 12px;
}
.training h3 {
  font-size: 18px;
  margin: 0;
}
.step-title span {
  font-size: 13px;
  color: var(--dim);
  flex: none;
}
.training-map,
.receipt {
  position: relative;
  overflow: hidden;
  border-radius: 12px;
}
.training-map svg {
  display: block;
  width: 100%;
}
.label {
  font-weight: 800;
  font-size: 16px;
  text-anchor: middle;
  fill: #111;
  stroke: white;
  stroke-width: 4px;
  paint-order: stroke;
}
.spot,
.danger {
  position: absolute;
  top: 56.25%;
  translate: -50% -50%;
}
.spot {
  left: 31.82%;
  width: 10%;
  aspect-ratio: 1;
  border: 2px dashed #111;
  border-radius: 50%;
  background: #fffc;
}
.spot.goal {
  left: 88.64%;
  background: none;
  width: 20%;
}
.spot:hover {
  box-shadow: 0 0 0 3px white;
}
.danger {
  left: 60%;
  width: 22%;
  height: 44%;
}
.receipt {
  background: repeating-linear-gradient(135deg, #292929 0px 5px, #242424 5px 10px);
  display: grid;
  color: white;
  padding: 14px 20px;
  min-height: 156px;
  font-size: 14px;
}
.receipt span {
  color: #eee;
}
.receipt div:last-child {
  border-top: 1px dashed #999;
  padding-top: 10px;
}
.receipt strong {
  font-size: 22px;
}
.training p {
  font-size: 14px;
  min-height: 72px;
  line-height: 1.7;
  margin: 15px 0;
  color: var(--ink);
}
.training small {
  display: block;
  font-size: 12px;
  color: var(--dim);
  margin-top: 11px;
  text-align: center;
}
.steps {
  gap: 9px;
}
.steps button,
.alternative {
  border: 1px solid #ccc;
  border-radius: 10px;
  min-height: 45px;
  font-size: 14px;
  font-weight: 650;
}
.alternative {
  width: 100%;
  margin-bottom: 8px;
}
.back {
  flex: 1;
}
.perform {
  flex: 2.5;
  background: var(--ink);
  color: white;
  border-color: var(--ink);
  justify-content: center;
  gap: 8px;
}
.perform:hover {
  background: #383838;
}
.back:enabled:hover,
.alternative:hover {
  background: #eee;
}
kbd {
  border: 1px solid #aaa;
  font-size: 12px;
  padding: 1px 5px;
  border-radius: 4px;
}
@media (max-width: 415px) {
  .training h3 {
    font-size: 16px;
  }
  .receipt {
    padding: 11px;
    font-size: 12px;
    min-height: 125px;
  }
  .receipt strong {
    font-size: 18px;
  }
  .training p {
    font-size: 13px;
  }
  .training small {
    font-size: 11px;
  }
}
</style>
