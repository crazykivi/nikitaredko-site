import { reactive, watch } from 'vue'

export type PetClass = 'guardian' | 'mage' | 'psionic' | 'bandit'
export type MagePath = 'fire' | 'water'
export type PetFurColor = 'cream' | 'ginger' | 'gray' | 'black' | 'lavender' | 'mint'
export type PetOutfit = 'none' | 'scarf' | 'cape' | 'crown' | 'flower'
export interface PetStats {
  enabled: boolean
  name: string
  mood: number
  energy: number
  hunger: number
  level: number
  xp: number
  class: PetClass
  magePath: MagePath
  furColor: PetFurColor
  outfit: PetOutfit
  lastSeenAt: number
  lastFedAt: number
  lastPetAt: number
}

const STORAGE_KEY = 'nikitaredko.pet.v5'
const XP_PER_LEVEL = 60
const clamp = (value: number) => Math.min(100, Math.max(0, Number.isFinite(value) ? value : 0))
const defaults = (): PetStats => ({
  enabled: false, name: 'Кодик', mood: 78, energy: 82, hunger: 68,
  level: 1, xp: 0, class: 'guardian', magePath: 'fire', furColor: 'cream', outfit: 'none',
  lastSeenAt: Date.now(), lastFedAt: 0, lastPetAt: 0
})

function load(): PetStats {
  if (typeof window === 'undefined') return defaults()
  try {
    const raw = localStorage.getItem(STORAGE_KEY) ?? localStorage.getItem('nikitaredko.pet.v4') ?? localStorage.getItem('nikitaredko.pet.v3') ?? localStorage.getItem('nikitaredko.pet.v2') ?? localStorage.getItem('nikitaredko.pet.v1')
    if (!raw) return defaults()
    const value = JSON.parse(raw) as Partial<PetStats> & { equipment?: unknown }
    const base = defaults()
    const xp = Math.max(0, Number(value.xp) || 0)
    const stats: PetStats = {
      ...base, ...value, xp,
      level: Math.floor(xp / XP_PER_LEVEL) + 1,
      magePath: value.magePath === 'water' ? 'water' : 'fire',
      furColor: ['cream', 'ginger', 'gray', 'black', 'lavender', 'mint'].includes(value.furColor as string) ? value.furColor as PetFurColor : 'cream',
      outfit: ['none', 'scarf', 'cape', 'crown', 'flower'].includes(value.outfit as string) ? value.outfit as PetOutfit : 'none'
    }
    stats.mood = clamp(Number(stats.mood))
    stats.energy = clamp(Number(stats.energy))
    stats.hunger = clamp(Number(stats.hunger))
    stats.name = typeof stats.name === 'string' && stats.name.trim() ? stats.name.slice(0, 24) : base.name
    if ((value as { class?: string }).class === 'engineer') stats.class = 'bandit'
    if ((value as { class?: string }).class === 'rogue') stats.class = 'psionic'
    if (!['guardian', 'mage', 'psionic', 'bandit'].includes(stats.class)) stats.class = 'guardian'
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
  petStats.level = Math.floor(petStats.xp / XP_PER_LEVEL) + 1
}
export function gainPetXp(amount: number) { reward(Math.max(0, amount)) }
export function setPetClass(value: PetClass) { petStats.class = value }
export function setMagePath(value: MagePath) { petStats.magePath = value }
export function setPetAppearance(value: { furColor?: PetFurColor; outfit?: PetOutfit }) {
  if (value.furColor) petStats.furColor = value.furColor
  if (value.outfit) petStats.outfit = value.outfit
}
export function getPetCombatProfile() {
  const rank = Math.max(0, petStats.level - 1)
  switch (petStats.class) {
    case 'mage': return { damage: petStats.magePath === 'fire' ? 2 + Math.floor(rank / 3) : 1 + Math.floor(rank / 4), interval: Math.max(540, 1050 - rank * 35), criticalChance: .08, criticalDamage: 2 }
    case 'psionic': return { damage: 2 + Math.floor(rank / 3), interval: Math.max(700, 1100 - rank * 30), criticalChance: .12 + Math.min(.12, rank * .02), criticalDamage: 2.4 }
    case 'bandit': return { damage: 1 + Math.floor(rank / 5), interval: Math.max(650, 1250 - rank * 35), criticalChance: .12, criticalDamage: 2 }
    default: return { damage: 2 + Math.floor(rank / 3), interval: Math.max(850, 1450 - rank * 25), criticalChance: .08, criticalDamage: 2 }
  }
}
export function togglePet() { petStats.enabled = !petStats.enabled; petStats.lastSeenAt = Date.now() }
export function feedPet() {
  const now = Date.now()
  if (now - petStats.lastFedAt < 20_000) return { ok: false, message: 'Пока хватит.' }
  petStats.hunger = clamp(petStats.hunger + 28)
  petStats.mood = clamp(petStats.mood + 7)
  petStats.energy = clamp(petStats.energy + 25)
  petStats.lastFedAt = now
  reward(10)
  return { ok: true, message: 'Спасибо.' }
}
export function petPet() {
  const now = Date.now()
  if (now - petStats.lastPetAt < 4_000) return { ok: false, message: 'Погоди немного.' }
  petStats.mood = clamp(petStats.mood + 9)
  petStats.lastPetAt = now
  reward(5)
  return { ok: true, message: 'Мур.' }
}
export function tickPet(deltaMs: number, sleeping = false) {
  if (!petStats.enabled || (typeof document !== 'undefined' && document.hidden)) return
  const minutes = Math.min(5, Math.max(0, deltaMs) / 60_000)
  if (!minutes) return
  petStats.hunger = clamp(petStats.hunger - minutes * .55)
  petStats.energy = clamp(petStats.energy + minutes * (sleeping ? 2.4 : -.22))
  petStats.mood = clamp(petStats.mood + (petStats.hunger < 25 ? -minutes * .5 : minutes * .08))
  petStats.lastSeenAt = Date.now()
}
