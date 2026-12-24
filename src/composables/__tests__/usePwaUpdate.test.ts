// @vitest-environment node
import { describe, it, expect, vi, beforeEach, afterEach } from 'vitest'

const mocks = vi.hoisted(() => ({
    registerSW: vi.fn(),
}))

vi.mock('virtual:pwa-register', () => ({
    registerSW: mocks.registerSW,
}))

// Run lifecycle hook synchronously so module logic can be tested without a DOM
vi.mock('vue', async (importOriginal) => {
    const actual = await importOriginal<typeof import('vue')>()
    return {
        ...actual,
        onMounted: (cb: () => void) => cb(),
    }
})

const flush = () => new Promise<void>((resolve) => setTimeout(resolve, 0))

async function loadPwa() {
    const mod = await import('../usePwaUpdate')
    const state = mod.usePwaUpdate()
    await flush()
    return { state, mod }
}

describe('usePwaUpdate', () => {
    let reload: ReturnType<typeof vi.fn>

    beforeEach(() => {
        vi.resetModules()
        vi.clearAllMocks()
        mocks.registerSW.mockReset()
        reload = vi.fn()
        vi.stubEnv('DEV', false as any)
        vi.stubEnv('VITE_CAPACITOR_BUILD', '' as any)
        vi.stubGlobal('navigator', { serviceWorker: {} })
        vi.stubGlobal('window', { location: { reload } })
    })

    afterEach(() => {
        vi.unstubAllEnvs()
        vi.unstubAllGlobals()
        vi.restoreAllMocks()
    })

    it('does not register in DEV mode', async () => {
        vi.stubEnv('DEV', true as any)
        await loadPwa()
        expect(mocks.registerSW).not.toHaveBeenCalled()
    })

    it('does not register in capacitor build', async () => {
        vi.stubEnv('DEV', false as any)
        vi.stubEnv('VITE_CAPACITOR_BUILD', 'true' as any)
        await loadPwa()
        expect(mocks.registerSW).not.toHaveBeenCalled()
    })

    it('does not register when serviceWorker is unavailable', async () => {
        vi.stubGlobal('navigator', {})
        await loadPwa()
        expect(mocks.registerSW).not.toHaveBeenCalled()
    })

    it('registers with immediate: true in production', async () => {
        await loadPwa()
        expect(mocks.registerSW).toHaveBeenCalledTimes(1)
        expect(mocks.registerSW).toHaveBeenCalledWith(
            expect.objectContaining({
                immediate: true,
                onNeedReload: expect.any(Function),
                onOfflineReady: expect.any(Function),
                onRegisterError: expect.any(Function),
            }),
        )
    })

    it('sets needRefresh when onNeedReload fires', async () => {
        const { state } = await loadPwa()
        const opts = mocks.registerSW.mock.calls[0][0]
        expect(state.needRefresh.value).toBe(false)
        opts.onNeedReload()
        expect(state.needRefresh.value).toBe(true)
    })

    it('sets offlineReady when onOfflineReady fires', async () => {
        const infoSpy = vi.spyOn(console, 'info').mockImplementation(() => {})
        const { state } = await loadPwa()
        const opts = mocks.registerSW.mock.calls[0][0]
        opts.onOfflineReady()
        expect(state.offlineReady.value).toBe(true)
        expect(infoSpy).toHaveBeenCalled()
    })

    it('logs on register error', async () => {
        const errorSpy = vi.spyOn(console, 'error').mockImplementation(() => {})
        await loadPwa()
        const opts = mocks.registerSW.mock.calls[0][0]
        const err = new Error('sw fail')
        opts.onRegisterError(err)
        expect(errorSpy).toHaveBeenCalledWith('[PWA] Ошибка регистрации service worker:', err)
    })

    it('does not register again on second mount (initialized)', async () => {
        await loadPwa()
        expect(mocks.registerSW).toHaveBeenCalledTimes(1)

        await loadPwa()
        expect(mocks.registerSW).toHaveBeenCalledTimes(1)
    })

    it('applyUpdate reloads once and second call is a noop', async () => {
        const { state } = await loadPwa()
        state.applyUpdate()
        expect(reload).toHaveBeenCalledTimes(1)
        expect(state.updating.value).toBe(true)

        state.applyUpdate()
        expect(reload).toHaveBeenCalledTimes(1)
    })

    it('dismissUpdate resets needRefresh and reloads instead of staying on a broken bundle', async () => {
        const { state } = await loadPwa()
        const opts = mocks.registerSW.mock.calls[0][0]
        opts.onNeedReload()
        expect(state.needRefresh.value).toBe(true)

        state.dismissUpdate()
        expect(state.needRefresh.value).toBe(false)
        expect(reload).toHaveBeenCalledTimes(1)
    })

    it('dismissUpdate resets needRefresh', async () => {
        const { state } = await loadPwa()
        const opts = mocks.registerSW.mock.calls[0][0]
        opts.onNeedReload()
        expect(state.needRefresh.value).toBe(true)

        state.dismissUpdate()
        expect(state.needRefresh.value).toBe(false)
    })
})
