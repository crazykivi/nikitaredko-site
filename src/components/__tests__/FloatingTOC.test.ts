import { describe, it, expect, vi, beforeEach, afterEach } from 'vitest'
import { mount } from '@vue/test-utils'
import { nextTick } from 'vue'
import FloatingTOC from '../FloatingTOC.vue'
import { scrollToHeading } from '../../utils/scroll'

vi.mock('../../utils/scroll', () => ({
    scrollToHeading: vi.fn(),
}))

const items = [
    { id: 'intro', text: 'Intro', level: 2 },
    { id: 'setup', text: 'Setup', level: 2 },
    { id: 'details', text: 'Details', level: 3 },
]

describe('FloatingTOC', () => {
    beforeEach(() => {
        vi.clearAllMocks()
        vi.stubGlobal('IntersectionObserver', vi.fn())
    })

    afterEach(() => {
        vi.useRealTimers()
        vi.unstubAllGlobals()
    })

    it('renders prev/current/next around active heading', () => {
        const wrapper = mount(FloatingTOC, {
            props: { items, activeId: 'setup' },
        })
        const buttons = wrapper.findAll('button')
        const texts = buttons.map((b) => b.text())
        expect(texts).toContain('Intro')
        expect(texts).toContain('Setup')
        expect(texts).toContain('Details')
    })

    it('does not render heading buttons when toc is empty', () => {
        const wrapper = mount(FloatingTOC, {
            props: { items: [], activeId: '' },
        })
        // Only header toggle button and mobile FAB exist; no heading buttons
        expect(wrapper.findAll('li').length).toBe(0)
        expect(wrapper.text()).not.toContain('Intro')
    })

    it('clicking current heading scrolls to it', async () => {
        const wrapper = mount(FloatingTOC, {
            props: { items, activeId: 'setup' },
        })
        const current = wrapper.findAll('button').find((b) => b.text() === 'Setup')!
        await current.trigger('click')
        expect(scrollToHeading).toHaveBeenCalledWith('setup')
    })

    it('clicking prev and next headings scrolls to them', async () => {
        const wrapper = mount(FloatingTOC, {
            props: { items, activeId: 'setup' },
        })
        await wrapper.findAll('button').find((b) => b.text() === 'Intro')!.trigger('click')
        await wrapper.findAll('button').find((b) => b.text() === 'Details')!.trigger('click')
        expect(scrollToHeading).toHaveBeenCalledWith('intro')
        expect(scrollToHeading).toHaveBeenCalledWith('details')
    })

    it('uses first item as active when activeId is not found', async () => {
        const wrapper = mount(FloatingTOC, {
            props: { items, activeId: 'missing' },
        })
        // activeIndex falls back to 0 -> current is Intro
        const current = wrapper.find('button.font-bold')
        expect(current.text()).toBe('Intro')
        await current.trigger('click')
        expect(scrollToHeading).toHaveBeenCalledWith('intro')
    })

    it('hover expands full list and clicking item scrolls', async () => {
        const wrapper = mount(FloatingTOC, {
            props: { items, activeId: 'setup' },
        })
        await wrapper.find('.sidebar-themes').trigger('mouseenter')
        await nextTick()
        // full list rendered via ArticleTOC
        expect(wrapper.findAll('li').length).toBe(3)

        const itemBtn = wrapper.findAll('li button').find((b) => b.text() === 'Details')!
        await itemBtn.trigger('click')
        expect(scrollToHeading).toHaveBeenCalledWith('details')
        wrapper.unmount()
    })

    it('hover leave collapses after timeout', async () => {
        vi.useFakeTimers()
        const wrapper = mount(FloatingTOC, {
            props: { items, activeId: 'setup' },
        })
        await wrapper.find('.sidebar-themes').trigger('mouseenter')
        await nextTick()
        expect(wrapper.findAll('li').length).toBe(3)

        await wrapper.find('.sidebar-themes').trigger('mouseleave')
        vi.advanceTimersByTime(200)
        await nextTick()
        expect(wrapper.findAll('li').length).toBe(0)
        wrapper.unmount()
    })

    it('pin toggle keeps list expanded', async () => {
        vi.useFakeTimers()
        const wrapper = mount(FloatingTOC, {
            props: { items, activeId: 'setup' },
        })
        const pinBtn = wrapper.find('button[title="Раскрыть и закрепить"]')
        await pinBtn.trigger('click')
        await nextTick()
        expect(wrapper.findAll('li').length).toBe(3)
        expect(wrapper.find('button[title="Свернуть (открепить)"]').exists()).toBe(true)
        wrapper.unmount()
    })

    it('opens mobile popup with TOC and closes on navigate', async () => {
        const wrapper = mount(FloatingTOC, {
            props: { items, activeId: 'setup' },
        })
        const fab = wrapper.find('button[aria-label="Содержание"]')
        await fab.trigger('click')
        await nextTick()
        expect(wrapper.findAll('li').length).toBe(3)

        const itemBtn = wrapper.findAll('li button').find((b) => b.text() === 'Setup')!
        await itemBtn.trigger('click')
        await nextTick()
        expect(scrollToHeading).toHaveBeenCalledWith('setup')
        expect(wrapper.findAll('li').length).toBe(0)
    })

    it('closes mobile popup via close button and backdrop', async () => {
        const wrapper = mount(FloatingTOC, {
            props: { items, activeId: 'setup' },
        })
        await wrapper.find('button[aria-label="Содержание"]').trigger('click')
        await nextTick()
        expect(wrapper.findAll('li').length).toBe(3)

        await wrapper.find('.fixed.inset-0 .bg-black\\/50').trigger('click')
        await nextTick()
        expect(wrapper.findAll('li').length).toBe(0)
    })

    it('cleans up hover timer on unmount', async () => {
        vi.useFakeTimers()
        const wrapper = mount(FloatingTOC, {
            props: { items, activeId: 'setup' },
        })
        await wrapper.find('.sidebar-themes').trigger('mouseleave')
        wrapper.unmount()
        // should not throw when timer would have fired
        vi.advanceTimersByTime(500)
    })
})
