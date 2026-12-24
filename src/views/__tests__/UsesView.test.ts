import { describe, it, expect, vi, beforeEach, afterEach } from 'vitest'
import { defineComponent, h, nextTick } from 'vue'
import { mount, flushPromises } from '@vue/test-utils'
import UsesView from '../UsesView.vue'
import { getUses } from '../../services/api'
import type { UsesResponse } from '../../services/api'

vi.mock('@unhead/vue', () => ({
    useHead: vi.fn(),
}))

vi.mock('../../services/api', () => ({
    getUses: vi.fn(),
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

const fixture: UsesResponse = {
    categories: [
        {
            id: 'hardware',
            title: 'Hardware',
            description: 'My setup',
            items: [
                { name: 'MacBook', description: 'Laptop', url: 'https://apple.com' },
                { name: 'Chair', description: 'Comfy chair' },
            ],
        },
    ],
    lastUpdated: '2025-02-01',
}

describe('UsesView', () => {
    let errorSpy: ReturnType<typeof vi.spyOn>

    beforeEach(() => {
        vi.clearAllMocks()
        errorSpy = vi.spyOn(console, 'error').mockImplementation(() => {})
    })

    afterEach(() => {
        errorSpy.mockRestore()
    })

    it('shows loading skeleton while pending', async () => {
        let resolve!: (v: UsesResponse) => void
        ;(getUses as any).mockReturnValue(new Promise((r) => (resolve = r)))
        const wrapper = mount(UsesView, {
            global: { stubs: { RouterLink: RouterLinkStub } },
        })
        expect(wrapper.find('.animate-pulse').exists()).toBe(true)

        resolve(fixture)
        await flushPromises()
        await nextTick()
        expect(wrapper.find('.animate-pulse').exists()).toBe(false)
        wrapper.unmount()
    })

    it('shows error state on failure', async () => {
        ;(getUses as any).mockRejectedValue(new Error('fail'))
        const wrapper = mount(UsesView, {
            global: { stubs: { RouterLink: RouterLinkStub } },
        })
        await flushPromises()
        await nextTick()
        expect(wrapper.text()).toContain('Не удалось загрузить данные')
        expect(errorSpy).toHaveBeenCalled()
        wrapper.unmount()
    })

    it('shows empty state when no categories', async () => {
        ;(getUses as any).mockResolvedValue({ categories: [], lastUpdated: '' })
        const wrapper = mount(UsesView, {
            global: { stubs: { RouterLink: RouterLinkStub } },
        })
        await flushPromises()
        await nextTick()
        expect(wrapper.text()).toContain('Страница пока пустая')
        wrapper.unmount()
    })

    it('renders categories and items on success', async () => {
        ;(getUses as any).mockResolvedValue(fixture)
        const wrapper = mount(UsesView, {
            global: { stubs: { RouterLink: RouterLinkStub } },
        })
        await flushPromises()
        await nextTick()

        const text = wrapper.text()
        expect(text).toContain('Что я использую')
        expect(text).toContain('Hardware')
        expect(text).toContain('My setup')
        expect(text).toContain('MacBook')
        expect(text).toContain('Chair')
        expect(wrapper.find('a[href="https://apple.com"]').exists()).toBe(true)
        expect(wrapper.find('a[href="/"]').exists()).toBe(true)
        wrapper.unmount()
    })

    it('does not render javascript: urls as links', async () => {
        ;(getUses as any).mockResolvedValue({
            categories: [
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
            lastUpdated: '',
        })
        const wrapper = mount(UsesView, {
            global: { stubs: { RouterLink: RouterLinkStub } },
        })
        await flushPromises()
        await nextTick()

        expect(wrapper.find('a[href^="javascript:"]').exists()).toBe(false)
        expect(wrapper.find('a[href="https://ok.example"]').exists()).toBe(true)
        wrapper.unmount()
    })
})
