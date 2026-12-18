import { describe, it, expect, vi, beforeEach, afterEach } from 'vitest'
import { mount, flushPromises } from '@vue/test-utils'
import App from '../App.vue'

const hoisted = vi.hoisted(() => ({
    primeMcSounds: vi.fn(),
    isReady: vi.fn(),
}))

vi.mock('vue-router', () => ({
    useRouter: () => ({ isReady: hoisted.isReady }),
    useRoute: () => ({ params: {}, query: {} }),
}))

vi.mock('../utils/mcSounds', () => ({
    primeMcSounds: hoisted.primeMcSounds,
    playMcSound: vi.fn(),
}))

vi.mock('../composables/useTheme', async () => {
    const { ref } = await import('vue')
    return { useTheme: () => ({ mode: ref('auto') }) }
})

vi.mock('../composables/useCaveSounds', () => ({ useCaveSounds: vi.fn() }))
vi.mock('../composables/useUiClickSound', () => ({ useUiClickSound: vi.fn() }))
vi.mock('../composables/useLadderSound', () => ({ useLadderSound: vi.fn() }))

vi.mock('../components/AppHeader.vue', async () => {
    const { defineComponent, h } = await import('vue')
    return {
        default: defineComponent({
            name: 'AppHeader',
            render: () => h('header', { 'data-stub': 'AppHeader' }),
        }),
    }
})

vi.mock('../components/AppFooter.vue', async () => {
    const { defineComponent, h } = await import('vue')
    return {
        default: defineComponent({
            name: 'AppFooter',
            render: () => h('footer', { 'data-stub': 'AppFooter' }),
        }),
    }
})

vi.mock('../components/SearchFab.vue', async () => {
    const { defineComponent, h } = await import('vue')
    return {
        default: defineComponent({
            name: 'SearchFab',
            render: () => h('div', { 'data-stub': 'SearchFab' }),
        }),
    }
})

vi.mock('../components/LoadingBar.vue', async () => {
    const { defineComponent, h } = await import('vue')
    return {
        default: defineComponent({
            name: 'LoadingBar',
            render: () => h('div', { 'data-stub': 'LoadingBar' }),
        }),
    }
})

vi.mock('../components/ScrollToTop.vue', async () => {
    const { defineComponent, h } = await import('vue')
    return {
        default: defineComponent({
            name: 'ScrollToTop',
            render: () => h('div', { 'data-stub': 'ScrollToTop' }),
        }),
    }
})

vi.mock('../components/SoundToggle.vue', async () => {
    const { defineComponent, h } = await import('vue')
    return {
        default: defineComponent({
            name: 'SoundToggle',
            render: () => h('div', { 'data-stub': 'SoundToggle' }),
        }),
    }
})

vi.mock('../components/CommandPalette.vue', async () => {
    const { defineComponent, h } = await import('vue')
    return {
        default: defineComponent({
            name: 'CommandPalette',
            render: () => h('div', { 'data-stub': 'CommandPalette' }),
        }),
    }
})

vi.mock('../components/OfflineBanner.vue', async () => {
    const { defineComponent, h } = await import('vue')
    return {
        default: defineComponent({
            name: 'OfflineBanner',
            render: () => h('div', { 'data-stub': 'OfflineBanner' }),
        }),
    }
})

vi.mock('../components/UpdateToast.vue', async () => {
    const { defineComponent, h } = await import('vue')
    return {
        default: defineComponent({
            name: 'UpdateToast',
            render: () => h('div', { 'data-stub': 'UpdateToast' }),
        }),
    }
})

vi.mock('../components/BlockBreakOverlay.vue', async () => {
    const { defineComponent, h } = await import('vue')
    return {
        default: defineComponent({
            name: 'BlockBreakOverlay',
            render: () => h('div', { 'data-stub': 'BlockBreakOverlay' }),
        }),
    }
})

vi.mock('../components/MinecraftDepthBackground.vue', async () => {
    const { defineComponent, h } = await import('vue')
    return {
        default: defineComponent({
            name: 'MinecraftDepthBackground',
            render: () => h('div', { 'data-stub': 'MinecraftDepthBackground' }),
        }),
    }
})

describe('App', () => {
    beforeEach(() => {
        vi.clearAllMocks()
        hoisted.isReady.mockResolvedValue(undefined)
    })

    afterEach(() => {
        document.body.innerHTML = ''
    })

    const mountApp = () =>
        mount(App, {
            global: {
                stubs: {
                    RouterView: true,
                    Transition: false,
                },
            },
        })

    it('mounts layout with all key child components', async () => {
        const wrapper = mountApp()
        await flushPromises()

        expect(wrapper.find('.min-h-screen').exists()).toBe(true)
        expect(wrapper.find('main').exists()).toBe(true)
        expect(wrapper.find('main').classes()).toContain('pt-16')
        expect(wrapper.find('[data-stub="MinecraftDepthBackground"]').exists()).toBe(true)
        expect(wrapper.find('[data-stub="LoadingBar"]').exists()).toBe(true)
        expect(wrapper.find('[data-stub="AppHeader"]').exists()).toBe(true)
        expect(wrapper.find('[data-stub="OfflineBanner"]').exists()).toBe(true)
        expect(wrapper.find('[data-stub="AppFooter"]').exists()).toBe(true)
        expect(wrapper.find('[data-stub="SoundToggle"]').exists()).toBe(true)
        expect(wrapper.find('[data-stub="ScrollToTop"]').exists()).toBe(true)
        expect(wrapper.find('[data-stub="SearchFab"]').exists()).toBe(true)
        expect(wrapper.find('[data-stub="UpdateToast"]').exists()).toBe(true)
        expect(wrapper.find('[data-stub="BlockBreakOverlay"]').exists()).toBe(true)
        expect(wrapper.find('[data-stub="CommandPalette"]').exists()).toBe(true)

        expect(hoisted.isReady).toHaveBeenCalled()
        wrapper.unmount()
    })

    it('primes mc sounds on first pointerdown', async () => {
        const wrapper = mountApp()
        await flushPromises()

        window.dispatchEvent(new Event('pointerdown'))
        expect(hoisted.primeMcSounds).toHaveBeenCalledTimes(1)

        // listener is registered with { once: true }
        window.dispatchEvent(new Event('pointerdown'))
        expect(hoisted.primeMcSounds).toHaveBeenCalledTimes(1)

        wrapper.unmount()
    })
})
