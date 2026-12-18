import { describe, it, expect, vi, beforeEach, afterEach } from 'vitest'
import { mount } from '@vue/test-utils'
import { nextTick, type Ref } from 'vue'
import { createRouter, createMemoryHistory } from 'vue-router'
import AppHeader from '../AppHeader.vue'
import { playMcSound, stopMcSound } from '../../utils/mcSounds'

const themeMock = vi.hoisted(() => ({ state: null as any }))

vi.mock('../../composables/useTheme', async () => {
    const { ref } = await import('vue')
    const mode = ref('auto')
    const label = ref('Автоматическая тема')
    const cycleTheme = vi.fn()
    const initTheme = vi.fn()
    const destroyTheme = vi.fn()
    const state = { mode, label, cycleTheme, initTheme, destroyTheme }
    themeMock.state = state
    return {
        useTheme: () => ({
            mode,
            label,
            cycleTheme,
            initTheme,
            destroyTheme,
            effectiveDark: ref(false),
            enterCharcoal: vi.fn(),
            exitCharcoal: vi.fn(),
        }),
    }
})

vi.mock('../../utils/mcSounds', () => ({
    playMcSound: vi.fn(),
    stopMcSound: vi.fn(),
}))

function makeRouter() {
    const stub = { template: '<div />' }
    return createRouter({
        history: createMemoryHistory(),
        routes: [
            { path: '/', component: stub },
            { path: '/articles', component: stub },
            { path: '/about', component: stub },
        ],
    })
}

describe('AppHeader', () => {
    beforeEach(() => {
        vi.clearAllMocks()
        themeMock.state.mode.value = 'auto'
        themeMock.state.label.value = 'Автоматическая тема'
        document.documentElement.className = ''
    })

    afterEach(() => {
        vi.useRealTimers()
    })

    it('renders navigation links', async () => {
        const router = makeRouter()
        await router.push('/')
        await router.isReady()
        const wrapper = mount(AppHeader, { global: { plugins: [router] } })

        const links = wrapper.findAll('a')
        const hrefs = links.map((l) => l.attributes('href'))
        expect(hrefs).toContain('/')
        expect(hrefs).toContain('/articles')
        expect(hrefs).toContain('/about')
        expect(wrapper.text()).toContain('Nikita Redko')
        expect(wrapper.text()).toContain('Статьи')
        expect(wrapper.text()).toContain('О себе')
        wrapper.unmount()
    })

    it('highlights active route', async () => {
        const router = makeRouter()
        await router.push('/')
        await router.isReady()
        const wrapper = mount(AppHeader, { global: { plugins: [router] } })

        expect(wrapper.find('a[href="/"]').classes()).toContain('router-link-active')

        await router.push('/about')
        await nextTick()
        expect(wrapper.find('a[href="/about"]').classes()).toContain('router-link-active')
        expect(wrapper.find('a[href="/"]').classes()).not.toContain('router-link-active')
        wrapper.unmount()
    })

    it('calls initTheme on mount and destroyTheme on unmount', () => {
        const router = makeRouter()
        const wrapper = mount(AppHeader, { global: { plugins: [router] } })
        expect(themeMock.state.initTheme).toHaveBeenCalled()
        wrapper.unmount()
        expect(themeMock.state.destroyTheme).toHaveBeenCalled()
    })

    it('cycles theme on pointerup in non-charcoal mode', async () => {
        themeMock.state.mode.value = 'light'
        const router = makeRouter()
        const wrapper = mount(AppHeader, { global: { plugins: [router] } })

        const btn = wrapper.find('button[aria-label="Автоматическая тема"]')
        await btn.trigger('pointerup')
        expect(themeMock.state.cycleTheme).toHaveBeenCalledTimes(1)
        wrapper.unmount()
    })

    it('cycles theme on toggle-app-theme window event', async () => {
        const router = makeRouter()
        const wrapper = mount(AppHeader, { global: { plugins: [router] } })

        window.dispatchEvent(new CustomEvent('toggle-app-theme'))
        await nextTick()
        expect(themeMock.state.cycleTheme).toHaveBeenCalledTimes(1)
        wrapper.unmount()
    })

    it('charcoal pointerdown plays hiss and pointerup explodes', async () => {
        vi.useFakeTimers()
        themeMock.state.mode.value = 'charcoal'
        const router = makeRouter()
        const wrapper = mount(AppHeader, { global: { plugins: [router] } })

        const btn = wrapper.find('button[aria-label="Автоматическая тема"]')
        await btn.trigger('pointerdown')
        expect(playMcSound).toHaveBeenCalledWith('hiss', { volume: 0.5, loop: true })

        await btn.trigger('pointerup')
        expect(stopMcSound).toHaveBeenCalledWith('hiss')
        expect(playMcSound).toHaveBeenCalledWith('explode', { volume: 0.7 })
        expect(document.documentElement.classList.contains('bb-shake')).toBe(true)

        vi.advanceTimersByTime(350)
        expect(themeMock.state.cycleTheme).toHaveBeenCalled()
        vi.advanceTimersByTime(100)
        expect(document.documentElement.classList.contains('bb-shake')).toBe(false)
        wrapper.unmount()
    })

    it('charcoal pointercancel stops hiss when fusing', async () => {
        themeMock.state.mode.value = 'charcoal'
        const router = makeRouter()
        const wrapper = mount(AppHeader, { global: { plugins: [router] } })

        const btn = wrapper.find('button[aria-label="Автоматическая тема"]')
        await btn.trigger('pointerdown')
        await btn.trigger('pointercancel')
        expect(stopMcSound).toHaveBeenCalledWith('hiss')
        wrapper.unmount()
    })

    it('search button dispatches "/" keydown', async () => {
        const router = makeRouter()
        const wrapper = mount(AppHeader, { global: { plugins: [router] } })
        const spy = vi.spyOn(window, 'dispatchEvent')

        const searchBtn = wrapper.find('button[aria-label="Поиск"]')
        await searchBtn.trigger('click')

        expect(spy).toHaveBeenCalled()
        const event = spy.mock.calls[0][0] as KeyboardEvent
        expect(event.key).toBe('/')
        spy.mockRestore()
        wrapper.unmount()
    })
})
