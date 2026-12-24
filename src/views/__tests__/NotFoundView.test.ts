import { describe, it, expect, vi, beforeEach, afterEach } from 'vitest'
import { defineComponent, h } from 'vue'
import { mount } from '@vue/test-utils'
import NotFoundView from '../NotFoundView.vue'

const RouterLinkStub = defineComponent({
    props: { to: { type: [String, Object], required: false } },
    setup(props, { slots }) {
        return () =>
            h(
                'a',
                { href: typeof props.to === 'string' ? props.to : (props.to as any)?.path },
                slots.default?.(),
            )
    },
})

describe('NotFoundView', () => {
    beforeEach(() => {
        vi.useFakeTimers()
    })

    afterEach(() => {
        vi.useRealTimers()
    })

    it('renders 404 page with links and route info', () => {
        const wrapper = mount(NotFoundView, {
            global: {
                stubs: { RouterLink: RouterLinkStub },
                mocks: { $route: { fullPath: '/missing' } },
            },
        })
        expect(wrapper.find('h1').text()).toBe('404')
        expect(wrapper.text()).toContain('Страница не найдена')
        expect(wrapper.find('a[href="/"]').exists()).toBe(true)
        expect(wrapper.find('a[href="/articles"]').exists()).toBe(true)
        expect(wrapper.text()).toContain('/missing')
        wrapper.unmount()
    })

    it('runs glitch animation interval and cleans up on unmount', async () => {
        const wrapper = mount(NotFoundView, {
            global: {
                stubs: { RouterLink: RouterLinkStub },
                mocks: { $route: { fullPath: '/nope' } },
            },
        })

        vi.advanceTimersByTime(4000)
        vi.advanceTimersByTime(40)
        await wrapper.vm.$nextTick()
        expect(wrapper.find('h1').classes()).toContain('text-red-500')

        vi.advanceTimersByTime(600)
        await wrapper.vm.$nextTick()
        expect(wrapper.find('h1').text()).toBe('404')
        expect(wrapper.find('h1').classes()).toContain('text-foreground')
        wrapper.unmount()

        // animate самозакрывается (~t=4360), glitchInterval очищается в onUnmounted.
        expect(vi.getTimerCount()).toBe(0)
    })

    it('clears the inner glitch animation interval when unmounted mid-animation', async () => {
        const wrapper = mount(NotFoundView, {
            global: {
                stubs: { RouterLink: RouterLinkStub },
                mocks: { $route: { fullPath: '/nope' } },
            },
        })

        vi.advanceTimersByTime(4000)
        vi.advanceTimersByTime(40)
        await wrapper.vm.$nextTick()
        expect(wrapper.find('h1').classes()).toContain('text-red-500')

        wrapper.unmount()
        expect(vi.getTimerCount()).toBe(0)
    })
})
