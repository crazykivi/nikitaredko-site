import { describe, it, expect, vi, beforeEach } from 'vitest'
import { mount } from '@vue/test-utils'
import { nextTick } from 'vue'
import SoundToggle from '../SoundToggle.vue'

const state = vi.hoisted(() => ({ sound: null as any, theme: null as any }))

vi.mock('../../composables/useSoundSettings', async () => {
    const { ref } = await import('vue')
    const isSoundMuted = ref(false)
    const toggleMute = vi.fn()
    state.sound = { isSoundMuted, toggleMute }
    return {
        useSoundSettings: () => ({ isSoundMuted, toggleMute }),
        isSoundMuted,
    }
})

vi.mock('../../composables/useTheme', async () => {
    const { ref } = await import('vue')
    const mode = ref('charcoal')
    state.theme = { mode }
    return {
        useTheme: () => ({ mode }),
    }
})

describe('SoundToggle', () => {
    beforeEach(() => {
        state.sound.isSoundMuted.value = false
        state.sound.toggleMute.mockReset()
        state.theme.mode.value = 'charcoal'
    })

    it('renders sound button in charcoal mode', () => {
        const wrapper = mount(SoundToggle)
        const btn = wrapper.find('button')
        expect(btn.exists()).toBe(true)
        expect(btn.attributes('aria-label')).toBe('Выключить звуки')
        expect(btn.attributes('type')).toBe('button')
    })

    it('does not render outside charcoal mode', () => {
        state.theme.mode.value = 'light'
        const wrapper = mount(SoundToggle)
        expect(wrapper.find('button').exists()).toBe(false)
    })

    it('click calls toggleMute', async () => {
        const wrapper = mount(SoundToggle)
        await wrapper.find('button').trigger('click')
        expect(state.sound.toggleMute).toHaveBeenCalledTimes(1)
    })

    it('updates aria-label and icon when muted', async () => {
        state.sound.isSoundMuted.value = true
        const wrapper = mount(SoundToggle)
        const btn = wrapper.find('button')
        expect(btn.attributes('aria-label')).toBe('Включить звуки')
        expect(btn.attributes('title')).toBe('Включить звуки')
        // muted icon has two paths
        expect(btn.findAll('path').length).toBe(2)
    })

    it('unmuted icon has one path', () => {
        const wrapper = mount(SoundToggle)
        expect(wrapper.find('button').findAll('path').length).toBe(1)
    })

    it('reacts to mode changes', async () => {
        state.theme.mode.value = 'dark'
        const wrapper = mount(SoundToggle)
        expect(wrapper.find('button').exists()).toBe(false)

        state.theme.mode.value = 'charcoal'
        await nextTick()
        expect(wrapper.find('button').exists()).toBe(true)
    })
})
