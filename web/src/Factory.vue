<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { usd, type Desk, type Plan } from './market'
import Glyph from './Glyph.vue'
import Mascot from './Mascot.vue'
import FactoryMap from './FactoryMap.vue'

const props = defineProps<{ desk: Desk; plan: Plan; pending: boolean; covered: boolean }>()
const emit = defineEmits<{
  order: [kind: string, extra?: object]
  show: [name: 'exchange' | 'shop' | 'wallet' | 'log' | 'cup' | 'events']
  say: [message: string]
}>()
const zoom = ref(false)
const sceneMap = ref<InstanceType<typeof FactoryMap>>()
const reducedMotion = window.matchMedia('(prefers-reduced-motion: reduce)')
const frame = ref(0)
const floor = computed(() => props.desk.Floor)
const you = computed(() => floor.value.Self)
const target = computed(() => floor.value.Nearby)
const enemy = computed(() => target.value >= 0 && target.value !== props.desk.Me)
const players = computed(() => props.desk.Seats.map((s, i) => ({ ...s, id: i })).filter((s) => s.Active))
const groups = computed(() => [0, 1, 2, 3].map((c) => players.value.filter((s) => s.id % 4 === c)))
const live = computed(() => props.desk.Phase === 'live')
const canPlay = computed(() => live.value && !props.desk.Watching)
const serverNow = computed(() => props.desk.Raid.Now + (frame.value - floor.value.Tick) * props.plan.TickMS)
const open = computed(() => props.desk.Raid.Open && serverNow.value < props.desk.Raid.ChangeAt)
const schedule = computed(() => {
  const raid = props.desk.Raid
  if (serverNow.value >= raid.ChangeAt) return '同步工位状态…'
  if (open.value) return '工作日 08:00–18:00 可偷'
  const next = new Date(raid.ChangeAt + 8 * 3600_000).toISOString().slice(5, 10).replace('-', '/')
  return raid.Reason + ' · ' + next + ' 08:00 开放'
})
function protection(i: number) {
  const seconds = Math.ceil((props.desk.Seats[i].SafeUntil - serverNow.value) / 1000)
  if (seconds <= 0) return ''
  return Math.floor(seconds / 60) + ':' + String(seconds % 60).padStart(2, '0')
}
const remaining = (until: number) =>
  Math.max(0, Math.ceil(((until - frame.value) * props.plan.TickMS) / 1000))
const rest = computed(() => remaining(you.value.Stunned))
const cloak = computed(() => remaining(you.value.Hidden))
const blocked = computed(() => props.pending || props.desk.Paused || rest.value > 0)
const closeTarget = computed(() => {
  let nearest = -1
  let limit = 2
  props.plan.Routes.forEach((route, i) => {
    if (floor.value.Down[i] > frame.value) return
    const g = route[Math.floor(frame.value / props.plan.Pace) % route.length]
    const columns = props.plan.Grid[0].length
    const dx = (you.value.Cell % columns) - (g.Cell % columns)
    const dy = Math.floor(you.value.Cell / columns) - Math.floor(g.Cell / columns)
    const distance = dx * dx + dy * dy
    if (distance > limit || (!cloak.value && [dx, dy, -dx, -dy][g.Facing] >= 0)) return
    // A diagonal strike needs both sides of the corner to be clear.
    if (dx && dy) {
      const x = g.Cell % columns
      const y = Math.floor(g.Cell / columns)
      if (props.plan.Grid[y][x + dx] !== '.' || props.plan.Grid[y + dy][x] !== '.') return
    }
    nearest = i
    limit = distance
  })
  return nearest
})
const status = computed(() => {
  if (rest.value) return '被发现，休整 ' + rest.value + ' 秒'
  if (cloak.value) return '隐身剩余 ' + cloak.value + ' 秒'
  if (you.value.Alert) return '正在暴露！快离开白色扇区'
  if (closeTarget.value >= 0) return '已绕至背后，按 E 击杀'
  if (enemy.value) return '已抵达 ' + (target.value + 1) + ' 号工位'
  if (you.value.Path?.length) return '前往目标 · 空格停下'
  return '点地面移动，避开白色扇区'
})

let epoch = 0
let clock = 0
let keyTimer = 0
let held = ''
// Keep the DOM and action checks on server ticks. The per-frame work
// only changes transforms on the small number of visible sprites.
function animate(time: number) {
  if (document.hidden || props.covered || !live.value) return
  const now = floor.value.Tick + Math.max(0, time - epoch) / props.plan.TickMS
  const tick = Math.floor(now)
  const updated = tick !== frame.value
  frame.value = tick
  if (!reducedMotion.matches) {
    if (updated) nextTick(() => sceneMap.value?.paint(now))
    else sceneMap.value?.paint(now)
  }
  clock = requestAnimationFrame(animate)
}
watch(
  floor,
  (f) => {
    epoch = performance.now() - f.Partial
    frame.value = f.Tick
  },
  { immediate: true },
)
function send(kind: string, extra?: object) {
  if (blocked.value || !canPlay.value) return
  emit('order', kind, extra)
}
function move(cell: number) {
  if (!canPlay.value) {
    emit('say', '暂时不能操作该工位')
    return
  }
  if (rest.value) {
    emit('say', status.value)
    return
  }
  send('move', { To: cell })
}
function forward(key: string) {
  if (document.querySelector('dialog[open]')) return keyup()
  if (!key || blocked.value || !canPlay.value) return
  const columns = props.plan.Grid[0].length
  const directions: Record<string, number> = {
    w: -columns,
    a: -1,
    s: columns,
    d: 1,
    arrowup: -columns,
    arrowleft: -1,
    arrowdown: columns,
    arrowright: 1,
  }
  const p = you.value.Cell + directions[key]
  if (props.plan.Grid[Math.floor(p / columns)]?.[p % columns] === '.') move(p)
}
function keyup() {
  held = ''
  clearInterval(keyTimer)
}
function openMarket(name: 'exchange' | 'shop') {
  keyup()
  emit('show', name)
}
function stopMoving() {
  keyup()
  send('stop')
}
function keydown(e: KeyboardEvent) {
  if (
    e.metaKey ||
    e.altKey ||
    e.ctrlKey ||
    document.querySelector('dialog[open]') ||
    e.target instanceof HTMLInputElement
  )
    return
  const key = e.key.toLowerCase()
  if (['arrowup', 'arrowleft', 'arrowdown', 'arrowright', 'w', 'a', 's', 'd'].includes(key)) {
    e.preventDefault()
    if (e.repeat) return
    keyup()
    held = key
    forward(key)
    keyTimer = window.setInterval(() => forward(held), 260)
    return
  }
  if (e.repeat) return
  if (key === ' ' && you.value.Path?.length) {
    e.preventDefault()
    stopMoving()
  }
  if (key === 'e' && live.value && closeTarget.value >= 0) send('strike')
  if (key === '1' && live.value && you.value.Smokes && !cloak.value) send('smoke')
  if (key === '2' && live.value && you.value.Pulses) send('pulse')
  if (key === 'b' && canPlay.value) {
    openMarket('exchange')
  }
}
function pause() {
  keyup()
  cancelAnimationFrame(clock)
  if (!document.hidden && !props.covered && live.value) clock = requestAnimationFrame(animate)
}
watch([() => props.covered, live], pause)
onMounted(() => {
  pause()
  window.addEventListener('keydown', keydown)
  window.addEventListener('keyup', keyup)
  window.addEventListener('blur', keyup)
  document.addEventListener('visibilitychange', pause)
})
onBeforeUnmount(() => {
  keyup()
  cancelAnimationFrame(clock)
  window.removeEventListener('keydown', keydown)
  window.removeEventListener('keyup', keyup)
  window.removeEventListener('blur', keyup)
  document.removeEventListener('visibilitychange', pause)
})
</script>
<template>
  <div class="workshop">
    <div class="scene" :class="{ crowded: players.length > 4 }">
      <div v-for="(group, corner) in groups" :key="corner" class="corner" :class="'slot-' + corner">
        <div
          v-for="seat in group"
          :key="seat.id"
          class="operator"
          :class="{ mine: seat.id === desk.Me && !desk.Watching }"
        >
          <Mascot :seat="corner" />
          <div class="identity">
            <b :title="seat.Name">{{ seat.id + 1 }} · {{ seat.Name || '空位' }}</b>
            <span>{{ seat.Name ? usd(seat.Equity) : '等待同事' }}</span>
          </div>
          <div class="points">
            <b v-if="protection(seat.id)" class="shield"><Glyph name="shield" />{{ protection(seat.id) }}</b>
            <small>{{
              seat.id === desk.Me ? '自己' : seat.Bot ? '人机' : seat.Online ? '在线' : '离线'
            }}</small>
          </div>
        </div>
      </div>
      <div class="station">
        <span class="beacon"></span> 白帽巡逻 {{ floor.Down.filter((n) => n <= frame).length }} /
        {{ floor.Down.length }}
      </div>
      <div class="map-frame">
        <div class="space">
          <FactoryMap
            ref="sceneMap"
            :desk="desk"
            :plan="plan"
            :tick="frame"
            :target="live && canPlay && !rest ? closeTarget : -1"
            :zoom="zoom"
            @move="move"
            @inspect="emit('say', $event)"
          />
        </div>
      </div>
      <div class="legend">
        <span>战争迷雾</span>
        <button @click="zoom = !zoom" :aria-pressed="zoom">
          <Glyph name="zoom" />{{ zoom ? '还原' : '放大' }}
        </button>
      </div>
    </div>
    <aside class="control" aria-label="工厂操作区" tabindex="0">
      <slot />
      <section class="paper">
        <div class="tools">
          <button :disabled="desk.Watching" @click="emit('show', 'wallet')">
            <Glyph name="wallet" />持仓
          </button>
          <button :disabled="desk.Watching" @click="emit('show', 'log')"><Glyph name="log" />成交</button>
          <button @click="emit('show', 'cup')"><Glyph name="cup" />排行</button>
        </div>
        <template v-if="canPlay">
          <div class="accounts">
            <div>
              <span>可用美元</span><strong>{{ usd(desk.Wallet.Cash) }}</strong>
            </div>
            <div>
              <span>可花收益</span><strong>{{ usd(floor.Profit) }}</strong>
            </div>
          </div>
          <div class="dividend">
            <div>
              <span>待收分红</span><b>{{ usd(desk.Wallet.Pending) }}</b>
              <small>{{
                desk.Wallet.Pending >= 54000
                  ? '已满，收取后继续累积'
                  : desk.Hourly
                    ? '每小时约 ' + usd(desk.Hourly) + ' · 收取后防偷'
                    : desk.Demo
                      ? '练习存档 · 持股可分红'
                      : '持有股票，离线也有分红'
              }}</small>
            </div>
            <button
              :disabled="pending || desk.Paused || !desk.Wallet.Pending"
              @click="emit('order', 'collect')"
              aria-label="收取分红"
            >
              收取
            </button>
          </div>
          <div class="shop-actions">
            <button class="trade" @click="openMarket('exchange')"><Glyph name="trend" />炒股</button>
            <button @click="openMarket('shop')"><Glyph name="bag" />道具商店</button>
          </div>
          <div class="schedule" :class="{ closed: !open }">
            <Glyph :name="open ? 'clock' : 'shield'" />
            <span>{{ schedule }}</span
            ><small>UTC+8</small>
          </div>
          <div class="infiltrate" v-if="enemy">
            <h3>{{ target + 1 }} 号工位 · {{ desk.Seats[target].Name }}</h3>
            <p v-if="!open">保护期间不能偷取或卖出对方的股票。</p>
            <p v-else-if="protection(target)">工位保护剩余 {{ protection(target) }}</p>
            <template v-else>
              <p v-if="floor.Stealable">
                {{
                  floor.StealBps === 2500
                    ? '双方实力相当'
                    : floor.StealBps > 2500
                      ? '你的净资产较低'
                      : '你的净资产较高'
                }}，最多可偷 {{ usd(Math.floor((32000 * floor.StealBps) / 10000)) }}
              </p>
              <p v-else-if="floor.Stock.some(Boolean)">卖出款归对方，成功后回到起点</p>
              <button
                v-if="floor.Stealable"
                class="loot"
                :disabled="blocked"
                @click="send('steal', { Target: target + 1 })"
              >
                偷取收益 {{ usd(floor.Stealable) }} · {{ floor.StealBps / 100 }}%
              </button>
              <div
                v-if="floor.Stock.some(Boolean)"
                class="sale-options"
                role="group"
                aria-label="可卖出的股票"
              >
                <template v-for="(n, i) in floor.Stock" :key="i">
                  <button
                    v-if="n"
                    :disabled="blocked"
                    @click="send('liquidate', { Target: target + 1, Asset: i })"
                  >
                    卖出{{ desk.Assets[i].Name }} {{ n }} 股
                  </button>
                </template>
              </div>
              <p v-if="!floor.Stock.some(Boolean) && !floor.Stealable">
                对方暂时没有可偷的收益或可卖的股票。
              </p>
            </template>
            <button
              v-if="!open || protection(target) || (!floor.Stock.some(Boolean) && !floor.Stealable)"
              @click="move(plan.Spawns[desk.Me])"
              :disabled="blocked"
            >
              走回自己工位
            </button>
          </div>
          <div class="field-status" v-else>
            <div class="progress">
              <h3>今日潜入</h3>
              <b>{{ floor.Players[desk.Me].Hits }} / {{ players.length - 1 }}</b>
            </div>
            <div class="targets" :class="{ many: players.length > 4 }">
              <button
                v-for="{ id: i, Name: name } in players"
                :key="i"
                :title="protection(i) ? name + ' · 受保护 ' + protection(i) : name"
                :class="{ complete: protection(i) }"
                @click="move(i === desk.Me ? plan.Spawns[i] : plan.Desks[i])"
                :disabled="blocked"
              >
                <Glyph v-if="protection(i)" name="shield" />{{
                  i === desk.Me ? '自己' : i + 1 + (protection(i) ? '' : ' 号')
                }}
              </button>
            </div>
            <p v-if="protection(desk.Me)">我的工位受保护 · {{ protection(desk.Me) }}</p>
            <p v-else>
              {{ open ? '潜入后可偷分红、利润或卖出对手股票。' : '工位受保护，持仓照常涨跌和分红。' }}
            </p>
          </div>
          <div class="action-set">
            <div class="hint" role="status" :class="{ alert: you.Alert || rest }">{{ status }}</div>
            <div class="attack-row">
              <button :disabled="!live || blocked || closeTarget < 0" @click="send('strike')" class="strike">
                <Glyph name="skull" />{{ cloak ? '近身击杀' : '背后击杀' }} <kbd>E</kbd>
              </button>
              <button :disabled="!you.Path?.length || blocked" @click="stopMoving" aria-label="停止移动">
                <Glyph name="stop" />停步
              </button>
            </div>
            <div class="inventory">
              <button :disabled="blocked || !you.Smokes || !!cloak" @click="send('smoke')">
                <Glyph name="smoke" />烟雾 ×{{ you.Smokes }}
              </button>
              <button :disabled="blocked || !you.Pulses" @click="send('pulse')">
                <Glyph name="pulse" />脉冲 ×{{ you.Pulses }}
              </button>
              <button @click="emit('show', 'shop')">
                <Glyph name="shield" />{{ you.Locked ? '已加锁' : you.Installed ? '已消耗' : '未加锁' }}
              </button>
            </div>
          </div>
          <button class="record" @click="emit('show', 'events')">
            <Glyph name="log" /><span>{{ you.Messages?.[0] || '行动记录 · 击杀 ' + you.Kills + ' 次' }}</span
            ><b>›</b>
          </button>
        </template>
      </section>
    </aside>
  </div>
</template>
<style scoped>
.workshop {
  display: grid;
  min-height: 0;
  grid-template-rows: minmax(0, 1fr);
  overflow: hidden;
  grid-template-columns: minmax(0, 1fr) clamp(290px, 25vw, 332px);
  gap: 18px;
  background: #202020;
  color: white;
  padding: 0 17px 0 14px;
  border: 2px solid #111;
  border-radius: 24px;
  box-shadow:
    0 4px #080808,
    0 14px 25px #0002;
}
.scene {
  display: grid;
  grid-template-areas: 'nw label ne' 'space space space' 'sw zoom se';
  grid-template-columns: minmax(0, 1fr) auto minmax(0, 1fr);
  grid-template-rows: auto minmax(0, 1fr) auto;
  min-height: 0;
  align-content: center;
  align-items: center;
  min-width: 0;
}
.operator,
.points,
.station,
.legend,
.legend button,
.tools,
.paper button,
.accounts,
.progress,
.shop-actions,
.targets,
.attack-row,
.inventory,
.record {
  display: flex;
  align-items: center;
}
.operator {
  gap: 10px;
  padding: 9px 4px;
  min-width: 0;
}
.operator .mascot {
  width: 46px;
}
.operator .identity {
  min-width: 0;
  line-height: 1.4;
}
.identity b,
.identity span,
.points b,
.points small {
  display: block;
  font-size: 14px;
}
.identity b {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.identity span {
  color: #cecece;
  font-size: 13px;
}
.points {
  flex-direction: column;
  gap: 2px;
  flex: none;
  border-left: 1px solid #555;
  padding-left: 12px;
}
.points small {
  color: #ccc;
  font-size: 11px;
}
.slot-0 {
  grid-area: nw;
}
.slot-1 {
  grid-area: ne;
}
.slot-2 {
  grid-area: sw;
}
.slot-3 {
  grid-area: se;
}
.slot-1 .operator,
.slot-3 .operator {
  flex-direction: row-reverse;
  text-align: right;
}
.slot-1 .points,
.slot-3 .points {
  border-left: none;
  border-right: 1px solid #555;
  padding: 0 12px 0 0;
}
.station,
.legend {
  gap: 9px;
  justify-content: center;
  color: #ccc;
  font-size: 13px;
}
.station {
  grid-area: label;
}
.beacon {
  background: #fff;
  width: 7px;
  height: 7px;
  border-radius: 50%;
  box-shadow: 0 0 0 4px #fff2;
}
.legend {
  grid-area: zoom;
}
.legend button {
  gap: 5px;
  min-height: 36px;
  color: white;
}
.legend svg {
  width: 15px;
}
.map-frame {
  grid-area: space;
  container-type: size;
  min-width: 0;
  min-height: 0;
  width: 100%;
  height: 100%;
  display: grid;
  place-items: center;
  grid-template-columns: minmax(0, 1fr);
  grid-template-rows: minmax(0, 1fr);
}
.space {
  width: min(100cqw, calc(100cqh * 27 / 17));
  aspect-ratio: 27/17;
  outline: 1px solid #656565;
  border-radius: 11px;
  overflow: hidden;
  background: #393939;
}
.control {
  min-width: 0;
  min-height: 0;
  overflow: auto;
  overscroll-behavior: contain;
  scrollbar-width: thin;
  scrollbar-color: #767676 transparent;
  padding: 14px 0 17px;
  display: flex;
  flex-direction: column;
  gap: 12px;
}
.control :deep(.match) {
  display: grid;
  justify-items: center;
  align-content: center;
  gap: 7px;
  border: 0;
}
.control :deep(.phase) {
  margin: 0;
}
.control :deep(.round-title span) {
  color: #c6c6c6;
  display: inline;
}
.control :deep(.round-title i) {
  display: inline;
}
.paper {
  color: #171717;
  background: #fff;
  flex: 1;
  display: flex;
  flex-direction: column;
  justify-content: space-between;
  gap: 12px;
  padding: 13px 17px;
  border-radius: 15px;
  font-size: 14px;
}
.paper button {
  gap: 6px;
  justify-content: center;
  min-height: 38px;
  font-weight: 650;
  border-radius: 9px;
}
.paper button:hover:enabled {
  background: #e5e5e5;
  color: black;
}
.tools {
  gap: 4px;
  margin: -3px -7px 0;
  border-bottom: 1px solid #ddd;
  padding-bottom: 5px;
}
.tools button {
  flex: 1;
  font-size: 13px;
}
.tools svg,
.inventory svg {
  width: 16px;
}
.accounts,
.progress {
  justify-content: space-between;
}
.accounts span {
  font-size: 13px;
  color: #606060;
}
.accounts strong {
  display: block;
  font-size: clamp(17px, 1.53vw, 21px);
  letter-spacing: -0.03em;
  margin-top: 4px;
}
.accounts > div + div {
  text-align: right;
}
.shop-actions,
.targets,
.attack-row,
.inventory {
  gap: 6px;
}
.shop-actions button,
.targets button,
.attack-row button,
.inventory button,
.infiltrate button {
  flex: 1;
  border: 1px solid #cfcfcf;
}
.shop-actions button {
  min-height: 44px;
  font-size: 15px;
}
.shop-actions .trade,
.attack-row .strike,
.infiltrate .loot {
  background: #191919;
  color: white;
  border-color: #191919;
}
.field-status,
.infiltrate {
  padding: 13px;
  background: #f1f1f1;
  border-radius: 12px;
}
.field-status h3,
.infiltrate h3 {
  margin: 0;
  font-size: 15px;
  overflow-wrap: anywhere;
}
.progress b {
  font-size: 16px;
}
.targets {
  margin: 11px 0 8px;
}
.targets button {
  background: white;
  font-size: 13px;
  min-height: 34px;
  border-radius: 7px;
}
.targets button.complete {
  background: #dedede;
  color: #555;
}
.paper p {
  font-size: 13px;
  color: #555;
  line-height: 1.55;
}
.infiltrate {
  display: flex;
  flex-direction: column;
  gap: 5px;
}
.infiltrate button {
  min-height: 32px;
  background: #fff;
}
.sale-options {
  display: grid;
  gap: 5px;
  max-height: 128px;
  padding: 3px;
  overflow-y: auto;
}
.sale-options button {
  padding: 3px;
  font-size: 13px;
}
.hint {
  margin-bottom: 9px;
  font-weight: 650;
}
.alert {
  background: repeating-linear-gradient(135deg, #111, #111 4px, #323232 4px, #323232 7px);
  color: white;
  border-radius: 4px;
  padding: 5px;
}
.attack-row .strike {
  flex: 1.8;
}
kbd {
  border: 1px solid #aaa;
  padding: 1px 4px;
  border-radius: 4px;
  font-size: 11px;
}
.inventory {
  margin-top: 7px;
  gap: 4px;
}
.inventory button {
  font-size: 12px;
  gap: 3px;
  min-height: 35px;
}
.paper .record {
  justify-content: space-between;
  padding: 4px 0 0;
  font-size: 12px;
  gap: 5px;
  min-height: 32px;
  border-top: 1px solid #ddd;
  border-radius: 0;
  color: #444;
}
.record span {
  flex: 1;
  text-align: left;
  line-height: 1.4;
}
.record b {
  font-size: 20px;
}
@media (max-width: 1050px) and (min-width: 801px) {
  .workshop {
    gap: 12px;
    padding: 0 12px;
    grid-template-columns: minmax(0, 1fr) 275px;
  }
  .paper {
    padding: 12px;
    gap: 10px;
  }
  .legend span {
    display: none;
  }
  .operator {
    gap: 5px;
  }
  .operator .mascot {
    width: 36px;
  }
  .points {
    padding-left: 6px;
  }
  .slot-1 .points,
  .slot-3 .points {
    padding-right: 6px;
  }
  .station {
    font-size: 11px;
  }
  .scene {
    row-gap: 12px;
  }
}
@media (max-width: 800px) {
  .workshop {
    grid-template-columns: minmax(0, 1fr);
    grid-template-rows: minmax(0, auto) minmax(0, 1fr);
    gap: 5px;
    border-radius: 15px;
    padding: 0 7px 7px;
  }
  .scene {
    height: min(calc(min(100vw, 570px) * 17 / 27 + 135px), 49dvh);
    grid-template-columns: minmax(0, 1fr) minmax(0, 1fr);
    grid-template-areas: 'nw ne' 'space space' 'sw se';
  }
  .operator {
    gap: 5px;
    padding: 6px 2px;
  }
  .operator .mascot {
    width: 34px;
  }
  .points {
    padding-left: 5px;
  }
  .slot-1 .points,
  .slot-3 .points {
    padding-right: 5px;
  }
  .identity b,
  .identity span,
  .points b,
  .points small {
    font-size: 11px;
  }
  .control {
    padding: 0;
    gap: 5px;
  }
  .hint {
    min-height: 35px;
  }
  .control :deep(.match) {
    display: flex;
    justify-content: space-between;
    align-items: center;
    gap: 2px;
  }
  .station,
  .legend span {
    display: none;
  }
  .scene {
    position: relative;
  }
  .legend {
    position: absolute;
    bottom: 1px;
    left: 50%;
    transform: translateX(-50%);
    font-size: 0;
  }
  .legend button {
    gap: 0;
    padding: 0 7px;
  }
  .paper {
    padding: 10px 12px;
    gap: 9px;
    display: grid;
    grid-template-columns: 1fr 1.1fr;
    border-radius: 11px;
  }
  .accounts,
  .tools,
  .shop-actions,
  .record {
    grid-column: 1/-1;
  }
  .tools button {
    min-height: 29px;
  }
  .accounts strong {
    display: inline;
    font-size: 15px;
    margin-left: 4px;
  }
  .accounts span {
    font-size: 12px;
  }
  .shop-actions button {
    min-height: 36px;
  }
  .field-status,
  .infiltrate {
    padding: 8px;
  }
  .targets {
    display: grid;
    grid-template-columns: 1fr 1fr;
    gap: 4px;
    margin: 6px 0;
  }
  .targets button {
    min-height: 30px;
    font-size: 12px;
  }
  .field-status h3,
  .infiltrate h3,
  .progress b,
  .hint {
    font-size: 13px;
  }
  .field-status p,
  .infiltrate p,
  .infiltrate button {
    font-size: 11px;
  }
  .attack-row .strike {
    flex: 2;
  }
  .paper .attack-row button {
    gap: 3px;
    font-size: 12px;
    min-height: 34px;
  }
  .attack-row kbd,
  .attack-row button:last-child svg {
    display: none;
  }
  .inventory {
    display: grid;
    grid-template-columns: 1fr 1fr;
    margin-top: 6px;
  }
  .inventory button {
    min-height: 28px;
    font-size: 11px;
  }
  .inventory button:last-child {
    grid-column: span 2;
  }
  .inventory svg,
  .attack-row svg {
    width: 14px;
  }
  .paper .record {
    min-height: 26px;
  }
}
@media (max-width: 380px) {
  .paper {
    padding: 9px 7px;
    gap: 6px;
  }
  .operator .mascot {
    width: 24px;
  }
  .operator {
    gap: 3px;
  }
  .points small {
    display: none;
  }
  .points b {
    font-size: 10px;
  }
  .accounts strong {
    font-size: 13px;
  }
  .control :deep(.round-title span),
  .control :deep(.round-title i) {
    display: none;
  }
  .inventory button {
    font-size: 10px;
  }
}

.corner {
  min-width: 0;
}
.targets.many {
  display: grid;
  grid-template-columns: repeat(4, 1fr);
  gap: 4px;
}
.crowded .operator {
  padding: 2px 4px;
  gap: 7px;
}
.crowded .operator .mascot {
  width: 25px;
}
.crowded .operator .identity,
.crowded .points {
  display: flex;
  align-items: center;
  gap: 7px;
  flex-direction: row;
}
.crowded .identity b,
.crowded .identity span,
.crowded .points b {
  font-size: 12px;
}
.crowded .identity span,
.crowded .points b {
  white-space: nowrap;
}
.crowded .points {
  padding: 0 5px;
}
.crowded .operator.mine .identity b {
  text-decoration: underline;
  text-underline-offset: 3px;
}
@media (max-width: 1050px) {
  .crowded .operator .mascot {
    display: none;
  }
  .crowded .operator {
    gap: 3px;
  }
  .crowded .operator .identity,
  .crowded .points {
    gap: 3px;
  }
  .crowded .identity b,
  .crowded .identity span,
  .crowded .points b,
  .crowded .points small {
    font-size: 11px;
  }
  .crowded .points {
    padding: 0 3px;
  }
}
@media (max-width: 800px) {
  .targets.many {
    grid-template-columns: repeat(4, minmax(0, 1fr));
    gap: 3px;
  }
  .targets.many button {
    font-size: 11px;
    letter-spacing: -0.4px;
    white-space: nowrap;
    min-height: 33px;
  }
  .crowded .points {
    flex-direction: column;
    gap: 0;
  }
  .crowded .identity {
    flex-wrap: wrap;
  }
  .crowded .operator .identity {
    display: block;
  }
  .crowded .operator {
    padding: 2px 4px;
    gap: 6px;
  }
  .crowded .points small {
    display: block;
    font-size: 10px;
  }
  .crowded .operator .mascot {
    display: block;
    width: 22px;
  }
}
@media (max-width: 375px) {
  .crowded .operator .mascot {
    display: none;
  }
}
.dividend,
.schedule,
.points .shield {
  display: flex;
  align-items: center;
  gap: 5px;
  font-variant-numeric: tabular-nums;
}
.schedule,
.dividend {
  grid-column: 1/-1;
  font-size: 13px;
}
.dividend {
  justify-content: space-between;
  border-block: 1px dashed #ccc;
  padding: 8px 0;
}
.dividend b {
  margin-left: 8px;
  font-size: 16px;
}
.dividend small {
  display: block;
  margin-top: 2px;
  font-size: 12px;
  color: #555;
}
.dividend button {
  background: var(--ink);
  color: white;
  min-width: 60px;
  min-height: 34px;
}
.dividend button:disabled {
  background: #eee;
  color: #666;
  opacity: 1;
}
.schedule {
  justify-content: center;
  line-height: 1.4;
  font-weight: 600;
}
.schedule small {
  font-size: 10px;
  font-weight: 500;
  color: #666;
}
.schedule svg {
  width: 16px;
  height: 16px;
}
.points .shield svg,
.targets button svg {
  width: 12px;
  height: 12px;
}
.schedule.closed {
  border-inline: 3px solid currentColor;
}
@media (max-width: 800px) {
  .dividend {
    padding: 5px 0;
  }
  .dividend button {
    min-height: 30px;
  }
  .schedule {
    font-size: 12px;
  }
  .targets button.complete {
    gap: 1px;
  }
}
@media (min-width: 801px) and (max-height: 840px) {
  .control {
    padding: 9px 0 11px;
    gap: 6px;
  }
  .control :deep(.match) {
    gap: 2px;
  }
  .paper {
    padding: 9px 15px;
    gap: 7px;
  }
  .tools button {
    min-height: 32px;
  }
  .dividend {
    padding: 6px 0;
  }
  .shop-actions button {
    min-height: 40px;
  }
  .field-status,
  .infiltrate {
    padding: 10px;
  }
  .targets {
    margin: 7px 0;
  }
  .hint {
    margin-bottom: 5px;
  }
}
.control > * {
  flex-shrink: 0;
}
.control:focus-visible {
  outline: 2px solid white;
  outline-offset: -2px;
}
.crowded .operator.mine .points small {
  background: white;
  color: #111;
  font-weight: 800;
  padding: 1px 5px;
  border-radius: 4px;
}
@media (max-width: 1050px) {
  .crowded .legend span {
    display: none;
  }
}
@media (max-width: 800px) {
  .control .paper {
    flex: 1 0 auto;
  }
  .control :deep(.match) {
    flex: none;
  }
}
@media (max-width: 800px) and (max-height: 705px) {
  .crowded .operator .identity {
    display: flex;
    flex-wrap: nowrap;
    flex: 0 1 auto;
    justify-content: start;
    gap: 5px;
  }
  .crowded .operator .identity span {
    font-size: 10px;
  }
  .crowded .slot-1 .identity,
  .crowded .slot-3 .identity {
    flex-direction: row-reverse;
  }
  .crowded .operator .mascot,
  .crowded .points small {
    display: none;
  }
  .crowded .operator {
    min-height: 22px;
    gap: 2px;
  }
  .crowded .identity b {
    min-width: 0;
  }
  .crowded .operator .points {
    border: 0;
    padding: 0;
  }
  .crowded .operator.mine .identity b {
    text-decoration: underline;
  }
  .crowded .legend button {
    min-height: 30px;
  }
}
@media (max-width: 800px) and (min-width: 530px) and (max-height: 520px) {
  .workshop {
    grid-template-columns: minmax(0, 1fr) 246px;
    grid-template-rows: minmax(0, 1fr);
    padding: 5px;
    gap: 9px;
  }
  .scene {
    height: 100%;
  }
  .control .paper {
    display: flex;
    padding: 8px;
    gap: 6px;
    font-size: 12px;
  }
  .control :deep(.round-title span),
  .control :deep(.round-title i) {
    display: none;
  }
  .accounts strong {
    display: block;
    margin: 0;
  }
  .control .schedule {
    font-size: 11px;
  }
}
</style>
