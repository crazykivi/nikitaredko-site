import { describe, it, expect, vi, beforeEach, afterEach } from 'vitest'
import { defineComponent, h } from 'vue'
import { mount } from '@vue/test-utils'
import HomeView from '../HomeView.vue'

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

describe('HomeView', () => {
    beforeEach(() => {
        vi.useFakeTimers()
    })

    afterEach(() => {
        vi.useRealTimers()
    })

    it('renders key elements and link to articles', () => {
        const wrapper = mount(HomeView, {
            global: { stubs: { RouterLink: RouterLinkStub } },
        })
        expect(wrapper.text()).toContain('Привет, я Никита')
        expect(wrapper.text()).toContain('Пишу')
        expect(wrapper.find('a[href="/articles"]').exists()).toBe(true)
        wrapper.unmount()
    })

    it('starts typing phrase effect after delay', async () => {
        const wrapper = mount(HomeView, {
            global: { stubs: { RouterLink: RouterLinkStub } },
        })
        vi.advanceTimersByTime(999)
        await wrapper.vm.$nextTick()
        expect(wrapper.find('.home-text h1').text()).not.toContain('о')

        vi.advanceTimersByTime(1)
        await wrapper.vm.$nextTick()
        expect(wrapper.find('.home-text h1').text()).toContain('о')

        vi.advanceTimersByTime(300)
        await wrapper.vm.$nextTick()
        expect(wrapper.find('.home-text h1').text()).toContain('о к')
        wrapper.unmount()
    })
})
