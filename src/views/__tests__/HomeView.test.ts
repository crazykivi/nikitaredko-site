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

    it('types the full phrase, pauses, then deletes it', async () => {
        const wrapper = mount(HomeView, {
            global: { stubs: { RouterLink: RouterLinkStub } },
        })
        const heading = () => wrapper.find('.home-text h1').text()
        const full = 'о коде и багах'

        // t=1000: появляется первый символ.
        vi.advanceTimersByTime(1000)
        await wrapper.vm.$nextTick()
        expect(heading()).toContain('о')

        // t=2300: фраза набрана целиком (14 символов по 100ms).
        vi.advanceTimersByTime(1300)
        await wrapper.vm.$nextTick()
        expect(heading()).toContain(full)

        // Пауза 2000ms: фраза остаётся полной вплоть до t=4300.
        vi.advanceTimersByTime(1999)
        await wrapper.vm.$nextTick()
        expect(heading()).toContain(full)

        // t=4300: начинается стирание (по 50ms), фраза уже не полная.
        vi.advanceTimersByTime(1)
        await wrapper.vm.$nextTick()
        expect(heading()).not.toContain(full)

        wrapper.unmount()
    })
})
