<script setup lang="ts">
import { ref, onMounted, onBeforeUnmount } from 'vue'
import { paintHorizon } from './horizon'
import Icon from './Icon.vue'

const props = defineProps<{ joining: boolean; error: string }>()
const code = defineModel<string>({ required: true })
const emit = defineEmits<{ enter: [] }>()
const sky = ref<HTMLCanvasElement>()
const entry = ref<HTMLInputElement>()
const invalid = ref('')
let observer: ResizeObserver | undefined
function normalize(e: Event) {
  const input = e.target as HTMLInputElement
  const clean = input.value
    .normalize('NFKC')
    .toUpperCase()
    .replace(/[\s-]+/g, '')
  if (input.value !== clean) input.value = clean
  code.value = clean
  invalid.value = ''
}
function submit() {
  if (props.joining) return
  if (!/^[A-Z2-7]{8}$/.test(code.value)) {
    invalid.value = '席位码为 8 位，使用字母或数字 2–7'
    entry.value?.focus()
    return
  }
  emit('enter')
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
    <form class="join" @submit.prevent="submit" novalidate>
      <div class="mark">
        <Icon name="hq" :size="65" />
        <h1>星野<span>前哨</span></h1>
      </div>
      <p v-if="invalid || error" id="codehelp" role="alert">{{ invalid || error }}</p>
      <p v-else id="codehelp">输入主机分配给你的 8 位席位码</p>
      <div class="joinActions">
        <input
          ref="entry"
          :value="code"
          @input="normalize"
          placeholder="席位码"
          aria-label="席位码"
          aria-describedby="codehelp"
          :aria-invalid="!!(invalid || error)"
          autocomplete="off"
          autocapitalize="characters"
          enterkeyhint="go"
          :spellcheck="false"
          maxlength="32"
          required
        />
        <button class="primary" :disabled="joining">{{ joining ? '连接中…' : '进入世界' }}</button>
      </div>
    </form>
  </div>
</template>

<style scoped>
.arrival {
  overflow: auto;
  align-items: safe center;
  justify-items: center;
  padding: 12px;
  overscroll-behavior: contain;
}
.horizon {
  position: fixed;
  width: 100%;
  height: 100%;
  inset: 0;
  pointer-events: none;
}
.join {
  position: relative;
  background: #112734f7;
  width: min(344px, 100%);
  border: 2px solid #53717c;
  box-shadow:
    0 0 0 3px #0b1926,
    0 7px 0 2px #0b1926ad,
    0 22px 50px #07162159;
  border-radius: 5px;
  padding: 20px 28px 29px;
  text-align: center;
}
.mark {
  display: flex;
  flex-direction: column;
  align-items: center;
  gap: 8px;
}
h1 {
  color: #f0fbf6;
  font-size: 30px;
  letter-spacing: 0.08em;
  text-shadow: 0 3px #091c29;
}
h1 span {
  color: var(--gold);
}
p {
  padding: 12px 0 18px;
  line-height: 1.5;
}
p[role='alert'] {
  color: #ffb499;
}
.joinActions {
  display: grid;
  gap: 12px;
}
input {
  width: 100%;
  min-height: 46px;
  font-weight: 600;
  color: var(--mint);
  font-size: 18px;
  letter-spacing: 0.18em;
  text-align: center;
  background: #0a1d28;
}
input::placeholder {
  color: #94adb5;
  font-weight: 400;
  font-size: 16px;
}
@media (max-height: 440px) {
  .join {
    padding: 14px 20px 18px;
  }
  .mark {
    flex-direction: row;
    justify-content: center;
    gap: 12px;
  }
  .mark .ico {
    width: 46px !important;
    height: 46px !important;
  }
  h1 {
    font-size: 23px;
  }
  p {
    font-size: 13px;
    padding: 6px 0 13px;
  }
  .joinActions {
    gap: 9px;
  }
}
@media (max-height: 255px), (max-width: 278px) {
  .arrival {
    padding: 7px;
  }
  .join {
    padding: 7px 11px 10px;
  }
  .mark .ico {
    width: 32px !important;
    height: 32px !important;
  }
  .mark {
    flex-direction: row;
    justify-content: center;
  }
  h1 {
    font-size: 19px;
  }
  p {
    padding: 4px 0 7px;
    font-size: 12px;
  }
  .joinActions {
    grid-template-columns: minmax(0, 1fr) auto;
    gap: 6px;
  }
  input {
    min-height: 44px;
    font-size: 16px;
    letter-spacing: 0.05em;
    padding: 0 3px;
  }
  .primary {
    padding: 0 9px;
    font-size: 14px;
  }
}
@media (max-height: 121px) {
  .mark {
    display: none;
  }
}
</style>
