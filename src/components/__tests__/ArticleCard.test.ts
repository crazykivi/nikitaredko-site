import { describe, it, expect } from 'vitest'
import { defineComponent, h } from 'vue'
import { mount } from '@vue/test-utils'
import ArticleCard from '../ArticleCard.vue'
import type { Article } from '../../services/api'

const RouterLinkStub = defineComponent({
    props: { to: { type: [String, Object], required: false } },
    setup(props, { slots }) {
        return () =>
            h(
                'a',
                {
                    href: typeof props.to === 'string' ? props.to : (props.to as any)?.path,
                },
                slots.default?.(),
            )
    },
})

function makeArticle(overrides: Partial<Article> = {}): Article {
    return {
        id: 'a1',
        title: 'My Article',
        excerpt: 'Some *excerpt* text',
        createdAt: '2025-01-15T00:00:00Z',
        publishedAt: '2025-01-15T00:00:00Z',
        readTime: 5,
        tags: ['vue', 'ts', 'vite', 'extra'],
        collectionId: 'c1',
        collectionName: 'Blog',
        isDraft: false,
        ...overrides,
    }
}

describe('ArticleCard', () => {
    it('renders article info and link', () => {
        const wrapper = mount(ArticleCard, {
            props: { article: makeArticle(), accent: '#ff0000' },
            global: { stubs: { RouterLink: RouterLinkStub } },
        })

        expect(wrapper.text()).toContain('My Article')
        expect(wrapper.text()).toContain('Blog')
        expect(wrapper.text()).toContain('5 мин чтения')
        expect(wrapper.find('time').attributes('datetime')).toBe('2025-01-15T00:00:00Z')
        expect(wrapper.find('a').attributes('href')).toBe('/articles/a1')
    })

    it('renders sanitized excerpt html', () => {
        const wrapper = mount(ArticleCard, {
            props: { article: makeArticle({ excerpt: 'Some *excerpt* text' }) },
            global: { stubs: { RouterLink: RouterLinkStub } },
        })
        expect(wrapper.find('.article-description').html()).toContain('<em>excerpt</em>')
    })

    it('limits visible tags to three', () => {
        const wrapper = mount(ArticleCard, {
            props: { article: makeArticle() },
            global: { stubs: { RouterLink: RouterLinkStub } },
        })
        expect(wrapper.text()).toContain('#vue')
        expect(wrapper.text()).toContain('#ts')
        expect(wrapper.text()).toContain('#vite')
        expect(wrapper.text()).not.toContain('#extra')
    })

    it('handles missing tags gracefully', () => {
        const article = makeArticle({ tags: undefined as any })
        const wrapper = mount(ArticleCard, {
            props: { article },
            global: { stubs: { RouterLink: RouterLinkStub } },
        })
        expect(wrapper.text()).not.toContain('#')
    })

    it('renders the passed card number', () => {
        const wrapper = mount(ArticleCard, {
            props: { article: makeArticle(), number: 11 },
            global: { stubs: { RouterLink: RouterLinkStub } },
        })
        expect(wrapper.find('.article-number').text()).toBe('11')
    })
})
