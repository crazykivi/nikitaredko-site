import { ref, onMounted, onUnmounted } from 'vue'
import { resolveApiUrl } from '../utils/apiUrl'

const isServerReachable = ref(true)
const lastCheck = ref<Date | null>(null)
const listeners = new Set<() => void>()

let pingTimer: ReturnType<typeof setInterval> | null = null
let inFlight: AbortController | null = null
let failCount = 0

const HEALTH_URL = '/api/cache/health'
const PING_INTERVAL = 30_000 // 30 секунд
const PING_TIMEOUT = 10_000 // 10 секунд на ответ
const FAIL_THRESHOLD = 2 // 2 попытки

function setReachable(value: boolean) {
  if (value !== isServerReachable.value) {
    isServerReachable.value = value
    listeners.forEach((cb) => cb())
  }
}

function registerFailure() {
  failCount++
  if (failCount >= FAIL_THRESHOLD) setReachable(false)
}

async function ping() {
  if (inFlight) return
  const controller = new AbortController()
  inFlight = controller
  const timeout = setTimeout(() => controller.abort('timeout'), PING_TIMEOUT)

  try {
    const res = await fetch(resolveApiUrl(HEALTH_URL), {
      method: 'GET',
      cache: 'no-store',
      signal: controller.signal,
    })
    // Живым считается любой ответ без 5xx (включая 429 от rate-лимита).
    // res.ok покрывает успешные ответы, где status может отсутствовать (моки/полифиллы).
    if (res.ok || res.status < 500) {
      failCount = 0
      setReachable(true)
    } else {
      registerFailure()
    }
    lastCheck.value = new Date()
  } catch {
    if (controller.signal.reason !== 'stop') {
      registerFailure()
      lastCheck.value = new Date()
    }
  } finally {
    clearTimeout(timeout)
    if (inFlight === controller) inFlight = null
  }
}

function start() {
  if (pingTimer) return
  ping()
  pingTimer = setInterval(ping, PING_INTERVAL)
}

function stop() {
  if (pingTimer) {
    clearInterval(pingTimer)
    pingTimer = null
  }
  if (inFlight) {
    inFlight.abort('stop')
    inFlight = null
  }
}

let refCount = 0

export function useServerStatus() {
  onMounted(() => {
    if (refCount === 0) start()
    refCount++
  })

  onUnmounted(() => {
    refCount--
    if (refCount === 0) stop()
  })

  return {
    isServerReachable,
    lastCheck,
    recheck: ping,
  }
}
