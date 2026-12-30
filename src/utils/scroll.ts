const FLASH_CLASS = 'heading-flash'
const FLASH_DURATION_MS = 1600

// Временно подсвечивает заголовок, чтобы было понятно, куда перешёл пользователь.
const flashHeading = (el: HTMLElement) => {
  el.classList.remove(FLASH_CLASS)
  void el.offsetWidth // перезапуск анимации, если класс уже применён
  el.classList.add(FLASH_CLASS)

  const cleanup = () => {
    el.classList.remove(FLASH_CLASS)
    el.removeEventListener('animationend', cleanup)
    window.clearTimeout(timer)
  }
  const timer = window.setTimeout(cleanup, FLASH_DURATION_MS)
  el.addEventListener('animationend', cleanup)
}

export const scrollToHeading = (id: string, offset = 100) => {
  const el = document.getElementById(id)
  if (!el) return
  const top = el.getBoundingClientRect().top + window.scrollY - offset
  window.scrollTo({ top, behavior: 'smooth' })
  flashHeading(el)
}
