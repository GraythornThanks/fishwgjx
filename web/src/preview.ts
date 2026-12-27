import { ref, shallowRef, watch, type ComputedRef } from 'vue'
import { request } from './connection'
import type { March, Point } from './game'

export interface Preview {
  OK: boolean
  Reason: string
  Blocked: Point | null
  Cost: number
  Refund: number
  Count: number
}

export interface LayoutPiece extends Point {
  Kind: string
  Dir: number
  State: 'same' | 'build' | 'blocked' | 'omit'
  Reason?: string
}
export interface LayoutQuote extends Preview {
  Layout?: LayoutPiece[]
}
export interface HomeChange extends Point {
  Kind: string
  ID: number
  Dir: number
  Reason?: string
}
interface HomeResult {
  Guns: Point[] | null
  Route: Point[]
  Damaged: number
  Salvos: number
  Travel: number
  Won: boolean
}
export interface HomeQuote extends Preview {
  Home?: {
    Changes: HomeChange[] | null
    Skipped: number
    Current: HomeResult | null
    Proposed: HomeResult | null
    Note?: string
  }
}

export interface Plan extends Preview {
  Alternative?: March
  ExpansionDelay?: number
  March: March | null
  Forecast: {
    PilotDown: boolean
    Guard: number[]
    Won: boolean
    Rounds: number
    Active: number
    Damaged: number
  } | null
}

// Debounce continuous wall drags. Cancel pending requests and ignore a late
// result as soon as the order changes. The server checks the real order again.
export function usePreview<T = Preview>(
  order: ComputedRef<Record<string, unknown> | undefined>,
  context: ComputedRef<string>,
  endpoint: 'preview' | 'outlook' = 'preview',
) {
  const result = shallowRef<T>()
  const failed = shallowRef(false)
  // A shallow source makes Vue force the multi-source callback even if
  // the encoded order and its prerequisites survived a clock-only frame.
  const retry = ref(0)
  watch(
    [() => JSON.stringify(order.value), context, retry],
    ([body], previous, clean) => {
      // Keep the dated read-only chart in place while updating the same plan.
      // Removing it would reset the scroll position on every new world hour.
      if (endpoint !== 'outlook' || !body || previous?.[0] !== body) result.value = undefined
      failed.value = false
      if (!body) return
      const controller = new AbortController()
      const timer = window.setTimeout(async () => {
        try {
          const reply = await request<T>(endpoint, body, controller.signal)
          if (!controller.signal.aborted) result.value = reply
        } catch {
          if (!controller.signal.aborted) failed.value = true
        }
      }, 65)
      clean(() => {
        clearTimeout(timer)
        controller.abort()
      })
    },
    { immediate: true },
  )
  return { result, failed, refresh: () => retry.value++ }
}
