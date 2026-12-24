<script setup lang="ts">
import { ref, computed, watch, nextTick, onMounted, onBeforeUnmount } from 'vue'
import type { LightboxImage } from '../composables/useImageLightbox'

const props = defineProps<{
  open: boolean
  images: LightboxImage[]
  index: number
}>()

const emit = defineEmits<{
  (e: 'close'): void
  (e: 'prev'): void
  (e: 'next'): void
}>()

const status = ref<'loading' | 'loaded' | 'error'>('loading')
const imgEl = ref<HTMLImageElement | null>(null)
const overlayRef = ref<HTMLElement | null>(null)
let previouslyFocused: HTMLElement | null = null

const current = computed(() => props.images[props.index] ?? null)
const hasMultiple = computed(() => props.images.length > 1)

const FOCUSABLE_SELECTOR =
  'button:not([disabled]), [href], input:not([disabled]), select:not([disabled]), textarea:not([disabled]), [tabindex]:not([tabindex="-1"])'

function getFocusable(): HTMLElement[] {
  const overlay = overlayRef.value
  if (!overlay) return []
  return Array.from(overlay.querySelectorAll<HTMLElement>(FOCUSABLE_SELECTOR))
}

function onTabKeydown(e: KeyboardEvent): void {
  if (!props.open || e.key !== 'Tab') return
  const items = getFocusable()
  if (!items.length) {
    e.preventDefault()
    return
  }
  const first = items[0]
  const last = items[items.length - 1]
  const active = document.activeElement
  const inside = overlayRef.value?.contains(active) ?? false

  if (e.shiftKey) {
    if (!inside || active === first) {
      e.preventDefault()
      last.focus()
    }
  } else if (!inside || active === last) {
    e.preventDefault()
    first.focus()
  }
}

watch(
  () => props.open,
  async (open, wasOpen) => {
    if (open) {
      previouslyFocused = document.activeElement instanceof HTMLElement ? document.activeElement : null
      await nextTick()
      getFocusable()[0]?.focus()
    } else if (wasOpen) {
      previouslyFocused?.focus?.()
      previouslyFocused = null
    }
  },
  { immediate: true },
)

onMounted(() => {
  document.addEventListener('keydown', onTabKeydown)
})

onBeforeUnmount(() => {
  document.removeEventListener('keydown', onTabKeydown)
  if (previouslyFocused) {
    previouslyFocused.focus?.()
    previouslyFocused = null
  }
})

// При переключении картинки сбрасываем состояние загрузки.
// Если картинка уже в кэше — помечаем её как загруженную, иначе ждём событие load.
watch(
  () => props.index,
  async () => {
    status.value = 'loading'
    await nextTick()
    if (imgEl.value?.complete && imgEl.value.naturalWidth > 0) {
      status.value = 'loaded'
    }
  },
)

watch(
  () => props.open,
  async (v) => {
    if (!v) return
    status.value = 'loading'
    await nextTick()
    if (imgEl.value?.complete && imgEl.value.naturalWidth > 0) {
      status.value = 'loaded'
    }
  },
)

function onImgLoad(): void {
  status.value = 'loaded'
}

function onImgError(): void {
  status.value = 'error'
}

// Свайпы на мобильных устройствах
let touchStartX = 0
let touchStartY = 0

function onTouchStart(e: TouchEvent): void {
  touchStartX = e.touches[0].clientX
  touchStartY = e.touches[0].clientY
}

function onTouchEnd(e: TouchEvent): void {
  if (!hasMultiple.value) return
  const dx = e.changedTouches[0].clientX - touchStartX
  const dy = e.changedTouches[0].clientY - touchStartY
  // Игнорируем вертикальные свайпы и короткие движения
  if (Math.abs(dx) < 50 || Math.abs(dx) < Math.abs(dy)) return
  if (dx > 0) emit('prev')
  else emit('next')
}
</script>

<template>
  <Teleport to="body">
    <Transition name="lightbox">
      <div
        v-if="open && current"
        ref="overlayRef"
        class="lightbox-overlay"
        role="dialog"
        aria-modal="true"
        :aria-label="current.alt || 'Просмотр изображения'"
        @click.self="emit('close')"
        @touchstart="onTouchStart"
        @touchend="onTouchEnd"
      >
        <!-- Верхняя панель: счётчик и кнопка закрытия -->
        <div class="lightbox-topbar">
          <span class="lightbox-counter">
            {{ index + 1 }} / {{ images.length }}
          </span>
          <button
            type="button"
            class="lightbox-close"
            title="Закрыть (Esc)"
            aria-label="Закрыть"
            @click="emit('close')"
          >
            <svg class="w-5 h-5" fill="none" stroke="currentColor" viewBox="0 0 24 24">
              <path
                stroke-linecap="round"
                stroke-linejoin="round"
                stroke-width="2"
                d="M6 18L18 6M6 6l12 12"
              />
            </svg>
          </button>
        </div>

        <!-- Стрелка влево -->
        <button
          v-if="hasMultiple"
          type="button"
          class="lightbox-nav lightbox-prev"
          title="Предыдущее (←)"
          aria-label="Предыдущее изображение"
          @click.stop="emit('prev')"
        >
          <svg class="w-6 h-6" fill="none" stroke="currentColor" viewBox="0 0 24 24">
            <path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M15 19l-7-7 7-7" />
          </svg>
        </button>

        <!-- Картинка -->
        <div class="lightbox-stage" @click.stop>
          <img
            ref="imgEl"
            :src="current.src"
            :alt="current.alt"
            class="lightbox-img"
            :class="{ 'is-loaded': status === 'loaded' }"
            @load="onImgLoad"
            @error="onImgError"
          />
          <div v-if="status === 'loading'" class="lightbox-spinner" role="status" aria-label="Загрузка">
            <span class="lightbox-spinner-ring"></span>
          </div>
          <div v-else-if="status === 'error'" class="lightbox-error">
            Не удалось загрузить изображение
          </div>
        </div>

        <!-- Стрелка вправо -->
        <button
          v-if="hasMultiple"
          type="button"
          class="lightbox-nav lightbox-next"
          title="Следующее (→)"
          aria-label="Следующее изображение"
          @click.stop="emit('next')"
        >
          <svg class="w-6 h-6" fill="none" stroke="currentColor" viewBox="0 0 24 24">
            <path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M9 5l7 7-7 7" />
          </svg>
        </button>

        <!-- Описание (alt) -->
        <div v-if="current.alt" class="lightbox-caption">
          {{ current.alt }}
        </div>
      </div>
    </Transition>
  </Teleport>
</template>

<style>
.lightbox-overlay {
  position: fixed;
  inset: 0;
  z-index: 10000;
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  background: rgb(0 0 0 / 0.92);
  backdrop-filter: blur(4px);
  -webkit-backdrop-filter: blur(4px);
  padding: 1rem;
}

.lightbox-topbar {
  position: absolute;
  top: 0;
  left: 0;
  right: 0;
  display: flex;
  align-items: center;
  justify-content: space-between;
  padding: 1rem 1.25rem;
  z-index: 2;
}

.lightbox-counter {
  font-family: 'JetBrains Mono', monospace;
  font-size: 0.8rem;
  color: rgb(255 255 255 / 0.7);
  background: rgb(255 255 255 / 0.08);
  padding: 0.3rem 0.7rem;
  border-radius: 9999px;
  user-select: none;
}

.lightbox-close,
.lightbox-nav {
  display: flex;
  align-items: center;
  justify-content: center;
  color: rgb(255 255 255 / 0.75);
  background: rgb(255 255 255 / 0.08);
  border: 1px solid rgb(255 255 255 / 0.12);
  border-radius: 9999px;
  cursor: pointer;
  transition: all 0.2s ease;
}

.lightbox-close {
  width: 2.5rem;
  height: 2.5rem;
}

.lightbox-close:hover,
.lightbox-nav:hover {
  color: #fff;
  background: rgb(255 255 255 / 0.18);
}

.lightbox-nav {
  position: absolute;
  top: 50%;
  transform: translateY(-50%);
  width: 3rem;
  height: 3rem;
  z-index: 2;
}

.lightbox-prev {
  left: 1rem;
}

.lightbox-next {
  right: 1rem;
}

.lightbox-stage {
  position: relative;
  display: flex;
  align-items: center;
  justify-content: center;
  max-width: 100%;
  max-height: calc(100vh - 8rem);
  min-width: 200px;
  min-height: 200px;
}

.lightbox-img {
  max-width: 100%;
  max-height: calc(100vh - 8rem);
  width: auto;
  height: auto;
  object-fit: contain;
  border-radius: 0.5rem;
  opacity: 0;
  transition: opacity 0.25s ease;
  user-select: none;
  -webkit-user-drag: none;
}

.lightbox-img.is-loaded {
  opacity: 1;
}

.lightbox-spinner {
  position: absolute;
  inset: 0;
  display: flex;
  align-items: center;
  justify-content: center;
}

.lightbox-spinner-ring {
  width: 2.5rem;
  height: 2.5rem;
  border: 3px solid rgb(255 255 255 / 0.2);
  border-top-color: rgb(255 255 255 / 0.85);
  border-radius: 9999px;
  animation: lightbox-spin 0.8s linear infinite;
}

@keyframes lightbox-spin {
  to {
    transform: rotate(360deg);
  }
}

.lightbox-error {
  position: absolute;
  inset: 0;
  display: flex;
  align-items: center;
  justify-content: center;
  color: rgb(255 255 255 / 0.6);
  font-size: 0.9rem;
}

.lightbox-caption {
  margin-top: 1rem;
  max-width: 42rem;
  text-align: center;
  color: rgb(255 255 255 / 0.85);
  font-size: 0.95rem;
  line-height: 1.5;
  z-index: 2;
}

/* Анимация появления/скрытия оверлея */
.lightbox-enter-active,
.lightbox-leave-active {
  transition: opacity 0.25s ease;
}

.lightbox-enter-from,
.lightbox-leave-to {
  opacity: 0;
}

@media (max-width: 640px) {
  .lightbox-nav {
    width: 2.5rem;
    height: 2.5rem;
  }

  .lightbox-prev {
    left: 0.5rem;
  }

  .lightbox-next {
    right: 0.5rem;
  }

  .lightbox-stage,
  .lightbox-img {
    max-height: calc(100vh - 10rem);
  }
}
</style>