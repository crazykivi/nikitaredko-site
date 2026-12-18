import { describe, it, expect, vi, beforeEach, afterEach } from 'vitest'
import { mount } from '@vue/test-utils'
import { nextTick } from 'vue'
import ReadingProgressBar from '../ReadingProgressBar.vue'

describe('ReadingProgressBar', () => {
    let rafCallback: FrameRequestCallback | null = null

    function setArticleMetrics(offsetTop: number, offsetHeight: number) {
        const el = document.createElement('div')
        el.className = 'article-content'
        Object.defineProperty(el, 'offsetTop', { value: offsetTop, configurable: true })
        Object.defineProperty(el, 'offsetHeight', { value: offsetHeight, configurable: true })
        document.body.appendChild(el)
        return el
    }

    beforeEach(() => {
        vi.useFakeTimers()
        document.body.innerHTML = ''
        rafCallback = null
        vi.stubGlobal('requestAnimationFrame', (cb: FrameRequestCallback) => {
            rafCallback = cb
            return 1
        })
        Object.defineProperty(window, 'innerHeight', {
            value: 1000,
            writable: true,
            configurable: true,
        })
        Object.defineProperty(window, 'scrollY', {
            value: 0,
            writable: true,
            configurable: true,
        })
    })

    afterEach(() => {
        vi.useRealTimers()
        vi.unstubAllGlobals()
        document.body.innerHTML = ''
    })

    it('is not rendered when there is no article content', async () => {
        const wrapper = mount(ReadingProgressBar)
        vi.advanceTimersByTime(100)
        await nextTick()
        expect(wrapper.find('.fixed.top-16').exists()).toBe(false)
        wrapper.unmount()
    })

    it('was not rendered before content appears, becomes visible after timer', async () => {
        setArticleMetrics(0, 3000)
        const wrapper = mount(ReadingProgressBar)
        expect(wrapper.find('.fixed.top-16').exists()).toBe(false)

        vi.advanceTimersByTime(100)
        await nextTick()
        expect(wrapper.find('.fixed.top-16').exists()).toBe(true)
        wrapper.unmount()
    })

    it('calculates progress from scroll position', async () => {
        setArticleMetrics(0, 3000) // readable = 2000
        const wrapper = mount(ReadingProgressBar)
        vi.advanceTimersByTime(100)
        await nextTick()

        Object.defineProperty(window, 'scrollY', { value: 1000, writable: true, configurable: true })
        window.dispatchEvent(new Event('scroll'))
        rafCallback?.(0)
        await nextTick()

        const bar = wrapper.find('.fixed.top-16 .bg-foreground')
        expect((bar.element as HTMLElement).style.width).toBe('50%')
        wrapper.unmount()
    })

    it('reaches 100% at the bottom and clamps to 0 at the top', async () => {
        setArticleMetrics(0, 3000)
        const wrapper = mount(ReadingProgressBar)
        vi.advanceTimersByTime(100)
        await nextTick()

        Object.defineProperty(window, 'scrollY', { value: 99999, writable: true, configurable: true })
        window.dispatchEvent(new Event('resize'))
        await nextTick()
        expect((wrapper.find('.fixed.top-16 .bg-foreground').element as HTMLElement).style.width).toBe('100%')

        Object.defineProperty(window, 'scrollY', { value: -500, writable: true, configurable: true })
        window.dispatchEvent(new Event('resize'))
        await nextTick()
        expect((wrapper.find('.fixed.top-16 .bg-foreground').element as HTMLElement).style.width).toBe('0%')
        wrapper.unmount()
    })

    it('accounts for article offsetTop', async () => {
        setArticleMetrics(500, 3000) // readable = 2000
        const wrapper = mount(ReadingProgressBar)
        vi.advanceTimersByTime(100)
        await nextTick()

        Object.defineProperty(window, 'scrollY', { value: 1500, writable: true, configurable: true })
        window.dispatchEvent(new Event('resize'))
        await nextTick()

        // (1500 - 500) / 2000 * 100 = 50
        expect((wrapper.find('.fixed.top-16 .bg-foreground').element as HTMLElement).style.width).toBe('50%')
        wrapper.unmount()
    })

    it('hides bar when article fits in viewport', async () => {
        setArticleMetrics(0, 500) // readableHeight <= 0
        const wrapper = mount(ReadingProgressBar)
        vi.advanceTimersByTime(100)
        await nextTick()
        expect(wrapper.find('.fixed.top-16').exists()).toBe(false)
        wrapper.unmount()
    })

    it('throttles scroll handling with requestAnimationFrame', async () => {
        setArticleMetrics(0, 3000)
        const wrapper = mount(ReadingProgressBar)
        vi.advanceTimersByTime(100)
        await nextTick()

        Object.defineProperty(window, 'scrollY', { value: 500, writable: true, configurable: true })
        window.dispatchEvent(new Event('scroll'))
        window.dispatchEvent(new Event('scroll'))
        expect(rafCallback).not.toBeNull()

        rafCallback?.(0)
        await nextTick()
        expect((wrapper.find('.fixed.top-16 .bg-foreground').element as HTMLElement).style.width).toBe('25%')
        wrapper.unmount()
    })

    it('removes listeners on unmount', () => {
        const removeSpy = vi.spyOn(window, 'removeEventListener')
        const wrapper = mount(ReadingProgressBar)
        wrapper.unmount()
        expect(removeSpy).toHaveBeenCalledWith('scroll', expect.any(Function))
        expect(removeSpy).toHaveBeenCalledWith('resize', expect.any(Function))
        removeSpy.mockRestore()
    })
})
