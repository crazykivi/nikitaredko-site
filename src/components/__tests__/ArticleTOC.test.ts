import { describe, it, expect, vi, beforeEach } from 'vitest'
import { mount } from '@vue/test-utils'
import ArticleTOC from '../ArticleTOC.vue'
import { scrollToHeading } from '../../utils/scroll'

vi.mock('../../utils/scroll', () => ({
    scrollToHeading: vi.fn(),
}))

const items = [
    { id: 'a', text: 'First', level: 2 },
    { id: 'b', text: 'Second', level: 2 },
    { id: 'c', text: 'Third', level: 3 },
]

describe('ArticleTOC', () => {
    beforeEach(() => {
        vi.clearAllMocks()
    })

    it('renders all items', () => {
        const wrapper = mount(ArticleTOC, {
            props: { items, activeId: 'a' },
        })
        const buttons = wrapper.findAll('button')
        expect(buttons.map((b) => b.text())).toEqual(['First', 'Second', 'Third'])
    })

    it('marks active item and indents level 3', () => {
        const wrapper = mount(ArticleTOC, {
            props: { items, activeId: 'b' },
        })
        const buttons = wrapper.findAll('button')
        expect(buttons[1].attributes('data-active')).toBe('true')
        expect(buttons[0].attributes('data-active')).toBe('false')
        expect(buttons[2].classes()).toContain('ml-3')
    })

    it('clicking item scrolls to heading and emits navigate', async () => {
        const wrapper = mount(ArticleTOC, {
            props: { items, activeId: 'a' },
        })
        await wrapper.findAll('button')[1].trigger('click')
        expect(scrollToHeading).toHaveBeenCalledWith('b')
        expect(wrapper.emitted('navigate')).toHaveLength(1)
    })

    it('hides title when hideTitle is true', () => {
        const visible = mount(ArticleTOC, {
            props: { items, activeId: 'a' },
        })
        expect(visible.find('p').exists()).toBe(true)

        const hidden = mount(ArticleTOC, {
            props: { items, activeId: 'a', hideTitle: true },
        })
        expect(hidden.find('p').exists()).toBe(false)
    })
})
