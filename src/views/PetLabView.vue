<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref } from 'vue'
import PetSprite, { type PetFace, type PetMode } from '../components/PetSprite.vue'
import { usePetBody } from '../composables/usePetBody'

const modes: { id: PetMode; label: string; face: PetFace }[] = [
  { id: 'idle', label: 'Ожидание', face: 'neutral' },
  { id: 'walk', label: 'Ходьба', face: 'happy' },
  { id: 'zoomies', label: 'Зумис', face: 'surprised' },
  { id: 'sit', label: 'Сидение', face: 'happy' },
  { id: 'sleep', label: 'Сон', face: 'sleep' },
  { id: 'play', label: 'Игра', face: 'happy' },
  { id: 'scruff', label: 'В руках', face: 'surprised' },
  { id: 'thrown', label: 'Полёт', face: 'surprised' },
  { id: 'dizzy', label: 'Головокружение', face: 'dizzy' },
  { id: 'landing', label: 'Приземление', face: 'surprised' }
]
const mode = ref<PetMode>('idle')
const face = computed(() => modes.find(item => item.id === mode.value)?.face ?? 'neutral')
const speed = ref(1)
const body = usePetBody()
const stage = ref<HTMLElement | null>(null)
const stageSize = 104
const transform = computed(() => `translate3d(${body.position.x}px,${body.position.y}px,0) rotate(${body.rotation.value}deg) scale(${1 + body.squash.value * .16},${1 - body.squash.value * .2})`)
const velocityLabel = computed(() => `${Math.round(body.velocity.x)}, ${Math.round(body.velocity.y)} px/s`)
let raf = 0, previous = 0
function limits() {
  const rect = stage.value?.getBoundingClientRect()
  return { left: 8, right: Math.max(8, (rect?.width ?? window.innerWidth) - stageSize - 8), top: 8, floor: Math.max(8, (rect?.height ?? window.innerHeight) - stageSize - 8) }
}
function frame(now: number) {
  const dt = previous ? Math.min((now - previous) / 1000, .032) : 0
  previous = now
  if (body.active.value) body.step(dt, limits(), now)
  else if (mode.value === 'landing' && body.squash.value === 0) mode.value = 'idle'
  raf = requestAnimationFrame(frame)
}
function selectMode(value: PetMode) { body.stop(); mode.value = value }
function throwPet(vx: number, vy: number) {
  const b = limits()
  body.setPosition(Math.min(b.right - 20, Math.max(b.left + 20, body.position.x)), Math.min(b.floor - 20, Math.max(b.top + 20, body.position.y)))
  body.setCallbacks({
    impact: strength => { mode.value = strength > 420 ? 'dizzy' : 'thrown' },
    land: () => { mode.value = 'landing' }
  })
  mode.value = 'thrown'
  body.launch(vx, vy)
}
function reset() { body.stop(); const b = limits(); body.setPosition(Math.max(b.left, b.right / 2), b.floor) }
onMounted(() => { reset(); raf = requestAnimationFrame(frame) })
onBeforeUnmount(() => { cancelAnimationFrame(raf); body.stop() })
</script>

<template>
  <main class="pet-lab">
    <header class="pet-lab__header">
      <div><p class="pet-lab__eyebrow">INTERACTIVE PLAYGROUND</p><h1>Pet Lab</h1><p>Лаборатория анимаций и мультяшной физики Кодика</p></div>
      <router-link to="/" class="pet-lab__back">← На сайт</router-link>
    </header>
    <section class="pet-lab__stage-wrap">
      <div ref="stage" class="pet-lab__stage">
        <div class="pet-lab__floor"></div>
        <button class="pet-lab__actor" :style="{ transform }" aria-label="Тестовый котик">
          <PetSprite :mode="mode" :face="face" :speed="speed" />
        </button>
        <div class="pet-lab__readout"><span>{{ mode }}</span><span>{{ velocityLabel }}</span></div>
      </div>
    </section>
    <section class="pet-lab__controls">
      <div class="pet-lab__section-head"><div><h2>Анимации</h2><p>Запускай состояния вручную и сравнивай циклы</p></div><label>Скорость <b>{{ speed.toFixed(1) }}×</b><input v-model.number="speed" type="range" min=".5" max="2.5" step=".1"></label></div>
      <div class="pet-lab__modes">
        <button v-for="item in modes" :key="item.id" :class="{ active: mode === item.id }" @click="selectMode(item.id)">{{ item.label }}</button>
      </div>
      <div class="pet-lab__section-head pet-lab__physics-head"><div><h2>Физика</h2><p>Проверь броски, отскоки от стен и приземление</p></div><button class="pet-lab__reset" @click="reset">Сбросить</button></div>
      <div class="pet-lab__throws">
        <button @click="throwPet(650,-520)">Бросить ↗</button><button @click="throwPet(-720,-300)">Бросить ↖</button><button @click="throwPet(120, -950)">Подбросить ↑</button><button @click="throwPet(1050,-160)">Сильно →</button>
      </div>
      <p class="pet-lab__hint">Можно также перетаскивать кота в тестовой области и отпускать. В основном компаньоне работает тот же физический модуль.</p>
    </section>
  </main>
</template>

<style scoped>
.pet-lab{width:min(1040px,calc(100% - 40px));margin:0 auto;padding:42px 0 80px;color:var(--foreground)}
.pet-lab__header{display:flex;justify-content:space-between;align-items:flex-end;gap:20px;margin-bottom:26px}
.pet-lab__eyebrow{margin:0 0 8px;color:var(--muted);font-size:10px;font-weight:750;letter-spacing:.16em}
.pet-lab h1{margin:0;font-size:clamp(30px,5vw,46px);font-weight:750;letter-spacing:-.045em}
.pet-lab__header p:last-child{margin:8px 0 0;color:var(--muted);font-size:14px}
.pet-lab__back,.pet-lab__reset{padding:9px 13px;border:1px solid var(--border);border-radius:10px;color:var(--foreground);font-size:12px;text-decoration:none}
.pet-lab__stage-wrap{overflow:hidden;border:1px solid var(--border);border-radius:22px;background:radial-gradient(ellipse at 50% 20%,color-mix(in srgb,#eab46c 13%,var(--background)),var(--background) 70%)}
.pet-lab__stage{position:relative;height:360px;overflow:hidden}
.pet-lab__floor{position:absolute;right:0;bottom:24px;left:0;height:1px;background:var(--border)}
.pet-lab__actor{position:absolute;top:0;left:0;width:104px;height:104px;padding:0;border:0;background:transparent;pointer-events:none}
.pet-lab__readout{position:absolute;right:16px;bottom:12px;display:flex;gap:14px;color:var(--muted);font:11px ui-monospace,monospace}
.pet-lab__controls{margin-top:24px;padding:22px;border:1px solid var(--border);border-radius:20px;background:var(--background)}
.pet-lab__section-head{display:flex;justify-content:space-between;align-items:center;gap:18px}
.pet-lab h2{margin:0;font-size:16px;font-weight:700}
.pet-lab__section-head p{margin:5px 0 0;color:var(--muted);font-size:12px}
.pet-lab__section-head label{display:grid;grid-template-columns:auto auto;gap:5px 10px;align-items:center;color:var(--muted);font-size:11px}
.pet-lab__section-head label b{color:var(--foreground);text-align:right}
.pet-lab__section-head input{grid-column:1/-1;width:170px;accent-color:#d9954e}
.pet-lab__modes,.pet-lab__throws{display:flex;flex-wrap:wrap;gap:8px;margin-top:16px}
.pet-lab__modes button,.pet-lab__throws button{padding:9px 12px;border:1px solid var(--border);border-radius:10px;background:transparent;color:var(--foreground);font-size:12px;cursor:pointer}
.pet-lab__modes button.active{border-color:#d9954e;background:rgb(217 149 78/.12);color:#c17c36}
.pet-lab__physics-head{margin-top:28px;padding-top:22px;border-top:1px solid var(--border)}
.pet-lab__throws button{background:color-mix(in srgb,var(--foreground) 4%,transparent)}
.pet-lab__hint{margin:14px 0 0;color:var(--muted);font-size:11px;line-height:1.6}
@media(max-width:620px){.pet-lab{width:calc(100% - 24px);padding-top:26px}.pet-lab__header{align-items:flex-start}.pet-lab__stage{height:290px}.pet-lab__controls{padding:16px}.pet-lab__section-head{align-items:flex-start;flex-direction:column}.pet-lab__section-head input{width:100%}}
</style>
