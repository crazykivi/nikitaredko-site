<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import PetSprite from './PetSprite.vue'
import { feedPet, petPet, petStats, tickPet, togglePet } from '../composables/usePet'

const size = 104
const pet = ref<HTMLButtonElement | null>(null)
const panelOpen = ref(false)
const message = ref('')
const mode = ref<'idle' | 'walk' | 'sleep' | 'happy'>('idle')
const facingRight = ref(true)
const position = ref({ x: 24, y: 0 })
const reducedMotion = typeof window !== 'undefined' && window.matchMedia('(prefers-reduced-motion: reduce)').matches
const faceMood = computed(() => petStats.mood < 25 ? 'Немного грустно' : petStats.mood > 75 ? 'В отличном настроении' : 'Всё спокойно')
let raf = 0
let lastFrame = 0
let modeUntil = 0
let tickTimer: ReturnType<typeof setInterval> | undefined
let messageTimer: ReturnType<typeof setTimeout> | undefined
let lastTick = Date.now()
let visibilityHandler: (() => void) | undefined
let drag: { pointerId: number; x: number; y: number; originX: number; originY: number; moved: boolean } | null = null

const clamp = (value: number, min: number, max: number) => Math.min(max, Math.max(min, value))
const ground = () => Math.max(76, window.innerHeight - size - 10)
const bounds = () => Math.max(8, window.innerWidth - size - 8)
const transform = computed(() => `translate3d(${position.value.x}px, ${position.value.y}px, 0)`)

function say(text: string) {
  message.value = text
  clearTimeout(messageTimer)
  messageTimer = setTimeout(() => { message.value = '' }, 2800)
}
function chooseMode(now: number) {
  const roll = Math.random()
  if (petStats.energy < 18) { mode.value = 'sleep'; modeUntil = now + 9000; return }
  if (roll < .28) {
    mode.value = 'walk'
    facingRight.value = Math.random() > .5
    modeUntil = now + 3200 + Math.random() * 2600
  } else if (roll < .43) {
    mode.value = 'sleep'
    modeUntil = now + 4500 + Math.random() * 2500
  } else {
    mode.value = 'idle'
    modeUntil = now + 3000 + Math.random() * 5000
  }
}
function frame(now: number) {
  const dt = lastFrame ? Math.min((now - lastFrame) / 1000, .04) : 0
  lastFrame = now
  if (!document.hidden && !drag && !reducedMotion) {
    if (now > modeUntil) chooseMode(now)
    if (mode.value === 'walk') {
      const direction = facingRight.value ? 1 : -1
      const next = position.value.x + direction * 34 * dt
      if (next < 8 || next > bounds()) facingRight.value = !facingRight.value
      position.value.x = clamp(next, 8, bounds())
    }
    position.value.y += (ground() - position.value.y) * Math.min(1, dt * 5)
  }
  raf = requestAnimationFrame(frame)
}
function resize() { position.value = { x: clamp(position.value.x, 8, bounds()), y: ground() } }
function onPointerDown(event: PointerEvent) {
  if (!pet.value || event.button !== 0) return
  drag = { pointerId: event.pointerId, x: event.clientX, y: event.clientY, originX: position.value.x, originY: position.value.y, moved: false }
  pet.value.setPointerCapture(event.pointerId)
}
function onPointerMove(event: PointerEvent) {
  if (!drag || drag.pointerId !== event.pointerId) return
  const dx = event.clientX - drag.x
  const dy = event.clientY - drag.y
  if (Math.abs(dx) + Math.abs(dy) > 5) drag.moved = true
  if (drag.moved) position.value = { x: clamp(drag.originX + dx, 8, bounds()), y: clamp(drag.originY + dy, 76, ground()) }
}
function onPointerUp(event: PointerEvent) {
  if (!drag || drag.pointerId !== event.pointerId) return
  const moved = drag.moved
  drag = null
  if (pet.value?.hasPointerCapture(event.pointerId)) pet.value.releasePointerCapture(event.pointerId)
  if (moved) { mode.value = 'happy'; say('Ха! Поймал меня 😸'); modeUntil = performance.now() + 1800 }
  else panelOpen.value = !panelOpen.value
}
function onPointerCancel() { drag = null }
function interact(action: 'feed' | 'pet') {
  const result = action === 'feed' ? feedPet() : petPet()
  say(result.message)
  if (result.ok) { mode.value = 'happy'; modeUntil = performance.now() + 2200 }
}
function onHide() { panelOpen.value = false; togglePet() }
function onKeydown(event: KeyboardEvent) {
  if (event.key === 'Enter' || event.key === ' ') { event.preventDefault(); panelOpen.value = !panelOpen.value }
}
function bar(value: number) { return { width: `${Math.round(value)}%` } }

function startCompanion() {
  position.value = { x: clamp(window.innerWidth / 2 - size / 2, 8, bounds()), y: ground() }
  modeUntil = performance.now() + 1600
  if (!reducedMotion && !raf) raf = requestAnimationFrame(frame)
  if (!tickTimer) tickTimer = setInterval(() => { const now = Date.now(); tickPet(now - lastTick); lastTick = now }, 60_000)
  lastTick = Date.now()
  say('Привет! Я Кодик. Кликни, чтобы пообщаться 🐾')
}
function stopCompanion() {
  cancelAnimationFrame(raf)
  raf = 0
  clearInterval(tickTimer)
  tickTimer = undefined
  panelOpen.value = false
}
watch(() => petStats.enabled, (enabled) => {
  if (enabled) startCompanion()
  else stopCompanion()
})
onMounted(() => {
  window.addEventListener('resize', resize)
  visibilityHandler = () => { lastFrame = 0; lastTick = Date.now() }
  document.addEventListener('visibilitychange', visibilityHandler)
  if (petStats.enabled) startCompanion()
})
onBeforeUnmount(() => {
  stopCompanion()
  clearTimeout(messageTimer)
  window.removeEventListener('resize', resize)
  if (visibilityHandler) document.removeEventListener('visibilitychange', visibilityHandler)
})
</script>

<template>
  <Teleport to="body">
    <div v-if="petStats.enabled" class="pet-companion" :class="{ 'pet-companion--dragging': !!drag }">
      <button ref="pet" type="button" class="pet-companion__character" :style="{ transform }" aria-label="Кодик, кот-компаньон. Нажмите, чтобы открыть меню, или перетащите." :aria-expanded="panelOpen" @pointerdown="onPointerDown" @pointermove="onPointerMove" @pointerup="onPointerUp" @pointercancel="onPointerCancel" @keydown="onKeydown">
        <span v-if="message" class="pet-companion__bubble">{{ message }}</span>
        <PetSprite :mode="mode" :facing-right="facingRight" />
      </button>

      <Transition name="pet-panel">
        <section v-if="panelOpen" class="pet-companion__panel" aria-label="Панель питомца">
          <header class="pet-companion__panel-head">
            <div class="pet-companion__avatar"><PetSprite mode="idle" /></div>
            <div class="pet-companion__identity"><strong>{{ petStats.name }}</strong><span>Твой маленький компаньон</span></div>
            <span class="pet-companion__level">LVL {{ petStats.level }}</span>
            <button type="button" class="pet-companion__close" aria-label="Закрыть панель" @click="panelOpen = false">×</button>
          </header>
          <p class="pet-companion__mood"><span class="pet-companion__status-dot"></span>{{ faceMood }}</p>
          <div class="pet-companion__stats">
            <div class="pet-companion__stat"><div><span>Настроение</span><b>{{ Math.round(petStats.mood) }}%</b></div><div class="pet-companion__track"><i :style="bar(petStats.mood)" class="is-mood" /></div></div>
            <div class="pet-companion__stat"><div><span>Сытость</span><b>{{ Math.round(petStats.hunger) }}%</b></div><div class="pet-companion__track"><i :style="bar(petStats.hunger)" class="is-hunger" /></div></div>
            <div class="pet-companion__stat"><div><span>Энергия</span><b>{{ Math.round(petStats.energy) }}%</b></div><div class="pet-companion__track"><i :style="bar(petStats.energy)" class="is-energy" /></div></div>
          </div>
          <div class="pet-companion__actions">
            <button type="button" @click="interact('pet')"><span>♡</span> Погладить</button>
            <button type="button" @click="interact('feed')"><span>✦</span> Покормить</button>
          </div>
          <footer class="pet-companion__footer"><span>{{ petStats.xp % 60 }}/60 XP до следующего уровня</span><button type="button" @click="onHide">Спрятать котика</button></footer>
        </section>
      </Transition>
    </div>
    <button v-else type="button" class="pet-companion__restore" aria-label="Позвать котика" title="Позвать Кодика" @click="togglePet"><span>🐾</span></button>
  </Teleport>
</template>

<style>
.pet-companion{position:fixed;inset:0;z-index:44;pointer-events:none;overflow:clip}
.pet-companion__character{position:absolute;top:0;left:0;width:104px;height:104px;padding:0;border:0;background:transparent;cursor:grab;pointer-events:auto;touch-action:none;user-select:none;will-change:transform;transition:filter .2s}
.pet-companion__character:active{cursor:grabbing}
.pet-companion__character:focus-visible,.pet-companion__restore:focus-visible,.pet-companion__panel button:focus-visible{outline:2px solid #d9954e;outline-offset:4px}
.pet-companion__bubble{position:absolute;left:50%;bottom:calc(100% - 5px);width:max-content;max-width:230px;padding:9px 13px;border:1px solid var(--border);border-radius:14px;background:var(--background);color:var(--foreground);font:500 12px/1.45 Inter,system-ui,sans-serif;box-shadow:0 8px 28px rgb(0 0 0/.12);transform:translateX(-50%);animation:pet-bubble-in .2s ease-out}
.pet-companion__panel{position:absolute;left:20px;bottom:24px;width:min(330px,calc(100vw - 40px));padding:17px;border:1px solid var(--border);border-radius:20px;background:color-mix(in srgb,var(--background) 94%,transparent);color:var(--foreground);box-shadow:0 18px 55px rgb(0 0 0/.18);backdrop-filter:blur(20px);pointer-events:auto;font-family:Inter,system-ui,sans-serif}
.pet-companion__panel-head{display:flex;align-items:center;gap:11px}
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
.pet-companion__footer{display:flex;justify-content:space-between;align-items:center;gap:8px;margin-top:14px;padding-top:12px;border-top:1px solid var(--border)}
.pet-companion__footer button{border:0;background:transparent;color:var(--muted);font-size:10px;cursor:pointer}
.pet-companion__footer button:hover{color:var(--foreground)}
.pet-companion__restore{position:fixed;left:18px;bottom:20px;z-index:44;width:42px;height:42px;border:1px solid var(--border);border-radius:14px;background:var(--background);color:var(--foreground);box-shadow:0 6px 24px rgb(0 0 0/.12);font-size:19px;cursor:pointer}
.pet-panel-enter-active,.pet-panel-leave-active{transition:opacity .18s ease,transform .18s ease}
.pet-panel-enter-from,.pet-panel-leave-to{opacity:0;transform:translateY(8px)}
@keyframes pet-bubble-in{from{opacity:0;transform:translate(-50%,5px)}to{opacity:1;transform:translate(-50%,0)}}
@media(max-width:640px){.pet-companion__panel{left:12px;bottom:12px;width:min(310px,calc(100vw - 24px))}.pet-companion__character{width:88px;height:88px}}
@media(prefers-reduced-motion:reduce){.pet-companion__character,.pet-companion__panel,.pet-companion__track i{transition:none!important}.pet-panel-enter-active,.pet-panel-leave-active{transition:none}}
</style>