import { reactive, watch } from 'vue'

export interface PetStats {
  enabled: boolean
  name: string
  mood: number
  energy: number
  hunger: number
  level: number
  xp: number
  lastSeenAt: number
  lastFedAt: number
  lastPetAt: number
}

const STORAGE_KEY = 'nikitaredko.pet.v2'
const clamp = (value: number) => Math.min(100, Math.max(0, Number.isFinite(value) ? value : 0))
const defaults = (): PetStats => ({ enabled: false, name: 'Кодик', mood: 78, energy: 82, hunger: 68, level: 1, xp: 0, lastSeenAt: Date.now(), lastFedAt: 0, lastPetAt: 0 })

function load(): PetStats {
  if (typeof window === 'undefined') return defaults()
  try {
    const raw = localStorage.getItem(STORAGE_KEY) ?? localStorage.getItem('nikitaredko.pet.v1')
    if (!raw) return defaults()
    const value = JSON.parse(raw) as Partial<PetStats>
    const base = defaults()
    const stats = { ...base, ...value }
    stats.mood = clamp(Number(stats.mood))
    stats.energy = clamp(Number(stats.energy))
    stats.hunger = clamp(Number(stats.hunger))
    stats.xp = Math.max(0, Number(stats.xp) || 0)
    stats.level = Math.floor(stats.xp / 60) + 1
    stats.name = typeof stats.name === 'string' && stats.name.trim() ? stats.name.slice(0, 24) : base.name
    if (stats.enabled && Number.isFinite(stats.lastSeenAt)) {
      const minutes = Math.min(1440, Math.max(0, Date.now() - stats.lastSeenAt) / 60_000)
      stats.hunger = clamp(stats.hunger - minutes * .18)
      stats.mood = clamp(stats.mood - minutes * .06)
      stats.energy = clamp(stats.energy + minutes * .12)
    }
    stats.lastSeenAt = Date.now()
    return stats
  } catch { return defaults() }
}

export const petStats = reactive<PetStats>(load())
let saveTimer: ReturnType<typeof setTimeout> | undefined
watch(petStats, () => {
  if (typeof window === 'undefined') return
  clearTimeout(saveTimer)
  saveTimer = setTimeout(() => {
    try { localStorage.setItem(STORAGE_KEY, JSON.stringify(petStats)) } catch { /* Storage is optional. */ }
  }, 250)
}, { deep: true })

function reward(amount: number) {
  petStats.xp += amount
  petStats.level = Math.floor(petStats.xp / 60) + 1
}
export function togglePet() { petStats.enabled = !petStats.enabled; petStats.lastSeenAt = Date.now() }
export function feedPet() {
  const now = Date.now()
  if (now - petStats.lastFedAt < 20_000) return { ok: false, message: 'Я ещё не проголодался. Дай переварить!' }
  petStats.hunger = clamp(petStats.hunger + 28)
  petStats.mood = clamp(petStats.mood + 7)
  petStats.energy = clamp(petStats.energy + 3)
  petStats.lastFedAt = now
  reward(10)
  return { ok: true, message: 'М-м-м, вкуснятина! Спасибо 🧡' }
}
export function petPet() {
  const now = Date.now()
  if (now - petStats.lastPetAt < 4_000) return { ok: false, message: 'Ещё немножко передышки, пожалуйста!' }
  petStats.mood = clamp(petStats.mood + 9)
  petStats.lastPetAt = now
  reward(5)
  return { ok: true, message: 'Мур-р-р... Кажется, я улыбаюсь!' }
}
export function tickPet(deltaMs: number) {
  if (!petStats.enabled || (typeof document !== 'undefined' && document.hidden)) return
  const minutes = Math.min(5, Math.max(0, deltaMs) / 60_000)
  if (!minutes) return
  petStats.hunger = clamp(petStats.hunger - minutes * .55)
  petStats.energy = clamp(petStats.energy - minutes * .22)
  petStats.mood = clamp(petStats.mood + (petStats.hunger < 25 ? -minutes * .5 : minutes * .08))
  petStats.lastSeenAt = Date.now()
}
