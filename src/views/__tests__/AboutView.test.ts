import { describe, it, expect, vi, beforeEach, afterEach } from 'vitest'
import { defineComponent, h } from 'vue'
import { mount, flushPromises } from '@vue/test-utils'
import { nextTick } from 'vue'
import AboutView from '../AboutView.vue'
import { getAbout } from '../../services/api'
import type { AboutResponse } from '../../services/api'

vi.mock('@unhead/vue', () => ({
    useHead: vi.fn(),
}))

vi.mock('../../services/api', () => ({
    getAbout: vi.fn(),
}))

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

const fixture: AboutResponse = {
    intro: 'Line one\nLine two',
    facts: [{ value: '8+', label: 'лет опыта' }],
    career: [
        {
            period: '2020 — н.в.',
            role: 'Developer',
            company: 'Acme',
            description: 'Work description',
            highlights: ['Did A', 'Did B'],
            current: true,
            type: 'work',
        },
        {
            period: '2018',
            role: 'Учёба в универе',
            company: 'Uni',
            description: '',
            highlights: [],
            current: false,
            type: 'unknown',
        },
    ],
    stack: [
        {
            id: 'backend',
            title: 'Backend',
            description: 'Backend stuff',
            items: [
                { name: 'Go', description: 'Programming language', url: 'https://go.dev' },
                { name: 'Vim', description: 'Editor' },
            ],
        },
    ],
    lastUpdated: '2025-01-01',
}

describe('AboutView', () => {
    let errorSpy: ReturnType<typeof vi.spyOn>

    beforeEach(() => {
        vi.clearAllMocks()
        errorSpy = vi.spyOn(console, 'error').mockImplementation(() => {})
    })

    afterEach(() => {
        errorSpy.mockRestore()
    })

    it('shows loading skeleton while request is pending', async () => {
        let resolve!: (v: AboutResponse) => void
        ;(getAbout as any).mockReturnValue(new Promise((r) => (resolve = r)))
        const wrapper = mount(AboutView, {
            global: { stubs: { RouterLink: RouterLinkStub } },
        })

        expect(wrapper.find('.space-y-8.animate-pulse').exists()).toBe(true)

        resolve(fixture)
        await flushPromises()
        await nextTick()
        expect(wrapper.find('.space-y-8.animate-pulse').exists()).toBe(false)
        wrapper.unmount()
    })

    it('shows error state when request fails', async () => {
        ;(getAbout as any).mockRejectedValue(new Error('fail'))
        const wrapper = mount(AboutView, {
            global: { stubs: { RouterLink: RouterLinkStub } },
        })
        await flushPromises()
        await nextTick()

        expect(wrapper.text()).toContain('Не удалось загрузить данные')
        expect(errorSpy).toHaveBeenCalled()
        wrapper.unmount()
    })

    it('renders about content on success', async () => {
        ;(getAbout as any).mockResolvedValue(fixture)
        const wrapper = mount(AboutView, {
            global: { stubs: { RouterLink: RouterLinkStub } },
        })
        await flushPromises()
        await nextTick()

        const text = wrapper.text()
        expect(text).toContain('Привет, я Никита')
        expect(text).toContain('Line one')
        expect(text).toContain('8+')
        expect(text).toContain('лет опыта')
        expect(text).toContain('Developer')
        expect(text).toContain('Acme')
        expect(text).toContain('Работа')
        expect(text).toContain('Учёба')
        expect(text).toContain('Backend')
        expect(text).toContain('Go')
        expect(wrapper.find('a[href="/"]').exists()).toBe(true)
        wrapper.unmount()
    })

    it('shows stack item description on hover and resets on leave', async () => {
        ;(getAbout as any).mockResolvedValue(fixture)
        const wrapper = mount(AboutView, {
            global: { stubs: { RouterLink: RouterLinkStub } },
        })
        await flushPromises()
        await nextTick()

        const stackBtn = wrapper.findAll('button').find((b) => b.text() === 'Vim')!
        await stackBtn.trigger('mouseenter')
        await nextTick()
        expect(wrapper.text()).toContain('Vim')
        expect(wrapper.text()).toContain('Editor')

        await wrapper.find('.space-y-8').trigger('mouseleave')
        await nextTick()
        expect(wrapper.text()).toContain('наведи на тег')
        wrapper.unmount()
    })

    it('does not render javascript: stack urls as links', async () => {
        ;(getAbout as any).mockResolvedValue({
            ...fixture,
            stack: [
                {
                    id: 'mixed',
                    title: 'Mixed',
                    description: '',
                    items: [
                        { name: 'Evil', description: 'bad', url: 'javascript:alert(1)' },
                        { name: 'Good', description: 'ok', url: 'https://ok.example' },
                    ],
                },
            ],
        })
        const wrapper = mount(AboutView, {
            global: { stubs: { RouterLink: RouterLinkStub } },
        })
        await flushPromises()
        await nextTick()

        expect(wrapper.find('a[href^="javascript:"]').exists()).toBe(false)
        expect(wrapper.find('a[href="https://ok.example"]').exists()).toBe(true)
        const evil = wrapper.findAll('button').find((b) => b.text() === 'Evil')
        expect(evil).toBeTruthy()
        wrapper.unmount()
    })

    it('renders community and other career types and matches backend type guessing', async () => {
        ;(getAbout as any).mockResolvedValue({
            ...fixture,
            career: [
                {
                    period: '2024',
                    role: 'Speaker',
                    company: 'Meetup',
                    description: '',
                    highlights: [],
                    current: false,
                    type: 'community',
                },
                {
                    period: '2023',
                    role: 'Something',
                    company: 'Else',
                    description: '',
                    highlights: [],
                    current: false,
                    type: 'other',
                },
                {
                    period: '2022',
                    role: 'Open Source Contributor',
                    company: 'GitHub',
                    description: '',
                    highlights: [],
                    current: false,
                    type: '',
                },
            ],
        })
        const wrapper = mount(AboutView, {
            global: { stubs: { RouterLink: RouterLinkStub } },
        })
        await flushPromises()
        await nextTick()

        const text = wrapper.text()
        expect(text).toContain('Сообщество')
        expect(text).toContain('Другое')
        expect(text).toContain('Open Source')
        expect(text).not.toContain('Работа')
        wrapper.unmount()
    })
})
