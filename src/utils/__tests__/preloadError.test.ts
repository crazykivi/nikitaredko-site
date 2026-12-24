import { describe, it, expect, vi } from 'vitest'
import { installPreloadErrorHandler } from '../preloadError'

describe('installPreloadErrorHandler', () => {
    it('reloads the page on vite:preloadError', () => {
        const target = new EventTarget()
        const reload = vi.fn()
        const uninstall = installPreloadErrorHandler(target as unknown as Window, reload)

        const event = new Event('vite:preloadError', { cancelable: true })
        target.dispatchEvent(event)

        expect(event.defaultPrevented).toBe(true)
        expect(reload).toHaveBeenCalledTimes(1)

        uninstall()
        target.dispatchEvent(new Event('vite:preloadError', { cancelable: true }))
        expect(reload).toHaveBeenCalledTimes(1)
    })
})
