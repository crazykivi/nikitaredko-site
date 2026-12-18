// Выставляет класс темы до первой отрисовки, чтобы статический HTML
// и SPA стартовали в одной теме. Логика повторяет src/composables/useTheme.ts.
(function () {
  try {
    var root = document.documentElement
    var stored = localStorage.getItem('theme')
    var mode = stored === 'light' || stored === 'dark' || stored === 'charcoal' ? stored : 'auto'
    var dark =
      mode === 'dark' ||
      mode === 'charcoal' ||
      (mode === 'auto' &&
        window.matchMedia &&
        window.matchMedia('(prefers-color-scheme: dark)').matches)

    root.classList.toggle('dark', Boolean(dark))
    root.classList.toggle('charcoal', mode === 'charcoal')
  } catch (e) {
    // localStorage/matchMedia недоступны — остаётся светлая тема по умолчанию
  }
})()
