import { describe, it, expect, vi, beforeEach } from 'vitest'
import { mount } from '@vue/test-utils'
import UpdateToast from '../UpdateToast.vue'

const pwa = vi.hoisted(() => ({ state: null as any }))

vi.mock('../../composables/usePwaUpdate', async () => {
    const { ref } = await import('vue')
    const needRefresh = ref(false)
    const updating = ref(false)
    const offlineReady = ref(false)
    const applyUpdate = vi.fn()
    const dismissUpdate = vi.fn()
    pwa.state = { needRefresh, updating, offlineReady, applyUpdate, dismissUpdate }
    return {
        usePwaUpdate: () => ({
            needRefresh,
            updating,
            offlineReady,
            applyUpdate,
            dismissUpdate,
        }),
    }
})

describe('UpdateToast', () => {
    beforeEach(() => {
        pwa.state.needRefresh.value = false
        pwa.state.updating.value = false
        pwa.state.applyUpdate.mockReset()
        pwa.state.dismissUpdate.mockReset()
    })

    it('does not render when needRefresh is false', () => {
        const wrapper = mount(UpdateToast)
        expect(wrapper.find('[role="alert"]').exists()).toBe(false)
    })

    it('renders toast when needRefresh is true', () => {
        pwa.state.needRefresh.value = true
        const wrapper = mount(UpdateToast)
        expect(wrapper.find('[role="alert"]').exists()).toBe(true)
        expect(wrapper.text()).toContain('Сайт обновлён')
    })

    it('clicking refresh button calls applyUpdate', async () => {
        pwa.state.needRefresh.value = true
        const wrapper = mount(UpdateToast)
        await wrapper.find('button').trigger('click')
        expect(pwa.state.applyUpdate).toHaveBeenCalledTimes(1)
    })

    it('disables button while updating', () => {
        pwa.state.needRefresh.value = true
        pwa.state.updating.value = true
        const wrapper = mount(UpdateToast)
        const btn = wrapper.find('button')
        expect(btn.attributes('disabled')).toBeDefined()
        expect(btn.classes()).toContain('updating')
    })
})
