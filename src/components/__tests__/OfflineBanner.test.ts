import { describe, it, expect, vi, beforeEach, afterEach } from 'vitest'
import { mount } from '@vue/test-utils'
import { nextTick } from 'vue'
import OfflineBanner from '../OfflineBanner.vue'

const serverMock = vi.hoisted(() => ({ state: null as any }))

vi.mock('../../composables/useServerStatus', async () => {
    const { ref } = await import('vue')
    const isServerReachable = ref(true)
    const lastCheck = ref(null)
    const recheck = vi.fn()
    serverMock.state = { isServerReachable, lastCheck, recheck }
    return {
        useServerStatus: () => ({ isServerReachable, lastCheck, recheck }),
    }
})

describe('OfflineBanner', () => {
    beforeEach(() => {
        vi.useFakeTimers()
        serverMock.state.isServerReachable.value = true
        serverMock.state.recheck.mockReset()
        // ensure network state is online before each test (listeners are global)
        window.dispatchEvent(new Event('online'))
    })

    afterEach(() => {
        vi.useRealTimers()
    })

    it('renders nothing while online and server reachable', async () => {
        const wrapper = mount(OfflineBanner)
        await nextTick()
        expect(wrapper.find('.fixed.top-16').exists()).toBe(false)
        expect(wrapper.find('[role="alert"]').exists()).toBe(false)
        wrapper.unmount()
    })

    it('shows offline banner and toast on offline event, hides on online', async () => {
        const wrapper = mount(OfflineBanner)

        window.dispatchEvent(new Event('offline'))
        await nextTick()
        expect(wrapper.text()).toContain('Вы офлайн — данные загружены из кэша')
        expect(wrapper.find('[role="alert"]').text()).toContain('Нет соединения')

        window.dispatchEvent(new Event('online'))
        await nextTick()
        expect(wrapper.find('.fixed.top-16').exists()).toBe(false)
        expect(wrapper.find('[role="alert"]').text()).toContain('Соединение восстановлено')
        wrapper.unmount()
    })

    it('toast disappears after 4000ms', async () => {
        const wrapper = mount(OfflineBanner)
        window.dispatchEvent(new Event('offline'))
        await nextTick()
        expect(wrapper.find('[role="alert"]').exists()).toBe(true)

        vi.advanceTimersByTime(3999)
        await nextTick()
        expect(wrapper.find('[role="alert"]').exists()).toBe(true)
        vi.advanceTimersByTime(1)
        await nextTick()
        expect(wrapper.find('[role="alert"]').exists()).toBe(false)
        wrapper.unmount()
    })

    it('shows server-down banner with recheck button', async () => {
        const wrapper = mount(OfflineBanner)
        serverMock.state.isServerReachable.value = false
        await nextTick()

        expect(wrapper.text()).toContain('Сервер недоступен — показываем кэш')
        expect(wrapper.find('[role="alert"]').text()).toContain('Сервер не отвечает')

        const btn = wrapper.find('button')
        expect(btn.text()).toBe('Проверить снова')
        await btn.trigger('click')
        expect(serverMock.state.recheck).toHaveBeenCalled()
        wrapper.unmount()
    })

    it('shows online toast when server becomes reachable again', async () => {
        const wrapper = mount(OfflineBanner)
        serverMock.state.isServerReachable.value = false
        await nextTick()
        expect(wrapper.text()).toContain('Сервер недоступен')

        serverMock.state.isServerReachable.value = true
        await nextTick()
        expect(wrapper.find('.fixed.top-16').exists()).toBe(false)
        expect(wrapper.find('[role="alert"]').text()).toContain('Соединение восстановлено')
        wrapper.unmount()
    })

    it('resets toast timer on new transition', async () => {
        const wrapper = mount(OfflineBanner)
        window.dispatchEvent(new Event('offline'))
        await nextTick()
        vi.advanceTimersByTime(3000)

        window.dispatchEvent(new Event('online'))
        await nextTick()
        vi.advanceTimersByTime(3000)
        await nextTick()
        expect(wrapper.find('[role="alert"]').exists()).toBe(true)
        vi.advanceTimersByTime(1000)
        await nextTick()
        expect(wrapper.find('[role="alert"]').exists()).toBe(false)
        wrapper.unmount()
    })
})
