<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import PetSprite, { type PetMode } from './PetSprite.vue'
import PetBattleEnemy from './PetBattleEnemy.vue'
import { usePetBody } from '../composables/usePetBody'
import { feedPet, gainPetXp, petPet, petStats, setMagePath, setPetAppearance, setPetClass, tickPet, togglePet, type MagePath, type PetClass, type PetFurColor, type PetOutfit } from '../composables/usePet'

const size = 104
const pet = ref<HTMLButtonElement | null>(null)
const panelOpen = ref(false)
const isDev = import.meta.env.DEV
const devPanelOpen = ref(false)
const panel = ref<HTMLElement | null>(null)
const panelPosition = ref<{ left: number; top: number } | null>(null)
let panelDrag: { pointerId: number; x: number; y: number; left: number; top: number } | null = null
const banditStunts = ['slip', 'pileup', 'spin', 'launch', 'pinball', 'tumble', 'stack', 'ricochet'] as const
type BanditStunt = typeof banditStunts[number]
const banditStunt = ref<BanditStunt>('slip')
let nextBanditStuntAt = 0
let banditStuntStartedAt = 0
let banditStuntIndex = 0
const message = ref('')
const mode = ref<PetMode>('idle')
const facingRight = ref(true)
const position = ref({ x: 24, y: 0 })
const body = usePetBody()
const helperBodies = [usePetBody(), usePetBody()]
const helperAttackPhase: ('idle' | 'outbound' | 'stunt' | 'returning')[] = ['idle', 'idle']
const helperStuntStartedAt = [0, 0]
const helperStuntUntil = [0, 0]
const helperSpin = ref([0, 0])
const banditSlashes = ref<{ id: number; x: number; y: number; angle: number }[]>([])
let nextBanditSlashId = 0
const banditSlashTimers: ReturnType<typeof setTimeout>[] = []
let nextBanditAttackAt = 0
let nextBanditHelperIndex = 0
function spawnBanditSlash(x: number, y: number, direction: number) {
  const id = ++nextBanditSlashId
  banditSlashes.value.push({ id, x: clamp(x + direction * 20, 8, window.innerWidth - 52), y: y - 28, angle: direction > 0 ? -24 : 24 })
  if (banditSlashes.value.length > 5) banditSlashes.value.shift()
  const timer = setTimeout(() => {
    banditSlashes.value = banditSlashes.value.filter(slash => slash.id !== id)
    const timerIndex = banditSlashTimers.indexOf(timer)
    if (timerIndex >= 0) banditSlashTimers.splice(timerIndex, 1)
  }, 390)
  banditSlashTimers.push(timer)
}
const reducedMotion = typeof window !== 'undefined' && window.matchMedia('(prefers-reduced-motion: reduce)').matches
const classes = [
  { id: 'guardian', name: 'Страж', icon: 'Щ', detail: 'Держит позицию и наносит тяжёлые удары' },
  { id: 'mage', name: 'Маг', icon: '✧', detail: 'Держит дистанцию и стреляет заклинаниями' },
  { id: 'psionic', name: 'Псионик', icon: '✧', detail: 'Парит над ареной и швыряет во врагов всё, что попадётся под руку' },
  { id: 'bandit', name: 'Бандит', icon: '✦', detail: 'Главарь банды с двумя мелкими сообщниками' }
] as const
const magePaths = [{ id: 'fire', name: 'Огонь', detail: 'Огненные снаряды усиливаются с уровнем. На 8 уровне открывается Большой взрыв.' }, { id: 'water', name: 'Вода', detail: 'Водяные снаряды, а с 4 уровня — короткая заморозка цели.' }] as const
const furColors: { id: PetFurColor; name: string; color: string }[] = [{ id: 'cream', name: 'Кремовый', color: '#e8cba6' }, { id: 'ginger', name: 'Рыжий', color: '#df9254' }, { id: 'gray', name: 'Серый', color: '#9baab4' }, { id: 'black', name: 'Тёмный', color: '#555663' }, { id: 'lavender', name: 'Лавандовый', color: '#c4a9df' }, { id: 'mint', name: 'Мятный', color: '#91bca1' }]
const outfits: { id: PetOutfit; name: string }[] = [{ id: 'none', name: 'Без одежды' }, { id: 'scarf', name: 'Шарф' }, { id: 'cape', name: 'Плащ' }, { id: 'crown', name: 'Корона' }, { id: 'flower', name: 'Цветок' }]
type EnemyKind = 'null' | 'leak' | 'glitch' | 'crawler' | 'buffer'
const enemy = ref<{ kind: EnemyKind; hp: number; maxHp: number; x: number; targetX: number; direction: number; phase: 'enter' | 'engage' | 'defeated'; nextAttackAt: number; frozen: boolean; lifted: boolean; psiTargetX: number; psiNextMoveAt: number } | null>(null)
const enemies: { kind: EnemyKind; hp: number }[] = [{ kind: 'null', hp: 22 }, { kind: 'leak', hp: 30 }, { kind: 'glitch', hp: 38 }, { kind: 'crawler', hp: 34 }, { kind: 'buffer', hp: 48 }]
const spellShot = ref<{ x: number; y: number; dx: number; dy: number; element: MagePath } | null>(null)
const fireUltimate = ref(false)
let nextFireUltimateAt = 0
const fireUltimateShot = ref({ x: 0, y: 0, dx: 0, dy: 0 })
const fireExplosion = ref(false)
const fireExplosionPosition = ref({ x: 0, y: 0 })
const psiShield = ref(false)
const psiUltimate = ref(false)
const psiFlight = ref(false)
const psiDebris = ref<{ id: number; kind: 'pebble' | 'rock' | 'boulder' | 'branch'; x: number; y: number; dx: number; dy: number; spin: number }[]>([])
const psiWords = ref<{ id: number; text: string; x: number; y: number; dx: number; dy: number; spin: number }[]>([])
const psiTextMasks: HTMLElement[] = []
let psiEnemyHop = 0
let psiEnemyDashUntil = 0
let psiEnemyNextDashAt = 0
let psiFlightTarget = { x: 0, y: 0 }
let psiNextFlightTargetAt = 0
let nextPsiDebrisId = 0
let psiEnemyOffset = 0
const psiTimers: ReturnType<typeof setTimeout>[] = []
type CombatTrialTarget = { id: number; x: number; y: number; key: string }
const combatTrial = ref<{ targets: CombatTrialTarget[]; hits: number; endsAt: number } | null>(null)
let combatTrialTimer: ReturnType<typeof setTimeout> | undefined
let nextTrialTargetId = 0
function makeTrialTarget(): CombatTrialTarget {
  const keys = ['1', '2', '3', '4']
  return { id: ++nextTrialTargetId, x: 12 + Math.random() * Math.max(12, window.innerWidth - 100), y: 90 + Math.random() * Math.max(20, ground() - 190), key: keys[Math.floor(Math.random() * keys.length)] }
}
function endCombatTrial(success: boolean) {
  if (!combatTrial.value) return
  clearTimeout(combatTrialTimer)
  combatTrial.value = null
  const current = enemy.value
  if (success && current && current.phase !== 'defeated') {
    petStats.energy = 24
    damageEnemy(current, Math.max(10, Math.round(current.maxHp * .34)))
    mode.value = 'attack'
    modeUntil = performance.now() + 900
    say('ЕСТЬ! ЕЩЁ МОЖЕМ!')
  } else {
    petStats.energy = 0
    mode.value = 'exhausted'
    modeUntil = performance.now() + 6500
    say('СИЛЫ КОНЧИЛИСЬ. ПОРАЖЕНИЕ.')
    if (current) {
      current.phase = 'defeated'
      clearTimeout(combatTimer)
      combatTimer = setTimeout(() => { enemy.value = null; resetCombatMotion(); scheduleEncounter(75000 + Math.random() * 45000) }, 1600)
    }
  }
}
function hitCombatTrialTarget(id: number) {
  const trial = combatTrial.value
  if (!trial) return
  const index = trial.targets.findIndex(target => target.id === id)
  if (index < 0) return
  trial.targets.splice(index, 1)
  trial.hits++
  if (trial.hits >= 4) { endCombatTrial(true); return }
  trial.targets.push(makeTrialTarget())
}
function startCombatTrial() {
  if (combatTrial.value || !enemy.value || enemy.value.phase === 'defeated') return
  combatTrial.value = { targets: Array.from({ length: 2 }, makeTrialTarget), hits: 0, endsAt: performance.now() + 7000 }
  mode.value = 'dizzy'
  say(petStats.class === 'bandit' ? 'КОТЯТА! ЛОВИ ИХ! 1–4' : 'ЭНЕРГИЯ НА НУЛЕ! ПОМОГИ ЕМУ! 1–4')
  combatTrialTimer = setTimeout(() => endCombatTrial(false), 7000)
}
function spendCombatEnergy(amount: number) {
  petStats.energy = Math.max(0, petStats.energy - amount)
  if (petStats.energy <= 0) startCombatTrial()
  return !combatTrial.value
}
function onCombatTrialKeydown(event: KeyboardEvent) {
  if (!combatTrial.value || !['1', '2', '3', '4'].includes(event.key)) return
  event.preventDefault()
  const target = combatTrial.value.targets.find(item => item.key === event.key)
  if (target) hitCombatTrialTarget(target.id)
}
let nextPsiUltimateAt = 0
const helpers = ref([{ x: 0, y: 0, mode: 'zoomies' as PetMode }, { x: 0, y: 0, mode: 'zoomies' as PetMode }])
let projectileTimer: ReturnType<typeof setTimeout> | undefined
let encounterTimer: ReturnType<typeof setTimeout> | undefined
let combatTimer: ReturnType<typeof setTimeout> | undefined
const faceMood = computed(() => petStats.mood < 25 ? 'Немного грустно' : petStats.mood > 75 ? 'В отличном настроении' : 'Всё спокойно')
const face = computed(() => mode.value === 'sleep' ? 'sleep' : mode.value === 'dizzy' ? 'dizzy' : mode.value === 'exhausted' ? 'sleep' : mode.value === 'thrown' || mode.value === 'scruff' ? 'surprised' : petStats.mood > 70 ? 'happy' : petStats.mood < 25 ? 'sad' : 'neutral')
const transform = computed(() => `translate3d(${position.value.x}px,${position.value.y}px,0) rotate(${body.rotation.value}deg) scale(${1 + body.squash.value * .16},${1 - body.squash.value * .2})`)
const enemyTransform = computed(() => enemy.value ? `translate3d(${enemy.value.x + psiEnemyOffset}px,${Math.max(54, ground() + 4 - (enemy.value.lifted ? 78 : 0) - (petStats.class === 'psionic' ? Math.abs(Math.sin(performance.now() / 145)) * 13 : 0))}px,0) rotate(${psiEnemyOffset * .18 + (petStats.class === 'psionic' ? Math.sin(performance.now() / 210) * 7 : 0)}deg) scale(${enemy.value.lifted ? 1.08 : 1})` : '')
function psiTimeout(callback: () => void, delay: number) { const timer = setTimeout(() => { const index = psiTimers.indexOf(timer); if (index >= 0) psiTimers.splice(index, 1); callback() }, delay); psiTimers.push(timer); return timer }
function throwPsiDebris(current: NonNullable<typeof enemy.value>, kind: 'pebble' | 'rock' | 'boulder' | 'branch', delay: number, damage: number) {
  psiTimeout(() => {
    if (enemy.value !== current || current.phase === 'defeated') return
    const id = ++nextPsiDebrisId
    const startX = position.value.x + (facingRight.value ? 76 : 20)
    const startY = position.value.y + 34
    const targetX = current.x + 38 + (Math.random() - .5) * 38
    const targetY = ground() - 24
    psiDebris.value.push({ id, kind, x: startX, y: startY, dx: targetX - startX, dy: targetY - startY, spin: (id % 2 ? 1 : -1) * (540 + id * 73) })
    psiTimeout(() => {
      psiDebris.value = psiDebris.value.filter(item => item.id !== id)
      if (enemy.value === current && current.phase !== 'defeated') damageEnemy(current, damage)
    }, 560)
  }, delay)
}
function stealScreenWord() {
  const walker = document.createTreeWalker(document.body, NodeFilter.SHOW_TEXT, {
    acceptNode(node) {
      const parent = node.parentElement
      if (!parent || !node.textContent?.trim() || parent.closest('.pet-companion,script,style,noscript,textarea,input,select,option,[aria-hidden="true"]')) return NodeFilter.FILTER_REJECT
      return NodeFilter.FILTER_ACCEPT
    }
  })
  const candidates: { node: Text; start: number; end: number; word: string; rect: DOMRect; background: string }[] = []
  let node: Node | null
  while ((node = walker.nextNode())) {
    const source = node.textContent ?? ''
    const regex = /[\\p{L}\\p{N}]{2,}(?:[!?.,:—-][\\p{L}\\p{N}]+)?/gu
    let match: RegExpExecArray | null
    while ((match = regex.exec(source))) {
      const range = document.createRange()
      range.setStart(node, match.index)
      range.setEnd(node, match.index + match[0].length)
      const rect = range.getBoundingClientRect()
      if (rect.width < 5 || rect.height < 6 || rect.bottom < 0 || rect.top > window.innerHeight || rect.right < 0 || rect.left > window.innerWidth) continue
      let ancestor: HTMLElement | null = node.parentElement
      let background = 'var(--background)'
      while (ancestor) {
        const color = getComputedStyle(ancestor).backgroundColor
        if (color && color !== 'transparent' && color !== 'rgba(0, 0, 0, 0)') { background = color; break }
        ancestor = ancestor.parentElement
      }
      candidates.push({ node: node as Text, start: match.index, end: match.index + match[0].length, word: match[0], rect, background })
    }
  }
  if (!candidates.length) return null
  const picked = candidates[Math.floor(Math.random() * candidates.length)]
  const mask = document.createElement('span')
  Object.assign(mask.style, { position: 'fixed', left: picked.rect.left + 'px', top: picked.rect.top + 'px', width: picked.rect.width + 'px', height: picked.rect.height + 'px', background: picked.background, zIndex: '43', pointerEvents: 'none', transition: 'opacity .45s ease', opacity: '1' })
  document.body.appendChild(mask)
  psiTextMasks.push(mask)
  psiTimeout(() => { mask.style.opacity = '0'; psiTimeout(() => { mask.remove(); const index = psiTextMasks.indexOf(mask); if (index >= 0) psiTextMasks.splice(index, 1) }, 480) }, 1450)
  return { text: picked.word, x: picked.rect.left, y: picked.rect.top }
}
function throwPsiWord(current: NonNullable<typeof enemy.value>, fallback: string, delay: number, damage: number) {
  psiTimeout(() => {
    if (enemy.value !== current || current.phase === 'defeated') return
    const source = stealScreenWord()
    const text = source?.text ?? fallback
    const id = ++nextPsiDebrisId
    const startX = source?.x ?? position.value.x + (facingRight.value ? 76 : 20)
    const startY = source?.y ?? position.value.y + 22
    const targetX = current.x + 40
    const targetY = ground() - 36
    psiWords.value.push({ id, text, x: startX, y: startY, dx: targetX - startX, dy: targetY - startY, spin: (id % 2 ? 1 : -1) * (8 + Math.random() * 12) })
    psiTimeout(() => {
      psiWords.value = psiWords.value.filter(item => item.id !== id)
      if (enemy.value === current && current.phase !== 'defeated') damageEnemy(current, damage)
    }, 620)
  }, delay)
}
function psiChaosAttack(current: NonNullable<typeof enemy.value>, ultimate: boolean) {
  const barrage: ('pebble' | 'rock' | 'boulder' | 'branch' | 'word')[] = ultimate
    ? ['word', 'boulder', 'branch', 'word', 'rock', 'boulder', 'word', 'branch']
    : ['pebble', 'word', 'rock', 'branch', 'word']
  const totalDamage = ultimate ? 30 + petStats.level * 4 : 10 + petStats.level * 3
  const perHit = Math.ceil(totalDamage / barrage.length)
  const words = ['404', 'ОТСТАНЬ', 'НЕТ', 'БУМ', 'АУЧ']
  barrage.forEach((kind, index) => {
    const damage = index === barrage.length - 1 ? totalDamage - perHit * (barrage.length - 1) : perHit
    const delay = index * (ultimate ? 145 : 190)
    if (kind === 'word') throwPsiWord(current, words[Math.floor(Math.random() * words.length)], delay, damage)
    else throwPsiDebris(current, kind, delay, damage)
  })
  mode.value = 'cast'
  body.rotation.value = (Math.random() > .5 ? 1 : -1) * 18
  psiTimeout(() => { if (!psiFlight.value) body.rotation.value = 0 }, 700)
}
let raf = 0, lastFrame = 0, modeUntil = 0
let tickTimer: ReturnType<typeof setInterval> | undefined
let messageTimer: ReturnType<typeof setTimeout> | undefined
let lastTick = Date.now()
let visibilityHandler: (() => void) | undefined
let samples: { x: number; y: number; t: number }[] = []
let drag: { pointerId: number; x: number; y: number; originX: number; originY: number; moved: boolean } | null = null
const clamp = (v: number, min: number, max: number) => Math.min(max, Math.max(min, v))
const ground = () => Math.max(76, window.innerHeight - size - 10)
const bounds = () => ({ left: 8, right: Math.max(8, window.innerWidth - size - 8), top: 72, floor: ground() })

function say(text: string) { message.value = text; clearTimeout(messageTimer); messageTimer = setTimeout(() => { message.value = '' }, 2600) }
function chooseMode(now: number) {
  const roll = Math.random()
  if (petStats.energy < 100) { mode.value = 'sleep'; modeUntil = now + 6500; return }
  if (roll < .24) { mode.value = 'walk'; facingRight.value = Math.random() > .5; modeUntil = now + 3000 + Math.random() * 2500 }
  else if (roll < .36) { mode.value = 'zoomies'; facingRight.value = Math.random() > .5; modeUntil = now + 1600 + Math.random() * 1400 }
  else if (roll < .48) { mode.value = 'sleep'; modeUntil = now + 4500 + Math.random() * 2500 }
  else if (roll < .62) { mode.value = 'sit'; modeUntil = now + 3500 + Math.random() * 2500 }
  else if (roll < .74) { mode.value = 'play'; modeUntil = now + 3500 + Math.random() * 2000 }
  else { mode.value = 'idle'; modeUntil = now + 2500 + Math.random() * 4000 }
}
function frame(now: number) {
  const dt = lastFrame ? Math.min((now - lastFrame) / 1000, .032) : 0
  lastFrame = now
  if (!document.hidden && !drag) {
    if (body.active.value) {
      body.step(dt, bounds(), now)
      position.value = { x: body.position.x, y: body.position.y }
      if (Math.abs(body.velocity.x) > 55) facingRight.value = body.velocity.x > 0
      if (!body.active.value && (mode.value === 'thrown' || (mode.value === 'dizzy' && now > modeUntil))) { mode.value = 'landing'; modeUntil = now + 420 }
    } else if (enemy.value) {
      updateBattle(dt, now)
    } else if (!reducedMotion) {
      if (now > modeUntil) chooseMode(now)
      if (mode.value === 'walk' || mode.value === 'zoomies') {
        const direction = facingRight.value ? 1 : -1
        const speed = mode.value === 'zoomies' ? 210 : 62
        const next = position.value.x + direction * speed * dt
        if (next < 8 || next > bounds().right) facingRight.value = !facingRight.value
        position.value.x = clamp(next, 8, bounds().right)
      }
      position.value.y += (ground() - position.value.y) * Math.min(1, dt * 5)
    }
    if (mode.value === 'landing' && now > modeUntil) mode.value = 'idle'
    if (mode.value === 'exhausted' && now > modeUntil) mode.value = 'sit'
  }
  if (!drag) updateBanditHelpers(dt, now)
  raf = requestAnimationFrame(frame)
}
function updateBanditHelpers(dt: number, now: number) {
  if (petStats.class !== 'bandit') return
  const offsets = [-34, 54]
  helperBodies.forEach((helperBody, index) => {
    if (helperBody.active.value) {
      helperBody.step(dt, { ...bounds(), floor: ground() + 50, right: Math.max(8, window.innerWidth - 62) }, now)
      const phase = helperAttackPhase[index]
      if (phase === 'outbound') helperSpin.value[index] += dt * (index === 0 ? 1 : -1) * 1180
      if (phase === 'returning') helperSpin.value[index] += dt * (index === 0 ? 1 : -1) * 620
      if (phase === 'outbound' && enemy.value && enemy.value.phase !== 'defeated') {
        const direction = enemy.value.x + 44 > helperBody.position.x ? 1 : -1
        const reachedEnemy = direction > 0 ? helperBody.position.x >= enemy.value.x - 18 : helperBody.position.x <= enemy.value.x + 72
        if (reachedEnemy) {
          spawnBanditSlash(helperBody.position.x, ground() + 28, direction)
          damageEnemy(enemy.value, 7 + petStats.level * 2)
          helperAttackPhase[index] = 'stunt'
          helperBody.active.value = true
          helperBody.airborne.value = true
          helperStuntStartedAt[index] = now
          helperStuntUntil[index] = now + 1050
          nextBanditAttackAt = now + 280
          const partner = 1 - index
          if (helperAttackPhase[partner] === 'stunt') {
            helperStuntStartedAt[partner] = now
            helperStuntUntil[partner] = now + 1050
            spawnBanditSlash(enemy.value.x + 44, ground() + 22, direction)
            damageEnemy(enemy.value, 9 + petStats.level * 2)
            say('КОМБО!')
          }
        }
      }
      if (helperAttackPhase[index] === 'stunt' && enemy.value && enemy.value.phase !== 'defeated') {
        helperBody.active.value = true
        helperBody.airborne.value = true
        const elapsed = (now - helperStuntStartedAt[index]) / 1000
        const angle = elapsed * 13.5 + index * Math.PI
        const wobble = Math.sin(elapsed * 23 + index) * 17
        const radius = 43 + Math.sin(elapsed * 17 + index) * 23 + wobble * .28
        const figureEight = Math.sin(angle * 2) * 22
        helperBody.position.x = clamp(enemy.value.x + 44 + Math.cos(angle) * radius + figureEight - 30, 8, bounds().right)
        helperBody.position.y = ground() + 28 + Math.sin(angle * 1.65 + index) * 34 + Math.abs(Math.sin(elapsed * 11 + index)) * -15
        helperBody.velocity.x = 0
        helperBody.velocity.y = 0
        helperSpin.value[index] += dt * (index === 0 ? 1980 : -2160) * (1 + Math.sin(elapsed * 14) * .22)
        helpers.value[index] = { x: helperBody.position.x, y: helperBody.position.y, mode: 'attack' }
        if (now >= helperStuntUntil[index]) {
          helperAttackPhase[index] = 'returning'
          const towardOwner = position.value.x + 52 > helperBody.position.x ? 1 : -1
          helperBody.launch(towardOwner * 440, -280)
        }
      } else {
        helpers.value[index] = { x: helperBody.position.x, y: helperBody.position.y, mode: phase === 'returning' ? 'zoomies' : 'thrown' }
      }
      if (!helperBody.active.value) {
        helperSpin.value[index] = 0
        helpers.value[index].mode = 'landing'
        helperAttackPhase[index] = 'idle'
        nextBanditAttackAt = now + 420
      }
      return
    }
    const targetX = clamp(position.value.x + offsets[index], 8, bounds().right)
    const targetY = ground() + 50
    const current = helpers.value[index]
    const blend = Math.min(1, dt * (enemy.value ? 8 : 5.5))
    const x = current.x + (targetX - current.x) * blend
    const y = current.y + (targetY - current.y) * blend
    const ownerIsMoving = mode.value === 'walk' || mode.value === 'zoomies'
    helpers.value[index] = { x, y, mode: ownerIsMoving ? 'walk' : Math.abs(targetX - x) > 13 ? 'walk' : 'idle' }
    helperBody.setPosition(x, y)
    helperAttackPhase[index] = 'idle'
  })
}
function resize() { if (!body.active.value && !drag) { position.value = { x: clamp(position.value.x, 8, bounds().right), y: ground() }; body.setPosition(position.value.x, position.value.y) }
  if (panelPosition.value && panel.value) { const rect = panel.value.getBoundingClientRect(); panelPosition.value = { left: clamp(panelPosition.value.left, 0, Math.max(0, window.innerWidth - rect.width)), top: clamp(panelPosition.value.top, 0, Math.max(0, window.innerHeight - Math.min(rect.height, 120))) } }
}
function onPointerDown(event: PointerEvent) {
  if (!pet.value || event.button !== 0 || (event.target as HTMLElement).closest('.pet-companion__panel')) return
  if (body.active.value) body.stop()
  drag = { pointerId: event.pointerId, x: event.clientX, y: event.clientY, originX: position.value.x, originY: position.value.y, moved: false }
  samples = [{ x: event.clientX, y: event.clientY, t: performance.now() }]
  mode.value = 'scruff'
  pet.value.setPointerCapture(event.pointerId)
}
function onPointerMove(event: PointerEvent) {
  if (!drag || drag.pointerId !== event.pointerId) return
  const dx = event.clientX - drag.x, dy = event.clientY - drag.y
  if (Math.abs(dx) + Math.abs(dy) > 5) drag.moved = true
  if (drag.moved) {
    position.value = { x: clamp(drag.originX + dx, 8, bounds().right), y: clamp(drag.originY + dy, 72, bounds().floor) }
    samples.push({ x: event.clientX, y: event.clientY, t: performance.now() })
    if (samples.length > 9) samples.shift()
  }
}
function onPointerUp(event: PointerEvent) {
  if (!drag || drag.pointerId !== event.pointerId) return
  const moved = drag.moved
  drag = null
  if (pet.value?.hasPointerCapture(event.pointerId)) pet.value.releasePointerCapture(event.pointerId)
  if (!moved) { mode.value = 'idle'; panelOpen.value = !panelOpen.value; return }
  const last = samples[samples.length - 1], first = samples.find(s => last.t - s.t <= 140) ?? samples[0]
  const elapsed = Math.max(16, last.t - first.t)
  const vx = (last.x - first.x) / elapsed * 1000, vy = (last.y - first.y) / elapsed * 1000
  if (Math.hypot(vx, vy) > 170 || position.value.y < ground() - 12) {
    body.setPosition(position.value.x, position.value.y)
    body.setCallbacks({
      impact: strength => { mode.value = strength > 420 ? 'dizzy' : 'thrown'; modeUntil = performance.now() + 1800 },
      land: () => { if (mode.value !== 'dizzy') mode.value = 'landing'; modeUntil = performance.now() + 420 }
    })
    body.launch(vx, vy)
    if (petStats.class === 'bandit') {
      helperBodies.forEach((helperBody, index) => {
        const spread = index === 0 ? -1 : 1
        helperBody.setPosition(position.value.x + (index === 0 ? -34 : 54), position.value.y + 10)
        helperBody.launch(vx * .88 + spread * 155, vy * .82 - 90 + index * 45)
        helpers.value[index] = { x: helperBody.position.x, y: helperBody.position.y, mode: 'thrown' }
      })
    }
    mode.value = 'thrown'
  } else { mode.value = 'happy'; modeUntil = performance.now() + 1500; say('Мур.') }
}
function onPointerCancel() { drag = null; mode.value = 'idle' }
function interact(action: 'feed' | 'pet') { const result = action === 'feed' ? feedPet() : petPet(); say(result.message); if (result.ok) { mode.value = action === 'pet' ? 'happy' : 'sit'; modeUntil = performance.now() + 2200 } }
function onHide() { panelOpen.value = false; togglePet() }
function panelPointerDown(event: PointerEvent) {
  if (event.button !== 0 || (event.target as HTMLElement).closest('button')) return
  const rect = panel.value?.getBoundingClientRect()
  const header = event.currentTarget as HTMLElement
  if (!rect) return
  event.preventDefault()
  panelDrag = { pointerId: event.pointerId, x: event.clientX, y: event.clientY, left: rect.left, top: rect.top }
  header.setPointerCapture(event.pointerId)
}
function panelPointerMove(event: PointerEvent) {
  if (!panelDrag || panelDrag.pointerId !== event.pointerId || !panel.value) return
  const rect = panel.value.getBoundingClientRect()
  panelPosition.value = {
    left: clamp(panelDrag.left + event.clientX - panelDrag.x, 0, Math.max(0, window.innerWidth - rect.width)),
    top: clamp(panelDrag.top + event.clientY - panelDrag.y, 0, Math.max(0, window.innerHeight - Math.min(rect.height, 120)))
  }
}
function panelPointerUp(event: PointerEvent) {
  if (!panelDrag || panelDrag.pointerId !== event.pointerId) return
  const header = event.currentTarget as HTMLElement
  if (header.hasPointerCapture(event.pointerId)) header.releasePointerCapture(event.pointerId)
  panelDrag = null
}
function panelPointerCancel(event: PointerEvent) { panelPointerUp(event) }
const panelStyle = computed(() => panelPosition.value ? { left: `${panelPosition.value.left}px`, top: `${panelPosition.value.top}px`, right: 'auto', bottom: 'auto' } : undefined)
function onKeydown(event: KeyboardEvent) { if (event.key === 'Enter' || event.key === ' ') { event.preventDefault(); panelOpen.value = !panelOpen.value } }
function bar(value: number) { return { width: `${Math.round(value)}%` } }
function chooseClass(value: PetClass) {
  if (enemy.value) return
  setPetClass(value)
  if (value === 'bandit') {
    helperBodies.forEach((helperBody, index) => {
      const x = clamp(position.value.x + (index === 0 ? -34 : 54), 8, bounds().right)
      const y = ground() + 50
      helperBody.setPosition(x, y)
      helpers.value[index] = { x, y, mode: 'idle' }
    })
  }
  say(classes.find(item => item.id === value)?.name ?? '')
}
function chooseMagePath(value: MagePath) { if (petStats.level < 2) return; setMagePath(value); say(value === 'fire' ? 'Путь огня.' : 'Путь воды.') }
function chooseFurColor(value: PetFurColor) { setPetAppearance({ furColor: value }) }
function chooseOutfit(value: PetOutfit) { setPetAppearance({ outfit: value }) }
function devSetEnergy(value: number) { if (!isDev) return; petStats.energy = clamp(value) }
function devStartEncounter(kind?: EnemyKind) {
  if (!isDev) return
  if (enemy.value) {
    clearTimeout(combatTimer)
    if (combatTrial.value) { clearTimeout(combatTrialTimer); combatTrial.value = null }
    enemy.value = null
    resetCombatMotion()
  }
  spawnEnemy(kind)
}
function devStartTrial() {
  if (!isDev) return
  if (!enemy.value) spawnEnemy()
  if (enemy.value) { petStats.energy = 0; startCombatTrial() }
}
function devStopBattle() {
  if (!isDev) return
  clearTimeout(combatTimer)
  clearTimeout(combatTrialTimer)
  combatTrial.value = null
  enemy.value = null
  petStats.energy = Math.max(petStats.energy, 1)
  resetCombatMotion()
  scheduleEncounter()
}
function spawnEnemy(kind?: EnemyKind) {
  if (!petStats.enabled || enemy.value) return false
  clearTimeout(encounterTimer)
  const next = kind ? enemies.find(item => item.kind === kind) ?? enemies[0] : enemies[Math.floor(Math.random() * enemies.length)]
  const fromRight = Math.random() > .5
  const direction = fromRight ? -1 : 1
  const targetX = fromRight
    ? clamp(position.value.x + size + 22, 12, window.innerWidth - 104)
    : clamp(position.value.x - 86, 12, window.innerWidth - 104)
  const scaledHp = next.hp + Math.max(0, petStats.level - 1) * 11 + Math.floor(petStats.level * petStats.level * .7)
  enemy.value = { ...next, hp: scaledHp, maxHp: scaledHp, x: fromRight ? window.innerWidth + 20 : -104, targetX, direction, phase: 'enter', nextAttackAt: performance.now() + 900, frozen: false, lifted: false, psiTargetX: targetX, psiNextMoveAt: performance.now() + 700 }
  helpers.value = [{ x: position.value.x - 25, y: ground() + 22, mode: 'zoomies' }, { x: position.value.x + 55, y: ground() + 22, mode: 'zoomies' }]
  banditStuntIndex = 0
  banditStunt.value = banditStunts[0]
  banditStuntStartedAt = performance.now()
  nextBanditStuntAt = banditStuntStartedAt + 900
  say('!')
  return true
}
function scheduleEncounter(delay = 90000 + Math.random() * 60000) {
  clearTimeout(encounterTimer)
  if (!petStats.enabled) return
  encounterTimer = setTimeout(() => {
    if (!petStats.enabled || document.hidden) return
    spawnEnemy()
  }, delay)
}
function resetCombatMotion() {
  psiFlight.value = false
  psiNextFlightTargetAt = 0
  psiFlightTarget = { x: position.value.x, y: ground() }
  psiEnemyOffset = 0
  psiEnemyDashUntil = 0
  psiEnemyNextDashAt = 0
  body.rotation.value = 0
  if (!body.active.value) {
    position.value.y = ground()
    body.setPosition(position.value.x, position.value.y)
  }
  helperBodies.forEach((helperBody, index) => {
    if (helperBody.active.value) return
    const x = clamp(position.value.x + (index === 0 ? -34 : 54), 8, bounds().right)
    const y = ground() + 50
    helperBody.setPosition(x, y)
    helpers.value[index] = { x, y, mode: 'idle' }
    helperSpin.value[index] = 0
    helperAttackPhase[index] = 'idle'
  })
}
function finishEnemy(current: NonNullable<typeof enemy.value>) {
  if (current.hp > 0 || current.phase === 'defeated') return
  current.phase = 'defeated'
  spellShot.value = null
  fireUltimate.value = false
  current.lifted = false
  psiShield.value = false
  psiUltimate.value = false
  psiFlight.value = false
  body.rotation.value = 0
  gainPetXp(18)
  say('Победа.')
  clearTimeout(combatTimer)
  combatTimer = setTimeout(() => {
    enemy.value = null
    resetCombatMotion()
    mode.value = body.active.value ? 'thrown' : 'idle'
    scheduleEncounter(75000 + Math.random() * 45000)
  }, 720)
}
function damageEnemy(current: NonNullable<typeof enemy.value>, amount: number) {
  if (current.phase === 'defeated') return
  current.hp = Math.max(0, current.hp - amount)
  finishEnemy(current)
}
function updateBattle(dt: number, now: number) {
  const current = enemy.value
  if (!current) return
  if (combatTrial.value) return
  if (current.phase === 'enter') {
    current.x += current.direction * 230 * dt
    if ((current.direction < 0 && current.x <= current.targetX) || (current.direction > 0 && current.x >= current.targetX)) {
      current.x = current.targetX
      current.phase = 'engage'
    }
  }
  if (current.phase === 'defeated') return
  const enemyCenter = current.x + 44
  const petCenter = position.value.x + size / 2
  const distance = enemyCenter - petCenter
  const direction = distance > 0 ? 1 : -1
  const archetype = petStats.class
  if (combatTrial.value) return
  const drainPerSecond = archetype === 'psionic' ? 1.35 : archetype === 'bandit' ? .85 : archetype === 'mage' ? .7 : .55
  if (!spendCombatEnergy(drainPerSecond * dt)) return

  if (archetype === 'mage') {
    // The mage plants their feet during the ultimate channel.
    if (fireUltimate.value) { mode.value = 'cast'; position.value.y = ground(); return }
    // The mage keeps distance and casts instead of chasing into melee.
    facingRight.value = direction > 0
    const preferredRange = 190
    const retreatX = clamp(position.value.x - direction * 145 * dt, 8, bounds().right)
    if (Math.abs(distance) < preferredRange - 24 && retreatX !== position.value.x) {
      position.value.x = retreatX
      mode.value = 'walk'
    } else if (Math.abs(distance) > preferredRange + 50) {
      position.value.x = clamp(position.value.x + direction * 110 * dt, 8, bounds().right)
      mode.value = 'walk'
    } else if (now >= current.nextAttackAt && !spellShot.value && !(petStats.magePath === 'fire' && petStats.level >= 8 && petStats.energy >= 65 && now >= nextFireUltimateAt)) {
      const startX = position.value.x + (facingRight.value ? 86 : 18)
      const startY = position.value.y + 38
      const endX = current.x + 44
      const endY = Math.max(72, ground() + 28)
      spellShot.value = { x: startX, y: startY, dx: endX - startX, dy: endY - startY, element: petStats.magePath }
      mode.value = 'cast'
      modeUntil = now + 420
      current.nextAttackAt = now + 1050
      if (!spendCombatEnergy(3)) return
      clearTimeout(projectileTimer)
      projectileTimer = setTimeout(() => {
        if (enemy.value === current && current.phase !== 'defeated') { damageEnemy(current, petStats.magePath === 'fire' ? 5 + petStats.level * 2 : 3 + petStats.level); if (petStats.magePath === 'water' && petStats.level >= 4) { current.frozen = true; setTimeout(() => { if (enemy.value === current) current.frozen = false }, 1600) } }
        spellShot.value = null
      }, 360)
    }
    if (petStats.magePath === 'fire' && petStats.level >= 8 && petStats.energy >= 65 && current.phase === 'engage' && now >= nextFireUltimateAt && !fireUltimate.value) {
      const startX = position.value.x + (facingRight.value ? 78 : 26)
      const startY = position.value.y + 24
      const targetX = current.x + 44
      const targetY = ground() + 28
      fireUltimateShot.value = { x: startX, y: startY, dx: targetX - startX, dy: targetY - startY }
      fireExplosionPosition.value = { x: targetX, y: targetY + 2 }
      fireUltimate.value = true; fireExplosion.value = false; mode.value = 'cast'; modeUntil = now + 1350; say('Сейчас будет жарко.'); nextFireUltimateAt = now + 9000; current.nextAttackAt = now + 6500; clearTimeout(projectileTimer);
      projectileTimer = setTimeout(() => { if (enemy.value === current && current.phase !== 'defeated') { fireExplosion.value = true; damageEnemy(current, current.hp); petStats.energy = 0; mode.value = 'exhausted'; modeUntil = performance.now() + 5200; say('...'); } fireUltimate.value = false; clearTimeout(combatTimer); combatTimer = setTimeout(() => { fireExplosion.value = false; if (enemy.value === current && current.phase === 'defeated') { enemy.value = null; mode.value = 'sleep'; scheduleEncounter(30000 + Math.random() * 20000) } }, 1050) }, 1350)
    }
  } else if (archetype === 'psionic') {
    // The psionic is a roaming aerial artillery platform; the enemy actively dodges and counter-rushes.
    psiFlight.value = true
    if (now >= psiNextFlightTargetAt) {
      psiFlightTarget = {
        x: clamp(24 + Math.random() * Math.max(1, window.innerWidth - 152), 8, bounds().right),
        y: clamp(88 + Math.random() * Math.max(1, ground() - 205), 68, ground() - 118)
      }
      psiNextFlightTargetAt = now + 780 + Math.random() * 920
    }
    const dx = psiFlightTarget.x - position.value.x
    const dy = psiFlightTarget.y - position.value.y
    const travel = Math.min(1, dt * 3.2)
    position.value.x = clamp(position.value.x + dx * travel, 8, bounds().right)
    position.value.y = clamp(position.value.y + dy * travel + Math.sin(now / 135) * 32 * dt, 68, ground() - 112)
    body.rotation.value = clamp(dx * .16, -27, 27)

    if (!current.frozen) {
      if (now >= psiEnemyNextDashAt) {
        const away = current.x + 44 < position.value.x + size / 2 ? -1 : 1
        const panicTarget = clamp(current.x + away * (130 + Math.random() * 210), 8, window.innerWidth - 96)
        current.psiTargetX = panicTarget
        psiEnemyDashUntil = now + 380 + Math.random() * 240
        psiEnemyNextDashAt = now + 1250 + Math.random() * 1100
      }
      const enemyDirection = current.psiTargetX >= current.x ? 1 : -1
      const enemySpeed = now < psiEnemyDashUntil ? 390 : 145
      current.x = clamp(current.x + enemyDirection * enemySpeed * dt, 8, window.innerWidth - 96)
      if (Math.abs(current.psiTargetX - current.x) < 8) current.psiTargetX = clamp(current.x + (Math.random() > .5 ? 1 : -1) * (90 + Math.random() * 160), 8, window.innerWidth - 96)
    }
    const movingDistance = current.x + 44 - (position.value.x + size / 2)
    facingRight.value = movingDistance > 0
    mode.value = now >= current.nextAttackAt ? 'cast' : 'zoomies'
    if (now >= current.nextAttackAt) {
      const ultimate = petStats.level >= 8 && now >= nextPsiUltimateAt
      if (!spendCombatEnergy(ultimate ? 12 : 5)) return
      current.nextAttackAt = now + (ultimate ? 6100 : 2850)
      if (ultimate) {
        psiUltimate.value = true
        psiShield.value = true
        say('ПСИХОТЕКСТ: АБСОЛЮТНЫЙ ХАОС!')
        nextPsiUltimateAt = now + 14000
        psiChaosAttack(current, true)
        psiTimeout(() => { psiUltimate.value = false; psiShield.value = false }, 1900)
      } else {
        const lines = ['ЭЙ, НЕ УБЕГАЙ', 'ЛОВИ СЛОВО', '404: ТЫ НЕ УЙДЁШЬ', 'ОТМЕНА РЕАЛЬНОСТИ']
        say(lines[Math.floor(Math.random() * lines.length)])
        psiChaosAttack(current, false)
      }
    }
  } else if (archetype === 'bandit') {
    facingRight.value = direction > 0
    position.value.y = ground()
    mode.value = 'idle'
    if (now >= nextBanditAttackAt && !helperAttackPhase.includes('outbound') && helperAttackPhase.some(phase => phase === 'idle')) {
      const readyIndex = helperAttackPhase.findIndex(phase => phase === 'idle')
      nextBanditHelperIndex = (readyIndex + 1) % helperBodies.length
      if (readyIndex >= 0) {
        const helperBody = helperBodies[readyIndex]
        const helper = helpers.value[readyIndex]
        helperBody.setPosition(helper.x, helper.y)
        const targetDistance = Math.abs((current.x + 44) - (helper.x + 27))
        const launchDirection = current.x + 44 >= helper.x + 27 ? 1 : -1
        const launchSpeed = clamp(targetDistance * 1.8, 760, 1550)
        helperBody.launch(launchDirection * launchSpeed, -360)
        helperAttackPhase[readyIndex] = 'outbound'
        helpers.value[readyIndex] = { ...helper, mode: 'zoomies' }
        if (!spendCombatEnergy(4)) return
        nextBanditAttackAt = now + 1450
        say(helperAttackPhase[1 - readyIndex] === 'stunt' ? 'ДВОЙНОЙ ЗАМЕС!' : readyIndex === 0 ? 'ПЕРВЫЙ ПОШЁЛ!' : 'СМЕНА!')
      } else {
        nextBanditAttackAt = now + 220
      }
    }
  } else {
    // The guardian commits to an over-the-top shield-first shoulder charge.
    facingRight.value = direction > 0
    position.value.y = ground()
    if (Math.abs(distance) > 102) {
      position.value.x = clamp(position.value.x + direction * 360 * dt, 8, bounds().right)
      mode.value = 'zoomies'
    } else if (now >= current.nextAttackAt) {
      mode.value = 'attack'
      modeUntil = now + 520
      position.value.x = clamp(position.value.x + direction * 16, 8, bounds().right)
      current.x = clamp(current.x + direction * 34, -80, window.innerWidth - 8)
      if (!spendCombatEnergy(6)) return
      damageEnemy(current, 10 + petStats.level * 2)
      current.nextAttackAt = now + 1450
    } else if (now > modeUntil) {
      mode.value = 'defend'
    }
  }
  if (now > modeUntil && (mode.value === 'attack' || mode.value === 'cast')) mode.value = archetype === 'guardian' ? 'defend' : 'idle'
  if (position.value.y !== ground() && !(archetype === 'psionic' && psiFlight.value)) position.value.y = ground()
}
function startCompanion() {
  clearTimeout(combatTrialTimer); combatTrial.value = null
  nextFireUltimateAt = performance.now() + 4200
  nextPsiUltimateAt = performance.now() + 7000
  nextBanditAttackAt = 0
  helperAttackPhase[0] = 'idle'; helperAttackPhase[1] = 'idle'
  position.value = { x: clamp(window.innerWidth / 2 - size / 2, 8, bounds().right), y: ground() }
  body.setPosition(position.value.x, position.value.y)
  helperBodies.forEach((helperBody, index) => {
    const x = clamp(position.value.x + (index === 0 ? -34 : 54), 8, bounds().right)
    const y = ground() + 50
    helperBody.setPosition(x, y)
    helpers.value[index] = { x, y, mode: 'idle' }
  })
  modeUntil = performance.now() + 1200
  if (!raf) raf = requestAnimationFrame(frame)
  if (!tickTimer) tickTimer = setInterval(() => { const now = Date.now(); tickPet(now - lastTick, mode.value === 'sleep' && !enemy.value && !combatTrial.value); lastTick = now }, 1_000)
  lastTick = Date.now()
  scheduleEncounter()
}
function stopCompanion() { clearTimeout(combatTrialTimer); combatTrial.value = null; psiTimers.splice(0).forEach(clearTimeout); psiDebris.value = []; psiWords.value = []; psiTextMasks.splice(0).forEach(mask => mask.remove()); psiFlight.value = false; psiEnemyOffset = 0; psiNextFlightTargetAt = 0; psiEnemyDashUntil = 0; psiEnemyNextDashAt = 0; banditSlashTimers.splice(0).forEach(clearTimeout); banditSlashes.value = []; cancelAnimationFrame(raf); helperAttackPhase[0] = 'idle'; helperAttackPhase[1] = 'idle'; raf = 0; body.stop(); helperBodies.forEach(helperBody => helperBody.stop()); clearInterval(tickTimer); tickTimer = undefined; clearTimeout(encounterTimer); clearTimeout(combatTimer); clearTimeout(projectileTimer); spellShot.value = null; fireUltimate.value = false; fireExplosion.value = false; psiShield.value = false; psiUltimate.value = false; enemy.value = null; panelOpen.value = false }
watch(() => petStats.enabled, enabled => enabled ? startCompanion() : stopCompanion())
onMounted(() => {
  window.addEventListener('keydown', onCombatTrialKeydown)
  window.addEventListener('resize', resize)
  visibilityHandler = () => {
    lastFrame = 0
    lastTick = Date.now()
    if (document.hidden) clearTimeout(encounterTimer)
    else if (petStats.enabled && !enemy.value) scheduleEncounter()
  }
  document.addEventListener('visibilitychange', visibilityHandler)
  if (petStats.enabled) startCompanion()
})
onBeforeUnmount(() => { stopCompanion(); clearTimeout(messageTimer); window.removeEventListener('keydown', onCombatTrialKeydown); window.removeEventListener('resize', resize); if (visibilityHandler) document.removeEventListener('visibilitychange', visibilityHandler) })
</script>

<template>
  <Teleport to="body">
    <div v-if="petStats.enabled" class="pet-companion" :class="{ 'pet-companion--dragging': !!drag }">
      <PetBattleEnemy v-if="enemy" :kind="enemy.kind" :hp="enemy.hp" :max-hp="enemy.maxHp" :frozen="enemy.frozen" :style="{ transform: enemyTransform }" />
      <div v-if="combatTrial" class="pet-combat-trial" role="group" aria-label="Испытание на восстановление энергии">
        <div class="pet-combat-trial__prompt"><b>ПОСЛЕДНИЙ РЫВОК!</b><span>Попади по 4 целям за 7 секунд · клавиши 1–4</span><strong>{{ combatTrial.hits }}/4</strong></div>
        <button v-for="target in combatTrial.targets" :key="target.id" type="button" class="pet-combat-trial__target" :class="{ 'is-bandit': petStats.class === 'bandit' }" :style="{ left: target.x + 'px', top: target.y + 'px' }" :aria-label="'Цель ' + target.key" @click="hitCombatTrialTarget(target.id)">
          <PetSprite v-if="petStats.class === 'bandit'" mode="zoomies" pet-class="bandit" :level="petStats.level" :fur-color="petStats.furColor" />
          <span v-else>{{ petStats.class === 'mage' ? '✦' : petStats.class === 'psionic' ? '✧' : '⬟' }}</span><kbd>{{ target.key }}</kbd>
        </button>
      </div>
      <div v-for="debris in psiDebris" :key="'psi-' + debris.id" class="pet-psi-debris" :class="'is-' + debris.kind" :style="{ left: debris.x + 'px', top: debris.y + 'px', '--debris-dx': debris.dx + 'px', '--debris-dy': debris.dy + 'px', '--debris-spin': debris.spin + 'deg' }" aria-hidden="true"><i /></div>
      <div v-for="word in psiWords" :key="'psi-word-' + word.id" class="pet-psi-word" :style="{ left: word.x + 'px', top: word.y + 'px', '--debris-dx': word.dx + 'px', '--debris-dy': word.dy + 'px', '--debris-spin': word.spin + 'deg' }" aria-hidden="true">{{ word.text }}</div>
      <div v-for="slash in banditSlashes" :key="slash.id" class="pet-bandit-slash" :style="{ left: slash.x + 'px', top: slash.y + 'px', '--slash-angle': slash.angle + 'deg' }" aria-hidden="true"><i /><i /><i /></div>
      <div v-if="spellShot" class="pet-spell-shot" :class="spellShot.element === 'fire' ? 'is-fire' : 'is-water'" :style="{ left: `${spellShot.x}px`, top: `${spellShot.y}px`, '--spell-dx': `${spellShot.dx}px`, '--spell-dy': `${spellShot.dy}px` }"><i /></div><div v-if="fireUltimate" class="pet-fire-ultimate" :style="{ left: `${fireUltimateShot.x}px`, top: `${fireUltimateShot.y}px`, '--orb-dx': `${fireUltimateShot.dx}px`, '--orb-dy': `${fireUltimateShot.dy}px` }"><span>КОНЦЕНТРАЦИЯ МАНЫ</span><i /><b>1.35</b></div><div v-if="fireExplosion" class="pet-fire-explosion" :style="{ '--blast-x': `${fireExplosionPosition.x}px`, '--blast-y': `${fireExplosionPosition.y}px` }" aria-hidden="true"><i /><i /><i /><span /></div>
      <template v-if="petStats.class === 'bandit' && !drag && !body.active.value">
        <div v-for="(helper, index) in helpers" :key="index" class="pet-bandit-pal" :class="['is-' + banditStunt, 'pal-' + index, { 'is-spinning': helper.mode === 'attack' }]" :style="{ left: helper.x + 'px', top: helper.y + 'px', rotate: helperSpin[index] + 'deg' }">
          <PetSprite :mode="helper.mode" :facing-right="facingRight" pet-class="bandit" :level="petStats.level" />
        </div>
      </template>
      <button ref="pet" type="button" class="pet-companion__character" :style="{ transform, '--pet-counter-rotation': `${-body.rotation.value}deg` }" aria-label="Кодик, кот-компаньон. Нажмите, чтобы открыть меню, или перетащите и отпустите." :aria-expanded="panelOpen" @pointerdown="onPointerDown" @pointermove="onPointerMove" @pointerup="onPointerUp" @pointercancel="onPointerCancel" @keydown="onKeydown">
        <span v-if="message" class="pet-companion__bubble">{{ message }}</span>
        <div v-if="psiShield" class="pet-psi-shield" :class="{ 'is-ultimate': psiUltimate }" aria-hidden="true"><i /><i /><i /></div>
        <PetSprite :mode="mode" :face="face" :facing-right="facingRight" :speed="mode === 'zoomies' ? 1.8 : 1" :pet-class="petStats.class" :mage-path="petStats.magePath" :level="petStats.level" :fur-color="petStats.furColor" :outfit="petStats.outfit" />
      </button>
      <Transition name="pet-panel">
        <section v-if="panelOpen" ref="panel" class="pet-companion__panel" :style="panelStyle" aria-label="Панель питомца">
          <header class="pet-companion__panel-head" @pointerdown="panelPointerDown" @pointermove="panelPointerMove" @pointerup="panelPointerUp" @pointercancel="panelPointerCancel">
            <div class="pet-companion__avatar"><PetSprite mode="idle" :pet-class="petStats.class" :mage-path="petStats.magePath" :level="petStats.level" :fur-color="petStats.furColor" :outfit="petStats.outfit" /></div>
            <div class="pet-companion__identity"><strong>{{ petStats.name }}</strong><span>Твой маленький компаньон</span></div>
            <span class="pet-companion__level">LVL {{ petStats.level }}</span>
            <button type="button" class="pet-companion__close" aria-label="Закрыть панель" @click="panelOpen = false">×</button>
          </header>
          <p class="pet-companion__mood"><span class="pet-companion__status-dot"></span>{{ faceMood }}</p>
          <div class="pet-companion__class-picker">
            <div class="pet-companion__section-label">Класс <span>{{ classes.find(item => item.id === petStats.class)?.name }}</span></div>
            <div class="pet-companion__class-grid">
              <button v-for="item in classes" :key="item.id" type="button" :disabled="!!enemy" :class="{ active: petStats.class === item.id }" :title="item.detail" @click="chooseClass(item.id)"><span>{{ item.icon }}</span>{{ item.name }}</button>
            </div>
            <p>{{ enemy ? 'Класс заблокирован до окончания боя.' : classes.find(item => item.id === petStats.class)?.detail }}</p>
          </div>
          <div class="pet-companion__appearance">
            <div class="pet-companion__section-label">Внешний вид <span>Цвет и одежда</span></div>
            <div class="pet-companion__section-label pet-companion__sub-label">Окрас</div>
            <div class="pet-companion__color-grid"><button v-for="item in furColors" :key="item.id" type="button" :title="item.name" :aria-label="item.name" :class="{ active: petStats.furColor === item.id }" :style="{ '--swatch': item.color }" @click="chooseFurColor(item.id)"></button></div>
            <div class="pet-companion__section-label pet-companion__sub-label">Одежда</div>
            <div class="pet-companion__outfit-grid"><button v-for="item in outfits" :key="item.id" type="button" :class="{ active: petStats.outfit === item.id }" @click="chooseOutfit(item.id)">{{ item.name }}</button></div>
          </div>
          <div class="pet-companion__stats">
            <div class="pet-companion__stat"><div><span>Настроение</span><b>{{ Math.round(petStats.mood) }}%</b></div><div class="pet-companion__track"><i :style="bar(petStats.mood)" class="is-mood" /></div></div>
            <div class="pet-companion__stat"><div><span>Сытость</span><b>{{ Math.round(petStats.hunger) }}%</b></div><div class="pet-companion__track"><i :style="bar(petStats.hunger)" class="is-hunger" /></div></div>
            <div class="pet-companion__stat"><div><span>Энергия</span><b>{{ Math.round(petStats.energy) }}%</b></div><div class="pet-companion__track"><i :style="bar(petStats.energy)" class="is-energy" /></div></div>
          </div>
          <div v-if="enemy" class="pet-companion__enemy">
            <div><span>{{ enemy.kind === 'null' ? 'Null' : enemy.kind === 'leak' ? 'Memory Leak' : enemy.kind === 'glitch' ? 'The Glitch' : enemy.kind === 'crawler' ? 'Crawler' : 'Buffer' }}</span><b>HP {{ Math.max(0, enemy.hp) }}/{{ enemy.maxHp }}</b></div>
            <div class="pet-companion__track"><i :style="bar(Math.max(0, enemy.hp) / enemy.maxHp * 100)" /></div>
          </div>
          <div v-if="!enemy" class="pet-companion__actions"><button type="button" @click="interact('pet')"><span>♡</span> Погладить</button><button type="button" @click="interact('feed')"><span>✦</span> Покормить</button></div>
          <div class="pet-companion__progression">
            <div class="pet-companion__section-label">Развитие класса <span>уровень {{ petStats.level }}</span></div>
            <template v-if="petStats.class === 'mage'">
              <div class="pet-companion__path-grid">
                <button v-for="path in magePaths" :key="path.id" type="button" :disabled="petStats.level < 2" :class="{ active: petStats.magePath === path.id }" @click="chooseMagePath(path.id)">{{ path.name }}</button>
              </div>
              <p>{{ magePaths.find(path => path.id === petStats.magePath)?.detail }}</p>
              <div class="pet-companion__unlock"><b>Открыто:</b> {{ petStats.magePath === 'fire' ? (petStats.level >= 8 ? 'Большой взрыв — эффектный каст, гарантированный ваншот и полное истощение' : 'Огненные снаряды') : (petStats.level >= 4 ? 'Ледяная магия — замедление и заморозка' : 'Водяные снаряды') }}</div>
            </template>
            <div v-else class="pet-companion__unlock"><b>{{ classes.find(item => item.id === petStats.class)?.name }}:</b> {{ petStats.class === 'guardian' ? 'Усиление брони и тяжёлых ответных ударов' : petStats.class === 'psionic' ? (petStats.level >= 8 ? 'Абсолютный хаос — шквал булыжников и психотекста' : 'Парит над ареной и атакует издалека камнями, ветками и буквальными текстовыми снарядами; на 8 уровне — Абсолютный хаос') : 'Два автономных котёнка из банды, скорость и сила атак растут с уровнем' }}</div>
          </div>
          <section v-if="isDev" class="pet-dev">
            <button type="button" class="pet-dev__toggle" @click="devPanelOpen = !devPanelOpen"><span>⚙</span> Инструменты разработчика <b>{{ devPanelOpen ? '−' : '+' }}</b></button>
            <div v-if="devPanelOpen" class="pet-dev__body">
              <div class="pet-dev__status"><span>Режим: {{ mode }}</span><span>Бой: {{ enemy ? enemy.phase : 'нет' }}</span><span>Энергия: {{ Math.round(petStats.energy) }}%</span></div>
              <div class="pet-dev__label">Энергия</div>
              <div class="pet-dev__buttons"><button type="button" @click="devSetEnergy(0)">0%</button><button type="button" @click="devSetEnergy(25)">25%</button><button type="button" @click="devSetEnergy(50)">50%</button><button type="button" @click="devSetEnergy(100)">100%</button></div>
              <div class="pet-dev__label">Сражения</div>
              <div class="pet-dev__buttons"><button type="button" @click="devStartEncounter()">Случайный враг</button><button type="button" @click="devStartTrial()">Испытание</button><button type="button" @click="devStopBattle()">Завершить бой</button></div>
              <div class="pet-dev__buttons pet-dev__enemies"><button v-for="item in enemies" :key="item.kind" type="button" @click="devStartEncounter(item.kind)">{{ item.kind }}</button></div>
            </div>
          </section>
          <footer class="pet-companion__footer"><span>{{ petStats.xp % 60 }}/60 XP до следующего уровня</span><button type="button" @click="onHide">Спрятать котика</button></footer>
        </section>
      </Transition>
    </div>
    <button v-else type="button" class="pet-companion__restore" aria-label="Позвать котика" title="Позвать Кодика" @click="togglePet"><span>🐾</span></button>
  </Teleport>
</template>

<style>
.pet-companion{position:fixed;inset:0;z-index:44;pointer-events:none;overflow:clip}
.pet-combat-trial{position:fixed;inset:0;z-index:12;pointer-events:none}
.pet-combat-trial__prompt{position:absolute;left:50%;top:16%;transform:translateX(-50%);display:grid;justify-items:center;gap:6px;padding:12px 18px;border:1px solid rgb(190 164 255/.65);border-radius:14px;background:color-mix(in srgb,var(--background) 92%,#a78bfa);color:var(--foreground);box-shadow:0 8px 35px rgb(75 45 130/.2);font:600 12px/1.3 Inter,system-ui,sans-serif;text-align:center}
.pet-combat-trial__prompt b{font-size:15px;letter-spacing:.08em}.pet-combat-trial__prompt span{font-size:11px;color:var(--muted)}.pet-combat-trial__prompt strong{font-size:19px;color:#9875df}
.pet-combat-trial__target{position:absolute;display:grid;place-items:center;width:58px;height:58px;padding:0;border:2px solid #bba2ff;border-radius:50%;background:radial-gradient(circle,#fff 0 25%,#d9caff 65%,#9875df);color:#583b91;box-shadow:0 0 24px rgb(165 132 255/.75);pointer-events:auto;cursor:pointer;animation:trial-target-pop .2s ease-out both}
.pet-combat-trial__target>span{font-size:27px}.pet-combat-trial__target.is-bandit{border:0;background:transparent;box-shadow:none}.pet-combat-trial__target kbd{position:absolute;right:-5px;bottom:-5px;min-width:19px;padding:2px 4px;border:1px solid #fff;border-radius:6px;background:#563b88;color:white;font:800 10px/1.2 Inter,system-ui,sans-serif}
@keyframes trial-target-pop{from{opacity:0;scale:.35}to{opacity:1;scale:1}}

.pet-spell-shot{position:absolute;left:0;top:0;width:18px;height:18px;z-index:3;pointer-events:none;animation:pet-spell-flight .36s ease-in forwards;filter:drop-shadow(0 0 8px #8bd8ff)}
.pet-spell-shot i{display:block;width:100%;height:100%;border:2px solid #dffaff;border-radius:50%;background:radial-gradient(circle,#fff 0 18%,#8ee5ff 32%,#6a8fff 72%)}
.pet-bandit-pal{position:absolute;width:54px;height:54px;z-index:2;pointer-events:none;filter:drop-shadow(0 4px 5px rgb(0 0 0/.18));transform-origin:50% 85%}
.pet-bandit-slash{position:absolute;width:42px;height:34px;z-index:4;pointer-events:none;transform:rotate(var(--slash-angle));filter:drop-shadow(0 1px 2px rgb(0 0 0/.28));animation:bandit-slash-hit .36s cubic-bezier(.15,.8,.25,1) both}.pet-bandit-slash i{position:absolute;left:5px;top:50%;width:32px;height:4px;border-radius:100%;background:linear-gradient(90deg,transparent 0%,#fff5cf 18%,#f6c76f 54%,#fff 78%,transparent 100%);box-shadow:0 0 5px rgb(255 202 111/.8);transform:rotate(-28deg) scaleX(.1);transform-origin:left center}.pet-bandit-slash i:nth-child(2){top:35%;left:10px;width:25px;transform:rotate(-48deg) scaleX(.1)}.pet-bandit-slash i:nth-child(3){top:66%;left:8px;width:27px;transform:rotate(-10deg) scaleX(.1)}@keyframes bandit-slash-hit{0%{opacity:0;scale:.35}18%{opacity:1;scale:1.12}65%{opacity:1}100%{opacity:0;scale:1.28;translate:0 -9px}}.pet-bandit-slash i{animation:bandit-slash-streak .3s ease-out both}@keyframes bandit-slash-streak{0%{transform:rotate(-28deg) scaleX(.05)}35%{transform:rotate(-28deg) scaleX(1.12)}100%{transform:rotate(-28deg) scaleX(.65)}}.pet-bandit-pal.is-slip{animation:bandit-slip .72s ease-out both}
.pet-bandit-pal.is-pileup{animation:bandit-pileup .85s ease-in-out both}
.pet-bandit-pal.is-spin{animation:bandit-spin 1.05s ease-in-out both}
.pet-bandit-pal.is-launch{animation:bandit-launch .78s cubic-bezier(.2,.8,.2,1) both}
.pet-bandit-pal.is-pinball{animation:bandit-pinball .92s ease-in-out both}
.pet-bandit-pal.is-tumble{animation:bandit-tumble 1.1s ease-in-out both}
.pet-bandit-pal.is-stack{animation:bandit-stack .88s ease-in-out both}
.pet-bandit-pal.is-ricochet{animation:bandit-ricochet .76s ease-in-out both}
.pet-bandit-pal.pal-1.is-pileup,.pet-bandit-pal.pal-1.is-stack{z-index:3;animation-delay:.08s}
@keyframes bandit-slip{0%,100%{transform:rotate(0)}35%{transform:rotate(38deg) scale(.9,1.08)}70%{transform:rotate(-18deg)}}
@keyframes bandit-pileup{0%,100%{transform:translateY(0) rotate(0)}45%{transform:translateY(-16px) rotate(18deg)}70%{transform:translateY(4px) rotate(-12deg)}}
@keyframes bandit-spin{0%{transform:rotate(0) scale(1)}38%{transform:rotate(720deg) scale(1.12, .88)}72%{transform:rotate(1080deg) scale(.9,1.08)}100%{transform:rotate(1440deg) scale(1)}}
@keyframes bandit-launch{0%,100%{transform:rotate(0)}45%{transform:rotate(32deg) scale(.88,1.12)}75%{transform:rotate(-12deg)}}
@keyframes bandit-pinball{0%,100%{transform:rotate(0)}30%{transform:rotate(-42deg) scale(.9,1.08)}65%{transform:rotate(38deg)}}
@keyframes bandit-tumble{0%,100%{transform:rotate(0)}50%{transform:rotate(170deg) scale(.94)}}
@keyframes bandit-stack{0%,100%{transform:translateY(0) rotate(0)}50%{transform:translateY(-14px) rotate(24deg) scale(.9)}}
@keyframes bandit-ricochet{0%,100%{transform:rotate(0)}35%{transform:rotate(-36deg)}70%{transform:rotate(28deg)}}
.pet-bandit-pal .pet-art{width:54px;height:54px}
.pet-companion__path-grid{display:grid;grid-template-columns:1fr 1fr;gap:7px}
.pet-companion__path-grid button{padding:9px;border:1px solid var(--border);border-radius:9px;background:transparent;color:var(--foreground);font-size:11px;font-weight:650;cursor:pointer}
.pet-companion__path-grid button.active{border-color:#d9954e;background:rgb(217 149 78/.12)}
.pet-companion__path-grid button:disabled{opacity:.35;cursor:not-allowed}
.pet-companion__progression{display:grid;gap:8px;margin-top:14px;padding-top:12px;border-top:1px solid var(--border)}
.pet-companion__progression p,.pet-companion__unlock{margin:0;color:var(--muted);font-size:10px;line-height:1.5}
.pet-companion__unlock{padding:9px;border-radius:9px;background:color-mix(in srgb,var(--foreground) 5%,transparent)}
.pet-spell-shot.is-fire i{border-color:#ffe2a6;background:radial-gradient(circle,#fff8d8 0 12%,#ffb347 35%,#e94d27 75%);box-shadow:0 0 18px #ff692e}
.pet-spell-shot.is-water i{border-color:#e1fbff;background:radial-gradient(circle,#fff 0 15%,#9eeaff 38%,#388bd5 78%);box-shadow:0 0 18px #58caff}
.pet-fire-ultimate{position:absolute;z-index:5;display:grid;justify-items:center;gap:12px;color:#ffcf91;font:800 10px/1 Inter,system-ui,sans-serif;letter-spacing:.16em;text-shadow:0 2px 12px #f50;pointer-events:none;animation:ultimate-shake .12s linear infinite alternate}
.pet-fire-ultimate i{position:absolute;left:-27px;top:-27px;width:54px;height:54px;border-radius:50%;background:radial-gradient(circle,#fff 0 5%,#fff8d8 9%,#ffbd50 22%,#ed5428 48%,#8d1d13 61%,transparent 73%);box-shadow:0 0 35px #f60,0 0 85px #e43;animation:fire-orb-flight 1.35s cubic-bezier(.18,.72,.18,1) forwards;transform-origin:center}
.pet-fire-ultimate span{position:absolute;left:50%;top:-34px;transform:translateX(-50%);white-space:nowrap}
.pet-fire-ultimate b{position:absolute;left:68px;top:12px;font-size:22px;color:white;text-shadow:0 0 18px #f70}
.pet-fire-explosion{position:fixed;inset:0;z-index:8;pointer-events:none;overflow:visible;mix-blend-mode:screen;animation:fire-screen-flash .95s ease-out forwards;background:radial-gradient(circle at var(--blast-x) var(--blast-y),rgb(255 238 174/.55),rgb(255 111 34/.28) 10%,transparent 30%)}
.pet-fire-explosion i{position:absolute;left:var(--blast-x);top:var(--blast-y);width:20px;height:20px;border:7px solid #fff4bd;border-radius:50%;transform:translate(-50%,-50%);box-shadow:0 0 24px #ff8a28;animation:fire-ring .9s cubic-bezier(.08,.72,.2,1) forwards}
.pet-fire-explosion i:nth-child(2){border-color:#ffb44c;animation-delay:.08s}.pet-fire-explosion i:nth-child(3){border-color:#e94c24;animation-delay:.16s}
.pet-fire-explosion span{position:absolute;left:var(--blast-x);top:var(--blast-y);width:28px;height:28px;border-radius:50%;background:#fff;box-shadow:0 0 55px 35px #ff9a38,0 0 110px 65px #e43;transform:translate(-50%,-50%);animation:fire-core .8s ease-out forwards}
@keyframes fire-ring{to{width:min(150vw,1200px);height:min(150vw,1200px);opacity:0;border-width:2px}}
@keyframes fire-core{to{transform:translate(-50%,-50%) scale(15);opacity:0}}
@keyframes fire-screen-flash{0%{opacity:0}18%{opacity:1}100%{opacity:0}}
@keyframes ultimate-shake{to{translate:2px -2px;filter:brightness(1.25)}}
@keyframes fire-orb-flight{0%{transform:translate3d(0,0,0) scale(.8) rotate(0);filter:brightness(1)}45%{filter:brightness(1.8)}100%{transform:translate3d(var(--orb-dx),var(--orb-dy),0) scale(3.8) rotate(160deg);filter:brightness(2.2)}}
.pet-companion__character{position:absolute;top:0;left:0;width:104px;height:104px;padding:0;border:0;background:transparent;cursor:grab;pointer-events:auto;touch-action:none;user-select:none;will-change:transform;transition:filter .2s}
.pet-companion__character:active{cursor:grabbing}
.pet-companion__character:focus-visible,.pet-companion__restore:focus-visible,.pet-companion__panel button:focus-visible{outline:2px solid #d9954e;outline-offset:4px}
.pet-companion__bubble{position:absolute;left:50%;bottom:calc(100% - 5px);width:max-content;max-width:230px;padding:9px 13px;border:1px solid var(--border);border-radius:14px;background:var(--background);color:var(--foreground);font:500 12px/1.45 Inter,system-ui,sans-serif;box-shadow:0 8px 28px rgb(0 0 0/.12);transform:translateX(-50%) rotate(var(--pet-counter-rotation,0deg));transform-origin:50% 50%;animation:pet-bubble-in .2s ease-out}
.pet-companion__panel{position:absolute;left:20px;bottom:24px;width:min(440px,calc(100vw - 40px));min-width:min(300px,calc(100vw - 24px));height:min(680px,82vh);max-height:84vh;min-height:min(380px,55vh);resize:both;overflow:auto;padding:19px;border:1px solid var(--border);border-radius:20px;background:color-mix(in srgb,var(--background) 94%,transparent);color:var(--foreground);box-shadow:0 18px 55px rgb(0 0 0/.18);backdrop-filter:blur(20px);pointer-events:auto;font-family:Inter,system-ui,sans-serif}
.pet-companion__panel-head{display:flex;align-items:center;gap:11px;cursor:grab;user-select:none;touch-action:none}.pet-companion__panel-head:active{cursor:grabbing}
.pet-companion__avatar{width:48px;height:48px;flex:none;border-radius:15px;background:linear-gradient(145deg,#fff1d9,#f4c88f);overflow:hidden}
.pet-companion__identity{display:grid;gap:3px;min-width:0;flex:1}
.pet-companion__identity strong{font-size:14px;font-weight:700}
.pet-companion__identity span,.pet-companion__mood,.pet-companion__footer{font-size:11px;color:var(--muted)}
.pet-companion__level{padding:5px 7px;border-radius:7px;background:rgb(224 157 79/.14);color:#c17c36;font-size:9px;font-weight:800;letter-spacing:.08em}
.pet-companion__close{width:27px;height:27px;border:0;border-radius:8px;background:transparent;color:var(--muted);font-size:20px;cursor:pointer}
.pet-companion__mood{display:flex;align-items:center;gap:7px;margin:17px 0 14px}
.pet-companion__status-dot{width:7px;height:7px;border-radius:50%;background:#76b58b;box-shadow:0 0 0 3px rgb(118 181 139/.13)}
.pet-companion__stats{display:grid;gap:12px}
.pet-companion__stat>div:first-child{display:flex;justify-content:space-between;margin-bottom:6px;font-size:11px}
.pet-companion__stat span{color:var(--muted)}
.pet-companion__stat b{font-size:10px;font-weight:650;font-variant-numeric:tabular-nums}
.pet-companion__track{height:6px;border-radius:99px;background:var(--border);overflow:hidden}
.pet-companion__track i{display:block;height:100%;border-radius:inherit;transition:width .35s ease}
.pet-companion__track .is-mood{background:linear-gradient(90deg,#e9a1a0,#d98585)}
.pet-companion__track .is-hunger{background:linear-gradient(90deg,#edbd78,#d99748)}
.pet-companion__track .is-energy{background:linear-gradient(90deg,#91b9a2,#5e9d7c)}
.pet-companion__actions{display:grid;grid-template-columns:1fr 1fr;gap:8px;margin-top:18px}
.pet-companion__actions button{height:38px;border:1px solid var(--border);border-radius:11px;background:transparent;color:var(--foreground);font-size:11px;font-weight:600;cursor:pointer;transition:background .2s,border-color .2s}
.pet-companion__actions button:hover{background:color-mix(in srgb,var(--foreground) 5%,transparent);border-color:color-mix(in srgb,var(--foreground) 20%,var(--border))}
.pet-companion__actions button span{margin-right:5px;color:#d58b55;font-size:15px}
.pet-companion__appearance{display:grid;gap:8px;margin:14px 0;padding:11px;border:1px solid var(--border);border-radius:12px}
.pet-companion__sub-label{margin:0;font-size:10px!important;color:var(--muted)}
.pet-companion__color-grid{display:grid;grid-template-columns:repeat(6,1fr);gap:8px}
.pet-companion__color-grid button{width:28px;height:28px;justify-self:center;border:2px solid transparent;border-radius:50%;background:var(--swatch);cursor:pointer;box-shadow:inset 0 0 0 1px rgb(0 0 0/.12)}
.pet-companion__color-grid button.active{outline:2px solid #d9954e;outline-offset:2px}
.pet-companion__outfit-grid{display:grid;grid-template-columns:repeat(3,minmax(0,1fr));gap:5px}
.pet-companion__outfit-grid button{padding:7px 4px;border:1px solid var(--border);border-radius:8px;background:transparent;color:var(--muted);font-size:9px;cursor:pointer}
.pet-companion__outfit-grid button.active{border-color:#d9954e;background:rgb(217 149 78/.12);color:var(--foreground)}
.pet-companion__class-picker{margin:14px 0}
.pet-companion__section-label{display:flex;justify-content:space-between;gap:8px;margin-bottom:8px;font-size:11px;font-weight:700}
.pet-companion__section-label span{color:var(--muted);font-size:10px;font-weight:500}
.pet-companion__class-grid{display:grid;grid-template-columns:repeat(4,minmax(0,1fr));gap:5px}
.pet-companion__class-grid button{display:grid;justify-items:center;gap:4px;padding:7px 2px;border:1px solid var(--border);border-radius:9px;background:transparent;color:var(--muted);font-size:9px;cursor:pointer}
.pet-companion__class-grid button span{font-size:17px}
.pet-companion__class-grid button.active{border-color:#d9954e;background:rgb(217 149 78/.12);color:var(--foreground)}
.pet-companion__class-picker p{margin:6px 0 0;color:var(--muted);font-size:10px}
.pet-psi-debris{position:absolute;z-index:5;width:22px;height:22px;pointer-events:none;animation:psi-debris-flight .42s cubic-bezier(.25,.65,.3,1) both;filter:drop-shadow(0 3px 4px rgb(0 0 0/.28))}.pet-psi-word{position:absolute;z-index:6;pointer-events:none;padding:5px 9px;border:2px solid #d8caff;border-radius:9px;background:linear-gradient(135deg,#fff8ff,#b9a2ff);color:#4d327f;font:1000 13px/1.1 Inter,system-ui,sans-serif;white-space:nowrap;text-shadow:0 1px #fff;box-shadow:0 0 18px rgb(172 139 255/.85);animation:psi-debris-flight .62s cubic-bezier(.2,.8,.25,1) both;}.pet-psi-debris i{display:block;width:100%;height:100%;background:linear-gradient(145deg,#b7b0a5,#686b78);clip-path:polygon(18% 8%,78% 0,100% 48%,73% 100%,14% 82%,0 35%)}.pet-psi-debris.is-pebble{width:10px;height:10px}.pet-psi-debris.is-rock{width:19px;height:17px}.pet-psi-debris.is-boulder{width:34px;height:30px}.pet-psi-debris.is-branch{width:36px;height:9px}.pet-psi-debris.is-branch i{height:7px;margin-top:3px;border-radius:8px;background:linear-gradient(90deg,#68462e,#a77b49,#59432e);clip-path:polygon(0 40%,80% 0,100% 45%,18% 100%)}@keyframes psi-debris-flight{0%{opacity:0;transform:translate(0,0) rotate(0) scale(.5)}12%{opacity:1}78%{opacity:1}100%{opacity:0;transform:translate(var(--debris-dx),var(--debris-dy)) rotate(var(--debris-spin)) scale(1.12)}}.pet-psi-shield{position:absolute;left:50%;top:50%;width:132px;height:132px;transform:translate(-50%,-55%);pointer-events:none;border:2px solid rgb(164 139 255/.65);border-radius:50%;background:radial-gradient(circle,rgb(153 130 255/.16),transparent 68%);box-shadow:0 0 24px rgb(143 121 255/.38);animation:psi-pulse .8s ease-in-out infinite alternate}.pet-psi-shield i{position:absolute;width:9px;height:9px;border-radius:50%;background:#c9bdff;box-shadow:0 0 12px #9b8aff}.pet-psi-shield i:nth-child(1){top:8px;left:50%}.pet-psi-shield i:nth-child(2){right:8px;bottom:28px}.pet-psi-shield i:nth-child(3){left:8px;bottom:28px}.pet-psi-shield.is-ultimate{width:210px;height:210px;border-width:3px;box-shadow:0 0 42px rgb(143 121 255/.7);animation:psi-ultimate .8s ease-in-out infinite alternate}@keyframes psi-pulse{to{transform:translate(-50%,-55%) scale(1.08);opacity:.7}}@keyframes psi-ultimate{to{transform:translate(-50%,-55%) scale(1.18);opacity:.9}}.pet-companion__enemy-sprite{position:absolute;top:0;left:0;display:grid;justify-items:center;gap:3px;min-width:52px;padding:5px 7px;border:1px solid rgb(205 111 92/.35);border-radius:11px;background:var(--background);color:var(--foreground);box-shadow:0 5px 18px rgb(0 0 0/.12);pointer-events:none;will-change:transform}
.pet-companion__enemy-sprite>span{font-size:24px;line-height:1.1}
.pet-companion__enemy-sprite>b{font-size:8px;font-weight:650;white-space:nowrap}
.pet-companion__enemy-sprite>i{width:100%;height:3px;border-radius:9px;background:var(--border);overflow:hidden}
.pet-companion__enemy-sprite>i>span{display:block;height:100%;background:#d77d6e;transition:width .2s}
.pet-companion__enemy{margin-top:14px;padding:10px;border:1px solid rgb(205 111 92/.3);border-radius:11px;background:rgb(205 111 92/.06)}
.pet-companion__enemy>div:first-child{display:flex;justify-content:space-between;gap:8px;margin-bottom:7px;font-size:10px}
.pet-companion__enemy b{color:var(--muted);font-weight:600}
.pet-companion__enemy .pet-companion__track i{background:#d77d6e}
.pet-companion__gear-row{display:flex;align-items:center;gap:6px}
.pet-companion__gear-row>span{width:55px;flex:none;color:var(--muted);font-size:10px}
.pet-companion__gear-row button{display:grid;place-items:center;width:30px;height:28px;border:1px solid var(--border);border-radius:8px;background:transparent;font-size:14px;cursor:pointer}
.pet-companion__gear-row button.active{border-color:#d9954e;background:rgb(217 149 78/.12)}
.pet-companion__gear-row button:disabled{opacity:.3;cursor:not-allowed}
.pet-companion__tint.is-orange{background:#e8a04f}.pet-companion__tint.is-cream{background:#e8d5a9}.pet-companion__tint.is-mint{background:#83b9a1}.pet-companion__tint.is-violet{background:#a99acb}

.pet-companion__footer{display:flex;justify-content:space-between;align-items:center;gap:8px;margin-top:14px;padding-top:12px;border-top:1px solid var(--border)}
.pet-bandit-pal.is-spinning .pet-art{animation:bandit-pal-chaos .19s steps(2,end) infinite;transform-origin:50% 70%;filter:drop-shadow(0 0 7px rgb(255 190 90/.55))}
.pet-bandit-pal.pal-1.is-spinning .pet-art{animation-duration:.16s;animation-direction:reverse}
@keyframes bandit-pal-chaos{0%{transform:scale(1,.82) skewX(-12deg)}35%{transform:scale(.82,1.18) skewX(15deg)}70%{transform:scale(1.18,.78) skewX(-18deg)}100%{transform:scale(.9,1.12) skewX(12deg)}}
.pet-companion__footer button{border:0;background:transparent;color:var(--muted);font-size:10px;cursor:pointer}
.pet-companion__footer button:hover{color:var(--foreground)}
.pet-dev{margin-top:12px;padding-top:10px;border-top:1px dashed var(--border);pointer-events:auto}
.pet-dev__toggle{display:flex;align-items:center;gap:7px;width:100%;padding:5px 0;border:0;background:transparent;color:var(--muted);font-size:10px;text-align:left;cursor:pointer}
.pet-dev__toggle span{color:#d9954e}.pet-dev__toggle b{margin-left:auto;font-size:14px}
.pet-dev__body{display:grid;gap:8px;margin-top:8px;padding:9px;border:1px solid rgb(217 149 78/.35);border-radius:9px;background:color-mix(in srgb,var(--foreground) 3%,transparent)}
.pet-dev__status{display:flex;flex-wrap:wrap;gap:5px 10px;color:var(--muted);font-size:9px}
.pet-dev__label{color:var(--muted);font-size:9px;font-weight:700}
.pet-dev__buttons{display:flex;flex-wrap:wrap;gap:5px}
.pet-dev__buttons button{padding:5px 7px;border:1px solid var(--border);border-radius:6px;background:var(--background);color:var(--foreground);font-size:9px;cursor:pointer}
.pet-dev__buttons button:hover{border-color:#d9954e}
.pet-companion__restore{position:fixed;left:18px;bottom:20px;z-index:44;width:42px;height:42px;border:1px solid var(--border);border-radius:14px;background:var(--background);color:var(--foreground);box-shadow:0 6px 24px rgb(0 0 0/.12);font-size:19px;cursor:pointer}
.pet-panel-enter-active,.pet-panel-leave-active{transition:opacity .18s ease,transform .18s ease}
.pet-panel-enter-from,.pet-panel-leave-to{opacity:0;transform:translateY(8px)}
@keyframes pet-spell-flight{to{transform:translate3d(var(--spell-dx),var(--spell-dy),0) scale(.45);opacity:.2}}
@keyframes pet-bubble-in{from{opacity:0;transform:translate(-50%,5px)}to{opacity:1;transform:translate(-50%,0)}}
@media(max-width:640px){.pet-companion__panel{left:12px;bottom:12px;width:min(390px,calc(100vw - 24px));min-width:0}.pet-companion__character{width:88px;height:88px}}
@media(prefers-reduced-motion:reduce){.pet-companion__character,.pet-companion__panel,.pet-companion__track i{transition:none!important}.pet-panel-enter-active,.pet-panel-leave-active{transition:none}}
</style>
