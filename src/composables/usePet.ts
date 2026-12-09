import { reactive, watch } from 'vue'

export type PetClass = 'guardian' | 'mage' | 'rogue' | 'engineer'
export type PetEquipment = {
  hat: 'none' | 'beanie' | 'wizard' | 'helmet'
  weapon: 'none' | 'sword' | 'staff' | 'wrench'
  tint: 'orange' | 'cream' | 'mint' | 'violet'
}
export type PetEquipmentSlot = keyof PetEquipment

export interface PetStats {
  enabled: boolean
  name: string
  mood: number
  energy: number
  hunger: number
  level: number
  xp: number
  class: PetClass
  equipment: PetEquipment
  lastSeenAt: number
  lastFedAt: number
  lastPetAt: number
}

const STORAGE_KEY = 'nikitaredko.pet.v3'
const XP_PER_LEVEL = 60
const clamp = (value: number) => Math.min(100, Math.max(0, Number.isFinite(value) ? value : 0))
const defaults = (): PetStats => ({
  enabled: false, name: 'Кодик', mood: 78, energy: 82, hunger: 68,
  level: 1, xp: 0, class: 'guardian',
  equipment: { hat: 'none', weapon: 'none', tint: 'orange' },
  lastSeenAt: Date.now(), lastFedAt: 0, lastPetAt: 0
})

function load(): PetStats {
  if (typeof window === 'undefined') return defaults()
  try {
    const raw = localStorage.getItem(STORAGE_KEY) ?? localStorage.getItem('nikitaredko.pet.v2') ?? localStorage.getItem('nikitaredko.pet.v1')
    if (!raw) return defaults()
    const value = JSON.parse(raw) as Partial<PetStats>
    const base = defaults()
    const stats = { ...base, ...value, equipment: { ...base.equipment, ...(value.equipment ?? {}) } }
    stats.mood = clamp(Number(stats.mood))
    stats.energy = clamp(Number(stats.energy))
    stats.hunger = clamp(Number(stats.hunger))
    stats.xp = Math.max(0, Number(stats.xp) || 0)
    stats.level = Math.floor(stats.xp / XP_PER_LEVEL) + 1
    stats.name = typeof stats.name === 'string' && stats.name.trim() ? stats.name.slice(0, 24) : base.name
    if (!['guardian', 'mage', 'rogue', 'engineer'].includes(stats.class)) stats.class = 'guardian'
    if (!['none', 'beanie', 'wizard', 'helmet'].includes(stats.equipment.hat)) stats.equipment.hat = 'none'
    if (!['none', 'sword', 'staff', 'wrench'].includes(stats.equipment.weapon)) stats.equipment.weapon = 'none'
    if (!['orange', 'cream', 'mint', 'violet'].includes(stats.equipment.tint)) stats.equipment.tint = 'orange'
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
export function setPetEquipment(slot: PetEquipmentSlot, value: PetEquipment[PetEquipmentSlot]) {
  const unlocks: Record<PetEquipmentSlot, Record<string, number>> = {
    hat: { none: 1, beanie: 1, helmet: 2, wizard: 3 },
    weapon: { none: 1, sword: 2, staff: 3, wrench: 4 },
    tint: { orange: 1, cream: 2, mint: 3, violet: 4 }
  }
  if ((unlocks[slot][String(value)] ?? Infinity) > petStats.level) return false
  petStats.equipment[slot] = value as never
  return true
}
export function getPetCombatProfile() {
  switch (petStats.class) {
    case 'mage': return { damage: 1, interval: 850, criticalChance: .08, criticalDamage: 2 }
    case 'rogue': return { damage: 1, interval: 1050, criticalChance: .32, criticalDamage: 3 }
    case 'engineer': return { damage: 1, interval: 1250, criticalChance: .12, criticalDamage: 2 }
    default: return { damage: 2, interval: 1450, criticalChance: .08, criticalDamage: 2 }
  }
}
export function togglePet() { petStats.enabled = !petStats.enabled; petStats.lastSeenAt = Date.now() }
export function feedPet() {
  const now = Date.now()
  if (now - petStats.lastFedAt < 20_000) return { ok: false, message: 'Пока хватит.' }
  petStats.hunger = clamp(petStats.hunger + 28)
  petStats.mood = clamp(petStats.mood + 7)
  petStats.energy = clamp(petStats.energy + 3)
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
export function tickPet(deltaMs: number) {
  if (!petStats.enabled || (typeof document !== 'undefined' && document.hidden)) return
  const minutes = Math.min(5, Math.max(0, deltaMs) / 60_000)
  if (!minutes) return
  petStats.hunger = clamp(petStats.hunger - minutes * .55)
  petStats.energy = clamp(petStats.energy - minutes * .22)
  petStats.mood = clamp(petStats.mood + (petStats.hunger < 25 ? -minutes * .5 : minutes * .08))
  petStats.lastSeenAt = Date.now()
}
