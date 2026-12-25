import { ref, computed, watch, onMounted, onUnmounted, type Ref } from 'vue'

export interface LightboxImage {
  src: string
  alt: string
  title: string
}

/**
 * Outline добавляет к картинкам подсказку размера в title вида "=321x163".
 * Используем её, чтобы зарезервировать место под картинку (заглушка по размеру)
 * и избежать сдвига контента при загрузке.
 */
const SIZE_HINT_RE = /^=(\d+)x(\d+)$/

export function useImageLightbox(containerRef: Ref<HTMLElement | null>) {
  const isOpen = ref(false)
  const currentIndex = ref(0)
  const images = ref<LightboxImage[]>([])

  let observer: MutationObserver | null = null
  let previouslyFocused: HTMLElement | null = null

  // --- Улучшение картинок в статье: ленивая загрузка + заглушка по размеру ---
  function enhanceImages(container: HTMLElement): void {
    container.querySelectorAll('img').forEach((img) => {
      if (img.dataset.lightboxEnhanced) return
      img.dataset.lightboxEnhanced = '1'

      img.loading = 'lazy'
      img.decoding = 'async'

      const hint = img.getAttribute('title')?.match(SIZE_HINT_RE)
      if (hint) {
        img.setAttribute('width', hint[1])
        img.setAttribute('height', hint[2])
      }

      img.classList.add('article-img')
      if (img.complete) {
        img.classList.add('img-loaded')
      } else {
        img.addEventListener('load', () => img.classList.add('img-loaded'), { once: true })
        img.addEventListener('error', () => img.classList.add('img-loaded'), { once: true })
      }
    })
  }

  // --- Состояние лайтбокса ---
  function collectImages(): LightboxImage[] {
    const container = containerRef.value
    if (!container) return []
    return Array.from(container.querySelectorAll('img')).map((img) => ({
      src: img.src,
      alt: img.alt || '',
      title: img.getAttribute('title') || '',
    }))
  }

  function open(index: number): void {
    images.value = collectImages()
    if (!images.value.length) return
    currentIndex.value = Math.min(Math.max(index, 0), images.value.length - 1)
    previouslyFocused = document.activeElement as HTMLElement | null
    isOpen.value = true
    document.body.style.overflow = 'hidden'
  }

  function close(): void {
    if (!isOpen.value) return
    isOpen.value = false
    document.body.style.overflow = ''
    previouslyFocused?.focus?.()
    previouslyFocused = null
  }

  function prev(): void {
    if (!images.value.length) return
    currentIndex.value = (currentIndex.value - 1 + images.value.length) % images.value.length
  }

  function next(): void {
    if (!images.value.length) return
    currentIndex.value = (currentIndex.value + 1) % images.value.length
  }

  const currentImage = computed(() => images.value[currentIndex.value] ?? null)

  // --- Клик по картинке в статье (делегирование, работает и для уже отрендеренного контента) ---
  function handleClick(e: MouseEvent): void {
    if (isOpen.value) return
    const target = e.target as Element | null
    if (!target) return
    const img = target.closest('img')
    const container = containerRef.value
    if (!img || !container || !container.contains(img)) return

    const imgs = Array.from(container.querySelectorAll('img'))
    const index = imgs.indexOf(img)
    if (index >= 0) open(index)
  }

  // --- Клавиатура: Esc — закрыть, стрелки — переключение ---
  function handleKeydown(e: KeyboardEvent): void {
    if (!isOpen.value) return
    if (e.key === 'Escape') {
      e.preventDefault()
      close()
    } else if (e.key === 'ArrowLeft') {
      e.preventDefault()
      prev()
    } else if (e.key === 'ArrowRight') {
      e.preventDefault()
      next()
    }
  }

  // Следим за контейнером: контент статьи рендерится асинхронно и меняется при
  // переходом между статьями, поэтому enhanceImages должен повторяться.
  watch(
    containerRef,
    (el) => {
      observer?.disconnect()
      observer = null
      if (!el) return
      enhanceImages(el)
      observer = new MutationObserver(() => enhanceImages(el))
      observer.observe(el, { childList: true, subtree: true })
    },
    { immediate: true },
  )

  onMounted(() => {
    document.addEventListener('click', handleClick)
    document.addEventListener('keydown', handleKeydown)
  })

  onUnmounted(() => {
    document.removeEventListener('click', handleClick)
    document.removeEventListener('keydown', handleKeydown)
    observer?.disconnect()
    if (isOpen.value) {
      document.body.style.overflow = ''
      isOpen.value = false
    }
    previouslyFocused = null
  })

  return {
    isOpen,
    currentIndex,
    images,
    currentImage,
    open,
    close,
    prev,
    next,
  }
}
