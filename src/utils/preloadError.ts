export function installPreloadErrorHandler(
    target: Window = window,
    reload: () => void = () => window.location.reload(),
): () => void {
    const handler = (event: Event) => {
        event.preventDefault()
        reload()
    }
    target.addEventListener('vite:preloadError', handler)
    return () => target.removeEventListener('vite:preloadError', handler)
}
