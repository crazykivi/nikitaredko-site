import { describe, it, expect, vi, beforeEach, afterEach } from 'vitest'

describe('useServerStatus', () => {
    let mockFetch: ReturnType<typeof vi.fn>

    beforeEach(() => {
        vi.resetModules()
        vi.useFakeTimers()
        mockFetch = vi.fn()
        vi.stubGlobal('fetch', mockFetch)
    })

    afterEach(() => {
        vi.useRealTimers()
        vi.unstubAllGlobals()
    })

    const mountHelper = async () => {
        const { useServerStatus } = await import('../useServerStatus')
        const { defineComponent, h, nextTick } = await import('vue')
        const { mount } = await import('@vue/test-utils')

        let status!: ReturnType<typeof useServerStatus>
        const Comp = defineComponent({
            setup() {
                status = useServerStatus()
                return () => h('div')
            },
        })

        const wrapper = mount(Comp)
        return { status, wrapper, nextTick }
    }

    it('starts with isServerReachable=true', async () => {
        mockFetch.mockResolvedValue({ ok: true })
        const { status, wrapper } = await mountHelper()

        expect(status.isServerReachable.value).toBe(true)
        wrapper.unmount()
    })

    it('sets isServerReachable=false after 2 consecutive fetch rejections', async () => {
        mockFetch.mockRejectedValue(new Error('Network error'))
        const { status, wrapper } = await mountHelper()

        await vi.advanceTimersByTimeAsync(0)
        expect(status.isServerReachable.value).toBe(true)

        await status.recheck()
        await vi.advanceTimersByTimeAsync(0)

        expect(status.isServerReachable.value).toBe(false)
        wrapper.unmount()
    })

    it('sets isServerReachable=false after 2 consecutive non-ok responses', async () => {
        mockFetch.mockResolvedValue({ ok: false, status: 503 })
        const { status, wrapper } = await mountHelper()

        await vi.advanceTimersByTimeAsync(0)
        expect(status.isServerReachable.value).toBe(true)

        await status.recheck()
        await vi.advanceTimersByTimeAsync(0)

        expect(status.isServerReachable.value).toBe(false)
        wrapper.unmount()
    })

    it('restores isServerReachable=true on successful recheck', async () => {
        mockFetch.mockRejectedValueOnce(new Error('down'))
        mockFetch.mockRejectedValueOnce(new Error('down'))
        const { status, wrapper } = await mountHelper()
        await vi.advanceTimersByTimeAsync(0)
        await status.recheck()
        await vi.advanceTimersByTimeAsync(0)
        expect(status.isServerReachable.value).toBe(false)

        mockFetch.mockResolvedValueOnce({ ok: true })
        status.recheck()
        await vi.advanceTimersByTimeAsync(0)

        expect(status.isServerReachable.value).toBe(true)
        wrapper.unmount()
    })

    it('updates lastCheck after ping', async () => {
        mockFetch.mockResolvedValue({ ok: true })
        const { status, wrapper } = await mountHelper()

        await vi.advanceTimersByTimeAsync(0)

        expect(status.lastCheck.value).toBeInstanceOf(Date)
        wrapper.unmount()
    })

    it('stops interval on unmount (no further fetches)', async () => {
        mockFetch.mockResolvedValue({ ok: true })
        const { wrapper } = await mountHelper()
        await vi.advanceTimersByTimeAsync(0)

        const callCount = mockFetch.mock.calls.length
        wrapper.unmount()

        await vi.advanceTimersByTimeAsync(60_000)
        expect(mockFetch.mock.calls.length).toBe(callCount)
    })

    it('uses VITE_API_URL for health check in native builds', async () => {
        vi.stubEnv('VITE_API_URL', 'https://nikitaredko.ru')
        mockFetch.mockResolvedValue({ ok: true })
        const { wrapper } = await mountHelper()

        await vi.advanceTimersByTimeAsync(0)

        expect(mockFetch).toHaveBeenCalledWith(
            'https://nikitaredko.ru/api/cache/health',
            expect.objectContaining({ method: 'GET' }),
        )
        wrapper.unmount()
    })

    it('does not re-notify when fetch fails while already unreachable', async () => {
        mockFetch.mockRejectedValue(new Error('down'))
        const { status, wrapper } = await mountHelper()
        await vi.advanceTimersByTimeAsync(0)
        await status.recheck()
        await vi.advanceTimersByTimeAsync(0)
        expect(status.isServerReachable.value).toBe(false)

        await status.recheck()
        await vi.advanceTimersByTimeAsync(0)

        expect(status.isServerReachable.value).toBe(false)
        wrapper.unmount()
    })
})